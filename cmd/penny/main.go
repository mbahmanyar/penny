// Command penny runs the Penny link shortener.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"penny/internal/config"
	"penny/internal/db"
	"penny/internal/users"
	"penny/internal/web"
)

const (
	databaseWait = 30 * time.Second
	shutdownWait = 10 * time.Second
)

func main() {
	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "usage: penny")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := serve(ctx, os.Getenv, slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "penny:", err)
		os.Exit(1)
	}
}

// serve runs the server until ctx ends.
func serve(ctx context.Context, getenv func(string) string, logger *slog.Logger) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL, databaseWait)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(pool); err != nil {
		return err
	}

	service := users.NewService(pool)
	setupToken, err := service.PrepareSetup(ctx)
	if err != nil {
		return err
	}
	handler, err := web.New(web.Options{BaseURL: cfg.BaseURL, Users: service, Ping: pool.Ping, Log: logger})
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
		// Go's own messages can contain visitor addresses.
		ErrorLog: log.New(io.Discard, "", 0),
	}

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	logger.Info("Penny is running", "address", cfg.ListenAddr, "base_url", cfg.BaseURL.String())
	if setupToken != "" {
		logger.Info("Penny has no admin yet. Open setup_url and enter setup_token.",
			"setup_url", cfg.BaseURL.String()+"/setup", "setup_token", setupToken)
	}

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	logger.Info("Penny is stopping")
	// ctx has ended, but requests in progress may still finish.
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownWait)
	defer cancel()
	if err := server.Shutdown(stopping); err != nil {
		return fmt.Errorf("stop the server: %w", err)
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
