package submissions

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"sust-oj/back/database"
	v1_middlewares "sust-oj/back/middlewares/v1"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"sust-oj/back/testhelpers"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	testhelpers.Setup()

	// Clean tables
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users" WHERE id != 'de1e7ed0-0000-0000-0000-000000000000'`)

	os.Exit(m.Run())
}

func cleanDatabase(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users" WHERE id != 'de1e7ed0-0000-0000-0000-000000000000'`)
}

func createTestUser(t *testing.T, username, email string, role v1_models.UserType) uuid.UUID {
	db := database.GetDB()
	userID := uuid.New()
	hashed, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)

	query := `
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, true, now(), now())
	`
	_, err := db.Exec(query, userID, role, "Test User "+username, username, string(hashed), email)
	if err != nil {
		t.Fatalf("failed to create test user %s: %v", username, err)
	}
	return userID
}

func createTestProblem(t *testing.T, title string) uuid.UUID {
	db := database.GetDB()
	problemID := uuid.New()
	query := `
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, 'Test Statement', 256.0, 1.0, '{}', 'published', now(), now())
	`
	_, err := db.Exec(query, problemID, title)
	if err != nil {
		t.Fatalf("failed to create test problem %s: %v", title, err)
	}
	return problemID
}

func TestCreateSubmissionSourceCodeSizeLimit(t *testing.T) {
	cleanDatabase(t)

	// Create user & problem
	studentID := createTestUser(t, "student_sub", "student_sub@gmail.com", v1_models.UserTypeStudent)
	problemID := createTestProblem(t, "Problem A")

	_, _ = services.CreateSession(studentID, "Agent", "127.0.0.1")

	r := gin.New()
	r.Use(func(c *gin.Context) {
		// Mock require auth to inject user
		c.Set("current_user", v1_models.User{
			ID:       studentID,
			Type:     v1_models.UserTypeStudent,
			Username: "student_sub",
		})
		c.Next()
	})
	r.POST("/submissions", V1CreateSubmissionController)

	// 1. Source code within limit (should succeed with 201)
	payloadValid := CreateSubmissionRequest{
		ProblemID:  problemID,
		SourceCode: "print('hello')",
		Language:   v1_models.ProgLanguagePython,
	}
	bodyValid, _ := json.Marshal(payloadValid)
	req1, _ := http.NewRequest("POST", "/submissions", bytes.NewBuffer(bodyValid))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusCreated {
		t.Errorf("expected 201 Created for valid source code, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// 2. Source code exceeding 65536 bytes (should return 400 Bad Request)
	largeSourceCode := strings.Repeat("a", 65537)
	payloadTooLarge := CreateSubmissionRequest{
		ProblemID:  problemID,
		SourceCode: largeSourceCode,
		Language:   v1_models.ProgLanguagePython,
	}
	bodyTooLarge, _ := json.Marshal(payloadTooLarge)
	req2, _ := http.NewRequest("POST", "/submissions", bytes.NewBuffer(bodyTooLarge))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for oversized source code, got %d. Body: %s", w2.Code, w2.Body.String())
	}
	
	if !strings.Contains(w2.Body.String(), "Failed validation: max") {
		t.Errorf("expected validation failure error message, got: %s", w2.Body.String())
	}
}

func TestSubmissionRateLimiting(t *testing.T) {
	cleanDatabase(t)

	// Create user & problem
	studentID := createTestUser(t, "student_rate", "student_rate@gmail.com", v1_models.UserTypeStudent)
	problemID := createTestProblem(t, "Problem B")

	_, _ = services.CreateSession(studentID, "Agent", "127.0.0.1")

	r := gin.New()
	r.Use(func(c *gin.Context) {
		// Mock require auth to inject user
		c.Set("current_user", v1_models.User{
			ID:       studentID,
			Type:     v1_models.UserTypeStudent,
			Username: "student_rate",
		})
		c.Next()
	})
	
	// Apply Rate Limit middleware (1 request per 10 seconds)
	r.POST("/submissions", v1_middlewares.UserRateLimit(rate.Limit(0.1), 1), V1CreateSubmissionController)

	// First submission (should succeed)
	payload := CreateSubmissionRequest{
		ProblemID:  problemID,
		SourceCode: "print('test')",
		Language:   v1_models.ProgLanguagePython,
	}
	body, _ := json.Marshal(payload)
	
	req1, _ := http.NewRequest("POST", "/submissions", bytes.NewBuffer(body))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for first submission, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// Second submission immediately (should be rate-limited -> 429 Too Many Requests)
	req2, _ := http.NewRequest("POST", "/submissions", bytes.NewBuffer(body))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 Too Many Requests for rate-limited submission, got %d. Body: %s", w2.Code, w2.Body.String())
	}
}
