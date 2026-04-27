package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rnaudi/go-auth/internal/config"
	"github.com/rnaudi/go-auth/internal/httpserver"
)

func main() {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "go-auth: %v\n", err)
		os.Exit(2)
	}

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpserver.New(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(os.Stderr, "go-auth: serve http: %v\n", err)
		os.Exit(1)
	}
}
