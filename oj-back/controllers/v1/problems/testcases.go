package problems

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// MaxTestcaseFileSize represents the maximum size allowed for a single uncompressed testcase file (in bytes).
// It can be adjusted via the MAX_TESTCASE_FILE_SIZE environment variable.
var MaxTestcaseFileSize int64 = 10 * 1024 * 1024 // Default 10MB

func init() {
	if val := os.Getenv("MAX_TESTCASE_FILE_SIZE"); val != "" {
		var parsed int64
		if _, err := fmt.Sscanf(val, "%d", &parsed); err == nil && parsed > 0 {
			MaxTestcaseFileSize = parsed
		}
	}
}

// CountingReader wraps an io.ReadCloser to limit and count the total bytes read,
// actively preventing Zip Bomb vulnerabilities during extraction.
type CountingReader struct {
	rc        io.ReadCloser
	readBytes int64
	maxBytes  int64
}

func NewCountingReader(rc io.ReadCloser, maxBytes int64) *CountingReader {
	return &CountingReader{rc: rc, maxBytes: maxBytes}
}

func (cr *CountingReader) Read(p []byte) (n int, err error) {
	n, err = cr.rc.Read(p)
	cr.readBytes += int64(n)
	if cr.readBytes > cr.maxBytes {
		return n, fmt.Errorf("file size limit exceeded: file is larger than the maximum allowed limit of %d bytes", cr.maxBytes)
	}
	return n, err
}

func (cr *CountingReader) Close() error {
	return cr.rc.Close()
}

// SortTestcasesRequest represents the payload to sort testcases.
type SortTestcasesRequest struct {
	TestcaseIDs []uuid.UUID `json:"testcase_ids" binding:"required"`
}

// UpdateTestcaseRequest represents the payload to update a testcase label and sample status.
type UpdateTestcaseRequest struct {
	Label    string `json:"label" binding:"required,min=1,max=100"`
	IsSample *bool  `json:"is_sample"`
}

// TestcaseResponse represents the structured details returned for a testcase.
type TestcaseResponse struct {
	ID        uuid.UUID `json:"id"`
	ProblemID uuid.UUID `json:"problem_id"`
	Label     *string   `json:"label,omitempty"`
	Serial    int       `json:"serial"`
	HasOutput bool      `json:"has_output"`
	IsSample  bool      `json:"is_sample"`
	InputURL  string    `json:"input_url"`
	OutputURL *string   `json:"output_url,omitempty"`
}

type ZipGroup struct {
	Input    *zip.File
	Output   *zip.File
	Order    int
	Label    string
	BaseName string
}

// @Summary		Bulk Upload Testcases
// @Description	Parses a ZIP file, matches pairs of 1_TESTCASE_NAME.[in|out], and uploads testcases to S3.
// @Tags			Problems
// @Accept			multipart/form-data
// @Produce		json
// @Security		BearerAuth
// @Param			id			path		string	true	"Problem ID"
// @Param			zip_file	formData	file	true	"ZIP file containing testcases"
// @Success		201			{object}	v1_models.StatusResponse{data=[]TestcaseResponse}
// @Failure		400			{object}	v1_models.StatusResponse
// @Failure		401			{object}	v1_models.StatusResponse
// @Failure		403			{object}	v1_models.StatusResponse
// @Failure		404			{object}	v1_models.StatusResponse
// @Failure		500			{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/testcases/bulk [post]
func V1BulkUploadTestcasesController(c *gin.Context) {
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

	db := database.GetDB()

	// Verify problem exists and user is a collaborator or admin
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for testcase upload", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if currentUser.Type != v1_models.UserTypeAdmin {
		var count int
		err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
		if err != nil || count == 0 {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: You are not a collaborator on this problem",
				},
			})
			return
		}
	}

	// Fetch ZIP from multipart form
	file, err := c.FormFile("zip_file")
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed: zip_file is required",
			},
		})
		return
	}

	// Limit zip file size to prevent OOM / disk exhaustion
	maxZipSize := MaxTestcaseFileSize * 10
	if file.Size > maxZipSize {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: fmt.Sprintf("Validation failed: zip_file size (%d bytes) exceeds the maximum allowed bulk size of %d bytes", file.Size, maxZipSize),
			},
		})
		return
	}

	src, err := file.Open()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to open uploaded ZIP file", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer src.Close()

	// Create a temporary file on disk to stream the ZIP content
	tempFile, err := os.CreateTemp("", "sustoj-bulk-testcases-*.zip")
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to create temporary file", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	defer func() {
		tempFile.Close()
		os.Remove(tempFile.Name())
	}()

	// Copy from multipart stream to the temp file using a limited reader to prevent disk exhaustion
	_, err = io.Copy(tempFile, io.LimitReader(src, maxZipSize))
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to copy ZIP upload to temporary file", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Seek back to the start of the temp file for zip.NewReader
	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to seek temporary file to start", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// zip.NewReader accepts an io.ReaderAt (which *os.File implements) and the size
	zipReader, err := zip.NewReader(tempFile, file.Size)
	if err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Invalid zip archive file",
			},
		})
		return
	}

	groups := make(map[string]*ZipGroup)

	// Group files in ZIP by base keys matching order_label.[in|out]
	for _, f := range zipReader.File {
		// Ignore directories
		if f.FileInfo().IsDir() {
			continue
		}

		// Enforce size limit on each uncompressed testcase file
		if int64(f.UncompressedSize64) > MaxTestcaseFileSize {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: fmt.Sprintf("Validation failed: file '%s' uncompressed size (%d bytes) exceeds the maximum allowed size of %d bytes", f.Name, f.UncompressedSize64, MaxTestcaseFileSize),
				},
			})
			return
		}

		baseName := f.Name
		if idx := strings.LastIndex(baseName, "/"); idx != -1 {
			baseName = baseName[idx+1:]
		}

		// Skip system metadata files
		if baseName == "" || strings.HasPrefix(baseName, ".") || strings.Contains(f.Name, "__MACOSX") {
			continue
		}

		var ext string
		if strings.HasSuffix(baseName, ".in") {
			ext = ".in"
		} else if strings.HasSuffix(baseName, ".out") {
			ext = ".out"
		} else {
			continue
		}

		baseNoExt := baseName[:len(baseName)-len(ext)]
		idx := strings.Index(baseNoExt, "_")
		if idx == -1 {
			continue // Skip files not matching order_name pattern
		}

		orderStr := baseNoExt[:idx]
		labelStr := baseNoExt[idx+1:]

		var orderVal int
		_, err := fmt.Sscanf(orderStr, "%d", &orderVal)
		if err != nil {
			continue // Skip if order prefix is not an integer
		}

		g, exists := groups[baseNoExt]
		if !exists {
			g = &ZipGroup{
				Order:    orderVal,
				Label:    labelStr,
				BaseName: baseNoExt,
			}
			groups[baseNoExt] = g
		}

		if ext == ".in" {
			g.Input = f
		} else {
			g.Output = f
		}
	}

	var candidates []*ZipGroup
	for _, g := range groups {
		// Enforce mandatory input (.in) requirement
		if g.Input == nil {
			// If only an output file exists without a corresponding input file, report this error properly.
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: fmt.Sprintf("Validation failed: Testcase '%s' is missing its mandatory .in file", g.BaseName),
				},
			})
			return
		}
		candidates = append(candidates, g)
	}

	if len(candidates) == 0 {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "No valid testcases matching format found in ZIP. Files must be named: [number]_[name].[in|out]",
			},
		})
		return
	}

	// Sort candidates by parsed order prefix, falling back to label
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Order != candidates[j].Order {
			return candidates[i].Order < candidates[j].Order
		}
		return candidates[i].Label < candidates[j].Label
	})

	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to start bulk testcase transaction", "error", err)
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

	var uploadedS3Keys []string
	txCommitted := false
	defer func() {
		if !txCommitted {
			slog.InfoContext(c.Request.Context(), "Bulk upload failed mid-transaction; cleaning up uploaded files", "count", len(uploadedS3Keys))
			for _, key := range uploadedS3Keys {
				err := services.DeleteFile(context.Background(), key)
				if err != nil {
					slog.Warn("failed to delete orphaned S3 file on bulk upload failure", "error", err, "key", key)
				}
			}
		}
	}()

	// Retrieve all existing testcases for the problem so we can clean up their S3 objects on success
	var oldTestcases []v1_models.Testcase
	err = tx.Select(&oldTestcases, `SELECT id, has_output FROM "sustoj"."Testcases" WHERE problem_id = $1`, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query existing testcases for bulk overwrite", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Delete all existing database records for this problem's testcases
	_, err = tx.Exec(`DELETE FROM "sustoj"."Testcases" WHERE problem_id = $1`, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete existing testcase records for bulk overwrite", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	var createdTestcases []v1_models.Testcase
	now := time.Now().UTC()

	// Upload each candidate to S3 and save to database
	for i, g := range candidates {
		testcaseID := uuid.New()
		serial := i + 1

		// 1. Read input file
		rawInReader, err := g.Input.Open()
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to open zip file input reader", "error", err, "file", g.Input.Name)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
		inReader := NewCountingReader(rawInReader, MaxTestcaseFileSize)

		// Read first 512 bytes to detect content type
		inBuf := make([]byte, 512)
		nIn, err := io.ReadFull(inReader, inBuf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			inReader.Close()
			slog.ErrorContext(c.Request.Context(), "failed to read input file prefix for validation", "error", err, "file", g.Input.Name)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		inContentType := http.DetectContentType(inBuf[:nIn])
		if !strings.HasPrefix(inContentType, "text/") {
			inReader.Close()
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: fmt.Sprintf("Validation failed: input file '%s' must be plain text, got %s", g.Input.Name, inContentType),
				},
			})
			return
		}

		// Reconstruct the reader so the detected bytes are prepended back
		fullInReader := io.MultiReader(bytes.NewReader(inBuf[:nIn]), inReader)

		// Upload input file
		inKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), testcaseID.String())
		_, err = services.UploadFile(c.Request.Context(), inKey, fullInReader, "text/plain", MaxTestcaseFileSize)
		inReader.Close()
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to upload input file to S3", "error", err, "key", inKey)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}
		uploadedS3Keys = append(uploadedS3Keys, inKey)

		hasOutput := false
		if g.Output != nil {
			// 2. Read output file (optional)
			rawOutReader, err := g.Output.Open()
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to open zip file output reader", "error", err, "file", g.Output.Name)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}
			outReader := NewCountingReader(rawOutReader, MaxTestcaseFileSize)

			// Read first 512 bytes to detect content type
			outBuf := make([]byte, 512)
			nOut, err := io.ReadFull(outReader, outBuf)
			if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				outReader.Close()
				slog.ErrorContext(c.Request.Context(), "failed to read output file prefix for validation", "error", err, "file", g.Output.Name)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}

			outContentType := http.DetectContentType(outBuf[:nOut])
			if !strings.HasPrefix(outContentType, "text/") {
				outReader.Close()
				c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: fmt.Sprintf("Validation failed: output file '%s' must be plain text, got %s", g.Output.Name, outContentType),
					},
				})
				return
			}

			// Reconstruct the reader so the detected bytes are prepended back
			fullOutReader := io.MultiReader(bytes.NewReader(outBuf[:nOut]), outReader)

			// Upload output file
			outKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), testcaseID.String())
			_, err = services.UploadFile(c.Request.Context(), outKey, fullOutReader, "text/plain", MaxTestcaseFileSize)
			outReader.Close()
			if err != nil {
				slog.ErrorContext(c.Request.Context(), "failed to upload output file to S3", "error", err, "key", outKey)
				c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "An unexpected error occurred. Please try again.",
					},
				})
				return
			}
			uploadedS3Keys = append(uploadedS3Keys, outKey)
			hasOutput = true
		}

		// Insert Testcase record
		labelVal := strings.ReplaceAll(g.Label, "_", " ")
		isSample := strings.Contains(strings.ToLower(labelVal), "sample")
		_, err = tx.Exec(
			`INSERT INTO "sustoj"."Testcases" (id, problem_id, label, serial, has_output, is_sample, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
			testcaseID, problemID, labelVal, serial, hasOutput, isSample, now,
		)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to insert testcase record into database", "error", err, "problemID", problemID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		createdTestcases = append(createdTestcases, v1_models.Testcase{
			ID:        testcaseID,
			ProblemID: problemID,
			Label:     &labelVal,
			Serial:    serial,
			HasOutput: hasOutput,
			IsSample:  isSample,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit bulk testcase transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}
	txCommitted = true

	// Clean up old S3 objects for the overwritten testcases
	for _, tc := range oldTestcases {
		inKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), tc.ID.String())
		err = services.DeleteFile(c.Request.Context(), inKey)
		if err != nil {
			slog.WarnContext(c.Request.Context(), "failed to delete S3 input file on bulk testcase overwrite", "error", err, "key", inKey)
		}

		if tc.HasOutput {
			outKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), tc.ID.String())
			err = services.DeleteFile(c.Request.Context(), outKey)
			if err != nil {
				slog.WarnContext(c.Request.Context(), "failed to delete S3 output file on bulk testcase overwrite", "error", err, "key", outKey)
			}
		}
	}

	// Format response including URLs
	var responseList []TestcaseResponse
	for _, tc := range createdTestcases {
		inputURL := fmt.Sprintf("/v1/problems/%s/testcases/%s/file/input", problemID.String(), tc.ID.String())
		var outputURL *string
		if tc.HasOutput {
			outURLStr := fmt.Sprintf("/v1/problems/%s/testcases/%s/file/output", problemID.String(), tc.ID.String())
			outputURL = &outURLStr
		}

		responseList = append(responseList, TestcaseResponse{
			ID:        tc.ID,
			ProblemID: tc.ProblemID,
			Label:     tc.Label,
			Serial:    tc.Serial,
			HasOutput: tc.HasOutput,
			IsSample:  tc.IsSample,
			InputURL:  inputURL,
			OutputURL: outputURL,
		})
	}

	c.JSON(http.StatusCreated, v1_models.StatusResponse{
		Success: true,
		Data:    responseList,
	})
}

// @Summary		Sort Testcases
// @Description	Reorders testcases manually using an ordered list of IDs.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id		path		string					true	"Problem ID"
// @Param			request	body		SortTestcasesRequest	true	"Ordered list of testcase IDs"
// @Success		200		{object}	v1_models.StatusResponse
// @Failure		400		{object}	v1_models.StatusResponse
// @Failure		401		{object}	v1_models.StatusResponse
// @Failure		403		{object}	v1_models.StatusResponse
// @Failure		404		{object}	v1_models.StatusResponse
// @Failure		500		{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/testcases/sort [put]
func V1SortTestcasesController(c *gin.Context) {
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

	var req SortTestcasesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed: testcase_ids is required",
			},
		})
		return
	}

	db := database.GetDB()

	// Verify problem exists and user is collaborator or admin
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for sorting", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if currentUser.Type != v1_models.UserTypeAdmin {
		var count int
		err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
		if err != nil || count == 0 {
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
		slog.ErrorContext(c.Request.Context(), "failed to start sort transaction", "error", err)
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

	now := time.Now().UTC()

	// Update each testcase's serial ordering in database
	for i, tcID := range req.TestcaseIDs {
		serial := i + 1
		result, err := tx.Exec(
			`UPDATE "sustoj"."Testcases" SET serial = $1, updated_at = $2 WHERE id = $3 AND problem_id = $4`,
			serial, now, tcID, problemID,
		)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "failed to update testcase serial", "error", err, "testcaseID", tcID)
			c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "An unexpected error occurred. Please try again.",
				},
			})
			return
		}

		rows, _ := result.RowsAffected()
		if rows == 0 {
			c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: fmt.Sprintf("Validation failed: Testcase ID %s does not exist for this problem", tcID.String()),
				},
			})
			return
		}
	}

	err = tx.Commit()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to commit sort transaction", "error", err)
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
		Data:    "Testcases reordered successfully",
	})
}

// @Summary		Update Testcase
// @Description	Allows collaborators to modify testcase labels.
// @Tags			Problems
// @Accept			json
// @Produce		json
// @Security		BearerAuth
// @Param			id			path		string					true	"Problem ID"
// @Param			testcase_id	path		string					true	"Testcase ID"
// @Param			request		body		UpdateTestcaseRequest	true	"Updated testcase details"
// @Success		200			{object}	v1_models.StatusResponse
// @Failure		400			{object}	v1_models.StatusResponse
// @Failure		401			{object}	v1_models.StatusResponse
// @Failure		403			{object}	v1_models.StatusResponse
// @Failure		404			{object}	v1_models.StatusResponse
// @Failure		500			{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/testcases/{testcase_id} [put]
func V1UpdateTestcaseController(c *gin.Context) {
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

	var req UpdateTestcaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Validation failed: label is required",
			},
		})
		return
	}

	db := database.GetDB()

	// Verify problem exists and user is a collaborator or admin
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for testcase update", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if currentUser.Type != v1_models.UserTypeAdmin {
		var count int
		err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
		if err != nil || count == 0 {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: You are not a collaborator on this problem",
				},
			})
			return
		}
	}

	now := time.Now().UTC()
	var query string
	var args []interface{}
	if req.IsSample != nil {
		query = `UPDATE "sustoj"."Testcases" SET label = $1, is_sample = $2, updated_at = $3 WHERE id = $4 AND problem_id = $5`
		args = []interface{}{req.Label, *req.IsSample, now, testcaseID, problemID}
	} else {
		query = `UPDATE "sustoj"."Testcases" SET label = $1, updated_at = $2 WHERE id = $3 AND problem_id = $4`
		args = []interface{}{req.Label, now, testcaseID, problemID}
	}
	result, err := db.Exec(query, args...)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update testcase label", "error", err, "testcaseID", testcaseID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "Testcase not found for this problem",
			},
		})
		return
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "Testcase label updated successfully",
	})
}

// @Summary		List Testcases
// @Description	Lists all testcases for a problem, sorted by serial.
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			id	path		string	true	"Problem ID"
// @Success		200	{object}	v1_models.StatusResponse{data=[]TestcaseResponse}
// @Failure		400	{object}	v1_models.StatusResponse
// @Failure		401	{object}	v1_models.StatusResponse
// @Failure		403	{object}	v1_models.StatusResponse
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/testcases [get]
func V1ListTestcasesController(c *gin.Context) {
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

	db := database.GetDB()

	// Verify problem exists and user is a collaborator or admin (if draft/pending)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for listing testcases", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if problem.Status == v1_models.ProblemStatusDraft || problem.Status == v1_models.ProblemStatusPending {
		if currentUser.Type != v1_models.UserTypeAdmin {
			var count int
			err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
			if err != nil || count == 0 {
				c.JSON(http.StatusForbidden, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "Access denied: You are not a collaborator on this problem",
					},
				})
				return
			}
		}
	}

	var testcases []v1_models.Testcase
	err = db.Select(
		&testcases,
		`SELECT id, problem_id, label, serial, has_output, is_sample, created_at, updated_at FROM "sustoj"."Testcases" WHERE problem_id = $1 ORDER BY serial ASC`,
		problemID,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query testcases list", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	var responseList []TestcaseResponse
	for _, tc := range testcases {
		inputURL := fmt.Sprintf("/v1/problems/%s/testcases/%s/file/input", problemID.String(), tc.ID.String())
		var outputURL *string
		if tc.HasOutput {
			outURLStr := fmt.Sprintf("/v1/problems/%s/testcases/%s/file/output", problemID.String(), tc.ID.String())
			outputURL = &outURLStr
		}

		responseList = append(responseList, TestcaseResponse{
			ID:        tc.ID,
			ProblemID: tc.ProblemID,
			Label:     tc.Label,
			Serial:    tc.Serial,
			HasOutput: tc.HasOutput,
			IsSample:  tc.IsSample,
			InputURL:  inputURL,
			OutputURL: outputURL,
		})
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    responseList,
	})
}

// @Summary		Get Testcase File
// @Description	Streams the file from S3. Protects output content if output doesn't exist.
// @Tags			Problems
// @Produce		text/plain
// @Security		BearerAuth
// @Param			id			path		string	true	"Problem ID"
// @Param			testcase_id	path		string	true	"Testcase ID"
// @Param			type		path		string	true	"File type (input or output)"
// @Success		200			{string}	string	"File content stream"
// @Failure		400			{object}	v1_models.StatusResponse
// @Failure		401			{object}	v1_models.StatusResponse
// @Failure		403			{object}	v1_models.StatusResponse
// @Failure		404			{object}	v1_models.StatusResponse
// @Failure		500			{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/testcases/{testcase_id}/file/{type} [get]
func V1GetTestcaseFileController(c *gin.Context) {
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

	// Verify problem exists and user is a collaborator or admin (if draft/pending)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for testcase file download", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Verify testcase exists for this problem
	var tc v1_models.Testcase
	err = db.Get(&tc, `SELECT id, has_output, is_sample FROM "sustoj"."Testcases" WHERE id = $1 AND problem_id = $2`, testcaseID, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query testcase record", "error", err, "testcaseID", testcaseID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Determine if the current user has full access (admin or collaborator)
	isCollabOrAdmin := currentUser.Type == v1_models.UserTypeAdmin
	if !isCollabOrAdmin {
		var count int
		err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
		if err == nil && count > 0 {
			isCollabOrAdmin = true
		}
	}

	// Enforce security restrictions for non-collaborators / non-admins
	if !isCollabOrAdmin {
		// Non-collaborators are denied access to draft/pending problems entirely
		if problem.Status == v1_models.ProblemStatusDraft || problem.Status == v1_models.ProblemStatusPending {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: You are not a collaborator on this problem",
				},
			})
			return
		}

		// For published problems, non-collaborators can only download sample testcase files
		if !tc.IsSample {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: Non-sample testcase files are restricted",
				},
			})
			return
		}
	}

	// Enforce output presence protection
	if fileType == "output" && !tc.HasOutput {
		c.JSON(http.StatusNotFound, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "This testcase does not contain an output file",
			},
		})
		return
	}

	// Retrieve file content from S3 and stream directly
	var s3Key string
	if fileType == "input" {
		s3Key = fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), testcaseID.String())
	} else {
		s3Key = fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), testcaseID.String())
	}

	reader, err := services.DownloadFile(c.Request.Context(), s3Key)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to download testcase file from S3", "error", err, "key", s3Key)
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

// @Summary		Delete Testcase
// @Description	Deletes a specific testcase.
// @Tags			Problems
// @Produce		json
// @Security		BearerAuth
// @Param			id			path		string	true	"Problem ID"
// @Param			testcase_id	path		string	true	"Testcase ID"
// @Success		200			{object}	v1_models.StatusResponse
// @Failure		400			{object}	v1_models.StatusResponse
// @Failure		401			{object}	v1_models.StatusResponse
// @Failure		403			{object}	v1_models.StatusResponse
// @Failure		404			{object}	v1_models.StatusResponse
// @Failure		500			{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/testcases/{testcase_id} [delete]
func V1DeleteTestcaseController(c *gin.Context) {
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

	db := database.GetDB()

	// Verify problem exists and user is a collaborator or admin
	var problem v1_models.Problem
	err = db.Get(&problem, `SELECT id FROM "sustoj"."Problems" WHERE id = $1`, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for testcase delete", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	if currentUser.Type != v1_models.UserTypeAdmin {
		var count int
		err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
		if err != nil || count == 0 {
			c.JSON(http.StatusForbidden, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Access denied: You are not a collaborator on this problem",
				},
			})
			return
		}
	}

	// Start transaction
	tx, err := db.Beginx()
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to start testcase delete transaction", "error", err)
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

	// Verify testcase exists
	var tc v1_models.Testcase
	err = tx.Get(&tc, `SELECT id, serial, has_output FROM "sustoj"."Testcases" WHERE id = $1 AND problem_id = $2`, testcaseID, problemID)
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
		slog.ErrorContext(c.Request.Context(), "failed to query testcase details for deletion", "error", err, "testcaseID", testcaseID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Delete from database
	_, err = tx.Exec(`DELETE FROM "sustoj"."Testcases" WHERE id = $1`, testcaseID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete testcase record from database", "error", err, "testcaseID", testcaseID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Recompact serial sequence for remaining testcases
	now := time.Now().UTC()
	_, err = tx.Exec(
		`UPDATE "sustoj"."Testcases" SET serial = serial - 1, updated_at = $1 WHERE problem_id = $2 AND serial > $3`,
		now, problemID, tc.Serial,
	)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to recompact testcase serials on deletion", "error", err, "problemID", problemID, "deletedSerial", tc.Serial)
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
		slog.ErrorContext(c.Request.Context(), "failed to commit testcase deletion transaction", "error", err)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Purge S3 Objects asynchronously or inline (inline is safer to verify)
	inKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), testcaseID.String())
	err = services.DeleteFile(c.Request.Context(), inKey)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to delete S3 input file on testcase deletion", "error", err, "key", inKey)
	}

	if tc.HasOutput {
		outKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), testcaseID.String())
		err = services.DeleteFile(c.Request.Context(), outKey)
		if err != nil {
			slog.WarnContext(c.Request.Context(), "failed to delete S3 output file on testcase deletion", "error", err, "key", outKey)
		}
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    "Testcase deleted successfully",
	})
}

type PublicSampleTestcaseResponse struct {
	ID        uuid.UUID `json:"id"`
	Serial    int       `json:"serial"`
	Label     *string   `json:"label,omitempty"`
	Input     string    `json:"input"`
	Output    string    `json:"output"`
}

// V1GetPublicSampleTestcasesController returns all sample testcases for a problem with input and output file contents.
// @Summary		Get Sample Testcases
// @Description	Returns all sample testcases (with input & output text content) for a problem.
// @Tags			Problems
// @Produce		json
// @Param			id	path		string	true	"Problem ID"
// @Success		200	{object}	v1_models.StatusResponse{data=[]PublicSampleTestcaseResponse}
// @Failure		404	{object}	v1_models.StatusResponse
// @Failure		500	{object}	v1_models.StatusResponse
// @Router			/v1/problems/{id}/samples [get]
func V1GetPublicSampleTestcasesController(c *gin.Context) {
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
		slog.ErrorContext(c.Request.Context(), "failed to query problem for samples", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	// Check access permissions if draft/pending
	if problem.Status == v1_models.ProblemStatusDraft || problem.Status == v1_models.ProblemStatusPending {
		val, exists := c.Get("current_user")
		if !exists {
			c.JSON(http.StatusUnauthorized, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Authentication required to view draft problem samples",
				},
			})
			return
		}
		currentUser := val.(v1_models.User)
		if currentUser.Type != v1_models.UserTypeAdmin {
			var count int
			err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."ProblemSetters" WHERE problem_id = $1 AND user_id = $2`, problemID, currentUser.ID)
			if err != nil || count == 0 {
				c.JSON(http.StatusForbidden, v1_models.StatusResponse{
					Success: false,
					Error: &v1_models.ApiError{
						Message: "Access denied: You are not a collaborator on this problem",
					},
				})
				return
			}
		}
	}

	var testcases []v1_models.Testcase
	query := `
		SELECT id, problem_id, label, serial, has_output, is_sample, created_at, updated_at
		FROM "sustoj"."Testcases"
		WHERE problem_id = $1 AND is_sample = true
		ORDER BY serial ASC
	`
	err = db.Select(&testcases, query, problemID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query sample testcases", "error", err, "problemID", problemID)
		c.JSON(http.StatusInternalServerError, v1_models.StatusResponse{
			Success: false,
			Error: &v1_models.ApiError{
				Message: "An unexpected error occurred. Please try again.",
			},
		})
		return
	}

	sampleResponses := make([]PublicSampleTestcaseResponse, 0, len(testcases))
	for _, tc := range testcases {
		inputContent := ""
		outputContent := ""

		inKey := fmt.Sprintf("testcases/%s/%s/input.txt", problemID.String(), tc.ID.String())
		rc, err := services.DownloadFile(c.Request.Context(), inKey)
		if err == nil && rc != nil {
			buf, _ := io.ReadAll(io.LimitReader(rc, 100*1024))
			_ = rc.Close()
			inputContent = string(buf)
		}

		if tc.HasOutput {
			outKey := fmt.Sprintf("testcases/%s/%s/output.txt", problemID.String(), tc.ID.String())
			rc, err := services.DownloadFile(c.Request.Context(), outKey)
			if err == nil && rc != nil {
				buf, _ := io.ReadAll(io.LimitReader(rc, 100*1024))
				_ = rc.Close()
				outputContent = string(buf)
			}
		}

		sampleResponses = append(sampleResponses, PublicSampleTestcaseResponse{
			ID:     tc.ID,
			Serial: tc.Serial,
			Label:  tc.Label,
			Input:  inputContent,
			Output: outputContent,
		})
	}

	c.JSON(http.StatusOK, v1_models.StatusResponse{
		Success: true,
		Data:    sampleResponses,
	})
}
