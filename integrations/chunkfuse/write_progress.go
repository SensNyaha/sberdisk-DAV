//go:build linux

package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// A diagnostic-only timer does not cancel the caller, interrupt a mutation,
// or acquire a namespace/volume lock. Bound the number of reports per write.
func watchTreeWrite(ctx context.Context, first, interval time.Duration, report func(chunkfs.WritePhase, time.Duration, bool)) (context.Context, func()) {
	ctx, progress := chunkfs.WithWriteProgress(ctx)
	start := time.Now()
	var mu sync.Mutex
	var timer *time.Timer
	done, reports := false, 0
	mu.Lock()
	timer = time.AfterFunc(first, func() {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return
		}
		reports++
		report(progress.Phase(), time.Since(start), false)
		if reports < 3 {
			timer.Reset(interval)
		}
	})
	mu.Unlock()
	return ctx, func() {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return
		}
		done = true
		timer.Stop()
		elapsed := time.Since(start)
		if reports != 0 || elapsed >= first {
			report(progress.Phase(), elapsed, true)
		}
	}
}

func traceTreeWrite(ctx context.Context) (context.Context, func()) {
	return watchTreeWrite(ctx, 30*time.Second, 60*time.Second, func(phase chunkfs.WritePhase, elapsed time.Duration, returned bool) {
		log.Printf("CHUNKFS_SLOW_WRITE phase=%s elapsed_ms=%d returned=%t", phase.String(), elapsed.Milliseconds(), returned)
	})
}
