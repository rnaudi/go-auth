package httpserver

import (
	"bytes"
	"context"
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

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/storage/sqlite"
)

func TestGitHubOAuthLoginFlow(t *testing.T) {
	provider := newFakeGitHub(t)
	defer provider.Close()

	path := filepath.Join(t.TempDir(), "go-auth.db")
	store, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.Migrate(context.Background()); err != nil {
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
		CookieSecure:       false,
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

	start := server.URL + "/oauth/github/start?redirect_uri=" + url.QueryEscape("/done?from=github")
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
	if got, want := query.Get("redirect_uri"), "https://auth.example.test/oauth/github/callback"; got != want {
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

	callback := server.URL + "/oauth/github/callback?code=test-code&state=" + url.QueryEscape(state)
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
	access := requiredCookie(t, cookies, auth.AccessCookieName)
	refresh := requiredCookie(t, cookies, auth.RefreshCookieName)
	csrf := requiredCookie(t, cookies, auth.CSRFCookieName)
	assertCredentialCookie(t, access, "/", "gat_")
	assertCredentialCookie(t, refresh, "/oauth/token", "grt_")
	assertCSRFCookie(t, csrf)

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

	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("missing cookie %q", name)
	return nil
}

func assertCredentialCookie(t *testing.T, cookie *http.Cookie, path, prefix string) {
	t.Helper()

	if !strings.HasPrefix(cookie.Value, prefix) {
		t.Fatalf("cookie %q has unexpected value prefix", cookie.Name)
	}
	if !cookie.HttpOnly {
		t.Fatalf("cookie %q HttpOnly = false, want true", cookie.Name)
	}
	if cookie.Secure {
		t.Fatalf("cookie %q Secure = true, want false in test config", cookie.Name)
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

func assertCSRFCookie(t *testing.T, cookie *http.Cookie) {
	t.Helper()

	if !strings.HasPrefix(cookie.Value, "csrf_") {
		t.Fatal("csrf cookie has unexpected value prefix")
	}
	if cookie.HttpOnly {
		t.Fatal("csrf cookie HttpOnly = true, want false")
	}
	if got, want := cookie.Path, "/oauth/token"; got != want {
		t.Fatalf("csrf cookie path = %q, want %q", got, want)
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

	for _, table := range []string{"users", "oauth_accounts", "oauth_flows", "token_sessions", "access_tokens"} {
		if got, want := countRows(t, db, table), 1; got != want {
			t.Fatalf("%s rows = %d, want %d", table, got, want)
		}
	}

	var consumed int
	if err := db.QueryRow(`SELECT count(*) FROM oauth_flows WHERE consumed_at IS NOT NULL`).Scan(&consumed); err != nil {
		t.Fatalf("query consumed oauth flows: %v", err)
	}
	if got, want := consumed, 1; got != want {
		t.Fatalf("consumed oauth flows = %d, want %d", got, want)
	}

	var refreshHash []byte
	if err := db.QueryRow(`SELECT current_refresh_token_hash FROM token_sessions`).Scan(&refreshHash); err != nil {
		t.Fatalf("query refresh token hash: %v", err)
	}
	if bytes.Equal(refreshHash, []byte(refreshToken)) {
		t.Fatal("stored refresh token hash equals plaintext refresh token")
	}
	if got, want := len(refreshHash), sha256.Size; got != want {
		t.Fatalf("refresh token hash length = %d, want %d", got, want)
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
	}[table]
	if query == "" {
		t.Fatalf("unsupported table %q", table)
	}

	var count int
	if err := db.QueryRow(query).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func codeChallengeForTest(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
