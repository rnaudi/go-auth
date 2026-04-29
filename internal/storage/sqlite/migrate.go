package sqlite

import (
	"context"
	"database/sql"
	"fmt"
)

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial auth schema",
		sql: `
CREATE TABLE users (
	id TEXT PRIMARY KEY,
	display_name TEXT NOT NULL DEFAULT '',
	primary_email TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	disabled_at TEXT
);

CREATE TABLE oauth_accounts (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	provider TEXT NOT NULL,
	provider_user_id TEXT NOT NULL,
	provider_login TEXT NOT NULL DEFAULT '',
	provider_email TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(provider, provider_user_id)
);

CREATE INDEX oauth_accounts_user_id_idx ON oauth_accounts(user_id);

CREATE TABLE oauth_flows (
	id TEXT PRIMARY KEY,
	provider TEXT NOT NULL,
	state_hash BLOB NOT NULL UNIQUE,
	code_verifier_secret BLOB NOT NULL,
	redirect_target TEXT NOT NULL,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	consumed_at TEXT
);

CREATE INDEX oauth_flows_expires_at_idx ON oauth_flows(expires_at);

CREATE TABLE token_sessions (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	current_refresh_token_hash BLOB NOT NULL UNIQUE,
	refresh_generation INTEGER NOT NULL CHECK(refresh_generation >= 1),
	created_at TEXT NOT NULL,
	last_used_at TEXT,
	expires_at TEXT NOT NULL,
	rotated_at TEXT,
	revoked_at TEXT,
	revocation_reason TEXT
);

CREATE INDEX token_sessions_user_id_idx ON token_sessions(user_id);
CREATE INDEX token_sessions_expires_at_idx ON token_sessions(expires_at);
CREATE INDEX token_sessions_revoked_at_idx ON token_sessions(revoked_at);

CREATE TABLE access_tokens (
	id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES token_sessions(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	token_hash BLOB NOT NULL UNIQUE,
	issued_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	revoked_at TEXT,
	last_validated_at TEXT
);

CREATE INDEX access_tokens_session_id_idx ON access_tokens(session_id);
CREATE INDEX access_tokens_user_id_idx ON access_tokens(user_id);
CREATE INDEX access_tokens_expires_at_idx ON access_tokens(expires_at);
`,
	},
	{
		version: 2,
		name:    "token session csrf hash",
		sql: `
ALTER TABLE token_sessions
ADD COLUMN csrf_token_hash BLOB NOT NULL DEFAULT X'';
`,
	},
	{
		version: 3,
		name:    "refresh token generations",
		sql: `
CREATE TABLE refresh_tokens (
	session_id TEXT NOT NULL REFERENCES token_sessions(id) ON DELETE CASCADE,
	generation INTEGER NOT NULL CHECK(generation >= 1),
	token_hash BLOB NOT NULL UNIQUE,
	issued_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	used_at TEXT,
	PRIMARY KEY(session_id, generation)
);

CREATE INDEX refresh_tokens_session_id_idx ON refresh_tokens(session_id);

INSERT INTO refresh_tokens (
	session_id,
	generation,
	token_hash,
	issued_at,
	expires_at
)
SELECT
	id,
	refresh_generation,
	current_refresh_token_hash,
	created_at,
	expires_at
FROM token_sessions;
`,
	},
	{
		version: 4,
		name:    "session lifecycle events",
		sql: `
CREATE TABLE session_events (
	id TEXT PRIMARY KEY,
	type TEXT NOT NULL,
	session_id TEXT NOT NULL,
	user_id TEXT NOT NULL,
	refresh_generation INTEGER,
	current_generation INTEGER,
	created_at TEXT NOT NULL
);

CREATE INDEX session_events_type_created_at_idx ON session_events(type, created_at);
CREATE INDEX session_events_session_id_idx ON session_events(session_id);
CREATE INDEX session_events_created_at_idx ON session_events(created_at);
`,
	},
}

func migrate(ctx context.Context, db *sql.DB) error {
	if err := ensureMigrationsTable(ctx, db); err != nil {
		return err
	}

	for _, m := range migrations {
		if err := applyMigration(ctx, db, m); err != nil {
			return err
		}
	}

	return nil
}

func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	if err := ensureMigrationsTable(ctx, db); err != nil {
		return 0, err
	}

	var version sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("query schema version: %w", err)
	}
	if !version.Valid {
		return 0, nil
	}
	return int(version.Int64), nil
}

func ensureMigrationsTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
)`)
	if err != nil {
		return fmt.Errorf("ensure schema migrations table: %w", err)
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, m migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %d: %w", m.version, err)
	}
	defer func() {
		// Commit ends the transaction on success; rollback is only for early exits.
		_ = tx.Rollback()
	}()

	var exists bool
	err = tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = ?)`,
		m.version,
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check migration %d: %w", m.version, err)
	}
	if exists {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
		return nil
	}

	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return fmt.Errorf("apply migration %d %s: %w", m.version, m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, name) VALUES (?, ?)`,
		m.version,
		m.name,
	); err != nil {
		return fmt.Errorf("record migration %d: %w", m.version, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %d: %w", m.version, err)
	}
	return nil
}
