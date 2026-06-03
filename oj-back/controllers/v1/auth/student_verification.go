package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// RequestStudentOTPRequest represents the payload to request a student email verification OTP.
type RequestStudentOTPRequest struct {
	StudentEmail string `json:"student_email" binding:"required,email"`
}

// VerifyStudentOTPRequest represents the payload to verify student email OTP and link it.
type VerifyStudentOTPRequest struct {
	StudentEmail string `json:"student_email" binding:"required,email"`
	OTP          string `json:"otp" binding:"required,len=6"`
}

// generateStudentVerificationOTP creates an unbiased secure random 6-digit numeric OTP.
func generateStudentVerificationOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}


// @Summary		Request Student Verification OTP
// @Description	Sends a 6-digit OTP to the user's student email for verification. Requires authentication.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		RequestStudentOTPRequest	true	"Student email address"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/verify-student/otp [post]
func V1RequestStudentVerificationOTPController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	var req RequestStudentOTPRequest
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

	// Email domain check: Must be @student.sust.edu
	studentEmailLower := strings.ToLower(req.StudentEmail)
	if !strings.HasSuffix(studentEmailLower, "@student.sust.edu") {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Only student.sust.edu emails are allowed for student verification",
			},
		})
		return
	}

	db := database.GetDB()

	// Check if this student email is already linked to another user account
	var count int
	emailCheckQuery := `SELECT COUNT(1) FROM "sustoj"."Users" WHERE student_email = $1 AND id != $2`
	err := db.Get(&count, emailCheckQuery, studentEmailLower, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query student email uniqueness check", "error", err, "studentEmail", studentEmailLower, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if count > 0 {
		c.JSON(http.StatusConflict, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "This student email is already associated with another account",
			},
		})
		return
	}

	// Generate secure 6-digit OTP
	otp, err := generateStudentVerificationOTP()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to generate secure student verification OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Save OTP to EmailVerifications table (expires in 15 mins)
	id := uuid.New()
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	createdAt := time.Now().UTC()

	hashedOTP := hashOTP(otp)
	insertQuery := `
		INSERT INTO "sustoj"."EmailVerifications" (id, email, otp, purpose, expires_at, used, created_at, user_id)
		VALUES ($1, $2, $3, 'student_verification', $4, false, $5, $6)
	`
	_, err = db.Exec(insertQuery, id, studentEmailLower, hashedOTP, expiresAt, createdAt, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert student verification OTP into database", "error", err, "email", studentEmailLower)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Send OTP using the global email service
	err = services.CurrentEmailService.SendStudentVerificationOTP(studentEmailLower, otp)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to send student verification OTP email", "error", err, "email", studentEmailLower)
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

// @Summary		Verify Student Email
// @Description	Verifies the OTP and links the student email to the authenticated user.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		VerifyStudentOTPRequest	true	"Student email and OTP"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/verify-student/verify [post]
func V1VerifyStudentEmailController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	var req VerifyStudentOTPRequest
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

	studentEmailLower := strings.ToLower(req.StudentEmail)
	db := database.GetDB()
	// Start database transaction immediately for SELECT FOR UPDATE and update queries
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin student verification transaction", "error", err)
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
 
	// Verify if the OTP exists, matches, is unused, is not expired, belongs to 'student_verification' purpose, and is bound to this user (using FOR UPDATE to prevent TOCTOU race condition)
	var otpRecord v1_models.EmailVerification
	nowUTC := time.Now().UTC()
	otpQuery := `
		SELECT id, user_id, email, otp, purpose, expires_at, used, attempts, created_at
		FROM "sustoj"."EmailVerifications"
		WHERE email = $1 AND purpose = 'student_verification' AND used = false AND expires_at > $2 AND user_id = $3
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE
	`
	err = tx.Get(&otpRecord, otpQuery, studentEmailLower, nowUTC, user.ID)
 
	if err == nil && otpRecord.Attempts >= 5 {
		_, _ = tx.Exec(`UPDATE "sustoj"."EmailVerifications" SET used = true WHERE id = $1`, otpRecord.ID)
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
	hashedSubmitted := hashOTP(req.OTP)
	var dbOTP string
	if err == nil {
		dbOTP = otpRecord.OTP
	} else {
		// Use dummy OTP if no active OTP was found
		dbOTP = hashOTP("xxxxxx")
	}

	otpMatches := subtle.ConstantTimeCompare([]byte(hashedSubmitted), []byte(dbOTP)) == 1
 
	if err != nil || !otpMatches {
		if err == nil {
			newAttempts := otpRecord.Attempts + 1
			if newAttempts >= 5 {
				_, _ = tx.Exec(`UPDATE "sustoj"."EmailVerifications" SET attempts = $1, used = true WHERE id = $2`, newAttempts, otpRecord.ID)
				_ = tx.Commit()
				c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "Too many failed attempts. This OTP has been invalidated. Please request a new one.",
					},
				})
				return
			}
			_, _ = tx.Exec(`UPDATE "sustoj"."EmailVerifications" SET attempts = $1 WHERE id = $2`, newAttempts, otpRecord.ID)
			_ = tx.Commit()
		}
 
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			slog.WarnContext(c.Request.Context(), "invalid or expired student verification OTP submission attempt", "email", studentEmailLower)
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Invalid or expired OTP",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query student verification OTP from database", "error", err, "email", studentEmailLower)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// 1. Update user
	updateUserQuery := `
		UPDATE "sustoj"."Users"
		SET student_email = $1, verified = true, updated_at = $2
		WHERE id = $3
	`
	_, err = tx.Exec(updateUserQuery, studentEmailLower, nowUTC, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to link student email and update user verification in transaction", "error", err, "userID", user.ID, "studentEmail", studentEmailLower)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// 2. Invalidate OTP
	updateOTPQuery := `UPDATE "sustoj"."EmailVerifications" SET used = true WHERE id = $1`
	_, err = tx.Exec(updateOTPQuery, otpRecord.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to invalidate student verification OTP in transaction", "error", err, "otpID", otpRecord.ID)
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
		slog.ErrorContext(c.Request.Context(), "failed to commit student verification transaction", "error", err)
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
		Data:    "Student email verified and linked successfully",
	})
}
