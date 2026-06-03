package v1_models

import (
	"github.com/google/uuid"
)

// Checker represents the "sustoj"."Checker" database table.
type Checker struct {
	ID         uuid.UUID    `db:"id" json:"id"`
	Name       string       `db:"name" json:"name"`
	SourceCode string       `db:"source_code" json:"source_code"`
	Language   ProgLanguage `db:"language" json:"language"`
	IsDefault  bool         `db:"is_default" json:"is_default"`
}
