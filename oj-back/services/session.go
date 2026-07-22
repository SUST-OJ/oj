package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sust-oj/back/database"
	v1_models "sust-oj/back/models/v1"
	"time"

	"github.com/google/uuid"
)

var (
	ErrSessionExpired  = errors.New("session expired")
	ErrSessionNotFound = errors.New("session not found")
)

// hashToken returns the hex-encoded SHA-256 digest of a raw bearer token.
// Only the hash is stored in the database; the raw token is returned to the
// client exactly once and never persisted.
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// generateSecureToken creates a 32-byte cryptographically secure random hex string.
func generateSecureToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CreateSession generates a new session for a user and stores a SHA-256 hash
// of the token in the database. The raw token is returned to the caller once
// and is never stored, so a DB compromise cannot yield usable bearer tokens.
func CreateSession(userID uuid.UUID, userAgent, ip string) (*v1_models.Session, error) {
	token, err := generateSecureToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate secure token: %w", err)
	}
	tokenHash := hashToken(token)

	sessionID := uuid.New()
	createdAt := time.Now().UTC()
	expiresAt := createdAt.Add(7 * 24 * time.Hour) // Sessions valid for 7 days

	var uaPtr, ipPtr *string
	if userAgent != "" {
		uaPtr = &userAgent
	}
	if ip != "" {
		ipPtr = &ip
	}

	db := database.GetDB()
	query := `
		INSERT INTO "sustoj"."Sessions" (id, user_id, token, user_agent, ip_address, expires_at, created_at, last_active_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err = db.Exec(query, sessionID, userID, tokenHash, uaPtr, ipPtr, expiresAt, createdAt, createdAt)
	if err != nil {
		return nil, fmt.Errorf("failed to insert session: %w", err)
	}

	return &v1_models.Session{
		ID:           sessionID,
		UserID:       userID,
		Token:        token, // raw token — returned to client, never stored
		UserAgent:    uaPtr,
		IPAddress:    ipPtr,
		ExpiresAt:    expiresAt,
		CreatedAt:    createdAt,
		LastActiveAt: createdAt,
	}, nil
}

// VerifySession checks if a token is valid. It hashes the raw bearer token
// before querying the database so plaintext tokens are never stored.
func VerifySession(token string) (*v1_models.Session, error) {
	db := database.GetDB()
	var session v1_models.Session
	tokenHash := hashToken(token)

	query := `
		SELECT id, user_id, token, user_agent, ip_address, expires_at, created_at, last_active_at
		FROM "sustoj"."Sessions"
		WHERE token = $1
	`
	err := db.Get(&session, query, tokenHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("failed to query session: %w", err)
	}

	// Check if session is expired
	if time.Now().UTC().After(session.ExpiresAt) {
		// Lazy deletion
		_ = RevokeSession(token)
		return nil, ErrSessionExpired
	}

	// Update last active time (limit database writes to at most once per minute)
	if time.Now().UTC().Sub(session.LastActiveAt) > 1*time.Minute {
		updateQuery := `
			UPDATE "sustoj"."Sessions"
			SET last_active_at = $1
			WHERE token = $2
		`
		_, _ = db.Exec(updateQuery, time.Now().UTC(), tokenHash)
		session.LastActiveAt = time.Now().UTC()
	}

	// Return the session with the raw token so middleware can pass it downstream
	session.Token = token
	return &session, nil
}

// RevokeSession deletes a single session by its token (signout).
func RevokeSession(token string) error {
	db := database.GetDB()
	query := `DELETE FROM "sustoj"."Sessions" WHERE token = $1`
	_, err := db.Exec(query, hashToken(token))
	if err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	return nil
}

// RevokeAllUserSessions deletes all active sessions for a given user (e.g. after password reset).
func RevokeAllUserSessions(userID uuid.UUID) error {
	db := database.GetDB()
	query := `DELETE FROM "sustoj"."Sessions" WHERE user_id = $1`
	_, err := db.Exec(query, userID)
	if err != nil {
		return fmt.Errorf("failed to revoke all user sessions: %w", err)
	}
	return nil
}

// RevokeOtherUserSessions deletes all user sessions except the current active session.
func RevokeOtherUserSessions(userID uuid.UUID, currentToken string) error {
	db := database.GetDB()
	query := `DELETE FROM "sustoj"."Sessions" WHERE user_id = $1 AND token != $2`
	_, err := db.Exec(query, userID, hashToken(currentToken))
	if err != nil {
		return fmt.Errorf("failed to revoke other user sessions: %w", err)
	}
	return nil
}

// GetUserSessions retrieves all active (unexpired) sessions for a given user.
func GetUserSessions(userID uuid.UUID) ([]v1_models.Session, error) {
	db := database.GetDB()
	var sessions []v1_models.Session
	query := `
		SELECT id, user_id, token, user_agent, ip_address, expires_at, created_at, last_active_at
		FROM "sustoj"."Sessions"
		WHERE user_id = $1 AND expires_at > $2
		ORDER BY last_active_at DESC
	`
	err := db.Select(&sessions, query, userID, time.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("failed to query user sessions: %w", err)
	}
	return sessions, nil
}

// RevokeUserSessionByID deletes a single session by its session ID and user ID.
func RevokeUserSessionByID(userID uuid.UUID, sessionID uuid.UUID) error {
	db := database.GetDB()
	query := `DELETE FROM "sustoj"."Sessions" WHERE id = $1 AND user_id = $2`
	_, err := db.Exec(query, sessionID, userID)
	if err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	return nil
}

// StartExpiredSessionCleanupWorker runs a background goroutine that periodically prunes expired sessions.
func StartExpiredSessionCleanupWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				db := database.GetDB()
				if db == nil {
					continue
				}
				query := `DELETE FROM "sustoj"."Sessions" WHERE expires_at < $1`
				result, err := db.Exec(query, time.Now().UTC())
				if err != nil {
					slog.Error("failed to cleanup expired sessions", "error", err)
				} else {
					rowsAffected, _ := result.RowsAffected()
					if rowsAffected > 0 {
						slog.Info("pruned expired sessions from database", "count", rowsAffected)
					}
				}
			case <-ctx.Done():
				slog.Info("session cleanup worker stopping")
				return
			}
		}
	}()
}
