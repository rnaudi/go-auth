package main

import (
	"context"
	"errors"
	"fmt"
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

	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: %v\n", err)
		os.Exit(2)
	}

	store, err := sqlite.Open(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: open storage: %v\n", err)
		os.Exit(1)
	}
	defer closeStore(store)

	if err := store.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: migrate storage: %v\n", err)
		closeStore(store)
		os.Exit(1)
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
		fmt.Fprintf(os.Stderr, "go-auth: configure auth: %v\n", err)
		closeStore(store)
		os.Exit(2)
	}

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpserver.New(httpserver.Config{Auth: authService}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := serve(ctx, server); err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: serve http: %v\n", err)
		closeStore(store)
		os.Exit(1)
	}
}

func closeStore(store *sqlite.Store) {
	if err := store.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: close storage: %v\n", err)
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
