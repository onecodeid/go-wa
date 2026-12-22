package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go-wa/internal/db"
)

const SessionCookieName = "go_wa_session"

// SessionManager issues and validates DB-backed HTTP-only session cookies.
// Only SHA-256 hashes of session tokens are stored in MariaDB.
type SessionManager struct {
	store  *db.Store
	ttl    time.Duration
	secure bool
}

// NewSessionManager creates a new SessionManager.
func NewSessionManager(store *db.Store, ttl time.Duration, cookieSecure bool) *SessionManager {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return &SessionManager{
		store:  store,
		ttl:    ttl,
		secure: cookieSecure,
	}
}

// Issue creates a DB session for userID and sets the session cookie on w.
func (m *SessionManager) Issue(ctx context.Context, w http.ResponseWriter, r *http.Request, userID int64) error {
	rawToken, err := generateOpaqueToken(32)
	if err != nil {
		return fmt.Errorf("generate session token: %w", err)
	}
	expiresAt := time.Now().UTC().Add(m.ttl)
	if err := m.store.CreateSession(ctx, hashToken(rawToken), userID, expiresAt, r.UserAgent()); err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(m.ttl.Seconds()),
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// Resolve looks up the authenticated user from the request's session cookie.
func (m *SessionManager) Resolve(r *http.Request) (*db.User, error) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, db.ErrNotFound
	}
	user, err := m.store.GetUserBySessionHash(r.Context(), hashToken(cookie.Value))
	if errors.Is(err, db.ErrNotFound) {
		return nil, db.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return user, nil
}

// Destroy revokes the current session in MariaDB and clears the cookie.
func (m *SessionManager) Destroy(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		if err := m.store.DeleteSession(ctx, hashToken(cookie.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func generateOpaqueToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
