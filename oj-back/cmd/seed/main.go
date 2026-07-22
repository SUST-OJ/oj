package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	_ "github.com/lib/pq"

	"sust-oj/back/database"
	"sust-oj/back/services"
)

func main() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable"
	}

	log.Printf("Connecting to database: %s", dsn)
	if err := database.InitDB(dsn); err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	db := database.GetDB()
	log.Println("Database connection established.")

	s3Endpoint := os.Getenv("S3_ENDPOINT")
	if s3Endpoint == "" {
		s3Endpoint = "http://localhost:9000" // Fallback to localhost if running outside docker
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

	log.Println("Initializing S3 storage...")
	if err := services.InitS3(s3Endpoint, s3Region, s3AccessKey, s3SecretKey, s3BucketName); err != nil {
		log.Fatalf("failed to initialize S3 storage: %v", err)
	}

	tx, err := db.Beginx()
	if err != nil {
		log.Fatalf("failed to start transaction: %v", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
			log.Fatalf("transaction rolled back due to error: %v", err)
		}
	}()

	log.Println("Cleaning existing tables...")
	_, err = tx.Exec(`
		TRUNCATE TABLE
			"sustoj"."ManualVerifications",
			"sustoj"."EmailVerifications",
			"sustoj"."Sessions",
			"sustoj"."PasswordResets",
			"sustoj"."SubmissionTestcase",
			"sustoj"."ProblemSetters",
			"sustoj"."Submissions",
			"sustoj"."Testcases",
			"sustoj"."Problems",
			"sustoj"."Checker",
			"sustoj"."Users"
			CASCADE;
	`)
	if err != nil {
		return
	}

	log.Println("Inserting system Ghost User...")
	_, err = tx.Exec(`
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ('de1e7ed0-0000-0000-0000-000000000000', 'student', 'Deleted User', 'deleted_user', '', NULL, 'deleted@sustoj.org', true, now(), now());
	`)
	if err != nil {
		return
	}

	log.Println("Hashing passwords for seed users...")
	hashedPassword, err := services.HashPassword("password123")
	if err != nil {
		return
	}

	log.Println("Seeding Users...")
	adminID := uuid.MustParse("a4c4e7ed-0000-0000-0000-000000000000")
	setter1ID := uuid.MustParse("b4c4e7ed-0000-0000-0000-000000000001")
	setter2ID := uuid.MustParse("b4c4e7ed-0000-0000-0000-000000000002")
	student1ID := uuid.MustParse("c4c4e7ed-0000-0000-0000-000000000001")
	student2ID := uuid.MustParse("c4c4e7ed-0000-0000-0000-000000000002")

	users := []struct {
		ID           uuid.UUID
		Type         string
		FullName     string
		Username     string
		Password     string
		StudentEmail *string
		Email        string
		Verified     bool
	}{
		{adminID, "admin", "System Administrator", "admin", hashedPassword, nil, "admin@sustoj.org", true},
		{setter1ID, "problem_setter", "Problem Setter One", "setter1", hashedPassword, nil, "setter1@sustoj.org", true},
		{setter2ID, "problem_setter", "Problem Setter Two", "setter2", hashedPassword, nil, "setter2@sustoj.org", true},
		{student1ID, "student", "Student One", "student1", hashedPassword, ptr("student1@student.sust.edu"), "student1@gmail.com", true},
		{student2ID, "student", "Student Two", "student2", hashedPassword, ptr("student2@student.sust.edu"), "student2@gmail.com", false},
	}

	for _, u := range users {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
		`, u.ID, u.Type, u.FullName, u.Username, u.Password, u.StudentEmail, u.Email, u.Verified)
		if err != nil {
			return
		}
	}

	log.Println("Seeding Checker...")
	checkerID := uuid.MustParse("d4c4e7ed-0000-0000-0000-000000000000")
	_, err = tx.Exec(`
		INSERT INTO "sustoj"."Checker" (id, name, source_code, language, is_default)
		VALUES ($1, $2, $3, $4, $5)
	`, checkerID, "Standard Diff Checker", "// Default diff checker", "cpp", true)
	if err != nil {
		return
	}

	log.Println("Seeding Problems...")
	prob1ID := uuid.MustParse("e4c4e7ed-0000-0000-0000-000000000001")
	prob2ID := uuid.MustParse("e4c4e7ed-0000-0000-0000-000000000002")
	prob3ID := uuid.MustParse("e4c4e7ed-0000-0000-0000-000000000003")
	prob4ID := uuid.MustParse("e4c4e7ed-0000-0000-0000-000000000004")

	now := time.Now().UTC()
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
		CreatedAt   time.Time
		UpdatedAt   time.Time
		SubmittedAt *time.Time
		PublishedAt *time.Time
	}{
		{
			ID:          prob1ID,
			Title:       "A+B Problem",
			Statement:   "Given two integers A and B, compute A + B.",
			Note:        ptr("A and B fit within a standard 32-bit signed integer."),
			Editorial:   ptr("Simply read A and B, then print A + B."),
			MemoryLimit: 256.0,
			TimeLimit:   1.0,
			Tags:        pq.StringArray{"easy", "math"},
			CheckerID:   nil,
			Status:      "published",
			CreatedAt:   now.Add(-7 * 24 * time.Hour),
			UpdatedAt:   now.Add(-7 * 24 * time.Hour),
			SubmittedAt: ptr(now.Add(-7 * 24 * time.Hour)),
			PublishedAt: ptr(now.Add(-6 * 24 * time.Hour)),
		},
		{
			ID:          prob2ID,
			Title:       "Longest Path in a Tree",
			Statement:   "Given an undirected tree, find the length of the longest path between any two nodes.",
			Note:        ptr("The tree has N vertices and N-1 edges."),
			Editorial:   ptr("Use two BFSs or DFSs. First DFS from an arbitrary node to find the farthest node, then second DFS from that node."),
			MemoryLimit: 512.0,
			TimeLimit:   2.0,
			Tags:        pq.StringArray{"medium", "graphs", "trees"},
			CheckerID:   nil,
			Status:      "published",
			CreatedAt:   now.Add(-5 * 24 * time.Hour),
			UpdatedAt:   now.Add(-5 * 24 * time.Hour),
			SubmittedAt: ptr(now.Add(-5 * 24 * time.Hour)),
			PublishedAt: ptr(now.Add(-4 * 24 * time.Hour)),
		},
		{
			ID:          prob3ID,
			Title:       "Unpublished TSP Solver",
			Statement:   "Solve the traveling salesman problem for N <= 20.",
			Note:        ptr("Use dynamic programming with bitmask."),
			Editorial:   ptr("State is (mask, current_city)."),
			MemoryLimit: 256.0,
			TimeLimit:   3.0,
			Tags:        pq.StringArray{"hard", "dynamic-programming", "bitmask"},
			CheckerID:   nil,
			Status:      "draft",
			CreatedAt:   now.Add(-2 * 24 * time.Hour),
			UpdatedAt:   now.Add(-2 * 24 * time.Hour),
			SubmittedAt: nil,
			PublishedAt: nil,
		},
		{
			ID:          prob4ID,
			Title:       "Pending Array Partition",
			Statement:   "Partition an array into K subsets with equal sum.",
			Note:        ptr("N <= 15."),
			Editorial:   ptr("Backtracking with pruning."),
			MemoryLimit: 256.0,
			TimeLimit:   1.0,
			Tags:        pq.StringArray{"medium", "backtracking"},
			CheckerID:   &checkerID,
			Status:      "pending",
			CreatedAt:   now.Add(-1 * 24 * time.Hour),
			UpdatedAt:   now.Add(-1 * 24 * time.Hour),
			SubmittedAt: ptr(now.Add(-1 * 24 * time.Hour)),
			PublishedAt: nil,
		},
	}

	for _, p := range problems {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."Problems" (id, title, statement, note, editorial, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at, submitted_at, published_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		`, p.ID, p.Title, p.Statement, p.Note, p.Editorial, p.MemoryLimit, p.TimeLimit, p.Tags, p.CheckerID, p.Status, p.CreatedAt, p.UpdatedAt, p.SubmittedAt, p.PublishedAt)
		if err != nil {
			return
		}
	}

	log.Println("Seeding ProblemSetters...")
	setters := []struct {
		ID        uuid.UUID
		ProblemID uuid.UUID
		UserID    uuid.UUID
		Lead      bool
	}{
		{uuid.New(), prob1ID, setter1ID, true},
		{uuid.New(), prob2ID, setter2ID, true},
		{uuid.New(), prob2ID, setter1ID, false},
		{uuid.New(), prob3ID, setter1ID, true},
		{uuid.New(), prob4ID, setter2ID, true},
	}
	for _, s := range setters {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."ProblemSetters" (id, problem_id, user_id, lead)
			VALUES ($1, $2, $3, $4)
		`, s.ID, s.ProblemID, s.UserID, s.Lead)
		if err != nil {
			return
		}
	}

	log.Println("Seeding Testcases...")
	tc1ID := uuid.MustParse("f4c4e7ed-0000-0000-0000-000000000001")
	tc2ID := uuid.MustParse("f4c4e7ed-0000-0000-0000-000000000002")
	tc3ID := uuid.MustParse("f4c4e7ed-0000-0000-0000-000000000003")
	tc4ID := uuid.MustParse("f4c4e7ed-0000-0000-0000-000000000004")
	tc5ID := uuid.MustParse("f4c4e7ed-0000-0000-0000-000000000005")

	testcases := []struct {
		ID        uuid.UUID
		ProblemID uuid.UUID
		Label     *string
		Serial    int
		HasOutput bool
		IsSample  bool
	}{
		{tc1ID, prob1ID, ptr("Sample 1"), 1, true, true},
		{tc2ID, prob1ID, ptr("Hidden Case 1"), 2, true, false},
		{tc3ID, prob2ID, ptr("Sample 1"), 1, true, true},
		{tc4ID, prob2ID, ptr("Hidden Case 1"), 2, true, false},
		{tc5ID, prob3ID, ptr("Sample 1"), 1, true, true},
	}
	for _, tc := range testcases {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, is_sample, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, now(), now())
		`, tc.ID, tc.ProblemID, tc.Label, tc.Serial, tc.HasOutput, tc.IsSample)
		if err != nil {
			return
		}
		
		// Upload dummy testcase data to S3
		inKey := fmt.Sprintf("testcases/%s/%s/input.txt", tc.ProblemID.String(), tc.ID.String())
		_, err = services.UploadFile(context.Background(), inKey, strings.NewReader("1 2\n"), "text/plain", 1024)
		if err != nil {
			log.Printf("Warning: failed to seed input for testcase %s: %v", tc.ID, err)
		}
		if tc.HasOutput {
			outKey := fmt.Sprintf("testcases/%s/%s/output.txt", tc.ProblemID.String(), tc.ID.String())
			_, err = services.UploadFile(context.Background(), outKey, strings.NewReader("3\n"), "text/plain", 1024)
			if err != nil {
				log.Printf("Warning: failed to seed output for testcase %s: %v", tc.ID, err)
			}
		}
	}

	log.Println("Seeding Submissions...")
	sub1ID := uuid.MustParse("84c4e7ed-0000-0000-0000-000000000001")
	sub2ID := uuid.MustParse("84c4e7ed-0000-0000-0000-000000000002")
	sub3ID := uuid.MustParse("84c4e7ed-0000-0000-0000-000000000003")
	sub4ID := uuid.MustParse("84c4e7ed-0000-0000-0000-000000000004")
	sub5ID := uuid.MustParse("84c4e7ed-0000-0000-0000-000000000005")
	sub6ID := uuid.MustParse("84c4e7ed-0000-0000-0000-000000000006")

	submissions := []struct {
		ID                 uuid.UUID
		ProblemID          uuid.UUID
		SourceCode         string
		Language           string
		Verdict            string
		Status             *string
		TimeSpent          *int
		AverageMemoryUsage *int
		AuthorID           uuid.UUID
		CreatedAt          time.Time
	}{
		{
			ID:                 sub1ID,
			ProblemID:          prob1ID,
			SourceCode:         "a, b = map(int, input().split())\nprint(a + b)",
			Language:           "python",
			Verdict:            "AC",
			Status:             ptr("completed"),
			TimeSpent:          ptr(45),
			AverageMemoryUsage: ptr(4128),
			AuthorID:           student1ID,
			CreatedAt:          now.Add(-5 * 24 * time.Hour),
		},
		{
			ID:                 sub2ID,
			ProblemID:          prob1ID,
			SourceCode:         "#include <iostream>\nusing namespace std;\nint main() {\n  int a, b;\n  cin >> a >> b;\n  cout << a - b << endl;\n  return 0;\n}",
			Language:           "cpp",
			Verdict:            "WA",
			Status:             ptr("completed"),
			TimeSpent:          ptr(2),
			AverageMemoryUsage: ptr(1200),
			AuthorID:           student2ID,
			CreatedAt:          now.Add(-4 * 24 * time.Hour),
		},
		{
			ID:                 sub3ID,
			ProblemID:          prob1ID,
			SourceCode:         "import java.util.Scanner;\npublic class Main {\n  public static void main(String[] args) throws Exception {\n    Thread.sleep(2000);\n  }\n}",
			Language:           "java",
			Verdict:            "TLE",
			Status:             ptr("completed"),
			TimeSpent:          ptr(1005),
			AverageMemoryUsage: ptr(35000),
			AuthorID:           student1ID,
			CreatedAt:          now.Add(-3 * 24 * time.Hour),
		},
		{
			ID:                 sub4ID,
			ProblemID:          prob1ID,
			SourceCode:         "package main\nimport \"fmt\"\nfunc main() {\n  fmt.Println(\"Hello world without closing paren",
			Language:           "go",
			Verdict:            "CE",
			Status:             ptr("completed"),
			TimeSpent:          ptr(0),
			AverageMemoryUsage: ptr(0),
			AuthorID:           student2ID,
			CreatedAt:          now.Add(-2 * 24 * time.Hour),
		},
		{
			ID:                 sub5ID,
			ProblemID:          prob2ID,
			SourceCode:         "// Correct tree diameter solution in C++",
			Language:           "cpp",
			Verdict:            "AC",
			Status:             ptr("completed"),
			TimeSpent:          ptr(120),
			AverageMemoryUsage: ptr(8400),
			AuthorID:           student1ID,
			CreatedAt:          now.Add(-2 * 24 * time.Hour),
		},
		{
			ID:                 sub6ID,
			ProblemID:          prob2ID,
			SourceCode:         "fn main() { let mut _v = vec![0; 100000000]; }",
			Language:           "rust",
			Verdict:            "MLE",
			Status:             ptr("completed"),
			TimeSpent:          ptr(80),
			AverageMemoryUsage: ptr(530000),
			AuthorID:           student2ID,
			CreatedAt:          now.Add(-1 * 24 * time.Hour),
		},
	}

	for _, s := range submissions {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`, s.ID, s.ProblemID, s.SourceCode, s.Language, s.Verdict, s.Status, s.TimeSpent, s.AverageMemoryUsage, s.CreatedAt, s.AuthorID)
		if err != nil {
			return
		}
	}

	log.Println("Seeding SubmissionTestcases...")
	subtcRecords := []struct {
		SubmissionID  uuid.UUID
		TestcaseID    uuid.UUID
		Verdict       string
		CheckerOutput string
		TimeSpent     int
		MemoryUsage   int
		Serial        int
	}{
		// Submission 1 (AC) runs on tc1 and tc2
		{sub1ID, tc1ID, "AC", "Ok", 20, 4000, 1},
		{sub1ID, tc2ID, "AC", "Ok", 25, 4128, 2},
		// Submission 2 (WA) runs on tc1 and fails
		{sub2ID, tc1ID, "WA", "Wrong answer on line 1", 2, 1200, 1},
		// Submission 3 (TLE) runs on tc1 and times out
		{sub3ID, tc1ID, "TLE", "Time Limit Exceeded", 1005, 35000, 1},
		// Submission 4 (CE) does not run testcases
		// Submission 5 (AC) runs on tc3 and tc4
		{sub5ID, tc3ID, "AC", "Ok", 50, 8000, 1},
		{sub5ID, tc4ID, "AC", "Ok", 70, 8400, 2},
		// Submission 6 (MLE) runs on tc3 and runs out of memory
		{sub6ID, tc3ID, "MLE", "Memory Limit Exceeded", 80, 530000, 1},
	}

	for _, r := range subtcRecords {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."SubmissionTestcase" (id, submission_id, testcase_id, verdict, checker_output, time_spent, memory_usage, serial)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, uuid.New(), r.SubmissionID, r.TestcaseID, r.Verdict, r.CheckerOutput, r.TimeSpent, r.MemoryUsage, r.Serial)
		if err != nil {
			return
		}
	}

	log.Println("Seeding ManualVerifications...")
	mvRecords := []struct {
		ID             uuid.UUID
		UserID         uuid.UUID
		StudentID      string
		IDCardPhotoURL string
		Status         string
	}{
		{uuid.MustParse("94c4e7ed-0000-0000-0000-000000000001"), student1ID, "2019331001", "http://localhost:9000/sustoj-verifications/id_card_1.jpg", "approved"},
		{uuid.MustParse("94c4e7ed-0000-0000-0000-000000000002"), student2ID, "2019331002", "http://localhost:9000/sustoj-verifications/id_card_2.jpg", "pending"},
	}
	for _, mv := range mvRecords {
		_, err = tx.Exec(`
			INSERT INTO "sustoj"."ManualVerifications" (id, user_id, student_id, id_card_photo_url, status, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, now(), now())
		`, mv.ID, mv.UserID, mv.StudentID, mv.IDCardPhotoURL, mv.Status)
		if err != nil {
			return
		}
	}

	err = tx.Commit()
	if err != nil {
		log.Fatalf("failed to commit transaction: %v", err)
	}

	log.Println("Database seeded successfully with comprehensive data!")
}

func ptr[T any](v T) *T {
	return &v
}
