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

	// Public routes
	usersPublic := users.Group("")
	usersPublic.GET("/search", users_ctrl.V1SearchPublicUsersController)
	usersPublic.GET("/profile/:username", users_ctrl.V1GetPublicProfileController)

	// Authenticated routes
	usersAuth := users.Group("")
	usersAuth.Use(v1_middlewares.RequireAuth())

	// 1. Self CRUD endpoints
	usersAuth.GET("/me", users_ctrl.V1GetMeController)
	usersAuth.PUT("/me", users_ctrl.V1UpdateMeController)
	usersAuth.DELETE("/me", users_ctrl.V1DeleteMeController)

	// Email change (OTP-verified + password-confirmed)
	usersAuth.POST("/me/email/otp", users_ctrl.V1RequestEmailChangeOTPController)
	usersAuth.PUT("/me/email", users_ctrl.V1ConfirmEmailChangeController)

	// Manual verification endpoints for self
	usersAuth.POST("/verify-manual", users_ctrl.V1SubmitManualVerificationController)
	usersAuth.GET("/verify-manual", users_ctrl.V1GetMyManualVerificationController)

	// Session management endpoints for self
	usersAuth.GET("/me/sessions", users_ctrl.V1ListMySessionsController)
	usersAuth.DELETE("/me/sessions/:id", users_ctrl.V1RevokeMySessionByIDController)
	usersAuth.DELETE("/me/sessions", users_ctrl.V1RevokeOtherSessionsController)

	usersAuth.GET("", v1_middlewares.RequireRoles(v1_models.UserTypeAdmin, v1_models.UserTypeProblemSetter), users_ctrl.V1ListUsersController)

	// 2. Admin-only CRUD & verification endpoints
	adminOnly := usersAuth.Group("")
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
