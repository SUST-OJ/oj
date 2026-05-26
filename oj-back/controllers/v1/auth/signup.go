package auth

import "github.com/gin-gonic/gin"

type SignupRequest struct {
	Username string `json:"username" binding:"required,min=3,max=20"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

// V1SignupController @Summary		Signup a new user
//
//	@Description	Endpoint for user registration
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			signupRequest	body		SignupRequest						true	"Signup Request"
//	@Success		201				{object}	v1_models.StatusResponse{data=nil}	"User created successfully"
//	@Failure		400				{object}	v1_models.StatusResponse			"Bad request"
//	@Failure		500				{object}	v1_models.StatusResponse			"Internal server error"
//	@Router			/auth/signup [post]
func V1SignupController(c *gin.Context) {
	c.JSON(200, gin.H{
		"message": "Signup endpoint hit",
	})
}
