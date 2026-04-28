// Package oauth defines provider-neutral OAuth flow state.
package oauth

import (
	"errors"
	"time"

	"github.com/rnaudi/go-auth/internal/secret"
)

const ProviderGitHub = "github"

var (
	ErrFlowNotFound = errors.New("oauth flow not found")
	ErrFlowConsumed = errors.New("oauth flow consumed")
	ErrFlowExpired  = errors.New("oauth flow expired")
)

// A Flow is a durable in-progress OAuth authorization attempt.
type Flow struct {
	ID                 string
	Provider           string
	StateHash          []byte
	CodeVerifierSecret []byte
	RedirectTarget     string
	CreatedAt          time.Time
	ExpiresAt          time.Time
}

// NewState returns a URL-safe OAuth state value.
func NewState() (string, error) {
	return secret.NewURL(32)
}
