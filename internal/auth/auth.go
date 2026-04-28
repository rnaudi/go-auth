// Package auth implements the go-auth browser OAuth flow.
package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultOAuthFlowTTL    = 10 * time.Minute
	DefaultAccessTokenTTL  = 15 * time.Minute
	MaxAccessTokenTTL      = time.Hour
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour

	AccessCookieName  = "go_auth_access"
	RefreshCookieName = "go_auth_refresh"
	CSRFCookieName    = "go_auth_csrf"
	CSRFHeaderName    = "X-CSRF-Token"

	GitHubAuthURL  = "https://github.com/login/oauth/authorize"
	GitHubTokenURL = "https://github.com/login/oauth/access_token"
	GitHubUserURL  = "https://api.github.com/user"
	GitHubScope    = "read:user"

	RevocationReasonExplicit      = "explicit_revoke"
	RevocationReasonRefreshReplay = "refresh_replay"

	providerGitHub = "github"
)

var (
	ErrOAuthFlowNotFound = errors.New("oauth flow not found")
	ErrOAuthFlowConsumed = errors.New("oauth flow consumed")
	ErrOAuthFlowExpired  = errors.New("oauth flow expired")

	ErrRefreshTokenInvalid = errors.New("refresh token invalid")
	ErrRefreshTokenReplay  = errors.New("refresh token replay")
)

// A Store persists OAuth and token-session state.
type Store interface {
	CreateOAuthFlow(context.Context, OAuthFlow) error
	ConsumeOAuthFlow(context.Context, string, []byte, time.Time) (OAuthFlow, error)
	CreateLoginSession(context.Context, LoginSession) (LoginSessionResult, error)
	RotateRefreshToken(context.Context, RefreshRotation) (RefreshRotationResult, error)
	RevokeRefreshToken(context.Context, RefreshRevocation) error
	ValidateAccessToken(context.Context, []byte, time.Time) (AccessTokenValidation, error)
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

	github githubClient

	oauthFlowTTL    time.Duration
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	now             func() time.Time
}

// OAuthFlow is a durable in-progress OAuth authorization attempt.
type OAuthFlow struct {
	ID                 string
	Provider           string
	StateHash          []byte
	CodeVerifierSecret []byte
	RedirectTarget     string
	CreatedAt          time.Time
	ExpiresAt          time.Time
}

// GitHubUser is the provider identity used to create local identity.
type GitHubUser struct {
	ID    string
	Login string
	Name  string
	Email string
}

// LoginSession contains the records created after a successful OAuth callback.
type LoginSession struct {
	UserID        string
	AccountID     string
	SessionID     string
	AccessTokenID string

	GitHubUser GitHubUser

	RefreshTokenHash []byte
	CSRFTokenHash    []byte
	AccessTokenHash  []byte

	CreatedAt        time.Time
	AccessTokenUntil time.Time
	RefreshUntil     time.Time
}

// LoginSessionResult identifies the local session created for a login.
type LoginSessionResult struct {
	UserID        string
	SessionID     string
	AccessTokenID string
}

// RefreshRotation contains the durable state transition for a refresh request.
type RefreshRotation struct {
	RefreshTokenHash     []byte
	CSRFTokenHash        []byte
	NextRefreshTokenHash []byte
	AccessTokenHash      []byte

	AccessTokenID    string
	Now              time.Time
	AccessTokenUntil time.Time
}

// RefreshRotationResult identifies the rotated session.
type RefreshRotationResult struct {
	UserID           string
	SessionID        string
	AccessTokenID    string
	AccessTokenUntil time.Time
	RefreshUntil     time.Time
}

// RefreshRevocation contains the durable state transition for logout.
type RefreshRevocation struct {
	RefreshTokenHash []byte
	CSRFTokenHash    []byte
	Now              time.Time
	Reason           string
}

// AccessTokenValidation is the safe result of validating an access token.
type AccessTokenValidation struct {
	Active bool

	UserID        string
	SessionID     string
	AccessTokenID string
	ExpiresAt     time.Time
}

type githubClient struct {
	httpClient   *http.Client
	clientID     string
	clientSecret string
	authURL      string
	tokenURL     string
	userURL      string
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

	clientID := strings.TrimSpace(cfg.GitHubClientID)
	if clientID == "" {
		return nil, fmt.Errorf("github client ID is required")
	}
	clientSecret := strings.TrimSpace(cfg.GitHubClientSecret)
	if clientSecret == "" {
		return nil, fmt.Errorf("github client secret is required")
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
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

	authURL := stringOrDefault(cfg.GitHubAuthURL, GitHubAuthURL)
	tokenURL := stringOrDefault(cfg.GitHubTokenURL, GitHubTokenURL)
	userURL := stringOrDefault(cfg.GitHubUserURL, GitHubUserURL)
	if err := validateAbsoluteURL("github auth url", authURL); err != nil {
		return nil, err
	}
	if err := validateAbsoluteURL("github token url", tokenURL); err != nil {
		return nil, err
	}
	if err := validateAbsoluteURL("github user url", userURL); err != nil {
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
		github: githubClient{
			httpClient:   httpClient,
			clientID:     clientID,
			clientSecret: clientSecret,
			authURL:      authURL,
			tokenURL:     tokenURL,
			userURL:      userURL,
		},
	}, nil
}

// HandleGitHubStart starts a GitHub OAuth authorization flow.
func (s *Service) HandleGitHubStart(w http.ResponseWriter, r *http.Request) {
	target, err := validateRedirectTarget(r.URL.Query().Get("redirect_uri"))
	if err != nil {
		writeSafeError(w, http.StatusBadRequest)
		return
	}

	state, err := randomValue(32)
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	verifier, err := randomValue(32)
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	secret, err := s.seal([]byte(verifier))
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	now := s.now()
	flow := OAuthFlow{
		Provider:           providerGitHub,
		StateHash:          HashSecret(state),
		CodeVerifierSecret: secret,
		RedirectTarget:     target,
		CreatedAt:          now,
		ExpiresAt:          now.Add(s.oauthFlowTTL),
	}
	flow.ID, err = randomID("flow")
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	if err := s.store.CreateOAuthFlow(r.Context(), flow); err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	redirect(w, s.github.authorizeURL(s.callbackURL(), state, codeChallenge(verifier)))
}

// HandleGitHubCallback completes a GitHub OAuth authorization flow.
func (s *Service) HandleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	if code == "" || state == "" {
		writeSafeError(w, http.StatusBadRequest)
		return
	}

	flow, err := s.store.ConsumeOAuthFlow(r.Context(), providerGitHub, HashSecret(state), s.now())
	if err != nil {
		writeSafeError(w, http.StatusBadRequest)
		return
	}
	verifier, err := s.open(flow.CodeVerifierSecret)
	if err != nil {
		writeSafeError(w, http.StatusBadRequest)
		return
	}

	providerToken, err := s.github.exchangeCode(r.Context(), s.callbackURL(), code, string(verifier))
	if err != nil {
		writeSafeError(w, http.StatusBadGateway)
		return
	}
	user, err := s.github.user(r.Context(), providerToken)
	if err != nil {
		writeSafeError(w, http.StatusBadGateway)
		return
	}

	accessToken, refreshToken, csrfToken, err := issueBrowserSecrets()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	now := s.now()
	userID, accountID, sessionID, accessTokenID, err := newLoginIDs()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	session := LoginSession{
		UserID:           userID,
		AccountID:        accountID,
		SessionID:        sessionID,
		AccessTokenID:    accessTokenID,
		GitHubUser:       user,
		RefreshTokenHash: HashSecret(refreshToken),
		CSRFTokenHash:    HashSecret(csrfToken),
		AccessTokenHash:  HashSecret(accessToken),
		CreatedAt:        now,
		AccessTokenUntil: now.Add(s.accessTokenTTL),
		RefreshUntil:     now.Add(s.refreshTokenTTL),
	}
	if _, err := s.store.CreateLoginSession(r.Context(), session); err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	s.setLoginCookies(w, accessToken, refreshToken, csrfToken, session.AccessTokenUntil, session.RefreshUntil, now)
	redirect(w, flow.RedirectTarget)
}

// HandleTokenRefresh rotates the current browser refresh token.
func (s *Service) HandleTokenRefresh(w http.ResponseWriter, r *http.Request) {
	refreshToken, ok := cookieValue(r, RefreshCookieName)
	if !ok || !strings.HasPrefix(refreshToken, "grt_") {
		writeSafeError(w, http.StatusUnauthorized)
		return
	}
	csrfToken, ok := validCSRFProof(r)
	if !ok {
		writeSafeError(w, http.StatusForbidden)
		return
	}

	accessToken, nextRefreshToken, err := issueAccessRefreshSecrets()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}
	accessTokenID, err := randomID("atk")
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	now := s.now()
	result, err := s.store.RotateRefreshToken(r.Context(), RefreshRotation{
		RefreshTokenHash:     HashSecret(refreshToken),
		CSRFTokenHash:        HashSecret(csrfToken),
		NextRefreshTokenHash: HashSecret(nextRefreshToken),
		AccessTokenHash:      HashSecret(accessToken),
		AccessTokenID:        accessTokenID,
		Now:                  now,
		AccessTokenUntil:     now.Add(s.accessTokenTTL),
	})
	if err != nil {
		if errors.Is(err, ErrRefreshTokenInvalid) || errors.Is(err, ErrRefreshTokenReplay) {
			s.clearLoginCookies(w)
			writeSafeError(w, http.StatusUnauthorized)
			return
		}
		writeSafeError(w, http.StatusInternalServerError)
		return
	}

	s.setLoginCookies(w, accessToken, nextRefreshToken, csrfToken, result.AccessTokenUntil, result.RefreshUntil, now)
	w.WriteHeader(http.StatusNoContent)
}

// HandleTokenRevoke revokes the current browser token session.
func (s *Service) HandleTokenRevoke(w http.ResponseWriter, r *http.Request) {
	refreshToken, ok := cookieValue(r, RefreshCookieName)
	if ok {
		csrfToken, valid := validCSRFProof(r)
		if !valid {
			writeSafeError(w, http.StatusForbidden)
			return
		}

		err := s.store.RevokeRefreshToken(r.Context(), RefreshRevocation{
			RefreshTokenHash: HashSecret(refreshToken),
			CSRFTokenHash:    HashSecret(csrfToken),
			Now:              s.now(),
			Reason:           RevocationReasonExplicit,
		})
		if err != nil && !errors.Is(err, ErrRefreshTokenInvalid) {
			writeSafeError(w, http.StatusInternalServerError)
			return
		}
	}

	s.clearLoginCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

// ValidateAccessToken validates an opaque access token through go-auth state.
func (s *Service) ValidateAccessToken(ctx context.Context, token string) (AccessTokenValidation, error) {
	if !strings.HasPrefix(token, "gat_") {
		return AccessTokenValidation{}, nil
	}
	return s.store.ValidateAccessToken(ctx, HashSecret(token), s.now())
}

func (s *Service) callbackURL() string {
	return s.publicOrigin + "/oauth/github/callback"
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
		Name:     AccessCookieName,
		Value:    accessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  accessUntil,
		MaxAge:   cookieMaxAge(now, accessUntil),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    refreshToken,
		Path:     "/oauth/token",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  refreshUntil,
		MaxAge:   cookieMaxAge(now, refreshUntil),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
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
		{Name: AccessCookieName, Path: "/", HttpOnly: true},
		{Name: RefreshCookieName, Path: "/oauth/token", HttpOnly: true},
		{Name: CSRFCookieName, Path: "/"},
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

func (g githubClient) authorizeURL(callbackURL, state, challenge string) string {
	u, _ := url.Parse(g.authURL)
	q := u.Query()
	q.Set("client_id", g.clientID)
	q.Set("redirect_uri", callbackURL)
	q.Set("scope", GitHubScope)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String()
}

func (g githubClient) exchangeCode(ctx context.Context, callbackURL, code, verifier string) (string, error) {
	form := url.Values{}
	form.Set("client_id", g.clientID)
	form.Set("client_secret", g.clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", callbackURL)
	form.Set("code_verifier", verifier)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("create github token request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := g.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("exchange github code: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("exchange github code: status %d", res.StatusCode)
	}

	var body struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return "", fmt.Errorf("decode github token response: %w", err)
	}
	if body.AccessToken == "" {
		return "", fmt.Errorf("github token response missing access token")
	}
	return body.AccessToken, nil
}

func (g githubClient) user(ctx context.Context, token string) (GitHubUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.userURL, nil)
	if err != nil {
		return GitHubUser{}, fmt.Errorf("create github user request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	res, err := g.httpClient.Do(req)
	if err != nil {
		return GitHubUser{}, fmt.Errorf("fetch github user: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return GitHubUser{}, fmt.Errorf("fetch github user: status %d", res.StatusCode)
	}

	var body struct {
		ID    int64   `json:"id"`
		Login string  `json:"login"`
		Name  string  `json:"name"`
		Email *string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return GitHubUser{}, fmt.Errorf("decode github user response: %w", err)
	}
	if body.ID <= 0 {
		return GitHubUser{}, fmt.Errorf("github user response missing id")
	}
	user := GitHubUser{
		ID:    fmt.Sprintf("%d", body.ID),
		Login: body.Login,
		Name:  body.Name,
	}
	if body.Email != nil {
		user.Email = *body.Email
	}
	if user.Name == "" {
		user.Name = user.Login
	}
	return user, nil
}

func issueBrowserSecrets() (accessToken, refreshToken, csrfToken string, err error) {
	accessToken, err = randomValue(32)
	if err != nil {
		return "", "", "", err
	}
	refreshToken, err = randomValue(32)
	if err != nil {
		return "", "", "", err
	}
	csrfToken, err = randomValue(32)
	if err != nil {
		return "", "", "", err
	}
	return "gat_" + accessToken, "grt_" + refreshToken, "csrf_" + csrfToken, nil
}

func issueAccessRefreshSecrets() (accessToken, refreshToken string, err error) {
	accessToken, err = randomValue(32)
	if err != nil {
		return "", "", err
	}
	refreshToken, err = randomValue(32)
	if err != nil {
		return "", "", err
	}
	return "gat_" + accessToken, "grt_" + refreshToken, nil
}

func newLoginIDs() (userID, accountID, sessionID, accessTokenID string, err error) {
	userID, err = randomID("usr")
	if err != nil {
		return "", "", "", "", err
	}
	accountID, err = randomID("acct")
	if err != nil {
		return "", "", "", "", err
	}
	sessionID, err = randomID("ses")
	if err != nil {
		return "", "", "", "", err
	}
	accessTokenID, err = randomID("atk")
	if err != nil {
		return "", "", "", "", err
	}
	return userID, accountID, sessionID, accessTokenID, nil
}

func randomID(prefix string) (string, error) {
	value, err := randomValue(16)
	if err != nil {
		return "", err
	}
	return prefix + "_" + value, nil
}

func randomValue(n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", fmt.Errorf("read random value: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashSecret returns a fixed-size lookup hash for high-entropy secret values.
func HashSecret(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	out := make([]byte, sha256.Size)
	copy(out, sum[:])
	return out
}

func validCSRFProof(r *http.Request) (string, bool) {
	csrfToken, ok := cookieValue(r, CSRFCookieName)
	if !ok || !strings.HasPrefix(csrfToken, "csrf_") {
		return "", false
	}
	header := r.Header.Get(CSRFHeaderName)
	if header == "" || subtle.ConstantTimeCompare([]byte(csrfToken), []byte(header)) != 1 {
		return "", false
	}
	return csrfToken, true
}

func cookieValue(r *http.Request, name string) (string, bool) {
	cookie, err := r.Cookie(name)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func codeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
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

func validateAbsoluteURL(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s must use http or https", name)
	}
	if u.Host == "" {
		return fmt.Errorf("%s must include host", name)
	}
	return nil
}

func durationOrDefault(value, fallback time.Duration) time.Duration {
	if value == 0 {
		return fallback
	}
	return value
}

func stringOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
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
