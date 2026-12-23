package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"penny/internal/config"
	"penny/internal/db"
	"penny/internal/users"
)

// resetPassword prints a new set-password link. It is the way back in when no
// admin can help.
func resetPassword(ctx context.Context, email string, getenv func(string) string, stdout, stderr io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL, 5*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()

	token, err := users.NewService(pool, cfg.TimeZone).RecoverAccount(ctx, email)
	switch {
	case errors.Is(err, users.ErrNotFound):
		return errors.New("no account uses this email address")
	case errors.Is(err, users.ErrDeactivated):
		return errors.New("this account is deactivated; an admin can reactivate it on the Users page")
	case err != nil:
		return err
	}
	if _, err := fmt.Fprintln(stdout, cfg.BaseURL.String()+"/set-password/"+token); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stderr, `This link works once, for 72 hours. Earlier links for this account no longer work.
This person's API keys keep working. If someone else may have used the account, this person should check their keys in the settings after signing in.`)
	return err
}
