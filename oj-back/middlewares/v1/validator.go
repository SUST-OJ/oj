package v1_middlewares

import (
	"net/http"
	v1 "sust-oj/back/controllers/v1"

	"github.com/gin-gonic/gin"
)

type DTO interface {
	Validate() error
}

func ValidationMiddleware(dto DTO) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Bind the request to the provided DTO
		if err := c.ShouldBindJSON(dto); err != nil {
			c.JSON(http.StatusBadRequest, v1.HandleValidationError(err))
			c.Abort() // Stop the chain
			return
		}

		// Store the validated DTO in the context for the controller to use
		c.Set("validated_dto", dto)
		c.Next()
	}
}
