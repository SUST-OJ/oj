package auth

import (
	"log/slog"
	"net/http"
	"strings"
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
	authHeader := c.GetHeader("Authorization")
	token := getBearerToken(authHeader)

	if token == "" {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authorization token required",
			},
		})
		return
	}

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

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
	})
}
