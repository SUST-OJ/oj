package submissions

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// validLanguages is the set of accepted programming language values.
var validLanguages = map[v1_models.ProgLanguage]struct{}{
	v1_models.ProgLanguageC:      {},
	v1_models.ProgLanguageCpp:    {},
	v1_models.ProgLanguageJava:   {},
	v1_models.ProgLanguagePython: {},
	v1_models.ProgLanguageGo:     {},
	v1_models.ProgLanguageRust:   {},
}

// CreateSubmissionRequest represents the payload to create a new submission.
type CreateSubmissionRequest struct {
	ProblemID  uuid.UUID              `json:"problem_id" binding:"required"`
	SourceCode string                 `json:"source_code" binding:"required,min=1,max=65536"`
	Language   v1_models.ProgLanguage `json:"language" binding:"required"`
}

// SubmissionListResponse is the paginated wrapper for listing submissions.
type SubmissionListResponse struct {
	Total int                    `json:"total"`
	Page  int                    `json:"page"`
	Limit int                    `json:"limit"`
	Items []v1_models.SubmissionWithDetails `json:"items"`
}

// @Summary		Create Submission
// @Description	Submits source code against a problem. Students may only submit to published problems. Admins and problem setters may submit regardless of problem status.
// @Tags			Submissions
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			request	body		CreateSubmissionRequest	true	"Submission payload"
// @Success		201		{object}	v1_models.StatusResponse{data=v1_models.Submission}
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/submissions [post]
func V1CreateSubmissionController(c *gin.Context) {
	val, exists := c.Get("current_user")
	if !exists {
		c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Authentication required"},
		})
		return
	}
	user := val.(v1_models.User)

	var req CreateSubmissionRequest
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
			Error:   &v1_models.ApiError{Message: "Validation failed", Details: details},
		})
		return
	}

	// Validate language enum
	if _, ok := validLanguages[req.Language]; !ok {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid language value. Must be one of: c, cpp, java, python, go, rust",
			},
		})
		return
	}

	db := database.GetDB()

	// Fetch the problem to check status
	var problem v1_models.Problem
	err := db.Get(&problem, `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`, req.ProblemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Problem not found"},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to fetch problem for submission", "error", err, "problemID", req.ProblemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// Check if user is an admin or a collaborator on the problem
	isCollabOrAdmin := user.Type == v1_models.UserTypeAdmin
	if !isCollabOrAdmin {
		var count int
		err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, req.ProblemID, user.ID)
		if err == nil && count > 0 {
			isCollabOrAdmin = true
		}
	}

	// Non-collaborators may only submit to published problems
	if !isCollabOrAdmin && problem.Status != v1_models.ProblemStatusPublished {
		c.JSON(http.StatusForbidden, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "This problem is not open for submissions yet"},
		})
		return
	}

	// Students must be verified to submit
	if !isCollabOrAdmin && !user.Verified {
		c.JSON(http.StatusForbidden, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Please verify your account to submit solutions"},
		})
		return
	}


	// Insert submission
	submission := v1_models.Submission{
		ID:         uuid.New(),
		ProblemID:  req.ProblemID,
		SourceCode: req.SourceCode,
		Language:   req.Language,
		Verdict:    v1_models.VerdictPending,
		AuthorID:   user.ID,
		CreatedAt:  time.Now(),
	}

	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to begin transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}
	defer func() {
		_ = tx.Rollback()
	}()

	_, err = tx.Exec(
		`INSERT INTO "sustoj"."Submissions" (id, problem_id, source_code, language, verdict, author_id, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		submission.ID, submission.ProblemID, submission.SourceCode,
		submission.Language, submission.Verdict, submission.AuthorID, submission.CreatedAt,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to insert submission", "error", err, "userID", user.ID, "problemID", req.ProblemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	var testcases []v1_models.Testcase
	err = tx.Select(&testcases, `SELECT id, serial FROM "sustoj"."Testcases" WHERE problem_id = $1 ORDER BY serial ASC`, req.ProblemID)
	if err == nil {
		for _, tc := range testcases {
			_, err = tx.Exec(`INSERT INTO "sustoj"."SubmissionTestcase" (id, submission_id, testcase_id, verdict, checker_output, time_spent, memory_usage, serial) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				uuid.New(), submission.ID, tc.ID, v1_models.VerdictPending, "", 0, 0, tc.Serial)
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to insert pending testcase", "error", err, "testcaseID", tc.ID)
			}
		}
	} else {
		slog.ErrorContext(c.Request.Context(), "failed to fetch testcases for prepopulation", "error", err, "problemID", req.ProblemID)
	}

	if err := tx.Commit(); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit submission transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// Publish to RabbitMQ for grading
	if rmqErr := services.PublishSubmission(submission.ProblemID, submission.ID); rmqErr != nil {
		slog.ErrorContext(c.Request.Context(), "failed to publish submission to RabbitMQ", "error", rmqErr, "submissionID", submission.ID)
	}

	c.JSON(http.StatusCreated, v1_models.StatusResponse{
		Success: true,
		Data:    submission,
	})
}

// @Summary		List Submissions
// @Description	Returns a paginated list of submissions. Public endpoint — no authentication required. Authenticated admins and problem setters can additionally filter by author_id.
// @Tags			Submissions
// @Produce		json
// @Param			problem_id	query		string	false	"Filter by Problem ID (UUID)"
// @Param			author		query		string	false	"Filter by Author Username"
// @Param			language	query		string	false	"Filter by Language"
// @Param			verdict		query		string	false	"Filter by Verdict"
// @Param			page		query		int		false	"Page number (default: 1)"
// @Param			limit		query		int		false	"Items per page (default: 20, max: 100)"
// @Success		200			{object}	v1_models.StatusResponse{data=SubmissionListResponse}
// @Failure		400			{object}	v1_models.StatusResponse
// @Failure		500			{object}	v1_models.StatusResponse
// @Router			/v1/submissions [get]
func V1ListSubmissionsController(c *gin.Context) {
	// Auth is optional
	if _, exists := c.Get("current_user"); exists {
		// Just a placeholder to show auth is optional
	}

	// Pagination params
	page := 1
	limit := 20
	if p, err := strconv.Atoi(c.DefaultQuery("page", "1")); err == nil && p > 0 {
		page = p
	}
	if l, err := strconv.Atoi(c.DefaultQuery("limit", "20")); err == nil && l > 0 && l <= 100 {
		limit = l
	}
	offset := (page - 1) * limit

	// Build filters
	whereClauses := []string{}
	args := []interface{}{}
	argIdx := 1

	// Author Username filter (Public)
	if authorStr := c.Query("author"); authorStr != "" {
		whereClauses = append(whereClauses, "u.username = $"+strconv.Itoa(argIdx))
		args = append(args, authorStr)
		argIdx++
	}

	// Language filter (Public)
	if langStr := c.Query("language"); langStr != "" {
		whereClauses = append(whereClauses, "s.language = $"+strconv.Itoa(argIdx))
		args = append(args, langStr)
		argIdx++
	}

	// Verdict filter (Public)
	if verdictStr := c.Query("verdict"); verdictStr != "" {
		whereClauses = append(whereClauses, "s.verdict = $"+strconv.Itoa(argIdx))
		args = append(args, verdictStr)
		argIdx++
	}

	// Problem filter (Public)
	if problemIDStr := c.Query("problem_id"); problemIDStr != "" {
		problemID, err := uuid.Parse(problemIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Invalid problem_id: must be a valid UUID"},
			})
			return
		}
		whereClauses = append(whereClauses, "s.problem_id = $"+strconv.Itoa(argIdx))
		args = append(args, problemID)
		argIdx++
	}

	// Access Control: Filter submissions by problem status and user role
	var currentUser *v1_models.User
	if val, exists := c.Get("current_user"); exists {
		u := val.(v1_models.User)
		currentUser = &u
	}

	if currentUser != nil && currentUser.Type == v1_models.UserTypeAdmin {
		// Admins can see all submissions for all problems
	} else if currentUser != nil {
		whereClauses = append(whereClauses, "(p.status = 'published' OR EXISTS(SELECT 1 FROM \"sustoj\".\"ProblemSetters\" ps WHERE ps.problem_id = p.id AND ps.user_id = $"+strconv.Itoa(argIdx)+"))")
		args = append(args, currentUser.ID)
		argIdx++
	} else {
		whereClauses = append(whereClauses, "p.status = 'published'")
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE "
		for i, clause := range whereClauses {
			if i > 0 {
				whereSQL += " AND "
			}
			whereSQL += clause
		}
	}

	db := database.GetDB()

	// Note: We need a JOIN for Author Username and Problem Title.
	joinSQL := ` FROM "sustoj"."Submissions" s
	             LEFT JOIN "sustoj"."Users" u ON s.author_id = u.id
	             LEFT JOIN "sustoj"."Problems" p ON s.problem_id = p.id `
	
	// Total count
	var total int
	countQuery := `SELECT COUNT(*) ` + joinSQL + whereSQL
	if err := db.QueryRowx(countQuery, args...).Scan(&total); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to count submissions", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// Paginated rows — append limit/offset args
	listArgs := append(args, limit, offset)
	listQuery := `SELECT s.id, s.problem_id, s.source_code, s.language, s.verdict, s.status, s.time_spent, s.average_memory_usage, s.created_at, s.author_id,
	                     COALESCE(u.username, 'Unknown') AS author_username,
	                     COALESCE(p.title, 'Unknown Problem') AS problem_title
	              ` + joinSQL + whereSQL +
		` ORDER BY s.created_at DESC
	              LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)

	items := []v1_models.SubmissionWithDetails{}
	if err := db.Select(&items, listQuery, listArgs...); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to list submissions", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data: SubmissionListResponse{
			Total: total,
			Page:  page,
			Limit: limit,
			Items: items,
		},
	})
}

func isJudgeServerRequest(c *gin.Context) bool {
	secret := os.Getenv("JUDGE_SERVER_SECRET")
	if secret == "" {
		return false
	}
	headerSecret := c.GetHeader("X-Judge-Server-Secret")
	if headerSecret == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(headerSecret), []byte(secret)) == 1
}

// @Summary		Get Submission
// @Description	Returns a single submission by ID. Public endpoint — no authentication required.
// @Tags			Submissions
// @Produce		json
// @Param			id	path		string	true	"Submission ID"
// @Success		200	{object}	v1_models.StatusResponse{data=v1_models.Submission}
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/submissions/{id} [get]
func V1GetSubmissionController(c *gin.Context) {

	submissionIDStr := c.Param("id")
	submissionID, err := uuid.Parse(submissionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Invalid submission ID"},
		})
		return
	}

	db := database.GetDB()

	var submission v1_models.Submission
	err = db.Get(
		&submission,
		`SELECT id, problem_id, source_code, language, verdict, status, time_spent, average_memory_usage, created_at, author_id
		 FROM "sustoj"."Submissions" WHERE id = $1`,
		submissionID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Submission not found"},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to fetch submission", "error", err, "submissionID", submissionID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// Fetch the problem to check access rights
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`, submission.ProblemID)
	if err == nil && problem.Status != v1_models.ProblemStatusPublished {
		// Access control for draft/pending problems: allowed for judge server, submission author, problem setter, or admin
		isAllowed := isJudgeServerRequest(c)
		if !isAllowed {
			var currentUser *v1_models.User
			if val, exists := c.Get("current_user"); exists {
				u := val.(v1_models.User)
				currentUser = &u
			}

			if currentUser != nil {
				if currentUser.ID == submission.AuthorID || currentUser.Type == v1_models.UserTypeAdmin {
					isAllowed = true
				} else {
					var count int
					_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problem.ID, currentUser.ID)
					if count > 0 {
						isAllowed = true
					}
				}
			}
		}

		if !isAllowed {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Access denied: This problem is not public"},
			})
			return
		}
	}
	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    submission,
	})
}

// @Summary		List Submission Testcase Results
// @Description	Returns all per-testcase run results for a submission. Public endpoint — no authentication required.
// @Tags			Submissions
// @Produce		json
// @Param			id	path		string	true	"Submission ID"
// @Success		200	{object}	v1_models.StatusResponse{data=[]v1_models.SubmissionTestcase}
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/submissions/{id}/testcases [get]
func V1GetSubmissionTestcasesController(c *gin.Context) {

	submissionIDStr := c.Param("id")
	submissionID, err := uuid.Parse(submissionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "Invalid submission ID"},
		})
		return
	}

	db := database.GetDB()

	// Verify submission exists and fetch problem ID & author ID
	var submission struct {
		ProblemID uuid.UUID `db:"problem_id"`
		AuthorID  uuid.UUID `db:"author_id"`
	}
	err = db.Get(&submission, `SELECT problem_id, author_id FROM "sustoj"."Submissions" WHERE id = $1`, submissionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Submission not found"},
			})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to check submission existence", "error", err, "submissionID", submissionID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	// Access control for draft/pending problems
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id, status FROM "sustoj"."Problems" WHERE id = $1`, submission.ProblemID)
	if err == nil && problem.Status != v1_models.ProblemStatusPublished {
		isAllowed := isJudgeServerRequest(c)
		if !isAllowed {
			var currentUser *v1_models.User
			if val, exists := c.Get("current_user"); exists {
				u := val.(v1_models.User)
				currentUser = &u
			}

			if currentUser != nil {
				if currentUser.ID == submission.AuthorID || currentUser.Type == v1_models.UserTypeAdmin {
					isAllowed = true
				} else {
					var count int
					_ = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problem.ID, currentUser.ID)
					if count > 0 {
						isAllowed = true
					}
				}
			}
		}

		if !isAllowed {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error:   &v1_models.ApiError{Message: "Access denied: This problem is not public"},
			})
			return
		}
	}

	var testcases []v1_models.SubmissionTestcase
	if err := db.Select(
		&testcases,
		`SELECT id, submission_id, testcase_id, verdict, checker_output, time_spent, memory_usage, serial
		 FROM "sustoj"."SubmissionTestcase"
		 WHERE submission_id = $1
		 ORDER BY serial ASC`,
		submissionID,
	); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to list submission testcases", "error", err, "submissionID", submissionID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error:   &v1_models.ApiError{Message: "An unexpected error occurred. Please try again."},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    testcases,
	})
}
