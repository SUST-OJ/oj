package v1

import (
	problems_ctrl "sust-oj/back/controllers/v1/problems"
	v1_middlewares "sust-oj/back/middlewares/v1"

	"github.com/gin-gonic/gin"
)

// SetupV1ProblemRoutes registers all problem endpoints.
func SetupV1ProblemRoutes(rg *gin.RouterGroup) {
	problems := rg.Group("/problems")
	
	// Public routes
	problems.GET("", v1_middlewares.OptionalAuth(), problems_ctrl.V1ListProblemsController)
	problems.GET("/:id", v1_middlewares.OptionalAuth(), problems_ctrl.V1GetProblemController)
	problems.GET("/:id/samples", v1_middlewares.OptionalAuth(), problems_ctrl.V1GetPublicSampleTestcasesController)

	// Protected routes
	authProblems := problems.Group("")
	authProblems.Use(v1_middlewares.RequireAuth())
	{
		authProblems.POST("", problems_ctrl.V1CreateProblemController)
		authProblems.PUT("/:id", problems_ctrl.V1UpdateProblemController)
		authProblems.DELETE("/:id", problems_ctrl.V1DeleteProblemController)

		authProblems.POST("/:id/collaborators", problems_ctrl.V1AddCollaboratorController)
		authProblems.DELETE("/:id/collaborators/:user_id", problems_ctrl.V1RemoveCollaboratorController)
		authProblems.PUT("/:id/lead", problems_ctrl.V1SetLeadCollaboratorController)

		// Testcase endpoints
		authProblems.POST("/:id/testcases/bulk", problems_ctrl.V1BulkUploadTestcasesController)
		authProblems.PUT("/:id/testcases/sort", problems_ctrl.V1SortTestcasesController)
		authProblems.PUT("/:id/testcases/:testcase_id", problems_ctrl.V1UpdateTestcaseController)
		authProblems.GET("/:id/testcases", problems_ctrl.V1ListTestcasesController)
		authProblems.GET("/:id/testcases/:testcase_id/file/:type", problems_ctrl.V1GetTestcaseFileController)
		authProblems.DELETE("/:id/testcases/:testcase_id", problems_ctrl.V1DeleteTestcaseController)

		// Checker endpoints
		authProblems.GET("/:id/checker", problems_ctrl.V1GetProblemCheckerController)
		authProblems.PUT("/:id/checker", problems_ctrl.V1UpdateProblemCheckerController)
	}
}
