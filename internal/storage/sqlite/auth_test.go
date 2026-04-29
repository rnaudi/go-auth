package sqlite

import (
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/secret"
	"github.com/rnaudi/go-auth/internal/session"
)

func TestConsumeOAuthFlowIsSingleUse(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	flow := testOAuthFlow(now)

	if err := store.CreateOAuthFlow(t.Context(), flow); err != nil {
		t.Fatalf("CreateOAuthFlow() error = %v", err)
	}

	got, err := store.ConsumeOAuthFlow(t.Context(), "github", flow.StateHash, now)
	if err != nil {
		t.Fatalf("first ConsumeOAuthFlow() error = %v", err)
	}
	if got.ID != flow.ID {
		t.Fatalf("consumed flow ID = %q, want %q", got.ID, flow.ID)
	}

	_, err = store.ConsumeOAuthFlow(t.Context(), "github", flow.StateHash, now)
	if !errors.Is(err, auth.ErrFlowConsumed) {
		t.Fatalf("second ConsumeOAuthFlow() error = %v, want %v", err, auth.ErrFlowConsumed)
	}
}

func TestConsumeOAuthFlowRejectsExpiredFlow(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	flow := testOAuthFlow(now)
	flow.ExpiresAt = now.Add(-time.Second)

	if err := store.CreateOAuthFlow(t.Context(), flow); err != nil {
		t.Fatalf("CreateOAuthFlow() error = %v", err)
	}

	_, err := store.ConsumeOAuthFlow(t.Context(), "github", flow.StateHash, now)
	if !errors.Is(err, auth.ErrFlowExpired) {
		t.Fatalf("ConsumeOAuthFlow() error = %v, want %v", err, auth.ErrFlowExpired)
	}
}

func TestCreateLoginSessionUpsertsGitHubAccount(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)

	first := testLoginSession("one", now)
	result, err := store.CreateLoginSession(t.Context(), first)
	if err != nil {
		t.Fatalf("first CreateLoginSession() error = %v", err)
	}
	if result.UserID != first.UserID {
		t.Fatalf("first result UserID = %q, want %q", result.UserID, first.UserID)
	}

	second := testLoginSession("two", now.Add(time.Minute))
	second.ProviderUser.ID = first.ProviderUser.ID
	result, err = store.CreateLoginSession(t.Context(), second)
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

func TestCreateLoginSessionRejectsDisabledUser(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	first := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(t.Context(), first); err != nil {
		t.Fatalf("first CreateLoginSession() error = %v", err)
	}

	if _, err := store.db.ExecContext(t.Context(), `
UPDATE users
SET disabled_at = ?
WHERE id = ?`,
		formatTime(now.Add(time.Minute)),
		first.UserID,
	); err != nil {
		t.Fatalf("disable user: %v", err)
	}

	second := testLoginSession("two", now.Add(2*time.Minute))
	second.ProviderUser.ID = first.ProviderUser.ID
	_, err := store.CreateLoginSession(t.Context(), second)
	if !errors.Is(err, session.ErrUserDisabled) {
		t.Fatalf("second CreateLoginSession() error = %v, want %v", err, session.ErrUserDisabled)
	}

	if got, want := tableCount(t, store, "users"), 1; got != want {
		t.Fatalf("users count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "oauth_accounts"), 1; got != want {
		t.Fatalf("oauth_accounts count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "token_sessions"), 1; got != want {
		t.Fatalf("token_sessions count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "access_tokens"), 1; got != want {
		t.Fatalf("access_tokens count = %d, want %d", got, want)
	}
	if got, want := tableCount(t, store, "refresh_tokens"), 1; got != want {
		t.Fatalf("refresh_tokens count = %d, want %d", got, want)
	}

	var providerLogin, displayName string
	if err := store.db.QueryRowContext(t.Context(), `
SELECT oauth_accounts.provider_login, users.display_name
FROM oauth_accounts
JOIN users ON users.id = oauth_accounts.user_id
WHERE oauth_accounts.provider = ? AND oauth_accounts.provider_user_id = ?`,
		first.ProviderUser.Provider,
		first.ProviderUser.ID,
	).Scan(&providerLogin, &displayName); err != nil {
		t.Fatalf("query linked identity: %v", err)
	}
	if got, want := providerLogin, first.ProviderUser.Login; got != want {
		t.Fatalf("provider_login = %q, want %q", got, want)
	}
	if got, want := displayName, first.ProviderUser.Name; got != want {
		t.Fatalf("display_name = %q, want %q", got, want)
	}
}

func TestRotateRefreshTokenRotatesCurrentToken(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(t.Context(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	rotation := session.RefreshRotation{
		RefreshTokenHash:     login.RefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: secret.Hash("refresh-two"),
		AccessTokenHash:      secret.Hash("access-two"),
		AccessTokenID:        "atk_two",
		Now:                  now.Add(time.Minute),
		AccessTokenUntil:     now.Add(16 * time.Minute),
	}
	result, err := store.RotateRefreshToken(t.Context(), rotation)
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
	if err := store.db.QueryRowContext(t.Context(), `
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
	if err := store.db.QueryRowContext(t.Context(), `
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
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(t.Context(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	firstRotation := session.RefreshRotation{
		RefreshTokenHash:     login.RefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: secret.Hash("refresh-two"),
		AccessTokenHash:      secret.Hash("access-two"),
		AccessTokenID:        "atk_two",
		Now:                  now.Add(time.Minute),
		AccessTokenUntil:     now.Add(16 * time.Minute),
	}
	if _, err := store.RotateRefreshToken(t.Context(), firstRotation); err != nil {
		t.Fatalf("first RotateRefreshToken() error = %v", err)
	}

	replay := session.RefreshRotation{
		RefreshTokenHash:     login.RefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: secret.Hash("refresh-three"),
		AccessTokenHash:      secret.Hash("access-three"),
		AccessTokenID:        "atk_three",
		Now:                  now.Add(2 * time.Minute),
		AccessTokenUntil:     now.Add(17 * time.Minute),
	}
	_, err := store.RotateRefreshToken(t.Context(), replay)
	if !errors.Is(err, session.ErrRefreshTokenReplay) {
		t.Fatalf("replay RotateRefreshToken() error = %v, want %v", err, session.ErrRefreshTokenReplay)
	}

	var revokedAt, reason string
	if err := store.db.QueryRowContext(t.Context(), `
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
	if got, want := reason, session.RevocationReasonRefreshReplay; got != want {
		t.Fatalf("revocation_reason = %q, want %q", got, want)
	}
	var eventType, eventSessionID, eventUserID string
	var eventRefreshGeneration, eventCurrentGeneration int
	if err := store.db.QueryRowContext(t.Context(), `
SELECT type, session_id, user_id, refresh_generation, current_generation
FROM session_events
WHERE session_id = ?`,
		login.SessionID,
	).Scan(&eventType, &eventSessionID, &eventUserID, &eventRefreshGeneration, &eventCurrentGeneration); err != nil {
		t.Fatalf("query session event: %v", err)
	}
	if got, want := eventType, session.EventTypeRefreshTokenReplay; got != want {
		t.Fatalf("session event type = %q, want %q", got, want)
	}
	if got, want := eventSessionID, login.SessionID; got != want {
		t.Fatalf("session event session ID = %q, want %q", got, want)
	}
	if got, want := eventUserID, login.UserID; got != want {
		t.Fatalf("session event user ID = %q, want %q", got, want)
	}
	if got, want := eventRefreshGeneration, 1; got != want {
		t.Fatalf("session event refresh generation = %d, want %d", got, want)
	}
	if got, want := eventCurrentGeneration, 2; got != want {
		t.Fatalf("session event current generation = %d, want %d", got, want)
	}

	current := session.RefreshRotation{
		RefreshTokenHash:     firstRotation.NextRefreshTokenHash,
		CSRFTokenHash:        login.CSRFTokenHash,
		NextRefreshTokenHash: secret.Hash("refresh-four"),
		AccessTokenHash:      secret.Hash("access-four"),
		AccessTokenID:        "atk_four",
		Now:                  now.Add(3 * time.Minute),
		AccessTokenUntil:     now.Add(18 * time.Minute),
	}
	_, err = store.RotateRefreshToken(t.Context(), current)
	if !errors.Is(err, session.ErrRefreshTokenInvalid) {
		t.Fatalf("current RotateRefreshToken() after replay error = %v, want %v", err, session.ErrRefreshTokenInvalid)
	}
}

func TestRotateRefreshTokenConcurrentRequestsHaveOneWinner(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	ctx := t.Context()
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(ctx, login); err != nil {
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
			_, err := store.RotateRefreshToken(ctx, session.RefreshRotation{
				RefreshTokenHash:     login.RefreshTokenHash,
				CSRFTokenHash:        login.CSRFTokenHash,
				NextRefreshTokenHash: secret.Hash("refresh-" + suffix),
				AccessTokenHash:      secret.Hash("access-" + suffix),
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
		case errors.Is(err, session.ErrRefreshTokenReplay):
			replays++
		default:
			t.Fatalf("RotateRefreshToken() error = %v, want nil or %v", err, session.ErrRefreshTokenReplay)
		}
	}
	if got, want := successes, 1; got != want {
		t.Fatalf("successful rotations = %d, want %d", got, want)
	}
	if got, want := replays, 1; got != want {
		t.Fatalf("replayed rotations = %d, want %d", got, want)
	}

	var reason string
	if err := store.db.QueryRowContext(t.Context(), `
SELECT revocation_reason
FROM token_sessions
WHERE id = ?`,
		login.SessionID,
	).Scan(&reason); err != nil {
		t.Fatalf("query revocation reason: %v", err)
	}
	if got, want := reason, session.RevocationReasonRefreshReplay; got != want {
		t.Fatalf("revocation_reason = %q, want %q", got, want)
	}
	if got, want := tableCount(t, store, "session_events"), 1; got != want {
		t.Fatalf("session_events count = %d, want %d", got, want)
	}
}

func TestRevokeRefreshTokenIsIdempotent(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(t.Context(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	revocation := session.RefreshRevocation{
		RefreshTokenHash: login.RefreshTokenHash,
		CSRFTokenHash:    login.CSRFTokenHash,
		Now:              now.Add(time.Minute),
		Reason:           session.RevocationReasonExplicit,
	}
	if err := store.RevokeRefreshToken(t.Context(), revocation); err != nil {
		t.Fatalf("first RevokeRefreshToken() error = %v", err)
	}
	if err := store.RevokeRefreshToken(t.Context(), revocation); err != nil {
		t.Fatalf("second RevokeRefreshToken() error = %v", err)
	}

	var revokedTokens int
	if err := store.db.QueryRowContext(t.Context(), `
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

func TestRevokeUserSessionsRevokesAllUserSessions(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	first := testLoginSession("one", now)
	result, err := store.CreateLoginSession(t.Context(), first)
	if err != nil {
		t.Fatalf("first CreateLoginSession() error = %v", err)
	}

	second := testLoginSession("two", now.Add(time.Minute))
	second.ProviderUser.ID = first.ProviderUser.ID
	if _, err := store.CreateLoginSession(t.Context(), second); err != nil {
		t.Fatalf("second CreateLoginSession() error = %v", err)
	}

	revokedAt := now.Add(2 * time.Minute)
	revocation, err := store.RevokeUserSessions(t.Context(), result.UserID, revokedAt)
	if err != nil {
		t.Fatalf("RevokeUserSessions() error = %v", err)
	}
	if got, want := revocation.TokenSessionsRevoked, int64(2); got != want {
		t.Fatalf("TokenSessionsRevoked = %d, want %d", got, want)
	}
	if got, want := revocation.AccessTokensRevoked, int64(2); got != want {
		t.Fatalf("AccessTokensRevoked = %d, want %d", got, want)
	}

	var revokedSessions int
	if err := store.db.QueryRowContext(t.Context(), `
SELECT count(*)
FROM token_sessions
WHERE user_id = ? AND revoked_at = ? AND revocation_reason = ?`,
		result.UserID,
		formatTime(revokedAt),
		session.RevocationReasonOperator,
	).Scan(&revokedSessions); err != nil {
		t.Fatalf("query revoked token sessions: %v", err)
	}
	if got, want := revokedSessions, 2; got != want {
		t.Fatalf("revoked token sessions = %d, want %d", got, want)
	}

	var revokedAccessTokens int
	if err := store.db.QueryRowContext(t.Context(), `
SELECT count(*)
FROM access_tokens
WHERE user_id = ? AND revoked_at = ?`,
		result.UserID,
		formatTime(revokedAt),
	).Scan(&revokedAccessTokens); err != nil {
		t.Fatalf("query revoked access tokens: %v", err)
	}
	if got, want := revokedAccessTokens, 2; got != want {
		t.Fatalf("revoked access tokens = %d, want %d", got, want)
	}

	validation, err := store.ValidateAccessToken(t.Context(), first.AccessTokenHash, now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("ValidateAccessToken() Active = true, want false")
	}

	_, err = store.RotateRefreshToken(t.Context(), session.RefreshRotation{
		RefreshTokenHash:     second.RefreshTokenHash,
		CSRFTokenHash:        second.CSRFTokenHash,
		NextRefreshTokenHash: secret.Hash("refresh-three"),
		AccessTokenHash:      secret.Hash("access-three"),
		AccessTokenID:        "atk_three",
		Now:                  now.Add(3 * time.Minute),
		AccessTokenUntil:     now.Add(18 * time.Minute),
	})
	if !errors.Is(err, session.ErrRefreshTokenInvalid) {
		t.Fatalf("RotateRefreshToken() after user revocation error = %v, want %v", err, session.ErrRefreshTokenInvalid)
	}
}

func TestRevokeUserSessionsAllowsNoop(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	revocation, err := store.RevokeUserSessions(t.Context(), "usr_missing", now)
	if err != nil {
		t.Fatalf("RevokeUserSessions() error = %v", err)
	}
	if got, want := revocation.TokenSessionsRevoked, int64(0); got != want {
		t.Fatalf("TokenSessionsRevoked = %d, want %d", got, want)
	}
	if got, want := revocation.AccessTokensRevoked, int64(0); got != want {
		t.Fatalf("AccessTokensRevoked = %d, want %d", got, want)
	}
}

func TestDisableUserDisablesUserAndRevokesSessions(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	first := testLoginSession("one", now)
	result, err := store.CreateLoginSession(t.Context(), first)
	if err != nil {
		t.Fatalf("first CreateLoginSession() error = %v", err)
	}

	second := testLoginSession("two", now.Add(time.Minute))
	second.ProviderUser.ID = first.ProviderUser.ID
	if _, err := store.CreateLoginSession(t.Context(), second); err != nil {
		t.Fatalf("second CreateLoginSession() error = %v", err)
	}

	disabledAt := now.Add(2 * time.Minute)
	disablement, err := store.DisableUser(t.Context(), result.UserID, disabledAt)
	if err != nil {
		t.Fatalf("DisableUser() error = %v", err)
	}
	if got, want := disablement.UsersDisabled, int64(1); got != want {
		t.Fatalf("UsersDisabled = %d, want %d", got, want)
	}
	if got, want := disablement.TokenSessionsRevoked, int64(2); got != want {
		t.Fatalf("TokenSessionsRevoked = %d, want %d", got, want)
	}
	if got, want := disablement.AccessTokensRevoked, int64(2); got != want {
		t.Fatalf("AccessTokensRevoked = %d, want %d", got, want)
	}

	var storedDisabledAt string
	if err := store.db.QueryRowContext(t.Context(), `
SELECT disabled_at
FROM users
WHERE id = ?`,
		result.UserID,
	).Scan(&storedDisabledAt); err != nil {
		t.Fatalf("query disabled user: %v", err)
	}
	if got, want := storedDisabledAt, formatTime(disabledAt); got != want {
		t.Fatalf("disabled_at = %q, want %q", got, want)
	}

	var revokedSessions int
	if err := store.db.QueryRowContext(t.Context(), `
SELECT count(*)
FROM token_sessions
WHERE user_id = ? AND revoked_at = ? AND revocation_reason = ?`,
		result.UserID,
		formatTime(disabledAt),
		session.RevocationReasonOperator,
	).Scan(&revokedSessions); err != nil {
		t.Fatalf("query revoked token sessions: %v", err)
	}
	if got, want := revokedSessions, 2; got != want {
		t.Fatalf("revoked token sessions = %d, want %d", got, want)
	}

	third := testLoginSession("three", now.Add(3*time.Minute))
	third.ProviderUser.ID = first.ProviderUser.ID
	_, err = store.CreateLoginSession(t.Context(), third)
	if !errors.Is(err, session.ErrUserDisabled) {
		t.Fatalf("CreateLoginSession() after disable error = %v, want %v", err, session.ErrUserDisabled)
	}

	validation, err := store.ValidateAccessToken(t.Context(), first.AccessTokenHash, now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("ValidateAccessToken() Active = true, want false")
	}

	_, err = store.RotateRefreshToken(t.Context(), session.RefreshRotation{
		RefreshTokenHash:     second.RefreshTokenHash,
		CSRFTokenHash:        second.CSRFTokenHash,
		NextRefreshTokenHash: secret.Hash("refresh-three"),
		AccessTokenHash:      secret.Hash("access-three"),
		AccessTokenID:        "atk_three",
		Now:                  now.Add(3 * time.Minute),
		AccessTokenUntil:     now.Add(18 * time.Minute),
	})
	if !errors.Is(err, session.ErrRefreshTokenInvalid) {
		t.Fatalf("RotateRefreshToken() after disable error = %v, want %v", err, session.ErrRefreshTokenInvalid)
	}

	secondDisablement, err := store.DisableUser(t.Context(), result.UserID, disabledAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("second DisableUser() error = %v", err)
	}
	if got, want := secondDisablement.UsersDisabled, int64(0); got != want {
		t.Fatalf("second UsersDisabled = %d, want %d", got, want)
	}
	if got, want := secondDisablement.TokenSessionsRevoked, int64(0); got != want {
		t.Fatalf("second TokenSessionsRevoked = %d, want %d", got, want)
	}
	if got, want := secondDisablement.AccessTokensRevoked, int64(0); got != want {
		t.Fatalf("second AccessTokensRevoked = %d, want %d", got, want)
	}
}

func TestDisableUserAllowsNoop(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	disablement, err := store.DisableUser(t.Context(), "usr_missing", now)
	if err != nil {
		t.Fatalf("DisableUser() error = %v", err)
	}
	if got, want := disablement.UsersDisabled, int64(0); got != want {
		t.Fatalf("UsersDisabled = %d, want %d", got, want)
	}
	if got, want := disablement.TokenSessionsRevoked, int64(0); got != want {
		t.Fatalf("TokenSessionsRevoked = %d, want %d", got, want)
	}
	if got, want := disablement.AccessTokensRevoked, int64(0); got != want {
		t.Fatalf("AccessTokensRevoked = %d, want %d", got, want)
	}
}

func TestEnableUserEnablesFutureLoginWithoutRevivingSessions(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	first := testLoginSession("one", now)
	result, err := store.CreateLoginSession(t.Context(), first)
	if err != nil {
		t.Fatalf("first CreateLoginSession() error = %v", err)
	}

	if _, err := store.DisableUser(t.Context(), result.UserID, now.Add(time.Minute)); err != nil {
		t.Fatalf("DisableUser() error = %v", err)
	}

	enabledAt := now.Add(2 * time.Minute)
	enablement, err := store.EnableUser(t.Context(), result.UserID, enabledAt)
	if err != nil {
		t.Fatalf("EnableUser() error = %v", err)
	}
	if got, want := enablement.UsersEnabled, int64(1); got != want {
		t.Fatalf("UsersEnabled = %d, want %d", got, want)
	}

	var disabledAt sql.NullString
	var updatedAt string
	if err := store.db.QueryRowContext(t.Context(), `
SELECT disabled_at, updated_at
FROM users
WHERE id = ?`,
		result.UserID,
	).Scan(&disabledAt, &updatedAt); err != nil {
		t.Fatalf("query enabled user: %v", err)
	}
	if disabledAt.Valid {
		t.Fatalf("disabled_at = %q, want null", disabledAt.String)
	}
	if got, want := updatedAt, formatTime(enabledAt); got != want {
		t.Fatalf("updated_at = %q, want %q", got, want)
	}

	var revokedSessions int
	if err := store.db.QueryRowContext(t.Context(), `
SELECT count(*)
FROM token_sessions
WHERE user_id = ? AND revoked_at IS NOT NULL`,
		result.UserID,
	).Scan(&revokedSessions); err != nil {
		t.Fatalf("query revoked token sessions: %v", err)
	}
	if got, want := revokedSessions, 1; got != want {
		t.Fatalf("revoked token sessions = %d, want %d", got, want)
	}

	validation, err := store.ValidateAccessToken(t.Context(), first.AccessTokenHash, now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("old ValidateAccessToken() Active = true, want false")
	}

	second := testLoginSession("two", now.Add(3*time.Minute))
	second.ProviderUser.ID = first.ProviderUser.ID
	secondResult, err := store.CreateLoginSession(t.Context(), second)
	if err != nil {
		t.Fatalf("second CreateLoginSession() error = %v", err)
	}
	if got, want := secondResult.UserID, result.UserID; got != want {
		t.Fatalf("second result UserID = %q, want %q", got, want)
	}

	validation, err = store.ValidateAccessToken(t.Context(), second.AccessTokenHash, now.Add(4*time.Minute))
	if err != nil {
		t.Fatalf("new ValidateAccessToken() error = %v", err)
	}
	if !validation.Active {
		t.Fatal("new ValidateAccessToken() Active = false, want true")
	}

	secondEnablement, err := store.EnableUser(t.Context(), result.UserID, enabledAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("second EnableUser() error = %v", err)
	}
	if got, want := secondEnablement.UsersEnabled, int64(0); got != want {
		t.Fatalf("second UsersEnabled = %d, want %d", got, want)
	}
}

func TestEnableUserAllowsNoop(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	enablement, err := store.EnableUser(t.Context(), "usr_missing", now)
	if err != nil {
		t.Fatalf("EnableUser() error = %v", err)
	}
	if got, want := enablement.UsersEnabled, int64(0); got != want {
		t.Fatalf("UsersEnabled = %d, want %d", got, want)
	}
}

func TestValidateAccessTokenAcceptsActiveToken(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
	login := testLoginSession("one", now)
	if _, err := store.CreateLoginSession(t.Context(), login); err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}

	validatedAt := now.Add(time.Minute)
	got, err := store.ValidateAccessToken(t.Context(), login.AccessTokenHash, validatedAt)
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	want := session.AccessTokenValidation{
		Active:        true,
		UserID:        login.UserID,
		SessionID:     login.SessionID,
		AccessTokenID: login.AccessTokenID,
		ExpiresAt:     login.AccessTokenUntil,
	}
	if got != want {
		t.Fatalf("ValidateAccessToken() = %+v, want %+v", got, want)
	}

	var lastValidatedAt string
	if err := store.db.QueryRowContext(t.Context(), `
SELECT last_validated_at
FROM access_tokens
WHERE id = ?`,
		login.AccessTokenID,
	).Scan(&lastValidatedAt); err != nil {
		t.Fatalf("query last_validated_at: %v", err)
	}
	if got, want := lastValidatedAt, formatTime(validatedAt); got != want {
		t.Fatalf("last_validated_at = %q, want %q", got, want)
	}
}

func TestValidateAccessTokenRejectsInactiveTokenStates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		suffix string
		edit   func(*testing.T, *Store, session.Login, time.Time)
	}{
		{
			name:   "unknown",
			suffix: "unknown",
			edit: func(t *testing.T, _ *Store, login session.Login, _ time.Time) {
				t.Helper()
				login.AccessTokenHash[0] ^= 0xff
			},
		},
		{
			name:   "expired access token",
			suffix: "expired",
			edit: func(t *testing.T, store *Store, login session.Login, now time.Time) {
				t.Helper()
				_, err := store.db.ExecContext(t.Context(), `
UPDATE access_tokens
SET expires_at = ?
WHERE id = ?`,
					formatTime(now.Add(-time.Second)),
					login.AccessTokenID,
				)
				if err != nil {
					t.Fatalf("expire access token: %v", err)
				}
			},
		},
		{
			name:   "revoked session",
			suffix: "revoked",
			edit: func(t *testing.T, store *Store, login session.Login, now time.Time) {
				t.Helper()
				err := store.RevokeRefreshToken(t.Context(), session.RefreshRevocation{
					RefreshTokenHash: login.RefreshTokenHash,
					CSRFTokenHash:    login.CSRFTokenHash,
					Now:              now.Add(time.Minute),
					Reason:           session.RevocationReasonExplicit,
				})
				if err != nil {
					t.Fatalf("RevokeRefreshToken() error = %v", err)
				}
			},
		},
		{
			name:   "revoked access token",
			suffix: "revoked-access",
			edit: func(t *testing.T, store *Store, login session.Login, now time.Time) {
				t.Helper()
				_, err := store.db.ExecContext(t.Context(), `
UPDATE access_tokens
SET revoked_at = ?
WHERE id = ?`,
					formatTime(now.Add(time.Minute)),
					login.AccessTokenID,
				)
				if err != nil {
					t.Fatalf("revoke access token: %v", err)
				}
			},
		},
		{
			name:   "disabled user",
			suffix: "disabled",
			edit: func(t *testing.T, store *Store, login session.Login, now time.Time) {
				t.Helper()
				_, err := store.db.ExecContext(t.Context(), `
UPDATE users
SET disabled_at = ?
WHERE id = ?`,
					formatTime(now.Add(time.Minute)),
					login.UserID,
				)
				if err != nil {
					t.Fatalf("disable user: %v", err)
				}
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := openTestStore(t)
			now := time.Date(2026, 4, 28, 10, 0, 0, 0, time.UTC)
			login := testLoginSession(tc.suffix, now)
			if _, err := store.CreateLoginSession(t.Context(), login); err != nil {
				t.Fatalf("CreateLoginSession() error = %v", err)
			}

			tc.edit(t, store, login, now)
			got, err := store.ValidateAccessToken(t.Context(), login.AccessTokenHash, now.Add(2*time.Minute))
			if err != nil {
				t.Fatalf("ValidateAccessToken() error = %v", err)
			}
			if got.Active {
				t.Fatalf("ValidateAccessToken() Active = true, want false")
			}
		})
	}
}

func testOAuthFlow(now time.Time) auth.Flow {
	return auth.Flow{
		ID:                 "flow_test",
		Provider:           auth.ProviderGitHub,
		StateHash:          secret.Hash("state-test"),
		CodeVerifierSecret: []byte("encrypted-verifier-test"),
		RedirectTarget:     "/done",
		CreatedAt:          now,
		ExpiresAt:          now.Add(10 * time.Minute),
	}
}

func testLoginSession(suffix string, now time.Time) session.Login {
	return session.Login{
		UserID:           "usr_" + suffix,
		AccountID:        "acct_" + suffix,
		SessionID:        "ses_" + suffix,
		AccessTokenID:    "atk_" + suffix,
		ProviderUser:     session.ProviderUser{Provider: auth.ProviderGitHub, ID: "12345", Login: "octo" + suffix, Name: "Octo " + suffix, Email: suffix + "@example.test"},
		RefreshTokenHash: secret.Hash("refresh-" + suffix),
		CSRFTokenHash:    secret.Hash("csrf-" + suffix),
		AccessTokenHash:  secret.Hash("access-" + suffix),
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
		"oauth_flows":    `SELECT count(*) FROM oauth_flows`,
		"token_sessions": `SELECT count(*) FROM token_sessions`,
		"access_tokens":  `SELECT count(*) FROM access_tokens`,
		"refresh_tokens": `SELECT count(*) FROM refresh_tokens`,
		"session_events": `SELECT count(*) FROM session_events`,
	}[table]
	if query == "" {
		t.Fatalf("unsupported table %q", table)
	}

	var count int
	if err := store.db.QueryRowContext(t.Context(), query).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}
