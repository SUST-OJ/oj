package services

import (
	"context"
	"strings"
	"testing"
)

func TestUploadFileLimit(t *testing.T) {
	// Backup the current client state and restore at the end
	oldClient := s3Client
	defer func() { s3Client = oldClient }()

	// Ensure client is nil so we hit the client check if size checks pass
	s3Client = nil

	tests := []struct {
		name      string
		content   string
		maxSize   int64
		expectErr string
	}{
		{
			name:      "Under limit",
			content:   "hello",
			maxSize:   10,
			expectErr: "s3 client is not initialized", // should pass size check and hit the client check
		},
		{
			name:      "Exactly limit",
			content:   "hello",
			maxSize:   5,
			expectErr: "s3 client is not initialized", // should pass size check and hit the client check
		},
		{
			name:      "Over limit by 1 byte",
			content:   "hello!",
			maxSize:   5,
			expectErr: "file size exceeds the maximum allowed limit of 5 bytes",
		},
		{
			name:      "No limit",
			content:   "any large content can go here",
			maxSize:   0,
			expectErr: "s3 client is not initialized",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := UploadFile(context.Background(), "test-key", strings.NewReader(tc.content), "text/plain", tc.maxSize)
			if err == nil {
				t.Fatalf("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tc.expectErr) {
				t.Errorf("expected error containing %q, got %q", tc.expectErr, err.Error())
			}
		})
	}
}
