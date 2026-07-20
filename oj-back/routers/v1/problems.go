package v1

import (
	problems_ctrl "sust-oj/back/controllers/v1/problems"
	v1_middlewares "sust-oj/back/middlewares/v1"

	"github.com/gin-gonic/gin"
)

// SetupV1ProblemRoutes registers all problem draft and collaborator management endpoints under RequireAuth.
func SetupV1ProblemRoutes(rg *gin.RouterGroup) {
	problems := rg.Group("/problems")
	problems.Use(v1_middlewares.RequireAuth())
	{
		problems.POST("", problems_ctrl.V1CreateProblemController)
		problems.GET("", problems_ctrl.V1ListProblemsController)
		problems.GET("/:id", problems_ctrl.V1GetProblemController)
		problems.PUT("/:id", problems_ctrl.V1UpdateProblemController)
		problems.DELETE("/:id", problems_ctrl.V1DeleteProblemController)

		problems.POST("/:id/collaborators", problems_ctrl.V1AddCollaboratorController)
		problems.DELETE("/:id/collaborators/:user_id", problems_ctrl.V1RemoveCollaboratorController)
		problems.PUT("/:id/lead", problems_ctrl.V1SetLeadCollaboratorController)

		// Testcase endpoints
		problems.POST("/:id/testcases/bulk", problems_ctrl.V1BulkUploadTestcasesController)
		problems.PUT("/:id/testcases/sort", problems_ctrl.V1SortTestcasesController)
		problems.PUT("/:id/testcases/:testcase_id", problems_ctrl.V1UpdateTestcaseController)
		problems.GET("/:id/testcases", problems_ctrl.V1ListTestcasesController)
		problems.GET("/:id/testcases/:testcase_id/file/:type", problems_ctrl.V1GetTestcaseFileController)
		problems.DELETE("/:id/testcases/:testcase_id", problems_ctrl.V1DeleteTestcaseController)

		// Checker endpoints
		problems.GET("/:id/checker", problems_ctrl.V1GetProblemCheckerController)
		problems.PUT("/:id/checker", problems_ctrl.V1UpdateProblemCheckerController)
	}
}
