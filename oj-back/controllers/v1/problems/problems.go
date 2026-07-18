package problems

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// CreateProblemRequest represents the payload to create a new draft problem.
type CreateProblemRequest struct {
	Title         string   `json:"title" binding:"required,min=2,max=150"`
	Statement     string   `json:"statement" binding:"required,min=5,max=50000"`
	Note          *string  `json:"note" binding:"omitempty,max=10000"`
	Editorial     *string  `json:"editorial" binding:"omitempty,max=50000"`
	ExampleInput  *string  `json:"example_input" binding:"omitempty,max=50000"`
	ExampleOutput *string  `json:"example_output" binding:"omitempty,max=50000"`
	MemoryLimit   float64  `json:"memory_limit" binding:"required,gt=0,lte=1024"`
	TimeLimit     float64  `json:"time_limit" binding:"required,gt=0,lte=10"`
	Tags          []string `json:"tags" binding:"omitempty,max=20,dive,min=1,max=50"`
}

// UpdateProblemRequest represents the payload to update problem details.
type UpdateProblemRequest struct {
	Title         string                  `json:"title" binding:"required,min=2,max=150"`
	Statement     string                  `json:"statement" binding:"required,min=5,max=50000"`
	Note          *string                 `json:"note" binding:"omitempty,max=10000"`
	Editorial     *string                 `json:"editorial" binding:"omitempty,max=50000"`
	ExampleInput  *string                 `json:"example_input" binding:"omitempty,max=50000"`
	ExampleOutput *string                 `json:"example_output" binding:"omitempty,max=50000"`
	MemoryLimit   float64                 `json:"memory_limit" binding:"required,gt=0,lte=1024"`
	TimeLimit     float64                 `json:"time_limit" binding:"required,gt=0,lte=10"`
	Tags          []string                `json:"tags" binding:"omitempty,max=20,dive,min=1,max=50"`
	Status        v1_models.ProblemStatus `json:"status" binding:"omitempty,oneof=draft pending published"`
}

// @Summary		Create Problem
// @Description	Creates a new draft problem and assigns the creator as the lead collaborator.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		CreateProblemRequest	true	"Problem details"
// @Success		201		{object}	v1_models.StatusResponse{data=v1_models.Problem}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems [post]
func V1CreateProblemController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	// Validate roles (only admin or problem_setter can create)
	if user.Type != v1_models.UserTypeAdmin && user.Type != v1_models.UserTypeProblemSetter {
		c.JSON(http.StatusForbidden, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Insufficient permissions: Only admins and problem setters can create problems",
			},
		})
		return
	}

	var req CreateProblemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		details := make(map[string]string)
		var vErr validator.ValidationErrors
		if errors.As(err, &vErr) {
			for _, f := range vErr {
				details[f.Field()] = "Failed validation: " + f.Tag()
			}
		} else {
			details["body"] = "Invalid request JSON"
		}

		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: details,
			},
		})
		return
	}

	db := database.GetDB()
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin create problem transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer func() {
		_ = tx.Rollback()
	}()

	problemID := uuid.New()
	now := time.Now().UTC()

	// Insert Problem
	insertProblemQuery := `
		INSERT INTO "sustoj"."Problems" (id, title, statement, note, editorial, example_input, example_output, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULL, 'draft', $11, $11)
	`
	_, err = tx.Exec(insertProblemQuery, problemID, req.Title, req.Statement, req.Note, req.Editorial, req.ExampleInput, req.ExampleOutput, req.MemoryLimit, req.TimeLimit, pq.StringArray(req.Tags), now)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert problem in transaction", "error", err, "userID", user.ID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Insert ProblemSetter (Assign creator as Lead)
	setterID := uuid.New()
	insertSetterQuery := `
		INSERT INTO "sustoj"."ProblemSetters" (id, problem_id, user_id, lead)
		VALUES ($1, $2, $3, true)
	`
	_, err = tx.Exec(insertSetterQuery, setterID, problemID, user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert problem setter in transaction", "error", err, "userID", user.ID, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit create problem transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	c.JSON(http.StatusCreated, v1_models.StatusResponse{
		Success: true,
		Data: v1_models.Problem{
			ID:            problemID,
			Title:         req.Title,
			Statement:     req.Statement,
			Note:          req.Note,
			Editorial:     req.Editorial,
			ExampleInput:  req.ExampleInput,
			ExampleOutput: req.ExampleOutput,
			MemoryLimit:   req.MemoryLimit,
			TimeLimit:     req.TimeLimit,
			Tags:          pq.StringArray(req.Tags),
			CheckerID:     nil,
			Status:        v1_models.ProblemStatusDraft,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
	})
}

// @Summary		Get Problem
// @Description	Retrieves problem details. Enforces strict access checks on drafts.
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"Problem ID"
// @Success		200	{object}	v1_models.StatusResponse{data=v1_models.ProblemDetailResponse}
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		401	{object}	v1_models.StatusResponse
// @Failure		403	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id} [get]
func V1GetProblemController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	problemIDStr := c.Param("id")
	problemID, err := uuid.Parse(problemIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid problem ID",
			},
		})
		return
	}

	db := database.GetDB()

	// Fetch Problem
	var problem v1_models.Problem
	getProblemQuery := `
		SELECT id, title, statement, note, editorial, example_input, example_output, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at, submitted_at, published_at
		FROM "sustoj"."Problems"
		WHERE id = $1
	`
	err = db.Get(&problem, getProblemQuery, problemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Problem not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query problem by ID", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Fetch Collaborators
	var collaborators []v1_models.CollaboratorResponse
	getCollaboratorsQuery := `
		SELECT ps.user_id, u.username, u.full_name, ps.lead
		FROM "sustoj"."ProblemSetters" ps
		JOIN "sustoj"."Users" u ON ps.user_id = u.id
		WHERE ps.problem_id = $1
	`
	err = db.Select(&collaborators, getCollaboratorsQuery, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query problem collaborators", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Access control check
	if problem.Status == v1_models.ProblemStatusDraft || problem.Status == v1_models.ProblemStatusPending {
		if user.Type != v1_models.UserTypeAdmin {
			// Check if user is a collaborator
			isCollaborator := false
			for _, coll := range collaborators {
				if coll.UserID == user.ID {
					isCollaborator = true
					break
				}
			}

			if !isCollaborator {
				c.JSON(http.StatusForbidden, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "Access denied: You are not a collaborator on this draft problem",
					},
				})
				return
			}
		}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data: v1_models.ProblemDetailResponse{
			Problem:       problem,
			Collaborators: collaborators,
		},
	})
}

// ListProblemsData represents the paginated problem list.
type ListProblemsData struct {
	Problems []v1_models.Problem `json:"problems"`
	Total    int                 `json:"total"`
	Page     int                 `json:"page"`
	Limit    int                 `json:"limit"`
}

// @Summary		List Problems
// @Description	Lists problems with pagination. Restricts draft listings based on collaborator mapping.
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			status	query		string	false	"Filter by status (draft, pending, published)"	default(published)
// @Param			page	query		int		false	"Page number"									default(1)
// @Param			limit	query		int		false	"Number of items per page"						default(10)
// @Success		200		{object}	v1_models.StatusResponse{data=ListProblemsData}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems [get]
func V1ListProblemsController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	statusStr := c.DefaultQuery("status", "published")
	status := v1_models.ProblemStatus(statusStr)

	// Ensure status is valid
	if status != v1_models.ProblemStatusDraft && status != v1_models.ProblemStatusPending && status != v1_models.ProblemStatusPublished {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid status query parameter",
			},
		})
		return
	}

	// Restrict students from viewing draft/pending lists
	if (status == v1_models.ProblemStatusDraft || status == v1_models.ProblemStatusPending) && user.Type == v1_models.UserTypeStudent {
		c.JSON(http.StatusForbidden, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Access denied: Students are not allowed to view draft or pending problems",
			},
		})
		return
	}

	// Pagination parameters
	var page, limit int

	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		c.JSON(400, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid page query parameter",
			},
		})
		return
	}
	if page < 1 {
		page = 1
	}

	limit, err = strconv.Atoi(c.DefaultQuery("limit", "10"))
	if err != nil {
		c.JSON(400, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid limit query parameter",
			},
		})
		return
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	db := database.GetDB()

	var problems []v1_models.Problem
	var total int

	// Build SQL queries dynamically based on status and user role
	if status == v1_models.ProblemStatusPublished {
		// Published problems: visible to all
		countQuery := `SELECT COUNT(1) FROM "sustoj"."Problems" WHERE status = 'published'`
		err := db.Get(&total, countQuery)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to count published problems", "error", err)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		selectQuery := `
			SELECT id, title, statement, note, editorial, example_input, example_output, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at, submitted_at, published_at
			FROM "sustoj"."Problems"
			WHERE status = 'published'
			ORDER BY created_at DESC
			LIMIT $1 OFFSET $2
		`
		err = db.Select(&problems, selectQuery, limit, offset)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to query published problems", "error", err)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
	} else {
		// Draft or Pending problems
		if user.Type == v1_models.UserTypeAdmin {
			// Admins can see all drafts/pending
			countQuery := `SELECT COUNT(1) FROM "sustoj"."Problems" WHERE status = $1`
			err := db.Get(&total, countQuery, status)
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to count problems for admin list", "error", err, "status", status)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}

			selectQuery := `
				SELECT id, title, statement, note, editorial, example_input, example_output, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at, submitted_at, published_at
				FROM "sustoj"."Problems"
				WHERE status = $1
				ORDER BY created_at DESC
				LIMIT $2 OFFSET $3
			`
			err = db.Select(&problems, selectQuery, status, limit, offset)
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to query problems for admin list", "error", err, "status", status)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}
		} else {
			// Problem setters: only see draft/pending problems they collaborate on
			countQuery := `
				SELECT COUNT(1)
				FROM "sustoj"."Problems" p
				JOIN "sustoj"."ProblemSetters" ps ON p.id = ps.problem_id
				WHERE p.status = $1 AND ps.user_id = $2
			`
			err := db.Get(&total, countQuery, status, user.ID)
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to count collaborative problems for setter", "error", err, "userID", user.ID, "status", status)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}

			selectQuery := `
				SELECT p.id, p.title, p.statement, p.note, p.editorial, p.example_input, p.example_output, p.memory_limit, p.time_limit, p.tags, p.checker_id, p.status, p.created_at, p.updated_at, p.submitted_at, p.published_at
				FROM "sustoj"."Problems" p
				JOIN "sustoj"."ProblemSetters" ps ON p.id = ps.problem_id
				WHERE p.status = $1 AND ps.user_id = $2
				ORDER BY p.created_at DESC
				LIMIT $3 OFFSET $4
			`
			err = db.Select(&problems, selectQuery, status, user.ID, limit, offset)
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to query collaborative problems for setter", "error", err, "userID", user.ID, "status", status)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}
		}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data: ListProblemsData{
			Problems: problems,
			Total:    total,
			Page:     page,
			Limit:    limit,
		},
	})
}

// @Summary		Update Problem
// @Description	Allows collaborators or admins to update basic problem parameters.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string					true	"Problem ID"
// @Param			request	body		UpdateProblemRequest	true	"Updated problem details"
// @Success		200		{object}	v1_models.StatusResponse{data=v1_models.Problem}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id} [put]
func V1UpdateProblemController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	problemIDStr := c.Param("id")
	problemID, err := uuid.Parse(problemIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid problem ID",
			},
		})
		return
	}

	var req UpdateProblemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		details := make(map[string]string)
		var vErr validator.ValidationErrors
		if errors.As(err, &vErr) {
			for _, f := range vErr {
				details[f.Field()] = "Failed validation: " + f.Tag()
			}
		} else {
			details["body"] = "Invalid request JSON"
		}

		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed",
				Details: details,
			},
		})
		return
	}

	db := database.GetDB()

	// Check if problem exists
	var problem v1_models.Problem
	getProblemQuery := `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`
	err = db.Get(&problem, getProblemQuery, problemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Problem not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query problem for update", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Validate authorization (Admins can do anything, others must be collaborators)
	if user.Type != v1_models.UserTypeAdmin {
		var collCount int
		checkCollQuery := `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`
		err = db.Get(&collCount, checkCollQuery, problemID, user.ID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to query collaborator check on update", "error", err, "userID", user.ID, "problemID", problemID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		if collCount == 0 {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: You are not a collaborator on this problem",
				},
			})
			return
		}
	}

	targetStatus := problem.Status
	var submittedAt *time.Time
	var publishedAt *time.Time

	if req.Status != "" && req.Status != problem.Status {
		// Security check: Only admins can publish
		if req.Status == v1_models.ProblemStatusPublished && user.Type != v1_models.UserTypeAdmin {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: Only admins can publish problems",
				},
			})
			return
		}
		targetStatus = req.Status
		tNow := time.Now().UTC()
		if targetStatus == v1_models.ProblemStatusPending {
			submittedAt = &tNow
		} else if targetStatus == v1_models.ProblemStatusPublished {
			publishedAt = &tNow
		}
	}

	now := time.Now().UTC()

	// Update Problem
	updateQuery := `
		UPDATE "sustoj"."Problems"
		SET title = $1, statement = $2, note = $3, editorial = $4, memory_limit = $5, time_limit = $6, tags = $7, updated_at = $8,
		    status = $9,
		    submitted_at = COALESCE($10, submitted_at),
		    published_at = COALESCE($11, published_at),
		    example_input = $12, example_output = $13
		WHERE id = $14
	`
	_, err = db.Exec(updateQuery, req.Title, req.Statement, req.Note, req.Editorial, req.MemoryLimit, req.TimeLimit, pq.StringArray(req.Tags), now, targetStatus, submittedAt, publishedAt, req.ExampleInput, req.ExampleOutput, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update problem details in DB", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Fetch updated problem details for response
	var updatedProblem v1_models.Problem
	getUpdatedQuery := `
		SELECT id, title, statement, note, editorial, example_input, example_output, memory_limit, time_limit, tags, checker_id, status, created_at, updated_at, submitted_at, published_at
		FROM "sustoj"."Problems"
		WHERE id = $1
	`
	_ = db.Get(&updatedProblem, getUpdatedQuery, problemID)

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    updatedProblem,
	})
}

// @Summary		Delete Problem
// @Description	Deletes a draft problem (restricted to lead collaborator or admin).
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"Problem ID"
// @Success		200	{object}	v1_models.StatusResponse
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		401	{object}	v1_models.StatusResponse
// @Failure		403	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id} [delete]
func V1DeleteProblemController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Authentication required",
			},
		})
		return
	}
	user := val.(v1_models.User)

	problemIDStr := c.Param("id")
	problemID, err := uuid.Parse(problemIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid problem ID",
			},
		})
		return
	}

	db := database.GetDB()

	// Check if problem exists
	var problem v1_models.Problem
	getProblemQuery := `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`
	err = db.Get(&problem, getProblemQuery, problemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Problem not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query problem for delete check", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Enforce that only draft or pending problems can be deleted (published problems cannot be deleted easily)
	if problem.Status == v1_models.ProblemStatusPublished {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Cannot delete a published problem",
			},
		})
		return
	}

	// Verify authorization (Admins can do anything, setters must be the LEAD collaborator)
	if user.Type != v1_models.UserTypeAdmin {
		var setterRecord v1_models.ProblemSetter
		getLeadQuery := `SELECT id, problem_id, user_id, lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`
		err = db.Get(&setterRecord, getLeadQuery, problemID, user.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.JSON(http.StatusForbidden, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "Access denied: You are not a collaborator on this problem",
					},
				})
				return
			}
			slog.ErrorContext(c.Request.Context(), "failed to query lead collaborator status", "error", err, "userID", user.ID, "problemID", problemID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		if !setterRecord.Lead {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: Only the lead collaborator can delete this draft problem",
				},
			})
			return
		}
	}

	// Start deletion transaction
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin delete transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer func() {
		_ = tx.Rollback()
	}()

	// 1. Delete collaborators mapping
	deleteSettersQuery := `DELETE FROM "sustoj"."ProblemSetters" WHERE problem_id = $1`
	_, err = tx.Exec(deleteSettersQuery, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete problem setters in transaction", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// 2. Delete problem
	deleteProblemQuery := `DELETE FROM "sustoj"."Problems" WHERE id = $1`
	_, err = tx.Exec(deleteProblemQuery, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete problem in transaction", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit delete transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "Problem deleted successfully",
	})
}
