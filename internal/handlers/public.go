package handlers

import (
	"errors"
	"log/slog"
	"net/http"

	"go-wa/internal/db"
)

const legalLastUpdated = "December 22, 2026"

type publicPageData struct {
	Title        string
	ActiveNav    string
	User         *db.User
	BaseURL      string
	ContactEmail string
	LastUpdated  string
}

func (h *Handler) buildPublicPageData(r *http.Request, title, activeNav string) publicPageData {
	var user *db.User
	if u, err := h.sessions.Resolve(r); err == nil {
		user = u
	} else if !errors.Is(err, db.ErrNotFound) {
		slog.Warn("resolve session on public page failed", "path", r.URL.Path, "err", err)
	}

	return publicPageData{
		Title:        title,
		ActiveNav:    activeNav,
		User:         user,
		BaseURL:      h.cfg.AppBaseURL,
		ContactEmail: h.cfg.ContactEmail,
		LastUpdated:  legalLastUpdated,
	}
}

// HomePage renders the public default landing page at "/" without requiring login.
func (h *Handler) HomePage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "home", h.buildPublicPageData(r, "Home", "home"))
}

// PrivacyPage renders the public Privacy Policy page at "/privacy".
func (h *Handler) PrivacyPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "privacy", h.buildPublicPageData(r, "Privacy Policy", "privacy"))
}

// TermsPage renders the public Terms of Service page at "/terms".
func (h *Handler) TermsPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "terms", h.buildPublicPageData(r, "Terms of Service", "terms"))
}
