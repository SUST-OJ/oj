package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"sust-oj/back/testhelpers"
	"testing"

	"sust-oj/back/database"
	v1_middlewares "sust-oj/back/middlewares/v1"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const testJudgeSecret = "supersecretjudgeserverkey"

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	testhelpers.Setup()

	// Run tests
	code := m.Run()

	// Clean tables
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	os.Exit(code)
}

func createTestUser(t *testing.T, username, email string) uuid.UUID {
	db := database.GetDB()
	userID := uuid.New()
	hashed, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)

	query := `
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, true, now(), now())
	`
	_, err := db.Exec(query, userID, v1_models.UserTypeStudent, "Test User "+username, username, string(hashed), email)
	if err != nil {
		t.Fatalf("failed to create test user %s: %v", username, err)
	}
	return userID
}

func TestJudgeFlow(t *testing.T) {
	db := database.GetDB()

	// Clean tables prior to run
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Set up mock problem in DB
	problemID := uuid.New()
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, '{}', 'published', now(), now())
	`, problemID, "A+B Problem", "Add two integers", 256.0, 1.0)
	if err != nil {
		t.Fatalf("failed to insert problem: %v", err)
	}

	// 2. Set up mock testcase in DB and upload file content to S3
	testcaseID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, created_at, updated_at)
		VALUES ($1, $2, $3, $4, true, now(), now())
	`, testcaseID, problemID, "Sample Case", 1)
	if err != nil {
		t.Fatalf("failed to insert testcase: %v", err)
	}

	// Upload mock testcase input and output files to S3
	inputKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), testcaseID.String())
	outputKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), testcaseID.String())
	
	_, err = services.UploadFile(context.Background(), inputKey, strings.NewReader("10 20\n"), "text/plain", 0)
	if err != nil {
		t.Fatalf("failed to upload input file to S3: %v", err)
	}
	_, err = services.UploadFile(context.Background(), outputKey, strings.NewReader("30\n"), "text/plain", 0)
	if err != nil {
		t.Fatalf("failed to upload output file to S3: %v", err)
	}

	// 3. Set up mock user and submission in DB
	userID := createTestUser(t, "judgeuser", "judgeuser@gmail.com")
	submissionID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
		VALUES ($1, $2, $3, 'cpp', 'PENDING', 'Queued', NULL, NULL, now(), $4)
	`, submissionID, problemID, "#include <iostream>\n", userID)
	if err != nil {
		t.Fatalf("failed to insert submission: %v", err)
	}

	// 4. Initialize local router group
	r := gin.New()
	judgeGroup := r.Group("/v1/judge")
	judgeGroup.Use(v1_middlewares.RequireJudgeServer(testJudgeSecret))
	{
		judgeGroup.GET("/problems/:id/testcases", V1JudgeListTestcasesController)
		judgeGroup.GET("/problems/:id/testcases/:testcase_id/file/:type", V1JudgeGetTestcaseFileController)
		judgeGroup.POST("/submissions/:id/testcases", V1JudgeSubmitTestcaseResultController)
		judgeGroup.PUT("/submissions/:id/status", V1JudgeSetFinalStatusController)
	}

	// ==========================================
	// Test 1: RequireJudgeServer Middleware Blocks Unauthorized Requests
	// ==========================================
	req1, _ := http.NewRequest("GET", fmt.Sprintf("/v1/judge/problems/%s/testcases", problemID), nil)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized when missing secret header, got %d", w1.Code)
	}

	req2, _ := http.NewRequest("GET", fmt.Sprintf("/v1/judge/problems/%s/testcases", problemID), nil)
	req2.Header.Set("X-Judge-Server-Secret", "wrong-secret")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized when wrong secret header supplied, got %d", w2.Code)
	}

	// ==========================================
	// Test 2: Fetch Testcases List Metadata (Authorized)
	// ==========================================
	req3, _ := http.NewRequest("GET", fmt.Sprintf("/v1/judge/problems/%s/testcases", problemID), nil)
	req3.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for fetching testcases list, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	var listResp v1_models.StatusResponse
	_ = json.Unmarshal(w3.Body.Bytes(), &listResp)
	listData := listResp.Data.([]interface{})
	if len(listData) != 1 {
		t.Fatalf("expected 1 testcase, got %d", len(listData))
	}
	tcMap := listData[0].(map[string]interface{})
	if tcMap["id"].(string) != testcaseID.String() {
		t.Errorf("expected testcase ID %s, got %s", testcaseID.String(), tcMap["id"].(string))
	}
	if tcMap["has_output"] != true {
		t.Errorf("expected testcase has_output = true")
	}

	// ==========================================
	// Test 3: Stream Testcase Files from S3 (Authorized)
	// ==========================================
	// Download Input File
	req4, _ := http.NewRequest("GET", fmt.Sprintf("/v1/judge/problems/%s/testcases/%s/file/input", problemID, testcaseID), nil)
	req4.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK {
		t.Errorf("failed to stream input file, got %d", w4.Code)
	}
	if w4.Body.String() != "10 20\n" {
		t.Errorf("expected input file contents '10 20\\n', got '%s'", w4.Body.String())
	}

	// Download Output File
	req5, _ := http.NewRequest("GET", fmt.Sprintf("/v1/judge/problems/%s/testcases/%s/file/output", problemID, testcaseID), nil)
	req5.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)
	if w5.Code != http.StatusOK {
		t.Errorf("failed to stream output file, got %d", w5.Code)
	}
	if w5.Body.String() != "30\n" {
		t.Errorf("expected output file contents '30\\n', got '%s'", w5.Body.String())
	}

	// ==========================================
	// Test 4: Submit Live Testcase Execution Runs
	// ==========================================
	tcResultPayload, _ := json.Marshal(SubmitTestcaseResultRequest{
		TestcaseID:    testcaseID,
		Verdict:       v1_models.VerdictAC,
		CheckerOutput: "Ok 30",
		TimeSpent:     12,
		MemoryUsage:   256,
		Serial:        1,
	})
	req6, _ := http.NewRequest("POST", fmt.Sprintf("/v1/judge/submissions/%s/testcases", submissionID), bytes.NewBuffer(tcResultPayload))
	req6.Header.Set("Content-Type", "application/json")
	req6.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w6 := httptest.NewRecorder()
	r.ServeHTTP(w6, req6)
	if w6.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for logging testcase run result, got %d. Body: %s", w6.Code, w6.Body.String())
	}

	// Assert record created in SubmissionTestcase table
	var tcRecord v1_models.SubmissionTestcase
	err = db.Get(&tcRecord, `SELECT id, verdict, checker_output FROM "sustoj"."SubmissionTestcase" WHERE submission_id = $1`, submissionID)
	if err != nil {
		t.Fatalf("failed to query SubmissionTestcase record: %v", err)
	}
	if tcRecord.Verdict != v1_models.VerdictAC || tcRecord.CheckerOutput != "Ok 30" {
		t.Errorf("invalid testcase run status recorded: verdict=%s, checker=%s", tcRecord.Verdict, tcRecord.CheckerOutput)
	}

	// Assert submission status text was updated to provide live feedback
	var liveStatus string
	_ = db.Get(&liveStatus, `SELECT status FROM "sustoj"."Submissions" WHERE id = $1`, submissionID)
	if liveStatus != "Running on testcase 1" {
		t.Errorf("expected live progress 'Running on testcase 1', got '%s'", liveStatus)
	}

	// ==========================================
	// Test 5: Finalize Submission verdict
	// ==========================================
	timeSpent := 15
	avgMemory := 512
	finalPayload, _ := json.Marshal(SetFinalStatusRequest{
		Verdict:            v1_models.VerdictAC,
		Status:             "Accepted",
		TimeSpent:          &timeSpent,
		AverageMemoryUsage: &avgMemory,
	})
	req7, _ := http.NewRequest("PUT", fmt.Sprintf("/v1/judge/submissions/%s/status", submissionID), bytes.NewBuffer(finalPayload))
	req7.Header.Set("Content-Type", "application/json")
	req7.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w7 := httptest.NewRecorder()
	r.ServeHTTP(w7, req7)
	if w7.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for setting final submission verdict, got %d. Body: %s", w7.Code, w7.Body.String())
	}

	// Assert final fields in Submissions table
	var finalSub v1_models.Submission
	_ = db.Get(&finalSub, `SELECT verdict, status, time_spent, average_memory_usage FROM "sustoj"."Submissions" WHERE id = $1`, submissionID)
	if finalSub.Verdict != v1_models.VerdictAC || finalSub.Status == nil || *finalSub.Status != "Accepted" {
		t.Errorf("failed to finalize grading: verdict=%s, status=%v", finalSub.Verdict, finalSub.Status)
	}
	if finalSub.TimeSpent == nil || *finalSub.TimeSpent != 15 || finalSub.AverageMemoryUsage == nil || *finalSub.AverageMemoryUsage != 512 {
		t.Errorf("invalid time/memory spent recorded: time=%v, memory=%v", finalSub.TimeSpent, finalSub.AverageMemoryUsage)
	}
}

func TestSubmitTestcaseResultMismatchVulnerability(t *testing.T) {
	db := database.GetDB()

	// Clean tables prior to run
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create Problem A and Problem B
	problemAID := uuid.New()
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, '{}', 'published', now(), now())
	`, problemAID, "Problem A", "Statement A", 256.0, 1.0)
	if err != nil {
		t.Fatalf("failed to insert problem A: %v", err)
	}

	problemBID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, '{}', 'published', now(), now())
	`, problemBID, "Problem B", "Statement B", 256.0, 1.0)
	if err != nil {
		t.Fatalf("failed to insert problem B: %v", err)
	}

	// Create a testcase for Problem B
	testcaseBID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, created_at, updated_at)
		VALUES ($1, $2, $3, $4, true, now(), now())
	`, testcaseBID, problemBID, "Sample Case B", 1)
	if err != nil {
		t.Fatalf("failed to insert testcase for Problem B: %v", err)
	}

	// Create student user
	userID := createTestUser(t, "vulnerabilityuser", "vulnuser@gmail.com")

	// Create submission for Problem A
	submissionAID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
		VALUES ($1, $2, $3, 'cpp', 'PENDING', 'Queued', NULL, NULL, now(), $4)
	`, submissionAID, problemAID, "#include <iostream>\n", userID)
	if err != nil {
		t.Fatalf("failed to insert submission for Problem A: %v", err)
	}

	// Initialize local router group
	r := gin.New()
	judgeGroup := r.Group("/v1/judge")
	judgeGroup.Use(v1_middlewares.RequireJudgeServer(testJudgeSecret))
	{
		judgeGroup.POST("/submissions/:id/testcases", V1JudgeSubmitTestcaseResultController)
	}

	// Attempt to submit testcase result for Submission A with Testcase B's ID
	tcResultPayload, _ := json.Marshal(SubmitTestcaseResultRequest{
		TestcaseID:    testcaseBID,
		Verdict:       v1_models.VerdictAC,
		CheckerOutput: "Ok",
		TimeSpent:     10,
		MemoryUsage:   128,
		Serial:        1,
	})

	req, _ := http.NewRequest("POST", fmt.Sprintf("/v1/judge/submissions/%s/testcases", submissionAID), bytes.NewBuffer(tcResultPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Judge-Server-Secret", testJudgeSecret)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Verify that the response returns 400 Bad Request
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request when submitting mismatching testcase ID, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Verify the exact error response message
	var resp v1_models.StatusResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Success {
		t.Errorf("expected Success to be false")
	}
	if resp.Error == nil || resp.Error.Message != "Invalid testcase ID: Testcase does not belong to the submission's problem" {
		t.Errorf("unexpected error message: %v", resp.Error)
	}

	// Verify no records are created in "sustoj"."SubmissionTestcase"
	var count int
	err = db.Get(&count, `SELECT COUNT(*) FROM "sustoj"."SubmissionTestcase"`)
	if err != nil {
		t.Fatalf("failed to query SubmissionTestcase count: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 submission testcase records, got %d", count)
	}
}

func TestSubmitTestcaseResultNegativeMetrics(t *testing.T) {
	db := database.GetDB()

	// Clean tables prior to run
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	problemID := uuid.New()
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, '{}', 'published', now(), now())
	`, problemID, "Problem", "Statement", 256.0, 1.0)
	if err != nil {
		t.Fatalf("failed to insert problem: %v", err)
	}

	testcaseID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, created_at, updated_at)
		VALUES ($1, $2, $3, $4, true, now(), now())
	`, testcaseID, problemID, "Sample Case", 1)
	if err != nil {
		t.Fatalf("failed to insert testcase: %v", err)
	}

	userID := createTestUser(t, "judgevaluser", "judgeval@gmail.com")

	submissionID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
		VALUES ($1, $2, $3, 'cpp', 'PENDING', 'Queued', NULL, NULL, now(), $4)
	`, submissionID, problemID, "#include <iostream>\n", userID)
	if err != nil {
		t.Fatalf("failed to insert submission: %v", err)
	}

	r := gin.New()
	judgeGroup := r.Group("/v1/judge")
	judgeGroup.Use(v1_middlewares.RequireJudgeServer(testJudgeSecret))
	{
		judgeGroup.POST("/submissions/:id/testcases", V1JudgeSubmitTestcaseResultController)
	}

	// Submit negative TimeSpent
	tcResultPayloadNegativeTime, _ := json.Marshal(SubmitTestcaseResultRequest{
		TestcaseID:    testcaseID,
		Verdict:       v1_models.VerdictAC,
		CheckerOutput: "Ok",
		TimeSpent:     -10, // negative
		MemoryUsage:   128,
		Serial:        1,
	})

	req, _ := http.NewRequest("POST", fmt.Sprintf("/v1/judge/submissions/%s/testcases", submissionID), bytes.NewBuffer(tcResultPayloadNegativeTime))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for negative time_spent, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Submit negative MemoryUsage
	tcResultPayloadNegativeMemory, _ := json.Marshal(SubmitTestcaseResultRequest{
		TestcaseID:    testcaseID,
		Verdict:       v1_models.VerdictAC,
		CheckerOutput: "Ok",
		TimeSpent:     10,
		MemoryUsage:   -128, // negative
		Serial:        1,
	})

	req2, _ := http.NewRequest("POST", fmt.Sprintf("/v1/judge/submissions/%s/testcases", submissionID), bytes.NewBuffer(tcResultPayloadNegativeMemory))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Judge-Server-Secret", testJudgeSecret)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for negative memory_usage, got %d. Body: %s", w2.Code, w2.Body.String())
	}
}

