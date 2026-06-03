package v1

import (
	auth2 "sust-oj/back/controllers/v1/auth"
	v1_middlewares "sust-oj/back/middlewares/v1"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func SetupV1AuthRoutes(rg *gin.RouterGroup) {
	auth := rg.Group("/auth")
	// Apply IP rate limit of 0.5 requests/sec (1 request per 2 seconds) with a burst of 3
	auth.Use(v1_middlewares.RateLimit(rate.Limit(0.5), 3))

	auth.POST("/signup/otp", auth2.V1RequestSignupOTPController)
	auth.POST("/signup", auth2.V1SignupController)
	auth.POST("/signin", auth2.V1SigninController)
	auth.POST("/password-reset/otp", auth2.V1RequestPasswordResetOTPController)
	auth.POST("/password-reset/reset", auth2.V1ResetPasswordController)

	// Authenticated subgroup branches off auth so it inherits the rate-limiter
	authAuthenticated := auth.Group("")
	authAuthenticated.Use(v1_middlewares.RequireAuth())
	authAuthenticated.POST("/signout", auth2.V1SignoutController)
	authAuthenticated.POST("/verify-student/otp", auth2.V1RequestStudentVerificationOTPController)
	authAuthenticated.POST("/verify-student/verify", auth2.V1VerifyStudentEmailController)
}
