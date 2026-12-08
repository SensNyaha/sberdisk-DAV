package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type PollPolicy struct{ Interval, AttemptTimeout, MaxBackoff time.Duration }
type PollEvent struct {
	State    string
	Failures int
	NextIn   time.Duration
}

func (p PollPolicy) Validate() error {
	if p.Interval <= 0 || p.AttemptTimeout <= 0 || p.MaxBackoff < p.Interval {
		return errors.New("invalid credential polling policy")
	}
	return nil
}

// RunPeriodic executes one step at a time, including on startup. Each
// attempt has a deadline. Failures back off; no raw error or token enters
// the observer. The step must honor context cancellation.
func RunPeriodic(ctx context.Context, p PollPolicy, step func(context.Context) (string, error), observe func(PollEvent)) error {
	if p.Validate() != nil || step == nil {
		return errors.New("invalid credential polling configuration")
	}
	failures := 0
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		attempt, cancel := context.WithTimeout(ctx, p.AttemptTimeout)
		state, err := step(attempt)
		// A step returning success after its own deadline cannot report ready.
		// Read the deadline error before canceling a completed attempt.
		if attemptErr := attempt.Err(); attemptErr != nil {
			err = attemptErr
		}
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		delay := p.Interval
		if err != nil {
			if failures < 64 {
				failures++
			}
			state = "retry"
			if errors.Is(err, ErrActionRequired) {
				state = "action_required"
			}
			for i := 1; i < failures && delay < p.MaxBackoff; i++ {
				if delay > p.MaxBackoff/2 {
					delay = p.MaxBackoff
				} else {
					delay *= 2
				}
			}
		} else {
			failures = 0
			switch state {
			case "ready", "current", "updated":
			default:
				state = "ready"
			}
		}
		if observe != nil {
			observe(PollEvent{State: state, Failures: failures, NextIn: delay})
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// RenewalStep is used by an agent BACKGROUND worker. The HTTP handler
// continues reading FileSource directly while browser renewal is in flight.
func RenewalStep(m *Manager) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		if m == nil {
			return "", ErrActionRequired
		}
		if _, err := m.Credentials(ctx); err != nil {
			return "", err
		}
		state, err := m.StatusContext(ctx)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if state != "ready" || err != nil {
			return "", ErrActionRequired
		}
		return "ready", nil
	}
}

// VerifiedRenewalStep also checks server authority, even when JWT claims
// suggest a distant expiry. Only an actual 401 requests one bounded refresh;
// transport errors, 403 and provider outages never launch a browser login.
func VerifiedRenewalStep(m *Manager) func(context.Context) (string, error) {
	return verifiedRenewalStep(m, verifyServiceToken)
}

func verifyServiceToken(ctx context.Context, creds sberdisk.Credentials) error {
	client, err := sberdisk.New(fixedCredentials{value: creds})
	if err != nil {
		return err
	}
	return client.ProfileReachable(ctx)
}

func verifiedRenewalStep(m *Manager, verify func(context.Context, sberdisk.Credentials) error) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		if m == nil || verify == nil {
			return "", ErrActionRequired
		}
		current, err := m.Credentials(ctx)
		if err != nil {
			return "", err
		}
		err = verify(ctx, current)
		if err == nil {
			// Do not hide a failed preemptive renewal behind a usable fallback.
			state, failure := m.StatusContext(ctx)
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if state != "ready" || failure != nil {
				return "", ErrActionRequired
			}
			return "ready", nil
		}
		if !sberdisk.IsStatus(err, http.StatusUnauthorized) {
			return "", err
		}
		if err := m.RefreshIfUnchanged(ctx, current.Authorization); err != nil {
			return "", err
		}
		next, err := m.Store.Credentials(ctx)
		if err != nil {
			return "", err
		}
		// Never retry a rejected replacement or recurse into another refresh.
		if err := verify(ctx, next); err != nil {
			return "", err
		}
		return "updated", nil
	}
}

// SyncRemoteToken verifies the agent's candidate with the provider before
// reporting it current or replacing the store. Verification failures
// preserve the credential file.
func SyncRemoteToken(ctx context.Context, source Renewer, file string) (bool, error) {
	return syncRemoteToken(ctx, source, file, verifyServiceToken)
}

func syncRemoteToken(ctx context.Context, source Renewer, file string, verify func(context.Context, sberdisk.Credentials) error) (bool, error) {
	store := FileSource{Path: file}
	return syncRemoteTokenWithSaver(ctx, source, store, verify, store.saveIfCurrent)
}

func syncRemoteTokenWithSaver(ctx context.Context, source Renewer, store FileSource, verify func(context.Context, sberdisk.Credentials) error,
	save func(context.Context, tokenRevision, sberdisk.Credentials) (sberdisk.Credentials, bool, error)) (bool, error) {
	if source == nil || store.Path == "" || verify == nil || save == nil {
		return false, errors.New("remote source and private token file required")
	}
	starting, err := store.snapshot()
	if err != nil {
		return false, errors.New("cannot inspect remote credential store")
	}
	next, err := source.Renew(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	next.Authorization = strings.TrimSpace(next.Authorization)
	if next.Authorization == "" || next.APISession != "" {
		return false, ErrActionRequired
	}
	if err := verify(ctx, next); err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if sberdisk.IsStatus(err, http.StatusUnauthorized) {
			return false, ErrActionRequired
		}
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	current, updated, err := save(ctx, starting.revision, next)
	if err != nil {
		// Atomic replacement may already be visible even when the caller's
		// context is canceled. Preserve that durability uncertainty so callers
		// do not mistake it for a definitely unapplied cancellation.
		if errors.Is(err, ErrCredentialDurabilityUncertain) {
			return false, ErrCredentialDurabilityUncertain
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, errors.New("cannot persist verified remote credential")
	}
	if current != next {
		// The current credential belongs to another writer and was not verified.
		return false, errTokenChanged
	}
	return updated, nil
}
