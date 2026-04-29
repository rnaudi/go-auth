package httpserver

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/secret"
	"github.com/rnaudi/go-auth/internal/session"
	"github.com/rnaudi/go-auth/internal/storage/sqlite"
)

const testServiceToken = "test-service-token"

func TestGitHubOAuthLoginFlow(t *testing.T) {
	t.Parallel()

	provider := newFakeGitHub(t)
	defer provider.Close()

	path := filepath.Join(t.TempDir(), "go-auth.db")
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.Migrate(t.Context()); err != nil {
		store.Close()
		t.Fatalf("Migrate() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	})

	service, err := auth.New(auth.Config{
		Store:              store,
		PublicOrigin:       "https://auth.example.test",
		EncryptionKey:      []byte("0123456789abcdef0123456789abcdef"),
		CookieSecure:       true,
		GitHubClientID:     "test-client-id",
		GitHubClientSecret: "test-client-secret",
		GitHubAuthURL:      provider.URL + "/login/oauth/authorize",
		GitHubTokenURL:     provider.URL + "/login/oauth/access_token",
		GitHubUserURL:      provider.URL + "/user",
		HTTPClient:         provider.Client(),
	})
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}

	server := httptest.NewServer(New(Config{Auth: service}))
	t.Cleanup(server.Close)

	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	start := server.URL + "/login/github?redirect_uri=" + url.QueryEscape("/done?from=github")
	startRes, err := client.Get(start)
	if err != nil {
		t.Fatalf("GET start error = %v", err)
	}
	defer startRes.Body.Close()

	if got, want := startRes.StatusCode, http.StatusFound; got != want {
		t.Fatalf("start status = %d, want %d", got, want)
	}

	authURL, err := url.Parse(startRes.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse authorization redirect: %v", err)
	}
	query := authURL.Query()
	if got, want := authURL.Scheme+"://"+authURL.Host+authURL.Path, provider.URL+"/login/oauth/authorize"; got != want {
		t.Fatalf("authorization endpoint = %q, want %q", got, want)
	}
	if got, want := query.Get("client_id"), "test-client-id"; got != want {
		t.Fatalf("client_id = %q, want %q", got, want)
	}
	if got, want := query.Get("redirect_uri"), "https://auth.example.test/login/github/callback"; got != want {
		t.Fatalf("redirect_uri = %q, want %q", got, want)
	}
	if got, want := query.Get("code_challenge_method"), "S256"; got != want {
		t.Fatalf("code_challenge_method = %q, want %q", got, want)
	}
	if got := query.Get("code_verifier"); got != "" {
		t.Fatal("authorization redirect includes code_verifier")
	}

	state := query.Get("state")
	if state == "" {
		t.Fatal("authorization redirect state is empty")
	}
	provider.challenge = query.Get("code_challenge")
	provider.redirectURI = query.Get("redirect_uri")

	callback := server.URL + "/login/github/callback?code=test-code&state=" + url.QueryEscape(state)
	callbackRes, err := client.Get(callback)
	if err != nil {
		t.Fatalf("GET callback error = %v", err)
	}
	defer callbackRes.Body.Close()

	if got, want := callbackRes.StatusCode, http.StatusFound; got != want {
		t.Fatalf("callback status = %d, want %d", got, want)
	}
	if got, want := callbackRes.Header.Get("Location"), "/done?from=github"; got != want {
		t.Fatalf("callback location = %q, want %q", got, want)
	}

	cookies := callbackRes.Cookies()
	access := requiredCookie(t, cookies, session.AccessCookieName)
	refresh := requiredCookie(t, cookies, session.RefreshCookieName)
	csrf := requiredCookie(t, cookies, session.CSRFCookieName)
	assertCredentialCookie(t, access, "/", "gat_", true)
	assertCredentialCookie(t, refresh, "/session", "grt_", true)
	assertCSRFCookie(t, csrf, true)

	body, err := io.ReadAll(callbackRes.Body)
	if err != nil {
		t.Fatalf("read callback body: %v", err)
	}
	assertDoesNotContainTokenPrefix(t, string(body))
	assertDoesNotContainTokenPrefix(t, callbackRes.Header.Get("Location"))

	if got, want := provider.tokenRequests, 1; got != want {
		t.Fatalf("token request count = %d, want %d", got, want)
	}
	if got, want := provider.userRequests, 1; got != want {
		t.Fatalf("user request count = %d, want %d", got, want)
	}

	assertAuthRows(t, path, refresh.Value)

	replayRes, err := client.Get(callback)
	if err != nil {
		t.Fatalf("GET callback replay error = %v", err)
	}
	defer replayRes.Body.Close()
	if got, want := replayRes.StatusCode, http.StatusBadRequest; got != want {
		t.Fatalf("replay status = %d, want %d", got, want)
	}
	if got, want := provider.tokenRequests, 1; got != want {
		t.Fatalf("token request count after replay = %d, want %d", got, want)
	}
}

func TestOAuthTokenRefreshRotatesCookiesAndReplayRevokesSession(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	refreshRes := env.sessionRequest(t, http.MethodPost, "/session/refresh", login.refresh, login.csrf, login.csrf.Value)
	defer refreshRes.Body.Close()
	if got, want := refreshRes.StatusCode, http.StatusNoContent; got != want {
		t.Fatalf("refresh status = %d, want %d", got, want)
	}

	nextAccess := requiredCookie(t, refreshRes.Cookies(), session.AccessCookieName)
	nextRefresh := requiredCookie(t, refreshRes.Cookies(), session.RefreshCookieName)
	nextCSRF := requiredCookie(t, refreshRes.Cookies(), session.CSRFCookieName)
	assertCredentialCookie(t, nextAccess, "/", "gat_", true)
	assertCredentialCookie(t, nextRefresh, "/session", "grt_", true)
	assertCSRFCookie(t, nextCSRF, true)
	if nextAccess.Value == login.access.Value {
		t.Fatal("refresh returned the previous access token")
	}
	if nextRefresh.Value == login.refresh.Value {
		t.Fatal("refresh returned the previous refresh token")
	}
	body, err := io.ReadAll(refreshRes.Body)
	if err != nil {
		t.Fatalf("read refresh body: %v", err)
	}
	assertDoesNotContainTokenPrefix(t, string(body))
	assertSessionState(t, env.dbPath, 2, "", 2, 2)

	replayRes := env.sessionRequest(t, http.MethodPost, "/session/refresh", login.refresh, nextCSRF, nextCSRF.Value)
	defer replayRes.Body.Close()
	if got, want := replayRes.StatusCode, http.StatusUnauthorized; got != want {
		t.Fatalf("replay status = %d, want %d", got, want)
	}
	assertSessionState(t, env.dbPath, 2, session.RevocationReasonRefreshReplay, 2, 2)
	assertRefreshReplayEvent(t, env.dbPath)

	afterReplayRes := env.sessionRequest(t, http.MethodPost, "/session/refresh", nextRefresh, nextCSRF, nextCSRF.Value)
	defer afterReplayRes.Body.Close()
	if got, want := afterReplayRes.StatusCode, http.StatusUnauthorized; got != want {
		t.Fatalf("refresh after replay status = %d, want %d", got, want)
	}
}

func TestOAuthTokenRefreshRequiresCSRFProof(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	res := env.sessionRequest(t, http.MethodPost, "/session/refresh", login.refresh, login.csrf, "wrong-csrf")
	defer res.Body.Close()
	if got, want := res.StatusCode, http.StatusForbidden; got != want {
		t.Fatalf("refresh status = %d, want %d", got, want)
	}
	assertSessionState(t, env.dbPath, 1, "", 1, 1)
}

func TestSessionRefreshAcceptsMatchingOrigin(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	res := env.sessionRequestWithOrigin(
		t,
		http.MethodPost,
		"/session/refresh",
		login.refresh,
		login.csrf,
		login.csrf.Value,
		env.publicOrigin,
	)
	defer res.Body.Close()
	if got, want := res.StatusCode, http.StatusNoContent; got != want {
		t.Fatalf("refresh status = %d, want %d", got, want)
	}
	assertSessionState(t, env.dbPath, 2, "", 2, 2)
}

func TestSessionMutationsRejectMismatchedOrigin(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	refreshRes := env.sessionRequestWithOrigin(
		t,
		http.MethodPost,
		"/session/refresh",
		login.refresh,
		login.csrf,
		login.csrf.Value,
		"https://evil.example.test",
	)
	defer refreshRes.Body.Close()
	if got, want := refreshRes.StatusCode, http.StatusForbidden; got != want {
		t.Fatalf("refresh status = %d, want %d", got, want)
	}
	assertSessionState(t, env.dbPath, 1, "", 1, 1)

	logoutRes := env.sessionRequestWithOrigin(
		t,
		http.MethodDelete,
		"/session",
		login.refresh,
		login.csrf,
		login.csrf.Value,
		"https://evil.example.test",
	)
	defer logoutRes.Body.Close()
	if got, want := logoutRes.StatusCode, http.StatusForbidden; got != want {
		t.Fatalf("logout status = %d, want %d", got, want)
	}
	assertSessionState(t, env.dbPath, 1, "", 1, 1)
}

func TestSessionRefreshRejectsMalformedOrigin(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	res := env.sessionRequestWithOrigin(
		t,
		http.MethodPost,
		"/session/refresh",
		login.refresh,
		login.csrf,
		login.csrf.Value,
		"null",
	)
	defer res.Body.Close()
	if got, want := res.StatusCode, http.StatusForbidden; got != want {
		t.Fatalf("refresh status = %d, want %d", got, want)
	}
	assertSessionState(t, env.dbPath, 1, "", 1, 1)
}

func TestGitHubOAuthLocalHTTPCookiesOmitSecure(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnvWithConfig(t, "http://localhost:8080", false)
	login := env.login(t, "/done")

	assertCredentialCookie(t, login.access, "/", "gat_", false)
	assertCredentialCookie(t, login.refresh, "/session", "grt_", false)
	assertCSRFCookie(t, login.csrf, false)
}

func TestGitHubOAuthCallbackRejectsDisabledLocalUser(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	env.login(t, "/done")
	disableOnlyUser(t, env.dbPath)

	callbackRes := env.loginCallback(t, "/done")
	defer callbackRes.Body.Close()
	if got, want := callbackRes.StatusCode, http.StatusForbidden; got != want {
		t.Fatalf("callback status = %d, want %d", got, want)
	}
	for _, name := range []string{session.AccessCookieName, session.RefreshCookieName, session.CSRFCookieName} {
		if got := findCookie(callbackRes.Cookies(), name); got != nil {
			t.Fatalf("callback set cookie %q = %q, want none", name, got.Value)
		}
	}
	body, err := io.ReadAll(callbackRes.Body)
	if err != nil {
		t.Fatalf("read callback body: %v", err)
	}
	assertDoesNotContainTokenPrefix(t, string(body))
	assertSessionState(t, env.dbPath, 1, "", 1, 1)
}

func TestSessionLogoutClearsCookiesAndStopsRefresh(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	logoutRes := env.sessionRequest(t, http.MethodDelete, "/session", login.refresh, login.csrf, login.csrf.Value)
	defer logoutRes.Body.Close()
	if got, want := logoutRes.StatusCode, http.StatusNoContent; got != want {
		t.Fatalf("logout status = %d, want %d", got, want)
	}
	assertClearedCookie(t, requiredCookie(t, logoutRes.Cookies(), session.AccessCookieName), "/", true)
	assertClearedCookie(t, requiredCookie(t, logoutRes.Cookies(), session.RefreshCookieName), "/session", true)
	assertClearedCookie(t, requiredCookie(t, logoutRes.Cookies(), session.CSRFCookieName), "/", true)
	assertSessionState(t, env.dbPath, 1, session.RevocationReasonExplicit, 1, 1)

	refreshRes := env.sessionRequest(t, http.MethodPost, "/session/refresh", login.refresh, login.csrf, login.csrf.Value)
	defer refreshRes.Body.Close()
	if got, want := refreshRes.StatusCode, http.StatusUnauthorized; got != want {
		t.Fatalf("refresh after logout status = %d, want %d", got, want)
	}
}

func TestOAuthAccessTokenValidationUsesIssuedCookie(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	validated, err := env.service.ValidateAccessToken(t.Context(), login.access.Value)
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	if !validated.Active {
		t.Fatal("ValidateAccessToken() Active = false, want true")
	}
	if validated.UserID == "" || validated.SessionID == "" || validated.AccessTokenID == "" || validated.ExpiresAt.IsZero() {
		t.Fatalf("ValidateAccessToken() = %+v, want active metadata", validated)
	}

	logoutRes := env.sessionRequest(t, http.MethodDelete, "/session", login.refresh, login.csrf, login.csrf.Value)
	defer logoutRes.Body.Close()
	if got, want := logoutRes.StatusCode, http.StatusNoContent; got != want {
		t.Fatalf("logout status = %d, want %d", got, want)
	}

	validated, err = env.service.ValidateAccessToken(t.Context(), login.access.Value)
	if err != nil {
		t.Fatalf("ValidateAccessToken() after logout error = %v", err)
	}
	if validated.Active {
		t.Fatal("ValidateAccessToken() after logout Active = true, want false")
	}
}

func TestAccessTokenValidateEndpointAcceptsIssuedCookie(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	res := env.accessTokenValidateRequest(t, testServiceToken, login.access.Value)
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusOK; got != want {
		t.Fatalf("validate status = %d, want %d", got, want)
	}
	if got, want := res.Header.Get("Cache-Control"), "no-store"; got != want {
		t.Fatalf("Cache-Control = %q, want %q", got, want)
	}
	if got, want := res.Header.Get("Content-Type"), "application/json"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read validate body: %v", err)
	}
	assertDoesNotContainTokenPrefix(t, string(body))
	for _, secretValue := range []string{login.access.Value, testServiceToken} {
		if strings.Contains(string(body), secretValue) {
			t.Fatalf("validate response contains secret value")
		}
	}

	var got accessTokenValidateResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode validate response: %v", err)
	}
	if !got.Active {
		t.Fatal("validate response Active = false, want true")
	}
	if got.UserID == "" || got.SessionID == "" || got.AccessTokenID == "" || got.ExpiresAt == "" {
		t.Fatalf("validate response = %+v, want active metadata", got)
	}
}

func TestAccessTokenValidateEndpointReturnsInactiveWithoutDetails(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)

	res := env.accessTokenValidateRequest(t, testServiceToken, "not-an-access-token")
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusOK; got != want {
		t.Fatalf("validate status = %d, want %d", got, want)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read validate body: %v", err)
	}
	if got, want := string(body), "{\"active\":false}\n"; got != want {
		t.Fatalf("validate body = %q, want %q", got, want)
	}
	for _, secretValue := range []string{"not-an-access-token", testServiceToken} {
		if strings.Contains(string(body), secretValue) {
			t.Fatalf("validate response contains secret value")
		}
	}
}

func TestAccessTokenValidateEndpointRequiresServiceToken(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	login := env.login(t, "/done")

	res := env.accessTokenValidateRequest(t, "wrong-service-token", login.access.Value)
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusUnauthorized; got != want {
		t.Fatalf("validate status = %d, want %d", got, want)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read validate body: %v", err)
	}
	assertDoesNotContainTokenPrefix(t, string(body))
	for _, secretValue := range []string{login.access.Value, "wrong-service-token", testServiceToken} {
		if strings.Contains(string(body), secretValue) {
			t.Fatalf("validate error response contains secret value")
		}
	}
}

func TestAccessTokenValidateEndpointRequiresJSONContentType(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)

	res := env.accessTokenValidateRawRequest(t, testServiceToken, "text/plain", strings.NewReader(`{"access_token":"not-an-access-token"}`))
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusUnsupportedMediaType; got != want {
		t.Fatalf("validate status = %d, want %d", got, want)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read validate body: %v", err)
	}
	for _, secretValue := range []string{"not-an-access-token", testServiceToken} {
		if strings.Contains(string(body), secretValue) {
			t.Fatalf("validate media-type response contains secret value")
		}
	}
}

func TestAccessTokenValidateEndpointRejectsOversizedBody(t *testing.T) {
	t.Parallel()

	env := newOAuthTestEnv(t)
	body := strings.Repeat(" ", maxAccessTokenValidateBody+1)

	res := env.accessTokenValidateRawRequest(t, testServiceToken, "application/json", strings.NewReader(body))
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusRequestEntityTooLarge; got != want {
		t.Fatalf("validate status = %d, want %d", got, want)
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read validate body: %v", err)
	}
	if strings.Contains(string(data), testServiceToken) {
		t.Fatalf("validate oversized response contains service token")
	}
}

type oauthTestEnv struct {
	server  *httptest.Server
	client  *http.Client
	service *auth.Service
	dbPath  string

	provider     *fakeGitHub
	publicOrigin string
}

type loginCookies struct {
	access  *http.Cookie
	refresh *http.Cookie
	csrf    *http.Cookie
}

func newOAuthTestEnv(t *testing.T) *oauthTestEnv {
	t.Helper()

	return newOAuthTestEnvWithConfig(t, "https://auth.example.test", true)
}

func newOAuthTestEnvWithConfig(t *testing.T, publicOrigin string, cookieSecure bool) *oauthTestEnv {
	t.Helper()

	provider := newFakeGitHub(t)
	t.Cleanup(provider.Close)

	path := filepath.Join(t.TempDir(), "go-auth.db")
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.Migrate(t.Context()); err != nil {
		store.Close()
		t.Fatalf("Migrate() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	})

	service, err := auth.New(auth.Config{
		Store:              store,
		PublicOrigin:       publicOrigin,
		EncryptionKey:      []byte("0123456789abcdef0123456789abcdef"),
		CookieSecure:       cookieSecure,
		GitHubClientID:     "test-client-id",
		GitHubClientSecret: "test-client-secret",
		GitHubAuthURL:      provider.URL + "/login/oauth/authorize",
		GitHubTokenURL:     provider.URL + "/login/oauth/access_token",
		GitHubUserURL:      provider.URL + "/user",
		HTTPClient:         provider.Client(),
	})
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}

	server := httptest.NewServer(New(Config{Auth: service, ServiceTokenHash: secret.Hash(testServiceToken)}))
	t.Cleanup(server.Close)

	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &oauthTestEnv{
		server:       server,
		client:       client,
		service:      service,
		dbPath:       path,
		provider:     provider,
		publicOrigin: publicOrigin,
	}
}

func (e *oauthTestEnv) login(t *testing.T, redirectTarget string) loginCookies {
	t.Helper()

	callbackRes := e.loginCallback(t, redirectTarget)
	defer callbackRes.Body.Close()
	if got, want := callbackRes.StatusCode, http.StatusFound; got != want {
		t.Fatalf("callback status = %d, want %d", got, want)
	}

	return loginCookies{
		access:  requiredCookie(t, callbackRes.Cookies(), session.AccessCookieName),
		refresh: requiredCookie(t, callbackRes.Cookies(), session.RefreshCookieName),
		csrf:    requiredCookie(t, callbackRes.Cookies(), session.CSRFCookieName),
	}
}

func (e *oauthTestEnv) loginCallback(t *testing.T, redirectTarget string) *http.Response {
	t.Helper()

	start := e.server.URL + "/login/github?redirect_uri=" + url.QueryEscape(redirectTarget)
	startRes, err := e.client.Get(start)
	if err != nil {
		t.Fatalf("GET start error = %v", err)
	}
	defer startRes.Body.Close()
	if got, want := startRes.StatusCode, http.StatusFound; got != want {
		t.Fatalf("start status = %d, want %d", got, want)
	}

	authURL, err := url.Parse(startRes.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse authorization redirect: %v", err)
	}
	query := authURL.Query()
	state := query.Get("state")
	if state == "" {
		t.Fatal("authorization redirect state is empty")
	}
	e.provider.challenge = query.Get("code_challenge")
	e.provider.redirectURI = query.Get("redirect_uri")

	callback := e.server.URL + "/login/github/callback?code=test-code&state=" + url.QueryEscape(state)
	callbackRes, err := e.client.Get(callback)
	if err != nil {
		t.Fatalf("GET callback error = %v", err)
	}
	return callbackRes
}

func (e *oauthTestEnv) sessionRequest(t *testing.T, method, path string, refresh, csrf *http.Cookie, csrfHeader string) *http.Response {
	t.Helper()

	return e.sessionRequestWithOrigin(t, method, path, refresh, csrf, csrfHeader, "")
}

func (e *oauthTestEnv) sessionRequestWithOrigin(t *testing.T, method, path string, refresh, csrf *http.Cookie, csrfHeader, origin string) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, e.server.URL+path, nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	if refresh != nil {
		req.AddCookie(refresh)
	}
	if csrf != nil {
		req.AddCookie(csrf)
	}
	if csrfHeader != "" {
		req.Header.Set(session.CSRFHeaderName, csrfHeader)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}

	res, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, path, err)
	}
	return res
}

func (e *oauthTestEnv) accessTokenValidateRequest(t *testing.T, serviceToken, accessToken string) *http.Response {
	t.Helper()

	data, err := json.Marshal(accessTokenValidateRequest{AccessToken: accessToken})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	return e.accessTokenValidateRawRequest(t, serviceToken, "application/json", bytes.NewReader(data))
}

func (e *oauthTestEnv) accessTokenValidateRawRequest(t *testing.T, serviceToken, contentType string, body io.Reader) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.server.URL+"/access-token/validate", body)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+serviceToken)
	req.Header.Set("Content-Type", contentType)

	res, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("POST /access-token/validate error = %v", err)
	}
	return res
}

type fakeGitHub struct {
	*httptest.Server

	challenge     string
	redirectURI   string
	tokenRequests int
	userRequests  int
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()

	fake := &fakeGitHub{}
	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", fake.handleToken)
	mux.HandleFunc("/user", fake.handleUser)
	fake.Server = httptest.NewServer(mux)
	return fake
}

func (f *fakeGitHub) handleToken(w http.ResponseWriter, r *http.Request) {
	f.tokenRequests++
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !checkFormValue(w, r.Form, "client_id", "test-client-id") {
		return
	}
	if !checkFormValue(w, r.Form, "client_secret", "test-client-secret") {
		return
	}
	if !checkFormValue(w, r.Form, "code", "test-code") {
		return
	}
	if !checkFormValue(w, r.Form, "redirect_uri", f.redirectURI) {
		return
	}
	if r.Form.Get("grant_type") != "authorization_code" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	verifier := r.Form.Get("code_verifier")
	if verifier == "" || codeChallengeForTest(verifier) != f.challenge {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"access_token": "fake-provider-access-token",
		"token_type":   "bearer",
	})
}

func (f *fakeGitHub) handleUser(w http.ResponseWriter, r *http.Request) {
	f.userRequests++
	if got, want := r.Header.Get("Authorization"), "Bearer fake-provider-access-token"; got != want {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"id":12345,"login":"octocat","name":"Octo Cat","email":"octo@example.test"}`))
}

func checkFormValue(w http.ResponseWriter, form url.Values, name, want string) bool {
	if form.Get(name) != want {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func requiredCookie(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()

	cookie := findCookie(cookies, name)
	if cookie != nil {
		return cookie
	}
	t.Fatalf("missing cookie %q", name)
	return nil
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func assertCredentialCookie(t *testing.T, cookie *http.Cookie, path, prefix string, secure bool) {
	t.Helper()

	if !strings.HasPrefix(cookie.Value, prefix) {
		t.Fatalf("cookie %q has unexpected value prefix", cookie.Name)
	}
	if !cookie.HttpOnly {
		t.Fatalf("cookie %q HttpOnly = false, want true", cookie.Name)
	}
	if got, want := cookie.Secure, secure; got != want {
		t.Fatalf("cookie %q Secure = %t, want %t", cookie.Name, got, want)
	}
	if got, want := cookie.Path, path; got != want {
		t.Fatalf("cookie %q path = %q, want %q", cookie.Name, got, want)
	}
	if got, want := cookie.SameSite, http.SameSiteLaxMode; got != want {
		t.Fatalf("cookie %q SameSite = %v, want %v", cookie.Name, got, want)
	}
	if cookie.MaxAge <= 0 {
		t.Fatalf("cookie %q MaxAge = %d, want positive", cookie.Name, cookie.MaxAge)
	}
}

func assertCSRFCookie(t *testing.T, cookie *http.Cookie, secure bool) {
	t.Helper()

	if !strings.HasPrefix(cookie.Value, "csrf_") {
		t.Fatal("csrf cookie has unexpected value prefix")
	}
	if cookie.HttpOnly {
		t.Fatal("csrf cookie HttpOnly = true, want false")
	}
	if got, want := cookie.Secure, secure; got != want {
		t.Fatalf("csrf cookie Secure = %t, want %t", got, want)
	}
	if got, want := cookie.Path, "/"; got != want {
		t.Fatalf("csrf cookie path = %q, want %q", got, want)
	}
}

func assertClearedCookie(t *testing.T, cookie *http.Cookie, path string, secure bool) {
	t.Helper()

	if cookie.Value != "" {
		t.Fatalf("cookie %q value = %q, want empty", cookie.Name, cookie.Value)
	}
	if got, want := cookie.Path, path; got != want {
		t.Fatalf("cookie %q path = %q, want %q", cookie.Name, got, want)
	}
	if got, want := cookie.Secure, secure; got != want {
		t.Fatalf("cookie %q Secure = %t, want %t", cookie.Name, got, want)
	}
	if cookie.Expires.After(time.Unix(1, 0)) {
		t.Fatalf("cookie %q expires = %v, want expired", cookie.Name, cookie.Expires)
	}
}

func assertDoesNotContainTokenPrefix(t *testing.T, value string) {
	t.Helper()

	for _, prefix := range []string{"gat_", "grt_", "csrf_", "fake-provider-access-token"} {
		if strings.Contains(value, prefix) {
			t.Fatalf("value contains token prefix %q", prefix)
		}
	}
}

func assertAuthRows(t *testing.T, path, refreshToken string) {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite reader: %v", err)
	}
	defer db.Close()

	for _, table := range []string{"users", "oauth_accounts", "oauth_flows", "token_sessions", "access_tokens", "refresh_tokens"} {
		if got, want := countRows(t, db, table), 1; got != want {
			t.Fatalf("%s rows = %d, want %d", table, got, want)
		}
	}
	if got, want := countRows(t, db, "session_events"), 0; got != want {
		t.Fatalf("session_events rows = %d, want %d", got, want)
	}

	var consumed int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM oauth_flows WHERE consumed_at IS NOT NULL`).Scan(&consumed); err != nil {
		t.Fatalf("query consumed oauth flows: %v", err)
	}
	if got, want := consumed, 1; got != want {
		t.Fatalf("consumed oauth flows = %d, want %d", got, want)
	}

	var refreshHash []byte
	if err := db.QueryRowContext(t.Context(), `SELECT current_refresh_token_hash FROM token_sessions`).Scan(&refreshHash); err != nil {
		t.Fatalf("query refresh token hash: %v", err)
	}
	if bytes.Equal(refreshHash, []byte(refreshToken)) {
		t.Fatal("stored refresh token hash equals plaintext refresh token")
	}
	if got, want := len(refreshHash), sha256.Size; got != want {
		t.Fatalf("refresh token hash length = %d, want %d", got, want)
	}
}

func disableOnlyUser(t *testing.T, path string) {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite reader: %v", err)
	}
	defer db.Close()

	res, err := db.ExecContext(t.Context(), `
UPDATE users
SET disabled_at = ?
WHERE disabled_at IS NULL`,
		formatTimeForTest(time.Date(2026, 4, 29, 14, 0, 0, 0, time.UTC)),
	)
	if err != nil {
		t.Fatalf("disable user: %v", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		t.Fatalf("count disabled users: %v", err)
	}
	if got, want := affected, int64(1); got != want {
		t.Fatalf("disabled users = %d, want %d", got, want)
	}
}

func assertSessionState(t *testing.T, path string, generation int, reason string, accessTokens, refreshTokens int) {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite reader: %v", err)
	}
	defer db.Close()

	var gotGeneration int
	var revokedAt sql.NullString
	var gotReason sql.NullString
	if err := db.QueryRowContext(t.Context(), `
SELECT refresh_generation, revoked_at, revocation_reason
FROM token_sessions`).Scan(&gotGeneration, &revokedAt, &gotReason); err != nil {
		t.Fatalf("query token session state: %v", err)
	}
	if gotGeneration != generation {
		t.Fatalf("refresh_generation = %d, want %d", gotGeneration, generation)
	}
	if reason == "" {
		if revokedAt.Valid {
			t.Fatalf("revoked_at = %q, want null", revokedAt.String)
		}
		if gotReason.Valid {
			t.Fatalf("revocation_reason = %q, want null", gotReason.String)
		}
	} else {
		if !revokedAt.Valid {
			t.Fatal("revoked_at is null")
		}
		if got := gotReason.String; got != reason {
			t.Fatalf("revocation_reason = %q, want %q", got, reason)
		}
	}

	if got, want := countRows(t, db, "access_tokens"), accessTokens; got != want {
		t.Fatalf("access_tokens rows = %d, want %d", got, want)
	}
	if got, want := countRows(t, db, "refresh_tokens"), refreshTokens; got != want {
		t.Fatalf("refresh_tokens rows = %d, want %d", got, want)
	}
}

func assertRefreshReplayEvent(t *testing.T, path string) {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite reader: %v", err)
	}
	defer db.Close()

	if got, want := countRows(t, db, "session_events"), 1; got != want {
		t.Fatalf("session_events rows = %d, want %d", got, want)
	}

	var eventType string
	var refreshGeneration, currentGeneration int
	if err := db.QueryRowContext(t.Context(), `
SELECT type, refresh_generation, current_generation
FROM session_events`).Scan(&eventType, &refreshGeneration, &currentGeneration); err != nil {
		t.Fatalf("query session event: %v", err)
	}
	if got, want := eventType, session.EventTypeRefreshTokenReplay; got != want {
		t.Fatalf("session event type = %q, want %q", got, want)
	}
	if got, want := refreshGeneration, 1; got != want {
		t.Fatalf("session event refresh generation = %d, want %d", got, want)
	}
	if got, want := currentGeneration, 2; got != want {
		t.Fatalf("session event current generation = %d, want %d", got, want)
	}
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()

	query := map[string]string{
		"users":          `SELECT count(*) FROM users`,
		"oauth_accounts": `SELECT count(*) FROM oauth_accounts`,
		"oauth_flows":    `SELECT count(*) FROM oauth_flows`,
		"token_sessions": `SELECT count(*) FROM token_sessions`,
		"access_tokens":  `SELECT count(*) FROM access_tokens`,
		"refresh_tokens": `SELECT count(*) FROM refresh_tokens`,
		"session_events": `SELECT count(*) FROM session_events`,
	}[table]
	if query == "" {
		t.Fatalf("unsupported table %q", table)
	}

	var count int
	if err := db.QueryRowContext(t.Context(), query).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func codeChallengeForTest(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func formatTimeForTest(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}
