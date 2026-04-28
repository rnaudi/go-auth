package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
)

// CreateOAuthFlow stores an in-progress OAuth flow.
func (s *Store) CreateOAuthFlow(ctx context.Context, flow auth.OAuthFlow) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO oauth_flows (
	id,
	provider,
	state_hash,
	code_verifier_secret,
	redirect_target,
	created_at,
	expires_at
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		flow.ID,
		flow.Provider,
		flow.StateHash,
		flow.CodeVerifierSecret,
		flow.RedirectTarget,
		formatTime(flow.CreatedAt),
		formatTime(flow.ExpiresAt),
	)
	if err != nil {
		return fmt.Errorf("create oauth flow: %w", err)
	}
	return nil
}

// ConsumeOAuthFlow marks the flow identified by stateHash as used.
func (s *Store) ConsumeOAuthFlow(ctx context.Context, provider string, stateHash []byte, now time.Time) (auth.OAuthFlow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("begin consume oauth flow: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var flow auth.OAuthFlow
	var createdAt, expiresAt string
	var consumedAt sql.NullString
	err = tx.QueryRowContext(ctx, `
SELECT id, provider, state_hash, code_verifier_secret, redirect_target, created_at, expires_at, consumed_at
FROM oauth_flows
WHERE provider = ? AND state_hash = ?`,
		provider,
		stateHash,
	).Scan(
		&flow.ID,
		&flow.Provider,
		&flow.StateHash,
		&flow.CodeVerifierSecret,
		&flow.RedirectTarget,
		&createdAt,
		&expiresAt,
		&consumedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.OAuthFlow{}, auth.ErrOAuthFlowNotFound
	}
	if err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("lookup oauth flow: %w", err)
	}

	flow.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("parse oauth flow created time: %w", err)
	}
	flow.ExpiresAt, err = parseTime(expiresAt)
	if err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("parse oauth flow expiry: %w", err)
	}
	if consumedAt.Valid {
		return auth.OAuthFlow{}, auth.ErrOAuthFlowConsumed
	}
	if !flow.ExpiresAt.After(now) {
		return auth.OAuthFlow{}, auth.ErrOAuthFlowExpired
	}

	res, err := tx.ExecContext(ctx, `
UPDATE oauth_flows
SET consumed_at = ?
WHERE id = ? AND consumed_at IS NULL`,
		formatTime(now),
		flow.ID,
	)
	if err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("consume oauth flow: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("count consumed oauth flow rows: %w", err)
	}
	if affected != 1 {
		return auth.OAuthFlow{}, auth.ErrOAuthFlowConsumed
	}

	if err := tx.Commit(); err != nil {
		return auth.OAuthFlow{}, fmt.Errorf("commit consume oauth flow: %w", err)
	}
	return flow, nil
}

// CreateLoginSession creates or updates local identity and creates token state.
func (s *Store) CreateLoginSession(ctx context.Context, login auth.LoginSession) (auth.LoginSessionResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.LoginSessionResult{}, fmt.Errorf("begin create login session: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	userID, err := upsertGitHubAccount(ctx, tx, login)
	if err != nil {
		return auth.LoginSessionResult{}, err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO token_sessions (
	id,
	user_id,
	current_refresh_token_hash,
	refresh_generation,
	created_at,
	expires_at,
	csrf_token_hash
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		login.SessionID,
		userID,
		login.RefreshTokenHash,
		1,
		formatTime(login.CreatedAt),
		formatTime(login.RefreshUntil),
		login.CSRFTokenHash,
	)
	if err != nil {
		return auth.LoginSessionResult{}, fmt.Errorf("create token session: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO access_tokens (
	id,
	session_id,
	user_id,
	token_hash,
	issued_at,
	expires_at
) VALUES (?, ?, ?, ?, ?, ?)`,
		login.AccessTokenID,
		login.SessionID,
		userID,
		login.AccessTokenHash,
		formatTime(login.CreatedAt),
		formatTime(login.AccessTokenUntil),
	)
	if err != nil {
		return auth.LoginSessionResult{}, fmt.Errorf("create access token: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return auth.LoginSessionResult{}, fmt.Errorf("commit create login session: %w", err)
	}
	return auth.LoginSessionResult{
		UserID:        userID,
		SessionID:     login.SessionID,
		AccessTokenID: login.AccessTokenID,
	}, nil
}

func upsertGitHubAccount(ctx context.Context, tx *sql.Tx, login auth.LoginSession) (string, error) {
	now := formatTime(login.CreatedAt)

	var userID string
	err := tx.QueryRowContext(ctx, `
SELECT user_id
FROM oauth_accounts
WHERE provider = ? AND provider_user_id = ?`,
		"github",
		login.GitHubUser.ID,
	).Scan(&userID)
	if err == nil {
		if err := updateGitHubIdentity(ctx, tx, userID, login, now); err != nil {
			return "", err
		}
		return userID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("lookup github account: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO users (
	id,
	display_name,
	primary_email,
	created_at,
	updated_at
) VALUES (?, ?, ?, ?, ?)`,
		login.UserID,
		login.GitHubUser.Name,
		nullString(login.GitHubUser.Email),
		now,
		now,
	); err != nil {
		return "", fmt.Errorf("create user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO oauth_accounts (
	id,
	user_id,
	provider,
	provider_user_id,
	provider_login,
	provider_email,
	created_at,
	updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		login.AccountID,
		login.UserID,
		"github",
		login.GitHubUser.ID,
		login.GitHubUser.Login,
		nullString(login.GitHubUser.Email),
		now,
		now,
	); err != nil {
		return "", fmt.Errorf("create github account: %w", err)
	}
	return login.UserID, nil
}

func updateGitHubIdentity(ctx context.Context, tx *sql.Tx, userID string, login auth.LoginSession, now string) error {
	if _, err := tx.ExecContext(ctx, `
UPDATE users
SET display_name = ?, primary_email = ?, updated_at = ?
WHERE id = ?`,
		login.GitHubUser.Name,
		nullString(login.GitHubUser.Email),
		now,
		userID,
	); err != nil {
		return fmt.Errorf("update user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE oauth_accounts
SET provider_login = ?, provider_email = ?, updated_at = ?
WHERE provider = ? AND provider_user_id = ?`,
		login.GitHubUser.Login,
		nullString(login.GitHubUser.Email),
		now,
		"github",
		login.GitHubUser.ID,
	); err != nil {
		return fmt.Errorf("update github account: %w", err)
	}
	return nil
}

func nullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}
