package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// WhatsAppSession holds the per-user WhatsApp connection metadata.
type WhatsAppSession struct {
	UserID          int64
	PhoneNumber     string
	DisplayName     string
	Status          string
	EngineSessionID string
	LastConnectedAt *time.Time
	LastError       string
	UpdatedAt       time.Time
}

// BroadcastPreview represents a compact broadcast row for the dashboard.
type BroadcastPreview struct {
	ID              int64
	Title           string
	Status          string
	TotalRecipients int
	SentCount       int
	FailedCount     int
	ScheduledAt     *time.Time
	CreatedAt       time.Time
}

// ScheduledPreview represents an upcoming scheduled message row for the dashboard.
type ScheduledPreview struct {
	ID          int64
	PhoneE164   string
	MessageBody string
	SendAt      time.Time
	Status      string
}

// DashboardSummary aggregates multi-user scoped metrics for the logged-in user.
type DashboardSummary struct {
	ContactsCount         int
	GoogleContactsCount   int
	GroupsCount           int
	ScheduledPendingCount int
	BroadcastsTotalCount  int
	BroadcastsSentTotal   int
	WhatsApp              WhatsAppSession
	RecentBroadcasts      []BroadcastPreview
	UpcomingScheduled     []ScheduledPreview
}

// GetDashboardSummary returns counts and recent items scoped strictly to userID.
func (s *Store) GetDashboardSummary(ctx context.Context, userID int64) (DashboardSummary, error) {
	summary := DashboardSummary{
		WhatsApp: WhatsAppSession{
			UserID:          userID,
			Status:          "disconnected",
			EngineSessionID: fmt.Sprintf("user-%d", userID),
		},
	}

	if err := s.sql.QueryRowContext(ctx, `
SELECT
	COUNT(*),
	COALESCE(SUM(CASE WHEN sync_source = 'google' OR google_resource_name IS NOT NULL THEN 1 ELSE 0 END), 0)
FROM contacts WHERE user_id = ?`, userID).Scan(&summary.ContactsCount, &summary.GoogleContactsCount); err != nil {
		return summary, fmt.Errorf("count contacts: %w", err)
	}

	if err := s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM contact_groups WHERE user_id = ?`, userID).Scan(&summary.GroupsCount); err != nil {
		return summary, fmt.Errorf("count groups: %w", err)
	}

	if err := s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduled_messages WHERE user_id = ? AND status = 'pending'`, userID).Scan(&summary.ScheduledPendingCount); err != nil {
		return summary, fmt.Errorf("count scheduled messages: %w", err)
	}

	if err := s.sql.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(sent_count), 0)
FROM broadcasts WHERE user_id = ?`, userID).Scan(&summary.BroadcastsTotalCount, &summary.BroadcastsSentTotal); err != nil {
		return summary, fmt.Errorf("count broadcasts: %w", err)
	}

	var wa WhatsAppSession
	var lastConnected sql.NullTime
	err := s.sql.QueryRowContext(ctx, `
SELECT user_id, phone_number, display_name, status, engine_session_id, last_connected_at, last_error, updated_at
FROM whatsapp_sessions WHERE user_id = ?`, userID).Scan(
		&wa.UserID, &wa.PhoneNumber, &wa.DisplayName, &wa.Status,
		&wa.EngineSessionID, &lastConnected, &wa.LastError, &wa.UpdatedAt,
	)
	if err == nil {
		if lastConnected.Valid {
			t := lastConnected.Time
			wa.LastConnectedAt = &t
		}
		summary.WhatsApp = wa
	} else if !errors.Is(err, sql.ErrNoRows) {
		return summary, fmt.Errorf("load whatsapp session: %w", err)
	}

	bRows, err := s.sql.QueryContext(ctx, `
SELECT id, title, status, total_recipients, sent_count, failed_count, scheduled_at, created_at
FROM broadcasts
WHERE user_id = ?
ORDER BY created_at DESC
LIMIT 5`, userID)
	if err != nil {
		return summary, fmt.Errorf("list recent broadcasts: %w", err)
	}
	defer bRows.Close()
	for bRows.Next() {
		var item BroadcastPreview
		var sched sql.NullTime
		if err := bRows.Scan(
			&item.ID, &item.Title, &item.Status, &item.TotalRecipients,
			&item.SentCount, &item.FailedCount, &sched, &item.CreatedAt,
		); err != nil {
			return summary, err
		}
		if sched.Valid {
			t := sched.Time
			item.ScheduledAt = &t
		}
		summary.RecentBroadcasts = append(summary.RecentBroadcasts, item)
	}
	if err := bRows.Err(); err != nil {
		return summary, err
	}

	sRows, err := s.sql.QueryContext(ctx, `
SELECT id, phone_e164, message_body, send_at, status
FROM scheduled_messages
WHERE user_id = ? AND status IN ('pending', 'processing')
ORDER BY send_at ASC
LIMIT 5`, userID)
	if err != nil {
		return summary, fmt.Errorf("list upcoming scheduled messages: %w", err)
	}
	defer sRows.Close()
	for sRows.Next() {
		var item ScheduledPreview
		if err := sRows.Scan(&item.ID, &item.PhoneE164, &item.MessageBody, &item.SendAt, &item.Status); err != nil {
			return summary, err
		}
		summary.UpcomingScheduled = append(summary.UpcomingScheduled, item)
	}
	if err := sRows.Err(); err != nil {
		return summary, err
	}

	return summary, nil
}
