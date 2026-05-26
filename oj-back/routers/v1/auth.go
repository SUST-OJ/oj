package v1

import (
	auth2 "sust-oj/back/controllers/v1/auth"

	"github.com/gin-gonic/gin"
)

func SetupV1AuthRoutes(rg *gin.RouterGroup) {
	auth := rg.Group("/auth")
	auth.POST("/signup", auth2.V1SignupController)
}
