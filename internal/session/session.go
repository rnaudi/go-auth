// Package session defines first-party token-session state.
package session

import (
	"errors"
	"strings"
	"time"

	"github.com/rnaudi/go-auth/internal/secret"
)

const (
	AccessCookieName  = "go_auth_access"
	RefreshCookieName = "go_auth_refresh"
	CSRFCookieName    = "go_auth_csrf"
	CSRFHeaderName    = "X-CSRF-Token"

	AccessTokenPrefix  = "gat_"
	RefreshTokenPrefix = "grt_"
	CSRFTokenPrefix    = "csrf_"

	RevocationReasonExplicit      = "explicit_revoke"
	RevocationReasonRefreshReplay = "refresh_replay"
	RevocationReasonOperator      = "operator_revoke"

	EventTypeRefreshTokenReplay = "refresh_token_replay"
)

var (
	ErrRefreshTokenInvalid = errors.New("refresh token invalid")
	ErrRefreshTokenReplay  = errors.New("refresh token replay")
	ErrUserDisabled        = errors.New("user disabled")
)

// A ProviderUser is the external identity linked to a local user.
type ProviderUser struct {
	Provider string
	ID       string
	Login    string
	Name     string
	Email    string
}

// A Login contains the records created after a successful OAuth callback.
type Login struct {
	UserID        string
	AccountID     string
	SessionID     string
	AccessTokenID string

	ProviderUser ProviderUser

	RefreshTokenHash []byte
	CSRFTokenHash    []byte
	AccessTokenHash  []byte

	CreatedAt        time.Time
	AccessTokenUntil time.Time
	RefreshUntil     time.Time
}

// A LoginResult identifies the local session created for a login.
type LoginResult struct {
	UserID        string
	SessionID     string
	AccessTokenID string
}

// A RefreshRotation contains the durable state transition for a refresh request.
type RefreshRotation struct {
	RefreshTokenHash     []byte
	CSRFTokenHash        []byte
	NextRefreshTokenHash []byte
	AccessTokenHash      []byte

	AccessTokenID    string
	Now              time.Time
	AccessTokenUntil time.Time
}

// A RefreshRotationResult identifies the rotated session.
type RefreshRotationResult struct {
	UserID           string
	SessionID        string
	AccessTokenID    string
	AccessTokenUntil time.Time
	RefreshUntil     time.Time
}

// A RefreshRevocation contains the durable state transition for logout.
type RefreshRevocation struct {
	RefreshTokenHash []byte
	CSRFTokenHash    []byte
	Now              time.Time
	Reason           string
}

// An AccessTokenValidation is the safe result of validating an access token.
type AccessTokenValidation struct {
	Active bool

	UserID        string
	SessionID     string
	AccessTokenID string
	ExpiresAt     time.Time
}

// BrowserTokens are the credential values sent to a browser session.
type BrowserTokens struct {
	Access  string
	Refresh string
	CSRF    string
}

// AccessRefreshTokens are the new bearer values issued during refresh.
type AccessRefreshTokens struct {
	Access  string
	Refresh string
}

// LoginIDs are local identifiers allocated for a new token session.
type LoginIDs struct {
	UserID        string
	AccountID     string
	SessionID     string
	AccessTokenID string
}

// IssueBrowserTokens returns access, refresh, and CSRF values for a browser session.
func IssueBrowserTokens() (BrowserTokens, error) {
	access, err := token(AccessTokenPrefix)
	if err != nil {
		return BrowserTokens{}, err
	}
	refresh, err := token(RefreshTokenPrefix)
	if err != nil {
		return BrowserTokens{}, err
	}
	csrf, err := token(CSRFTokenPrefix)
	if err != nil {
		return BrowserTokens{}, err
	}
	return BrowserTokens{Access: access, Refresh: refresh, CSRF: csrf}, nil
}

// IssueAccessRefreshTokens returns a fresh access token and refresh token.
func IssueAccessRefreshTokens() (AccessRefreshTokens, error) {
	access, err := token(AccessTokenPrefix)
	if err != nil {
		return AccessRefreshTokens{}, err
	}
	refresh, err := token(RefreshTokenPrefix)
	if err != nil {
		return AccessRefreshTokens{}, err
	}
	return AccessRefreshTokens{Access: access, Refresh: refresh}, nil
}

// NewLoginIDs returns local IDs for a new user account and token session.
func NewLoginIDs() (LoginIDs, error) {
	userID, err := RandomID("usr")
	if err != nil {
		return LoginIDs{}, err
	}
	accountID, err := RandomID("acct")
	if err != nil {
		return LoginIDs{}, err
	}
	sessionID, err := RandomID("ses")
	if err != nil {
		return LoginIDs{}, err
	}
	accessTokenID, err := NewAccessTokenID()
	if err != nil {
		return LoginIDs{}, err
	}
	return LoginIDs{
		UserID:        userID,
		AccountID:     accountID,
		SessionID:     sessionID,
		AccessTokenID: accessTokenID,
	}, nil
}

// NewAccessTokenID returns a local access-token identifier.
func NewAccessTokenID() (string, error) {
	return RandomID("atk")
}

// NewEventID returns a local session-event identifier.
func NewEventID() (string, error) {
	return RandomID("evt")
}

// RandomID returns a local ID with prefix and URL-safe random suffix.
func RandomID(prefix string) (string, error) {
	value, err := secret.NewURL(16)
	if err != nil {
		return "", err
	}
	return prefix + "_" + value, nil
}

// HasAccessTokenPrefix reports whether token has the access-token prefix.
func HasAccessTokenPrefix(token string) bool {
	return strings.HasPrefix(token, AccessTokenPrefix)
}

// HasRefreshTokenPrefix reports whether token has the refresh-token prefix.
func HasRefreshTokenPrefix(token string) bool {
	return strings.HasPrefix(token, RefreshTokenPrefix)
}

// HasCSRFTokenPrefix reports whether token has the CSRF-token prefix.
func HasCSRFTokenPrefix(token string) bool {
	return strings.HasPrefix(token, CSRFTokenPrefix)
}

func token(prefix string) (string, error) {
	value, err := secret.NewURL(32)
	if err != nil {
		return "", err
	}
	return prefix + value, nil
}
