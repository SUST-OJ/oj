// Package testhelpers provides shared setup utilities for integration tests.
package testhelpers

import (
	"log"
	"os"
	"sust-oj/back/database"
	"sust-oj/back/services"

	_ "github.com/lib/pq"
)

// Setup connects to the database and initialises S3 and the email service.
// Migrations are applied by the Makefile before tests run.
// Call os.Exit(m.Run()) after this in every TestMain.
func Setup() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable"
	}

	if err := database.InitDB(dsn); err != nil {
		log.Fatalf("testhelpers: failed to connect to database: %v", err)
	}

	s3Endpoint := os.Getenv("S3_ENDPOINT")
	if s3Endpoint == "" {
		s3Endpoint = "http://localhost:9000"
	}
	if err := services.InitS3(s3Endpoint, "us-east-1", "rustfsadmin", "rustfsadmin", "sustoj-verifications"); err != nil {
		log.Fatalf("testhelpers: failed to initialise S3: %v", err)
	}

	// Use the console email service during tests — no real emails sent
	services.InitEmailService("", 0, "", "", "")
}
