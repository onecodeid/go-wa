package handlers

// ModuleInfoContacts describes the upcoming Contacts module.
func ModuleInfoContacts() moduleInfo {
	return moduleInfo{
		Name:        "Contacts",
		Badge:       "Schema ready",
		Headline:    "Save and organize WhatsApp contacts per user",
		Description: "Each user has an isolated contact book stored in MariaDB with E.164 phone normalization, groups, notes, and duplicate protection.",
		ReadyItems: []string{
			"contacts table isolated by user_id with UNIQUE(user_id, phone_e164)",
			"contact_groups & contact_group_members tables for broadcast segmentation",
			"google_resource_name & google_etag columns ready for two-way sync",
		},
		NextSteps: []string{
			"Add CRUD endpoints and contact list UI with search and group filters",
			"Normalize phone numbers to E.164 format on create/import",
			"Add CSV import/export for quick onboarding",
		},
	}
}

// ModuleInfoGoogleSync describes the upcoming Google Contacts sync module.
func ModuleInfoGoogleSync() moduleInfo {
	return moduleInfo{
		Name:        "Google Sync",
		Badge:       "OAuth wired",
		Headline:    "Two-way sync with Google Contacts via People API",
		Description: "Google OAuth already requests offline access and stores encrypted refresh tokens so each user can sync their own Google Contacts reliably.",
		ReadyItems: []string{
			"Google OAuth 2.0 flow with CSRF state protection & AES-256-GCM token encryption",
			"Configurable Google Contacts scope (https://www.googleapis.com/auth/contacts)",
			"contacts_sync_token & contacts_last_synced_at columns ready for incremental sync",
		},
		NextSteps: []string{
			"Enable People API in your Google Cloud project",
			"Implement incremental pull/push using People API syncToken",
			"Add manual 'Sync Now' button and conflict resolution log",
		},
	}
}

// ModuleInfoWhatsApp describes the upcoming multi-user Baileys WhatsApp connection module.
func ModuleInfoWhatsApp() moduleInfo {
	return moduleInfo{
		Name:        "WhatsApp Connection",
		Badge:       "Baileys sidecar",
		Headline:    "Connect one WhatsApp number per user via Baileys",
		Description: "The Go backend delegates live WhatsApp Web sessions to a dedicated Node.js Baileys engine sidecar, isolating each user by engine_session_id.",
		ReadyItems: []string{
			"whatsapp_sessions table enforces 1 connected session row per user (user-<id>)",
			"Live health probe client in internal/baileys/client.go",
			"BAILEYS_BASE_URL & BAILEYS_API_KEY configured via .env",
		},
		NextSteps: []string{
			"Scaffold Node.js Baileys service in baileys-engine/ with multi-session auth storage",
			"Add endpoints to start session, stream/poll QR code, and disconnect",
			"Sync connected phone number and display name back to Go via authenticated webhook",
		},
	}
}

// ModuleInfoBroadcasts describes the upcoming Broadcasts module.
func ModuleInfoBroadcasts() moduleInfo {
	return moduleInfo{
		Name:        "Broadcasts",
		Badge:       "Schema ready",
		Headline:    "Send rate-limited WhatsApp broadcasts to saved groups",
		Description: "Track campaign drafts, recipients, delivery progress, and failures per user using each user's own connected Baileys session.",
		ReadyItems: []string{
			"broadcasts & broadcast_recipients tables migrated in MariaDB",
			"Tracks total_recipients, sent_count, failed_count, and per-recipient errors",
			"Supports both immediate queues and future scheduled_at timestamps",
		},
		NextSteps: []string{
			"Build campaign composer (select group/contacts, message template, optional media)",
			"Add background worker queue with randomized delay/throttling per user number",
			"Display live delivery progress bars and retry failed recipients",
		},
	}
}

// ModuleInfoSchedules describes the upcoming Scheduler module.
func ModuleInfoSchedules() moduleInfo {
	return moduleInfo{
		Name:        "Schedules",
		Badge:       "Schema ready",
		Headline:    "Schedule future WhatsApp messages automatically",
		Description: "Queue one-off or broadcast messages at exact timestamps with retry tracking and safe multi-user dispatch.",
		ReadyItems: []string{
			"scheduled_messages table indexed on (status, send_at)",
			"Per-user isolation ensures each message sends via the owner's WhatsApp number",
			"Tracks attempts, last_error, sent_at, and cancellation state",
		},
		NextSteps: []string{
			"Add scheduler CRUD UI with timezone-aware date/time picker",
			"Implement Go ticker worker to claim due rows and call Baileys send endpoint",
			"Add retry backoff when a user's WhatsApp session is temporarily offline",
		},
	}
}

// ModuleInfoSettings describes the Settings & Diagnostics view.
func ModuleInfoSettings() moduleInfo {
	return moduleInfo{
		Name:        "Settings",
		Badge:       "Active",
		Headline:    "Workspace & integration configuration",
		Description: "Inspect your active Google OAuth connection, granted scopes, database path, and Baileys engine connectivity.",
		ReadyItems: []string{
			"Google OAuth 2.0 session & encrypted token storage active",
			"MariaDB (InnoDB, utf8mb4) running with foreign keys enabled",
			"HTTP-only SameSite=Lax sessions hashed with SHA-256",
		},
		NextSteps: []string{
			"Set a permanent 32+ byte SESSION_SECRET in .env before production",
			"Enable HTTPS and COOKIE_SECURE=true when deploying",
			"Configure BAILEYS_API_KEY shared secret between Go and Node.js Baileys engine",
		},
	}
}
