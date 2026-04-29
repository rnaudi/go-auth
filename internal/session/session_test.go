package session

import (
	"strings"
	"testing"
)

func TestIssueBrowserTokensUsesExpectedPrefixes(t *testing.T) {
	t.Parallel()

	got, err := IssueBrowserTokens()
	if err != nil {
		t.Fatalf("IssueBrowserTokens() error = %v", err)
	}
	if !strings.HasPrefix(got.Access, AccessTokenPrefix) {
		t.Fatalf("Access = %q, want prefix %q", got.Access, AccessTokenPrefix)
	}
	if !strings.HasPrefix(got.Refresh, RefreshTokenPrefix) {
		t.Fatalf("Refresh = %q, want prefix %q", got.Refresh, RefreshTokenPrefix)
	}
	if !strings.HasPrefix(got.CSRF, CSRFTokenPrefix) {
		t.Fatalf("CSRF = %q, want prefix %q", got.CSRF, CSRFTokenPrefix)
	}
	if got.Access == got.Refresh || got.Access == got.CSRF || got.Refresh == got.CSRF {
		t.Fatalf("IssueBrowserTokens() = %+v, want distinct values", got)
	}
}

func TestNewLoginIDsUsesExpectedPrefixes(t *testing.T) {
	t.Parallel()

	got, err := NewLoginIDs()
	if err != nil {
		t.Fatalf("NewLoginIDs() error = %v", err)
	}
	if !strings.HasPrefix(got.UserID, "usr_") {
		t.Fatalf("UserID = %q, want prefix usr_", got.UserID)
	}
	if !strings.HasPrefix(got.AccountID, "acct_") {
		t.Fatalf("AccountID = %q, want prefix acct_", got.AccountID)
	}
	if !strings.HasPrefix(got.SessionID, "ses_") {
		t.Fatalf("SessionID = %q, want prefix ses_", got.SessionID)
	}
	if !strings.HasPrefix(got.AccessTokenID, "atk_") {
		t.Fatalf("AccessTokenID = %q, want prefix atk_", got.AccessTokenID)
	}
}

func TestNewEventIDUsesExpectedPrefix(t *testing.T) {
	t.Parallel()

	got, err := NewEventID()
	if err != nil {
		t.Fatalf("NewEventID() error = %v", err)
	}
	if !strings.HasPrefix(got, "evt_") {
		t.Fatalf("NewEventID() = %q, want prefix evt_", got)
	}
}
