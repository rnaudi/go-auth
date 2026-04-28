package auth

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/oauth"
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

func (testStore) CreateOAuthFlow(context.Context, oauth.Flow) error {
	return errors.New("not implemented")
}

func (testStore) ConsumeOAuthFlow(context.Context, string, []byte, time.Time) (oauth.Flow, error) {
	return oauth.Flow{}, errors.New("not implemented")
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
