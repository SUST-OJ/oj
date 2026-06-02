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
	"sust-oj/back/testhelpers"
	"testing"
	"time"

	"sust-oj/back/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)


// Setup test environment
func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	testhelpers.Setup()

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
func cleanDatabase(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ManualVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."PasswordResets"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users" WHERE id != 'de1e7ed0-0000-0000-0000-000000000000'`)
}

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

	// 3. PUT /me (Update full_name only — email changes are a separate OTP flow)
	r.PUT("/me", v1_middlewares.RequireAuth(), V1UpdateMeController)

	updatePayload := UpdateMeRequest{
		FullName: "Updated Name",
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

	// 4. DELETE /me (Delete account)
	r.DELETE("/me", v1_middlewares.RequireAuth(), V1DeleteMeController)

	deletePayload := DeleteMeRequest{
		Password: "password123",
	}
	deleteBody, _ := json.Marshal(deletePayload)
	req4, _ := http.NewRequest("DELETE", "/me", bytes.NewBuffer(deleteBody))
	req4.Header.Set("Authorization", "Bearer "+session.Token)
	req4.Header.Set("Content-Type", "application/json")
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
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ManualVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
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

func TestConfirmEmailChangeRevokesOtherSessions(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Create a test user
	userID := createTestUser(t, "emailchanger", "oldemail@gmail.com", "password123", v1_models.UserTypeStudent, true)

	// 2. Create 3 distinct sessions (representing 3 logged-in devices)
	sessionA, err := services.CreateSession(userID, "DeviceA", "127.0.0.1")
	if err != nil {
		t.Fatalf("failed to create session A: %v", err)
	}
	sessionB, err := services.CreateSession(userID, "DeviceB", "127.0.0.2")
	if err != nil {
		t.Fatalf("failed to create session B: %v", err)
	}
	sessionC, err := services.CreateSession(userID, "DeviceC", "127.0.0.3")
	if err != nil {
		t.Fatalf("failed to create session C: %v", err)
	}

	// 3. Insert a valid OTP into EmailVerifications table
	newEmail := "newemail@gmail.com"
	otp := "123456"
	verificationID := uuid.New()
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	createdAt := time.Now().UTC()

	_, err = db.Exec(
		`INSERT INTO "sustoj"."EmailVerifications" (id, email, otp, purpose, expires_at, used, created_at, user_id)
		 VALUES ($1, $2, $3, 'email_change', $4, false, $5, $6)`,
		verificationID, strings.ToLower(newEmail), hashOTP(otp), expiresAt, createdAt, userID,
	)
	if err != nil {
		t.Fatalf("failed to insert mock email verification: %v", err)
	}

	// 4. Set up Router with auth middleware and confirm email change controller
	r := gin.New()
	r.PUT("/me/email", v1_middlewares.RequireAuth(), V1ConfirmEmailChangeController)

	// We want to test when revoke_other_sessions is true.
	// 5. Perform the request using Session A (Device A) with revoke_other_sessions: true
	revokeTrue := true
	confirmReq := ConfirmEmailChangeRequest{
		Email:               newEmail,
		Password:            "password123",
		OTP:                 otp,
		RevokeOtherSessions: &revokeTrue,
	}

	body, _ := json.Marshal(confirmReq)
	req, _ := http.NewRequest("PUT", "/me/email", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+sessionA.Token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Verify the email in the DB has changed
	var updatedUser v1_models.User
	err = db.Get(&updatedUser, `SELECT email FROM "sustoj"."Users" WHERE id = $1`, userID)
	if err != nil {
		t.Fatalf("failed to query updated user: %v", err)
	}
	if updatedUser.Email != strings.ToLower(newEmail) {
		t.Errorf("expected email to be %s, got %s", strings.ToLower(newEmail), updatedUser.Email)
	}

	// Verify that Session A is still active and valid in the DB
	_, err = services.VerifySession(sessionA.Token)
	if err != nil {
		t.Errorf("expected Session A to remain valid, but got error: %v", err)
	}

	// Verify that Session B and Session C are revoked (should return ErrSessionNotFound)
	_, err = services.VerifySession(sessionB.Token)
	if err == nil {
		t.Errorf("expected Session B to be revoked, but it is still valid")
	}
	_, err = services.VerifySession(sessionC.Token)
	if err == nil {
		t.Errorf("expected Session C to be revoked, but it is still valid")
	}
}

func TestConfirmEmailChangeKeepsOtherSessions(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Create a test user
	userID := createTestUser(t, "emailchanger2", "oldemail2@gmail.com", "password123", v1_models.UserTypeStudent, true)

	// 2. Create 2 distinct sessions
	sessionA, err := services.CreateSession(userID, "DeviceA", "127.0.0.1")
	if err != nil {
		t.Fatalf("failed to create session A: %v", err)
	}
	sessionB, err := services.CreateSession(userID, "DeviceB", "127.0.0.2")
	if err != nil {
		t.Fatalf("failed to create session B: %v", err)
	}

	// 3. Insert a valid OTP
	newEmail := "newemail2@gmail.com"
	otp := "123456"
	verificationID := uuid.New()
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	createdAt := time.Now().UTC()

	_, err = db.Exec(
		`INSERT INTO "sustoj"."EmailVerifications" (id, email, otp, purpose, expires_at, used, created_at, user_id)
		 VALUES ($1, $2, $3, 'email_change', $4, false, $5, $6)`,
		verificationID, strings.ToLower(newEmail), hashOTP(otp), expiresAt, createdAt, userID,
	)
	if err != nil {
		t.Fatalf("failed to insert mock email verification: %v", err)
	}

	// 4. Set up Router
	r := gin.New()
	r.PUT("/me/email", v1_middlewares.RequireAuth(), V1ConfirmEmailChangeController)

	// 5. Perform request with revoke_other_sessions: false
	revokeFalse := false
	confirmReq := ConfirmEmailChangeRequest{
		Email:               newEmail,
		Password:            "password123",
		OTP:                 otp,
		RevokeOtherSessions: &revokeFalse,
	}

	body, _ := json.Marshal(confirmReq)
	req, _ := http.NewRequest("PUT", "/me/email", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+sessionA.Token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Verify both sessions remain valid in the DB
	_, err = services.VerifySession(sessionA.Token)
	if err != nil {
		t.Errorf("expected Session A to remain valid, but got error: %v", err)
	}
	_, err = services.VerifySession(sessionB.Token)
	if err != nil {
		t.Errorf("expected Session B to remain valid, but got error: %v", err)
	}
}

func TestDeleteUserWithSubmissions(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ManualVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users" WHERE id != 'de1e7ed0-0000-0000-0000-000000000000'`)

	// Ensure the ghost user exists in the test DB for the duration of this test
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ('de1e7ed0-0000-0000-0000-000000000000', 'student', 'Deleted User', 'deleted_user', '', NULL, 'deleted@sustoj.org', true, now(), now())
		ON CONFLICT (id) DO NOTHING
	`)
	if err != nil {
		t.Fatalf("failed to insert ghost user in test DB: %v", err)
	}

	// 1. Create a problem
	problemID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, $3, 256.0, 1.0, '{}', 'published', now(), now())
	`, problemID, "A+B", "Add two integers")
	if err != nil {
		t.Fatalf("failed to insert problem: %v", err)
	}

	// 2. Create student user
	userID := createTestUser(t, "deletemeuser", "deleteme@gmail.com", "password123", v1_models.UserTypeStudent, true)
	session, _ := services.CreateSession(userID, "Agent", "127.0.0.1")

	// 3. Create a submission under that user
	submissionID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
		VALUES ($1, $2, $3, 'cpp', 'PENDING', 'Queued', NULL, NULL, now(), $4)
	`, submissionID, problemID, "#include <iostream>\n", userID)
	if err != nil {
		t.Fatalf("failed to insert submission: %v", err)
	}

	// 4. Set up Router
	r := gin.New()
	r.DELETE("/me", v1_middlewares.RequireAuth(), V1DeleteMeController)

	// 5. Delete user
	deletePayload := DeleteMeRequest{
		Password: "password123",
	}
	deleteBody, _ := json.Marshal(deletePayload)
	req, _ := http.NewRequest("DELETE", "/me", bytes.NewBuffer(deleteBody))
	req.Header.Set("Authorization", "Bearer "+session.Token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w.Code, w.Body.String())
	}

	// 6. Verify user is deleted
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE id = $1`, userID)
	if count != 0 {
		t.Errorf("user was not deleted from database")
	}

	// 7. Verify submission is reassigned to the ghost user
	var authorID uuid.UUID
	err = db.Get(&authorID, `SELECT author_id FROM "sustoj"."Submissions" WHERE id = $1`, submissionID)
	if err != nil {
		t.Fatalf("failed to query submission: %v", err)
	}
	expectedGhostID, _ := uuid.Parse("de1e7ed0-0000-0000-0000-000000000000")
	if authorID != expectedGhostID {
		t.Errorf("expected submission author_id to be %v, got %v", expectedGhostID, authorID)
	}
}

func TestEmailChangeOTPNotBoundToUserVulnerability(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Create two users
	userAID := uuid.New()
	userBID := uuid.New()
	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, email, verified, created_at, updated_at)
		VALUES 
		($1, 'student', 'User A', 'usera', $3, 'usera@gmail.com', true, now(), now()),
		($2, 'student', 'User B', 'userb', $3, 'userb@gmail.com', true, now(), now())
	`, userAID, userBID, string(hashedPassword))
	if err != nil {
		t.Fatalf("failed to insert test users: %v", err)
	}

	// Create sessions
	sessionA, _ := services.CreateSession(userAID, "DeviceA", "127.0.0.1")
	sessionB, _ := services.CreateSession(userBID, "DeviceB", "127.0.0.2")

	// 2. User A requests email change OTP to newemail@gmail.com
	r := gin.New()
	r.POST("/me/email/otp", v1_middlewares.RequireAuth(), V1RequestEmailChangeOTPController)
	r.PUT("/me/email", v1_middlewares.RequireAuth(), V1ConfirmEmailChangeController)

	otpReq, _ := json.Marshal(RequestEmailChangeOTPRequest{
		Email:    "newemail@gmail.com",
		Password: "password123",
	})
	req1, _ := http.NewRequest("POST", "/me/email/otp", bytes.NewBuffer(otpReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+sessionA.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// Get raw OTP from mock email service
	rawOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("newemail@gmail.com", "email_change")
	if rawOTP == "" {
		t.Fatalf("failed to get OTP from mock email service")
	}

	// 3. User B tries to confirm change to newemail@gmail.com using User A's OTP
	revokeTrue := true
	confirmReq := ConfirmEmailChangeRequest{
		Email:               "newemail@gmail.com",
		Password:            "password123",
		OTP:                 rawOTP,
		RevokeOtherSessions: &revokeTrue,
	}
	body, _ := json.Marshal(confirmReq)
	req2, _ := http.NewRequest("PUT", "/me/email", bytes.NewBuffer(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+sessionB.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	// User B's confirmation must fail (should return 400 Bad Request)
	if w2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for User B verifying User A's OTP, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	// 4. User A confirms change to newemail@gmail.com (should succeed)
	req3, _ := http.NewRequest("PUT", "/me/email", bytes.NewBuffer(body))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+sessionA.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Errorf("expected 200 OK for User A confirming email change, got %d. Body: %s", w3.Code, w3.Body.String())
	}
}

func TestDeleteMePasswordFailure(t *testing.T) {
	cleanDatabase(t)

	userID := createTestUser(t, "deletemefail_user", "deletemefail@gmail.com", "password123", v1_models.UserTypeStudent, true)
	session, _ := services.CreateSession(userID, "Agent", "127.0.0.1")

	r := gin.New()
	r.DELETE("/me", v1_middlewares.RequireAuth(), V1DeleteMeController)

	// Attempt deletion with wrong password
	deletePayload := DeleteMeRequest{
		Password: "wrongpassword",
	}
	deleteBody, _ := json.Marshal(deletePayload)
	req, _ := http.NewRequest("DELETE", "/me", bytes.NewBuffer(deleteBody))
	req.Header.Set("Authorization", "Bearer "+session.Token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized for incorrect password, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Verify user still exists
	db := database.GetDB()
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE id = $1`, userID)
	if count != 1 {
		t.Errorf("expected user to still exist in database, count: %d", count)
	}
}

func TestEmailChangeConflict(t *testing.T) {
	cleanDatabase(t)

	// Create user A and user B
	userAID := createTestUser(t, "usera_conflict", "usera_conflict@gmail.com", "password123", v1_models.UserTypeStudent, true)
	_ = createTestUser(t, "userb_conflict", "userb_conflict@gmail.com", "password123", v1_models.UserTypeStudent, true)

	sessionA, _ := services.CreateSession(userAID, "Agent", "127.0.0.1")

	r := gin.New()
	r.POST("/me/email/otp", v1_middlewares.RequireAuth(), V1RequestEmailChangeOTPController)

	// User A requests email change to User B's email: userb_conflict@gmail.com
	otpReq, _ := json.Marshal(RequestEmailChangeOTPRequest{
		Email:    "userb_conflict@gmail.com",
		Password: "password123",
	})
	req1, _ := http.NewRequest("POST", "/me/email/otp", bytes.NewBuffer(otpReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+sessionA.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for email change to an existing email on OTP request, got %d. Body: %s", w1.Code, w1.Body.String())
	}
}

func TestAdminUniquenessConflicts(t *testing.T) {
	cleanDatabase(t)

	// Create an admin, user1 and user2
	adminID := createTestUser(t, "adminuser_conflict", "admin@sustoj.org", "adminpassword", v1_models.UserTypeAdmin, true)
	user1ID := createTestUser(t, "userone_conflict", "userone@gmail.com", "password123", v1_models.UserTypeStudent, true)
	_ = createTestUser(t, "usertwo_conflict", "usertwo@gmail.com", "password123", v1_models.UserTypeStudent, true)

	adminSession, _ := services.CreateSession(adminID, "Agent", "127.0.0.1")

	r := gin.New()
	adminGroup := r.Group("/users")
	adminGroup.Use(v1_middlewares.RequireAuth())
	adminGroup.Use(v1_middlewares.RequireRoles(v1_models.UserTypeAdmin))
	{
		adminGroup.POST("", V1CreateUserController)
		adminGroup.PUT("/:id", V1UpdateUserController)
	}

	// 1. Admin Create with existing username
	verifiedTrue := true
	createUserPayload := AdminCreateUserRequest{
		Username: "userone_conflict", // Existing
		Email:    "newuser@gmail.com",
		Password: "newpassword",
		FullName: "New User",
		Type:     v1_models.UserTypeStudent,
		Verified: &verifiedTrue,
	}
	body, _ := json.Marshal(createUserPayload)
	req1, _ := http.NewRequest("POST", "/users", bytes.NewBuffer(body))
	req1.Header.Set("Authorization", "Bearer "+adminSession.Token)
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for admin create user with existing username, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// 2. Admin Create with existing email
	createUserPayload2 := AdminCreateUserRequest{
		Username: "newuser",
		Email:    "userone@gmail.com", // Existing
		Password: "newpassword",
		FullName: "New User",
		Type:     v1_models.UserTypeStudent,
		Verified: &verifiedTrue,
	}
	body2, _ := json.Marshal(createUserPayload2)
	req2, _ := http.NewRequest("POST", "/users", bytes.NewBuffer(body2))
	req2.Header.Set("Authorization", "Bearer "+adminSession.Token)
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for admin create user with existing email, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	// 3. Admin Update with existing email of another user
	updateUserPayload := AdminUpdateUserRequest{
		Email:    "usertwo@gmail.com", // Existing under user2
		FullName: "User One Updated",
		Type:     v1_models.UserTypeStudent,
		Verified: &verifiedTrue,
	}
	body3, _ := json.Marshal(updateUserPayload)
	req3, _ := http.NewRequest("PUT", fmt.Sprintf("/users/%s", user1ID), bytes.NewBuffer(body3))
	req3.Header.Set("Authorization", "Bearer "+adminSession.Token)
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for admin update user to existing email, got %d. Body: %s", w3.Code, w3.Body.String())
	}
}



