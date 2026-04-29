// Package httpserver exposes the go-auth HTTP service boundary.
package httpserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/secret"
	"github.com/rnaudi/go-auth/internal/session"
)

const maxAccessTokenValidateBody = 1 << 20

// Config contains dependencies for HTTP routing.
type Config struct {
	Auth             *auth.Service
	Ready            func(context.Context) error
	ServiceTokenHash []byte
}

// New returns the go-auth HTTP handler.
func New(cfg Config) http.Handler {
	serviceTokenHash := append([]byte(nil), cfg.ServiceTokenHash...)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(cfg))
	if cfg.Auth != nil {
		mux.HandleFunc("GET /login/github", cfg.Auth.HandleGitHubLogin)
		mux.HandleFunc("GET /login/github/callback", cfg.Auth.HandleGitHubCallback)
		if len(serviceTokenHash) != 0 {
			mux.HandleFunc("POST /access-token/validate", handleAccessTokenValidate(cfg.Auth, serviceTokenHash))
		}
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

type accessTokenValidateRequest struct {
	AccessToken string `json:"access_token"`
}

type accessTokenValidateResponse struct {
	Active        bool   `json:"active"`
	UserID        string `json:"user_id,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	AccessTokenID string `json:"access_token_id,omitempty"`
	ExpiresAt     string `json:"expires_at,omitempty"`
}

type accessTokenValidateError struct {
	Error string `json:"error"`
}

func handleAccessTokenValidate(service *auth.Service, serviceTokenHash []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !serviceAuthorized(r, serviceTokenHash) {
			writeAccessTokenValidateError(w, http.StatusUnauthorized)
			return
		}
		if !contentTypeJSON(r) {
			writeAccessTokenValidateError(w, http.StatusUnsupportedMediaType)
			return
		}

		var req accessTokenValidateRequest
		body := http.MaxBytesReader(w, r.Body, maxAccessTokenValidateBody)
		defer body.Close()
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				writeAccessTokenValidateError(w, http.StatusRequestEntityTooLarge)
				return
			}
			writeAccessTokenValidateError(w, http.StatusBadRequest)
			return
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			writeAccessTokenValidateError(w, http.StatusBadRequest)
			return
		}

		validation, err := service.ValidateAccessToken(r.Context(), req.AccessToken)
		if err != nil {
			writeAccessTokenValidateError(w, http.StatusInternalServerError)
			return
		}
		writeAccessTokenValidateResponse(w, validation)
	}
}

func contentTypeJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return false
	}
	return mediaType == "application/json"
}

func serviceAuthorized(r *http.Request, serviceTokenHash []byte) bool {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.Contains(token, " ") {
		return false
	}
	tokenHash := secret.Hash(token)
	return subtle.ConstantTimeCompare(tokenHash, serviceTokenHash) == 1
}

func writeAccessTokenValidateResponse(w http.ResponseWriter, validation session.AccessTokenValidation) {
	res := accessTokenValidateResponse{Active: validation.Active}
	if validation.Active {
		res.UserID = validation.UserID
		res.SessionID = validation.SessionID
		res.AccessTokenID = validation.AccessTokenID
		res.ExpiresAt = validation.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}

func writeAccessTokenValidateError(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(accessTokenValidateError{Error: http.StatusText(status)})
}
