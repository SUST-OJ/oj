package v1_middlewares

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"

	"github.com/gin-gonic/gin"
)

// getBearerToken parses the token from the "Authorization: Bearer <token>" header.
func getBearerToken(authHeader string) string {
	if authHeader == "" {
		return ""
	}
	parts := strings.Split(authHeader, " ")
	if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
		return parts[1]
	}
	return ""
}

// RequireAuth is a Gin middleware that authenticates the request using database-backed session tokens.
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		var token string
		var err error
		token, err = c.Cookie("session_token")
		if err != nil {
			token = ""
		}

		// Header-based authorization is disallowed in production/development/staging.
		// We only fall back to it in TestMode to maintain compatibility with existing test suites.
		if token == "" && gin.Mode() == gin.TestMode {
			authHeader := c.GetHeader("Authorization")
			token = getBearerToken(authHeader)
		}

		if token == "" {
			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Authentication required",
				},
			})
			c.Abort()
			return
		}

		// Verify the stateful database session
		session, err := services.VerifySession(token)
		if err != nil {
			if errors.Is(err, services.ErrSessionExpired) || errors.Is(err, services.ErrSessionNotFound) {
				slog.WarnContext(c.Request.Context(), "invalid or expired session token", "error", err)
			} else {
				slog.ErrorContext(c.Request.Context(), "failed to verify session", "error", err)
			}

			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Authentication failed or session expired",
				},
			})
			c.Abort()
			return
		}

		db := database.GetDB()
		var user v1_models.User

		// Load user details
		userQuery := `
			SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
			FROM "sustoj"."Users"
			WHERE id = $1
		`
		err = db.Get(&user, userQuery, session.UserID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				slog.WarnContext(c.Request.Context(), "session belongs to a non-existent user", "userID", session.UserID)
			} else {
				slog.ErrorContext(c.Request.Context(), "failed to fetch user details for authenticated session", "error", err, "userID", session.UserID)
			}

			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Authentication failed",
				},
			})
			c.Abort()
			return
		}

		// Set user and session details in context
		c.Set("current_user", user)
		c.Set("session_token", token)
		c.Next()
	}
}

// RequireRoles is a Gin middleware that enforces Role-Based Access Control (RBAC).
func RequireRoles(allowedRoles ...v1_models.UserType) gin.HandlerFunc {
	return func(c *gin.Context) {
		val, exists := c.Get("current_user")
		if !exists {
			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Authentication required",
				},
			})
			c.Abort()
			return
		}

		user, ok := val.(v1_models.User)
		if !ok {
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			c.Abort()
			return
		}

		// Check if user has one of the allowed roles
		roleAllowed := false
		for _, role := range allowedRoles {
			if user.Type == role {
				roleAllowed = true
				break
			}
		}

		if !roleAllowed {
			slog.WarnContext(c.Request.Context(), "unauthorized access attempt", "username", user.Username, "role", user.Type, "allowedRoles", allowedRoles, "path", c.Request.URL.Path)
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: insufficient permissions",
				},
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
