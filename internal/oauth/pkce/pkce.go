// Package pkce implements PKCE verifier and challenge primitives.
package pkce

import (
	"crypto/sha256"
	"encoding/base64"

	"github.com/rnaudi/go-auth/internal/secret"
)

// NewVerifier returns a URL-safe PKCE code verifier.
func NewVerifier() (string, error) {
	return secret.NewURL(32)
}

// Challenge returns the S256 code challenge for verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
