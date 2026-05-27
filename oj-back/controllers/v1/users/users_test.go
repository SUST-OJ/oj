package users

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	v1_middlewares "sust-oj/back/middlewares/v1"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"testing"

	"sust-oj/back/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// Setup test environment
func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)

	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable"
	}

	err := database.InitDB(dsn)
	if err != nil {
		panic("failed to connect to test database: " + err.Error())
	}

	// Initialize S3 for test environment
	err = services.InitS3("http://localhost:9000", "us-east-1", "rustfsadmin", "rustfsadmin", "sustoj-verifications")
	if err != nil {
		panic("failed to initialize S3 in test: " + err.Error())
	}

	// Clean database tables for testing
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."PasswordResets"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ManualVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	os.Exit(m.Run())
}

// Helpers
func createTestUser(t *testing.T, username, email, password string, role v1_models.UserType, verified bool) uuid.UUID {
	db := database.GetDB()
	userID := uuid.New()
	hashed, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	var studentEmail *string
	if strings.HasSuffix(strings.ToLower(email), "@student.sust.edu") {
		studentEmail = &email
		verified = true
	}

	query := `
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
	`
	_, err := db.Exec(query, userID, role, "Test User "+username, username, string(hashed), studentEmail, email, verified)
	if err != nil {
		t.Fatalf("failed to insert test user: %v", err)
	}
	return userID
}

func createMultipartRequest(t *testing.T, studentID string, fileFieldName string, fileName string, fileContent []byte) (bytes.Buffer, string) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	// Add student_id field
	err := w.WriteField("student_id", studentID)
	if err != nil {
		t.Fatalf("failed to write multipart field student_id: %v", err)
	}

	// Add file field with proper content type headers
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fileFieldName, fileName)}
	h["Content-Type"] = []string{"image/png"} // Must be image/ for validation
	fw, err := w.CreatePart(h)
	if err != nil {
		t.Fatalf("failed to create multipart form part: %v", err)
	}
	_, err = fw.Write(fileContent)
	if err != nil {
		t.Fatalf("failed to write multipart form file content: %v", err)
	}

	w.Close()
	return b, w.FormDataContentType()
}

func TestMeRoutes(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Unauthenticated Request
	r := gin.New()
	r.GET("/me", v1_middlewares.RequireAuth(), V1GetMeController)

	req, _ := http.NewRequest("GET", "/me", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", w.Code)
	}

	// Create a user and session
	userID := createTestUser(t, "meuser", "me@student.sust.edu", "password123", v1_models.UserTypeStudent, true)
	session, err := services.CreateSession(userID, "TestAgent", "127.0.0.1")
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	// 2. GET /me (Authenticated)
	req2, _ := http.NewRequest("GET", "/me", nil)
	req2.Header.Set("Authorization", "Bearer "+session.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	var resp v1_models.StatusResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &resp)
	if !resp.Success {
		t.Errorf("expected resp.Success to be true")
	}

	profile := resp.Data.(map[string]interface{})
	if profile["username"] != "meuser" {
		t.Errorf("expected username 'meuser', got %v", profile["username"])
	}
	if profile["verified"] != true {
		t.Errorf("expected verified true")
	}

	// 3. PUT /me (Update details)
	r.PUT("/me", v1_middlewares.RequireAuth(), V1UpdateMeController)

	updatePayload := UpdateMeRequest{
		FullName: "Updated Name",
		Email:    "newemail@gmail.com", // Changing to non-student email should mark as unverified
	}
	body, _ := json.Marshal(updatePayload)
	req3, _ := http.NewRequest("PUT", "/me", bytes.NewBuffer(body))
	req3.Header.Set("Authorization", "Bearer "+session.Token)
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	var updateResp v1_models.StatusResponse
	_ = json.Unmarshal(w3.Body.Bytes(), &updateResp)
	updatedProfile := updateResp.Data.(map[string]interface{})

	if updatedProfile["full_name"] != "Updated Name" {
		t.Errorf("expected full_name 'Updated Name', got %v", updatedProfile["full_name"])
	}
	if updatedProfile["verified"] != false {
		t.Errorf("expected verified to become false for gmail domain")
	}

	// 4. DELETE /me (Delete account)
	r.DELETE("/me", v1_middlewares.RequireAuth(), V1DeleteMeController)

	req4, _ := http.NewRequest("DELETE", "/me", nil)
	req4.Header.Set("Authorization", "Bearer "+session.Token)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w4.Code)
	}

	// Check user is deleted
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE id = $1`, userID)
	if count != 0 {
		t.Errorf("user was not deleted from database")
	}
}

func TestAdminCRUD(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create student user and admin user
	studentID := createTestUser(t, "studentrbac", "studentrbac@student.sust.edu", "password123", v1_models.UserTypeStudent, true)
	adminID := createTestUser(t, "adminrbac", "admin@sustoj.org", "adminpassword", v1_models.UserTypeAdmin, true)

	studentSession, _ := services.CreateSession(studentID, "Agent", "127.0.0.1")
	adminSession, _ := services.CreateSession(adminID, "Agent", "127.0.0.1")

	r := gin.New()
	adminGroup := r.Group("/users")
	adminGroup.Use(v1_middlewares.RequireAuth())
	adminGroup.Use(v1_middlewares.RequireRoles(v1_models.UserTypeAdmin))
	{
		adminGroup.GET("", V1ListUsersController)
		adminGroup.POST("", V1CreateUserController)
		adminGroup.GET("/:id", V1GetUserByIDController)
		adminGroup.PUT("/:id", V1UpdateUserController)
		adminGroup.DELETE("/:id", V1DeleteUserController)
	}

	// 1. Test student role access to admin route (should be 403 Forbidden)
	req1, _ := http.NewRequest("GET", "/users", nil)
	req1.Header.Set("Authorization", "Bearer "+studentSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for student accessing list, got %d", w1.Code)
	}

	// 2. Admin list users
	req2, _ := http.NewRequest("GET", "/users", nil)
	req2.Header.Set("Authorization", "Bearer "+adminSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for admin, got %d", w2.Code)
	}

	var listResp v1_models.StatusResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &listResp)
	listData := listResp.Data.(map[string]interface{})
	total := int(listData["total"].(float64))
	if total != 2 {
		t.Errorf("expected 2 users total, got %d", total)
	}

	// 3. Admin create a problem setter user
	verifiedTrue := true
	createUserPayload := AdminCreateUserRequest{
		Username: "setter1",
		Email:    "setter@sust.edu",
		Password: "setterpassword",
		FullName: "Sust Problem Setter",
		Type:     v1_models.UserTypeProblemSetter,
		Verified: &verifiedTrue,
	}
	body, _ := json.Marshal(createUserPayload)
	req3, _ := http.NewRequest("POST", "/users", bytes.NewBuffer(body))
	req3.Header.Set("Authorization", "Bearer "+adminSession.Token)
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for admin creating user, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w3.Body.Bytes(), &createResp)
	createdUser := createResp.Data.(map[string]interface{})
	createdID := createdUser["id"].(string)

	// 4. Admin update user type to admin
	verifiedFalse := false
	updateUserPayload := AdminUpdateUserRequest{
		Email:    "setter@sust.edu",
		FullName: "Setter Promoted to Admin",
		Type:     v1_models.UserTypeAdmin,
		Verified: &verifiedFalse,
	}
	body2, _ := json.Marshal(updateUserPayload)
	req4, _ := http.NewRequest("PUT", fmt.Sprintf("/users/%s", createdID), bytes.NewBuffer(body2))
	req4.Header.Set("Authorization", "Bearer "+adminSession.Token)
	req4.Header.Set("Content-Type", "application/json")
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for admin update, got %d. Body: %s", w4.Code, w4.Body.String())
	}

	// 5. Admin delete user
	req5, _ := http.NewRequest("DELETE", fmt.Sprintf("/users/%s", createdID), nil)
	req5.Header.Set("Authorization", "Bearer "+adminSession.Token)
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)

	if w5.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for admin delete, got %d", w5.Code)
	}
}

func TestManualVerificationFlow(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ManualVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create unverified student user and admin user
	studentID := createTestUser(t, "studentmanual", "student@gmail.com", "password123", v1_models.UserTypeStudent, false)
	adminID := createTestUser(t, "adminmanual", "admin@sustoj.org", "adminpassword", v1_models.UserTypeAdmin, true)

	studentSession, _ := services.CreateSession(studentID, "Agent", "127.0.0.1")
	adminSession, _ := services.CreateSession(adminID, "Agent", "127.0.0.1")

	// Set up router group with custom simple require auth
	r := gin.New()
	authMiddleware := func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		token := authHeader[len("Bearer "):]
		session, err := services.VerifySession(token)
		if err != nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		var u v1_models.User
		err = db.Get(&u, `SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at FROM "sustoj"."Users" WHERE id = $1`, session.UserID)
		if err != nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set("current_user", u)
		c.Next()
	}

	r.POST("/verify-manual", authMiddleware, V1SubmitManualVerificationController)
	r.GET("/verify-manual", authMiddleware, V1GetMyManualVerificationController)
	r.GET("/admin/verify-manual", authMiddleware, V1AdminListPendingVerificationsController)
	r.PUT("/admin/verify-manual/:id", authMiddleware, V1AdminReviewVerificationController)

	// 1. Submit Manual Verification Request
	dummyPNG := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82")
	body, contentType := createMultipartRequest(t, "2018331000", "id_card_photo", "student_id.png", dummyPNG)

	req1, _ := http.NewRequest("POST", "/verify-manual", &body)
	req1.Header.Set("Content-Type", contentType)
	req1.Header.Set("Authorization", "Bearer "+studentSession.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	var submitResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &submitResp)
	if !submitResp.Success {
		t.Fatalf("expected submitResp success true")
	}

	createdVerificationMap := submitResp.Data.(map[string]interface{})
	verificationID := createdVerificationMap["id"].(string)

	// Verify status in DB is 'pending'
	var vRecord v1_models.ManualVerification
	err := db.Get(&vRecord, `SELECT id, user_id, status FROM "sustoj"."ManualVerifications" WHERE id = $1`, verificationID)
	if err != nil {
		t.Fatalf("failed to query manual verification record: %v", err)
	}

	if vRecord.Status != "pending" {
		t.Errorf("expected verification status 'pending', got '%s'", vRecord.Status)
	}

	// 2. Admin Lists Pending Verifications
	req2, _ := http.NewRequest("GET", "/admin/verify-manual", nil)
	req2.Header.Set("Authorization", "Bearer "+adminSession.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for admin list, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	var listResp v1_models.StatusResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &listResp)
	listData := listResp.Data.([]interface{})
	if len(listData) != 1 {
		t.Errorf("expected 1 pending verification in list, got %d", len(listData))
	}

	// 3. Admin Reviews & Approves Verification Request
	reviewReqBody, _ := json.Marshal(ReviewVerificationRequest{
		Status: "approved",
	})
	req3, _ := http.NewRequest("PUT", fmt.Sprintf("/admin/verify-manual/%s", verificationID), bytes.NewBuffer(reviewReqBody))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+adminSession.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK for admin approval, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	// Verify DB state: Verification status is approved & User is verified = true
	var vRecordAfter v1_models.ManualVerification
	_ = db.Get(&vRecordAfter, `SELECT status FROM "sustoj"."ManualVerifications" WHERE id = $1`, verificationID)
	if vRecordAfter.Status != "approved" {
		t.Errorf("expected verification status to be 'approved', got '%s'", vRecordAfter.Status)
	}

	var studentUser v1_models.User
	_ = db.Get(&studentUser, `SELECT verified FROM "sustoj"."Users" WHERE id = $1`, studentID)
	if !studentUser.Verified {
		t.Errorf("expected student to be verified = true after admin approval")
	}
}
