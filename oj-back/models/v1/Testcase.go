package v1_models

import (
	"time"

	"github.com/google/uuid"
)

// Testcase represents the "sustoj"."Testcases" database table.
type Testcase struct {
	ID        uuid.UUID `db:"id" json:"id"`
	ProblemID uuid.UUID `db:"problem_id" json:"problem_id"`
	Label     *string   `db:"label" json:"label,omitempty"`
	Serial    int       `db:"serial" json:"serial"`
	HasOutput bool      `db:"has_output" json:"has_output"`
	IsSample  bool      `db:"is_sample" json:"is_sample"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}
