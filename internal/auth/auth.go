// Package auth implements the go-auth browser OAuth flow.
package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/rnaudi/go-auth/internal/auth/github"
	"github.com/rnaudi/go-auth/internal/secret"
	"github.com/rnaudi/go-auth/internal/session"
)

const (
	DefaultOAuthFlowTTL    = 10 * time.Minute
	DefaultAccessTokenTTL  = 15 * time.Minute
	MaxAccessTokenTTL      = time.Hour
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour
)

// A Store persists OAuth and token-session state.
type Store interface {
	CreateOAuthFlow(context.Context, Flow) error
	ConsumeOAuthFlow(context.Context, string, []byte, time.Time) (Flow, error)
	CreateLoginSession(context.Context, session.Login) (session.LoginResult, error)
	RotateRefreshToken(context.Context, session.RefreshRotation) (session.RefreshRotationResult, error)
	RevokeRefreshToken(context.Context, session.RefreshRevocation) error
	ValidateAccessToken(context.Context, []byte, time.Time) (session.AccessTokenValidation, error)
}

// Config contains auth runtime settings.
type Config struct {
	Store Store

	PublicOrigin  string
	EncryptionKey []byte
	CookieSecure  bool

	GitHubClientID     string
	GitHubClientSecret string
	GitHubAuthURL      string
	GitHubTokenURL     string
	GitHubUserURL      string

	OAuthFlowTTL    time.Duration
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	HTTPClient *http.Client
	Now        func() time.Time
}

// Service handles browser OAuth requests.
type Service struct {
	store Store

	publicOrigin string
	cookieSecure bool
	aead         cipher.AEAD

	github *github.Client

	oauthFlowTTL    time.Duration
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	now             func() time.Time
}

// New validates cfg and returns an auth service.
func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("auth store is required")
	}

	origin, err := normalizeOrigin(cfg.PublicOrigin)
	if err != nil {
		return nil, err
	}
	if !cfg.CookieSecure && !localHTTPOrigin(origin) {
		return nil, fmt.Errorf("auth cookie secure false requires public origin to use http localhost or loopback")
	}
	if len(cfg.EncryptionKey) != 32 {
		return nil, fmt.Errorf("auth encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("create auth cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create auth cipher mode: %w", err)
	}

	now := cfg.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	oauthFlowTTL := durationOrDefault(cfg.OAuthFlowTTL, DefaultOAuthFlowTTL)
	accessTokenTTL := durationOrDefault(cfg.AccessTokenTTL, DefaultAccessTokenTTL)
	refreshTokenTTL := durationOrDefault(cfg.RefreshTokenTTL, DefaultRefreshTokenTTL)
	if oauthFlowTTL <= 0 {
		return nil, fmt.Errorf("oauth flow ttl must be positive")
	}
	if accessTokenTTL <= 0 {
		return nil, fmt.Errorf("access token ttl must be positive")
	}
	if accessTokenTTL > MaxAccessTokenTTL {
		return nil, fmt.Errorf("access token ttl must not exceed %s", MaxAccessTokenTTL)
	}
	if refreshTokenTTL <= 0 {
		return nil, fmt.Errorf("refresh token ttl must be positive")
	}

	githubClient, err := github.New(github.Config{
		ClientID:     cfg.GitHubClientID,
		ClientSecret: cfg.GitHubClientSecret,
		AuthURL:      cfg.GitHubAuthURL,
		TokenURL:     cfg.GitHubTokenURL,
		UserURL:      cfg.GitHubUserURL,
		HTTPClient:   cfg.HTTPClient,
	})
	if err != nil {
		return nil, err
	}

	return &Service{
		store:           cfg.Store,
		publicOrigin:    origin,
		cookieSecure:    cfg.CookieSecure,
		aead:            aead,
		oauthFlowTTL:    oauthFlowTTL,
		accessTokenTTL:  accessTokenTTL,
		refreshTokenTTL: refreshTokenTTL,
		now:             now,
		github:          githubClient,
	}, nil
}

// HandleGitHubLogin starts a GitHub browser login flow.
func (s *Service) HandleGitHubLogin(w http.ResponseWriter, r *http.Request) {
	target, err := validateRedirectTarget(r.URL.Query().Get("redirect_uri"))
	if err != nil {
		writeSafeError(w, http.StatusBadRequest)
		return
	}

	state, err := newOAuthState()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	verifier, err := newPKCEVerifier()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	verifierSecret, err := s.seal([]byte(verifier))
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	now := s.now()
	flow := Flow{
		Provider:           ProviderGitHub,
		StateHash:          secret.Hash(state),
		CodeVerifierSecret: verifierSecret,
		RedirectTarget:     target,
		CreatedAt:          now,
		ExpiresAt:          now.Add(s.oauthFlowTTL),
	}
	flow.ID, err = session.RandomID("flow")
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	if err := s.store.CreateOAuthFlow(r.Context(), flow); err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	redirect(w, s.github.AuthCodeURL(s.callbackURL(), state, codeChallenge(verifier)))
}

// HandleGitHubCallback completes a GitHub OAuth authorization flow.
func (s *Service) HandleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	if code == "" || state == "" {
		writeSafeError(w, http.StatusBadRequest)
		return
	}

	flow, err := s.store.ConsumeOAuthFlow(r.Context(), ProviderGitHub, secret.Hash(state), s.now())
	if err != nil {
		writeSafeError(w, http.StatusBadRequest)
		return
	}
	verifier, err := s.open(flow.CodeVerifierSecret)
	if err != nil {
		writeSafeError(w, http.StatusBadRequest)
		return
	}

	providerToken, err := s.github.ExchangeCode(r.Context(), s.callbackURL(), code, string(verifier))
	if err != nil {
		writeSafeError(w, http.StatusBadGateway)
		return
	}
	user, err := s.github.User(r.Context(), providerToken)
	if err != nil {
		writeSafeError(w, http.StatusBadGateway)
		return
	}

	tokens, err := session.IssueBrowserTokens()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	now := s.now()
	ids, err := session.NewLoginIDs()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	login := session.Login{
		UserID:        ids.UserID,
		AccountID:     ids.AccountID,
		SessionID:     ids.SessionID,
		AccessTokenID: ids.AccessTokenID,
		ProviderUser: session.ProviderUser{
			Provider: ProviderGitHub,
			ID:       user.ID,
			Login:    user.Login,
			Name:     user.Name,
			Email:    user.Email,
		},
		RefreshTokenHash: secret.Hash(tokens.Refresh),
		CSRFTokenHash:    secret.Hash(tokens.CSRF),
		AccessTokenHash:  secret.Hash(tokens.Access),
		CreatedAt:        now,
		AccessTokenUntil: now.Add(s.accessTokenTTL),
		RefreshUntil:     now.Add(s.refreshTokenTTL),
	}
	if _, err := s.store.CreateLoginSession(r.Context(), login); err != nil {
		if errors.Is(err, session.ErrUserDisabled) {
			writeSafeError(w, http.StatusForbidden)
			return
		}
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	s.setLoginCookies(w, tokens.Access, tokens.Refresh, tokens.CSRF, login.AccessTokenUntil, login.RefreshUntil, now)
	redirect(w, flow.RedirectTarget)
}

// HandleSessionRefresh rotates the current browser refresh token.
func (s *Service) HandleSessionRefresh(w http.ResponseWriter, r *http.Request) {
	refreshToken, ok := cookieValue(r, session.RefreshCookieName)
	if !ok || !session.HasRefreshTokenPrefix(refreshToken) {
		writeSafeError(w, http.StatusUnauthorized)
		return
	}
	if !requestOriginAllowed(r, s.publicOrigin) {
		writeSafeError(w, http.StatusForbidden)
		return
	}
	csrfToken, ok := validCSRFProof(r)
	if !ok {
		writeSafeError(w, http.StatusForbidden)
		return
	}

	tokens, err := session.IssueAccessRefreshTokens()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	accessTokenID, err := session.NewAccessTokenID()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	now := s.now()
	result, err := s.store.RotateRefreshToken(r.Context(), session.RefreshRotation{
		RefreshTokenHash:     secret.Hash(refreshToken),
		CSRFTokenHash:        secret.Hash(csrfToken),
		NextRefreshTokenHash: secret.Hash(tokens.Refresh),
		AccessTokenHash:      secret.Hash(tokens.Access),
		AccessTokenID:        accessTokenID,
		Now:                  now,
		AccessTokenUntil:     now.Add(s.accessTokenTTL),
	})
	if err != nil {
		if errors.Is(err, session.ErrRefreshTokenInvalid) || errors.Is(err, session.ErrRefreshTokenReplay) {
			s.clearLoginCookies(w)
			writeSafeError(w, http.StatusUnauthorized)
			return
		}
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	s.setLoginCookies(w, tokens.Access, tokens.Refresh, csrfToken, result.AccessTokenUntil, result.RefreshUntil, now)
	w.WriteHeader(http.StatusNoContent)
}

// HandleSessionLogout clears the current browser session.
func (s *Service) HandleSessionLogout(w http.ResponseWriter, r *http.Request) {
	refreshToken, ok := cookieValue(r, session.RefreshCookieName)
	if ok {
		if !requestOriginAllowed(r, s.publicOrigin) {
			writeSafeError(w, http.StatusForbidden)
			return
		}
		csrfToken, valid := validCSRFProof(r)
		if !valid {
			writeSafeError(w, http.StatusForbidden)
			return
		}

		err := s.store.RevokeRefreshToken(r.Context(), session.RefreshRevocation{
			RefreshTokenHash: secret.Hash(refreshToken),
			CSRFTokenHash:    secret.Hash(csrfToken),
			Now:              s.now(),
			Reason:           session.RevocationReasonExplicit,
		})
		if err != nil && !errors.Is(err, session.ErrRefreshTokenInvalid) {
			writeSafeError(w, http.StatusInternalServerError)
			return
		}
	}

	s.clearLoginCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

// ValidateAccessToken validates an opaque access token through go-auth state.
func (s *Service) ValidateAccessToken(ctx context.Context, token string) (session.AccessTokenValidation, error) {
	if !session.HasAccessTokenPrefix(token) {
		return session.AccessTokenValidation{}, nil
	}
	return s.store.ValidateAccessToken(ctx, secret.Hash(token), s.now())
}

func (s *Service) callbackURL() string {
	return s.publicOrigin + "/login/github/callback"
}

func (s *Service) seal(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("read nonce: %w", err)
	}
	out := make([]byte, 0, len(nonce)+len(plaintext)+s.aead.Overhead())
	out = append(out, nonce...)
	out = s.aead.Seal(out, nonce, plaintext, nil)
	return out, nil
}

func (s *Service) open(secret []byte) ([]byte, error) {
	if len(secret) < s.aead.NonceSize() {
		return nil, fmt.Errorf("open secret: invalid size")
	}
	nonce := secret[:s.aead.NonceSize()]
	ciphertext := secret[s.aead.NonceSize():]
	plaintext, err := s.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("open secret: %w", err)
	}
	return plaintext, nil
}

func (s *Service) setLoginCookies(w http.ResponseWriter, accessToken, refreshToken, csrfToken string, accessUntil, refreshUntil, now time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     session.AccessCookieName,
		Value:    accessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  accessUntil,
		MaxAge:   cookieMaxAge(now, accessUntil),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     session.RefreshCookieName,
		Value:    refreshToken,
		Path:     "/session",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  refreshUntil,
		MaxAge:   cookieMaxAge(now, refreshUntil),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     session.CSRFCookieName,
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  refreshUntil,
		MaxAge:   cookieMaxAge(now, refreshUntil),
	})
}

func (s *Service) clearLoginCookies(w http.ResponseWriter) {
	for _, cookie := range []http.Cookie{
		{Name: session.AccessCookieName, Path: "/", HttpOnly: true},
		{Name: session.RefreshCookieName, Path: "/session", HttpOnly: true},
		{Name: session.CSRFCookieName, Path: "/"},
	} {
		cookie.Value = ""
		cookie.Secure = s.cookieSecure
		cookie.SameSite = http.SameSiteLaxMode
		cookie.Expires = time.Unix(0, 0).UTC()
		cookie.MaxAge = -1
		http.SetCookie(w, &cookie)
	}
}

func cookieMaxAge(now, expires time.Time) int {
	if !expires.After(now) {
		return -1
	}
	d := expires.Sub(now)
	if d < time.Second {
		return 1
	}
	return int(d.Seconds())
}

func validCSRFProof(r *http.Request) (string, bool) {
	csrfToken, ok := cookieValue(r, session.CSRFCookieName)
	if !ok || !session.HasCSRFTokenPrefix(csrfToken) {
		return "", false
	}
	header := r.Header.Get(session.CSRFHeaderName)
	if header == "" || subtle.ConstantTimeCompare([]byte(csrfToken), []byte(header)) != 1 {
		return "", false
	}
	return csrfToken, true
}

func requestOriginAllowed(r *http.Request, publicOrigin string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	got, err := normalizeOrigin(origin)
	return err == nil && got == publicOrigin
}

func cookieValue(r *http.Request, name string) (string, bool) {
	cookie, err := r.Cookie(name)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func validateRedirectTarget(raw string) (string, error) {
	if raw == "" {
		return "/", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse redirect target: %w", err)
	}
	if u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(raw, "//") {
		return "", fmt.Errorf("redirect target must be relative")
	}
	if u.Fragment != "" {
		return "", fmt.Errorf("redirect target must not include fragment")
	}
	return u.RequestURI(), nil
}

func normalizeOrigin(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", fmt.Errorf("public origin is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse public origin: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("public origin must use http or https")
	}
	if u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("public origin must include only scheme and host")
	}
	return u.String(), nil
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

func durationOrDefault(value, fallback time.Duration) time.Duration {
	if value == 0 {
		return fallback
	}
	return value
}

func writeSafeError(w http.ResponseWriter, status int) {
	http.Error(w, http.StatusText(status), status)
}

func redirect(w http.ResponseWriter, target string) {
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusFound)
}
