package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const (
	defaultOAuthFlowRetention    = time.Hour
	defaultAccessTokenRetention  = 24 * time.Hour
	defaultTokenSessionRetention = 30 * 24 * time.Hour
	defaultSessionEventRetention = 90 * 24 * time.Hour
)

// CleanupPolicy defines how long inactive auth rows are retained.
type CleanupPolicy struct {
	OAuthFlowRetention    time.Duration
	AccessTokenRetention  time.Duration
	TokenSessionRetention time.Duration
	SessionEventRetention time.Duration
}

// CleanupResult reports how many rows cleanup removed.
type CleanupResult struct {
	OAuthFlowsDeleted    int64
	AccessTokensDeleted  int64
	RefreshTokensDeleted int64
	TokenSessionsDeleted int64
	SessionEventsDeleted int64
}

type rowCounts struct {
	oauthFlows    int64
	accessTokens  int64
	refreshTokens int64
	tokenSessions int64
	sessionEvents int64
}

// DefaultCleanupPolicy returns the MVP retention windows.
func DefaultCleanupPolicy() CleanupPolicy {
	return CleanupPolicy{
		OAuthFlowRetention:    defaultOAuthFlowRetention,
		AccessTokenRetention:  defaultAccessTokenRetention,
		TokenSessionRetention: defaultTokenSessionRetention,
		SessionEventRetention: defaultSessionEventRetention,
	}
}

// Cleanup deletes inactive auth state older than the policy retention windows.
func (s *Store) Cleanup(ctx context.Context, policy CleanupPolicy, now time.Time) (CleanupResult, error) {
	if err := validateCleanupPolicy(policy); err != nil {
		return CleanupResult{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("begin cleanup: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	before, err := cleanupCounts(ctx, tx)
	if err != nil {
		return CleanupResult{}, err
	}

	if _, err := tx.ExecContext(ctx, `
DELETE FROM oauth_flows
WHERE (consumed_at IS NOT NULL AND consumed_at < ?)
	OR (consumed_at IS NULL AND expires_at < ?)`,
		formatTime(now.Add(-policy.OAuthFlowRetention)),
		formatTime(now.Add(-policy.OAuthFlowRetention)),
	); err != nil {
		return CleanupResult{}, fmt.Errorf("delete oauth flows during cleanup: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
DELETE FROM access_tokens
WHERE expires_at < ?
	OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		formatTime(now.Add(-policy.AccessTokenRetention)),
		formatTime(now.Add(-policy.AccessTokenRetention)),
	); err != nil {
		return CleanupResult{}, fmt.Errorf("delete access tokens during cleanup: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
DELETE FROM token_sessions
WHERE expires_at < ?
	OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		formatTime(now.Add(-policy.TokenSessionRetention)),
		formatTime(now.Add(-policy.TokenSessionRetention)),
	); err != nil {
		return CleanupResult{}, fmt.Errorf("delete token sessions during cleanup: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
DELETE FROM session_events
WHERE created_at < ?`,
		formatTime(now.Add(-policy.SessionEventRetention)),
	); err != nil {
		return CleanupResult{}, fmt.Errorf("delete session events during cleanup: %w", err)
	}

	after, err := cleanupCounts(ctx, tx)
	if err != nil {
		return CleanupResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return CleanupResult{}, fmt.Errorf("commit cleanup: %w", err)
	}
	return cleanupDiff(before, after), nil
}

func validateCleanupPolicy(policy CleanupPolicy) error {
	if policy.OAuthFlowRetention <= 0 {
		return fmt.Errorf("oauth flow retention must be positive")
	}
	if policy.AccessTokenRetention <= 0 {
		return fmt.Errorf("access token retention must be positive")
	}
	if policy.TokenSessionRetention <= 0 {
		return fmt.Errorf("token session retention must be positive")
	}
	if policy.SessionEventRetention <= 0 {
		return fmt.Errorf("session event retention must be positive")
	}
	return nil
}

func cleanupCounts(ctx context.Context, tx *sql.Tx) (rowCounts, error) {
	var counts rowCounts
	var err error
	if counts.oauthFlows, err = countRows(ctx, tx, "oauth flows", `SELECT count(*) FROM oauth_flows`); err != nil {
		return rowCounts{}, err
	}
	if counts.accessTokens, err = countRows(ctx, tx, "access tokens", `SELECT count(*) FROM access_tokens`); err != nil {
		return rowCounts{}, err
	}
	if counts.refreshTokens, err = countRows(ctx, tx, "refresh tokens", `SELECT count(*) FROM refresh_tokens`); err != nil {
		return rowCounts{}, err
	}
	if counts.tokenSessions, err = countRows(ctx, tx, "token sessions", `SELECT count(*) FROM token_sessions`); err != nil {
		return rowCounts{}, err
	}
	if counts.sessionEvents, err = countRows(ctx, tx, "session events", `SELECT count(*) FROM session_events`); err != nil {
		return rowCounts{}, err
	}
	return counts, nil
}

func countRows(ctx context.Context, tx *sql.Tx, name, query string) (int64, error) {
	var count int64
	if err := tx.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("count %s during cleanup: %w", name, err)
	}
	return count, nil
}

func cleanupDiff(before, after rowCounts) CleanupResult {
	return CleanupResult{
		OAuthFlowsDeleted:    before.oauthFlows - after.oauthFlows,
		AccessTokensDeleted:  before.accessTokens - after.accessTokens,
		RefreshTokensDeleted: before.refreshTokens - after.refreshTokens,
		TokenSessionsDeleted: before.tokenSessions - after.tokenSessions,
		SessionEventsDeleted: before.sessionEvents - after.sessionEvents,
	}
}
