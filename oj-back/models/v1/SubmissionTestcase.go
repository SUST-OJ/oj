package v1_models

import (
	"github.com/google/uuid"
)

// SubmissionTestcase represents the "sustoj"."SubmissionTestcase" database table.
type SubmissionTestcase struct {
	ID            uuid.UUID   `db:"id" json:"id"`
	SubmissionID  uuid.UUID   `db:"submission_id" json:"submission_id"`
	TestcaseID    uuid.UUID   `db:"testcase_id" json:"testcase_id"`
	Verdict       VerdictType `db:"verdict" json:"verdict"`
	CheckerOutput string      `db:"checker_output" json:"checker_output"`
	TimeSpent     int         `db:"time_spent" json:"time_spent"`
	MemoryUsage   int         `db:"memory_usage" json:"memory_usage"`
	Serial        int         `db:"serial" json:"serial"`
}
