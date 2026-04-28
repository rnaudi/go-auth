package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"testing"
)

func TestAuthCodeURLBuildsPKCEAuthorizationURL(t *testing.T) {
	t.Parallel()

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      "https://github.example.test/login/oauth/authorize",
		TokenURL:     "https://github.example.test/login/oauth/access_token",
		UserURL:      "https://github.example.test/user",
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := url.Parse(client.AuthCodeURL("https://auth.example.test/login/github/callback", "state", "challenge"))
	if err != nil {
		t.Fatalf("Parse(AuthCodeURL()) error = %v", err)
	}
	if got.Scheme != "https" || got.Host != "github.example.test" || got.Path != "/login/oauth/authorize" {
		t.Fatalf("AuthCodeURL() location = %q, want https://github.example.test/login/oauth/authorize", got.String())
	}

	want := url.Values{}
	want.Set("client_id", "client-id")
	want.Set("redirect_uri", "https://auth.example.test/login/github/callback")
	want.Set("scope", Scope)
	want.Set("state", "state")
	want.Set("code_challenge", "challenge")
	want.Set("code_challenge_method", "S256")
	query := got.Query()
	if !reflect.DeepEqual(query, want) {
		t.Fatalf("AuthCodeURL() query = %v, want %v", query, want)
	}
}

func TestExchangeCodePostsPKCEVerifier(t *testing.T) {
	t.Parallel()

	requests := make(chan tokenRequest, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := r.ParseForm()
		requests <- tokenRequest{
			method:   r.Method,
			accept:   r.Header.Get("Accept"),
			form:     r.Form,
			parseErr: err,
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "provider-token",
			"token_type":   "bearer",
		})
	}))
	t.Cleanup(provider.Close)

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      provider.URL + "/authorize",
		TokenURL:     provider.URL,
		UserURL:      provider.URL + "/user",
		HTTPClient:   provider.Client(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := client.ExchangeCode(t.Context(), "https://auth.example.test/login/github/callback", "code", "verifier")
	if err != nil {
		t.Fatalf("ExchangeCode() error = %v", err)
	}
	if want := "provider-token"; got != want {
		t.Fatalf("ExchangeCode() = %q, want %q", got, want)
	}

	request := <-requests
	if request.parseErr != nil {
		t.Fatalf("ParseForm() error = %v", request.parseErr)
	}
	if got, want := request.method, http.MethodPost; got != want {
		t.Fatalf("method = %q, want %q", got, want)
	}

	want := url.Values{}
	want.Set("client_id", "client-id")
	want.Set("client_secret", "client-secret")
	want.Set("code", "code")
	want.Set("redirect_uri", "https://auth.example.test/login/github/callback")
	want.Set("code_verifier", "verifier")
	want.Set("grant_type", "authorization_code")
	if got := request.form; !formEqual(got, want) {
		t.Fatalf("form = %v, want %v", got, want)
	}
	if got, want := request.accept, "application/json"; got != want {
		t.Fatalf("Accept = %q, want %q", got, want)
	}
}

func TestExchangeCodeRejectsNonBearerToken(t *testing.T) {
	t.Parallel()

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "provider-token",
			"token_type":   "mac",
		})
	}))
	t.Cleanup(provider.Close)

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      provider.URL + "/authorize",
		TokenURL:     provider.URL,
		UserURL:      provider.URL + "/user",
		HTTPClient:   provider.Client(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	_, err = client.ExchangeCode(t.Context(), "https://auth.example.test/login/github/callback", "code", "verifier")
	if err == nil {
		t.Fatal("ExchangeCode() error = nil, want non-nil")
	}
	if got, want := err.Error(), "github token response token type is not bearer"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestUserFetchesProviderIdentity(t *testing.T) {
	t.Parallel()

	authorizations := make(chan string, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorizations <- r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"id":12345,"login":"octocat","name":"","email":"octo@example.test"}`))
	}))
	t.Cleanup(provider.Close)

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      provider.URL + "/authorize",
		TokenURL:     provider.URL + "/token",
		UserURL:      provider.URL,
		HTTPClient:   provider.Client(),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := client.User(t.Context(), "provider-token")
	if err != nil {
		t.Fatalf("User() error = %v", err)
	}
	want := User{
		ID:    "12345",
		Login: "octocat",
		Name:  "octocat",
		Email: "octo@example.test",
	}
	if got != want {
		t.Fatalf("User() = %+v, want %+v", got, want)
	}
	if got, want := <-authorizations, "Bearer provider-token"; got != want {
		t.Fatalf("Authorization = %q, want %q", got, want)
	}
}

type tokenRequest struct {
	method   string
	accept   string
	form     url.Values
	parseErr error
}

func formEqual(got, want url.Values) bool {
	if len(got) != len(want) {
		return false
	}
	for name, wantValues := range want {
		gotValues := got[name]
		if !slices.Equal(gotValues, wantValues) {
			return false
		}
	}
	return true
}
