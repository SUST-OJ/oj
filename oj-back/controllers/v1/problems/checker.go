package problems

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// UpdateCheckerRequest represents the request body to create or update a custom checker.
type UpdateCheckerRequest struct {
	Name       string                 `json:"name" binding:"required,min=2,max=100"`
	SourceCode string                 `json:"source_code" binding:"required,min=5,max=100000"`
	Language   v1_models.ProgLanguage `json:"language" binding:"required,oneof=c cpp java python go rust"`
}

// @Summary		Get Problem Checker
// @Description	Retrieves the checker code for a specific problem.
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"Problem ID"
// @Success		200	{object}	v1_models.StatusResponse{data=v1_models.Checker}
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		401	{object}	v1_models.StatusResponse
// @Failure		403	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/checker [get]
func V1GetProblemCheckerController(c *gin.Context) {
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

	// Check if problem exists and fetch checker_id + status
	var problem struct {
		Status    v1_models.ProblemStatus `db:"status"`
		CheckerID *uuid.UUID              `db:"checker_id"`
	}
	err = db.Get(&problem, `SELECT status, checker_id FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem checker status", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Access control check: students cannot view drafts/pending checkers
	if (problem.Status == v1_models.ProblemStatusDraft || problem.Status == v1_models.ProblemStatusPending) && user.Type == v1_models.UserTypeStudent {
		c.JSON(http.StatusForbidden, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Access denied: Students are not allowed to view draft or pending problem details",
			},
		})
		return
	}

	// If no checker is associated, return null
	if problem.CheckerID == nil {
		c.JSON(http.StatusOK, v1_models.StatusResponse{
			Success: true,
			Data:    nil,
		})
		return
	}

	// Fetch checker details
	var checker v1_models.Checker
	err = db.Get(&checker, `SELECT id, name, source_code, language, is_default FROM "sustoj"."Checker" WHERE id = $1`, *problem.CheckerID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query checker details", "error", err, "checkerID", *problem.CheckerID)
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
		Data:    checker,
	})
}

// @Summary		Update Problem Checker
// @Description	Creates or updates the custom checker code for a specific problem.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string					true	"Problem ID"
// @Param			request	body		UpdateCheckerRequest	true	"Updated checker details"
// @Success		200		{object}	v1_models.StatusResponse{data=v1_models.Checker}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/checker [put]
func V1UpdateProblemCheckerController(c *gin.Context) {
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

	var req UpdateCheckerRequest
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

	// Verify problem exists and get current checker_id
	var problem struct {
		CheckerID *uuid.UUID `db:"checker_id"`
	}
	err = db.Get(&problem, `SELECT checker_id FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for checker update", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify authorization: admins can modify, problem setters must be collaborators
	if user.Type != v1_models.UserTypeAdmin {
		var collCount int
		err = db.Get(&collCount, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, user.ID)
		if err != nil || collCount == 0 {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: You are not a collaborator on this problem",
				},
			})
			return
		}
	}

	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to start update checker transaction", "error", err)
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

	defaultCheckerID := uuid.MustParse("d4c4e7ed-0000-0000-0000-000000000000")
	var finalCheckerID uuid.UUID

	if problem.CheckerID == nil || *problem.CheckerID == defaultCheckerID {
		// Create a new checker record (never mutate the default seeded checker)
		finalCheckerID = uuid.New()

		insertCheckerQuery := `
			INSERT INTO "sustoj"."Checker" (id, name, source_code, language, is_default)
			VALUES ($1, $2, $3, $4, false)
		`
		_, err = tx.Exec(insertCheckerQuery, finalCheckerID, req.Name, req.SourceCode, req.Language)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to insert custom checker record", "error", err)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		// Link checker to problem
		updateProblemCheckerQuery := `
			UPDATE "sustoj"."Problems"
			SET checker_id = $1
			WHERE id = $2
		`
		_, err = tx.Exec(updateProblemCheckerQuery, finalCheckerID, problemID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to update problem checker link", "error", err)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
	} else {
		// Update existing custom checker record
		finalCheckerID = *problem.CheckerID
		updateCheckerQuery := `
			UPDATE "sustoj"."Checker"
			SET name = $1, source_code = $2, language = $3
			WHERE id = $4
		`
		_, err = tx.Exec(updateCheckerQuery, req.Name, req.SourceCode, req.Language, finalCheckerID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to update custom checker record", "error", err)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit update checker transaction", "error", err)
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
		Data: v1_models.Checker{
			ID:         finalCheckerID,
			Name:       req.Name,
			SourceCode: req.SourceCode,
			Language:   req.Language,
			IsDefault:  false,
		},
	})
}
