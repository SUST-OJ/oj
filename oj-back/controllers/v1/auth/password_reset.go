package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// RequestOTPRequest represents the payload to request a password reset OTP.
type RequestOTPRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// ResetPasswordRequest represents the payload to reset password using an OTP.
type ResetPasswordRequest struct {
	Email    string `json:"email" binding:"required,email"`
	OTP      string `json:"otp" binding:"required,len=6"`
	Password string `json:"password" binding:"required,min=6"`
}

// generateSecureOTP creates a secure random 6-digit numeric OTP.
func generateSecureOTP() (string, error) {
	var table = [...]byte{'1', '2', '3', '4', '5', '6', '7', '8', '9', '0'}
	bytes := make([]byte, 6)
	n, err := io.ReadAtLeast(rand.Reader, bytes, 6)
	if n != 6 || err != nil {
		return "", err
	}
	for i := 0; i < len(bytes); i++ {
		bytes[i] = table[int(bytes[i])%len(table)]
	}
	return string(bytes), nil
}

// @Summary		Request Password Reset OTP
// @Description	Sends a 6-digit OTP to the user's email if they are registered.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			request	body		RequestOTPRequest	true	"Email address"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/password-reset/otp [post]
func V1RequestPasswordResetOTPController(c *gin.Context) {
	var req RequestOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		details := make(map[string]string)
		var vErr validator.ValidationErrors
		if errors.As(err, &vErr) {
			for _, f := range vErr {
				details[f.Field()] = "Failed validation: " + f.Tag()
			}
		} else {
			details["body"] = "Invalid request JSON"
		}

		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: details,
			},
		})
		return
	}

	db := database.GetDB()

	// Check if user exists with this email
	var count int
	userCheckQuery := `SELECT COUNT(1) FROM "sustoj"."Users" WHERE email = $1`
	err := db.Get(&count, userCheckQuery, req.Email)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query user email check for OTP", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if count == 0 {
		// Avoid leaking whether an email is registered.
		slog.WarnContext(c.Request.Context(), "password reset OTP requested for unregistered email", "email", req.Email)
		c.JSON(http.StatusOK, v1_models.StatusResponse{
			Success: true,
			Data:    "OTP sent successfully",
		})
		return
	}

	// Generate secure 6-digit OTP
	otp, err := generateSecureOTP()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to generate secure OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Save OTP to PasswordResets table (expires in 15 mins)
	id := uuid.New()
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	createdAt := time.Now().UTC()

	insertQuery := `
		INSERT INTO "sustoj"."PasswordResets" (id, email, otp, expires_at, used, created_at)
		VALUES ($1, $2, $3, $4, false, $5)
	`
	_, err = db.Exec(insertQuery, id, req.Email, otp, expiresAt, createdAt)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert OTP into database", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Send OTP using the global email service
	err = services.CurrentEmailService.SendPasswordResetOTP(req.Email, otp)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to send OTP email", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "OTP sent successfully",
	})
}

// @Summary		Reset Password
// @Description	Resets a user's password using the OTP sent to their email.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			request	body		ResetPasswordRequest	true	"OTP and New Password"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/password-reset/reset [post]
func V1ResetPasswordController(c *gin.Context) {
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		details := make(map[string]string)
		var vErr validator.ValidationErrors
		if errors.As(err, &vErr) {
			for _, f := range vErr {
				details[f.Field()] = "Failed validation: " + f.Tag()
			}
		} else {
			details["body"] = "Invalid request JSON"
		}

		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: details,
			},
		})
		return
	}

	db := database.GetDB()
 
	// Start a database transaction immediately to handle SELECT FOR UPDATE
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin password reset transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer func() {
		_ = tx.Rollback()
	}()
 
	// Verify if the OTP exists, matches, is unused, and is not expired (using FOR UPDATE to prevent TOCTOU race condition)
	var otpRecord v1_models.PasswordReset
	nowUTC := time.Now().UTC()
	otpQuery := `
		SELECT id, email, otp, expires_at, used, attempts, created_at
		FROM "sustoj"."PasswordResets"
		WHERE email = $1 AND used = false AND expires_at > $2
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE
	`
	err = tx.Get(&otpRecord, otpQuery, req.Email, nowUTC)
 
	if err == nil && otpRecord.Attempts >= 5 {
		_, _ = tx.Exec(`UPDATE "sustoj"."PasswordResets" SET used = true WHERE id = $1`, otpRecord.ID)
		_ = tx.Commit()
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Too many failed attempts. This OTP has been invalidated. Please request a new one.",
			},
		})
		return
	}
 
	// Secure constant-time comparison
	var dbOTP string
	if err == nil {
		dbOTP = otpRecord.OTP
	} else {
		// Use dummy OTP if no active OTP was found
		dbOTP = "xxxxxx"
	}
 
	otpMatches := subtle.ConstantTimeCompare([]byte(req.OTP), []byte(dbOTP)) == 1
 
	if err != nil || !otpMatches {
		if err == nil {
			newAttempts := otpRecord.Attempts + 1
			if newAttempts >= 5 {
				_, _ = tx.Exec(`UPDATE "sustoj"."PasswordResets" SET attempts = $1, used = true WHERE id = $2`, newAttempts, otpRecord.ID)
				_ = tx.Commit()
				c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "Too many failed attempts. This OTP has been invalidated. Please request a new one.",
					},
				})
				return
			}
			_, _ = tx.Exec(`UPDATE "sustoj"."PasswordResets" SET attempts = $1 WHERE id = $2`, newAttempts, otpRecord.ID)
			_ = tx.Commit()
		}
 
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			slog.WarnContext(c.Request.Context(), "invalid or expired OTP submission attempt", "email", req.Email)
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Invalid or expired OTP",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query OTP from database", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// Fetch user ID to revoke active sessions
	var userID uuid.UUID
	userQuery := `SELECT id FROM "sustoj"."Users" WHERE email = $1`
	err = tx.Get(&userID, userQuery, req.Email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "User not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query user ID for password reset", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// Hash the new password using bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to hash new password", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// 1. Update user password
	updateUserQuery := `UPDATE "sustoj"."Users" SET password = $1, updated_at = $2 WHERE id = $3`
	_, err = tx.Exec(updateUserQuery, string(hashedPassword), nowUTC, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update user password in transaction", "error", err, "userID", userID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// 2. Invalidate OTP
	updateOTPQuery := `UPDATE "sustoj"."PasswordResets" SET used = true WHERE id = $1`
	_, err = tx.Exec(updateOTPQuery, otpRecord.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to invalidate OTP in transaction", "error", err, "otpID", otpRecord.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// Commit Transaction
	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit password reset transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// 3. Revoke all active sessions for this user remotely (force re-login everywhere)
	err = services.RevokeAllUserSessions(userID)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to revoke active sessions after password reset", "error", err, "userID", userID)
	}
 
	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "Password reset successfully",
	})
}
