package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/config"
	"github.com/rnaudi/go-auth/internal/httpserver"
	"github.com/rnaudi/go-auth/internal/storage/sqlite"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	code := run(ctx, os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr)
	if code != 0 {
		os.Exit(code)
	}
}

func run(ctx context.Context, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if len(args) == 1 && args[0] == "cleanup" {
			return runCleanup(ctx, lookup, stdout, stderr)
		}
		fmt.Fprintln(stderr, "usage: go-auth [cleanup]")
		return 2
	}
	return runServer(ctx, lookup, stderr)
}

func runServer(ctx context.Context, lookup func(string) (string, bool), stderr io.Writer) int {
	cfg, err := config.Load(lookup)
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: %v\n", err)
		return 2
	}

	store, err := sqlite.Open(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: open storage: %v\n", err)
		return 1
	}
	defer closeStore(store, stderr)

	if err := store.Migrate(ctx); err != nil {
		fmt.Fprintf(stderr, "go-auth: migrate storage: %v\n", err)
		return 1
	}

	authService, err := auth.New(auth.Config{
		Store:              store,
		PublicOrigin:       cfg.PublicOrigin,
		EncryptionKey:      cfg.EncryptionKey,
		CookieSecure:       cfg.CookieSecure,
		GitHubClientID:     cfg.GitHubClientID,
		GitHubClientSecret: cfg.GitHubClientSecret,
	})
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: configure auth: %v\n", err)
		return 2
	}

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpserver.New(httpserver.Config{Auth: authService}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := serve(ctx, server); err != nil {
		fmt.Fprintf(stderr, "go-auth: serve http: %v\n", err)
		return 1
	}
	return 0
}

func runCleanup(ctx context.Context, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	cfg, err := config.LoadStorage(lookup)
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: %v\n", err)
		return 2
	}

	store, err := sqlite.Open(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: open storage: %v\n", err)
		return 1
	}
	defer closeStore(store, stderr)

	if err := store.Migrate(ctx); err != nil {
		fmt.Fprintf(stderr, "go-auth: migrate storage: %v\n", err)
		return 1
	}

	result, err := store.Cleanup(ctx, sqlite.DefaultCleanupPolicy(), time.Now().UTC())
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: cleanup storage: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "oauth_flows_deleted=%d\n", result.OAuthFlowsDeleted)
	fmt.Fprintf(stdout, "access_tokens_deleted=%d\n", result.AccessTokensDeleted)
	fmt.Fprintf(stdout, "refresh_tokens_deleted=%d\n", result.RefreshTokensDeleted)
	fmt.Fprintf(stdout, "token_sessions_deleted=%d\n", result.TokenSessionsDeleted)
	fmt.Fprintf(stdout, "session_events_deleted=%d\n", result.SessionEventsDeleted)
	return 0
}

func closeStore(store *sqlite.Store, stderr io.Writer) {
	if err := store.Close(); err != nil {
		fmt.Fprintf(stderr, "go-auth: close storage: %v\n", err)
	}
}

func serve(ctx context.Context, server *http.Server) error {
	errs := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errs <- err
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errs
	}
}
