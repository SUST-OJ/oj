package database

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

var db *sqlx.DB

// InitDB initializes the Postgres database connection pool using sqlx.
func InitDB(dsn string) error {
	var err error
	db, err = sqlx.Connect("postgres", dsn)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	return nil
}

// GetDB returns the active database connection pool.
func GetDB() *sqlx.DB {
	return db
}
