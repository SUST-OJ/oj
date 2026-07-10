package v1

import (
	"sust-oj/back/controllers/v1/judge"
	v1_middlewares "sust-oj/back/middlewares/v1"

	"github.com/gin-gonic/gin"
)

// SetupV1JudgeRoutes registers the judge server communication routes under the /v1/judge namespace.
func SetupV1JudgeRoutes(r *gin.RouterGroup, secret string) {
	judgeGroup := r.Group("/judge")
	judgeGroup.Use(v1_middlewares.RequireJudgeServer(secret))
	{
		judgeGroup.GET("/problems/:id/testcases", judge.V1JudgeListTestcasesController)
		judgeGroup.GET("/problems/:id", judge.V1JudgeGetProblemLimitsController)
		judgeGroup.GET("/problems/:id/checker", judge.V1JudgeGetProblemCheckerController)
		judgeGroup.GET("/problems/:id/testcases/:testcase_id/file/:type", judge.V1JudgeGetTestcaseFileController)
		judgeGroup.POST("/submissions/:id/testcases", judge.V1JudgeSubmitTestcaseResultController)
		judgeGroup.PUT("/submissions/:id/status", judge.V1JudgeSetFinalStatusController)
	}
}
