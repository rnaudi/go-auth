// Package secret creates and hashes high-entropy secret values.
package secret

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
)

// NewURL returns n bytes of cryptographic randomness encoded for URL use.
func NewURL(n int) (string, error) {
	if n <= 0 {
		return "", fmt.Errorf("random byte count must be positive")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", fmt.Errorf("read random value: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Hash returns a fixed-size lookup hash for a high-entropy secret value.
func Hash(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	out := make([]byte, sha256.Size)
	copy(out, sum[:])
	return out
}
