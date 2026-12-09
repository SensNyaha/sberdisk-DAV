package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func runReplacement(args []string) error {
	if len(args) == 0 || (args[0] != "inspect" && args[0] != "recover" && args[0] != "resume") {
		return errors.New("use: replacement inspect|recover|resume")
	}
	fs := flag.NewFlagSet("replacement "+args[0], flag.ContinueOnError)
	token := fs.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "protected token JSON")
	root := fs.String("sandbox-root", "", "original SberDisk sandbox root")
	journal := fs.String("journal-dir", "", "absolute path to the original private journal directory")
	target := fs.String("target", "", "exact original target path in the sandbox")
	timeout := fs.Duration("timeout", 10*time.Minute, "deadline for complete object verification")
	var transaction *string
	if args[0] != "inspect" {
		transaction = fs.String("transaction", "", "exact transaction ID returned by inspect")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || *token == "" || *root == "" || *target == "" || !filepath.IsAbs(*journal) || *timeout <= 0 {
		return errors.New("token-file, sandbox-root, target, absolute journal-dir and positive timeout required")
	}
	if transaction != nil && *transaction == "" {
		return fmt.Errorf("%s requires --transaction from replacement inspect", args[0])
	}
	if args[0] == "inspect" || args[0] == "recover" {
		// Inspection and published-state recovery use a client that rejects
		// every cloud mutation. Recovery may only commit the verified local log.
		client, err := sberdisk.NewReadOnly(auth.FileSource{Path: *token})
		if err != nil {
			return err
		}
		inspector, err := sberdisk.NewSandboxReplacementInspectorWithJournal(client, *root, *journal)
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		ctx, cancel := context.WithTimeout(ctx, *timeout)
		defer cancel()
		if args[0] == "inspect" {
			result, err := inspector.InspectReplacement(ctx, *target)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		result, err := inspector.RecoverPublishedReplacement(ctx, *target, *transaction)
		if err != nil {
			return err
		}
		_, err = fmt.Printf("replacement complete transaction=%s current_id=%d backup_id=%d\n", result.Transaction, result.Current.ID, result.Backup.ID)
		return err
	}
	client, err := sberdisk.New(auth.FileSource{Path: *token})
	if err != nil {
		return err
	}
	writer, err := sberdisk.NewSandboxWriterWithJournal(client, *root, *journal)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	result, err := writer.ResumeReplacement(ctx, *target, *transaction)
	if err != nil {
		return err
	}
	_, err = fmt.Printf("replacement complete transaction=%s current_id=%d backup_id=%d\n", result.Transaction, result.Current.ID, result.Backup.ID)
	return err
}
