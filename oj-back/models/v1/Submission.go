package v1_models

import (
	"time"

	"github.com/google/uuid"
)

// ProgLanguage represents a supported programming language.
type ProgLanguage string

const (
	ProgLanguageC      ProgLanguage = "c"
	ProgLanguageCpp    ProgLanguage = "cpp"
	ProgLanguageJava   ProgLanguage = "java"
	ProgLanguagePython ProgLanguage = "python"
	ProgLanguageGo     ProgLanguage = "go"
	ProgLanguageRust   ProgLanguage = "rust"
)

// VerdictType represents the outcome verdict of a submission.
type VerdictType string

const (
	VerdictPending VerdictType = "PENDING"
	VerdictAC      VerdictType = "AC"
	VerdictWA      VerdictType = "WA"
	VerdictTLE     VerdictType = "TLE"
	VerdictMLE     VerdictType = "MLE"
	VerdictRE      VerdictType = "RE"
	VerdictCE      VerdictType = "CE"
	VerdictSE      VerdictType = "SE"
	VerdictSK      VerdictType = "SK"
)

// Submission represents the "sustoj"."Submissions" database table.
type Submission struct {
	ID                 uuid.UUID    `db:"id" json:"id"`
	ProblemID          uuid.UUID    `db:"problem_id" json:"problem_id"`
	SourceCode         string       `db:"source_code" json:"source_code"`
	Language           ProgLanguage `db:"language" json:"language"`
	Verdict            VerdictType  `db:"verdict" json:"verdict"`
	Status             *string      `db:"status" json:"status,omitempty"`
	TimeSpent          *int         `db:"time_spent" json:"time_spent,omitempty"`
	AverageMemoryUsage *int         `db:"average_memory_usage" json:"average_memory_usage,omitempty"`
	CreatedAt          time.Time    `db:"created_at" json:"created_at"`
	AuthorID           uuid.UUID    `db:"author_id" json:"author_id"`
}

// SubmissionWithDetails includes joined user and problem details.
type SubmissionWithDetails struct {
	Submission
	AuthorUsername string `db:"author_username" json:"author_username"`
	ProblemTitle   string `db:"problem_title" json:"problem_title"`
}
