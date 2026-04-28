package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rnaudi/go-auth/internal/auth"
	"github.com/rnaudi/go-auth/internal/config"
	"github.com/rnaudi/go-auth/internal/httpserver"
	"github.com/rnaudi/go-auth/internal/storage/sqlite"
)

func main() {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: %v\n", err)
		os.Exit(2)
	}

	ctx := context.Background()
	store, err := sqlite.Open(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: open storage: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := store.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "go-auth: close storage: %v\n", err)
		}
	}()
	if err := store.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: migrate storage: %v\n", err)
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
		os.Exit(2)
	}

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpserver.New(httpserver.Config{Auth: authService}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(os.Stderr, "go-auth: serve http: %v\n", err)
		os.Exit(1)
	}
}
