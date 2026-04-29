package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/secret"
	"github.com/rnaudi/go-auth/internal/session"
	"github.com/rnaudi/go-auth/internal/storage/sqlite"
)

func TestRunCleanupRequiresOnlyDatabasePath(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"cleanup"}, func(name string) (string, bool) {
		if name == "GO_AUTH_DATABASE_PATH" {
			return path, true
		}
		return "", false
	}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run cleanup code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{
		"oauth_flows_deleted=0\n",
		"access_tokens_deleted=0\n",
		"refresh_tokens_deleted=0\n",
		"token_sessions_deleted=0\n",
		"session_events_deleted=0\n",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout = %q, want to contain %q", stdout.String(), want)
		}
	}
}

func TestRunEventsRequiresOnlyDatabasePathAndAllowsEmptyDatabase(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"events"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run events code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunEventsPrintsBoundedNDJSON(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	migrateDatabase(t, path)
	insertCommandEvent(t, path, "evt_old", "ses_old", "usr_old", 1, 2, "2026-04-29T09:00:00Z")
	insertCommandEvent(t, path, "evt_new", "ses_new", "usr_new", 2, 3, "2026-04-29T10:00:00Z")

	code := run(t.Context(), []string{"events", "-limit", "1"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run events code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout lines = %d, want 1; stdout = %q", len(lines), stdout.String())
	}

	var got eventOutput
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("decode event output: %v", err)
	}
	if got.ID != "evt_new" || got.Type != session.EventTypeRefreshTokenReplay ||
		got.SessionID != "ses_new" || got.UserID != "usr_new" || got.CreatedAt != "2026-04-29T10:00:00Z" {
		t.Fatalf("event output = %+v, want newest safe event", got)
	}
	if got.RefreshGeneration == nil || *got.RefreshGeneration != 2 {
		t.Fatalf("RefreshGeneration = %v, want 2", got.RefreshGeneration)
	}
	if got.CurrentGeneration == nil || *got.CurrentGeneration != 3 {
		t.Fatalf("CurrentGeneration = %v, want 3", got.CurrentGeneration)
	}
}

func TestRunEventsRejectsInvalidLimit(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"events", "-limit", "0"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run events code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "go-auth: events limit must be between 1 and 1000") {
		t.Fatalf("stderr = %q, want invalid limit error", stderr.String())
	}
}

func TestRunSchemaVersionRequiresOnlyDatabasePath(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"schema-version"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run schema-version code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "schema_version=4\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunSchemaVersionRejectsArgs(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"schema-version", "-json"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run schema-version code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "usage: go-auth") {
		t.Fatalf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunRevokeUserSessionsRequiresOnlyDatabasePath(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	first := createCommandLoginSession(t, path, "one")
	second := createCommandLoginSession(t, path, "two")

	code := run(t.Context(), []string{"revoke-user-sessions", "-user-id", first.UserID}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run revoke-user-sessions code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{
		"token_sessions_revoked=2\n",
		"access_tokens_revoked=2\n",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout = %q, want to contain %q", stdout.String(), want)
		}
	}

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()
	validation, err := store.ValidateAccessToken(t.Context(), first.AccessTokenHash, time.Date(2026, 4, 29, 10, 2, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("first ValidateAccessToken() Active = true, want false")
	}
	validation, err = store.ValidateAccessToken(t.Context(), second.AccessTokenHash, time.Date(2026, 4, 29, 10, 2, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("second ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("second ValidateAccessToken() Active = true, want false")
	}
}

func TestRunDisableUserRequiresOnlyDatabasePath(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	first := createCommandLoginSession(t, path, "one")
	second := createCommandLoginSession(t, path, "two")

	code := run(t.Context(), []string{"disable-user", "-user-id", first.UserID}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run disable-user code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{
		"users_disabled=1\n",
		"token_sessions_revoked=2\n",
		"access_tokens_revoked=2\n",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout = %q, want to contain %q", stdout.String(), want)
		}
	}
	if got, want := disabledUserCount(t, path), 1; got != want {
		t.Fatalf("disabled users = %d, want %d", got, want)
	}

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()
	validation, err := store.ValidateAccessToken(t.Context(), first.AccessTokenHash, time.Date(2026, 4, 29, 10, 2, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("first ValidateAccessToken() Active = true, want false")
	}
	validation, err = store.ValidateAccessToken(t.Context(), second.AccessTokenHash, time.Date(2026, 4, 29, 10, 2, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("second ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("second ValidateAccessToken() Active = true, want false")
	}
}

func TestRunDisableUserRejectsMissingUserID(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"disable-user"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run disable-user code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "go-auth: disable-user requires -user-id") {
		t.Fatalf("stderr = %q, want missing user id error", stderr.String())
	}
}

func TestRunEnableUserRequiresOnlyDatabasePath(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	first := createCommandLoginSession(t, path, "one")
	var disableStdout, disableStderr bytes.Buffer
	disableCode := run(t.Context(), []string{"disable-user", "-user-id", first.UserID}, lookupDatabasePath(path), &disableStdout, &disableStderr)
	if disableCode != 0 {
		t.Fatalf("run disable-user code = %d, want 0; stderr = %q", disableCode, disableStderr.String())
	}
	if disableStderr.Len() != 0 {
		t.Fatalf("disable stderr = %q, want empty", disableStderr.String())
	}
	if got, want := disabledUserCount(t, path), 1; got != want {
		t.Fatalf("disabled users before enable = %d, want %d", got, want)
	}

	code := run(t.Context(), []string{"enable-user", "-user-id", first.UserID}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run enable-user code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if got, want := stdout.String(), "users_enabled=1\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if got, want := disabledUserCount(t, path), 0; got != want {
		t.Fatalf("disabled users after enable = %d, want %d", got, want)
	}

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	validation, err := store.ValidateAccessToken(t.Context(), first.AccessTokenHash, time.Date(2026, 4, 29, 10, 2, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("old ValidateAccessToken() error = %v", err)
	}
	if validation.Active {
		t.Fatal("old ValidateAccessToken() Active = true, want false")
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	second := createCommandLoginSession(t, path, "two")
	store, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()
	validation, err = store.ValidateAccessToken(t.Context(), second.AccessTokenHash, time.Date(2026, 4, 29, 10, 8, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("new ValidateAccessToken() error = %v", err)
	}
	if !validation.Active {
		t.Fatal("new ValidateAccessToken() Active = false, want true")
	}
}

func TestRunEnableUserRejectsMissingUserID(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"enable-user"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run enable-user code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "go-auth: enable-user requires -user-id") {
		t.Fatalf("stderr = %q, want missing user id error", stderr.String())
	}
}

func TestRunRevokeUserSessionsRejectsMissingUserID(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "go-auth.db")
	code := run(t.Context(), []string{"revoke-user-sessions"}, lookupDatabasePath(path), &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run revoke-user-sessions code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "go-auth: revoke-user-sessions requires -user-id") {
		t.Fatalf("stderr = %q, want missing user id error", stderr.String())
	}
}

func TestSessionEventOutputPreservesNullGenerations(t *testing.T) {
	t.Parallel()

	got := sessionEventOutput(sqlite.SessionEvent{
		ID:        "evt_null",
		Type:      session.EventTypeRefreshTokenReplay,
		SessionID: "ses_null",
		UserID:    "usr_null",
		CreatedAt: time.Date(2026, 4, 29, 10, 0, 0, 0, time.UTC),
	})
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	for _, want := range []string{
		`"refresh_generation":null`,
		`"current_generation":null`,
	} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("JSON = %s, want to contain %s", data, want)
		}
	}
}

func createCommandLoginSession(t *testing.T, path, suffix string) session.Login {
	t.Helper()

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()
	if err := store.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	now := time.Date(2026, 4, 29, 10, 0, 0, 0, time.UTC)
	login := session.Login{
		UserID:        "usr_" + suffix,
		AccountID:     "acct_" + suffix,
		SessionID:     "ses_" + suffix,
		AccessTokenID: "atk_" + suffix,
		ProviderUser: session.ProviderUser{
			Provider: auth.ProviderGitHub,
			ID:       "provider-user",
			Login:    "octo",
			Name:     "Octo",
			Email:    "octo@example.test",
		},
		RefreshTokenHash: secret.Hash("refresh-" + suffix),
		CSRFTokenHash:    secret.Hash("csrf-" + suffix),
		AccessTokenHash:  secret.Hash("access-" + suffix),
		CreatedAt:        now.Add(time.Duration(len(suffix)) * time.Minute),
		AccessTokenUntil: now.Add(15 * time.Minute),
		RefreshUntil:     now.Add(30 * 24 * time.Hour),
	}
	result, err := store.CreateLoginSession(t.Context(), login)
	if err != nil {
		t.Fatalf("CreateLoginSession() error = %v", err)
	}
	login.UserID = result.UserID
	return login
}

func disabledUserCount(t *testing.T, path string) int {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	var count int
	if err := db.QueryRowContext(t.Context(), `
SELECT count(*)
FROM users
WHERE disabled_at IS NOT NULL`).Scan(&count); err != nil {
		t.Fatalf("query disabled user count: %v", err)
	}
	return count
}

func lookupDatabasePath(path string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		if name == "GO_AUTH_DATABASE_PATH" {
			return path, true
		}
		return "", false
	}
}

func migrateDatabase(t *testing.T, path string) {
	t.Helper()

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()

	if err := store.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
}

func insertCommandEvent(t *testing.T, path, id, sessionID, userID string, refreshGeneration, currentGeneration int, createdAt string) {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	_, err = db.ExecContext(t.Context(), `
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
		createdAt,
	)
	if err != nil {
		t.Fatalf("insert session event: %v", err)
	}
}
