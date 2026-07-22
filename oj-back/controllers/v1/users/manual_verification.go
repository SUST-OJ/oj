package users

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ReviewVerificationRequest represents the payload for admin review.
type ReviewVerificationRequest struct {
	Status string `json:"status" binding:"required,oneof=approved rejected"`
}

// @Summary		Submit Manual Verification
// @Description	Handles manual verification form submission.
// @Tags			Users
// @Accept			multipart/form-data
// @Produce		json
// @Security		BearerAuth
// @Param			student_id		formData	string	true	"Student ID"
// @Param			id_card_photo	formData	file	true	"ID card photo (max 5MB)"
// @Success		201				{object}	v1_models.StatusResponse{data=v1_models.ManualVerification}
// @Failure		400				{object}	v1_models.StatusResponse
// @Failure		401				{object}	v1_models.StatusResponse
// @Failure		500				{object}	v1_models.StatusResponse
// @Router			/v1/users/verify-manual [post]
func V1SubmitManualVerificationController(c *gin.Context) {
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

	studentID := c.PostForm("student_id")
	if strings.TrimSpace(studentID) == "" {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: map[string]string{"student_id": "Student ID is required"},
			},
		})
		return
	}

	// Get file from multipart form
	file, err := c.FormFile("id_card_photo")
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: map[string]string{"id_card_photo": "ID card photo is required"},
			},
		})
		return
	}

	// Validate file size (max 5MB)
	if file.Size > 5*1024*1024 {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: map[string]string{"id_card_photo": "File size exceeds the limit of 5MB"},
			},
		})
		return
	}

	// Validate file type (do not trust client-supplied Content-Type)
	srcForDetect, err := file.Open()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to open uploaded file for type detection", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	buf := make([]byte, 512)
	n, _ := srcForDetect.Read(buf)
	_ = srcForDetect.Close()

	contentType := http.DetectContentType(buf[:n])
	if !strings.HasPrefix(contentType, "image/") {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: map[string]string{"id_card_photo": "Only image files are allowed"},
			},
		})
		return
	}

	db := database.GetDB()

	// Check if user is already verified
	if user.Verified {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Account is already verified",
			},
		})
		return
	}

	// Check if user already has an active pending or approved manual verification
	var existing v1_models.ManualVerification
	checkQuery := `
		SELECT id, user_id, student_id, id_card_photo_url, status, created_at, updated_at
		FROM "sustoj"."ManualVerifications"
		WHERE user_id = $1 AND status IN ('pending', 'approved')
		ORDER BY created_at DESC
		LIMIT 1
	`
	err = db.Get(&existing, checkQuery, user.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.ErrorContext(c.Request.Context(), "failed to query existing manual verifications", "error", err, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if err == nil {
		if existing.Status == "approved" {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Account is already verified",
				},
			})
			return
		}
		if existing.Status == "pending" {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "A manual verification request is already pending review",
				},
			})
			return
		}
	}

	// Open file to upload
	src, err := file.Open()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to open uploaded file", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer src.Close()

	// Upload to S3
	verificationID := uuid.New()
	s3Key := fmt.Sprintf("manual-verifications/%s/%s-%s", user.ID.String(), verificationID.String(), file.Filename)
	photoURL, err := services.UploadFile(c.Request.Context(), s3Key, src, contentType, 5*1024*1024)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to upload photo to S3", "error", err, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Insert into DB
	now := time.Now().UTC()
	insertQuery := `
		INSERT INTO "sustoj"."ManualVerifications" (id, user_id, student_id, id_card_photo_url, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'pending', $5, $6)
	`
	_, err = db.Exec(insertQuery, verificationID, user.ID, studentID, photoURL, now, now)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert manual verification into DB", "error", err, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Generate presigned URL for response
	responsePhotoURL := photoURL
	presignedURL, err := services.PresignFileURL(c.Request.Context(), photoURL, 15*time.Minute)
	if err == nil {
		responsePhotoURL = presignedURL
	}

	c.JSON(http.StatusCreated, v1_models.StatusResponse{
		Success: true,
		Data: v1_models.ManualVerification{
			ID:             verificationID,
			UserID:         user.ID,
			StudentID:      studentID,
			IDCardPhotoURL: responsePhotoURL,
			Status:         "pending",
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	})
}

// @Summary		Get My Manual Verification
// @Description	Retrieves the current user's manual verification requests.
// @Tags			Users
// @Produce		json
// @Security		BearerAuth
// @Success		200	{object}	v1_models.StatusResponse{data=[]v1_models.ManualVerification}
// @Failure		401	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/users/verify-manual [get]
func V1GetMyManualVerificationController(c *gin.Context) {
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

	db := database.GetDB()

	var verifications []v1_models.ManualVerification
	query := `
		SELECT id, user_id, student_id, id_card_photo_url, status, created_at, updated_at
		FROM "sustoj"."ManualVerifications"
		WHERE user_id = $1
		ORDER BY created_at DESC
	`
	err := db.Select(&verifications, query, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query user manual verifications", "error", err, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	for i := range verifications {
		presignedURL, err := services.PresignFileURL(c.Request.Context(), verifications[i].IDCardPhotoURL, 15*time.Minute)
		if err == nil {
			verifications[i].IDCardPhotoURL = presignedURL
		}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    verifications,
	})
}

// PendingVerificationResponse represents the admin view of a pending manual verification.
type PendingVerificationResponse struct {
	v1_models.ManualVerification
	FullName string `db:"full_name" json:"full_name"`
	Username string `db:"username" json:"username"`
	Email    string `db:"email" json:"email"`
}

// @Summary		Admin List Pending Verifications
// @Description	Allows admins to list all pending manual verifications.
// @Tags			Admin Users
// @Produce		json
// @Security		BearerAuth
// @Success		200	{object}	v1_models.StatusResponse{data=[]PendingVerificationResponse}
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/users/admin/verify-manual [get]
func V1AdminListPendingVerificationsController(c *gin.Context) {
	db := database.GetDB()

	var list []PendingVerificationResponse
	query := `
		SELECT mv.id, mv.user_id, mv.student_id, mv.id_card_photo_url, mv.status, mv.created_at, mv.updated_at,
		       u.full_name, u.username, u.email
		FROM "sustoj"."ManualVerifications" mv
		JOIN "sustoj"."Users" u ON mv.user_id = u.id
		WHERE mv.status = 'pending'
		ORDER BY mv.created_at ASC
	`
	err := db.Select(&list, query)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query pending manual verifications for admin", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	for i := range list {
		presignedURL, err := services.PresignFileURL(c.Request.Context(), list[i].IDCardPhotoURL, 15*time.Minute)
		if err == nil {
			list[i].IDCardPhotoURL = presignedURL
		}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    list,
	})
}

// @Summary		Admin Review Verification
// @Description	Allows admins to approve or reject a manual verification request.
// @Tags			Admin Users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string						true	"Verification ID"
// @Param			request	body		ReviewVerificationRequest	true	"Review status"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users/admin/verify-manual/{id} [put]
func V1AdminReviewVerificationController(c *gin.Context) {
	verificationIDStr := c.Param("id")
	verificationID, err := uuid.Parse(verificationIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid verification ID",
			},
		})
		return
	}

	var req ReviewVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: map[string]string{"status": "Status must be 'approved' or 'rejected'"},
			},
		})
		return
	}

	db := database.GetDB()

	// Check if verification request exists and is pending
	var verification v1_models.ManualVerification
	query := `
		SELECT id, user_id, student_id, id_card_photo_url, status, created_at, updated_at
		FROM "sustoj"."ManualVerifications"
		WHERE id = $1
	`
	err = db.Get(&verification, query, verificationID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Verification request not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query manual verification for review", "error", err, "verificationID", verificationID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if verification.Status != "pending" {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: fmt.Sprintf("Verification request is already %s", verification.Status),
			},
		})
		return
	}

	now := time.Now().UTC()

	// Start a transaction to review verification and set user verified status
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin verification review transaction", "error", err)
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

	// 1. Update verification record
	updateVerificationQuery := `
		UPDATE "sustoj"."ManualVerifications"
		SET status = $1, updated_at = $2
		WHERE id = $3
	`
	_, err = tx.Exec(updateVerificationQuery, req.Status, now, verificationID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update manual verification status in transaction", "error", err, "verificationID", verificationID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// 2. If approved, set user verified to true
	if req.Status == "approved" {
		updateUserQuery := `
			UPDATE "sustoj"."Users"
			SET verified = true, updated_at = $1
			WHERE id = $2
		`
		_, err = tx.Exec(updateUserQuery, now, verification.UserID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to update user verified status in transaction", "error", err, "userID", verification.UserID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
	}

	// Commit Transaction
	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit verification review transaction", "error", err)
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
		Data:    fmt.Sprintf("Verification request %s successfully", req.Status),
	})
}
