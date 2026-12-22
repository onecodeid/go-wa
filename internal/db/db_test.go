package db

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestEmbeddedSchemaSplitsCleanly(t *testing.T) {
	stmts := splitSQLStatements(schemaSQL)
	expectedTables := []string{
		"users",
		"sessions",
		"contacts",
		"contact_groups",
		"contact_group_members",
		"whatsapp_sessions",
		"broadcasts",
		"broadcast_recipients",
		"scheduled_messages",
	}
	if len(stmts) != len(expectedTables) {
		t.Fatalf("expected %d DDL statements, got %d", len(expectedTables), len(stmts))
	}
	for i, tbl := range expectedTables {
		if !strings.HasPrefix(stmts[i], "CREATE TABLE IF NOT EXISTS "+tbl+" (") {
			t.Fatalf("statement %d does not create %s: %.80s", i, tbl, stmts[i])
		}
		if !strings.Contains(stmts[i], "ENGINE=InnoDB") || !strings.Contains(stmts[i], "utf8mb4_unicode_ci") {
			t.Fatalf("statement %d missing InnoDB/utf8mb4 collation", i)
		}
	}
}

func TestStoreMultiUserIsolationAndSessions(t *testing.T) {
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set TEST_DB_DSN to run MariaDB integration test")
	}

	ctx := context.Background()
	store, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("Open mariadb: %v", err)
	}
	defer store.Close()

	suffix := time.Now().UTC().Format("20060102150405.000000000")
	sub1 := "test-sub-1-" + suffix
	sub2 := "test-sub-2-" + suffix
	email1 := "alice-" + suffix + "@example.com"
	email2 := "bob-" + suffix + "@example.com"
	tokenHash := "test-hash-" + suffix
	if len(tokenHash) > 64 {
		tokenHash = tokenHash[:64]
	}

	expiry := time.Now().UTC().Add(time.Hour)
	u1, err := store.UpsertGoogleUser(ctx, UpsertGoogleUserInput{
		GoogleSub:       sub1,
		Email:           email1,
		Name:            "Alice Smith",
		AvatarURL:       "https://example.com/a.png",
		AccessTokenEnc:  "enc-a1",
		RefreshTokenEnc: "enc-r1",
		TokenExpiry:     &expiry,
		Scopes:          "openid email profile https://www.googleapis.com/auth/contacts",
	})
	if err != nil {
		t.Fatalf("UpsertGoogleUser u1: %v", err)
	}
	defer func() {
		_, _ = store.sql.ExecContext(ctx, `DELETE FROM users WHERE google_sub IN (?, ?)`, sub1, sub2)
	}()

	if !u1.HasRefreshToken || !u1.HasContactsScope() {
		t.Fatalf("expected refresh token and contacts scope on u1")
	}

	// Repeat login without refresh token must preserve existing refresh token and scopes.
	u1Repeat, err := store.UpsertGoogleUser(ctx, UpsertGoogleUserInput{
		GoogleSub:       sub1,
		Email:           email1,
		Name:            "Alice S.",
		AvatarURL:       "https://example.com/a2.png",
		AccessTokenEnc:  "enc-a2",
		RefreshTokenEnc: "",
		TokenExpiry:     &expiry,
		Scopes:          "",
	})
	if err != nil {
		t.Fatalf("UpsertGoogleUser u1 repeat: %v", err)
	}
	if !u1Repeat.HasRefreshToken || !u1Repeat.HasContactsScope() {
		t.Fatalf("expected refresh token and scopes preserved on repeat login")
	}

	// Create session and resolve it.
	if err := store.CreateSession(ctx, tokenHash, u1.ID, time.Now().UTC().Add(time.Hour), "test-agent"); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	resolved, err := store.GetUserBySessionHash(ctx, tokenHash)
	if err != nil {
		t.Fatalf("GetUserBySessionHash: %v", err)
	}
	if resolved.ID != u1.ID || resolved.Email != email1 {
		t.Fatalf("unexpected resolved user: %+v", resolved)
	}

	summary, err := store.GetDashboardSummary(ctx, u1.ID)
	if err != nil {
		t.Fatalf("GetDashboardSummary: %v", err)
	}
	if summary.WhatsApp.Status != "disconnected" || summary.WhatsApp.EngineSessionID == "" {
		t.Fatalf("unexpected whatsapp session: %+v", summary.WhatsApp)
	}

	u2, err := store.UpsertGoogleUser(ctx, UpsertGoogleUserInput{
		GoogleSub: sub2,
		Email:     email2,
		Name:      "Bob Jones",
	})
	if err != nil {
		t.Fatalf("UpsertGoogleUser u2: %v", err)
	}
	s2, err := store.GetDashboardSummary(ctx, u2.ID)
	if err != nil {
		t.Fatalf("GetDashboardSummary u2: %v", err)
	}
	if s2.WhatsApp.EngineSessionID == summary.WhatsApp.EngineSessionID {
		t.Fatalf("expected distinct WhatsApp engine session IDs per user")
	}

	if err := store.DeleteSession(ctx, tokenHash); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := store.GetUserBySessionHash(ctx, tokenHash); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
