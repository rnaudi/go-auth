package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestLoadUsesDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(testEnv(nil).lookup)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.Addr, DefaultAddr; got != want {
		t.Fatalf("Addr = %q, want %q", got, want)
	}
	if got, want := cfg.CookieSecure, true; got != want {
		t.Fatalf("CookieSecure = %t, want %t", got, want)
	}
	if got, want := cfg.PublicOrigin, "https://auth.example.test"; got != want {
		t.Fatalf("PublicOrigin = %q, want %q", got, want)
	}
	if got, want := len(cfg.EncryptionKey), 32; got != want {
		t.Fatalf("EncryptionKey length = %d, want %d", got, want)
	}
}

func TestLoadUsesConfiguredAddrAndCookieSecure(t *testing.T) {
	t.Parallel()

	cfg, err := Load(testEnv(map[string]string{
		"GO_AUTH_ADDR":          "127.0.0.1:0",
		"GO_AUTH_COOKIE_SECURE": "false",
	}).lookup)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.Addr, "127.0.0.1:0"; got != want {
		t.Fatalf("Addr = %q, want %q", got, want)
	}
	if got, want := cfg.CookieSecure, false; got != want {
		t.Fatalf("CookieSecure = %t, want %t", got, want)
	}
}

func TestLoadRejectsEmptyConfiguredAddr(t *testing.T) {
	t.Parallel()

	_, err := Load(testEnv(map[string]string{"GO_AUTH_ADDR": "  "}).lookup)
	if err == nil {
		t.Fatal("Load() error = nil, want non-nil")
	}

	if got, want := err.Error(), "GO_AUTH_ADDR must not be empty"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestLoadRejectsMissingDatabasePath(t *testing.T) {
	t.Parallel()

	env := testEnv(nil)
	delete(env, "GO_AUTH_DATABASE_PATH")

	_, err := Load(env.lookup)
	if err == nil {
		t.Fatal("Load() error = nil, want non-nil")
	}
	if got, want := err.Error(), "GO_AUTH_DATABASE_PATH must be set"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestLoadRejectsInvalidEncryptionKeyWithoutEchoingValue(t *testing.T) {
	t.Parallel()

	secret := "not-base64"

	_, err := Load(testEnv(map[string]string{"GO_AUTH_ENCRYPTION_KEY": secret}).lookup)
	if err == nil {
		t.Fatal("Load() error = nil, want non-nil")
	}
	if got, want := err.Error(), "GO_AUTH_ENCRYPTION_KEY must be base64 encoded"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error %q contains secret value", err.Error())
	}
}

func TestLoadStorageRequiresOnlyDatabasePath(t *testing.T) {
	t.Parallel()

	cfg, err := LoadStorage(func(name string) (string, bool) {
		if name == "GO_AUTH_DATABASE_PATH" {
			return "test.db", true
		}
		return "", false
	})
	if err != nil {
		t.Fatalf("LoadStorage() error = %v", err)
	}
	if got, want := cfg.DatabasePath, "test.db"; got != want {
		t.Fatalf("DatabasePath = %q, want %q", got, want)
	}
}

type envMap map[string]string

func (e envMap) lookup(name string) (string, bool) {
	value, ok := e[name]
	return value, ok
}

func testEnv(overrides map[string]string) envMap {
	env := envMap{
		"GO_AUTH_DATABASE_PATH":        "/tmp/go-auth-test.db",
		"GO_AUTH_PUBLIC_ORIGIN":        "https://auth.example.test/",
		"GO_AUTH_GITHUB_CLIENT_ID":     "test-client-id",
		"GO_AUTH_GITHUB_CLIENT_SECRET": "test-client-secret",
		"GO_AUTH_ENCRYPTION_KEY":       base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")),
	}
	for name, value := range overrides {
		env[name] = value
	}
	return env
}
