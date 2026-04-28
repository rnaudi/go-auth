// Package httpserver exposes the go-auth HTTP service boundary.
package httpserver

import (
	"net/http"

	"github.com/rnaudi/go-auth/internal/auth"
)

// Config contains dependencies for HTTP routing.
type Config struct {
	Auth *auth.Service
}

// New returns the go-auth HTTP handler.
func New(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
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
