package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"go-wa/internal/config"
)

const (
	OAuthStateCookieName = "go_wa_oauth_state"
	googleUserInfoURL    = "https://openidconnect.googleapis.com/v1/userinfo"
)

var (
	ErrOAuthNotConfigured = errors.New("google oauth is not configured")
	ErrInvalidOAuthState  = errors.New("invalid or expired oauth state")
)

// GoogleUserInfo contains the verified identity fields returned by Google's OIDC userinfo endpoint.
type GoogleUserInfo struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

// GoogleOAuth manages Google OAuth 2.0 authorization URL generation, CSRF state validation, and code exchange.
type GoogleOAuth struct {
	oauthCfg     *oauth2.Config
	configured   bool
	cookieSecure bool
	httpClient   *http.Client
}

// NewGoogleOAuth builds a GoogleOAuth helper from runtime config.
func NewGoogleOAuth(cfg config.Config) *GoogleOAuth {
	return &GoogleOAuth{
		oauthCfg: &oauth2.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			RedirectURL:  cfg.GoogleRedirectURL,
			Scopes:       cfg.GoogleScopes,
			Endpoint:     google.Endpoint,
		},
		configured:   cfg.GoogleOAuthConfigured(),
		cookieSecure: cfg.CookieSecure,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Configured reports whether Google Client ID and Secret are set.
func (g *GoogleOAuth) Configured() bool {
	return g.configured
}

// RedirectURL returns the configured OAuth callback URL.
func (g *GoogleOAuth) RedirectURL() string {
	return g.oauthCfg.RedirectURL
}

// Scopes returns the configured OAuth scopes.
func (g *GoogleOAuth) Scopes() []string {
	out := make([]string, len(g.oauthCfg.Scopes))
	copy(out, g.oauthCfg.Scopes)
	return out
}

// Begin creates a CSRF state cookie and returns the Google authorization URL to redirect to.
func (g *GoogleOAuth) Begin(w http.ResponseWriter) (string, error) {
	if !g.configured {
		return "", ErrOAuthNotConfigured
	}
	state, err := generateOpaqueToken(32)
	if err != nil {
		return "", fmt.Errorf("generate oauth state: %w", err)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    state,
		Path:     "/auth/google",
		MaxAge:   600,
		Expires:  time.Now().UTC().Add(10 * time.Minute),
		HttpOnly: true,
		Secure:   g.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	// Request offline access + consent so Google issues a refresh token for future Google Contacts sync.
	url := g.oauthCfg.AuthCodeURL(
		state,
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "select_account consent"),
	)
	return url, nil
}

// ClearStateCookie clears the temporary OAuth state cookie.
func (g *GoogleOAuth) ClearStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    "",
		Path:     "/auth/google",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   g.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// Complete validates the CSRF state cookie, exchanges the authorization code for tokens, and fetches Google user info.
func (g *GoogleOAuth) Complete(ctx context.Context, w http.ResponseWriter, r *http.Request) (*oauth2.Token, GoogleUserInfo, string, error) {
	if !g.configured {
		return nil, GoogleUserInfo{}, "", ErrOAuthNotConfigured
	}

	cookie, err := r.Cookie(OAuthStateCookieName)
	g.ClearStateCookie(w)
	if err != nil || cookie.Value == "" {
		return nil, GoogleUserInfo{}, "", ErrInvalidOAuthState
	}
	stateParam := r.URL.Query().Get("state")
	if len(stateParam) != len(cookie.Value) || subtle.ConstantTimeCompare([]byte(stateParam), []byte(cookie.Value)) != 1 {
		return nil, GoogleUserInfo{}, "", ErrInvalidOAuthState
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		return nil, GoogleUserInfo{}, "", fmt.Errorf("missing authorization code")
	}

	ctxWithClient := context.WithValue(ctx, oauth2.HTTPClient, g.httpClient)
	token, err := g.oauthCfg.Exchange(ctxWithClient, code)
	if err != nil {
		return nil, GoogleUserInfo{}, "", fmt.Errorf("exchange authorization code: %w", err)
	}

	info, err := g.fetchUserInfo(ctxWithClient, token)
	if err != nil {
		return nil, GoogleUserInfo{}, "", err
	}

	grantedScopes := strings.Join(g.oauthCfg.Scopes, " ")
	if scopeVal, ok := token.Extra("scope").(string); ok && strings.TrimSpace(scopeVal) != "" {
		grantedScopes = strings.TrimSpace(scopeVal)
	}

	return token, info, grantedScopes, nil
}

func (g *GoogleOAuth) fetchUserInfo(ctx context.Context, token *oauth2.Token) (GoogleUserInfo, error) {
	client := g.oauthCfg.Client(ctx, token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoURL, nil)
	if err != nil {
		return GoogleUserInfo{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return GoogleUserInfo{}, fmt.Errorf("fetch google userinfo: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return GoogleUserInfo{}, fmt.Errorf("google userinfo returned HTTP %d", resp.StatusCode)
	}

	var info GoogleUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return GoogleUserInfo{}, fmt.Errorf("decode google userinfo: %w", err)
	}
	if info.Sub == "" || info.Email == "" {
		return GoogleUserInfo{}, fmt.Errorf("google userinfo missing sub or email")
	}
	if !info.EmailVerified {
		return GoogleUserInfo{}, fmt.Errorf("google email address is not verified")
	}
	return info, nil
}
