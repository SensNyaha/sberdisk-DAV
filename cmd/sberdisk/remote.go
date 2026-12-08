package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
)

func runRemotePull(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("auth remote-pull", flag.ContinueOnError)
	endpoint := fs.String("endpoint", "", "agent HTTPS URL on private overlay IP")
	serverName := fs.String("server-name", "", "server TLS certificate identity")
	ca := fs.String("ca", "", "private CA certificate PEM")
	cert := fs.String("cert", "", "mTLS client certificate PEM")
	key := fs.String("key", "", "mTLS client key PEM")
	file := fs.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "private token store")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *endpoint == "" || *serverName == "" || *ca == "" || *cert == "" || *key == "" || *file == "" {
		return errors.New("endpoint, server-name, ca, cert, key, token-file required")
	}
	remote := auth.RemoteSource{Endpoint: *endpoint, ServerName: *serverName, CAFile: *ca, CertFile: *cert, KeyFile: *key}
	creds, err := remote.Renew(ctx)
	if err != nil {
		return err
	}
	if err := auth.Save(*file, creds); err != nil {
		return err
	}
	fmt.Println("SberDisk JWT atomically updated; no credentials printed")
	return nil
}

func runAgentServe(args []string) error {
	fs := flag.NewFlagSet("auth-agent serve", flag.ContinueOnError)
	listen := fs.String("listen", "", "private overlay listen IP:port")
	ca := fs.String("ca", "", "private CA certificate PEM")
	cert := fs.String("cert", "", "server certificate PEM")
	key := fs.String("key", "", "server key PEM")
	file := fs.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "private token store")
	browser := fs.String("browser-path", "", "optional trusted-PC Chrome/Edge for background renewal")
	profile := fs.String("profile-dir", "", "dedicated trusted-PC SSO profile; requires browser-path")
	checkInterval := fs.Duration("renew-check-interval", time.Hour, "background renewal eligibility check interval")
	renewTimeout := fs.Duration("renew-timeout", 45*time.Second, "background browser attempt deadline")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *listen == "" || *ca == "" || *cert == "" || *key == "" || *file == "" {
		return errors.New("listen, ca, cert, key, token-file required")
	}
	if (*browser == "") != (*profile == "") {
		return errors.New("browser-path and dedicated profile-dir must be supplied together")
	}
	if *browser == "" {
		invalid := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "renew-check-interval" || f.Name == "renew-timeout" {
				invalid = true
			}
		})
		if invalid {
			return errors.New("renewal options require browser-path and dedicated profile-dir")
		}
	}
	var manager *auth.Manager
	var policy auth.PollPolicy
	if *browser != "" {
		if !filepath.IsAbs(*browser) || !filepath.IsAbs(*profile) || !filepath.IsAbs(*file) {
			return errors.New("background browser, profile and token paths must be absolute")
		}
		var err error
		policy, err = pollingPolicy(*checkInterval, *renewTimeout)
		if err != nil {
			return err
		}
		manager = auth.NewManager(*file, auth.BrowserRenewer{BrowserPath: *browser, ProfileDir: *profile, Headless: true})
	}
	server, err := auth.NewAgentServer(*listen, *ca, *cert, *key, *file)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var workerDone chan error
	if manager != nil {
		workerDone = make(chan error, 1)
		go func() {
			workerDone <- auth.RunPeriodic(ctx, policy, auth.VerifiedRenewalStep(manager), printPoll("AUTH_AGENT_RENEW"))
		}()
	}
	defer func() {
		stop()
		if workerDone != nil {
			<-workerDone
		}
	}()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		close(done)
	}()
	fmt.Println("Auth-agent listening on private overlay via mTLS (JWT only)")
	err = server.ServeTLS(listener, "", "")
	if errors.Is(err, context.Canceled) || errors.Is(err, os.ErrClosed) {
		return nil
	}
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
