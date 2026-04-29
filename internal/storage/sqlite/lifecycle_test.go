package sqlite

import (
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/secret"
	"github.com/rnaudi/go-auth/internal/session"
)

func TestCleanupDeletesOnlyRetainedInactiveRows(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 29, 12, 0, 0, 0, time.UTC)

	createFlow(t, store, auth.Flow{
		ID:                 "flow_consumed_old",
		Provider:           auth.ProviderGitHub,
		StateHash:          secret.Hash("state-consumed-old"),
		CodeVerifierSecret: []byte("encrypted-verifier-test"),
		RedirectTarget:     "/done",
		CreatedAt:          now.Add(-3 * time.Hour),
		ExpiresAt:          now.Add(-2 * time.Hour),
	})
	setFlowConsumedAt(t, store, "flow_consumed_old", now.Add(-2*time.Hour))
	createFlow(t, store, auth.Flow{
		ID:                 "flow_expired_old",
		Provider:           auth.ProviderGitHub,
		StateHash:          secret.Hash("state-expired-old"),
		CodeVerifierSecret: []byte("encrypted-verifier-test"),
		RedirectTarget:     "/done",
		CreatedAt:          now.Add(-3 * time.Hour),
		ExpiresAt:          now.Add(-2 * time.Hour),
	})
	createFlow(t, store, auth.Flow{
		ID:                 "flow_active",
		Provider:           auth.ProviderGitHub,
		StateHash:          secret.Hash("state-active"),
		CodeVerifierSecret: []byte("encrypted-verifier-test"),
		RedirectTarget:     "/done",
		CreatedAt:          now,
		ExpiresAt:          now.Add(10 * time.Minute),
	})

	oldLogin := testLoginSession("old", now.Add(-40*24*time.Hour))
	oldLogin.AccessTokenUntil = now.Add(-31 * 24 * time.Hour)
	oldLogin.RefreshUntil = now.Add(-31 * 24 * time.Hour)
	if _, err := store.CreateLoginSession(t.Context(), oldLogin); err != nil {
		t.Fatalf("old CreateLoginSession() error = %v", err)
	}
	activeLogin := testLoginSession("active", now)
	activeLogin.ProviderUser.ID = "67890"
	if _, err := store.CreateLoginSession(t.Context(), activeLogin); err != nil {
		t.Fatalf("active CreateLoginSession() error = %v", err)
	}

	insertSessionEvent(t, store, "evt_old", oldLogin.SessionID, oldLogin.UserID, now.Add(-91*24*time.Hour))
	insertSessionEvent(t, store, "evt_recent", activeLogin.SessionID, activeLogin.UserID, now.Add(-24*time.Hour))

	got, err := store.Cleanup(t.Context(), DefaultCleanupPolicy(), now)
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	want := CleanupResult{
		OAuthFlowsDeleted:    2,
		AccessTokensDeleted:  1,
		RefreshTokensDeleted: 1,
		TokenSessionsDeleted: 1,
		SessionEventsDeleted: 1,
	}
	if got != want {
		t.Fatalf("Cleanup() = %+v, want %+v", got, want)
	}
	if got, want := tableCount(t, store, "oauth_flows"), 1; got != want {
		t.Fatalf("oauth_flows count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "token_sessions"), 1; got != want {
		t.Fatalf("token_sessions count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "refresh_tokens"), 1; got != want {
		t.Fatalf("refresh_tokens count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "access_tokens"), 1; got != want {
		t.Fatalf("access_tokens count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "session_events"), 1; got != want {
		t.Fatalf("session_events count = %d, want %d", got, want)
	}
}

func TestCleanupRejectsInvalidPolicy(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	_, err := store.Cleanup(t.Context(), CleanupPolicy{}, time.Date(2026, 4, 29, 12, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("Cleanup() error = nil, want non-nil")
	}
	if got, want := err.Error(), "oauth flow retention must be positive"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func createFlow(t *testing.T, store *Store, flow auth.Flow) {
	t.Helper()

	if err := store.CreateOAuthFlow(t.Context(), flow); err != nil {
		t.Fatalf("CreateOAuthFlow(%q) error = %v", flow.ID, err)
	}
}

func setFlowConsumedAt(t *testing.T, store *Store, id string, consumedAt time.Time) {
	t.Helper()

	_, err := store.db.ExecContext(t.Context(), `
UPDATE oauth_flows
SET consumed_at = ?
WHERE id = ?`,
		formatTime(consumedAt),
		id,
	)
	if err != nil {
		t.Fatalf("set flow consumed_at: %v", err)
	}
}

func insertSessionEvent(t *testing.T, store *Store, id, sessionID, userID string, createdAt time.Time) {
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
		1,
		2,
		formatTime(createdAt),
	)
	if err != nil {
		t.Fatalf("insert session event: %v", err)
	}
}
