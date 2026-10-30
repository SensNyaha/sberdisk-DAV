package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/go-sberdisk/internal/auth"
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
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *listen == "" || *ca == "" || *cert == "" || *key == "" || *file == "" {
		return errors.New("listen, ca, cert, key, token-file required")
	}
	server, err := auth.NewAgentServer(*listen, *ca, *cert, *key, *file)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		close(done)
	}()
	fmt.Println("Auth-agent listening on private overlay via mTLS (JWT only)")
	err = server.ListenAndServeTLS("", "")
	if errors.Is(err, context.Canceled) || errors.Is(err, os.ErrClosed) {
		return nil
	}
	if err == nil || errors.Is(err, context.Canceled) || err.Error() == "http: Server closed" {
		return nil
	}
	return err
}
