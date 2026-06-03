package auth

import (
	"log/slog"
	"net/http"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"

	"github.com/gin-gonic/gin"
)

// @Summary		Signout
// @Description	Terminates the user session.
// @Tags			Auth
// @Produce		json
// @Security		BearerAuth
// @Success		200	{object}	v1_models.StatusResponse
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/auth/signout [post]
func V1SignoutController(c *gin.Context) {
	tokenVal, exists := c.Get("session_token")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	token := tokenVal.(string)

	err := services.RevokeSession(token)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to revoke session on signout", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Clear the session_token cookie on successful signout
	secure := c.Request.TLS != nil || c.Request.Header.Get("X-Forwarded-Proto") == "https"
	c.SetCookie("session_token", "", -1, "/", "", secure, true)

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
	})
}
