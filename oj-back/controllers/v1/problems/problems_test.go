package problems

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"testing"

	"sust-oj/back/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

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

	// Clean tables
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	os.Exit(m.Run())
}

// Helper to create users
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

// Simple RequireAuth helper for router
func testRequireAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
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
		db := database.GetDB()
		var u v1_models.User
		err = db.Get(&u, `SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at FROM "sustoj"."Users" WHERE id = $1`, session.UserID)
		if err != nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set("current_user", u)
		c.Next()
	}
}

func TestProblemDraftingFlow(t *testing.T) {
	db := database.GetDB()
	_, _ = db.Exec(`DELETE FROM "sustoj"."ProblemSetters"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Problems"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Sessions"`)
	_, _ = db.Exec(`DELETE FROM "sustoj"."Users"`)

	// Create users
	setter1ID := createTestUser(t, "setter1", "setter1@sust.edu", v1_models.UserTypeProblemSetter)
	setter2ID := createTestUser(t, "setter2", "setter2@sust.edu", v1_models.UserTypeProblemSetter)
	adminID := createTestUser(t, "adminuser", "admin@sustoj.org", v1_models.UserTypeAdmin)

	setter1Session, _ := services.CreateSession(setter1ID, "Agent", "127.0.0.1")
	setter2Session, _ := services.CreateSession(setter2ID, "Agent", "127.0.0.1")
	adminSession, _ := services.CreateSession(adminID, "Agent", "127.0.0.1")

	// Set up router group
	r := gin.New()
	authMid := testRequireAuthMiddleware()

	r.POST("/problems", authMid, V1CreateProblemController)
	r.GET("/problems/:id", authMid, V1GetProblemController)
	r.GET("/problems", authMid, V1ListProblemsController)
	r.PUT("/problems/:id", authMid, V1UpdateProblemController)
	r.DELETE("/problems/:id", authMid, V1DeleteProblemController)

	r.POST("/problems/:id/collaborators", authMid, V1AddCollaboratorController)
	r.DELETE("/problems/:id/collaborators/:user_id", authMid, V1RemoveCollaboratorController)
	r.PUT("/problems/:id/lead", authMid, V1SetLeadCollaboratorController)

	// 1. Create draft problem (Authenticated as setter1)
	createReq, _ := json.Marshal(CreateProblemRequest{
		Title:       "Sum of Two Numbers",
		Statement:   "Given A and B, print A + B.",
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        []string{"math", "easy"},
	})
	req1, _ := http.NewRequest("POST", "/problems", bytes.NewBuffer(createReq))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Authorization", "Bearer "+setter1Session.Token)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for problem creation, got %d. Body: %s", w1.Code, w1.Body.String())
	}

	var createResp v1_models.StatusResponse
	_ = json.Unmarshal(w1.Body.Bytes(), &createResp)
	createdProblemMap := createResp.Data.(map[string]interface{})
	problemID := createdProblemMap["id"].(string)

	// Verify setter1 is designated lead collaborator in DB
	var setterRecord v1_models.ProblemSetter
	err := db.Get(&setterRecord, `SELECT id, problem_id, user_id, lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1`, problemID)
	if err != nil {
		t.Fatalf("failed to query problem setter mapping: %v", err)
	}

	if setterRecord.UserID != setter1ID {
		t.Errorf("expected lead collaborator to be setter1 (%s), got %s", setter1ID.String(), setterRecord.UserID.String())
	}
	if !setterRecord.Lead {
		t.Errorf("expected lead to be true")
	}

	// 2. Fetch details of drafted problem (Authenticated as setter2 - should fail 403)
	req2, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s", problemID), nil)
	req2.Header.Set("Authorization", "Bearer "+setter2Session.Token)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for non-collaborator viewing draft, got %d", w2.Code)
	}

	// 3. Fetch details of drafted problem (Authenticated as admin - should succeed)
	req3, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s", problemID), nil)
	req3.Header.Set("Authorization", "Bearer "+adminSession.Token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusOK {
		t.Errorf("expected 200 OK for admin viewing draft, got %d. Body: %s", w3.Code, w3.Body.String())
	}

	// 4. Add setter2 as collaborator (Authenticated as setter1)
	addCollReq, _ := json.Marshal(AddCollaboratorRequest{
		UserID: setter2ID,
	})
	req4, _ := http.NewRequest("POST", fmt.Sprintf("/problems/%s/collaborators", problemID), bytes.NewBuffer(addCollReq))
	req4.Header.Set("Content-Type", "application/json")
	req4.Header.Set("Authorization", "Bearer "+setter1Session.Token)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)

	if w4.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for adding collaborator, got %d. Body: %s", w4.Code, w4.Body.String())
	}

	// Verify target user is collaborator now
	var count int
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, setter2ID)
	if count != 1 {
		t.Errorf("expected setter2 to be a collaborator in DB")
	}

	// 5. Fetch details of drafted problem (Authenticated as setter2 - should now succeed)
	req5, _ := http.NewRequest("GET", fmt.Sprintf("/problems/%s", problemID), nil)
	req5.Header.Set("Authorization", "Bearer "+setter2Session.Token)
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)

	if w5.Code != http.StatusOK {
		t.Errorf("expected 200 OK for setter2 (now collaborator) viewing draft, got %d. Body: %s", w5.Code, w5.Body.String())
	}

	// 6. Set setter2 as lead collaborator (Authenticated as setter1)
	setLeadReq, _ := json.Marshal(SetLeadRequest{
		UserID: setter2ID,
	})
	req6, _ := http.NewRequest("PUT", fmt.Sprintf("/problems/%s/lead", problemID), bytes.NewBuffer(setLeadReq))
	req6.Header.Set("Content-Type", "application/json")
	req6.Header.Set("Authorization", "Bearer "+setter1Session.Token)
	w6 := httptest.NewRecorder()
	r.ServeHTTP(w6, req6)

	if w6.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for changing lead, got %d. Body: %s", w6.Code, w6.Body.String())
	}

	// Verify setter2 is now the lead in DB, and setter1 is demoted
	var setter1Record v1_models.ProblemSetter
	_ = db.Get(&setter1Record, `SELECT lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, setter1ID)
	if setter1Record.Lead {
		t.Errorf("expected setter1 to be demoted to non-lead")
	}

	var setter2Record v1_models.ProblemSetter
	_ = db.Get(&setter2Record, `SELECT lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, setter2ID)
	if !setter2Record.Lead {
		t.Errorf("expected setter2 to be promoted to lead")
	}

	// 7. Remove setter1 from collaborators (Authenticated as setter2 - the new lead)
	req7, _ := http.NewRequest("DELETE", fmt.Sprintf("/problems/%s/collaborators/%s", problemID, setter1ID.String()), nil)
	req7.Header.Set("Authorization", "Bearer "+setter2Session.Token)
	w7 := httptest.NewRecorder()
	r.ServeHTTP(w7, req7)

	if w7.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for removing collaborator, got %d. Body: %s", w7.Code, w7.Body.String())
	}

	// Verify setter1 is removed from DB
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, setter1ID)
	if count != 0 {
		t.Errorf("expected setter1 to be deleted from DB collaborators")
	}

	// 8. Delete draft problem (Authenticated as setter2 - the lead)
	req8, _ := http.NewRequest("DELETE", fmt.Sprintf("/problems/%s", problemID), nil)
	req8.Header.Set("Authorization", "Bearer "+setter2Session.Token)
	w8 := httptest.NewRecorder()
	r.ServeHTTP(w8, req8)

	if w8.Code != http.StatusOK {
		t.Errorf("expected 200 OK for deleting draft, got %d. Body: %s", w8.Code, w8.Body.String())
	}

	// Verify problem deleted
	_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Problems" WHERE id = $1`, problemID)
	if count != 0 {
		t.Errorf("expected problem to be deleted from DB")
	}
}
