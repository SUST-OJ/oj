package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/caarlos0/env/v10"

	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
)

type Config struct {
	DbDSN             string `env:"DB_DSN" envDefault:"postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable"`
	S3Endpoint        string `env:"S3_ENDPOINT" envDefault:"http://localhost:9000"`
	S3Region          string `env:"S3_REGION" envDefault:"us-east-1"`
	S3AccessKey       string `env:"S3_ACCESS_KEY" envDefault:"rustfsadmin"`
	S3SecretKey       string `env:"S3_SECRET_KEY" envDefault:"rustfsadmin"`
	S3BucketName      string `env:"S3_BUCKET_NAME" envDefault:"sustoj-verifications"`
	RabbitMQURL         string `env:"RABBITMQ_URL" envDefault:"amqp://guest:guest@localhost:5672/"`
}

func main() {
	log.Println("Starting test submission seed...")

	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		log.Fatalf("Failed to parse config: %v", err)
	}

	// 1. Init Database
	log.Println("Connecting to Database...")
	if err := database.InitDB(cfg.DbDSN); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	db := database.GetDB()

	// 2. Init S3
	log.Println("Connecting to S3...")
	if err := services.InitS3(cfg.S3Endpoint, cfg.S3Region, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3BucketName); err != nil {
		log.Fatalf("Failed to init S3: %v", err)
	}

	// 3. Init RabbitMQ
	log.Println("Connecting to RabbitMQ...")
	if err := services.InitRabbitMQ(cfg.RabbitMQURL); err != nil {
		log.Fatalf("Failed to init RabbitMQ: %v", err)
	}
	defer services.CloseRabbitMQ()

	// 4. Ensure Test User exists
	userID := uuid.New()
	var existingUserID string
	err := db.QueryRow(`SELECT id FROM "sustoj"."Users" WHERE username = 'testjudgeuser'`).Scan(&existingUserID)
	if err != nil {
		log.Println("Inserting test user...")
		hashed, _ := services.HashPassword("password123")
		query := `
			INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, NULL, $6, true, now(), now())
		`
		_, err = db.Exec(query, userID, v1_models.UserTypeStudent, "Test Judge User", "testjudgeuser", hashed, "testjudge@gmail.com")
		if err != nil {
			log.Fatalf("Failed to create test user: %v", err)
		}
	} else {
		userID, _ = uuid.Parse(existingUserID)
		log.Printf("Using existing test user: %s\n", userID)
	}

	// 5. Create a test problem
	problemID := uuid.New()
	log.Println("Inserting problem...")
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Problems" (id, title, statement, memory_limit, time_limit, tags, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, '{}', 'published', now(), now())
	`, problemID, "A+B Problem (Verif)", "Compute A+B", 256.0, 2.0)
	if err != nil {
		log.Fatalf("Failed to insert problem: %v", err)
	}
	log.Printf("Problem created: %s\n", problemID)

	// 6. Create testcases
	testcaseID := uuid.New()
	log.Println("Inserting testcase...")
	_, err = db.Exec(`
		INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, created_at, updated_at)
		VALUES ($1, $2, $3, $4, true, now(), now())
	`, testcaseID, problemID, "Sample Case 1", 1)
	if err != nil {
		log.Fatalf("Failed to insert testcase: %v", err)
	}

	// Upload files to S3
	inputKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), testcaseID.String())
	outputKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), testcaseID.String())

	log.Println("Uploading testcase files to S3...")
	_, err = services.UploadFile(context.Background(), inputKey, strings.NewReader("12 34\n"), "text/plain", 0)
	if err != nil {
		log.Fatalf("Failed to upload input file: %v", err)
	}
	_, err = services.UploadFile(context.Background(), outputKey, strings.NewReader("46\n"), "text/plain", 0)
	if err != nil {
		log.Fatalf("Failed to upload output file: %v", err)
	}

	// 7. Create Submissions in different languages
	languages := []struct {
		lang string
		code string
		desc string
	}{
		{
			lang: "cpp",
			code: `#include <iostream>
using namespace std;
int main() {
    int a, b;
    if (cin >> a >> b) {
        cout << (a + b) << endl;
    }
    return 0;
}`,
			desc: "cpp AC",
		},
		{
			lang: "python",
			code: `import sys
for line in sys.stdin:
    parts = line.split()
    if len(parts) >= 2:
        print(int(parts[0]) + int(parts[1]))
`,
			desc: "python AC",
		},
		{
			lang: "go",
			code: `package main
import (
    "fmt"
)
func main() {
    var a, b int
    if _, err := fmt.Scan(&a, &b); err == nil {
        fmt.Println(a + b)
    }
}`,
			desc: "go AC",
		},
		{
			lang: "cpp",
			code: `#include <iostream>
using namespace std;
int main() {
    int a, b;
    if (cin >> a >> b) {
        cout << (a - b) << endl; // Wrong Answer
    }
    return 0;
}`,
			desc: "cpp WA",
		},
		{
			lang: "python",
			code: `import time
while True:
    time.sleep(1) # Time Limit Exceeded
`,
			desc: "python TLE",
		},
		{
			lang: "go",
			code: `package main
func main() {
    panic("explicit panic for RE test") // Runtime Error
}`,
			desc: "go RE",
		},
		{
			lang: "cpp",
			code: `#include <iostream>
#include <vector>
using namespace std;
int main() {
    // Attempt to allocate ~400MB memory (limit is 256MB)
    vector<char>* v = new vector<char>(400 * 1024 * 1024, 'a');
    cout << v->size() << endl;
    return 0;
}`,
			desc: "cpp MLE",
		},
	}

	for _, l := range languages {
		submissionID := uuid.New()
		log.Printf("Creating %s (%s) submission: %s\n", l.lang, l.desc, submissionID)
		_, err = db.Exec(`
			INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id)
			VALUES ($1, $2, $3, $4, 'PENDING', 'Queued', NULL, NULL, now(), $5)
		`, submissionID, problemID, l.code, l.lang, userID)
		if err != nil {
			log.Fatalf("Failed to insert submission: %v", err)
		}

		log.Println("Publishing submission to RabbitMQ...")
		if err := services.PublishSubmission(problemID, submissionID); err != nil {
			log.Fatalf("Failed to publish submission: %v", err)
		}
	}

	log.Println("Submissions published. Waiting 30 seconds for judge to process...")
	time.Sleep(30 * time.Second)

	log.Println("Querying submission results...")
	rows, err := db.Query(`
		SELECT id, language, verdict, status, time_spent, average_memory_usage 
		FROM "sustoj"."Submissions" 
		WHERE problem_id = $1
	`, problemID)
	if err != nil {
		log.Fatalf("Failed to query submissions: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id, lang, verdict, status string
		var timeSpent, avgMem *int64
		if err := rows.Scan(&id, &lang, &verdict, &status, &timeSpent, &avgMem); err != nil {
			log.Fatalf("Failed to scan row: %v", err)
		}
		var tsVal, amVal int64
		if timeSpent != nil {
			tsVal = *timeSpent
		}
		if avgMem != nil {
			amVal = *avgMem
		}
		log.Printf("Result -> ID: %s | Lang: %s | Verdict: %s | Status: %s | Time: %d ms | Mem: %d bytes\n",
			id, lang, verdict, status, tsVal, amVal)
	}
}
