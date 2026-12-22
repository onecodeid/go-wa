package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("record not found")

// User represents an authenticated multi-tenant user account.
type User struct {
	ID                   int64
	GoogleSub            string
	Email                string
	Name                 string
	AvatarURL            string
	GoogleScopes         string
	HasRefreshToken      bool
	GoogleTokenExpiry    *time.Time
	ContactsLastSyncedAt *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// HasContactsScope reports whether the user's granted Google OAuth scopes include Google Contacts access.
func (u User) HasContactsScope() bool {
	return strings.Contains(u.GoogleScopes, "https://www.googleapis.com/auth/contacts")
}

// Initials returns 1-2 uppercase initials for avatar fallbacks.
func (u User) Initials() string {
	source := strings.TrimSpace(u.Name)
	if source == "" {
		source = u.Email
	}
	parts := strings.Fields(source)
	if len(parts) == 0 {
		return "U"
	}
	if len(parts) == 1 {
		r := []rune(parts[0])
		if len(r) >= 2 {
			return strings.ToUpper(string(r[:2]))
		}
		return strings.ToUpper(string(r[:1]))
	}
	return strings.ToUpper(string([]rune(parts[0])[0]) + string([]rune(parts[len(parts)-1])[0]))
}

// UpsertGoogleUserInput carries Google profile data and already-encrypted OAuth tokens.
type UpsertGoogleUserInput struct {
	GoogleSub       string
	Email           string
	Name            string
	AvatarURL       string
	AccessTokenEnc  string
	RefreshTokenEnc string
	TokenExpiry     *time.Time
	Scopes          string
}

// UpsertGoogleUser creates or updates a user by Google subject ID and ensures a whatsapp_sessions row exists.
func (s *Store) UpsertGoogleUser(ctx context.Context, in UpsertGoogleUserInput) (*User, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Preserve an existing refresh token and scopes when Google omits them on repeat sign-ins.
	const upsertSQL = `
INSERT INTO users (
	google_sub, email, name, avatar_url,
	google_access_token_enc, google_refresh_token_enc, google_token_expiry, google_scopes,
	created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(), UTC_TIMESTAMP())
ON DUPLICATE KEY UPDATE
	email = VALUES(email),
	name = VALUES(name),
	avatar_url = VALUES(avatar_url),
	google_access_token_enc = VALUES(google_access_token_enc),
	google_refresh_token_enc = CASE
		WHEN VALUES(google_refresh_token_enc) != '' THEN VALUES(google_refresh_token_enc)
		ELSE google_refresh_token_enc
	END,
	google_token_expiry = VALUES(google_token_expiry),
	google_scopes = CASE
		WHEN VALUES(google_scopes) != '' THEN VALUES(google_scopes)
		ELSE google_scopes
	END,
	updated_at = UTC_TIMESTAMP()`

	var expiry any
	if in.TokenExpiry != nil {
		expiry = in.TokenExpiry.UTC()
	}

	if _, err := tx.ExecContext(
		ctx, upsertSQL,
		in.GoogleSub, in.Email, in.Name, in.AvatarURL,
		in.AccessTokenEnc, in.RefreshTokenEnc, expiry, in.Scopes,
	); err != nil {
		return nil, fmt.Errorf("upsert google user: %w", err)
	}

	user, err := scanUser(tx.QueryRowContext(ctx, selectUserSQL+` WHERE google_sub = ?`, in.GoogleSub))
	if err != nil {
		return nil, fmt.Errorf("reload upserted user: %w", err)
	}

	engineSessionID := fmt.Sprintf("user-%d", user.ID)
	if _, err := tx.ExecContext(ctx, `
INSERT INTO whatsapp_sessions (user_id, engine_session_id, status, last_error, updated_at)
VALUES (?, ?, 'disconnected', '', UTC_TIMESTAMP())
ON DUPLICATE KEY UPDATE user_id = user_id`, user.ID, engineSessionID); err != nil {
		return nil, fmt.Errorf("ensure whatsapp session row: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit upsert google user: %w", err)
	}
	return user, nil
}

// CreateSession stores a hashed session token bound to a user.
func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time, userAgent string) error {
	if len(userAgent) > 255 {
		userAgent = userAgent[:255]
	}
	_, err := s.sql.ExecContext(ctx, `
INSERT INTO sessions (token_hash, user_id, expires_at, user_agent, created_at)
VALUES (?, ?, ?, ?, UTC_TIMESTAMP())`,
		tokenHash, userID, expiresAt.UTC(), userAgent,
	)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// GetUserBySessionHash resolves an active (unexpired) session hash to its owning User.
func (s *Store) GetUserBySessionHash(ctx context.Context, tokenHash string) (*User, error) {
	const q = selectUserSQL + `
INNER JOIN sessions s ON s.user_id = users.id
WHERE s.token_hash = ? AND s.expires_at > UTC_TIMESTAMP()`
	user, err := scanUser(s.sql.QueryRowContext(ctx, q, tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user by session: %w", err)
	}
	return user, nil
}

// DeleteSession removes a single session by its hashed token.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.sql.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// CleanupExpiredSessions deletes expired sessions to keep the table compact.
func (s *Store) CleanupExpiredSessions(ctx context.Context) error {
	_, err := s.sql.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= UTC_TIMESTAMP()`)
	return err
}

const selectUserSQL = `
SELECT
	users.id,
	users.google_sub,
	users.email,
	users.name,
	users.avatar_url,
	users.google_scopes,
	CASE WHEN users.google_refresh_token_enc != '' THEN 1 ELSE 0 END AS has_refresh_token,
	users.google_token_expiry,
	users.contacts_last_synced_at,
	users.created_at,
	users.updated_at
FROM users`

func scanUser(row *sql.Row) (*User, error) {
	var u User
	var hasRefresh int
	var tokenExpiry sql.NullTime
	var syncedAt sql.NullTime
	if err := row.Scan(
		&u.ID, &u.GoogleSub, &u.Email, &u.Name, &u.AvatarURL,
		&u.GoogleScopes, &hasRefresh, &tokenExpiry, &syncedAt,
		&u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return nil, err
	}
	u.HasRefreshToken = hasRefresh == 1
	if tokenExpiry.Valid {
		t := tokenExpiry.Time
		u.GoogleTokenExpiry = &t
	}
	if syncedAt.Valid {
		t := syncedAt.Time
		u.ContactsLastSyncedAt = &t
	}
	return &u, nil
}
