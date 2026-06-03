package problems

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// AddCollaboratorRequest represents the payload to add a collaborator to a problem.
type AddCollaboratorRequest struct {
	UserID uuid.UUID `json:"user_id" binding:"required"`
}

// SetLeadRequest represents the payload to set a new lead collaborator.
type SetLeadRequest struct {
	UserID uuid.UUID `json:"user_id" binding:"required"`
}

// @Summary		Add Collaborator
// @Description	Allows the lead collaborator or an admin to add another collaborator to a problem.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string					true	"Problem ID"
// @Param			request	body		AddCollaboratorRequest	true	"User ID to add as collaborator"
// @Success		201		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		409		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/collaborators [post]
func V1AddCollaboratorController(c *gin.Context) {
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
	currentUser := val.(v1_models.User)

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

	var req AddCollaboratorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed: user_id is required",
			},
		})
		return
	}

	db := database.GetDB()

	// Verify problem exists
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for adding collaborator", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify current user is lead collaborator or admin
	if currentUser.Type != v1_models.UserTypeAdmin {
		var currentSetter v1_models.ProblemSetter
		err = db.Get(&currentSetter, `SELECT lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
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
			slog.ErrorContext(c.Request.Context(), "failed to query setter lead status", "error", err, "userID", currentUser.ID, "problemID", problemID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		if !currentSetter.Lead {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: Only the lead collaborator can add other collaborators",
				},
			})
			return
		}
	}

	// Verify target user exists and is admin or problem setter (no students can collaborate)
	var targetUser v1_models.User
	err = db.Get(&targetUser, `SELECT id, type, username FROM "sustoj"."Users" WHERE id = $1`, req.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Target user not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query target collaborator user", "error", err, "userID", req.UserID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if targetUser.Type == v1_models.UserTypeStudent {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Access denied: Students cannot be added as problem collaborators",
			},
		})
		return
	}

	// Check if target user is already a collaborator
	var count int
	err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, req.UserID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query duplicate collaborator check", "error", err, "problemID", problemID, "userID", req.UserID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if count > 0 {
		c.JSON(http.StatusConflict, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "User is already a collaborator on this problem",
			},
		})
		return
	}

	// Insert new collaborator
	setterID := uuid.New()
	_, err = db.Exec(`INSERT INTO "sustoj"."ProblemSetters" (id, problem_id, user_id, lead) VALUES ($1, $2, $3, false)`, setterID, problemID, req.UserID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert collaborator in DB", "error", err, "problemID", problemID, "userID", req.UserID)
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
		Data:    "Collaborator added successfully",
	})
}

// @Summary		Remove Collaborator
// @Description	Allows the lead collaborator or an admin to remove a collaborator from a problem.
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string	true	"Problem ID"
// @Param			user_id	path		string	true	"Target User ID to remove"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/collaborators/{user_id} [delete]
func V1RemoveCollaboratorController(c *gin.Context) {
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
	currentUser := val.(v1_models.User)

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

	targetUserIDStr := c.Param("user_id")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid user ID",
			},
		})
		return
	}

	db := database.GetDB()

	// Verify problem exists
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for removing collaborator", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify current user is lead collaborator or admin
	if currentUser.Type != v1_models.UserTypeAdmin {
		var currentSetter v1_models.ProblemSetter
		err = db.Get(&currentSetter, `SELECT lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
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
			slog.ErrorContext(c.Request.Context(), "failed to query setter lead status", "error", err, "userID", currentUser.ID, "problemID", problemID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		if !currentSetter.Lead {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: Only the lead collaborator can remove other collaborators",
				},
			})
			return
		}
	}

	// Verify target user is a collaborator
	var targetSetter v1_models.ProblemSetter
	err = db.Get(&targetSetter, `SELECT id, lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, targetUserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "User is not a collaborator on this problem",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query target collaborator mapping", "error", err, "problemID", problemID, "userID", targetUserID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Restrict removing the lead collaborator
	if targetSetter.Lead {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Cannot remove the lead collaborator: Assign another lead collaborator first",
			},
		})
		return
	}

	// Delete collaborator mapping
	_, err = db.Exec(`DELETE FROM "sustoj"."ProblemSetters" WHERE id = $1`, targetSetter.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete collaborator mapping", "error", err, "mappingID", targetSetter.ID)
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
		Data:    "Collaborator removed successfully",
	})
}

// @Summary		Set Lead Collaborator
// @Description	Designates a new lead collaborator for a problem, demoting the previous lead.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string			true	"Problem ID"
// @Param			request	body		SetLeadRequest	true	"User ID to set as lead"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/lead [put]
func V1SetLeadCollaboratorController(c *gin.Context) {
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
	currentUser := val.(v1_models.User)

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

	var req SetLeadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed: user_id is required",
			},
		})
		return
	}

	db := database.GetDB()

	// Verify problem exists
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for setting lead", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify current user is lead collaborator or admin
	if currentUser.Type != v1_models.UserTypeAdmin {
		var currentSetter v1_models.ProblemSetter
		err = db.Get(&currentSetter, `SELECT lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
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
			slog.ErrorContext(c.Request.Context(), "failed to query setter lead status", "error", err, "userID", currentUser.ID, "problemID", problemID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		if !currentSetter.Lead {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: Only the lead collaborator can assign a new lead",
				},
			})
			return
		}
	}

	// Verify target user exists and has a compatible role (admin or setter)
	var targetUser v1_models.User
	err = db.Get(&targetUser, `SELECT id, type FROM "sustoj"."Users" WHERE id = $1`, req.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Target user not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query target user details", "error", err, "userID", req.UserID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if targetUser.Type == v1_models.UserTypeStudent {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Access denied: Students cannot be assigned as lead collaborators",
			},
		})
		return
	}

	// Check if target user is already a collaborator
	var existingSetter v1_models.ProblemSetter
	isAlreadyCollaborator := true
	err = db.Get(&existingSetter, `SELECT id, lead FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, req.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			isAlreadyCollaborator = false
		} else {
			slog.ErrorContext(c.Request.Context(), "failed to query existing collaborator mapping", "error", err, "problemID", problemID, "userID", req.UserID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
	}

	// Start SQL transaction to demote previous lead and promote new lead
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin transaction for setting lead", "error", err)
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

	// 1. Demote all existing leads for this problem
	_, err = tx.Exec(`UPDATE "sustoj"."ProblemSetters" SET lead = false WHERE problem_id = $1`, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to demote existing leads in transaction", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// 2. Promote target user
	if isAlreadyCollaborator {
		_, err = tx.Exec(`UPDATE "sustoj"."ProblemSetters" SET lead = true WHERE id = $1`, existingSetter.ID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to promote existing collaborator in transaction", "error", err, "mappingID", existingSetter.ID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
	} else {
		// Auto-create collaborator mapping with lead = true
		newSetterID := uuid.New()
		_, err = tx.Exec(`INSERT INTO "sustoj"."ProblemSetters" (id, problem_id, user_id, lead) VALUES ($1, $2, $3, true)`, newSetterID, problemID, req.UserID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to insert new lead collaborator mapping in transaction", "error", err, "problemID", problemID, "userID", req.UserID)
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
		slog.ErrorContext(c.Request.Context(), "failed to commit setting lead transaction", "error", err)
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
		Data:    "Lead collaborator updated successfully",
	})
}
