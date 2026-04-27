// Package config loads runtime configuration for go-auth.
package config

import (
	"fmt"
	"strings"
)

// DefaultAddr is the address used when GO_AUTH_ADDR is unset.
const DefaultAddr = ":8080"

// A Config contains runtime settings safe to pass across package boundaries.
type Config struct {
	Addr string
}

// Load reads runtime configuration from lookup.
func Load(lookup func(string) (string, bool)) (Config, error) {
	addr := DefaultAddr
	if value, ok := lookup("GO_AUTH_ADDR"); ok {
		if strings.TrimSpace(value) == "" {
			return Config{}, fmt.Errorf("GO_AUTH_ADDR must not be empty")
		}
		addr = value
	}

	return Config{Addr: addr}, nil
}
