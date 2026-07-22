package judge

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// JudgeTestcaseResponse represents the testcase metadata returned to the judge server.
type JudgeTestcaseResponse struct {
	ID        uuid.UUID `json:"id"`
	ProblemID uuid.UUID `json:"problem_id"`
	Serial    int       `json:"serial"`
	HasOutput bool      `json:"has_output"`
}

// @Summary		List Problem Testcases (Judge Only)
// @Description	Returns testcase metadata for a specific problem. Restricted strictly to authorized judge servers.
// @Tags			Judge
// @Produce		json
// @Param			X-Judge-Server-Secret	header		string	true	"Judge Server Secret Key"
// @Param			id						path		string	true	"Problem ID"
// @Success		200						{object}	v1_models.StatusResponse{data=[]JudgeTestcaseResponse}
// @Failure		400						{object}	v1_models.StatusResponse
// @Failure		401						{object}	v1_models.StatusResponse
// @Failure		404						{object}	v1_models.StatusResponse
// @Failure		500						{object}	v1_models.StatusResponse
// @Router			/v1/judge/problems/{id}/testcases [get]
func V1JudgeListTestcasesController(c *gin.Context) {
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

	// Verify problem exists
	var exists bool
	err = db.Get(&exists, `SELECT EXISTS(SELECT 1 FROM "sustoj"."Problems" WHERE id = $1)`, problemID)
	if err != nil || !exists {
		c.JSON(http.StatusNotFound, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Problem not found",
			},
		})
		return
	}

	var testcases []v1_models.Testcase
	err = db.Select(
		&testcases,
		`SELECT id, problem_id, label, serial, has_output, created_at, updated_at FROM "sustoj"."Testcases" WHERE problem_id = $1 ORDER BY serial ASC`,
		problemID,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "judge failed to query testcases list", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	responseList := make([]JudgeTestcaseResponse, 0, len(testcases))
	for _, tc := range testcases {
		responseList = append(responseList, JudgeTestcaseResponse{
			ID:        tc.ID,
			ProblemID: tc.ProblemID,
			Serial:    tc.Serial,
			HasOutput: tc.HasOutput,
		})
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    responseList,
	})
}

// @Summary		Stream Testcase File (Judge Only)
// @Description	Streams the raw input or output file content directly from S3. Restricted strictly to authorized judge servers.
// @Tags			Judge
// @Produce		text/plain
// @Param			X-Judge-Server-Secret	header		string	true	"Judge Server Secret Key"
// @Param			id						path		string	true	"Problem ID"
// @Param			testcase_id				path		string	true	"Testcase ID"
// @Param			type					path		string	true	"File type (input or output)"
// @Success		200						{string}	string	"File content stream"
// @Failure		400						{object}	v1_models.StatusResponse
// @Failure		401						{object}	v1_models.StatusResponse
// @Failure		404						{object}	v1_models.StatusResponse
// @Failure		500						{object}	v1_models.StatusResponse
// @Router			/v1/judge/problems/{id}/testcases/{testcase_id}/file/{type} [get]
func V1JudgeGetTestcaseFileController(c *gin.Context) {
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

	testcaseIDStr := c.Param("testcase_id")
	testcaseID, err := uuid.Parse(testcaseIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid testcase ID",
			},
		})
		return
	}

	fileType := c.Param("type")
	if fileType != "input" && fileType != "output" {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid file type parameter: must be 'input' or 'output'",
			},
		})
		return
	}

	db := database.GetDB()

	// Verify testcase exists for this problem
	var tc v1_models.Testcase
	err = db.Get(&tc, `SELECT id, has_output FROM "sustoj"."Testcases" WHERE id = $1 AND problem_id = $2`, testcaseID, problemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Testcase not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "judge failed to query testcase record", "error", err, "testcaseID", testcaseID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Enforce output presence validation
	if fileType == "output" && !tc.HasOutput {
		c.JSON(http.StatusNotFound, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "This testcase does not contain an output file",
			},
		})
		return
	}

	// Retrieve file from S3 and stream directly
	var s3Key string
	if fileType == "input" {
		s3Key = fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), testcaseID.String())
	} else {
		s3Key = fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), testcaseID.String())
	}

	reader, err := services.DownloadFile(c.Request.Context(), s3Key)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "judge failed to download testcase file from S3", "error", err, "key", s3Key)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer reader.Close()

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s_%s.txt", fileType, testcaseID.String()[:8]))
	c.DataFromReader(http.StatusOK, -1, "text/plain; charset=utf-8", reader, nil)
}

// SubmitTestcaseResultRequest represents the payload to submit a single testcase run's status.
type SubmitTestcaseResultRequest struct {
	TestcaseID    uuid.UUID             `json:"testcase_id" binding:"required"`
	Verdict       v1_models.VerdictType `json:"verdict" binding:"required"`
	CheckerOutput string                `json:"checker_output"`
	TimeSpent     int                   `json:"time_spent" binding:"min=0"`
	MemoryUsage   int                   `json:"memory_usage" binding:"min=0"`
	Serial        int                   `json:"serial" binding:"required"`
}

// @Summary		Submit Testcase Run Result (Judge Only)
// @Description	Records the execution result of a single testcase and updates live progress status. Restricted strictly to authorized judge servers.
// @Tags			Judge
// @Accept			json
// @Produce		json
// @Param			X-Judge-Server-Secret	header		string						true	"Judge Server Secret Key"
// @Param			id						path		string						true	"Submission ID"
// @Param			request					body		SubmitTestcaseResultRequest	true	"Testcase execution result details"
// @Success		200						{object}	v1_models.StatusResponse
// @Failure		400						{object}	v1_models.StatusResponse
// @Failure		401						{object}	v1_models.StatusResponse
// @Failure		404						{object}	v1_models.StatusResponse
// @Failure		500						{object}	v1_models.StatusResponse
// @Router			/v1/judge/submissions/{id}/testcases [post]
func V1JudgeSubmitTestcaseResultController(c *gin.Context) {
	submissionIDStr := c.Param("id")
	submissionID, err := uuid.Parse(submissionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid submission ID",
			},
		})
		return
	}

	var req SubmitTestcaseResultRequest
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

	// Verify submission exists and fetch its problem_id
	var problemID uuid.UUID
	err = db.Get(&problemID, `SELECT problem_id FROM "sustoj"."Submissions" WHERE id = $1`, submissionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Submission not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query submission problem_id", "error", err, "submissionID", submissionID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify that the testcase exists and belongs to the correct problem
	var tcExists bool
	err = db.Get(&tcExists, `SELECT EXISTS(SELECT 1 FROM "sustoj"."Testcases" WHERE id = $1 AND problem_id = $2)`, req.TestcaseID, problemID)
	if err != nil || !tcExists {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid testcase ID: Testcase does not belong to the submission's problem",
			},
		})
		return
	}

	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to start testcase result transaction", "error", err)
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

	// 1. Update or Insert record into SubmissionTestcase
	updateTCQuery := `
		UPDATE "sustoj"."SubmissionTestcase"
		SET verdict = $1, checker_output = $2, time_spent = $3, memory_usage = $4
		WHERE submission_id = $5 AND testcase_id = $6
	`
	res, err := tx.Exec(updateTCQuery, req.Verdict, req.CheckerOutput, req.TimeSpent, req.MemoryUsage, submissionID, req.TestcaseID)
	if err == nil {
		rowsAffected, _ := res.RowsAffected()
		if rowsAffected == 0 {
			insertQuery := `
				INSERT INTO "sustoj"."SubmissionTestcase" (id, submission_id, testcase_id, verdict, checker_output, time_spent, memory_usage, serial)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`
			_, err = tx.Exec(insertQuery, uuid.New(), submissionID, req.TestcaseID, req.Verdict, req.CheckerOutput, req.TimeSpent, req.MemoryUsage, req.Serial)
		}
	}
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to upsert submission testcase run result", "error", err, "submissionID", submissionID, "testcaseID", req.TestcaseID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// 2. Update status of primary submission to provide real-time feedback
	statusText := fmt.Sprintf("Running on testcase %d", req.Serial)
	updateQuery := `UPDATE "sustoj"."Submissions" SET status = $1 WHERE id = $2`
	_, err = tx.Exec(updateQuery, statusText, submissionID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update submission status in transaction", "error", err, "submissionID", submissionID)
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
		slog.ErrorContext(c.Request.Context(), "failed to commit testcase result transaction", "error", err)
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
		Data:    "Testcase result recorded successfully",
	})
}

// SetFinalStatusRequest represents the payload to submit the final grading summary of a submission.
type SetFinalStatusRequest struct {
	Verdict            v1_models.VerdictType `json:"verdict" binding:"required"`
	Status             string                `json:"status" binding:"required"`
	TimeSpent          *int                  `json:"time_spent"`
	AverageMemoryUsage *int                  `json:"average_memory_usage"`
}

// @Summary		Finalize Submission Result (Judge Only)
// @Description	Records the final overall verdict, total execution time, and average resource usage. Restricted strictly to authorized judge servers.
// @Tags			Judge
// @Accept			json
// @Produce		json
// @Param			X-Judge-Server-Secret	header		string					true	"Judge Server Secret Key"
// @Param			id						path		string					true	"Submission ID"
// @Param			request					body		SetFinalStatusRequest	true	"Final submission grading summary details"
// @Success		200						{object}	v1_models.StatusResponse
// @Failure		400						{object}	v1_models.StatusResponse
// @Failure		401						{object}	v1_models.StatusResponse
// @Failure		404						{object}	v1_models.StatusResponse
// @Failure		500						{object}	v1_models.StatusResponse
// @Router			/v1/judge/submissions/{id}/status [put]
func V1JudgeSetFinalStatusController(c *gin.Context) {
	submissionIDStr := c.Param("id")
	submissionID, err := uuid.Parse(submissionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid submission ID",
			},
		})
		return
	}

	var req SetFinalStatusRequest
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

	// Verify submission exists
	var exists bool
	err = db.Get(&exists, `SELECT EXISTS(SELECT 1 FROM "sustoj"."Submissions" WHERE id = $1)`, submissionID)
	if err != nil || !exists {
		c.JSON(http.StatusNotFound, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Submission not found",
			},
		})
		return
	}

	// Update the final grading columns in the Submissions table
	updateQuery := `
		UPDATE "sustoj"."Submissions"
		SET verdict = $1, status = $2, time_spent = $3, average_memory_usage = $4
		WHERE id = $5
	`
	_, err = db.Exec(updateQuery, req.Verdict, req.Status, req.TimeSpent, req.AverageMemoryUsage, submissionID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update final submission grading status", "error", err, "submissionID", submissionID)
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
		Data:    "Submission final status recorded successfully",
	})
}

// JudgeProblemLimitsResponse represents the limits of a problem returned to the judge server.
type JudgeProblemLimitsResponse struct {
	ID          uuid.UUID `json:"id" db:"id"`
	TimeLimit   float64   `json:"time_limit" db:"time_limit"`   // in seconds
	MemoryLimit float64   `json:"memory_limit" db:"memory_limit"` // in MB
}

// @Summary		Get Problem Limits (Judge Only)
// @Description	Returns a problem's execution limits (time and memory). Restricted strictly to authorized judge servers.
// @Tags			Judge
// @Produce		json
// @Param			X-Judge-Server-Secret	header		string	true	"Judge Server Secret Key"
// @Param			id						path		string	true	"Problem ID"
// @Success		200						{object}	v1_models.StatusResponse{data=JudgeProblemLimitsResponse}
// @Failure		400						{object}	v1_models.StatusResponse
// @Failure		401						{object}	v1_models.StatusResponse
// @Failure		404						{object}	v1_models.StatusResponse
// @Failure		500						{object}	v1_models.StatusResponse
// @Router			/v1/judge/problems/{id} [get]
func V1JudgeGetProblemLimitsController(c *gin.Context) {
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

	// Verify problem exists and query limits
	var limits JudgeProblemLimitsResponse
	err = db.Get(
		&limits,
		`SELECT id, time_limit, memory_limit FROM "sustoj"."Problems" WHERE id = $1`,
		problemID,
	)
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
		slog.ErrorContext(c.Request.Context(), "judge failed to query problem limits", "error", err, "problemID", problemID)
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
		Data:    limits,
	})
}

// JudgeCheckerResponse represents the checker details returned to the judge server.
type JudgeCheckerResponse struct {
	ID         uuid.UUID              `json:"id" db:"id"`
	Name       string                 `json:"name" db:"name"`
	SourceCode string                 `json:"source_code" db:"source_code"`
	Language   v1_models.ProgLanguage `json:"language" db:"language"`
	IsDefault  bool                   `json:"is_default" db:"is_default"`
}

// @Summary		Get Problem Checker (Judge Only)
// @Description	Returns the custom checker details for a problem. Restricted strictly to authorized judge servers.
// @Tags			Judge
// @Produce		json
// @Param			X-Judge-Server-Secret	header		string	true	"Judge Server Secret Key"
// @Param			id						path		string	true	"Problem ID"
// @Success		200						{object}	v1_models.StatusResponse{data=JudgeCheckerResponse}
// @Failure		400						{object}	v1_models.StatusResponse
// @Failure		401						{object}	v1_models.StatusResponse
// @Failure		404						{object}	v1_models.StatusResponse
// @Failure		500						{object}	v1_models.StatusResponse
// @Router			/v1/judge/problems/{id}/checker [get]
func V1JudgeGetProblemCheckerController(c *gin.Context) {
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

	// Verify problem exists and query checker_id
	var checkerID *uuid.UUID
	err = db.Get(&checkerID, `SELECT checker_id FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "judge failed to query problem checker_id", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if checkerID == nil {
		c.JSON(http.StatusNotFound, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Problem uses the default checker",
			},
		})
		return
	}

	var checker JudgeCheckerResponse
	err = db.Get(
		&checker,
		`SELECT id, name, source_code, language, is_default FROM "sustoj"."Checker" WHERE id = $1`,
		*checkerID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Checker not found",
				},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "judge failed to query checker record", "error", err, "checkerID", *checkerID)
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

