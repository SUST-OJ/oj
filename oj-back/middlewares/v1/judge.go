package v1_middlewares

import (
	"crypto/subtle"
	"net/http"
	v1_models "sust-oj/back/models/v1"

	"github.com/gin-gonic/gin"
)

// RequireJudgeServer is a Gin middleware that authenticates requests from Judge Servers.
// It checks the "X-Judge-Server-Secret" header and validates it against the configured secret.
func RequireJudgeServer(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		headerSecret := c.GetHeader("X-Judge-Server-Secret")
		if headerSecret == "" || subtle.ConstantTimeCompare([]byte(headerSecret), []byte(secret)) != 1 {
			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Unauthorized: Invalid or missing judge server secret",
				},
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
