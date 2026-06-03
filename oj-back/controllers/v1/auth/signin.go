package auth

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// SigninRequest represents the payload for user login.
type SigninRequest struct {
	UsernameOrEmail string `json:"username_or_email" binding:"required"`
	Password        string `json:"password" binding:"required"`
}

// SigninResponse represents the response data after a successful signin.
type SigninResponse struct {
	Token     string         `json:"token"`
	ExpiresAt string         `json:"expires_at"`
	User      v1_models.User `json:"user"`
}

// @Summary		Signin
// @Description	Authenticates a user and creates a session.
// @Tags			Auth
// @Accept			json
// @Produce		json
// @Param			request	body		SigninRequest	true	"Username/Email and Password"
// @Success		200		{object}	v1_models.StatusResponse{data=SigninResponse}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/auth/signin [post]
func V1SigninController(c *gin.Context) {
	var req SigninRequest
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
	var user v1_models.User

	// Fetch user by username or email
	query := `
		SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
		FROM "sustoj"."Users"
		WHERE username = $1 OR email = $1
	`
	err := db.Get(&user, query, req.UsernameOrEmail)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			slog.WarnContext(c.Request.Context(), "signin attempt for non-existent user", "usernameOrEmail", req.UsernameOrEmail)
			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Invalid credentials",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query user from DB on signin", "error", err, "usernameOrEmail", req.UsernameOrEmail)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify the password hash using Argon2id
	err = services.CompareHashAndPassword(user.Password, req.Password)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "signin failed: incorrect password", "usernameOrEmail", req.UsernameOrEmail, "userID", user.ID)
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid credentials",
			},
		})
		return
	}

	// Collect request metadata
	userAgent := c.GetHeader("User-Agent")
	ipAddress := c.ClientIP()

	// Create a stateful database session
	session, err := services.CreateSession(user.ID, userAgent, ipAddress)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to create session in DB on signin", "error", err, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Set session token in a secure HttpOnly cookie
	maxAge := 7 * 24 * 60 * 60 // 7 days in seconds
	secure := c.Request.TLS != nil || c.Request.Header.Get("X-Forwarded-Proto") == "https"
	c.SetCookie("session_token", session.Token, maxAge, "/", "", secure, true)

	// Signin Response including token and user profile
	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data: SigninResponse{
			Token:     session.Token,
			ExpiresAt: session.ExpiresAt.Format(timeRFC3339Nano),
			User:      user,
		},
	})
}

// Helper to standard format RFC3339 timestamps in JSON
const timeRFC3339Nano = "2006-01-02T15:04:05.999999999Z07:00"
