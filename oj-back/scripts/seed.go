package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"sust-oj/back/database"
	"sust-oj/back/services"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type Config struct {
	DbDSN        string
	S3Endpoint   string
	S3Region     string
	S3AccessKey  string
	S3SecretKey  string
	S3BucketName string
}

func loadConfig() Config {
	dbDSN := os.Getenv("DB_DSN")
	if dbDSN == "" {
		dbDSN = "postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable"
	}
	s3Endpoint := os.Getenv("S3_ENDPOINT")
	if s3Endpoint == "" {
		s3Endpoint = "http://localhost:9000"
	}
	s3Region := os.Getenv("S3_REGION")
	if s3Region == "" {
		s3Region = "us-east-1"
	}
	s3AccessKey := os.Getenv("S3_ACCESS_KEY")
	if s3AccessKey == "" {
		s3AccessKey = "rustfsadmin"
	}
	s3SecretKey := os.Getenv("S3_SECRET_KEY")
	if s3SecretKey == "" {
		s3SecretKey = "rustfsadmin"
	}
	s3BucketName := os.Getenv("S3_BUCKET_NAME")
	if s3BucketName == "" {
		s3BucketName = "sustoj-verifications"
	}

	return Config{
		DbDSN:        dbDSN,
		S3Endpoint:   s3Endpoint,
		S3Region:     s3Region,
		S3AccessKey:  s3AccessKey,
		S3SecretKey:  s3SecretKey,
		S3BucketName: s3BucketName,
	}
}

func main() {
	log.Println("=== STARTING SUST-OJ SEED SCRIPT ===")
	cfg := loadConfig()

	// 1. Initialize Database
	log.Printf("Connecting to database: %s", cfg.DbDSN)
	if err := database.InitDB(cfg.DbDSN); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	db := database.GetDB()
	log.Println("Database connection established.")

	// 2. Initialize S3
	log.Printf("Initializing S3: Endpoint=%s, Bucket=%s", cfg.S3Endpoint, cfg.S3BucketName)
	if err := services.InitS3(cfg.S3Endpoint, cfg.S3Region, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3BucketName); err != nil {
		log.Fatalf("Failed to initialize S3: %v", err)
	}
	log.Println("S3 initialized successfully.")

	ctx := context.Background()

	// 3. Clear Existing Data
	log.Println("Cleaning existing records...")
	tx, err := db.Beginx()
	if err != nil {
		log.Fatalf("Failed to begin transaction for cleanup: %v", err)
	}

	tablesToClean := []string{
		`"sustoj"."ManualVerifications"`,
		`"sustoj"."EmailVerifications"`,
		`"sustoj"."Sessions"`,
		`"sustoj"."PasswordResets"`,
		`"sustoj"."SubmissionTestcase"`,
		`"sustoj"."Submissions"`,
		`"sustoj"."ProblemSetters"`,
		`"sustoj"."Testcases"`,
		`"sustoj"."Problems"`,
		`"sustoj"."Checker"`,
	}

	for _, table := range tablesToClean {
		if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s", table)); err != nil {
			tx.Rollback()
			log.Fatalf("Failed to clean table %s: %v", table, err)
		}
	}

	// Delete all users except the Ghost User
	_, err = tx.Exec(`DELETE FROM "sustoj"."Users" WHERE id != 'de1e7ed0-0000-0000-0000-000000000000'`)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to clean Users table: %v", err)
	}

	if err := tx.Commit(); err != nil {
		log.Fatalf("Failed to commit cleanup: %v", err)
	}
	log.Println("Database cleaned successfully.")

	// Start a new transaction for seeding
	tx, err = db.Beginx()
	if err != nil {
		log.Fatalf("Failed to begin transaction for seeding: %v", err)
	}

	// 4. Seed Users
	log.Println("Seeding Users...")
	adminID := uuid.New()
	setter1ID := uuid.New()
	setter2ID := uuid.New()
	student1ID := uuid.New()
	student2ID := uuid.New()
	student3ID := uuid.New()

	users := []struct {
		ID           uuid.UUID
		UserType     string
		FullName     string
		Username     string
		Password     string
		StudentEmail *string
		Email        string
		Verified     bool
	}{
		{adminID, "admin", "Admin User", "admin", "password123", nil, "admin@sustoj.org", true},
		{setter1ID, "problem_setter", "Problem Setter One", "setter1", "password123", nil, "setter1@sustoj.org", true},
		{setter2ID, "problem_setter", "Problem Setter Two", "setter2", "password123", nil, "setter2@sustoj.org", true},
		{student1ID, "student", "Student User One", "student1", "password123", stringPtr("2019331001@student.sust.edu"), "student1@sustoj.org", true},
		{student2ID, "student", "Student User Two", "student2", "password123", stringPtr("2019331002@student.sust.edu"), "student2@sustoj.org", true},
		{student3ID, "student", "Student User Three (Unverified)", "student3", "password123", nil, "student3@sustoj.org", false},
	}

	for _, u := range users {
		hashedPassword, err := services.HashPassword(u.Password)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to hash password for user %s: %v", u.Username, err)
		}

		query := `INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())`
		_, err = tx.Exec(query, u.ID, u.UserType, u.FullName, u.Username, hashedPassword, u.StudentEmail, u.Email, u.Verified)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to insert user %s: %v", u.Username, err)
		}
	}

	// 5. Seed Checker
	log.Println("Seeding Checker...")
	checkerID := uuid.New()
	checkerCode := `#include <iostream>
#include <fstream>
#include <string>
using namespace std;
int main(int argc, char* argv[]) {
    ifstream test_out(argv[2]);
    ifstream user_out(argv[3]);
    string expected, actual;
    while (test_out >> expected) {
        if (!(user_out >> actual)) {
            cout << "Output mismatch: expected " << expected << ", got EOF" << endl;
            return 1;
        }
        if (expected != actual) {
            cout << "Output mismatch: expected " << expected << ", got " << actual << endl;
            return 1;
        }
    }
    if (user_out >> actual) {
        cout << "Extra output found: " << actual << endl;
        return 1;
    }
    cout << "OK" << endl;
    return 0;
}`
	_, err = tx.Exec(
		`INSERT INTO "sustoj"."Checker" (id, name, source_code, language, is_default) VALUES ($1, $2, $3, $4, $5)`,
		checkerID, "Standard Token Checker", checkerCode, "cpp", true,
	)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to insert Checker: %v", err)
	}

	// 6. Seed Problems
	log.Println("Seeding Problems...")
	p1ID := uuid.New()
	p2ID := uuid.New()
	p3ID := uuid.New()

	problems := []struct {
		ID          uuid.UUID
		Title       string
		Statement   string
		Note        *string
		Editorial   *string
		MemoryLimit float64
		TimeLimit   float64
		Tags        pq.StringArray
		CheckerID   *uuid.UUID
		Status      string
	}{
		{
			ID:          p1ID,
			Title:       "A+B Problem",
			Statement:   "Given two integers A and B, output their sum (A + B).",
			Note:        stringPtr("Constraints: -1000 <= A, B <= 1000"),
			Editorial:   stringPtr("Simply read two integers and print their sum using the + operator."),
			MemoryLimit: 256.0,
			TimeLimit:   1.0,
			Tags:        pq.StringArray{"basic", "math"},
			CheckerID:   &checkerID,
			Status:      "published",
		},
		{
			ID:          p2ID,
			Title:       "Two Sum",
			Statement:   "Given an array of integers nums and an integer target, return indices of the two numbers such that they add up to target.\n\nYou may assume that each input would have exactly one solution, and you may not use the same element twice.",
			Note:        stringPtr("Constraints: nums.length <= 10^4, target <= 10^9"),
			Editorial:   stringPtr("Use a hash map to store elements and their indices for O(N) complexity."),
			MemoryLimit: 256.0,
			TimeLimit:   1.0,
			Tags:        pq.StringArray{"array", "hash-table"},
			CheckerID:   &checkerID,
			Status:      "published",
		},
		{
			ID:          p3ID,
			Title:       "N-Queens",
			Statement:   "The n-queens puzzle is the problem of placing n queens on an n x n chessboard such that no two queens attack each other.\n\nGiven an integer n, return all distinct solutions to the n-queens puzzle.",
			Note:        stringPtr("Constraints: 1 <= n <= 9"),
			Editorial:   stringPtr("Use backtracking."),
			MemoryLimit: 512.0,
			TimeLimit:   2.0,
			Tags:        pq.StringArray{"backtracking"},
			CheckerID:   nil,
			Status:      "draft",
		},
	}

	for _, p := range problems {
		query := `INSERT INTO "sustoj"."Problems" (id, title, statement, note, editorial, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at, published_at)
		          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), now(), now())`
		_, err = tx.Exec(query, p.ID, p.Title, p.Statement, p.Note, p.Editorial, p.MemoryLimit, p.TimeLimit, p.Tags, p.CheckerID, p.Status)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to insert Problem %s: %v", p.Title, err)
		}
	}

	// 7. Seed ProblemSetters
	log.Println("Seeding ProblemSetters...")
	setters := []struct {
		ProblemID uuid.UUID
		UserID    uuid.UUID
		Lead      bool
	}{
		{p1ID, setter1ID, true},
		{p2ID, setter1ID, true},
		{p2ID, setter2ID, false},
		{p3ID, setter2ID, true},
	}

	for _, ps := range setters {
		query := `INSERT INTO "sustoj"."ProblemSetters" (id, problem_id, user_id, lead) VALUES ($1, $2, $3, $4)`
		_, err = tx.Exec(query, uuid.New(), ps.ProblemID, ps.UserID, ps.Lead)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to insert ProblemSetter: %v", err)
		}
	}

	// 8. Seed Testcases & Upload to S3
	log.Println("Seeding Testcases and uploading to S3...")
	t1p1ID := uuid.New()
	t2p1ID := uuid.New()
	t1p2ID := uuid.New()
	t2p2ID := uuid.New()

	testcases := []struct {
		ID        uuid.UUID
		ProblemID uuid.UUID
		Label     *string
		Serial    int
		IsSample  bool
		Input     string
		Output    string
	}{
		{t1p1ID, p1ID, stringPtr("Sample 1"), 1, true, "5 7\n", "12\n"},
		{t2p1ID, p1ID, stringPtr("Test 2"), 2, false, "-10 20\n", "10\n"},
		{t1p2ID, p2ID, stringPtr("Sample 1"), 1, true, "4\n2 7 11 15\n9\n", "0 1\n"},
		{t2p2ID, p2ID, stringPtr("Test 2"), 2, false, "3\n3 2 4\n6\n", "1 2\n"},
	}

	for _, tc := range testcases {
		// Upload input to S3
		inKey := fmt.Sprintf("testcases/%s/%s/input.txt", tc.ProblemID, tc.ID)
		inReader := bytes.NewReader([]byte(tc.Input))
		_, err = services.UploadFile(ctx, inKey, inReader, "text/plain", int64(len(tc.Input)))
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to upload testcase input to S3 for key %s: %v", inKey, err)
		}

		// Upload output to S3
		outKey := fmt.Sprintf("testcases/%s/%s/output.txt", tc.ProblemID, tc.ID)
		outReader := bytes.NewReader([]byte(tc.Output))
		_, err = services.UploadFile(ctx, outKey, outReader, "text/plain", int64(len(tc.Output)))
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to upload testcase output to S3 for key %s: %v", outKey, err)
		}

		// Insert DB record
		query := `INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, is_sample, created_at, updated_at)
		          VALUES ($1, $2, $3, $4, $5, $6, now(), now())`
		_, err = tx.Exec(query, tc.ID, tc.ProblemID, tc.Label, tc.Serial, true, tc.IsSample)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to insert Testcase: %v", err)
		}
	}

	// 9. Seed Submissions
	log.Println("Seeding Submissions...")
	s1ID := uuid.New()
	s2ID := uuid.New()
	s3ID := uuid.New()

	submissions := []struct {
		ID            uuid.UUID
		ProblemID     uuid.UUID
		SourceCode    string
		Language      string
		Verdict       string
		Status        string
		TimeSpent     int
		AverageMemory int
		AuthorID      uuid.UUID
	}{
		{
			ID:            s1ID,
			ProblemID:     p1ID,
			SourceCode:    "#include <iostream>\nusing namespace std;\nint main() {\n    int a, b;\n    if (cin >> a >> b) cout << a + b << endl;\n    return 0;\n}",
			Language:      "cpp",
			Verdict:       "AC",
			Status:        "Accepted",
			TimeSpent:     15,
			AverageMemory: 4096,
			AuthorID:      student1ID,
		},
		{
			ID:            s2ID,
			ProblemID:     p1ID,
			SourceCode:    "import sys\nfor line in sys.stdin:\n    a, b = map(int, line.split())\n    print(a - b) # Bug: should be a + b",
			Language:      "python",
			Verdict:       "WA",
			Status:        "Wrong Answer",
			TimeSpent:     40,
			AverageMemory: 8192,
			AuthorID:      student2ID,
		},
		{
			ID:            s3ID,
			ProblemID:     p2ID,
			SourceCode:    "package main\nimport \"fmt\"\nfunc main() {\n    // TLE solution (infinite loop for demonstration)\n    for {}\n}",
			Language:      "go",
			Verdict:       "TLE",
			Status:        "Time Limit Exceeded",
			TimeSpent:     1000,
			AverageMemory: 12288,
			AuthorID:      student1ID,
		},
	}

	for _, s := range submissions {
		query := `INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
		          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), $9)`
		_, err = tx.Exec(query, s.ID, s.ProblemID, s.SourceCode, s.Language, s.Verdict, s.Status, s.TimeSpent, s.AverageMemory, s.AuthorID)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to insert Submission: %v", err)
		}
	}

	// 10. Seed SubmissionTestcase
	log.Println("Seeding SubmissionTestcase...")
	subTestcases := []struct {
		SubmissionID  uuid.UUID
		TestcaseID    uuid.UUID
		Verdict       string
		CheckerOutput string
		TimeSpent     int
		MemoryUsage   int
		Serial        int
	}{
		// s1 (C++ AC submission)
		{s1ID, t1p1ID, "AC", "OK", 10, 4096, 1},
		{s1ID, t2p1ID, "AC", "OK", 5, 4096, 2},
		// s2 (Python WA submission)
		{s2ID, t1p1ID, "AC", "OK", 20, 8192, 1},
		{s2ID, t2p1ID, "WA", "Output mismatch: expected 10, got -30", 20, 8192, 2},
		// s3 (Go TLE submission)
		{s3ID, t1p2ID, "TLE", "Time Limit Exceeded", 1000, 12288, 1},
	}

	for _, stc := range subTestcases {
		query := `INSERT INTO "sustoj"."SubmissionTestcase" (id, submission_id, testcase_id, verdict, checker_output, time_spent, memory_usage, serial)
		          VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
		_, err = tx.Exec(query, uuid.New(), stc.SubmissionID, stc.TestcaseID, stc.Verdict, stc.CheckerOutput, stc.TimeSpent, stc.MemoryUsage, stc.Serial)
		if err != nil {
			tx.Rollback()
			log.Fatalf("Failed to insert SubmissionTestcase: %v", err)
		}
	}

	// 11. Seed PasswordResets
	log.Println("Seeding PasswordResets...")
	prID := uuid.New()
	_, err = tx.Exec(
		`INSERT INTO "sustoj"."PasswordResets" (id, email, otp, expires_at, used, attempts, created_at) VALUES ($1, $2, $3, $4, $5, $6, now())`,
		prID, "student2@sustoj.org", "123456", time.Now().Add(1*time.Hour), false, 0,
	)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to insert PasswordReset: %v", err)
	}

	// 12. Seed Sessions
	log.Println("Seeding Sessions...")
	_, err = tx.Exec(
		`INSERT INTO "sustoj"."Sessions" (id, user_id, token, user_agent, ip_address, expires_at, created_at, last_active_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now(), now())`,
		uuid.New(), adminID, "admin-session-token-123", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", "127.0.0.1", time.Now().Add(24*time.Hour),
	)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to insert Session for admin: %v", err)
	}

	_, err = tx.Exec(
		`INSERT INTO "sustoj"."Sessions" (id, user_id, token, user_agent, ip_address, expires_at, created_at, last_active_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now(), now())`,
		uuid.New(), student1ID, "student1-session-token-123", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", "127.0.0.1", time.Now().Add(24*time.Hour),
	)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to insert Session for student1: %v", err)
	}

	// 13. Seed EmailVerifications
	log.Println("Seeding EmailVerifications...")
	_, err = tx.Exec(
		`INSERT INTO "sustoj"."EmailVerifications" (id, user_id, email, otp, purpose, expires_at, used, attempts, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())`,
		uuid.New(), student3ID, "student3@sustoj.org", "654321", "register", time.Now().Add(1*time.Hour), false, 0,
	)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to insert EmailVerification: %v", err)
	}

	// 14. Seed ManualVerifications & S3 document upload
	log.Println("Seeding ManualVerifications & uploading ID photo to S3...")
	mvID := uuid.New()
	photoKey := fmt.Sprintf("verifications/%s/id_card.jpg", student1ID.String())
	photoContent := []byte("FAKE_ID_CARD_PHOTO_BYTES")
	photoReader := bytes.NewReader(photoContent)
	photoURL, err := services.UploadFile(ctx, photoKey, photoReader, "image/jpeg", int64(len(photoContent)))
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to upload student1 ID card photo to S3: %v", err)
	}
	log.Printf("Uploaded dummy ID card photo: %s", photoURL)

	_, err = tx.Exec(
		`INSERT INTO "sustoj"."ManualVerifications" (id, user_id, student_id, id_card_photo_url, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, now(), now())`,
		mvID, student1ID, "2019331001", photoURL, "pending",
	)
	if err != nil {
		tx.Rollback()
		log.Fatalf("Failed to insert ManualVerification: %v", err)
	}

	// Commit Transaction!
	if err := tx.Commit(); err != nil {
		log.Fatalf("Failed to commit seeding transaction: %v", err)
	}

	log.Println("=== DATABASE SEEDING COMPLETED SUCCESSFULY ===")
}

func stringPtr(s string) *string {
	return &s
}
