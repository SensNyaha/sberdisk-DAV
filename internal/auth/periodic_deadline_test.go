package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// A successful profile probe must not allow the status check to wait
// behind a competing browser renewal beyond the caller's own deadline.
func TestVerifiedRenewalStatusWaitHonorsDeadline(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(20 * 24 * time.Hour))}
	if err := Save(file, old); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	m := NewManager(file, RenewFunc(func(ctx context.Context) (sberdisk.Credentials, error) {
		close(entered)
		select {
		case <-release:
			return sberdisk.Credentials{}, ErrActionRequired
		case <-ctx.Done():
			return sberdisk.Credentials{}, ctx.Err()
		}
	}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	defer func() {
		close(release)
		select {
		case <-finished:
		case <-time.After(2 * time.Second):
			t.Error("competing renewal did not finish")
		}
	}()
	step := verifiedRenewalStep(m, func(_ context.Context, c sberdisk.Credentials) error {
		if c != old {
			t.Error("unexpected verified credential")
		}
		go func() {
			defer close(finished)
			_, _ = m.ForceRefresh(ctx)
		}()
		select {
		case <-entered:
		case <-ctx.Done():
			return ctx.Err()
		}
		return nil
	})
	attempt, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	type result struct {
		state string
		err   error
	}
	done := make(chan result, 1)
	go func() {
		state, err := step(attempt)
		done <- result{state, err}
	}()
	select {
	case got := <-done:
		if got.state != "" || !errors.Is(got.err, context.DeadlineExceeded) {
			t.Fatalf("status wait returned %q, %v", got.state, got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("status wait escaped caller deadline")
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(before) {
		t.Fatal("timed-out status wait changed credential file", err)
	}
}

func TestPeriodicRejectsLateSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var events []PollEvent
	err := RunPeriodic(ctx, PollPolicy{Interval: time.Millisecond, AttemptTimeout: 5 * time.Millisecond, MaxBackoff: 4 * time.Millisecond},
		func(attempt context.Context) (string, error) {
			if len(events) < 2 {
				<-attempt.Done()
				return "updated", nil
			}
			return "current", nil
		}, func(e PollEvent) {
			events = append(events, e)
			if len(events) == 3 {
				cancel()
			}
		})
	if !errors.Is(err, context.Canceled) || len(events) != 3 {
		t.Fatal("poller did not terminate", err)
	}
	want := []PollEvent{
		{State: "retry", Failures: 1, NextIn: time.Millisecond},
		{State: "retry", Failures: 2, NextIn: 2 * time.Millisecond},
		{State: "current", Failures: 0, NextIn: time.Millisecond},
	}
	for i, e := range events {
		if e != want[i] {
			t.Fatalf("poll event %d = %+v, want %+v", i, e, want[i])
		}
	}
}
