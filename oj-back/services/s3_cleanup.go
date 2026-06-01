package services

import (
	"context"
	"log/slog"
	"strings"
	"sust-oj/back/database"
	"time"

	"github.com/google/uuid"
)

// ActiveUploadProtectionThreshold is the duration to protect newly uploaded files
// from background cleanup before they are committed to the database.
var ActiveUploadProtectionThreshold = 15 * time.Minute

// StartOrphanedS3CleanupWorker runs a background goroutine that periodically scans
// S3 for orphaned testcase files (files whose database record no longer exists)
// and deletes them. It skips files modified in the last 15 minutes to prevent race
// conditions with active uploads.
func StartOrphanedS3CleanupWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				slog.Info("Running background S3 garbage collection...")
				db := database.GetDB()
				if db == nil {
					slog.Warn("Database not initialized, skipping S3 garbage collection")
					continue
				}

				// List all files in the testcases/ directory in S3
				objects, err := ListObjects(context.Background(), "testcases/")
				if err != nil {
					slog.Error("failed to list S3 objects for background cleanup", "error", err)
					continue
				}

				prunedCount := 0
				for _, obj := range objects {
					// Enforce active upload protection
					if ActiveUploadProtectionThreshold > 0 && time.Since(obj.LastModified) < ActiveUploadProtectionThreshold {
						continue
					}

					// S3 key structure: testcases/<problemID>/<testcaseID>/[input|output].txt
					parts := strings.Split(obj.Key, "/")
					if len(parts) < 4 || parts[0] != "testcases" {
						continue
					}

					testcaseIDStr := parts[2]
					testcaseID, err := uuid.Parse(testcaseIDStr)
					if err != nil {
						// Skip if parts[2] is not a valid UUID
						continue
					}

					// Check if this testcase ID exists in the database
					var count int
					err = db.Get(&count, `SELECT COUNT(1) FROM "sustoj"."Testcases" WHERE id = $1`, testcaseID)
					if err != nil {
						slog.Error("failed to query testcase ID in database during S3 cleanup", "error", err, "testcaseID", testcaseID)
						continue
					}

					if count == 0 {
						// Delete orphaned file from S3
						err = DeleteFile(context.Background(), obj.Key)
						if err != nil {
							slog.Warn("failed to delete orphaned S3 object in background cleanup", "error", err, "key", obj.Key)
						} else {
							slog.Info("Successfully pruned orphaned S3 object", "key", obj.Key)
							prunedCount++
						}
					}
				}

				if prunedCount > 0 {
					slog.Info("Finished S3 garbage collection", "pruned_files_count", prunedCount)
				}

			case <-ctx.Done():
				slog.Info("S3 garbage collection worker stopping")
				return
			}
		}
	}()
}
