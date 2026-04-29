// Package httpserver exposes the go-auth HTTP service boundary.
package httpserver

import (
	"context"
	"net/http"

	"github.com/rnaudi/go-auth/internal/auth"
)

// Config contains dependencies for HTTP routing.
type Config struct {
	Auth  *auth.Service
	Ready func(context.Context) error
}

// New returns the go-auth HTTP handler.
func New(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(cfg))
	if cfg.Auth != nil {
		mux.HandleFunc("GET /login/github", cfg.Auth.HandleGitHubLogin)
		mux.HandleFunc("GET /login/github/callback", cfg.Auth.HandleGitHubCallback)
		mux.HandleFunc("POST /session/refresh", cfg.Auth.HandleSessionRefresh)
		mux.HandleFunc("DELETE /session", cfg.Auth.HandleSessionLogout)
	}
	return mux
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func handleReadyz(cfg Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !ready(r.Context(), cfg) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready\n"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	}
}

func ready(ctx context.Context, cfg Config) bool {
	if cfg.Auth == nil || cfg.Ready == nil {
		return false
	}
	if err := cfg.Ready(ctx); err != nil {
		return false
	}
	return true
}
