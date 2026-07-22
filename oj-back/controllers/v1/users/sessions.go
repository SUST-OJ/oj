package users

import (
	"log/slog"
	"net/http"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type SessionResponse struct {
	ID           string  `json:"id"`
	UserID       string  `json:"user_id"`
	UserAgent    *string `json:"user_agent,omitempty"`
	IPAddress    *string `json:"ip_address,omitempty"`
	ExpiresAt    string  `json:"expires_at"`
	CreatedAt    string  `json:"created_at"`
	LastActiveAt string  `json:"last_active_at"`
	IsCurrent    bool    `json:"is_current"`
}

// V1ListMySessionsController lists all active sessions for the currently authenticated user.
// @Summary		List Active Sessions
// @Description	Returns all active sessions for the currently authenticated user.
// @Tags			users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Success		200	{object}	map[string]interface{}
// @Failure		401	{object}	map[string]interface{}
// @Failure		500	{object}	map[string]interface{}
// @Router			/v1/users/me/sessions [get]
func V1ListMySessionsController(c *gin.Context) {
	uVal, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "UNAUTHORIZED",
				"message": "Authentication required",
			},
		})
		return
	}
	currentUser := uVal.(*v1_models.User)

	sessionTokenStr := ""
	if tokenVal, ok := c.Get("session_token"); ok {
		sessionTokenStr, _ = tokenVal.(string)
	}

	sessions, err := services.GetUserSessions(currentUser.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to list user sessions", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to retrieve active sessions",
			},
		})
		return
	}

	sessionResponses := make([]SessionResponse, 0, len(sessions))
	for _, s := range sessions {
		isCurrent := (sessionTokenStr != "" && s.Token == sessionTokenStr)
		sessionResponses = append(sessionResponses, SessionResponse{
			ID:           s.ID.String(),
			UserID:       s.UserID.String(),
			UserAgent:    s.UserAgent,
			IPAddress:    s.IPAddress,
			ExpiresAt:    s.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
			CreatedAt:    s.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			LastActiveAt: s.LastActiveAt.Format("2006-01-02T15:04:05Z07:00"),
			IsCurrent:    isCurrent,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    sessionResponses,
	})
}

// V1RevokeMySessionByIDController revokes a specific session by ID for the currently authenticated user.
// @Summary		Revoke Session by ID
// @Description	Revokes a specific session by ID for the currently authenticated user.
// @Tags			users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"Session ID (UUID)"
// @Success		200	{object}	map[string]interface{}
// @Failure		400	{object}	map[string]interface{}
// @Failure		401	{object}	map[string]interface{}
// @Failure		500	{object}	map[string]interface{}
// @Router			/v1/users/me/sessions/{id} [delete]
func V1RevokeMySessionByIDController(c *gin.Context) {
	uVal, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "UNAUTHORIZED",
				"message": "Authentication required",
			},
		})
		return
	}
	currentUser := uVal.(*v1_models.User)

	sessionIDStr := c.Param("id")
	sessionID, err := uuid.Parse(sessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "INVALID_ID",
				"message": "Invalid session ID format",
			},
		})
		return
	}

	err = services.RevokeUserSessionByID(currentUser.ID, sessionID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to revoke session by ID", "error", err, "sessionID", sessionID)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to revoke session",
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Session revoked successfully",
	})
}

// V1RevokeOtherSessionsController revokes all active sessions for the user except the current one.
// @Summary		Revoke All Other Sessions
// @Description	Revokes all active sessions for the currently authenticated user except the current session.
// @Tags			users
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Success		200	{object}	map[string]interface{}
// @Failure		401	{object}	map[string]interface{}
// @Failure		500	{object}	map[string]interface{}
// @Router			/v1/users/me/sessions [delete]
func V1RevokeOtherSessionsController(c *gin.Context) {
	uVal, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "UNAUTHORIZED",
				"message": "Authentication required",
			},
		})
		return
	}
	currentUser := uVal.(*v1_models.User)

	sessionTokenStr := ""
	if tokenVal, ok := c.Get("session_token"); ok {
		sessionTokenStr, _ = tokenVal.(string)
	}

	if sessionTokenStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "MISSING_TOKEN",
				"message": "Current session token not found",
			},
		})
		return
	}

	err := services.RevokeOtherUserSessions(currentUser.ID, sessionTokenStr)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to revoke other sessions", "error", err, "userID", currentUser.ID)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "INTERNAL_ERROR",
				"message": "Failed to revoke other sessions",
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "All other sessions revoked successfully",
	})
}
