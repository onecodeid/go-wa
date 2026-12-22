package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-wa/internal/auth"
	"go-wa/internal/baileys"
	"go-wa/internal/config"
)

func TestPublicPagesRender(t *testing.T) {
	cfg := config.Config{
		AppBaseURL:   "https://gowa.example.com",
		ContactEmail: "support@example.com",
	}
	sessions := auth.NewSessionManager(nil, cfg.SessionTTL, false)
	google := auth.NewGoogleOAuth(cfg)
	cipher, err := auth.NewTokenCipher("test-key-1234567890")
	if err != nil {
		t.Fatalf("NewTokenCipher: %v", err)
	}
	h, err := New(cfg, nil, sessions, google, cipher, baileys.NewClient("", ""))
	if err != nil {
		t.Fatalf("handlers.New: %v", err)
	}

	tests := []struct {
		name     string
		handler  http.HandlerFunc
		path     string
		contains []string
	}{
		{
			name:    "home",
			handler: h.HomePage,
			path:    "/",
			contains: []string{
				`href="/login"`,
				"Log in",
				`href="/privacy"`,
				`href="/terms"`,
				"Google Contacts",
				"Baileys",
			},
		},
		{
			name:    "privacy",
			handler: h.PrivacyPage,
			path:    "/privacy",
			contains: []string{
				"Privacy Policy",
				"Google API Services User Data Policy",
				"Limited Use",
				"AES-256-GCM",
				"support@example.com",
				"https://gowa.example.com",
			},
		},
		{
			name:    "terms",
			handler: h.TermsPage,
			path:    "/terms",
			contains: []string{
				"Terms of Service",
				"Baileys",
				"Acceptable Use",
				"support@example.com",
				`href="/privacy"`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			tc.handler(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			for _, want := range tc.contains {
				if !strings.Contains(body, want) {
					t.Errorf("response missing %q", want)
				}
			}
		})
	}
}
