package users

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
)

// UpdateMeRequest represents the payload to update self profile (name only).
type UpdateMeRequest struct {
	FullName string `json:"full_name" binding:"required,min=2,max=100"`
}

// RequestEmailChangeOTPRequest is the payload to initiate an email change.
type RequestEmailChangeOTPRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// ConfirmEmailChangeRequest is the payload to confirm an email change using an OTP.
type ConfirmEmailChangeRequest struct {
	Email               string `json:"email" binding:"required,email"`
	Password            string `json:"password" binding:"required"`
	OTP                 string `json:"otp" binding:"required,len=6"`
	RevokeOtherSessions *bool  `json:"revoke_other_sessions"`
}

// UserProfileResponse represents the user data returned in API responses.
type UserProfileResponse struct {
	ID           string             `json:"id"`
	Type         v1_models.UserType `json:"type"`
	FullName     string             `json:"full_name"`
	Username     string             `json:"username"`
	StudentEmail *string            `json:"student_email,omitempty"`
	Email        string             `json:"email"`
	Verified     bool               `json:"verified"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

func toUserProfileResponse(user v1_models.User) UserProfileResponse {
	return UserProfileResponse{
		ID:           user.ID.String(),
		Type:         user.Type,
		FullName:     user.FullName,
		Username:     user.Username,
		StudentEmail: user.StudentEmail,
		Email:        user.Email,
		Verified:     user.Verified,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
	}
}

// generateEmailChangeOTP creates an unbiased secure random 6-digit numeric OTP.
func generateEmailChangeOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// @Summary		Get Current User
// @Description	Returns the currently authenticated user's profile.
// @Tags			Users
// @Produce		json
// @Security		BearerAuth
// @Success		200	{object}	v1_models.StatusResponse{data=UserProfileResponse}
// @Failure		401	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/users/me [get]
func V1GetMeController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Authentication required"},
		})
		return
	}

	user, ok := val.(v1_models.User)
	if !ok {
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    toUserProfileResponse(user),
	})
}

// @Summary		Update Current User
// @Description	Updates the currently authenticated user's display name. Email changes require a separate OTP-verified flow.
// @Tags			Users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		UpdateMeRequest	true	"Updated profile details"
// @Success		200		{object}	v1_models.StatusResponse{data=UserProfileResponse}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users/me [put]
func V1UpdateMeController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Authentication required"},
		})
		return
	}
	currentUser := val.(v1_models.User)

	var req UpdateMeRequest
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
			Error:   &v1_models.ApiError{Message: "Validation failed", Details: details},
		})
		return
	}

	db := database.GetDB()
	now := time.Now().UTC()

	_, err := db.Exec(
		`UPDATE "sustoj"."Users" SET full_name = $1, updated_at = $2 WHERE id = $3`,
		req.FullName, now, currentUser.ID,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update user full_name", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	var updatedUser v1_models.User
	if err := db.Get(&updatedUser, `
		SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
		FROM "sustoj"."Users" WHERE id = $1`, currentUser.ID); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to fetch updated user after profile update", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}
	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    toUserProfileResponse(updatedUser),
	})
}

// @Summary		Request Email Change OTP
// @Description	Sends a 6-digit OTP to the new email address to confirm an email change. Requires the current account password.
// @Tags			Users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		RequestEmailChangeOTPRequest	true	"New email and current password"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users/me/email/otp [post]
func V1RequestEmailChangeOTPController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Authentication required"},
		})
		return
	}
	currentUser := val.(v1_models.User)

	var req RequestEmailChangeOTPRequest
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
			Error:   &v1_models.ApiError{Message: "Validation failed", Details: details},
		})
		return
	}

	// Reject student.sust.edu as a personal email
	if strings.HasSuffix(strings.ToLower(req.Email), "@student.sust.edu") {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "student.sust.edu addresses cannot be used as a personal email. Verify your student status separately.",
			},
		})
		return
	}

	// Reject if new email is the same as current
	if strings.EqualFold(req.Email, currentUser.Email) {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "New email must be different from your current email"},
		})
		return
	}

	// Verify current password
	if err := services.CompareHashAndPassword(currentUser.Password, req.Password); err != nil {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Incorrect password"},
		})
		return
	}

	db := database.GetDB()

	// Ensure the new email is not already in use by another account
	var emailCount int
	if err := db.Get(&emailCount, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE email = $1 AND id != $2`, req.Email, currentUser.ID); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to check email uniqueness for email change OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}
	if emailCount > 0 {
		c.JSON(http.StatusConflict, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Email address is already in use"},
		})
		return
	}

	// Generate OTP and persist it
	otp, err := generateEmailChangeOTP()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to generate email change OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	id := uuid.New()
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	createdAt := time.Now().UTC()

	hashedOTP := hashOTP(otp)
	_, err = db.Exec(
		`INSERT INTO "sustoj"."EmailVerifications" (id, email, otp, purpose, expires_at, used, created_at, user_id)
		 VALUES ($1, $2, $3, 'email_change', $4, false, $5, $6)`,
		id, strings.ToLower(req.Email), hashedOTP, expiresAt, createdAt, currentUser.ID,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to store email change OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// Send OTP to the new email address
	if err := services.CurrentEmailService.SendEmailChangeOTP(req.Email, otp); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to send email change OTP", "error", err, "email", req.Email)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "OTP sent to new email address",
	})
}

// @Summary		Confirm Email Change
// @Description	Applies an email address change after verifying the OTP sent to the new address and the current account password.
// @Tags			Users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		ConfirmEmailChangeRequest	true	"New email, current password, and OTP"
// @Success		200		{object}	v1_models.StatusResponse{data=UserProfileResponse}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users/me/email [put]
func V1ConfirmEmailChangeController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Authentication required"},
		})
		return
	}
	currentUser := val.(v1_models.User)

	var req ConfirmEmailChangeRequest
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
			Error:   &v1_models.ApiError{Message: "Validation failed", Details: details},
		})
		return
	}

	// Reject student.sust.edu
	if strings.HasSuffix(strings.ToLower(req.Email), "@student.sust.edu") {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "student.sust.edu addresses cannot be used as a personal email.",
			},
		})
		return
	}

	// Reject same-as-current
	if strings.EqualFold(req.Email, currentUser.Email) {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "New email must be different from your current email"},
		})
		return
	}

	// Verify current password
	if err := services.CompareHashAndPassword(currentUser.Password, req.Password); err != nil {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Incorrect password"},
		})
		return
	}

	db := database.GetDB()

	// Start transaction immediately for SELECT FOR UPDATE and update queries (inside transaction to prevent TOCTOU races)
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin email change transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}
	defer func() { _ = tx.Rollback() }()

	// Ensure the new email is still not taken
	var emailCount int
	if err := tx.Get(&emailCount, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE email = $1 AND id != $2`, req.Email, currentUser.ID); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to check email uniqueness on confirm", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}
	if emailCount > 0 {
		c.JSON(http.StatusConflict, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Email address is already in use"},
		})
		return
	}

	// Validate OTP (using FOR UPDATE to prevent TOCTOU race condition)
	newEmailLower := strings.ToLower(req.Email)
	nowUTC := time.Now().UTC()
	var otpRecord v1_models.EmailVerification
	err = tx.Get(&otpRecord, `
		SELECT id, user_id, email, otp, purpose, expires_at, used, attempts, created_at
		FROM "sustoj"."EmailVerifications"
		WHERE email = $1 AND purpose = 'email_change' AND used = false AND expires_at > $2 AND user_id = $3
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE`,
		newEmailLower, nowUTC, currentUser.ID,
	)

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
			slog.WarnContext(c.Request.Context(), "invalid or expired email change OTP", "email", newEmailLower)
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Invalid or expired OTP"},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query email change OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	_, err = tx.Exec(
		`UPDATE "sustoj"."Users" SET email = $1, updated_at = $2 WHERE id = $3`,
		newEmailLower, nowUTC, currentUser.ID,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update user email", "error", err, "userID", currentUser.ID)
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			c.JSON(http.StatusConflict, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Email address is already in use"},
			})
			return
		}
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	_, err = tx.Exec(`UPDATE "sustoj"."EmailVerifications" SET used = true WHERE id = $1`, otpRecord.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to invalidate email change OTP", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	if err = tx.Commit(); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit email change transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	if req.RevokeOtherSessions != nil && *req.RevokeOtherSessions {
		sessionTokenVal, exists := c.Get("session_token")
		if exists {
			sessionToken, ok := sessionTokenVal.(string)
			if ok {
				err := services.RevokeOtherUserSessions(currentUser.ID, sessionToken)
				if err != nil {
					slog.WarnContext(c.Request.Context(), "failed to revoke other user sessions on email change", "error", err, "userID", currentUser.ID)
				}
			}
		}
	}

	var updatedUser v1_models.User
	_ = db.Get(&updatedUser, `
		SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
		FROM "sustoj"."Users" WHERE id = $1`, currentUser.ID)

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    toUserProfileResponse(updatedUser),
	})
}

// DeleteMeRequest represents the payload to confirm account deletion.
type DeleteMeRequest struct {
	Password string `json:"password" binding:"required"`
}

// @Summary		Delete Me
// @Description	Deletes the currently authenticated user's account and terminates their active sessions.
// @Tags			Users
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		DeleteMeRequest	true	"Password confirmation"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users/me [delete]
func V1DeleteMeController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Authentication required"},
		})
		return
	}

	currentUser, ok := val.(v1_models.User)
	if !ok {
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	var req DeleteMeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Password confirmation is required"},
		})
		return
	}

	// Verify password
	if err := services.CompareHashAndPassword(currentUser.Password, req.Password); err != nil {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Incorrect password"},
		})
		return
	}

	db := database.GetDB()

	// Prevent deleting the last admin
	if currentUser.Type == v1_models.UserTypeAdmin {
		var adminCount int
		err := db.Get(&adminCount, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE type = 'admin' AND id != $1`, currentUser.ID)
		if err == nil && adminCount == 0 {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Cannot delete the only remaining admin in the system. Please promote another user first.",
				},
			})
			return
		}
	}

	// Revoke sessions first (to prevent session queries of a non-existent user)
	err := services.RevokeAllUserSessions(currentUser.ID)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to revoke active sessions on account deletion", "error", err, "userID", currentUser.ID)
	}

	const ghostUserIDStr = "de1e7ed0-0000-0000-0000-000000000000"
	if currentUser.ID.String() == ghostUserIDStr {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Cannot delete the system ghost user"},
		})
		return
	}

	// Delete user transactionally to reassign submissions to the ghost user
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin delete user transaction", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}
	defer func() {
		_ = tx.Rollback()
	}()

	// 1. Reassign submissions to the ghost user
	const ghostUserID = "de1e7ed0-0000-0000-0000-000000000000"
	_, err = tx.Exec(`UPDATE "sustoj"."Submissions" SET author_id = $1 WHERE author_id = $2`, ghostUserID, currentUser.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to reassign user submissions to ghost user", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// 2. Delete user
	_, err = tx.Exec(`DELETE FROM "sustoj"."Users" WHERE id = $1`, currentUser.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete user account from DB", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit delete user transaction", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "Account deleted successfully",
	})
}
