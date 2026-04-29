package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateCreatesSchema(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	rows, err := store.db.QueryContext(t.Context(), `
SELECT name
FROM sqlite_master
WHERE type = 'table'
ORDER BY name`)
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	defer rows.Close()

	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}

	want := []string{
		"access_tokens",
		"oauth_accounts",
		"oauth_flows",
		"refresh_tokens",
		"schema_migrations",
		"session_events",
		"token_sessions",
		"users",
	}
	if len(got) != len(want) {
		t.Fatalf("tables = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tables = %v, want %v", got, want)
		}
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	if err := store.Migrate(t.Context()); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}

	var count int
	err := store.db.QueryRowContext(t.Context(), `SELECT count(*) FROM schema_migrations`).Scan(&count)
	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if got, want := count, len(migrations); got != want {
		t.Fatalf("migration count = %d, want %d", got, want)
	}
}

func TestSchemaVersionReportsZeroBeforeMigrations(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "go-auth-test.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()

	version, err := store.SchemaVersion(t.Context())
	if err != nil {
		t.Fatalf("SchemaVersion() error = %v", err)
	}
	if got, want := version, 0; got != want {
		t.Fatalf("SchemaVersion() = %d, want %d", got, want)
	}
}

func TestSchemaVersionReportsCurrentMigration(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	version, err := store.SchemaVersion(t.Context())
	if err != nil {
		t.Fatalf("SchemaVersion() error = %v", err)
	}
	if got, want := version, migrations[len(migrations)-1].version; got != want {
		t.Fatalf("SchemaVersion() = %d, want %d", got, want)
	}
}

func TestMigrateAddsCSRFTokenHash(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	var found bool
	rows, err := store.db.QueryContext(t.Context(), `PRAGMA table_info(token_sessions)`)
	if err != nil {
		t.Fatalf("query token_sessions columns: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue sql.NullString
		var primaryKey int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		if name == "csrf_token_hash" {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate columns: %v", err)
	}
	if !found {
		t.Fatal("token_sessions.csrf_token_hash column missing")
	}
}

func TestMigrateCreatesSessionEvents(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	rows, err := store.db.QueryContext(t.Context(), `PRAGMA table_info(session_events)`)
	if err != nil {
		t.Fatalf("query session_events columns: %v", err)
	}
	defer rows.Close()

	var got []string
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue sql.NullString
		var primaryKey int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate columns: %v", err)
	}

	want := []string{
		"id",
		"type",
		"session_id",
		"user_id",
		"refresh_generation",
		"current_generation",
		"created_at",
	}
	if len(got) != len(want) {
		t.Fatalf("session_events columns = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("session_events columns = %v, want %v", got, want)
		}
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	_, err := store.db.ExecContext(t.Context(), `
INSERT INTO oauth_accounts (
	id,
	user_id,
	provider,
	provider_user_id,
	created_at,
	updated_at
) VALUES (?, ?, ?, ?, ?, ?)`,
		"acct_test",
		"missing_user",
		"github",
		"12345",
		"2026-04-28T00:00:00Z",
		"2026-04-28T00:00:00Z",
	)
	if err == nil {
		t.Fatal("insert oauth account error = nil, want foreign key error")
	}
}

func TestProviderUserIDIsUnique(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)

	insertUser(t, store.db, "user_1")
	insertUser(t, store.db, "user_2")
	insertAccount(t, store.db, "acct_1", "user_1", "12345")

	_, err := store.db.ExecContext(t.Context(), `
INSERT INTO oauth_accounts (
	id,
	user_id,
	provider,
	provider_user_id,
	created_at,
	updated_at
) VALUES (?, ?, ?, ?, ?, ?)`,
		"acct_2",
		"user_2",
		"github",
		"12345",
		"2026-04-28T00:00:00Z",
		"2026-04-28T00:00:00Z",
	)
	if err == nil {
		t.Fatal("insert duplicate provider user ID error = nil, want unique constraint error")
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	t.Parallel()

	_, err := Open(t.Context(), " ")
	if err == nil {
		t.Fatal("Open() error = nil, want non-nil")
	}

	if got, want := err.Error(), "sqlite path must not be empty"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestReadyAcceptsOpenStore(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	if err := store.Ready(t.Context()); err != nil {
		t.Fatalf("Ready() error = %v", err)
	}
}

func TestReadyRejectsClosedStore(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "go-auth-test.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	err = store.Ready(t.Context())
	if err == nil {
		t.Fatal("Ready() error = nil, want non-nil")
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "go-auth-test.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.Migrate(t.Context()); err != nil {
		store.Close()
		t.Fatalf("Migrate() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	})
	return store
}

func insertUser(t *testing.T, db *sql.DB, id string) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), `
INSERT INTO users (
	id,
	display_name,
	created_at,
	updated_at
) VALUES (?, ?, ?, ?)`,
		id,
		"Test User",
		"2026-04-28T00:00:00Z",
		"2026-04-28T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert user %q: %v", id, err)
	}
}

func insertAccount(t *testing.T, db *sql.DB, id, userID, providerUserID string) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), `
INSERT INTO oauth_accounts (
	id,
	user_id,
	provider,
	provider_user_id,
	created_at,
	updated_at
) VALUES (?, ?, ?, ?, ?, ?)`,
		id,
		userID,
		"github",
		providerUserID,
		"2026-04-28T00:00:00Z",
		"2026-04-28T00:00:00Z",
	)
	if err != nil {
		t.Fatalf("insert account %q: %v", id, err)
	}
}
