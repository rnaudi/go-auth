package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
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
