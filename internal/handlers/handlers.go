package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go-wa/internal/auth"
	"go-wa/internal/baileys"
	"go-wa/internal/config"
	"go-wa/internal/db"
	"go-wa/internal/web"
)

// Handler bundles application dependencies for HTTP route handlers.
type Handler struct {
	cfg      config.Config
	store    *db.Store
	sessions *auth.SessionManager
	google   *auth.GoogleOAuth
	cipher   *auth.TokenCipher
	baileys  *baileys.Client
	pages    map[string]*template.Template
}

// New constructs a Handler and parses all embedded HTML templates once at startup.
func New(
	cfg config.Config,
	store *db.Store,
	sessions *auth.SessionManager,
	google *auth.GoogleOAuth,
	cipher *auth.TokenCipher,
	baileysClient *baileys.Client,
) (*Handler, error) {
	funcs := template.FuncMap{
		"formatTime": func(t *time.Time) string {
			if t == nil || t.IsZero() {
				return "Never"
			}
			return t.Local().Format("02 Jan 2006, 15:04")
		},
		"formatTimeVal": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.Local().Format("02 Jan 2006, 15:04")
		},
		"waStatusLabel": func(status string) string {
			switch status {
			case "connected":
				return "Connected"
			case "qr_pending":
				return "Scan QR"
			case "connecting":
				return "Connecting"
			case "error":
				return "Error"
			default:
				return "Disconnected"
			}
		},
		"waStatusTone": func(status string) string {
			switch status {
			case "connected":
				return "ok"
			case "qr_pending", "connecting":
				return "warn"
			case "error":
				return "bad"
			default:
				return "muted"
			}
		},
		"truncate": func(s string, max int) string {
			r := []rune(s)
			if len(r) <= max {
				return s
			}
			return string(r[:max]) + "…"
		},
		"join": strings.Join,
	}

	pages := make(map[string]*template.Template, 6)

	loginTpl, err := template.New("login.html").Funcs(funcs).ParseFS(web.Assets, "templates/login.html")
	if err != nil {
		return nil, fmt.Errorf("parse login template: %w", err)
	}
	pages["login"] = loginTpl

	for _, name := range []string{"home", "privacy", "terms"} {
		tpl, err := template.New("public_layout.html").Funcs(funcs).ParseFS(
			web.Assets,
			"templates/public_layout.html",
			"templates/"+name+".html",
		)
		if err != nil {
			return nil, fmt.Errorf("parse %s template: %w", name, err)
		}
		pages[name] = tpl
	}

	for _, name := range []string{"dashboard", "module"} {
		tpl, err := template.New("layout.html").Funcs(funcs).ParseFS(
			web.Assets,
			"templates/layout.html",
			"templates/"+name+".html",
		)
		if err != nil {
			return nil, fmt.Errorf("parse %s template: %w", name, err)
		}
		pages[name] = tpl
	}

	return &Handler{
		cfg:      cfg,
		store:    store,
		sessions: sessions,
		google:   google,
		cipher:   cipher,
		baileys:  baileysClient,
		pages:    pages,
	}, nil
}

func (h *Handler) render(w http.ResponseWriter, page string, data any) {
	tpl, ok := h.pages[page]
	if !ok {
		http.Error(w, "Template not found", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	entry := "layout.html"
	switch page {
	case "login":
		entry = "login.html"
	case "home", "privacy", "terms":
		entry = "public_layout.html"
	}
	if err := tpl.ExecuteTemplate(&buf, entry, data); err != nil {
		slog.Error("render template failed", "page", page, "err", err)
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Error("encode json response failed", "err", err)
	}
}

// SecurityHeaders adds sensible baseline security headers to every HTTP response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}
