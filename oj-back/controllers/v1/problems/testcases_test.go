package problems

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func createZipMultipartRequest(t *testing.T, files map[string]string) (bytes.Buffer, string) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	// Create Zip in memory
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for name, content := range files {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatalf("failed to create zip file entry %s: %v", name, err)
		}
		_, err = fw.Write([]byte(content))
		if err != nil {
			t.Fatalf("failed to write zip file content for %s: %v", name, err)
		}
	}
	zw.Close()

	// Add zip_file part
	part, err := w.CreateFormFile("zip_file", "testcases.zip")
	if err != nil {
		t.Fatalf("failed to create multipart zip field: %v", err)
	}
	_, err = part.Write(zipBuf.Bytes())
	if err != nil {
		t.Fatalf("failed to write zip bytes to part: %v", err)
	}

	w.Close()
	return b, w.FormDataContentType()
}

func TestBulkUploadAndSortingFlow(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create users
	setterID := createTestUser(t, "settertestcases", "settercases@sust.edu", v1_models.UserTypeProblemSetter)
	setterSession, _ := services.CreateSession(setterID, "Agent", "127.0.0.1")

	// Set up router group
	r := gin.New()
	authMid := testRequireAuthMiddleware()

	r.POST("/problems", authMid, V1CreateProblemController)
	r.POST("/problems/:id/testcases/bulk", authMid, V1BulkUploadTestcasesController)
	r.PUT("/problems/:id/testcases/sort", authMid, V1SortTestcasesController)
	r.PUT("/problems/:id/testcases/:testcase_id", authMid, V1UpdateTestcaseController)
	r.GET("/problems/:id/testcases", authMid, V1ListTestcasesController)
	r.GET("/problems/:id/testcases/:testcase_id/file/:type", authMid, V1GetTestcaseFileController)
	r.DELETE("/problems/:id/testcases/:testcase_id", authMid, V1DeleteTestcaseController)

	// Create draft problem
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Testcase Sorting Problem",
		Statement:   "Given array, sort it.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"sorting"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	// 1. Bulk Upload Testcases ZIP containing paired and input-only cases
	zipFiles := map[string]string{
		"1_sample_case.in":  "10 20\n",
		"1_sample_case.out": "30\n",
		"2_only_input.in":   "5 5\n", // No .out file (tests optional output requirement)
	}
	body, contentType := createZipMultipartRequest(t, zipFiles)

	req2, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body)
	req2.Header.Set("Content-Type", contentType)
	req2.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for bulk upload, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	var uploadResp v1_models.StatusResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &uploadResp)
	responseList := uploadResp.Data.([]interface{})

	if len(responseList) != 2 {
		t.Fatalf("expected 2 testcases registered, got %d", len(responseList))
	}

	tc1Map := responseList[0].(map[string]interface{})
	tc2Map := responseList[1].(map[string]interface{})

	tc1ID := tc1Map["id"].(string)
	tc2ID := tc2Map["id"].(string)

	if tc1Map["has_output"] != true {
		t.Errorf("expected testcase 1 to have has_output = true")
	}
	if tc1Map["is_sample"] != true {
		t.Errorf("expected testcase 1 to have is_sample = true")
	}
	if tc2Map["has_output"] != false {
		t.Errorf("expected testcase 2 to have has_output = false")
	}
	if tc2Map["is_sample"] != false {
		t.Errorf("expected testcase 2 to have is_sample = false")
	}

	// Verify DB entry for testcase 2
	var tc2DB v1_models.Testcase
	err := db.Get(&tc2DB, `SELECT id, serial, has_output, label, is_sample FROM "sustoj"."Testcases" WHERE id = $1`, tc2ID)
	if err != nil {
		t.Fatalf("failed to query testcase 2: %v", err)
	}

	if tc2DB.IsSample {
		t.Errorf("expected testcase 2 is_sample to be false in database")
	}

	var tc1DB v1_models.Testcase
	err = db.Get(&tc1DB, `SELECT id, is_sample FROM "sustoj"."Testcases" WHERE id = $1`, tc1ID)
	if err != nil {
		t.Fatalf("failed to query testcase 1: %v", err)
	}
	if !tc1DB.IsSample {
		t.Errorf("expected testcase 1 is_sample to be true in database")
	}

	if tc2DB.HasOutput {
		t.Errorf("expected testcase 2 to report has_output = false in database")
	}
	if tc2DB.Label == nil || *tc2DB.Label != "only input" {
		t.Errorf("expected parsed label to be 'only input', got %v", tc2DB.Label)
	}

	// 2. Fetch output file for input-only testcase (should return 404 Not Found)
	req3, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s/testcases/%s/file/output", problemID, tc2ID), nil)
	req3.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusNotFound {
		t.Errorf("expected 404 Not Found for input-only output file, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	// 3. Fetch input file for input-only testcase (should succeed 200 OK)
	req4, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s/testcases/%s/file/input", problemID, tc2ID), nil)
	req4.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusOK {
		t.Errorf("expected 200 OK for input file download, got %d. Body: %s", w4.Code, w4.Body.String())
	}

	if w4.Body.String() != "5 5\n" {
		t.Errorf("expected input content '5 5\n', got '%s'", w4.Body.String())
	}

	// 4. Sort Testcases manually (reorder so tc2 is first, and tc1 is second)
	sortReq, _ := json.Marshal(SortTestcasesRequest{
		TestcaseIDs: []uuid.UUID{uuid.MustParse(tc2ID), uuid.MustParse(tc1ID)},
	})
	req5, _ := http.NewRequest("PUT", fmt.Sprintf("/problems/%s/testcases/sort", problemID), bytes.NewBuffer(sortReq))
	req5.Header.Set("Content-Type", "application/json")
	req5.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)

	if w5.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for manual reorder, got %d. Body: %s", w5.Code, w5.Body.String())
	}

	// Verify new ordering returned by List
	req6, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s/testcases", problemID), nil)
	req6.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w6 := httptest.NewRecorder()
	r.ServeHTTP(w6, req6)

	var listResp v1_models.StatusResponse
	_ = json.Unmarshal(w6.Body.Bytes(), &listResp)
	listData := listResp.Data.([]interface{})

	if len(listData) != 2 {
		t.Fatalf("expected 2 testcases in list, got %d", len(listData))
	}

	firstItem := listData[0].(map[string]interface{})
	if firstItem["id"].(string) != tc2ID {
		t.Errorf("expected tc2 (only input) to be first after sorting reorder")
	}

	// 5. Update Label of testcase 1
	renameReq, _ := json.Marshal(UpdateTestcaseRequest{
		Label: "Custom Renamed Case",
	})
	req7, _ := http.NewRequest("PUT", fmt.Sprintf("/problems/%s/testcases/%s", problemID, tc1ID), bytes.NewBuffer(renameReq))
	req7.Header.Set("Content-Type", "application/json")
	req7.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w7 := httptest.NewRecorder()
	r.ServeHTTP(w7, req7)

	if w7.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for renaming, got %d. Body: %s", w7.Code, w7.Body.String())
	}

	// Verify renamed in DB
	_ = db.Get(&tc1DB, `SELECT label FROM "sustoj"."Testcases" WHERE id = $1`, tc1ID)
	if tc1DB.Label == nil || *tc1DB.Label != "Custom Renamed Case" {
		t.Errorf("expected label to be 'Custom Renamed Case', got %v", tc1DB.Label)
	}

	// 6. Delete testcase 2
	req8, _ := http.NewRequest("DELETE", fmt.Sprintf("/problems/%s/testcases/%s", problemID, tc2ID), nil)
	req8.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w8 := httptest.NewRecorder()
	r.ServeHTTP(w8, req8)

	if w8.Code != http.StatusOK {
		t.Errorf("expected 200 OK for testcase delete, got %d. Body: %s", w8.Code, w8.Body.String())
	}

	// Verify deleted from database
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Testcases" WHERE id = $1`, tc2ID)
	if count != 0 {
		t.Errorf("expected testcase 2 to be deleted from database")
	}
}

func TestBulkUploadTestcasesSizeLimit(t *testing.T) {
	// Set MaxTestcaseFileSize to a small limit (say, 35 bytes) for testing
	originalLimit := MaxTestcaseFileSize
	MaxTestcaseFileSize = 35
	defer func() { MaxTestcaseFileSize = originalLimit }()

	// 1. Create a ZIP with files exceeding 35 bytes limit
	zipFiles := map[string]string{
		"1_too_large.in":  "1234567890123456789012345678901234567890", // 40 bytes
		"1_too_large.out": "30\n",
	}
	body, contentType := createZipMultipartRequest(t, zipFiles)

	// Create setter user in database to satisfy foreign key constraints
	setterID := createTestUser(t, "sizelimitsetter", "limitsetter@sust.edu", v1_models.UserTypeAdmin)

	r := gin.New()
	authMid := func(c *gin.Context) {
		c.Set("current_user", v1_models.User{
			ID:   setterID,
			Type: v1_models.UserTypeAdmin,
		})
		c.Next()
	}
	r.POST("/problems", authMid, V1CreateProblemController)
	r.POST("/problems/:id/testcases/bulk", authMid, V1BulkUploadTestcasesController)

	// Create draft problem via controller
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Testcase Size Limit Problem",
		Statement:   "Draft problem.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"limit"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer dummy-token")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for creating test problem, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	req, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer dummy-token")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Since the uncompressed file size (20 bytes) exceeds the MaxTestcaseFileSize limit (10 bytes),
	// the bulk upload should be rejected with 400 Bad Request.
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for exceeding size limit, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resp v1_models.StatusResponse
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Success {
		t.Errorf("expected Success = false")
	}
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "exceeds the maximum allowed size") {
		t.Errorf("expected error message to complain about size limit, got: %v", resp.Error)
	}
}

func TestBulkUploadTestcasesContentTypeLimit(t *testing.T) {
	// 1. Create a ZIP with binary contents (e.g. executable/octet-stream)
	zipFiles := map[string]string{
		"1_binary.in":  "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09", // binary bytes
		"1_binary.out": "30\n",
	}
	body, contentType := createZipMultipartRequest(t, zipFiles)

	// Create setter user in database
	setterID := createTestUser(t, "ctsetter", "ctsetter@sust.edu", v1_models.UserTypeAdmin)

	r := gin.New()
	authMid := func(c *gin.Context) {
		c.Set("current_user", v1_models.User{
			ID:   setterID,
			Type: v1_models.UserTypeAdmin,
		})
		c.Next()
	}
	r.POST("/problems", authMid, V1CreateProblemController)
	r.POST("/problems/:id/testcases/bulk", authMid, V1BulkUploadTestcasesController)

	// Create draft problem via controller
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Testcase Content Type Limit Problem",
		Statement:   "Draft problem.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"content-type"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer dummy-token")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for creating test problem, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	req, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer dummy-token")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Since the input file contains binary octet-stream bytes, it should be rejected with 400 Bad Request.
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for binary file, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resp v1_models.StatusResponse
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Success {
		t.Errorf("expected Success = false")
	}
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "must be plain text") {
		t.Errorf("expected error message to complain about plain text requirement, got: %v", resp.Error)
	}
}

func TestDeleteTestcaseRecompaction(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	setterID := createTestUser(t, "recompactsetter", "recompact@sust.edu", v1_models.UserTypeProblemSetter)
	setterSession, _ := services.CreateSession(setterID, "Agent", "127.0.0.1")

	r := gin.New()
	authMid := testRequireAuthMiddleware()

	r.POST("/problems", authMid, V1CreateProblemController)
	r.POST("/problems/:id/testcases/bulk", authMid, V1BulkUploadTestcasesController)
	r.DELETE("/problems/:id/testcases/:testcase_id", authMid, V1DeleteTestcaseController)

	// Create problem
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Recompaction Problem",
		Statement:   "Draft problem.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"recompact"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	// Upload 3 testcases
	zipFiles := map[string]string{
		"1_case.in":  "input 1\n",
		"1_case.out": "output 1\n",
		"2_case.in":  "input 2\n",
		"2_case.out": "output 2\n",
		"3_case.in":  "input 3\n",
		"3_case.out": "output 3\n",
	}
	body, contentType := createZipMultipartRequest(t, zipFiles)

	req2, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body)
	req2.Header.Set("Content-Type", contentType)
	req2.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for bulk upload, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	var uploadResp v1_models.StatusResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &uploadResp)
	responseList := uploadResp.Data.([]interface{})

	if len(responseList) != 3 {
		t.Fatalf("expected 3 testcases registered, got %d", len(responseList))
	}

	// We want to delete testcase with serial 2
	var tc2ID string
	var tc1ID string
	var tc3ID string
	for _, rawTc := range responseList {
		tcMap := rawTc.(map[string]interface{})
		serialVal := int(tcMap["serial"].(float64))
		if serialVal == 1 {
			tc1ID = tcMap["id"].(string)
		} else if serialVal == 2 {
			tc2ID = tcMap["id"].(string)
		} else if serialVal == 3 {
			tc3ID = tcMap["id"].(string)
		}
	}

	if tc1ID == "" || tc2ID == "" || tc3ID == "" {
		t.Fatalf("expected to find testcase IDs for all 3 serials")
	}

	// Delete testcase with serial 2
	req3, _ := http.NewRequest("DELETE", fmt.Sprintf("/problems/%s/testcases/%s", problemID, tc2ID), nil)
	req3.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for delete, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	// Verify DB entry for testcase 2 is gone
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Testcases" WHERE id = $1`, tc2ID)
	if count != 0 {
		t.Errorf("expected testcase 2 to be deleted from database")
	}

	// Verify testcase 1 is still serial 1
	var tc1DB v1_models.Testcase
	err := db.Get(&tc1DB, `SELECT serial FROM "sustoj"."Testcases" WHERE id = $1`, tc1ID)
	if err != nil {
		t.Fatalf("failed to query testcase 1: %v", err)
	}
	if tc1DB.Serial != 1 {
		t.Errorf("expected testcase 1 to remain serial 1, got %d", tc1DB.Serial)
	}

	// Verify testcase 3 is now serial 2
	var tc3DB v1_models.Testcase
	err = db.Get(&tc3DB, `SELECT serial FROM "sustoj"."Testcases" WHERE id = $1`, tc3ID)
	if err != nil {
		t.Fatalf("failed to query testcase 3: %v", err)
	}
	if tc3DB.Serial != 2 {
		t.Errorf("expected testcase 3 to be recompacted to serial 2, got %d", tc3DB.Serial)
	}
}

func TestBulkUploadOverwrite(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	setterID := createTestUser(t, "overwritesetter", "overwrite@sust.edu", v1_models.UserTypeProblemSetter)
	setterSession, _ := services.CreateSession(setterID, "Agent", "127.0.0.1")

	r := gin.New()
	authMid := testRequireAuthMiddleware()

	r.POST("/problems", authMid, V1CreateProblemController)
	r.POST("/problems/:id/testcases/bulk", authMid, V1BulkUploadTestcasesController)

	// Create problem
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Overwrite Problem",
		Statement:   "Draft problem.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"overwrite"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	// First bulk upload (2 testcases)
	zipFiles1 := map[string]string{
		"1_case1.in":  "in1\n",
		"1_case1.out": "out1\n",
		"2_case2.in":  "in2\n",
		"2_case2.out": "out2\n",
	}
	body1, contentType1 := createZipMultipartRequest(t, zipFiles1)

	req2, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body1)
	req2.Header.Set("Content-Type", contentType1)
	req2.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for first upload, got %d", w2.Code)
	}

	// Verify 2 testcases exist in DB
	var initialCount int
	_ = db.Get(&initialCount, `SELECT COUNT(1) FROM "sustoj"."Testcases" WHERE problem_id = $1`, problemID)
	if initialCount != 2 {
		t.Fatalf("expected 2 testcases initially, got %d", initialCount)
	}

	// Second bulk upload (2 new testcases)
	zipFiles2 := map[string]string{
		"1_newcase1.in":  "newin1\n",
		"1_newcase1.out": "newout1\n",
		"2_newcase2.in":  "newin2\n",
		"2_newcase2.out": "newout2\n",
	}
	body2, contentType2 := createZipMultipartRequest(t, zipFiles2)

	req3, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body2)
	req3.Header.Set("Content-Type", contentType2)
	req3.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for second upload (overwrite), got %d. Body: %s", w3.Code, w3.Body.String())
	}

	// Verify that the old testcases are overwritten and only 2 new testcases exist
	var finalCount int
	_ = db.Get(&finalCount, `SELECT COUNT(1) FROM "sustoj"."Testcases" WHERE problem_id = $1`, problemID)
	if finalCount != 2 {
		t.Errorf("expected exactly 2 testcases after overwrite, got %d", finalCount)
	}

	// Verify serials are 1 and 2 and belong to new testcases
	var testcases []v1_models.Testcase
	err := db.Select(&testcases, `SELECT serial, label FROM "sustoj"."Testcases" WHERE problem_id = $1 ORDER BY serial ASC`, problemID)
	if err != nil {
		t.Fatalf("failed to query testcases: %v", err)
	}

	if len(testcases) != 2 {
		t.Fatalf("expected 2 testcases, got %d", len(testcases))
	}

	if testcases[0].Serial != 1 || *testcases[0].Label != "newcase1" {
		t.Errorf("expected first testcase to be newcase1 with serial 1, got serial %d label %s", testcases[0].Serial, *testcases[0].Label)
	}

	if testcases[1].Serial != 2 || *testcases[1].Label != "newcase2" {
		t.Errorf("expected second testcase to be newcase2 with serial 2, got serial %d label %s", testcases[1].Serial, *testcases[1].Label)
	}
}

func TestOrphanedS3CleanupWorker(t *testing.T) {
	// Disable threshold protection for testing so files are deleted immediately
	oldThreshold := services.ActiveUploadProtectionThreshold
	services.ActiveUploadProtectionThreshold = 0
	defer func() { services.ActiveUploadProtectionThreshold = oldThreshold }()

	// Upload fake file to S3 that has no matching database testcase record
	fakeTestcaseID := uuid.New()
	fakeProblemID := uuid.New()
	s3Key := fmt.Sprintf("testcases/%s/%s/input.txt", fakeProblemID.String(), fakeTestcaseID.String())
	_, err := services.UploadFile(context.Background(), s3Key, strings.NewReader("fake content"), "text/plain", 0)
	if err != nil {
		t.Fatalf("failed to upload S3 file: %v", err)
	}

	// Verify it exists in S3 initially
	reader, err := services.DownloadFile(context.Background(), s3Key)
	if err != nil {
		t.Fatalf("failed to download uploaded file: %v", err)
	}
	reader.Close()

	// Start worker with a short interval
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	services.StartOrphanedS3CleanupWorker(ctx, 20*time.Millisecond)

	// Verify the S3 file is eventually deleted (poll with timeout)
	success := false
	for i := 0; i < 50; i++ {
		time.Sleep(50 * time.Millisecond)
		_, err = services.DownloadFile(context.Background(), s3Key)
		if err != nil {
			success = true
			break
		}
	}

	if !success {
		t.Errorf("expected S3 file to be deleted by background cleanup worker, but it still exists")
	}
}

func TestBulkUploadRollbackCleanup(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	setterID := createTestUser(t, "rollbacksetter", "rollback@sust.edu", v1_models.UserTypeProblemSetter)
	setterSession, _ := services.CreateSession(setterID, "Agent", "127.0.0.1")

	r := gin.New()
	authMid := testRequireAuthMiddleware()

	r.POST("/problems", authMid, V1CreateProblemController)
	r.POST("/problems/:id/testcases/bulk", authMid, V1BulkUploadTestcasesController)

	// Create problem
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Rollback Problem",
		Statement:   "Draft problem.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"rollback"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	// ZIP containing a normal testcase and a binary testcase to trigger mid-loop validation failure
	zipFiles := map[string]string{
		"1_normal.in":  "input 1\n",
		"1_normal.out": "output 1\n",
		"2_binary.in":  "\x00\x01\x02\x03\x04\x05", // binary bytes trigger 400 Bad Request
		"2_binary.out": "output 2\n",
	}
	body, contentType := createZipMultipartRequest(t, zipFiles)

	req2, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/testcases/bulk", problemID), &body)
	req2.Header.Set("Content-Type", contentType)
	req2.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for binary file validation failure, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	// Verify that NO testcase was created in the database
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Testcases" WHERE problem_id = $1`, problemID)
	if count != 0 {
		t.Errorf("expected 0 testcases in database due to transaction rollback, got %d", count)
	}

	// Verify that no S3 objects remain in S3 (they should have been cleaned up by the defer block)
	objects, err := services.ListObjects(context.Background(), fmt.Sprintf("testcases/%s/", problemID))
	if err != nil {
		t.Fatalf("failed to list S3 objects: %v", err)
	}

	if len(objects) != 0 {
		t.Errorf("expected 0 files in S3 after rollback cleanup, but found %d files", len(objects))
		for _, obj := range objects {
			t.Logf("Remaining S3 key: %s", obj.Key)
		}
	}
}

func TestGetTestcaseFileSecurityForPublishedProblems(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create users: collaborator and student
	setterID := createTestUser(t, "secsetter", "secsetter@sust.edu", v1_models.UserTypeProblemSetter)
	setterSession, _ := services.CreateSession(setterID, "Agent", "127.0.0.1")

	studentID := createTestUser(t, "secstudent", "secstudent@student.sust.edu", v1_models.UserTypeStudent)
	studentSession, _ := services.CreateSession(studentID, "Agent", "127.0.0.1")

	// Set up router group
	r := gin.New()
	authMid := testRequireAuthMiddleware()
	r.GET("/problems/:id/testcases/:testcase_id/file/:type", authMid, V1GetTestcaseFileController)

	// Create a published problem
	problemID := uuid.New()
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, 'Security Problem', 'Statement', 256.0, 1.0, '{}', 'published', now(), now())
	`, problemID)
	if err != nil {
		t.Fatalf("failed to insert problem: %v", err)
	}

	// Register problem collaborator
	_, err = db.Exec(`
		INSERT INTO "sustoj"."ProblemSetters" (id, problem_id, user_id, lead)
		VALUES ($1, $2, $3, true)
	`, uuid.New(), problemID, setterID)
	if err != nil {
		t.Fatalf("failed to insert collaborator: %v", err)
	}

	// Create two testcases: one sample and one system (hidden)
	sampleID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, is_sample, created_at, updated_at)
		VALUES ($1, $2, 'Sample case 1', 1, true, true, now(), now())
	`, sampleID, problemID)
	if err != nil {
		t.Fatalf("failed to insert sample testcase: %v", err)
	}

	hiddenID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, is_sample, created_at, updated_at)
		VALUES ($1, $2, 'System case 1', 2, true, false, now(), now())
	`, hiddenID, problemID)
	if err != nil {
		t.Fatalf("failed to insert hidden testcase: %v", err)
	}

	// Upload mock file content to S3
	sampleInKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID, sampleID)
	sampleOutKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID, sampleID)
	hiddenInKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID, hiddenID)
	hiddenOutKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID, hiddenID)

	_, _ = services.UploadFile(context.Background(), sampleInKey, strings.NewReader("sample in"), "text/plain", 0)
	_, _ = services.UploadFile(context.Background(), sampleOutKey, strings.NewReader("sample out"), "text/plain", 0)
	_, _ = services.UploadFile(context.Background(), hiddenInKey, strings.NewReader("hidden in"), "text/plain", 0)
	_, _ = services.UploadFile(context.Background(), hiddenOutKey, strings.NewReader("hidden out"), "text/plain", 0)

	// 1. Student downloads sample testcase (succeeds 200 OK)
	req1, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s/testcases/%s/file/output", problemID, sampleID), nil)
	req1.Header.Set("Authorization", "Bearer "+studentSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Errorf("expected 200 OK for student downloading sample case, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// 2. Student downloads hidden testcase (fails 403 Forbidden)
	req2, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s/testcases/%s/file/output", problemID, hiddenID), nil)
	req2.Header.Set("Authorization", "Bearer "+studentSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for student downloading hidden case output, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	// 3. Collaborator downloads hidden testcase (succeeds 200 OK)
	req3, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s/testcases/%s/file/output", problemID, hiddenID), nil)
	req3.Header.Set("Authorization", "Bearer "+setterSession.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Errorf("expected 200 OK for collaborator downloading hidden case output, got %d. Body: %s", w3.Code, w3.Body.String())
	}
}
