// Command sberdisk-rwinspect is READ-ONLY. It cannot clear a quarantine,
// create/upload/overwrite/delete a cloud object, or replay a failed request.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"example.com/go-sberdisk-rclone/backend"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

func run() error {
	root := flag.String("sandbox-root", "", "exact dedicated sandbox root")
	journal := flag.String("journal-dir", "", "persistent private upload journal")
	full := flag.String("path", "", "full cloud path to inspect (never printed)")
	cloud := flag.Bool("read-cloud", false, "explicitly permit read-only metadata and bounded download")
	maxDownload := flag.Int64("max-download-bytes", 4<<20, "maximum allowed recovery download (default 4 MiB, max 100 MB)")
	token := flag.String("token-file", "", "private JWT path; required only when -read-cloud")
	flag.Parse()
	if *root == "" || *journal == "" {
		return fmt.Errorf("required: -sandbox-root and -journal-dir")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if *full == "" {
		if *cloud {
			return fmt.Errorf("-read-cloud requires -path")
		}
		records, err := sdk.ListSandboxPendingUploads(*root, *journal)
		if err != nil {
			return err
		}
		return enc.Encode(records)
	}
	record, err := sdk.ReadSandboxPendingUpload(*root, *journal, *full)
	if err != nil {
		return fmt.Errorf("pending path could not be resolved: %w", err)
	}
	if !*cloud {
		return enc.Encode(record)
	}
	if *token == "" {
		return fmt.Errorf("read-only cloud verification requires -token-file")
	}
	if *maxDownload < 0 || *maxDownload > sdk.SandboxMaxUploadBytes || record.ExpectedSize > *maxDownload {
		return fmt.Errorf("expected file exceeds configured read-only recovery download limit")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c, err := sdk.New(backend.TokenFile{Path: *token})
	if err != nil {
		return err
	}
	w, err := sdk.NewSandboxWriterWithJournal(c, *root, *journal)
	if err != nil {
		return err
	}
	verification, err := w.InspectUncertainUploadVerified(ctx, *full)
	if err != nil {
		return fmt.Errorf("read-only verification failed: %w", err)
	}
	return enc.Encode(struct {
		Pending sdk.PendingUploadInfo  `json:"pending"`
		Cloud   sdk.UploadVerification `json:"cloud"`
	}{record, verification})
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sberdisk-rwinspect:", err)
		os.Exit(1)
	}
}
