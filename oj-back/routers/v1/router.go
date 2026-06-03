package v1

import (
	"github.com/gin-gonic/gin"
)

func SetupV1Routes(r *gin.Engine, judgeSecret string) {
	v1 := r.Group("/v1")

	SetupV1AuthRoutes(v1)
	SetupV1UserRoutes(v1)
	SetupV1ProblemRoutes(v1)
	SetupV1SubmissionRoutes(v1)
	SetupV1JudgeRoutes(v1, judgeSecret)
}
