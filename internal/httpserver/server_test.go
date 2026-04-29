package httpserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rnaudi/go-auth/internal/auth"
)

func TestHealthz(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(New(Config{}))
	t.Cleanup(server.Close)

	res, err := server.Client().Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz error = %v", err)
	}
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusOK; got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if got, want := string(body), "ok\n"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}

	if got, want := res.Header.Get("Content-Type"), "text/plain; charset=utf-8"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}
}

func TestReadyzAcceptsReadyServer(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(New(Config{
		Auth:  &auth.Service{},
		Ready: func(context.Context) error { return nil },
	}))
	t.Cleanup(server.Close)

	res, err := server.Client().Get(server.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz error = %v", err)
	}
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusOK; got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}
	assertTextResponse(t, res, "ready\n")
}

func TestReadyzRejectsMissingWiring(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(New(Config{}))
	t.Cleanup(server.Close)

	res, err := server.Client().Get(server.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz error = %v", err)
	}
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusServiceUnavailable; got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}
	assertTextResponse(t, res, "not ready\n")
}

func TestReadyzRejectsDependencyFailureWithoutDetails(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(New(Config{
		Auth: &auth.Service{},
		Ready: func(context.Context) error {
			return fmt.Errorf("database path /private/go-auth.db failed")
		},
	}))
	t.Cleanup(server.Close)

	res, err := server.Client().Get(server.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz error = %v", err)
	}
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusServiceUnavailable; got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}
	assertTextResponse(t, res, "not ready\n")
}

func TestAccessTokenValidateNotRegisteredWithoutServiceToken(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(New(Config{Auth: &auth.Service{}}))
	t.Cleanup(server.Close)

	res, err := server.Client().Post(server.URL+"/access-token/validate", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /access-token/validate error = %v", err)
	}
	defer res.Body.Close()

	if got, want := res.StatusCode, http.StatusNotFound; got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}
}

func assertTextResponse(t *testing.T, res *http.Response, want string) {
	t.Helper()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if got := string(body); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if got, want := res.Header.Get("Content-Type"), "text/plain; charset=utf-8"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}
}
