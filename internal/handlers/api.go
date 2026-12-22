package handlers

import (
	"net/http"

	"go-wa/internal/auth"
)

// APIHealth returns public service readiness metadata for uptime checks.
func (h *Handler) APIHealth(w http.ResponseWriter, r *http.Request) {
	dbOK := h.store.Ping(r.Context()) == nil
	status := "ok"
	httpCode := http.StatusOK
	if !dbOK {
		status = "degraded"
		httpCode = http.StatusServiceUnavailable
	}
	writeJSON(w, httpCode, map[string]any{
		"status":                 status,
		"database_ok":            dbOK,
		"google_oauth_ready":     h.google.Configured(),
		"baileys_engine_healthy": h.baileys.CheckHealth(r.Context()).Reachable,
	})
}

// APIMe returns the authenticated user's safe profile metadata (never exposes OAuth tokens).
func (h *Handler) APIMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":                      user.ID,
		"email":                   user.Email,
		"name":                    user.Name,
		"avatar_url":              user.AvatarURL,
		"has_contacts_scope":      user.HasContactsScope(),
		"has_refresh_token":       user.HasRefreshToken,
		"contacts_last_synced_at": user.ContactsLastSyncedAt,
		"created_at":              user.CreatedAt,
	})
}

// APIDashboardSummary returns the multi-user scoped KPI metrics for the authenticated user.
func (h *Handler) APIDashboardSummary(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	summary, err := h.store.GetDashboardSummary(r.Context(), user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load dashboard summary"})
		return
	}
	engine := h.baileys.CheckHealth(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"contacts_count":          summary.ContactsCount,
		"google_contacts_count":   summary.GoogleContactsCount,
		"groups_count":            summary.GroupsCount,
		"scheduled_pending_count": summary.ScheduledPendingCount,
		"broadcasts_total_count":  summary.BroadcastsTotalCount,
		"broadcasts_sent_total":   summary.BroadcastsSentTotal,
		"whatsapp": map[string]any{
			"status":            summary.WhatsApp.Status,
			"phone_number":      summary.WhatsApp.PhoneNumber,
			"display_name":      summary.WhatsApp.DisplayName,
			"engine_session_id": summary.WhatsApp.EngineSessionID,
			"last_connected_at": summary.WhatsApp.LastConnectedAt,
		},
		"baileys_engine": engine,
	})
}
