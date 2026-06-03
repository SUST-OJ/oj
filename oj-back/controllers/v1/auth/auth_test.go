package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"sust-oj/back/testhelpers"
	v1_middlewares "sust-oj/back/middlewares/v1"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Setup test environment
func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	testhelpers.Setup()

	// Clean database tables for testing
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."PasswordResets"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ManualVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	os.Exit(m.Run())
}

func TestSignupFlowWithOTP(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	r := gin.New()
	r.POST("/signup/otp", V1RequestSignupOTPController)
	r.POST("/signup", V1SignupController)

	// 1. Request Signup OTP
	otpReqBody, _ := json.Marshal(SignupOTPRequest{
		Email: "student@gmail.com",
	})
	req1, _ := http.NewRequest("POST", "/signup/otp", bytes.NewBuffer(otpReqBody))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// Fetch OTP from database
	var otpRecord v1_models.EmailVerification
	err := db.Get(&otpRecord, `SELECT id, otp FROM "sustoj"."EmailVerifications" WHERE email = $1 AND purpose = 'signup'`, "student@gmail.com")
	if err != nil {
		t.Fatalf("failed to query signup OTP from database: %v", err)
	}

	rawOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("student@gmail.com", "signup")

	// 2. Complete Signup with OTP
	signupReqBody, _ := json.Marshal(SignupRequest{
		Username: "studentotp",
		Email:    "student@gmail.com",
		Password: "password123",
		FullName: "Sust Student",
		OTP:      rawOTP,
	})
	req2, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(signupReqBody))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	var resp v1_models.StatusResponse
	_ = json.Unmarshal(w2.Body.Bytes(), &resp)
	if !resp.Success {
		t.Fatalf("expected response success to be true")
	}

	// Verify DB entry is unverified (verified = false) since it signed up with personal email
	var user v1_models.User
	err = db.Get(&user, `SELECT id, verified, student_email, email FROM "sustoj"."Users" WHERE username = $1`, "studentotp")
	if err != nil {
		t.Fatalf("failed to query user from database: %v", err)
	}

	if user.Verified {
		t.Errorf("expected student to be unverified initially, but verified=true")
	}
	if user.StudentEmail != nil {
		t.Errorf("expected student_email to be NULL, got %v", *user.StudentEmail)
	}
}

func TestSigninAndSignoutAndStudentVerification(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Register unverified user via OTP
	r := gin.New()
	r.POST("/signup/otp", V1RequestSignupOTPController)
	r.POST("/signup", V1SignupController)
	r.POST("/signin", V1SigninController)
	r.POST("/signout", V1SignoutController)

	// Auth Group
	authGroup := r.Group("")
	// Set dummy context user for tests or use RequireAuth middleware
	// We want to test verification routes so we use a real session
	// Let's manually register RequireAuth middleware
	authGroup.Use(func(c *gin.Context) {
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
	})
	authGroup.POST("/verify-student/otp", V1RequestStudentVerificationOTPController)
	authGroup.POST("/verify-student/verify", V1VerifyStudentEmailController)

	// Signup
	otpReqBody, _ := json.Marshal(SignupOTPRequest{
		Email: "student2@gmail.com",
	})
	req1, _ := http.NewRequest("POST", "/signup/otp", bytes.NewBuffer(otpReqBody))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	rawSignupOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("student2@gmail.com", "signup")

	signupReqBody, _ := json.Marshal(SignupRequest{
		Username: "studentotp2",
		Email:    "student2@gmail.com",
		Password: "password123",
		FullName: "Sust Student 2",
		OTP:      rawSignupOTP,
	})
	req2, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(signupReqBody))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	// Signin (should work even if verified = false)
	signinPayload := SigninRequest{
		UsernameOrEmail: "studentotp2",
		Password:        "password123",
	}
	body2, _ := json.Marshal(signinPayload)
	req3, _ := http.NewRequest("POST", "/signin", bytes.NewBuffer(body2))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("User-Agent", "Go-Test-Agent")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	var resp v1_models.StatusResponse
	_ = json.Unmarshal(w3.Body.Bytes(), &resp)
	dataMap := resp.Data.(map[string]interface{})
	token := dataMap["token"].(string)

	// 2. Request Student Email Verification OTP
	studentOTPReq, _ := json.Marshal(RequestStudentOTPRequest{
		StudentEmail: "myemail@student.sust.edu",
	})
	req4, _ := http.NewRequest("POST", "/verify-student/otp", bytes.NewBuffer(studentOTPReq))
	req4.Header.Set("Content-Type", "application/json")
	req4.Header.Set("Authorization", "Bearer "+token)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w4.Code, w4.Body.String())
	}

	// Fetch student verification OTP
	var studentOTP v1_models.EmailVerification
	err := db.Get(&studentOTP, `SELECT id, otp FROM "sustoj"."EmailVerifications" WHERE email = $1 AND purpose = 'student_verification'`, "myemail@student.sust.edu")
	if err != nil {
		t.Fatalf("failed to query student verification OTP: %v", err)
	}

	rawStudentOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("myemail@student.sust.edu", "student_verification")

	// 3. Verify Student Email Verification OTP
	verifyReq, _ := json.Marshal(VerifyStudentOTPRequest{
		StudentEmail: "myemail@student.sust.edu",
		OTP:          rawStudentOTP,
	})
	req5, _ := http.NewRequest("POST", "/verify-student/verify", bytes.NewBuffer(verifyReq))
	req5.Header.Set("Content-Type", "application/json")
	req5.Header.Set("Authorization", "Bearer "+token)
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)

	if w5.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w5.Code, w5.Body.String())
	}

	// Check DB that user is now verified with student email linked
	var user v1_models.User
	err = db.Get(&user, `SELECT verified, student_email FROM "sustoj"."Users" WHERE username = $1`, "studentotp2")
	if err != nil {
		t.Fatalf("failed to query user: %v", err)
	}

	if !user.Verified {
		t.Errorf("expected user to be verified after student OTP verification")
	}
	if user.StudentEmail == nil || *user.StudentEmail != "myemail@student.sust.edu" {
		t.Errorf("expected student email to be myemail@student.sust.edu, got %v", user.StudentEmail)
	}
}

func TestStudentVerificationOTPNotBoundToUserVulnerability(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."SubmissionTestcase"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Submissions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Testcases"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Set up Router with auth middleware
	r := gin.New()
	authGroup := r.Group("", v1_middlewares.RequireAuth())
	authGroup.POST("/verify-student/otp", V1RequestStudentVerificationOTPController)
	authGroup.POST("/verify-student/verify", V1VerifyStudentEmailController)

	userAID := uuid.New()
	userBID := uuid.New()
	hashedPassword, _ := services.HashPassword("password123")
	
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, email, verified, created_at, updated_at)
		VALUES 
		($1, 'student', 'User A', 'usera', $3, 'usera@gmail.com', false, now(), now()),
		($2, 'student', 'User B', 'userb', $3, 'userb@gmail.com', false, now(), now())
	`, userAID, userBID, hashedPassword)
	if err != nil {
		t.Fatalf("failed to insert test users: %v", err)
	}

	// Create sessions
	sessionA, _ := services.CreateSession(userAID, "DeviceA", "127.0.0.1")
	sessionB, _ := services.CreateSession(userBID, "DeviceB", "127.0.0.2")

	// 2. User A requests student verification OTP
	otpReq, _ := json.Marshal(RequestStudentOTPRequest{
		StudentEmail: "usera@student.sust.edu",
	})
	req1, _ := http.NewRequest("POST", "/verify-student/otp", bytes.NewBuffer(otpReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+sessionA.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// Get raw OTP from mock email service
	rawOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("usera@student.sust.edu", "student_verification")
	if rawOTP == "" {
		t.Fatalf("failed to get OTP from mock email service")
	}

	// 3. User B tries to verify User A's student email using User A's OTP
	verifyReq, _ := json.Marshal(VerifyStudentOTPRequest{
		StudentEmail: "usera@student.sust.edu",
		OTP:          rawOTP,
	})
	req2, _ := http.NewRequest("POST", "/verify-student/verify", bytes.NewBuffer(verifyReq))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+sessionB.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	// User B's verification must fail (should return 400 Bad Request)
	if w2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for User B verifying User A's OTP, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	// 4. User A verifies their own student email using the same OTP (should succeed)
	req3, _ := http.NewRequest("POST", "/verify-student/verify", bytes.NewBuffer(verifyReq))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+sessionA.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Errorf("expected 200 OK for User A verifying their own OTP, got %d. Body: %s", w3.Code, w3.Body.String())
	}
}

func TestPasswordResetFlow(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."PasswordResets"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create user via OTP
	r := gin.New()
	r.POST("/signup/otp", V1RequestSignupOTPController)
	r.POST("/signup", V1SignupController)
	r.POST("/signin", V1SigninController)
	r.POST("/password-reset/otp", V1RequestPasswordResetOTPController)
	r.POST("/password-reset/reset", V1ResetPasswordController)

	// Signup
	otpReqBody, _ := json.Marshal(SignupOTPRequest{
		Email: "reset@gmail.com",
	})
	req1, _ := http.NewRequest("POST", "/signup/otp", bytes.NewBuffer(otpReqBody))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	rawSignupOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("reset@gmail.com", "signup")

	signupReqBody, _ := json.Marshal(SignupRequest{
		Username: "resetuser",
		Email:    "reset@gmail.com",
		Password: "oldpassword",
		FullName: "Reset User",
		OTP:      rawSignupOTP,
	})
	req2, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(signupReqBody))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	// Signin to establish session
	signinPayload := SigninRequest{
		UsernameOrEmail: "resetuser",
		Password:        "oldpassword",
	}
	body2, _ := json.Marshal(signinPayload)
	req3, _ := http.NewRequest("POST", "/signin", bytes.NewBuffer(body2))
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	var signinResp v1_models.StatusResponse
	_ = json.Unmarshal(w3.Body.Bytes(), &signinResp)
	token := signinResp.Data.(map[string]interface{})["token"].(string)

	// Request Password Reset OTP
	otpPayload := RequestOTPRequest{
		Email: "reset@gmail.com",
	}
	body3, _ := json.Marshal(otpPayload)
	req4, _ := http.NewRequest("POST", "/password-reset/otp", bytes.NewBuffer(body3))
	req4.Header.Set("Content-Type", "application/json")
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w4.Code, w4.Body.String())
	}

	// Fetch OTP from database
	var otpRecord v1_models.PasswordReset
	err := db.Get(&otpRecord, `SELECT id, otp FROM "sustoj"."PasswordResets" WHERE email = $1 AND used = false`, "reset@gmail.com")
	if err != nil {
		t.Fatalf("failed to query OTP: %v", err)
	}

	rawResetOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("reset@gmail.com", "password_reset")

	// Reset Password
	resetPayload := ResetPasswordRequest{
		Email:    "reset@gmail.com",
		OTP:      rawResetOTP,
		Password: "newpassword123",
	}
	body4, _ := json.Marshal(resetPayload)
	req5, _ := http.NewRequest("POST", "/password-reset/reset", bytes.NewBuffer(body4))
	req5.Header.Set("Content-Type", "application/json")
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)

	if w5.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w5.Code, w5.Body.String())
	}

	// Verify all user sessions were revoked
	_, err = services.VerifySession(token)
	if err == nil {
		t.Errorf("expected user sessions to be revoked on password reset")
	}
}

func TestPasswordResetOTPBruteForceLockout(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."PasswordResets"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Create a user
	userID := uuid.New()
	hashed, _ := services.HashPassword("password123")
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, 'student', 'Test User', 'bfreset', $2, NULL, 'bfreset@gmail.com', true, now(), now())
	`, userID, hashed)
	if err != nil {
		t.Fatalf("failed to insert user: %v", err)
	}

	// 2. Set up router
	r := gin.New()
	r.POST("/password-reset/otp", V1RequestPasswordResetOTPController)
	r.POST("/password-reset/reset", V1ResetPasswordController)

	// 3. Request Password Reset OTP
	otpReqBody, _ := json.Marshal(RequestOTPRequest{
		Email: "bfreset@gmail.com",
	})
	req1, _ := http.NewRequest("POST", "/password-reset/otp", bytes.NewBuffer(otpReqBody))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w1.Code)
	}

	// Fetch the correct OTP from database
	var otpRecord v1_models.PasswordReset
	err = db.Get(&otpRecord, `SELECT id, otp FROM "sustoj"."PasswordResets" WHERE email = 'bfreset@gmail.com' AND used = false`)
	if err != nil {
		t.Fatalf("failed to query OTP: %v", err)
	}

	// 4. Submit 5 incorrect OTP attempts
	for i := 0; i < 5; i++ {
		resetPayload := ResetPasswordRequest{
			Email:    "bfreset@gmail.com",
			OTP:      "000000", // Incorrect
			Password: "newpassword123",
		}
		body, _ := json.Marshal(resetPayload)
		req, _ := http.NewRequest("POST", "/password-reset/reset", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if i < 4 {
			if w.Code != http.StatusBadRequest {
				t.Errorf("attempt %d: expected 400 Bad Request, got %d", i+1, w.Code)
			}
		} else {
			// On the 5th attempt, the OTP is invalidated and locked out
			if w.Code != http.StatusBadRequest {
				t.Errorf("5th attempt: expected 400 Bad Request, got %d", w.Code)
			}
			// Verify response contains the lockout error message
			var resp v1_models.StatusResponse
			_ = json.Unmarshal(w.Body.Bytes(), &resp)
			if resp.Error == nil || !strings.Contains(resp.Error.Message, "Too many failed attempts") {
				t.Errorf("expected lockout error message on 5th attempt, got: %v", resp.Error)
			}
		}
	}

	// 5. Submit the correct OTP (should fail since it's locked out / marked used)
	resetPayload := ResetPasswordRequest{
		Email:    "bfreset@gmail.com",
		OTP:      otpRecord.OTP, // Correct
		Password: "newpassword123",
	}
	body, _ := json.Marshal(resetPayload)
	req, _ := http.NewRequest("POST", "/password-reset/reset", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for correct OTP post-lockout, got %d. Body: %s", w.Code, w.Body.String())
	}
}

func TestSignupOTPBruteForceLockout(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// 1. Set up router
	r := gin.New()
	r.POST("/signup/otp", V1RequestSignupOTPController)
	r.POST("/signup", V1SignupController)

	// 2. Request Signup OTP
	otpReqBody, _ := json.Marshal(SignupOTPRequest{
		Email: "bfsignup@gmail.com",
	})
	req1, _ := http.NewRequest("POST", "/signup/otp", bytes.NewBuffer(otpReqBody))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w1.Code)
	}

	// Fetch correct OTP from database
	var otpRecord v1_models.EmailVerification
	err := db.Get(&otpRecord, `SELECT id, otp FROM "sustoj"."EmailVerifications" WHERE email = 'bfsignup@gmail.com' AND purpose = 'signup' AND used = false`)
	if err != nil {
		t.Fatalf("failed to query OTP: %v", err)
	}

	rawOTP := services.CurrentEmailService.(*services.ConsoleEmailService).GetLastOTP("bfsignup@gmail.com", "signup")

	// 3. Submit 5 incorrect signup attempts
	for i := 0; i < 5; i++ {
		signupPayload := SignupRequest{
			Username: "bfsignup",
			Email:    "bfsignup@gmail.com",
			Password: "password123",
			FullName: "BF Signup",
			OTP:      "000000", // Incorrect
		}
		body, _ := json.Marshal(signupPayload)
		req, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if i < 4 {
			if w.Code != http.StatusBadRequest {
				t.Errorf("attempt %d: expected 400 Bad Request, got %d", i+1, w.Code)
			}
		} else {
			// On the 5th attempt, the OTP is invalidated and locked out
			if w.Code != http.StatusBadRequest {
				t.Errorf("5th attempt: expected 400 Bad Request, got %d", w.Code)
			}
			var resp v1_models.StatusResponse
			_ = json.Unmarshal(w.Body.Bytes(), &resp)
			if resp.Error == nil || !strings.Contains(resp.Error.Message, "Too many failed attempts") {
				t.Errorf("expected lockout error message on 5th attempt, got: %v", resp.Error)
			}
		}
	}

	// 4. Submit correct OTP (should fail due to lockout)
	signupPayload := SignupRequest{
		Username: "bfsignup",
		Email:    "bfsignup@gmail.com",
		Password: "password123",
		FullName: "BF Signup",
		OTP:      rawOTP, // Correct
	}
	body, _ := json.Marshal(signupPayload)
	req, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for correct OTP post-lockout, got %d. Body: %s", w.Code, w.Body.String())
	}
}

func TestUsernameAlphanumericValidation(t *testing.T) {
	r := gin.New()
	r.POST("/signup", V1SignupController)

	invalidUsernames := []string{
		"user name", // space
		"user!",     // exclamation
		"<script>",  // injection
		"user@123",  // special char
	}

	for _, username := range invalidUsernames {
		signupPayload := SignupRequest{
			Username: username,
			Email:    "testval@gmail.com",
			Password: "password123",
			FullName: "Test Validation",
			OTP:      "123456",
		}
		body, _ := json.Marshal(signupPayload)
		req, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for username '%s', got %d. Body: %s", username, w.Code, w.Body.String())
		}
	}
}

func TestSignupTOCTOUConflict(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."EmailVerifications"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create a user directly
	hashedPassword, _ := services.HashPassword("password123")
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, 'student', 'Existing User', 'existinguser', $2, NULL, 'existing@gmail.com', true, now(), now())
	`, uuid.New(), hashedPassword)
	if err != nil {
		t.Fatalf("failed to insert test user: %v", err)
	}

	r := gin.New()
	r.POST("/signup/otp", V1RequestSignupOTPController)
	r.POST("/signup", V1SignupController)

	// Simulate collision directly on V1SignupController
	verificationID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO "sustoj"."EmailVerifications" (id, user_id, email, otp, purpose, expires_at, used, attempts, created_at)
		VALUES ($1, NULL, 'existing@gmail.com', $2, $3, $4, false, 0, $5)
	`, verificationID, hashOTP("123456"), "signup", time.Now().Add(1*time.Hour).UTC(), time.Now().UTC())
	if err != nil {
		t.Fatalf("failed to insert manual verification: %v", err)
	}

	// Sign up with duplicate email
	signupPayload := SignupRequest{
		Username: "differentuser",
		Email:    "existing@gmail.com",
		Password: "password123",
		FullName: "Different User",
		OTP:      "123456",
	}
	body, _ := json.Marshal(signupPayload)
	req, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict, got %d. Body: %s", w.Code, w.Body.String())
	}
}

func TestCookieAuthFlow(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create test user
	userID := uuid.New()
	hashedPassword, _ := services.HashPassword("password123")
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, 'student', 'Cookie User', 'cookieuser', $2, NULL, 'cookieuser@gmail.com', true, now(), now())
	`, userID, hashedPassword)
	if err != nil {
		t.Fatalf("failed to insert test user: %v", err)
	}

	r := gin.New()
	r.POST("/signin", V1SigninController)
	
	authGroup := r.Group("", v1_middlewares.RequireAuth())
	authGroup.GET("/authenticated-route", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "success"})
	})
	authGroup.POST("/signout", V1SignoutController)

	// 1. Sign in
	signinPayload := SigninRequest{
		UsernameOrEmail: "cookieuser",
		Password:        "password123",
	}
	body, _ := json.Marshal(signinPayload)
	req1, _ := http.NewRequest("POST", "/signin", bytes.NewBuffer(body))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for signin, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	// Verify Set-Cookie header contains session_token
	setCookieHeader := w1.Header().Get("Set-Cookie")
	if setCookieHeader == "" || !strings.Contains(setCookieHeader, "session_token=") {
		t.Fatalf("expected Set-Cookie header to contain session_token, got: %s", setCookieHeader)
	}

	// Extract the cookie value
	// Format is typically: session_token=<token>; Path=/; Max-Age=604800; HttpOnly
	parts := strings.Split(setCookieHeader, ";")
	cookieKV := strings.Split(parts[0], "=")
	if len(cookieKV) != 2 || cookieKV[0] != "session_token" {
		t.Fatalf("failed to parse session_token cookie from header: %s", setCookieHeader)
	}
	tokenCookieVal := cookieKV[1]

	// 2. Access authenticated route using cookie
	req2, _ := http.NewRequest("GET", "/authenticated-route", nil)
	req2.AddCookie(&http.Cookie{
		Name:  "session_token",
		Value: tokenCookieVal,
	})
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Errorf("expected 200 OK for cookie authenticated route, got %d. Body: %s", w2.Code, w2.Body.String())
	}

	// 3. Sign out using cookie
	req3, _ := http.NewRequest("POST", "/signout", nil)
	req3.AddCookie(&http.Cookie{
		Name:  "session_token",
		Value: tokenCookieVal,
	})
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Errorf("expected 200 OK for signout via cookie, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	// Verify Set-Cookie header clears the cookie (Max-Age=-1 or Max-Age=0)
	setCookieSignout := w3.Header().Get("Set-Cookie")
	if setCookieSignout == "" || !strings.Contains(setCookieSignout, "Max-Age=0") && !strings.Contains(setCookieSignout, "Max-Age=-1") {
		t.Errorf("expected signout Set-Cookie to clear token, got: %s", setCookieSignout)
	}

	// 4. Access authenticated route again (should fail with 401 Unauthorized)
	req4, _ := http.NewRequest("GET", "/authenticated-route", nil)
	req4.AddCookie(&http.Cookie{
		Name:  "session_token",
		Value: "",
	})
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized after signout, got %d. Body: %s", w4.Code, w4.Body.String())
	}
}

func TestHeaderAuthDisallowedInNonTestMode(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create test user
	userID := uuid.New()
	hashedPassword, _ := services.HashPassword("password123")
	_, err := db.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, 'student', 'Header User', 'headeruser', $2, NULL, 'headeruser@gmail.com', true, now(), now())
	`, userID, hashedPassword)
	if err != nil {
		t.Fatalf("failed to insert test user: %v", err)
	}

	session, _ := services.CreateSession(userID, "Agent", "127.0.0.1")

	r := gin.New()
	r.GET("/authenticated-route", v1_middlewares.RequireAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "success"})
	})

	// Temporarily switch gin mode to ReleaseMode to simulate non-test mode
	originalMode := gin.Mode()
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(originalMode)

	// Attempt access with Authorization Header (should fail because it's not TestMode)
	req, _ := http.NewRequest("GET", "/authenticated-route", nil)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized for header auth in non-test mode, got %d. Body: %s", w.Code, w.Body.String())
	}
}




