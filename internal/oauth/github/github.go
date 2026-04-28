// Package github implements the GitHub OAuth provider boundary.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	AuthURL  = "https://github.com/login/oauth/authorize"
	TokenURL = "https://github.com/login/oauth/access_token"
	UserURL  = "https://api.github.com/user"
	Scope    = "read:user"
)

// Config contains GitHub OAuth client settings.
type Config struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	UserURL      string
	HTTPClient   *http.Client
}

// A Client exchanges OAuth authorization codes and fetches GitHub identity.
type Client struct {
	httpClient   *http.Client
	clientID     string
	clientSecret string
	authURL      string
	tokenURL     string
	userURL      string
}

// User is the GitHub identity used to create local identity.
type User struct {
	ID    string
	Login string
	Name  string
	Email string
}

// New validates cfg and returns a GitHub OAuth client.
func New(cfg Config) (*Client, error) {
	clientID := strings.TrimSpace(cfg.ClientID)
	if clientID == "" {
		return nil, fmt.Errorf("github client ID is required")
	}
	clientSecret := strings.TrimSpace(cfg.ClientSecret)
	if clientSecret == "" {
		return nil, fmt.Errorf("github client secret is required")
	}

	authURL := stringOrDefault(cfg.AuthURL, AuthURL)
	tokenURL := stringOrDefault(cfg.TokenURL, TokenURL)
	userURL := stringOrDefault(cfg.UserURL, UserURL)
	if err := validateAbsoluteURL("github auth url", authURL); err != nil {
		return nil, err
	}
	if err := validateAbsoluteURL("github token url", tokenURL); err != nil {
		return nil, err
	}
	if err := validateAbsoluteURL("github user url", userURL); err != nil {
		return nil, err
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		httpClient:   httpClient,
		clientID:     clientID,
		clientSecret: clientSecret,
		authURL:      authURL,
		tokenURL:     tokenURL,
		userURL:      userURL,
	}, nil
}

// AuthCodeURL returns a GitHub authorization URL for an OAuth callback.
func (c *Client) AuthCodeURL(callbackURL, state, challenge string) string {
	u, _ := url.Parse(c.authURL)
	q := u.Query()
	q.Set("client_id", c.clientID)
	q.Set("redirect_uri", callbackURL)
	q.Set("scope", Scope)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String()
}

// ExchangeCode exchanges an authorization code and PKCE verifier for a provider token.
func (c *Client) ExchangeCode(ctx context.Context, callbackURL, code, verifier string) (string, error) {
	form := url.Values{}
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", callbackURL)
	form.Set("code_verifier", verifier)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("create github token request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := c.httpClient.Do(req)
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
	if !strings.EqualFold(body.TokenType, "bearer") {
		return "", fmt.Errorf("github token response token type is not bearer")
	}
	return body.AccessToken, nil
}

// User fetches the GitHub user for token.
func (c *Client) User(ctx context.Context, token string) (User, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.userURL, nil)
	if err != nil {
		return User{}, fmt.Errorf("create github user request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return User{}, fmt.Errorf("fetch github user: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return User{}, fmt.Errorf("fetch github user: status %d", res.StatusCode)
	}

	var body struct {
		ID    int64   `json:"id"`
		Login string  `json:"login"`
		Name  string  `json:"name"`
		Email *string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return User{}, fmt.Errorf("decode github user response: %w", err)
	}
	if body.ID <= 0 {
		return User{}, fmt.Errorf("github user response missing id")
	}
	user := User{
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

func stringOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
