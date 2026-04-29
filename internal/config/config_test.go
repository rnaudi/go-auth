package config

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/rnaudi/go-auth/internal/secret"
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
	if len(cfg.ServiceTokenHash) != 0 {
		t.Fatalf("ServiceTokenHash length = %d, want 0", len(cfg.ServiceTokenHash))
	}
}

func TestLoadUsesConfiguredAddrAndLocalInsecureCookieMode(t *testing.T) {
	t.Parallel()

	cfg, err := Load(testEnv(map[string]string{
		"GO_AUTH_ADDR":          "127.0.0.1:0",
		"GO_AUTH_PUBLIC_ORIGIN": "http://localhost:8080",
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

func TestLoadAcceptsInsecureCookieModeForLocalHTTPOrigins(t *testing.T) {
	t.Parallel()

	for _, origin := range []string{
		"http://localhost:8080",
		"http://127.0.0.1:8080",
		"http://[::1]:8080",
	} {
		origin := origin
		t.Run(origin, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(testEnv(map[string]string{
				"GO_AUTH_PUBLIC_ORIGIN": origin,
				"GO_AUTH_COOKIE_SECURE": "false",
			}).lookup)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.CookieSecure {
				t.Fatal("CookieSecure = true, want false")
			}
		})
	}
}

func TestLoadRejectsInsecureCookieModeOutsideLocalHTTP(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		origin string
	}{
		{name: "production https", origin: "https://auth.example.test"},
		{name: "localhost https", origin: "https://localhost:8443"},
		{name: "private network http", origin: "http://192.168.1.10:8080"},
		{name: "public http", origin: "http://auth.example.test"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := Load(testEnv(map[string]string{
				"GO_AUTH_PUBLIC_ORIGIN": tc.origin,
				"GO_AUTH_COOKIE_SECURE": "false",
			}).lookup)
			if err == nil {
				t.Fatal("Load() error = nil, want non-nil")
			}
			want := "GO_AUTH_COOKIE_SECURE=false requires GO_AUTH_PUBLIC_ORIGIN to use http localhost or loopback"
			if got := err.Error(); got != want {
				t.Fatalf("error = %q, want %q", got, want)
			}
			if strings.Contains(err.Error(), tc.origin) {
				t.Fatalf("error %q contains public origin value", err.Error())
			}
		})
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

func TestLoadHashesServiceToken(t *testing.T) {
	t.Parallel()

	cfg, err := Load(testEnv(map[string]string{"GO_AUTH_SERVICE_TOKEN": "test-service-token"}).lookup)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if want := secret.Hash("test-service-token"); !bytes.Equal(cfg.ServiceTokenHash, want) {
		t.Fatalf("ServiceTokenHash = %x, want %x", cfg.ServiceTokenHash, want)
	}
}

func TestLoadRejectsEmptyServiceToken(t *testing.T) {
	t.Parallel()

	_, err := Load(testEnv(map[string]string{"GO_AUTH_SERVICE_TOKEN": "  "}).lookup)
	if err == nil {
		t.Fatal("Load() error = nil, want non-nil")
	}
	if got, want := err.Error(), "GO_AUTH_SERVICE_TOKEN must not be empty"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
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
