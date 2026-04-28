package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
)

func TestConsumeOAuthFlowIsSingleUse(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	flow := testOAuthFlow(now)

	if err := store.CreateOAuthFlow(context.Background(), flow); err != nil {
		t.Fatalf("CreateOAuthFlow() error = %v", err)
	}

	got, err := store.ConsumeOAuthFlow(context.Background(), "github", flow.StateHash, now)
	if err != nil {
		t.Fatalf("first ConsumeOAuthFlow() error = %v", err)
	}
	if got.ID != flow.ID {
		t.Fatalf("consumed flow ID = %q, want %q", got.ID, flow.ID)
	}

	_, err = store.ConsumeOAuthFlow(context.Background(), "github", flow.StateHash, now)
	if !errors.Is(err, auth.ErrOAuthFlowConsumed) {
		t.Fatalf("second ConsumeOAuthFlow() error = %v, want %v", err, auth.ErrOAuthFlowConsumed)
	}
}

func TestConsumeOAuthFlowRejectsExpiredFlow(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	flow := testOAuthFlow(now)
	flow.ExpiresAt = now.Add(-time.Second)

	if err := store.CreateOAuthFlow(context.Background(), flow); err != nil {
		t.Fatalf("CreateOAuthFlow() error = %v", err)
	}

	_, err := store.ConsumeOAuthFlow(context.Background(), "github", flow.StateHash, now)
	if !errors.Is(err, auth.ErrOAuthFlowExpired) {
		t.Fatalf("ConsumeOAuthFlow() error = %v, want %v", err, auth.ErrOAuthFlowExpired)
	}
}

func TestCreateLoginSessionUpsertsGitHubAccount(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)

	first := testLoginSession("one", now)
	result, err := store.CreateLoginSession(context.Background(), first)
	if err != nil {
		t.Fatalf("first CreateLoginSession() error = %v", err)
	}
	if result.UserID != first.UserID {
		t.Fatalf("first result UserID = %q, want %q", result.UserID, first.UserID)
	}

	second := testLoginSession("two", now.Add(time.Minute))
	second.GitHubUser.ID = first.GitHubUser.ID
	result, err = store.CreateLoginSession(context.Background(), second)
	if err != nil {
		t.Fatalf("second CreateLoginSession() error = %v", err)
	}
	if result.UserID != first.UserID {
		t.Fatalf("second result UserID = %q, want existing %q", result.UserID, first.UserID)
	}

	if got, want := tableCount(t, store, "users"), 1; got != want {
		t.Fatalf("users count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "oauth_accounts"), 1; got != want {
		t.Fatalf("oauth_accounts count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "token_sessions"), 2; got != want {
		t.Fatalf("token_sessions count = %d, want %d", got, want)
	}
}

func testOAuthFlow(now time.Time) auth.OAuthFlow {
	return auth.OAuthFlow{
		ID:                 "flow_test",
		Provider:           "github",
		StateHash:          auth.HashSecret("state-test"),
		CodeVerifierSecret: []byte("encrypted-verifier-test"),
		RedirectTarget:     "/done",
		CreatedAt:          now,
		ExpiresAt:          now.Add(10 * time.Minute),
	}
}

func testLoginSession(suffix string, now time.Time) auth.LoginSession {
	return auth.LoginSession{
		UserID:           "usr_" + suffix,
		AccountID:        "acct_" + suffix,
		SessionID:        "ses_" + suffix,
		AccessTokenID:    "atk_" + suffix,
		GitHubUser:       auth.GitHubUser{ID: "12345", Login: "octo" + suffix, Name: "Octo " + suffix, Email: suffix + "@example.test"},
		RefreshTokenHash: auth.HashSecret("refresh-" + suffix),
		CSRFTokenHash:    auth.HashSecret("csrf-" + suffix),
		AccessTokenHash:  auth.HashSecret("access-" + suffix),
		CreatedAt:        now,
		AccessTokenUntil: now.Add(15 * time.Minute),
		RefreshUntil:     now.Add(30 * 24 * time.Hour),
	}
}

func tableCount(t *testing.T, store *Store, table string) int {
	t.Helper()

	query := map[string]string{
		"users":          `SELECT count(*) FROM users`,
		"oauth_accounts": `SELECT count(*) FROM oauth_accounts`,
		"token_sessions": `SELECT count(*) FROM token_sessions`,
	}[table]
	if query == "" {
		t.Fatalf("unsupported table %q", table)
	}

	var count int
	if err := store.db.QueryRow(query).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}
