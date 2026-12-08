// Command sberdisk-rwhealth is a pure local journal inventory.
// It NEVER reads a token, calls the cloud, unmounts FUSE, mutates a
// journal or clears/retries a quarantined upload.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func encodeHealth(w io.Writer, format string, h sdk.SandboxQuarantineHealth) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(h)
	case "prometheus":
		// Fixed metric names. No input strings or cloud paths are printed.
		for _, item := range []struct {
			name  string
			value int64
		}{
			{"sberdisk_rw_quarantine_pending_total", int64(h.PendingTotal)},
			{"sberdisk_rw_quarantine_pending_bytes_known", h.PendingBytesKnown},
			{"sberdisk_rw_quarantine_legacy_v1", int64(h.LegacyV1)},
			{"sberdisk_rw_quarantine_missing_source_sha256", int64(h.MissingSourceSHA256)},
			{"sberdisk_rw_quarantine_review_age_exceeded", int64(h.OverReviewAge)},
			{"sberdisk_rw_quarantine_unknown_age", int64(h.UnknownAge)},
			{"sberdisk_rw_quarantine_future_timestamp", int64(h.FutureTimestamp)},
			{"sberdisk_rw_quarantine_alert", boolNumber(h.Alert)},
		} {
			if _, err := fmt.Fprintf(w, "%s %d\n", item.name, item.value); err != nil {
				return err
			}
		}
		return nil
	default:
		return errors.New("format must be json or prometheus")
	}
}
func boolNumber(v bool) int64 {
	if v {
		return 1
	}
	return 0
}
func run() error {
	root := flag.String("sandbox-root", "", "existing dedicated sandbox root")
	journal := flag.String("journal-dir", "", "existing private journal directory")
	reviewAge := flag.Duration("review-after", 24*time.Hour, "human review threshold (NOT session expiry)")
	maxPending := flag.Int("max-pending", 0, "maximum quarantined paths before alert")
	format := flag.String("format", "json", "json or prometheus")
	alertExit := flag.Bool("exit-on-alert", false, "exit with nonzero status when intervention is needed")
	flag.Parse()
	if *root == "" || *journal == "" {
		return errors.New("-sandbox-root and -journal-dir are required")
	}
	if *format != "json" && *format != "prometheus" {
		return errors.New("unsupported output format")
	}
	health, err := sdk.InspectSandboxQuarantineHealth(*root, *journal, time.Now().UTC(), *reviewAge, *maxPending)
	if err != nil {
		return err
	}
	if err := encodeHealth(os.Stdout, *format, health); err != nil {
		return err
	}
	if *alertExit && health.Alert {
		return errors.New("quarantine requires manual operator review")
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sberdisk-rwhealth:", err)
		os.Exit(1)
	}
}
