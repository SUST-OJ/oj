package users

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PublicProfileResponse struct {
	ID        uuid.UUID          `json:"id"`
	Username  string             `json:"username"`
	FullName  string             `json:"full_name"`
	Type      v1_models.UserType `json:"type"`
	JoinedAt  time.Time          `json:"joined_at"`
}

type UserStats struct {
	TotalSubmissions    int `json:"total_submissions"`
	AcceptedSubmissions int `json:"accepted_submissions"`
}

type SolvedProblem struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

type GetPublicProfileResponse struct {
	Profile        PublicProfileResponse `json:"profile"`
	Stats          UserStats             `json:"stats"`
	SolvedProblems []SolvedProblem       `json:"solved_problems"`
}

// @Summary		Get Public Profile
// @Description	Get public profile of a user by their username
// @Tags			Users
// @Produce		json
// @Param			username	path		string	true	"Username"
// @Success		200			{object}	v1_models.StatusResponse{data=GetPublicProfileResponse}
// @Failure		404			{object}	v1_models.StatusResponse
// @Failure		500			{object}	v1_models.StatusResponse
// @Router			/v1/users/profile/{username} [get]
func V1GetPublicProfileController(c *gin.Context) {
	username := c.Param("username")
	db := database.GetDB()

	// 1. Get user by username
	var user v1_models.User
	userQuery := `SELECT id, type, full_name, username, created_at FROM "sustoj"."Users" WHERE username = $1`
	err := db.Get(&user, userQuery, username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "User not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query user by username", "error", err, "username", username)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// 2. Get stats
	var total int
	err = db.Get(&total, `SELECT COUNT(*) FROM "sustoj"."Submissions" WHERE author_id = $1`, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to get total submissions", "error", err, "userID", user.ID)
		total = 0
	}

	var accepted int
	err = db.Get(&accepted, `SELECT COUNT(*) FROM "sustoj"."Submissions" WHERE author_id = $1 AND verdict = 'AC'`, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to get accepted submissions", "error", err, "userID", user.ID)
		accepted = 0
	}

	// 3. Get solved problems
	var solvedProblems []SolvedProblem
	solvedQuery := `
		SELECT DISTINCT p.id, p.title
		FROM "sustoj"."Submissions" s
		JOIN "sustoj"."Problems" p ON s.problem_id = p.id
		WHERE s.author_id = $1 AND s.verdict = 'AC'
		ORDER BY p.title ASC
	`
	err = db.Select(&solvedProblems, solvedQuery, user.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.ErrorContext(c.Request.Context(), "failed to get solved problems", "error", err, "userID", user.ID)
		solvedProblems = []SolvedProblem{} // default to empty
	}
	if solvedProblems == nil {
		solvedProblems = []SolvedProblem{}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data: GetPublicProfileResponse{
			Profile: PublicProfileResponse{
				ID:       user.ID,
				Username: user.Username,
				FullName: user.FullName,
				Type:     user.Type,
				JoinedAt: user.CreatedAt,
			},
			Stats: UserStats{
				TotalSubmissions:    total,
				AcceptedSubmissions: accepted,
			},
			SolvedProblems: solvedProblems,
		},
	})
}

type PublicUserSearchResponse struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
}

// @Summary		Search Public Users
// @Description	Searches for users by username (public). Returns up to 10 users.
// @Tags			Users
// @Produce		json
// @Param			q	query		string	false	"Search query matching username"
// @Success		200	{object}	v1_models.StatusResponse{data=[]PublicUserSearchResponse}
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/users/search [get]
func V1SearchPublicUsersController(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		c.JSON(http.StatusOK, v1_models.StatusResponse{
			Success: true,
			Data:    []PublicUserSearchResponse{},
		})
		return
	}

	db := database.GetDB()
	var searchUsers []PublicUserSearchResponse
	query := `
		SELECT id, username
		FROM "sustoj"."Users"
		WHERE username ILIKE $1
		ORDER BY username ASC
		LIMIT 10
	`
	err := db.Select(&searchUsers, query, "%"+q+"%")
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.ErrorContext(c.Request.Context(), "failed to search users", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred"},
		})
		return
	}
	if searchUsers == nil {
		searchUsers = []PublicUserSearchResponse{}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    searchUsers,
	})
}
