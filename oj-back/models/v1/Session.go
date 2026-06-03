package v1_models

import (
	"time"

	"github.com/google/uuid"
)

// Session represents the "sustoj"."Sessions" database table.
type Session struct {
	ID           uuid.UUID `db:"id" json:"id"`
	UserID       uuid.UUID `db:"user_id" json:"user_id"`
	Token        string    `db:"token" json:"token"`
	UserAgent    *string   `db:"user_agent" json:"user_agent,omitempty"`
	IPAddress    *string   `db:"ip_address" json:"ip_address,omitempty"`
	ExpiresAt    time.Time `db:"expires_at" json:"expires_at"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	LastActiveAt time.Time `db:"last_active_at" json:"last_active_at"`
}

// PasswordReset represents the "sustoj"."PasswordResets" database table.
type PasswordReset struct {
	ID        uuid.UUID `db:"id" json:"id"`
	Email     string    `db:"email" json:"email"`
	OTP       string    `db:"otp" json:"otp"`
	ExpiresAt time.Time `db:"expires_at" json:"expires_at"`
	Used      bool      `db:"used" json:"used"`
	Attempts  int       `db:"attempts" json:"attempts"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// EmailVerification represents the "sustoj"."EmailVerifications" database table.
type EmailVerification struct {
	ID        uuid.UUID  `db:"id" json:"id"`
	UserID    *uuid.UUID `db:"user_id" json:"user_id"`
	Email     string     `db:"email" json:"email"`
	OTP       string     `db:"otp" json:"otp"`
	Purpose   string     `db:"purpose" json:"purpose"`
	ExpiresAt time.Time  `db:"expires_at" json:"expires_at"`
	Used      bool       `db:"used" json:"used"`
	Attempts  int        `db:"attempts" json:"attempts"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
}

// ManualVerification represents the "sustoj"."ManualVerifications" database table.
type ManualVerification struct {
	ID             uuid.UUID `db:"id" json:"id"`
	UserID         uuid.UUID `db:"user_id" json:"user_id"`
	StudentID      string    `db:"student_id" json:"student_id"`
	IDCardPhotoURL string    `db:"id_card_photo_url" json:"id_card_photo_url"`
	Status         string    `db:"status" json:"status"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
}
