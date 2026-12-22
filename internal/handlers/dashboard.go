package handlers

import (
	"log/slog"
	"net/http"

	"go-wa/internal/auth"
	"go-wa/internal/baileys"
	"go-wa/internal/db"
)

type pageData struct {
	Title       string
	ActiveNav   string
	User        *db.User
	Summary     db.DashboardSummary
	Engine      baileys.EngineHealth
	Module      *moduleInfo
	RedirectURL string
	Scopes      []string
	Database    string
}

type moduleInfo struct {
	Name        string
	Badge       string
	Headline    string
	Description string
	ReadyItems  []string
	NextSteps   []string
}

// Root redirects authenticated users to /dashboard and guests to /login.
func (h *Handler) Root(w http.ResponseWriter, r *http.Request) {
	if _, err := h.sessions.Resolve(r); err == nil {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// Dashboard renders the authenticated multi-user dashboard overview.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	summary, err := h.store.GetDashboardSummary(r.Context(), user.ID)
	if err != nil {
		slog.Error("load dashboard summary failed", "user_id", user.ID, "err", err)
		http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
		return
	}

	engineHealth := h.baileys.CheckHealth(r.Context())

	h.render(w, "dashboard", pageData{
		Title:       "Dashboard",
		ActiveNav:   "dashboard",
		User:        user,
		Summary:     summary,
		Engine:      engineHealth,
		RedirectURL: h.google.RedirectURL(),
		Scopes:      h.google.Scopes(),
		Database:    h.cfg.DBDisplayTarget(),
	})
}

// ModulePage returns a handler rendering a clean preview page for an upcoming module.
func (h *Handler) ModulePage(nav string, info moduleInfo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		summary, err := h.store.GetDashboardSummary(r.Context(), user.ID)
		if err != nil {
			slog.Error("load dashboard summary for module failed", "user_id", user.ID, "nav", nav, "err", err)
			http.Error(w, "Failed to load workspace", http.StatusInternalServerError)
			return
		}
		engineHealth := h.baileys.CheckHealth(r.Context())
		infoCopy := info
		h.render(w, "module", pageData{
			Title:       info.Name,
			ActiveNav:   nav,
			User:        user,
			Summary:     summary,
			Engine:      engineHealth,
			Module:      &infoCopy,
			RedirectURL: h.google.RedirectURL(),
			Scopes:      h.google.Scopes(),
			Database:    h.cfg.DBDisplayTarget(),
		})
	}
}
