package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/session"
)

func TestValidateRedirectTargetRejectsOpenRedirects(t *testing.T) {
	t.Parallel()

	for _, target := range []string{
		"https://example.test",
		"//example.test/path",
		"/done#fragment",
		"relative/path",
	} {
		_, err := validateRedirectTarget(target)
		if err == nil {
			t.Fatalf("validateRedirectTarget(%q) error = nil, want non-nil", target)
		}
	}
}

func TestValidateRedirectTargetAcceptsRelativePath(t *testing.T) {
	t.Parallel()

	got, err := validateRedirectTarget("/done?from=github")
	if err != nil {
		t.Fatalf("validateRedirectTarget() error = %v", err)
	}
	if want := "/done?from=github"; got != want {
		t.Fatalf("redirect target = %q, want %q", got, want)
	}
}

func TestNewRejectsAccessTokenTTLAboveMaximum(t *testing.T) {
	t.Parallel()

	_, err := New(testConfig(Config{AccessTokenTTL: MaxAccessTokenTTL + time.Second}))
	if err == nil {
		t.Fatal("New() error = nil, want non-nil")
	}
	if got, want := err.Error(), "access token ttl must not exceed 1h0m0s"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestNewAcceptsInsecureCookieModeForLocalHTTPOrigins(t *testing.T) {
	t.Parallel()

	for _, origin := range []string{
		"http://localhost:8080",
		"http://127.0.0.1:8080",
		"http://[::1]:8080",
	} {
		origin := origin
		t.Run(origin, func(t *testing.T) {
			t.Parallel()

			cfg := testConfig(Config{})
			cfg.PublicOrigin = origin
			cfg.CookieSecure = false
			if _, err := New(cfg); err != nil {
				t.Fatalf("New() error = %v", err)
			}
		})
	}
}

func TestNewRejectsInsecureCookieModeOutsideLocalHTTP(t *testing.T) {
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

			cfg := testConfig(Config{})
			cfg.PublicOrigin = tc.origin
			cfg.CookieSecure = false
			_, err := New(cfg)
			if err == nil {
				t.Fatal("New() error = nil, want non-nil")
			}
			want := "auth cookie secure false requires public origin to use http localhost or loopback"
			if got := err.Error(); got != want {
				t.Fatalf("error = %q, want %q", got, want)
			}
			if strings.Contains(err.Error(), tc.origin) {
				t.Fatalf("error %q contains public origin value", err.Error())
			}
		})
	}
}

func TestValidateAccessTokenRejectsMalformedTokenWithoutStoreLookup(t *testing.T) {
	t.Parallel()

	service, err := New(testConfig(Config{}))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := service.ValidateAccessToken(t.Context(), "not-an-access-token")
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if got.Active {
		t.Fatal("ValidateAccessToken() Active = true, want false")
	}
}

func testConfig(overrides Config) Config {
	cfg := Config{
		Store:              testStore{},
		PublicOrigin:       "https://auth.example.test",
		EncryptionKey:      []byte("0123456789abcdef0123456789abcdef"),
		CookieSecure:       true,
		GitHubClientID:     "client-id",
		GitHubClientSecret: "client-secret",
		HTTPClient:         http.DefaultClient,
	}
	if overrides.AccessTokenTTL != 0 {
		cfg.AccessTokenTTL = overrides.AccessTokenTTL
	}
	return cfg
}

type testStore struct{}

func (testStore) CreateOAuthFlow(context.Context, Flow) error {
	return errors.New("not implemented")
}

func (testStore) ConsumeOAuthFlow(context.Context, string, []byte, time.Time) (Flow, error) {
	return Flow{}, errors.New("not implemented")
}

func (testStore) CreateLoginSession(context.Context, session.Login) (session.LoginResult, error) {
	return session.LoginResult{}, errors.New("not implemented")
}

func (testStore) RotateRefreshToken(context.Context, session.RefreshRotation) (session.RefreshRotationResult, error) {
	return session.RefreshRotationResult{}, errors.New("not implemented")
}

func (testStore) RevokeRefreshToken(context.Context, session.RefreshRevocation) error {
	return errors.New("not implemented")
}

func (testStore) ValidateAccessToken(context.Context, []byte, time.Time) (session.AccessTokenValidation, error) {
	return session.AccessTokenValidation{}, errors.New("not implemented")
}
