// Package config loads runtime configuration for go-auth.
package config

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/rnaudi/go-auth/internal/secret"
)

// DefaultAddr is the address used when GO_AUTH_ADDR is unset.
const DefaultAddr = ":8080"

// A Config contains runtime settings safe to pass across package boundaries.
type Config struct {
	Addr               string
	DatabasePath       string
	PublicOrigin       string
	GitHubClientID     string
	GitHubClientSecret string
	EncryptionKey      []byte
	ServiceTokenHash   []byte
	CookieSecure       bool
}

// StorageConfig contains settings needed for storage-only commands.
type StorageConfig struct {
	DatabasePath string
}

// Load reads runtime configuration from lookup.
func Load(lookup func(string) (string, bool)) (Config, error) {
	addr := DefaultAddr
	if value, ok := lookup("GO_AUTH_ADDR"); ok {
		value = strings.TrimSpace(value)
		if value == "" {
			return Config{}, fmt.Errorf("GO_AUTH_ADDR must not be empty")
		}
		addr = value
	}

	dbPath, err := required(lookup, "GO_AUTH_DATABASE_PATH")
	if err != nil {
		return Config{}, err
	}
	publicOrigin, err := required(lookup, "GO_AUTH_PUBLIC_ORIGIN")
	if err != nil {
		return Config{}, err
	}
	publicOrigin, err = normalizeOrigin(publicOrigin)
	if err != nil {
		return Config{}, err
	}
	clientID, err := required(lookup, "GO_AUTH_GITHUB_CLIENT_ID")
	if err != nil {
		return Config{}, err
	}
	clientSecret, err := required(lookup, "GO_AUTH_GITHUB_CLIENT_SECRET")
	if err != nil {
		return Config{}, err
	}
	key, err := encryptionKey(lookup)
	if err != nil {
		return Config{}, err
	}
	serviceTokenHash, err := optionalSecretHash(lookup, "GO_AUTH_SERVICE_TOKEN")
	if err != nil {
		return Config{}, err
	}
	cookieSecure, err := optionalBool(lookup, "GO_AUTH_COOKIE_SECURE", true)
	if err != nil {
		return Config{}, err
	}
	if !cookieSecure && !localHTTPOrigin(publicOrigin) {
		return Config{}, fmt.Errorf("GO_AUTH_COOKIE_SECURE=false requires GO_AUTH_PUBLIC_ORIGIN to use http localhost or loopback")
	}

	return Config{
		Addr:               addr,
		DatabasePath:       dbPath,
		PublicOrigin:       publicOrigin,
		GitHubClientID:     clientID,
		GitHubClientSecret: clientSecret,
		EncryptionKey:      key,
		ServiceTokenHash:   serviceTokenHash,
		CookieSecure:       cookieSecure,
	}, nil
}

// LoadStorage reads runtime configuration for storage-only commands.
func LoadStorage(lookup func(string) (string, bool)) (StorageConfig, error) {
	dbPath, err := required(lookup, "GO_AUTH_DATABASE_PATH")
	if err != nil {
		return StorageConfig{}, err
	}
	return StorageConfig{DatabasePath: dbPath}, nil
}

func required(lookup func(string) (string, bool), name string) (string, error) {
	value, ok := lookup(name)
	if !ok || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s must be set", name)
	}
	return strings.TrimSpace(value), nil
}

func encryptionKey(lookup func(string) (string, bool)) ([]byte, error) {
	value, err := required(lookup, "GO_AUTH_ENCRYPTION_KEY")
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("GO_AUTH_ENCRYPTION_KEY must be base64 encoded")
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("GO_AUTH_ENCRYPTION_KEY must decode to 32 bytes")
	}
	out := make([]byte, len(key))
	copy(out, key)
	return out, nil
}

func optionalSecretHash(lookup func(string) (string, bool), name string) ([]byte, error) {
	value, ok := lookup(name)
	if !ok {
		return nil, nil
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("%s must not be empty", name)
	}
	return secret.Hash(value), nil
}

func optionalBool(lookup func(string) (string, bool), name string, fallback bool) (bool, error) {
	value, ok := lookup(name)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", name)
	}
	return parsed, nil
}

func localHTTPOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func normalizeOrigin(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("GO_AUTH_PUBLIC_ORIGIN must be a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("GO_AUTH_PUBLIC_ORIGIN must use http or https")
	}
	if u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("GO_AUTH_PUBLIC_ORIGIN must include only scheme and host")
	}
	return u.String(), nil
}
