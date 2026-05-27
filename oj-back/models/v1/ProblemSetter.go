package v1_models

import (
	"github.com/google/uuid"
)

// ProblemSetter represents the "sustoj"."ProblemSetters" database table.
type ProblemSetter struct {
	ID        uuid.UUID `db:"id" json:"id"`
	ProblemID uuid.UUID `db:"problem_id" json:"problem_id"`
	UserID    uuid.UUID `db:"user_id" json:"user_id"`
	Lead      bool      `db:"lead" json:"lead"`
}
