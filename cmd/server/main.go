package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-wa/internal/auth"
	"go-wa/internal/baileys"
	"go-wa/internal/config"
	"go-wa/internal/db"
	"go-wa/internal/handlers"
	"go-wa/internal/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load(".env")
	if err != nil {
		slog.Error("load config failed", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	store, err := db.Open(ctx, cfg.MySQLDSN())
	if err != nil {
		slog.Error("open database failed", "target", cfg.DBDisplayTarget(), "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := store.Close(); err != nil {
			slog.Error("close database failed", "err", err)
		}
	}()

	if err := store.CleanupExpiredSessions(ctx); err != nil {
		slog.Warn("cleanup expired sessions failed", "err", err)
	}

	cipher, err := auth.NewTokenCipher(cfg.TokenEncryptionKey)
	if err != nil {
		slog.Error("init token cipher failed", "err", err)
		os.Exit(1)
	}

	sessions := auth.NewSessionManager(store, cfg.SessionTTL, cfg.CookieSecure)
	googleOAuth := auth.NewGoogleOAuth(cfg)
	baileysClient := baileys.NewClient(cfg.BaileysBaseURL, cfg.BaileysAPIKey)

	h, err := handlers.New(cfg, store, sessions, googleOAuth, cipher, baileysClient)
	if err != nil {
		slog.Error("init handlers failed", "err", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()

	// Static assets embedded in the binary
	staticFS := http.FileServer(http.FS(web.Assets))
	mux.Handle("GET /static/", staticFS)

	// Public pages & OAuth routes
	mux.HandleFunc("GET /{$}", h.HomePage)
	mux.HandleFunc("GET /privacy", h.PrivacyPage)
	mux.HandleFunc("GET /privacy-policy", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/privacy", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /terms", h.TermsPage)
	mux.HandleFunc("GET /terms-of-service", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/terms", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /login", h.LoginPage)
	mux.HandleFunc("GET /auth/google/login", h.GoogleLogin)
	mux.HandleFunc("GET /auth/google/callback", h.GoogleCallback)
	mux.HandleFunc("POST /logout", h.Logout)
	mux.HandleFunc("GET /api/health", h.APIHealth)

	// Authenticated HTML pages
	protect := func(fn http.HandlerFunc) http.Handler {
		return auth.RequireAuth(sessions, fn)
	}
	mux.Handle("GET /dashboard", protect(h.Dashboard))

	// Ready-to-implement multi-user module pages (schema already migrated in MariaDB)
	mux.Handle("GET /contacts", protect(h.ModulePage("contacts", handlers.ModuleInfoContacts())))
	mux.Handle("GET /google-sync", protect(h.ModulePage("google-sync", handlers.ModuleInfoGoogleSync())))
	mux.Handle("GET /whatsapp", protect(h.ModulePage("whatsapp", handlers.ModuleInfoWhatsApp())))
	mux.Handle("GET /broadcasts", protect(h.ModulePage("broadcasts", handlers.ModuleInfoBroadcasts())))
	mux.Handle("GET /schedules", protect(h.ModulePage("schedules", handlers.ModuleInfoSchedules())))
	mux.Handle("GET /settings", protect(h.ModulePage("settings", handlers.ModuleInfoSettings())))

	// Authenticated JSON APIs
	protectAPI := func(fn http.HandlerFunc) http.Handler {
		return auth.RequireAuthAPI(sessions, fn)
	}
	mux.Handle("GET /api/me", protectAPI(h.APIMe))
	mux.Handle("GET /api/dashboard/summary", protectAPI(h.APIDashboardSummary))

	server := &http.Server{
		Addr:              cfg.AppAddr,
		Handler:           handlers.SecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if !cfg.GoogleOAuthConfigured() {
		slog.Warn("Google OAuth credentials are missing; copy .env.example to .env and configure GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET")
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("GoWA server listening", "url", cfg.AppBaseURL, "addr", cfg.AppAddr, "db", cfg.DBDisplayTarget())
		errCh <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server exited with error", "err", err)
			os.Exit(1)
		}
	case sig := <-stop:
		slog.Info("shutting down gracefully", "signal", sig.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("graceful shutdown failed", "err", err)
		}
	}
}
