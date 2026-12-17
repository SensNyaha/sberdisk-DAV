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

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func run() error {
	root := flag.String("sandbox-root", "", "exact dedicated sandbox root")
	account := flag.Bool("account", false, "inspect the dedicated account RW journal")
	journal := flag.String("journal-dir", "", "persistent private upload journal")
	full := flag.String("path", "", "full cloud path to inspect (never printed)")
	cloud := flag.Bool("read-cloud", false, "explicitly permit read-only metadata and bounded download")
	maxDownload := flag.Int64("max-download-bytes", 4<<20, "maximum allowed recovery download (default 4 MiB, configurable)")
	token := flag.String("token-file", "", "private JWT path; required only when -read-cloud")
	flag.Parse()
	if (*root != "") == *account || *journal == "" {
		return fmt.Errorf("required: exactly one of -sandbox-root or -account, plus -journal-dir")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if *full == "" {
		if *cloud {
			return fmt.Errorf("-read-cloud requires -path")
		}
		if *account {
			records, err := sdk.ListAccountPendingUploads(*journal)
			if err != nil {
				return err
			}
			return enc.Encode(records)
		}
		records, err := sdk.ListSandboxPendingUploads(*root, *journal)
		if err != nil {
			return err
		}
		return enc.Encode(records)
	}
	if !*cloud {
		var record sdk.PendingUploadInfo
		var err error
		if *account {
			record, err = sdk.ReadAccountPendingUpload(*journal, *full)
		} else {
			record, err = sdk.ReadSandboxPendingUpload(*root, *journal, *full)
		}
		if err != nil {
			return fmt.Errorf("pending path could not be resolved: %w", err)
		}
		return enc.Encode(record)
	}
	if *token == "" {
		return fmt.Errorf("read-only cloud verification requires -token-file")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c, err := sdk.NewReadOnly(backend.TokenFile{Path: *token})
	if err != nil {
		return err
	}
	var record sdk.PendingUploadInfo
	var verification sdk.UploadVerification
	if *account {
		record, verification, err = c.InspectAccountPendingUploadVerified(ctx, *journal, *full, *maxDownload)
	} else {
		record, verification, err = c.InspectSandboxPendingUploadVerified(ctx, *root, *journal, *full, *maxDownload)
	}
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
