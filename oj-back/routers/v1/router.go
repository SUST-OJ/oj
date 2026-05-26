package v1

import (
	"github.com/gin-gonic/gin"
)

func SetupV1Routes(r *gin.Engine) {
	v1 := r.Group("/v1")

	SetupV1AuthRoutes(v1)
}
