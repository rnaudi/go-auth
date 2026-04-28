package auth

import (
	"crypto/sha256"
	"encoding/base64"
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

func newOAuthState() (string, error) {
	return secret.NewURL(32)
}

func newPKCEVerifier() (string, error) {
	return secret.NewURL(32)
}

func codeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
