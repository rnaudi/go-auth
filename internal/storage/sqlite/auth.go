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
INSERT INTO refresh_tokens (
	session_id,
	generation,
	token_hash,
	issued_at,
	expires_at
) VALUES (?, ?, ?, ?, ?)`,
		login.SessionID,
		1,
		login.RefreshTokenHash,
		formatTime(login.CreatedAt),
		formatTime(login.RefreshUntil),
	)
	if err != nil {
		return auth.LoginSessionResult{}, fmt.Errorf("create refresh token: %w", err)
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

// RotateRefreshToken consumes the current refresh token and stores the next one.
func (s *Store) RotateRefreshToken(ctx context.Context, rotation auth.RefreshRotation) (auth.RefreshRotationResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("begin rotate refresh token: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	session, err := lookupCurrentRefreshSession(ctx, tx, rotation.RefreshTokenHash, rotation.CSRFTokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		if err := revokeKnownRefreshToken(ctx, tx, rotation.RefreshTokenHash, rotation.CSRFTokenHash, rotation.Now, auth.RevocationReasonRefreshReplay); err != nil {
			if errors.Is(err, auth.ErrRefreshTokenInvalid) {
				return auth.RefreshRotationResult{}, auth.ErrRefreshTokenInvalid
			}
			return auth.RefreshRotationResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return auth.RefreshRotationResult{}, fmt.Errorf("commit refresh token replay revocation: %w", err)
		}
		return auth.RefreshRotationResult{}, auth.ErrRefreshTokenReplay
	}
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("lookup current refresh token: %w", err)
	}
	if session.revokedAt.Valid || session.disabledAt.Valid || !session.expiresAt.After(rotation.Now) {
		return auth.RefreshRotationResult{}, auth.ErrRefreshTokenInvalid
	}

	accessUntil := rotation.AccessTokenUntil
	if session.expiresAt.Before(accessUntil) {
		accessUntil = session.expiresAt
	}
	if !accessUntil.After(rotation.Now) {
		return auth.RefreshRotationResult{}, auth.ErrRefreshTokenInvalid
	}

	res, err := tx.ExecContext(ctx, `
UPDATE token_sessions
SET current_refresh_token_hash = ?,
	refresh_generation = refresh_generation + 1,
	last_used_at = ?,
	rotated_at = ?
WHERE id = ?
	AND current_refresh_token_hash = ?
	AND csrf_token_hash = ?
	AND revoked_at IS NULL`,
		rotation.NextRefreshTokenHash,
		formatTime(rotation.Now),
		formatTime(rotation.Now),
		session.id,
		rotation.RefreshTokenHash,
		rotation.CSRFTokenHash,
	)
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("rotate refresh token: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("count rotated refresh token rows: %w", err)
	}
	if affected != 1 {
		if err := revokeSession(ctx, tx, session.id, rotation.Now, auth.RevocationReasonRefreshReplay); err != nil {
			return auth.RefreshRotationResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return auth.RefreshRotationResult{}, fmt.Errorf("commit refresh token race revocation: %w", err)
		}
		return auth.RefreshRotationResult{}, auth.ErrRefreshTokenReplay
	}

	_, err = tx.ExecContext(ctx, `
UPDATE refresh_tokens
SET used_at = ?
WHERE session_id = ? AND generation = ? AND used_at IS NULL`,
		formatTime(rotation.Now),
		session.id,
		session.generation,
	)
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("mark refresh token used: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO refresh_tokens (
	session_id,
	generation,
	token_hash,
	issued_at,
	expires_at
) VALUES (?, ?, ?, ?, ?)`,
		session.id,
		session.generation+1,
		rotation.NextRefreshTokenHash,
		formatTime(rotation.Now),
		formatTime(session.expiresAt),
	)
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("create rotated refresh token: %w", err)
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
		rotation.AccessTokenID,
		session.id,
		session.userID,
		rotation.AccessTokenHash,
		formatTime(rotation.Now),
		formatTime(accessUntil),
	)
	if err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("create refreshed access token: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return auth.RefreshRotationResult{}, fmt.Errorf("commit rotate refresh token: %w", err)
	}
	return auth.RefreshRotationResult{
		UserID:           session.userID,
		SessionID:        session.id,
		AccessTokenID:    rotation.AccessTokenID,
		AccessTokenUntil: accessUntil,
		RefreshUntil:     session.expiresAt,
	}, nil
}

// RevokeRefreshToken revokes the refresh-token family for a browser session.
func (s *Store) RevokeRefreshToken(ctx context.Context, revocation auth.RefreshRevocation) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin revoke refresh token: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	sessionID, err := lookupKnownRefreshSessionID(ctx, tx, revocation.RefreshTokenHash, revocation.CSRFTokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrRefreshTokenInvalid
	}
	if err != nil {
		return fmt.Errorf("lookup refresh token for revoke: %w", err)
	}

	reason := revocation.Reason
	if reason == "" {
		reason = auth.RevocationReasonExplicit
	}
	if err := revokeSession(ctx, tx, sessionID, revocation.Now, reason); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit revoke refresh token: %w", err)
	}
	return nil
}

// ValidateAccessToken validates an access-token hash against durable state.
func (s *Store) ValidateAccessToken(ctx context.Context, tokenHash []byte, now time.Time) (auth.AccessTokenValidation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.AccessTokenValidation{}, fmt.Errorf("begin validate access token: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var validation auth.AccessTokenValidation
	var accessExpiresAt, sessionExpiresAt string
	var accessRevokedAt, sessionRevokedAt, userDisabledAt sql.NullString
	err = tx.QueryRowContext(ctx, `
SELECT at.id,
	at.session_id,
	ts.user_id,
	at.expires_at,
	at.revoked_at,
	ts.expires_at,
	ts.revoked_at,
	users.disabled_at
FROM access_tokens AS at
JOIN token_sessions AS ts ON ts.id = at.session_id
JOIN users ON users.id = ts.user_id
WHERE at.token_hash = ? AND at.user_id = ts.user_id`,
		tokenHash,
	).Scan(
		&validation.AccessTokenID,
		&validation.SessionID,
		&validation.UserID,
		&accessExpiresAt,
		&accessRevokedAt,
		&sessionExpiresAt,
		&sessionRevokedAt,
		&userDisabledAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.AccessTokenValidation{}, nil
	}
	if err != nil {
		return auth.AccessTokenValidation{}, fmt.Errorf("lookup access token: %w", err)
	}

	validation.ExpiresAt, err = parseTime(accessExpiresAt)
	if err != nil {
		return auth.AccessTokenValidation{}, fmt.Errorf("parse access token expiry: %w", err)
	}
	sessionExpires, err := parseTime(sessionExpiresAt)
	if err != nil {
		return auth.AccessTokenValidation{}, fmt.Errorf("parse token session expiry: %w", err)
	}

	if accessRevokedAt.Valid || sessionRevokedAt.Valid || userDisabledAt.Valid ||
		!validation.ExpiresAt.After(now) || !sessionExpires.After(now) {
		return auth.AccessTokenValidation{}, nil
	}

	_, err = tx.ExecContext(ctx, `
UPDATE access_tokens
SET last_validated_at = ?
WHERE id = ?`,
		formatTime(now),
		validation.AccessTokenID,
	)
	if err != nil {
		return auth.AccessTokenValidation{}, fmt.Errorf("update access token validation time: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return auth.AccessTokenValidation{}, fmt.Errorf("commit validate access token: %w", err)
	}
	validation.Active = true
	return validation, nil
}

type refreshSession struct {
	id         string
	userID     string
	generation int
	expiresAt  time.Time
	revokedAt  sql.NullString
	disabledAt sql.NullString
}

func lookupCurrentRefreshSession(ctx context.Context, tx *sql.Tx, refreshHash, csrfHash []byte) (refreshSession, error) {
	var session refreshSession
	var expiresAt string
	err := tx.QueryRowContext(ctx, `
SELECT ts.id,
	ts.user_id,
	ts.refresh_generation,
	ts.expires_at,
	ts.revoked_at,
	users.disabled_at
FROM token_sessions AS ts
JOIN users ON users.id = ts.user_id
WHERE ts.current_refresh_token_hash = ? AND ts.csrf_token_hash = ?`,
		refreshHash,
		csrfHash,
	).Scan(
		&session.id,
		&session.userID,
		&session.generation,
		&expiresAt,
		&session.revokedAt,
		&session.disabledAt,
	)
	if err != nil {
		return refreshSession{}, err
	}
	session.expiresAt, err = parseTime(expiresAt)
	if err != nil {
		return refreshSession{}, fmt.Errorf("parse refresh session expiry: %w", err)
	}
	return session, nil
}

func revokeKnownRefreshToken(ctx context.Context, tx *sql.Tx, refreshHash, csrfHash []byte, now time.Time, reason string) error {
	sessionID, err := lookupKnownRefreshSessionID(ctx, tx, refreshHash, csrfHash)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrRefreshTokenInvalid
	}
	if err != nil {
		return fmt.Errorf("lookup known refresh token: %w", err)
	}
	return revokeSession(ctx, tx, sessionID, now, reason)
}

func lookupKnownRefreshSessionID(ctx context.Context, tx *sql.Tx, refreshHash, csrfHash []byte) (string, error) {
	var sessionID string
	err := tx.QueryRowContext(ctx, `
SELECT rt.session_id
FROM refresh_tokens AS rt
JOIN token_sessions AS ts ON ts.id = rt.session_id
WHERE rt.token_hash = ? AND ts.csrf_token_hash = ?
LIMIT 1`,
		refreshHash,
		csrfHash,
	).Scan(&sessionID)
	return sessionID, err
}

func revokeSession(ctx context.Context, tx *sql.Tx, sessionID string, now time.Time, reason string) error {
	_, err := tx.ExecContext(ctx, `
UPDATE token_sessions
SET revoked_at = COALESCE(revoked_at, ?),
	revocation_reason = COALESCE(revocation_reason, ?)
WHERE id = ?`,
		formatTime(now),
		reason,
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("revoke token session: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
UPDATE access_tokens
SET revoked_at = ?
WHERE session_id = ? AND revoked_at IS NULL`,
		formatTime(now),
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("revoke access tokens: %w", err)
	}
	return nil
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
