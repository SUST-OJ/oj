package v1_models

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func TestUserJSON(t *testing.T) {
	studentEmail := "student@sust.edu"
	user := User{
		ID:           uuid.New(),
		Type:         UserTypeStudent,
		FullName:     "Shahriar Kabir",
		Username:     "shahriar",
		Password:     "hashed_password",
		StudentEmail: &studentEmail,
		Email:        "shahriar@gmail.com",
		Verified:     true,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	data, err := json.Marshal(user)
	if err != nil {
		t.Fatalf("failed to marshal User: %v", err)
	}

	// Verify that password is not present in the JSON string (it has tag `json:"-"`)
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("failed to unmarshal User: %v", err)
	}

	if _, ok := m["password"]; ok {
		t.Errorf("expected 'password' field to be omitted from JSON, but it was present")
	}

	if m["type"] != string(UserTypeStudent) {
		t.Errorf("expected 'type' to be %q, got %q", UserTypeStudent, m["type"])
	}
}

func TestProblemJSON(t *testing.T) {
	note := "Be careful with integer overflow."
	editorial := "Use segment tree."
	checkerID := uuid.New()
	now := time.Now().UTC()

	prob := Problem{
		ID:          uuid.New(),
		Title:       "Sum of Two Numbers",
		Statement:   "Given A and B, find A+B.",
		Note:        &note,
		Editorial:   &editorial,
		MemoryLimit: 256.0,
		TimeLimit:   1.0,
		Tags:        pq.StringArray{"math", "easy"},
		CheckerID:   &checkerID,
		Status:      ProblemStatusPublished,
		CreatedAt:   now,
		UpdatedAt:   now,
		SubmittedAt: &now,
		PublishedAt: &now,
	}

	data, err := json.Marshal(prob)
	if err != nil {
		t.Fatalf("failed to marshal Problem: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("failed to unmarshal Problem: %v", err)
	}

	if m["title"] != "Sum of Two Numbers" {
		t.Errorf("expected title to be 'Sum of Two Numbers', got %v", m["title"])
	}

	tags, ok := m["tags"].([]interface{})
	if !ok {
		t.Fatalf("expected tags to be a slice, got %T", m["tags"])
	}

	if len(tags) != 2 || tags[0] != "math" || tags[1] != "easy" {
		t.Errorf("unexpected tags: %v", tags)
	}
}

func TestSubmissionJSON(t *testing.T) {
	timeSpent := 15
	memUsage := 2048
	sub := Submission{
		ID:                 uuid.New(),
		ProblemID:          uuid.New(),
		SourceCode:         "print(input())",
		Language:           ProgLanguagePython,
		Verdict:            VerdictAC,
		TimeSpent:          &timeSpent,
		AverageMemoryUsage: &memUsage,
		CreatedAt:          time.Now().UTC(),
		AuthorID:           uuid.New(),
	}

	data, err := json.Marshal(sub)
	if err != nil {
		t.Fatalf("failed to marshal Submission: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("failed to unmarshal Submission: %v", err)
	}

	if m["language"] != string(ProgLanguagePython) {
		t.Errorf("expected language to be 'python', got %v", m["language"])
	}

	if m["verdict"] != string(VerdictAC) {
		t.Errorf("expected verdict to be 'AC', got %v", m["verdict"])
	}
}
