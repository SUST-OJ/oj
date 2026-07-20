package v1

import (
	users_ctrl "sust-oj/back/controllers/v1/users"
	v1_middlewares "sust-oj/back/middlewares/v1"
	v1_models "sust-oj/back/models/v1"

	"github.com/gin-gonic/gin"
)

// SetupV1UserRoutes registers the User CRUD endpoints with proper authentication & RBAC.
func SetupV1UserRoutes(rg *gin.RouterGroup) {
	users := rg.Group("/users")
	users.Use(v1_middlewares.RequireAuth())

	// 1. Self CRUD endpoints
	users.GET("/me", users_ctrl.V1GetMeController)
	users.PUT("/me", users_ctrl.V1UpdateMeController)
	users.DELETE("/me", users_ctrl.V1DeleteMeController)

	// Email change (OTP-verified + password-confirmed)
	users.POST("/me/email/otp", users_ctrl.V1RequestEmailChangeOTPController)
	users.PUT("/me/email", users_ctrl.V1ConfirmEmailChangeController)

	// Manual verification endpoints for self
	users.POST("/verify-manual", users_ctrl.V1SubmitManualVerificationController)
	users.GET("/verify-manual", users_ctrl.V1GetMyManualVerificationController)

	users.GET("", v1_middlewares.RequireRoles(v1_models.UserTypeAdmin, v1_models.UserTypeProblemSetter), users_ctrl.V1ListUsersController)

	// 2. Admin-only CRUD & verification endpoints
	adminOnly := users.Group("")
	adminOnly.Use(v1_middlewares.RequireRoles(v1_models.UserTypeAdmin))
	{
		adminOnly.POST("", users_ctrl.V1CreateUserController)
		adminOnly.GET("/:id", users_ctrl.V1GetUserByIDController)
		adminOnly.PUT("/:id", users_ctrl.V1UpdateUserController)
		adminOnly.DELETE("/:id", users_ctrl.V1DeleteUserController)

		// Admin manual verification endpoints
		adminOnly.GET("/admin/verify-manual", users_ctrl.V1AdminListPendingVerificationsController)
		adminOnly.PUT("/admin/verify-manual/:id", users_ctrl.V1AdminReviewVerificationController)
	}
}
