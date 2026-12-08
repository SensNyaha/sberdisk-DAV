package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
)

// Browser SSO is an authentication helper for the native rclone backend,
// not an alternative standalone storage implementation.
func runBrowserAuth(args []string, interactive bool) error {
	action := "browser-renew"
	if interactive {
		action = "browser-login"
	}
	flags := flag.NewFlagSet("auth "+action, flag.ContinueOnError)
	browser := flags.String("browser-path", "", "absolute path to Chrome or Edge executable")
	profile := flags.String("profile-dir", "", "dedicated browser user-data directory; do NOT use a normal Chrome profile")
	token := flags.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "protected JWT JSON for the rclone backend")
	timeout := flags.Duration("timeout", 0, "interactive login maximum duration (default 5m); renewal default 45s")
	insecure := flags.Bool("insecure-skip-verify", false, "only disable SberDisk API certificate verification (unsafe)")
	force := flags.Bool("force", false, "force a refresh even when existing token has not approached expiration")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *browser == "" || *profile == "" || *token == "" {
		return errors.New("browser-path, dedicated profile-dir, and token-file are required")
	}
	if !filepath.IsAbs(*profile) || !filepath.IsAbs(*token) {
		return errors.New("profile-dir and token-file must be absolute paths")
	}
	if *timeout == 0 {
		if interactive {
			*timeout = 5 * time.Minute
		} else {
			*timeout = 45 * time.Second
		}
	}
	if *timeout < time.Second || *timeout > 30*time.Minute {
		return errors.New("timeout must be from 1s to 30m")
	}
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(parent, *timeout)
	defer cancel()

	renewer := auth.BrowserRenewer{BrowserPath: *browser, ProfileDir: *profile,
		Headless: !interactive, InsecureSkipVerify: *insecure}
	manager := auth.NewManager(*token, renewer)
	if interactive {
		fmt.Println("A dedicated Chrome window will open. Complete normal Sber ID login and MFA there, if required.")
		fmt.Println("Only the SberDisk Authorization cookie is extracted and validated; no Sber ID cookies are exported.")
	}
	var err error
	if interactive || *force {
		_, err = manager.ForceRefresh(ctx)
	} else {
		_, err = manager.Credentials(ctx)
	}
	if err != nil {
		if errors.Is(err, auth.ErrActionRequired) {
			return fmt.Errorf("%w: open interactive auth browser-login on trusted PC", auth.ErrActionRequired)
		}
		return err
	}
	// Manager can deliberately keep a still-unexpired token after a failed
	// renewal. For an unattended job, do not present that fallback as success.
	if state, statusErr := manager.Status(); state == "action_required" || statusErr != nil {
		return fmt.Errorf("%w: browser renewal incomplete; existing token was preserved", auth.ErrActionRequired)
	}
	fmt.Println("SberDisk JWT ready in protected token file for rclone; credentials not printed")
	return nil
}
