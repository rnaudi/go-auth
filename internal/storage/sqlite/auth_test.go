package sqlite

import (
	"context"
	"errors"
	"sync"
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

func TestRotateRefreshTokenRotatesCurrentToken(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(context.Background(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	rotation := auth.RefreshRotation{
		RefreshTokenHash:     login.RefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: auth.HashSecret("refresh-two"),
		AccessTokenHash:      auth.HashSecret("access-two"),
		AccessTokenID:        "atk_two",
		Now:                  now.Add(time.Minute),
		AccessTokenUntil:     now.Add(16 * time.Minute),
	}
	result, err := store.RotateRefreshToken(context.Background(), rotation)
	if err != nil {
		t.Fatalf("RotateRefreshToken() error = %v", err)
	}
	if got, want := result.SessionID, login.SessionID; got != want {
		t.Fatalf("result SessionID = %q, want %q", got, want)
	}
	if got, want := result.UserID, login.UserID; got != want {
		t.Fatalf("result UserID = %q, want %q", got, want)
	}

	var generation int
	var currentHash []byte
	if err := store.db.QueryRow(`
SELECT refresh_generation, current_refresh_token_hash
FROM token_sessions
WHERE id = ?`,
		login.SessionID,
	).Scan(&generation, &currentHash); err != nil {
		t.Fatalf("query token session: %v", err)
	}
	if got, want := generation, 2; got != want {
		t.Fatalf("refresh_generation = %d, want %d", got, want)
	}
	if got, want := string(currentHash), string(rotation.NextRefreshTokenHash); got != want {
		t.Fatal("current refresh hash was not rotated")
	}
	if got, want := tableCount(t, store, "refresh_tokens"), 2; got != want {
		t.Fatalf("refresh_tokens count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "access_tokens"), 2; got != want {
		t.Fatalf("access_tokens count = %d, want %d", got, want)
	}

	var usedCount int
	if err := store.db.QueryRow(`
SELECT count(*)
FROM refresh_tokens
WHERE session_id = ? AND generation = 1 AND used_at IS NOT NULL`,
		login.SessionID,
	).Scan(&usedCount); err != nil {
		t.Fatalf("query used refresh token: %v", err)
	}
	if got, want := usedCount, 1; got != want {
		t.Fatalf("used refresh token count = %d, want %d", got, want)
	}
}

func TestRotateRefreshTokenReplayRevokesFamily(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(context.Background(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	firstRotation := auth.RefreshRotation{
		RefreshTokenHash:     login.RefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: auth.HashSecret("refresh-two"),
		AccessTokenHash:      auth.HashSecret("access-two"),
		AccessTokenID:        "atk_two",
		Now:                  now.Add(time.Minute),
		AccessTokenUntil:     now.Add(16 * time.Minute),
	}
	if _, err := store.RotateRefreshToken(context.Background(), firstRotation); err != nil {
		t.Fatalf("first RotateRefreshToken() error = %v", err)
	}

	replay := auth.RefreshRotation{
		RefreshTokenHash:     login.RefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: auth.HashSecret("refresh-three"),
		AccessTokenHash:      auth.HashSecret("access-three"),
		AccessTokenID:        "atk_three",
		Now:                  now.Add(2 * time.Minute),
		AccessTokenUntil:     now.Add(17 * time.Minute),
	}
	_, err := store.RotateRefreshToken(context.Background(), replay)
	if !errors.Is(err, auth.ErrRefreshTokenReplay) {
		t.Fatalf("replay RotateRefreshToken() error = %v, want %v", err, auth.ErrRefreshTokenReplay)
	}

	var revokedAt, reason string
	if err := store.db.QueryRow(`
SELECT revoked_at, revocation_reason
FROM token_sessions
WHERE id = ?`,
		login.SessionID,
	).Scan(&revokedAt, &reason); err != nil {
		t.Fatalf("query revoked token session: %v", err)
	}
	if revokedAt == "" {
		t.Fatal("revoked_at is empty")
	}
	if got, want := reason, auth.RevocationReasonRefreshReplay; got != want {
		t.Fatalf("revocation_reason = %q, want %q", got, want)
	}

	current := auth.RefreshRotation{
		RefreshTokenHash:     firstRotation.NextRefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: auth.HashSecret("refresh-four"),
		AccessTokenHash:      auth.HashSecret("access-four"),
		AccessTokenID:        "atk_four",
		Now:                  now.Add(3 * time.Minute),
		AccessTokenUntil:     now.Add(18 * time.Minute),
	}
	_, err = store.RotateRefreshToken(context.Background(), current)
	if !errors.Is(err, auth.ErrRefreshTokenInvalid) {
		t.Fatalf("current RotateRefreshToken() after replay error = %v, want %v", err, auth.ErrRefreshTokenInvalid)
	}
}

func TestRotateRefreshTokenConcurrentRequestsHaveOneWinner(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(context.Background(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, suffix := range []string{"two", "three"} {
		suffix := suffix
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := store.RotateRefreshToken(context.Background(), auth.RefreshRotation{
				RefreshTokenHash:     login.RefreshTokenHash,
				CSRFTokenHash:        login.CSRFTokenHash,
				NextRefreshTokenHash: auth.HashSecret("refresh-" + suffix),
				AccessTokenHash:      auth.HashSecret("access-" + suffix),
				AccessTokenID:        "atk_" + suffix,
				Now:                  now.Add(time.Minute),
				AccessTokenUntil:     now.Add(16 * time.Minute),
			})
			errs <- err
		}()
	}

	close(start)
	wg.Wait()
	close(errs)

	var successes, replays int
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, auth.ErrRefreshTokenReplay):
			replays++
		default:
			t.Fatalf("RotateRefreshToken() error = %v, want nil or %v", err, auth.ErrRefreshTokenReplay)
		}
	}
	if got, want := successes, 1; got != want {
		t.Fatalf("successful rotations = %d, want %d", got, want)
	}
	if got, want := replays, 1; got != want {
		t.Fatalf("replayed rotations = %d, want %d", got, want)
	}

	var reason string
	if err := store.db.QueryRow(`
SELECT revocation_reason
FROM token_sessions
WHERE id = ?`,
		login.SessionID,
	).Scan(&reason); err != nil {
		t.Fatalf("query revocation reason: %v", err)
	}
	if got, want := reason, auth.RevocationReasonRefreshReplay; got != want {
		t.Fatalf("revocation_reason = %q, want %q", got, want)
	}
}

func TestRevokeRefreshTokenIsIdempotent(t *testing.T) {
	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(context.Background(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	revocation := auth.RefreshRevocation{
		RefreshTokenHash: login.RefreshTokenHash,
		CSRFTokenHash:    login.CSRFTokenHash,
		Now:              now.Add(time.Minute),
		Reason:           auth.RevocationReasonExplicit,
	}
	if err := store.RevokeRefreshToken(context.Background(), revocation); err != nil {
		t.Fatalf("first RevokeRefreshToken() error = %v", err)
	}
	if err := store.RevokeRefreshToken(context.Background(), revocation); err != nil {
		t.Fatalf("second RevokeRefreshToken() error = %v", err)
	}

	var revokedTokens int
	if err := store.db.QueryRow(`
SELECT count(*)
FROM access_tokens
WHERE session_id = ? AND revoked_at IS NOT NULL`,
		login.SessionID,
	).Scan(&revokedTokens); err != nil {
		t.Fatalf("query revoked access tokens: %v", err)
	}
	if got, want := revokedTokens, 1; got != want {
		t.Fatalf("revoked access token count = %d, want %d", got, want)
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
		"access_tokens":  `SELECT count(*) FROM access_tokens`,
		"refresh_tokens": `SELECT count(*) FROM refresh_tokens`,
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
