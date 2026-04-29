package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/config"
	"github.com/rnaudi/go-auth/internal/httpserver"
	"github.com/rnaudi/go-auth/internal/storage/sqlite"
)

const (
	defaultEventLimit = 100
	maxEventLimit     = 1000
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
		switch args[0] {
		case "schema-version":
			if len(args) != 1 {
				usage(stderr)
				return 2
			}
			return runSchemaVersion(ctx, lookup, stdout, stderr)
		case "cleanup":
			if len(args) != 1 {
				usage(stderr)
				return 2
			}
			return runCleanup(ctx, lookup, stdout, stderr)
		case "events":
			return runEvents(ctx, args[1:], lookup, stdout, stderr)
		case "disable-user":
			return runDisableUser(ctx, args[1:], lookup, stdout, stderr)
		case "enable-user":
			return runEnableUser(ctx, args[1:], lookup, stdout, stderr)
		case "revoke-user-sessions":
			return runRevokeUserSessions(ctx, args[1:], lookup, stdout, stderr)
		default:
			usage(stderr)
			return 2
		}
	}
	return runServer(ctx, lookup, stderr)
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: go-auth [schema-version | cleanup | events [-limit N] | disable-user -user-id USER_ID | enable-user -user-id USER_ID | revoke-user-sessions -user-id USER_ID]")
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

	handler := httpserver.New(httpserver.Config{
		Auth:             authService,
		Ready:            store.Ready,
		ServiceTokenHash: cfg.ServiceTokenHash,
	})
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := serve(ctx, server); err != nil {
		fmt.Fprintf(stderr, "go-auth: serve http: %v\n", err)
		return 1
	}
	return 0
}

func runSchemaVersion(ctx context.Context, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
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

	version, err := store.SchemaVersion(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: read schema version: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "schema_version=%d\n", version); err != nil {
		fmt.Fprintf(stderr, "go-auth: write schema version: %v\n", err)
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

func runEvents(ctx context.Context, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	var limit int
	flags := flag.NewFlagSet("go-auth events", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.IntVar(&limit, "limit", defaultEventLimit, "maximum number of events to print")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		usage(stderr)
		return 2
	}
	if limit < 1 || limit > maxEventLimit {
		fmt.Fprintf(stderr, "go-auth: events limit must be between 1 and %d\n", maxEventLimit)
		return 2
	}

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

	events, err := store.SessionEvents(ctx, limit)
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: read session events: %v\n", err)
		return 1
	}

	enc := json.NewEncoder(stdout)
	for _, event := range events {
		if err := enc.Encode(sessionEventOutput(event)); err != nil {
			fmt.Fprintf(stderr, "go-auth: write session event: %v\n", err)
			return 1
		}
	}
	return 0
}

func runDisableUser(ctx context.Context, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	var userID string
	flags := flag.NewFlagSet("go-auth disable-user", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&userID, "user-id", "", "local user ID")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		usage(stderr)
		return 2
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		fmt.Fprintln(stderr, "go-auth: disable-user requires -user-id")
		return 2
	}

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

	result, err := store.DisableUser(ctx, userID, time.Now().UTC())
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: disable user: %v\n", err)
		return 1
	}

	if _, err := fmt.Fprintf(stdout, "users_disabled=%d\n", result.UsersDisabled); err != nil {
		fmt.Fprintf(stderr, "go-auth: write disable result: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "token_sessions_revoked=%d\n", result.TokenSessionsRevoked); err != nil {
		fmt.Fprintf(stderr, "go-auth: write disable result: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "access_tokens_revoked=%d\n", result.AccessTokensRevoked); err != nil {
		fmt.Fprintf(stderr, "go-auth: write disable result: %v\n", err)
		return 1
	}
	return 0
}

func runEnableUser(ctx context.Context, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	var userID string
	flags := flag.NewFlagSet("go-auth enable-user", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&userID, "user-id", "", "local user ID")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		usage(stderr)
		return 2
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		fmt.Fprintln(stderr, "go-auth: enable-user requires -user-id")
		return 2
	}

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

	result, err := store.EnableUser(ctx, userID, time.Now().UTC())
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: enable user: %v\n", err)
		return 1
	}

	if _, err := fmt.Fprintf(stdout, "users_enabled=%d\n", result.UsersEnabled); err != nil {
		fmt.Fprintf(stderr, "go-auth: write enable result: %v\n", err)
		return 1
	}
	return 0
}

func runRevokeUserSessions(ctx context.Context, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	var userID string
	flags := flag.NewFlagSet("go-auth revoke-user-sessions", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&userID, "user-id", "", "local user ID")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		usage(stderr)
		return 2
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		fmt.Fprintln(stderr, "go-auth: revoke-user-sessions requires -user-id")
		return 2
	}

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

	result, err := store.RevokeUserSessions(ctx, userID, time.Now().UTC())
	if err != nil {
		fmt.Fprintf(stderr, "go-auth: revoke user sessions: %v\n", err)
		return 1
	}

	if _, err := fmt.Fprintf(stdout, "token_sessions_revoked=%d\n", result.TokenSessionsRevoked); err != nil {
		fmt.Fprintf(stderr, "go-auth: write revocation result: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "access_tokens_revoked=%d\n", result.AccessTokensRevoked); err != nil {
		fmt.Fprintf(stderr, "go-auth: write revocation result: %v\n", err)
		return 1
	}
	return 0
}

type eventOutput struct {
	ID                string `json:"id"`
	Type              string `json:"type"`
	SessionID         string `json:"session_id"`
	UserID            string `json:"user_id"`
	RefreshGeneration *int64 `json:"refresh_generation"`
	CurrentGeneration *int64 `json:"current_generation"`
	CreatedAt         string `json:"created_at"`
}

func sessionEventOutput(event sqlite.SessionEvent) eventOutput {
	return eventOutput{
		ID:                event.ID,
		Type:              event.Type,
		SessionID:         event.SessionID,
		UserID:            event.UserID,
		RefreshGeneration: event.RefreshGeneration,
		CurrentGeneration: event.CurrentGeneration,
		CreatedAt:         event.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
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
