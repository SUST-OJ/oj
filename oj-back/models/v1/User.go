package v1_models

import (
	"time"

	"github.com/google/uuid"
)

// UserType represents the role of a user in SUST-OJ.
type UserType string

const (
	UserTypeStudent       UserType = "student"
	UserTypeAdmin         UserType = "admin"
	UserTypeProblemSetter UserType = "problem_setter"
)

// User represents the "sustoj"."Users" database table.
type User struct {
	ID           uuid.UUID `db:"id" json:"id"`
	Type         UserType  `db:"type" json:"type"`
	FullName     string    `db:"full_name" json:"full_name"`
	Username     string    `db:"username" json:"username"`
	Password     string    `db:"password" json:"-"` // Omit password from json responses
	StudentEmail *string   `db:"student_email" json:"student_email,omitempty"`
	Email        string    `db:"email" json:"email"`
	Verified     bool      `db:"verified" json:"verified"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
}
