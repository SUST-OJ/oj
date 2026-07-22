package users

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strconv"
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

// AdminCreateUserRequest represents the payload for an admin to create a user.
type AdminCreateUserRequest struct {
	Username string             `json:"username" binding:"required,min=3,max=20"`
	Email    string             `json:"email" binding:"required,email"`
	FullName string             `json:"full_name" binding:"required,min=2,max=100"`
	Type     v1_models.UserType `json:"type" binding:"required,oneof=student admin problem_setter"`
	Verified *bool              `json:"verified"`
}

// AdminUpdateUserRequest represents the payload for an admin to update a user's details.
type AdminUpdateUserRequest struct {
	Email    string             `json:"email" binding:"required,email"`
	FullName string             `json:"full_name" binding:"required,min=2,max=100"`
	Type     v1_models.UserType `json:"type" binding:"required,oneof=student admin problem_setter"`
	Verified *bool              `json:"verified" binding:"required"`
}

// UserListResponse represents a paginated list of users.
type UserListResponse struct {
	Users []UserProfileResponse `json:"users"`
	Total int                   `json:"total"`
	Page  int                   `json:"page"`
	Limit int                   `json:"limit"`
}

// @Summary		List All Users
// @Description	Returns a paginated list of all users, with optional filtering by type and search query.
// @Tags			Admin Users
// @Produce		json
// @Security		BearerAuth
// @Param			page	query		int		false	"Page number"				default(1)
// @Param			limit	query		int		false	"Number of items per page"	default(20)
// @Param			type	query		string	false	"Filter by role (student, admin, problem_setter)"
// @Param			q		query		string	false	"Search query matching username or full name"
// @Success		200		{object}	v1_models.StatusResponse{data=UserListResponse}
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users [get]
func V1ListUsersController(c *gin.Context) {
	// Parse pagination query params
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "20")
	typeFilter := c.Query("type")
	searchQuery := c.Query("q")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit < 1 || limit > 100 {
		limit = 20
	}

	offset := (page - 1) * limit
	db := database.GetDB()

	var conditions []string = []string{"id != 'de1e7ed0-0000-0000-0000-000000000000'"}
	var args []interface{}
	argCount := 1

	if typeFilter != "" {
		conditions = append(conditions, fmt.Sprintf("type = $%d", argCount))
		args = append(args, typeFilter)
		argCount++
	}

	if searchQuery != "" {
		conditions = append(conditions, fmt.Sprintf("(username ILIKE $%d OR full_name ILIKE $%d)", argCount, argCount+1))
		args = append(args, "%"+searchQuery+"%", "%"+searchQuery+"%")
		argCount += 2
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	var count int
	countQuery := fmt.Sprintf(`SELECT COUNT(1) FROM "sustoj"."Users" %s`, whereClause)
	err = db.Get(&count, countQuery, args...)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query user count from DB", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	var users []v1_models.User
	selectQuery := fmt.Sprintf(`
		SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
		FROM "sustoj"."Users"
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argCount, argCount+1)

	selectArgs := append(args, limit, offset)
	err = db.Select(&users, selectQuery, selectArgs...)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query users from DB", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	userResponses := make([]UserProfileResponse, len(users))
	for i, u := range users {
		userResponses[i] = toUserProfileResponse(u)
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data: UserListResponse{
			Users: userResponses,
			Total: count,
			Page:  page,
			Limit: limit,
		},
	})
}

// @Summary		Get User By ID
// @Description	Returns details of a specific user by their ID.
// @Tags			Admin Users
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"User ID"
// @Success		200	{object}	v1_models.StatusResponse{data=UserProfileResponse}
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/users/{id} [get]
func V1GetUserByIDController(c *gin.Context) {
	idParam := c.Param("id")
	userID, err := uuid.Parse(idParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid user ID format",
			},
		})
		return
	}

	db := database.GetDB()
	var user v1_models.User

	query := `
		SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
		FROM "sustoj"."Users"
		WHERE id = $1
	`
	err = db.Get(&user, query, userID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query user details by ID from DB", "error", err, "userID", userID)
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
		Data:    toUserProfileResponse(user),
	})
}

func generateRandomPassword(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		b[i] = charset[n.Int64()]
	}
	return string(b), nil
}

// @Summary		Create a new user
// @Description	Creates a new user (admin only).
// @Tags			users
// @Accept			json
// @Produce		json
// @Param			request	body		AdminCreateUserRequest	true	"Create User Payload"
// @Success		201		{object}	v1_models.StatusResponse{data=users.UserProfileResponse}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users [post]
func V1CreateUserController(c *gin.Context) {
	var req AdminCreateUserRequest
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
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin admin create user transaction", "error", err)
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

	// Check if username or email is already taken
	var count int
	checkQuery := `SELECT COUNT(1) FROM "sustoj"."Users" WHERE username = $1 OR email = $2`
	err = tx.Get(&count, checkQuery, req.Username, req.Email)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query user uniqueness for admin create", "error", err)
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

	// Generate random password
	generatedPassword, err := generateRandomPassword(12)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to generate random password", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Hash password using Argon2id
	hashedPassword, err := services.HashPassword(generatedPassword)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to hash password with Argon2id for admin create", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Email domain check for student verification
	var studentEmail *string
	verified := false
	emailLower := strings.ToLower(req.Email)
	if strings.HasSuffix(emailLower, "@student.sust.edu") {
		studentEmail = &emailLower
		verified = true
	} else if req.Verified != nil {
		verified = *req.Verified
	}

	userID := uuid.New()
	now := time.Now().UTC()

	insertQuery := `
		INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err = tx.Exec(insertQuery, userID, req.Type, req.FullName, req.Username, hashedPassword, studentEmail, req.Email, verified, now, now)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert user created by admin into DB", "error", err)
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

	// Fetch newly created user
	var createdUser v1_models.User
	err = tx.Get(&createdUser, `SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at FROM "sustoj"."Users" WHERE id = $1`, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to fetch user details after create", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if err := tx.Commit(); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit create user transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Send email with generated password asynchronously
	go func(email, password string) {
		err := services.CurrentEmailService.SendAdminUserCreatedEmail(email, password)
		if err != nil {
			slog.Error("failed to send admin user created email", "error", err, "email", email)
		}
	}(req.Email, generatedPassword)

	c.JSON(http.StatusCreated, v1_models.StatusResponse{
		Success: true,
		Data:    toUserProfileResponse(createdUser),
	})
}

// @Summary		Update User
// @Description	Allows admins to update any user's profile details.
// @Tags			Admin Users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string					true	"User ID"
// @Param			request	body		AdminUpdateUserRequest	true	"Updated user details"
// @Success		200		{object}	v1_models.StatusResponse{data=UserProfileResponse}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/users/{id} [put]
func V1UpdateUserController(c *gin.Context) {
	idParam := c.Param("id")
	userID, err := uuid.Parse(idParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid user ID format",
			},
		})
		return
	}

	var req AdminUpdateUserRequest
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
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin admin update user transaction", "error", err)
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

	// Check if user exists and their current type
	var currentUserType string
	err = tx.Get(&currentUserType, `SELECT type FROM "sustoj"."Users" WHERE id = $1`, userID)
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
		slog.ErrorContext(c.Request.Context(), "failed to check user existence in transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Prevent demoting the last admin
	if currentUserType == string(v1_models.UserTypeAdmin) && req.Type != v1_models.UserTypeAdmin {
		var adminCount int
		err = tx.Get(&adminCount, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE type = 'admin' AND id != $1`, userID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to count admins for demotion check", "error", err)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
		if adminCount == 0 {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Cannot demote the only remaining admin in the system.",
				},
			})
			return
		}
	}

	// Check if new email is already taken by another user
	var emailCount int
	checkEmailQuery := `SELECT COUNT(1) FROM "sustoj"."Users" WHERE email = $1 AND id != $2`
	err = tx.Get(&emailCount, checkEmailQuery, req.Email, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query email uniqueness on admin update", "error", err, "userID", userID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if emailCount > 0 {
		c.JSON(http.StatusConflict, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Email address is already in use",
			},
		})
		return
	}

	// Email domain check for student verification
	var studentEmail *string
	verified := false
	emailLower := strings.ToLower(req.Email)
	if strings.HasSuffix(emailLower, "@student.sust.edu") {
		studentEmail = &emailLower
		verified = true
	} else if req.Verified != nil {
		verified = *req.Verified
	}

	now := time.Now().UTC()
	updateQuery := `
		UPDATE "sustoj"."Users"
		SET full_name = $1, email = $2, student_email = $3, verified = $4, type = $5, updated_at = $6
		WHERE id = $7
	`
	_, err = tx.Exec(updateQuery, req.FullName, req.Email, studentEmail, verified, req.Type, now, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update user details in DB by admin", "error", err, "userID", userID)
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			var errMsg string = "Email address is already in use"
			if pqErr.Constraint == "Users_email_key" {
				errMsg = "Email address is already in use"
			} else if pqErr.Constraint == "Users_username_key" {
				errMsg = "Username already exists"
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

	// Fetch updated user
	var updatedUser v1_models.User
	err = tx.Get(&updatedUser, `SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at FROM "sustoj"."Users" WHERE id = $1`, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to fetch updated user", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if err := tx.Commit(); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit update user transaction", "error", err)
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
		Data:    toUserProfileResponse(updatedUser),
	})
}

// @Summary		Delete User
// @Description	Allows admins to delete any user and terminate all their active sessions.
// @Tags			Admin Users
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"User ID"
// @Success		200	{object}	v1_models.StatusResponse
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/users/{id} [delete]
func V1DeleteUserController(c *gin.Context) {
	idParam := c.Param("id")
	userID, err := uuid.Parse(idParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid user ID format",
			},
		})
		return
	}

	db := database.GetDB()

	// Check if user exists and get their type
	var currentUserType string
	err = db.Get(&currentUserType, `SELECT type FROM "sustoj"."Users" WHERE id = $1`, userID)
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
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Prevent deleting the last admin
	if currentUserType == string(v1_models.UserTypeAdmin) {
		var adminCount int
		err = db.Get(&adminCount, `SELECT COUNT(1) FROM "sustoj"."Users" WHERE type = 'admin' AND id != $1`, userID)
		if err == nil && adminCount == 0 {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Cannot delete the only remaining admin in the system.",
				},
			})
			return
		}
	}

	// Revoke sessions first
	err = services.RevokeAllUserSessions(userID)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to revoke active sessions on admin user deletion", "error", err, "userID", userID)
	}

	const ghostUserIDStr = "de1e7ed0-0000-0000-0000-000000000000"
	if userID.String() == ghostUserIDStr {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Cannot delete the system ghost user",
			},
		})
		return
	}

	// Delete user transactionally to reassign submissions to the ghost user
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin delete user transaction by admin", "error", err, "userID", userID)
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

	// 1. Reassign submissions to the ghost user
	const ghostUserID = "de1e7ed0-0000-0000-0000-000000000000"
	_, err = tx.Exec(`UPDATE "sustoj"."Submissions" SET author_id = $1 WHERE author_id = $2`, ghostUserID, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to reassign user submissions to ghost user in admin delete", "error", err, "userID", userID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// 2. Delete user
	deleteQuery := `DELETE FROM "sustoj"."Users" WHERE id = $1`
	_, err = tx.Exec(deleteQuery, userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete user account by admin from DB", "error", err, "userID", userID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit delete user transaction by admin", "error", err, "userID", userID)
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
		Data:    "User deleted successfully",
	})
}
