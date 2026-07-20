package v1_models

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// ProblemStatus represents the lifecycle state of a problem.
type ProblemStatus string

const (
	ProblemStatusDraft     ProblemStatus = "draft"
	ProblemStatusPending   ProblemStatus = "pending"
	ProblemStatusPublished ProblemStatus = "published"
)

// Problem represents the "sustoj"."Problems" database table.
type Problem struct {
	ID            uuid.UUID      `db:"id" json:"id"`
	Title         string         `db:"title" json:"title"`
	Statement     string         `db:"statement" json:"statement"`
	Note          *string        `db:"note" json:"note,omitempty"`
	Editorial     *string        `db:"editorial" json:"editorial,omitempty"`
	ExampleInput  *string        `db:"example_input" json:"example_input,omitempty"`
	ExampleOutput *string        `db:"example_output" json:"example_output,omitempty"`
	MemoryLimit   float64        `db:"memory_limit" json:"memory_limit"`
	TimeLimit     float64        `db:"time_limit" json:"time_limit"`
	Tags          pq.StringArray `db:"tags" json:"tags" swaggertype:"array,string"`
	CheckerID     *uuid.UUID     `db:"checker_id" json:"checker_id,omitempty"`
	Status        ProblemStatus  `db:"status" json:"status"`
	CreatedAt     time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time      `db:"updated_at" json:"updated_at"`
	SubmittedAt   *time.Time     `db:"submitted_at" json:"submitted_at,omitempty"`
	PublishedAt   *time.Time     `db:"published_at" json:"published_at,omitempty"`
}

// CollaboratorResponse represents a collaborator profile linked to a problem.
type CollaboratorResponse struct {
	UserID   uuid.UUID `db:"user_id" json:"user_id"`
	Username string    `db:"username" json:"username"`
	FullName string    `db:"full_name" json:"full_name"`
	Lead     bool      `db:"lead" json:"lead"`
}

// ProblemDetailResponse combines the problem details with its list of collaborators.
type ProblemDetailResponse struct {
	Problem
	Collaborators []CollaboratorResponse `json:"collaborators"`
}
