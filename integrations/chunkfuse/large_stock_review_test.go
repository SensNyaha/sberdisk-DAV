//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// runLargeStockReviewWithLog persists a long-running read-only GC review's
// stdout/stderr immediately, rather than retaining it only after CombinedOutput
// returns. Heartbeats identify a slow planning phase in long offline runs.
// The resulting log remains available when the subprocess exits unsuccessfully.
func runLargeStockReviewWithLog(ctx context.Context, binary string, args []string, filename string, heartbeat func(time.Duration)) ([]byte, error) {
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdout = file
	cmd.Stderr = file
	start := time.Now()
	err = cmd.Start()
	if err == nil {
		waiting := make(chan error, 1)
		go func() { waiting <- cmd.Wait() }()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case err = <-waiting:
				goto finished
			case <-ticker.C:
				if heartbeat != nil {
					heartbeat(time.Since(start))
				}
			case <-ctx.Done():
				err = <-waiting
				goto finished
			}
		}
	}
finished:
	syncErr := file.Sync()
	closeErr := file.Close()
	log, readErr := os.ReadFile(filename)
	if len(log) > 8<<20 {
		return nil, errors.Join(err, syncErr, closeErr, readErr, fmt.Errorf("offline review diagnostic log exceeds 8 MiB"))
	}
	return log, errors.Join(err, syncErr, closeErr, readErr)
}
