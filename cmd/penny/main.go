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
	// The Alpine image has no time zone data, and TIMEZONE needs it.
	_ "time/tzdata"

	"penny/internal/analytics"
	"penny/internal/config"
	"penny/internal/db"
	"penny/internal/links"
	"penny/internal/mcp"
	"penny/internal/users"
	"penny/internal/web"
)

const (
	databaseWait = 30 * time.Second
	// Both waits together must fit in stop_grace_period in compose.yaml.
	shutdownWait = 10 * time.Second
	recorderWait = 5 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

const usage = `usage:
  penny                               start the server
  penny admin reset-password <email>  print a new set-password link
  penny mcp                           connect an AI assistant (started by the assistant)
`

// run starts the server or runs a command, and returns the exit code.
func run(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 0:
		err = serve(ctx, getenv, slog.New(slog.NewJSONHandler(stdout, nil)))
	case len(args) == 3 && args[0] == "admin" && args[1] == "reset-password":
		err = resetPassword(ctx, args[2], getenv, stdout, stderr)
	case len(args) == 1 && args[0] == "mcp":
		err = connectAssistant(ctx, getenv, stdin, stdout)
	default:
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "penny:", err)
		return 1
	}
	return 0
}

// connectAssistant passes the calls of an assistant on to a Penny that runs
// elsewhere, until stdin or ctx ends. Only its messages may be on stdout.
func connectAssistant(ctx context.Context, getenv func(string) string, stdin io.Reader, stdout io.Writer) error {
	// Go's HTTP client writes to the standard log, and can quote an answer there.
	log.SetOutput(io.Discard)
	settings, err := mcp.LoadSettings(getenv)
	if err != nil {
		return err
	}
	return mcp.Serve(ctx, settings, stdin, stdout)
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

	service := users.NewService(pool, cfg.TimeZone)
	setupToken, err := service.PrepareSetup(ctx)
	if err != nil {
		return err
	}
	recorder := analytics.NewRecorder(pool, cfg.BaseURL.Hostname(), cfg.TimeZone, logger)
	// Runs once the server has stopped or failed, and before the pool is closed.
	defer func() {
		stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), recorderWait)
		defer cancel()
		recorder.Stop(stopping)
	}()
	linkService := links.NewService(pool, cfg.BaseURL.Hostname(), cfg.TimeZone)
	handler, err := web.New(web.Options{
		BaseURL: cfg.BaseURL, Users: service, Links: linkService, Recorder: recorder,
		Analytics:    analytics.NewService(pool, linkService, cfg.TimeZone),
		RootRedirect: cfg.RootRedirect, TimeZone: cfg.TimeZone, Ping: pool.Ping, Log: logger,
		Proxy: cfg.Proxy, APIRateLimit: cfg.APIRateLimit, AccentColor: cfg.AccentColor, LogoPath: cfg.LogoPath,
	})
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
