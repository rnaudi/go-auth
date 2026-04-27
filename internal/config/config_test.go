package config

import "testing"

func TestLoadUsesDefaultAddr(t *testing.T) {
	cfg, err := Load(func(string) (string, bool) {
		return "", false
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.Addr, DefaultAddr; got != want {
		t.Fatalf("Addr = %q, want %q", got, want)
	}
}

func TestLoadUsesConfiguredAddr(t *testing.T) {
	cfg, err := Load(func(name string) (string, bool) {
		if name != "GO_AUTH_ADDR" {
			t.Fatalf("lookup name = %q, want GO_AUTH_ADDR", name)
		}
		return "127.0.0.1:0", true
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if got, want := cfg.Addr, "127.0.0.1:0"; got != want {
		t.Fatalf("Addr = %q, want %q", got, want)
	}
}

func TestLoadRejectsEmptyConfiguredAddr(t *testing.T) {
	secret := "  "

	_, err := Load(func(string) (string, bool) {
		return secret, true
	})
	if err == nil {
		t.Fatal("Load() error = nil, want non-nil")
	}

	if got, want := err.Error(), "GO_AUTH_ADDR must not be empty"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}
