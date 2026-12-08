package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
)

func pollingPolicy(interval, timeout time.Duration) (auth.PollPolicy, error) {
	if interval < 2*time.Second || interval > 24*time.Hour || timeout < time.Second || timeout > 5*time.Minute {
		return auth.PollPolicy{}, errors.New("poll interval must be 2s..24h and attempt timeout 1s..5m")
	}
	max := time.Hour
	if interval > max {
		max = interval
	}
	return auth.PollPolicy{Interval: interval, AttemptTimeout: timeout, MaxBackoff: max}, nil
}

func printPoll(prefix string) func(auth.PollEvent) {
	return func(e auth.PollEvent) {
		fmt.Printf("%s state=%s failures=%d next_in=%s\n", prefix, e.State, e.Failures, e.NextIn)
	}
}

func runRemoteWatch(args []string) error {
	fs := flag.NewFlagSet("auth remote-watch", flag.ContinueOnError)
	endpoint := fs.String("endpoint", "", "private literal-IP mTLS agent URL")
	name := fs.String("server-name", "", "expected TLS server identity")
	ca := fs.String("ca", "", "private CA certificate PEM")
	cert := fs.String("cert", "", "client certificate PEM")
	key := fs.String("key", "", "client private key PEM")
	file := fs.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "absolute private consumer token file")
	interval := fs.Duration("interval", 5*time.Minute, "pull interval; failed attempts back off up to at least 1h")
	timeout := fs.Duration("attempt-timeout", 45*time.Second, "deadline for each mTLS pull + provider verification")
	if fs.Parse(args) != nil {
		return errors.New("invalid remote watcher arguments")
	}
	if fs.NArg() != 0 || *endpoint == "" || *name == "" || *ca == "" || *cert == "" || *key == "" || !filepath.IsAbs(*file) {
		return errors.New("endpoint, server-name, CA/client pair and absolute private token-file required")
	}
	policy, err := pollingPolicy(*interval, *timeout)
	if err != nil {
		return err
	}
	remote := auth.RemoteSource{Endpoint: *endpoint, ServerName: *name, CAFile: *ca, CertFile: *cert, KeyFile: *key}
	if remote.ValidateEndpoint() != nil {
		return errors.New("invalid private agent endpoint/identity")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = auth.RunPeriodic(ctx, policy, func(ctx context.Context) (string, error) {
		changed, err := auth.SyncRemoteToken(ctx, remote, *file)
		if changed {
			return "updated", err
		}
		return "current", err
	}, printPoll("AUTH_REMOTE_WATCH"))
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
