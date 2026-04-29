package sqlite

import (
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/session"
)

func TestSessionEventsReturnsNewestBoundedEvents(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 29, 12, 0, 0, 0, time.UTC)
	insertEvent(t, store, "evt_old", "ses_old", "usr_old", int64Value(1), int64Value(2), now.Add(-2*time.Hour))
	insertEvent(t, store, "evt_new_a", "ses_new_a", "usr_new_a", int64Value(1), int64Value(2), now.Add(-time.Hour))
	insertEvent(t, store, "evt_new_b", "ses_new_b", "usr_new_b", int64Value(2), int64Value(3), now.Add(-time.Hour))

	got, err := store.SessionEvents(t.Context(), 2)
	if err != nil {
		t.Fatalf("SessionEvents() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("SessionEvents() length = %d, want 2", len(got))
	}
	if got, want := got[0].ID, "evt_new_b"; got != want {
		t.Fatalf("first event ID = %q, want %q", got, want)
	}
	if got, want := got[1].ID, "evt_new_a"; got != want {
		t.Fatalf("second event ID = %q, want %q", got, want)
	}
	if got, want := got[0].Type, session.EventTypeRefreshTokenReplay; got != want {
		t.Fatalf("event type = %q, want %q", got, want)
	}
	if got[0].RefreshGeneration == nil || *got[0].RefreshGeneration != 2 {
		t.Fatalf("RefreshGeneration = %v, want 2", got[0].RefreshGeneration)
	}
	if got[0].CurrentGeneration == nil || *got[0].CurrentGeneration != 3 {
		t.Fatalf("CurrentGeneration = %v, want 3", got[0].CurrentGeneration)
	}
}

func TestSessionEventsPreservesNullableGenerations(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 29, 12, 0, 0, 0, time.UTC)
	insertEvent(t, store, "evt_null", "ses_null", "usr_null", nil, nil, now)

	got, err := store.SessionEvents(t.Context(), 1)
	if err != nil {
		t.Fatalf("SessionEvents() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("SessionEvents() length = %d, want 1", len(got))
	}
	if got[0].RefreshGeneration != nil {
		t.Fatalf("RefreshGeneration = %v, want nil", got[0].RefreshGeneration)
	}
	if got[0].CurrentGeneration != nil {
		t.Fatalf("CurrentGeneration = %v, want nil", got[0].CurrentGeneration)
	}
}

func TestSessionEventsRejectsInvalidLimit(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	_, err := store.SessionEvents(t.Context(), 0)
	if err == nil {
		t.Fatal("SessionEvents() error = nil, want non-nil")
	}
	if got, want := err.Error(), "session event limit must be between 1 and 1000"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func insertEvent(t *testing.T, store *Store, id, sessionID, userID string, refreshGeneration, currentGeneration *int64, createdAt time.Time) {
	t.Helper()

	_, err := store.db.ExecContext(t.Context(), `
INSERT INTO session_events (
	id,
	type,
	session_id,
	user_id,
	refresh_generation,
	current_generation,
	created_at
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id,
		session.EventTypeRefreshTokenReplay,
		sessionID,
		userID,
		refreshGeneration,
		currentGeneration,
		formatTime(createdAt),
	)
	if err != nil {
		t.Fatalf("insert session event: %v", err)
	}
}

func int64Value(value int64) *int64 {
	return &value
}
