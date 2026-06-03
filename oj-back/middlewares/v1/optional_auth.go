package v1_middlewares

import (
	"log/slog"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"

	"github.com/gin-gonic/gin"
)

// OptionalAuth attempts to authenticate the request using a Bearer token.
// Unlike RequireAuth, it never aborts — unauthenticated requests are allowed through.
// If authentication succeeds, "current_user" is set in the context exactly as RequireAuth does,
// allowing downstream handlers to access role information when present.
func OptionalAuth() gin.HandlerFunc {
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
			token = getBearerToken(c.GetHeader("Authorization"))
		}

		if token == "" {
			c.Next()
			return
		}

		session, err := services.VerifySession(token)
		if err != nil {
			// Token present but invalid — silently proceed as unauthenticated
			slog.DebugContext(c.Request.Context(), "optional auth: invalid or expired token, proceeding unauthenticated", "error", err)
			c.Next()
			return
		}

		db := database.GetDB()
		var user v1_models.User
		err = db.Get(&user, `
			SELECT id, type, full_name, username, password, student_email, email, verified, created_at, updated_at
			FROM "sustoj"."Users"
			WHERE id = $1
		`, session.UserID)
		if err != nil {
			slog.DebugContext(c.Request.Context(), "optional auth: user not found for session, proceeding unauthenticated", "userID", session.UserID, "error", err)
			c.Next()
			return
		}

		c.Set("current_user", user)
		c.Set("session_token", token)
		c.Next()
	}
}
