package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go-wa/internal/auth"
	"go-wa/internal/db"
)

type loginViewData struct {
	OAuthConfigured bool
	RedirectURL     string
	Scopes          []string
	ErrorMessage    string
}

// LoginPage renders the Google Sign-In page (or redirects to /dashboard if already authenticated).
func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	if _, err := h.sessions.Resolve(r); err == nil {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}

	errMsg := loginErrorMessage(r.URL.Query().Get("error"))
	h.render(w, "login", loginViewData{
		OAuthConfigured: h.google.Configured(),
		RedirectURL:     h.google.RedirectURL(),
		Scopes:          h.google.Scopes(),
		ErrorMessage:    errMsg,
	})
}

// GoogleLogin starts the Google OAuth 2.0 flow with CSRF state protection.
func (h *Handler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	authURL, err := h.google.Begin(w)
	if err != nil {
		if errors.Is(err, auth.ErrOAuthNotConfigured) {
			http.Redirect(w, r, "/login?error=oauth_unconfigured", http.StatusSeeOther)
			return
		}
		slog.Error("start google oauth failed", "err", err)
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// GoogleCallback verifies the OAuth state, persists the Google user & encrypted tokens, and issues a session cookie.
func (h *Handler) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	if oauthErr := strings.TrimSpace(r.URL.Query().Get("error")); oauthErr != "" {
		h.google.ClearStateCookie(w)
		slog.Warn("google oauth denied or returned error", "oauth_error", oauthErr)
		http.Redirect(w, r, "/login?error=oauth_denied", http.StatusSeeOther)
		return
	}

	token, info, scopes, err := h.google.Complete(r.Context(), w, r)
	if err != nil {
		slog.Warn("google oauth callback failed", "err", err)
		switch {
		case errors.Is(err, auth.ErrOAuthNotConfigured):
			http.Redirect(w, r, "/login?error=oauth_unconfigured", http.StatusSeeOther)
		case errors.Is(err, auth.ErrInvalidOAuthState):
			http.Redirect(w, r, "/login?error=invalid_state", http.StatusSeeOther)
		default:
			http.Redirect(w, r, "/login?error=oauth_failed", http.StatusSeeOther)
		}
		return
	}

	accessEnc, err := h.cipher.Encrypt(token.AccessToken)
	if err != nil {
		slog.Error("encrypt google access token failed", "err", err)
		http.Redirect(w, r, "/login?error=server_error", http.StatusSeeOther)
		return
	}
	refreshEnc, err := h.cipher.Encrypt(token.RefreshToken)
	if err != nil {
		slog.Error("encrypt google refresh token failed", "err", err)
		http.Redirect(w, r, "/login?error=server_error", http.StatusSeeOther)
		return
	}

	var expiry *time.Time
	if !token.Expiry.IsZero() {
		t := token.Expiry.UTC()
		expiry = &t
	}

	user, err := h.store.UpsertGoogleUser(r.Context(), db.UpsertGoogleUserInput{
		GoogleSub:       info.Sub,
		Email:           info.Email,
		Name:            info.Name,
		AvatarURL:       info.Picture,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		TokenExpiry:     expiry,
		Scopes:          scopes,
	})
	if err != nil {
		slog.Error("upsert google user failed", "err", err)
		http.Redirect(w, r, "/login?error=server_error", http.StatusSeeOther)
		return
	}

	if err := h.sessions.Issue(r.Context(), w, r, user.ID); err != nil {
		slog.Error("issue session failed", "user_id", user.ID, "err", err)
		http.Redirect(w, r, "/login?error=server_error", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

// Logout revokes the current session via POST and redirects to /login.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			http.Error(w, "Invalid origin", http.StatusForbidden)
			return
		}
	}
	if err := h.sessions.Destroy(r.Context(), w, r); err != nil {
		slog.Error("destroy session failed", "err", err)
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func loginErrorMessage(code string) string {
	switch code {
	case "oauth_unconfigured":
		return "Google OAuth is not configured yet. Set GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET in your .env file and restart the server."
	case "oauth_denied":
		return "Google sign-in was cancelled or denied."
	case "invalid_state":
		return "Sign-in session expired or failed CSRF verification. Please try again."
	case "oauth_failed":
		return "Unable to complete Google sign-in. Verify your OAuth client credentials and redirect URI."
	case "server_error":
		return "An internal error occurred while signing you in. Check server logs for details."
	default:
		return ""
	}
}
