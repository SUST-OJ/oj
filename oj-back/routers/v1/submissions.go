package v1

import (
	submissions_ctrl "sust-oj/back/controllers/v1/submissions"
	v1_middlewares "sust-oj/back/middlewares/v1"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// SetupV1SubmissionRoutes registers submission endpoints.
// Read operations (GET) are public. Write operations (POST) require authentication.
// An optional auth layer is applied to GET routes so that privileged users can
// make use of role-based filters (e.g. author_id) when authenticated.
func SetupV1SubmissionRoutes(rg *gin.RouterGroup) {
	submissions := rg.Group("/submissions")

	// Public read routes — auth is optional (controllers check c.Get("current_user") defensively)
	submissions.GET("", v1_middlewares.OptionalAuth(), submissions_ctrl.V1ListSubmissionsController)
	submissions.GET("/:id", v1_middlewares.OptionalAuth(), submissions_ctrl.V1GetSubmissionController)
	submissions.GET("/:id/testcases", v1_middlewares.OptionalAuth(), submissions_ctrl.V1GetSubmissionTestcasesController)

	// Authenticated write routes
	authenticated := submissions.Group("")
	authenticated.Use(v1_middlewares.RequireAuth())
	{
		authenticated.POST("", v1_middlewares.UserRateLimit(rate.Limit(0.1), 1), submissions_ctrl.V1CreateSubmissionController)
	}
}
