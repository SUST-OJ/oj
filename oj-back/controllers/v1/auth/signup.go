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
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

// SignupOTPRequest represents the payload to request a signup OTP.
type SignupOTPRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// SignupRequest represents the payload for user registration.
type SignupRequest struct {
	Username string `json:"username" binding:"required,min=3,max=20,alphanum"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	FullName string `json:"full_name" binding:"required,min=2,max=100"`
	OTP      string `json:"otp" binding:"required,len=6"`
}

// generateSignupOTP creates an unbiased secure random 6-digit numeric OTP.
func generateSignupOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}


// @Summary		Request Signup OTP
// @Description	Sends a 6-digit OTP to the provided email for signup verification.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			request	body		SignupOTPRequest	true	"Email address"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/signup/otp [post]
func V1RequestSignupOTPController(c *gin.Context) {
	var req SignupOTPRequest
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

	// Reject student.sust.edu — that domain is reserved for academic verification only
	if strings.HasSuffix(strings.ToLower(req.Email), "@student.sust.edu") {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "student.sust.edu addresses cannot be used as a personal email. Use your personal email to register, then verify your student status separately.",
			},
		})
		return
	}

	// Check if email already exists
	var count int
	emailCheckQuery := `SELECT COUNT(1) FROM "sustoj"."Users" WHERE email = $1`
	err := db.Get(&count, emailCheckQuery, req.Email)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query user email check for signup OTP", "error", err, "email", req.Email)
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
				Message: "Email already exists",
			},
		})
		return
	}

	// Generate secure 6-digit OTP
	otp, err := generateSignupOTP()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to generate secure signup OTP", "error", err)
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
		INSERT INTO "sustoj"."EmailVerifications" (id, email, otp, purpose, expires_at, used, created_at)
		VALUES ($1, $2, $3, 'signup', $4, false, $5)
	`
	_, err = db.Exec(insertQuery, id, req.Email, hashedOTP, expiresAt, createdAt)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert signup OTP into database", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Send OTP using the global email service
	err = services.CurrentEmailService.SendSignupOTP(req.Email, otp)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to send signup OTP email", "error", err, "email", req.Email)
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

// UserResponse represents the newly registered user data.
type UserResponse struct {
	ID           uuid.UUID          `json:"id"`
	Type         v1_models.UserType `json:"type"`
	FullName     string             `json:"full_name"`
	Username     string             `json:"username"`
	StudentEmail *string            `json:"student_email,omitempty"`
	Email        string             `json:"email"`
	Verified     bool               `json:"verified"`
	CreatedAt    time.Time          `json:"created_at"`
}

// @Summary		Signup
// @Description	Registers a new user using a personal email and the OTP sent to it.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			request	body		SignupRequest	true	"Signup details with OTP"
// @Success		201		{object}	v1_models.StatusResponse{data=UserResponse}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/signup [post]
func V1SignupController(c *gin.Context) {
	var req SignupRequest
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

	// Reject student.sust.edu — that domain is reserved for academic verification only
	if strings.HasSuffix(strings.ToLower(req.Email), "@student.sust.edu") {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "student.sust.edu addresses cannot be used as a personal email. Use your personal email to register, then verify your student status separately.",
			},
		})
		return
	}

	// Start transaction immediately for SELECT FOR UPDATE and signup queries (inside transaction to prevent TOCTOU races)
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin signup transaction", "error", err)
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

	// Check if username or email already exists
	var count int
	checkQuery := `SELECT COUNT(1) FROM "sustoj"."Users" WHERE username = $1 OR email = $2`
	err = tx.Get(&count, checkQuery, req.Username, req.Email)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query user count for signup inside tx", "error", err, "username", req.Username, "email", req.Email)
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
				Message: "Username or Email already exists",
			},
		})
		return
	}
 
	// Verify if the signup OTP exists, matches, is unused, and is not expired (using FOR UPDATE to prevent TOCTOU race condition)
	var otpRecord v1_models.EmailVerification
	nowUTC := time.Now().UTC()
	otpQuery := `
		SELECT id, email, otp, purpose, expires_at, used, attempts, created_at
		FROM "sustoj"."EmailVerifications"
		WHERE email = $1 AND purpose = 'signup' AND used = false AND expires_at > $2
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE
	`
	err = tx.Get(&otpRecord, otpQuery, req.Email, nowUTC)
 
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
			slog.WarnContext(c.Request.Context(), "invalid or expired signup OTP submission attempt", "email", req.Email)
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Invalid or expired OTP",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query signup OTP from database", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// Hash the password using bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to generate bcrypt password hash", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	userID := uuid.New()
	userType := v1_models.UserTypeStudent // Public signup defaults to student
	verified := false                     // Not verified yet as student
 
	// 1. Insert user
	insertQuery := `
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, $7, $8, $8)
	`
	_, err = tx.Exec(insertQuery, userID, userType, req.FullName, req.Username, string(hashedPassword), req.Email, verified, nowUTC)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert new user into DB during signup transaction", "error", err, "username", req.Username, "email", req.Email)
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			var errMsg string = "Username or Email already exists"
			if pqErr.Constraint == "Users_username_key" {
				errMsg = "Username already exists"
			} else if pqErr.Constraint == "Users_email_key" {
				errMsg = "Email already exists"
			}
			c.JSON(http.StatusConflict, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: errMsg,
				},
			})
			return
		}
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
 
	// 2. Invalidate signup OTP
	updateOTPQuery := `UPDATE "sustoj"."EmailVerifications" SET used = true WHERE id = $1`
	_, err = tx.Exec(updateOTPQuery, otpRecord.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to invalidate signup OTP in transaction", "error", err, "otpID", otpRecord.ID)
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
		slog.ErrorContext(c.Request.Context(), "failed to commit signup transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Prepare user response (excluding password)

	c.JSON(http.StatusCreated, v1_models.StatusResponse{
		Success: true,
		Data: UserResponse{
			ID:           userID,
			Type:         userType,
			FullName:     req.FullName,
			Username:     req.Username,
			StudentEmail: nil,
			Email:        req.Email,
			Verified:     verified,
			CreatedAt:    nowUTC,
		},
	})
}
