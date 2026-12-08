package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestV117Failed401RefreshSingleAttemptPerCooldown(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	now := time.Now()
	old := makeJWT(now.Add(20 * 24 * time.Hour))
	if err := Save(file, sberdisk.Credentials{Authorization: old}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	succeed := false
	fresh := makeJWT(now.Add(30 * 24 * time.Hour))
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		if !succeed {
			return sberdisk.Credentials{}, ErrActionRequired
		}
		return sberdisk.Credentials{Authorization: fresh}, nil
	}))
	m.now = func() time.Time { return now }
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !errors.Is(m.RefreshIfUnchanged(context.Background(), old), ErrActionRequired) {
				t.Error("401 refresh must require action")
			}
		}()
	}
	wg.Wait()
	if calls != 1 {
		t.Fatalf("failed refresh attempts=%d, want one per cooldown", calls)
	}
	kept, err := m.Store.Credentials(context.Background())
	if err != nil || kept.Authorization != old {
		t.Fatal("failed refresh replaced the original credentials")
	}
	// Explicit operator refresh is allowed to override the automatic cooldown.
	if _, err := m.ForceRefresh(context.Background()); !errors.Is(err, ErrActionRequired) || calls != 2 {
		t.Fatal("operator override did not attempt a fresh renewal")
	}
	if !errors.Is(m.RefreshIfUnchanged(context.Background(), old), ErrActionRequired) || calls != 2 {
		t.Fatal("automatic request bypassed refreshed cooldown")
	}
	now = now.Add(m.RetryInterval)
	succeed = true
	if err := m.RefreshIfUnchanged(context.Background(), old); err != nil || calls != 3 {
		t.Fatal("renewal did not recover after cooldown")
	}
	for i := 0; i < 4; i++ {
		if m.RefreshIfUnchanged(context.Background(), old) != nil {
			t.Fatal("old in-flight 401 ignored rotated credentials")
		}
	}
	if calls != 3 {
		t.Fatal("old in-flight responses caused another refresh")
	}
	if state, err := m.Status(); state != "ready" || err != nil {
		t.Fatal("successful refresh did not clear failure status")
	}
}

func TestV117MissingStoreFailureIsThrottledAndExternalRotationCanRecover(t *testing.T) {
	now := time.Now()
	file := filepath.Join(t.TempDir(), "token.json")
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{}, ErrActionRequired
	}))
	m.now = func() time.Time { return now }
	for i := 0; i < 10; i++ {
		if _, err := m.Credentials(context.Background()); !errors.Is(err, ErrActionRequired) {
			t.Fatal("missing store did not require action")
		}
	}
	if calls != 1 {
		t.Fatalf("missing-store refresh attempts=%d, want one", calls)
	}
	// A different current credential is a different failure generation;
	// an earlier failure must not suppress its first legitimate 401 refresh.
	newJWT := makeJWT(now.Add(20 * 24 * time.Hour))
	if Save(file, sberdisk.Credentials{Authorization: newJWT}) != nil {
		t.Fatal("external rotation fixture failed")
	}
	if !errors.Is(m.RefreshIfUnchanged(context.Background(), newJWT), ErrActionRequired) || calls != 2 {
		t.Fatal("old cooldown blocked a different credential generation")
	}
	if !errors.Is(m.RefreshIfUnchanged(context.Background(), newJWT), ErrActionRequired) || calls != 2 {
		t.Fatal("new generation failure was not throttled")
	}
}

func TestV117PreemptiveFailureDoesNotRestartFor401(t *testing.T) {
	now := time.Now()
	file := filepath.Join(t.TempDir(), "token.json")
	old := makeJWT(now.Add(time.Hour))
	if Save(file, sberdisk.Credentials{Authorization: old}) != nil {
		t.Fatal("fixture save failed")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{}, ErrActionRequired
	}))
	m.now = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		c, err := m.Credentials(context.Background())
		if err != nil || c.Authorization != old {
			t.Fatal("pre-expiry fallback lost current credentials")
		}
		if !errors.Is(m.RefreshIfUnchanged(context.Background(), old), ErrActionRequired) {
			t.Fatal("rejected current token did not surface failed renewal")
		}
	}
	if calls != 1 {
		t.Fatalf("preemptive/401 refresh attempts=%d, want one", calls)
	}
}

func TestV117UnchangedTokenIsNotSuccessfulRenewal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := makeJWT(time.Now().Add(time.Hour))
	if Save(file, sberdisk.Credentials{Authorization: old}) != nil {
		t.Fatal("fixture save failed")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{Authorization: old}, nil
	}))
	for i := 0; i < 10; i++ {
		if !errors.Is(m.RefreshIfUnchanged(context.Background(), old), ErrActionRequired) {
			t.Fatal("unchanged token presented as renewed")
		}
	}
	if calls != 1 {
		t.Fatal("unchanged-token failure did not share cooldown")
	}
	if state, err := m.Status(); state != "action_required" || !errors.Is(err, ErrActionRequired) {
		t.Fatal("unchanged token cleared failure status")
	}
}

func TestV117PartiallyDecodedStoreSharesMissingStoreCooldown(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	if os.WriteFile(file, []byte(`{"authorization":"partial-fixture","api_session":42}`), 0600) != nil {
		t.Fatal("invalid store fixture unavailable")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{}, ErrActionRequired
	}))
	for i := 0; i < 10; i++ {
		if _, err := m.Credentials(context.Background()); !errors.Is(err, ErrActionRequired) {
			t.Fatal("invalid store did not require action")
		}
	}
	if calls != 1 {
		t.Fatalf("partially decoded store refresh attempts=%d, want one", calls)
	}
}

func TestV117ExternalRotationDiscardsOldGenerationFailure(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old, fresh := makeJWT(time.Now().Add(20*24*time.Hour)), makeJWT(time.Now().Add(30*24*time.Hour))
	if Save(file, sberdisk.Credentials{Authorization: old}) != nil {
		t.Fatal("fixture save failed")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{}, ErrActionRequired
	}))
	if !errors.Is(m.RefreshIfUnchanged(context.Background(), old), ErrActionRequired) {
		t.Fatal("initial failure missing")
	}
	if Save(file, sberdisk.Credentials{Authorization: fresh}) != nil {
		t.Fatal("external rotation fixture failed")
	}
	got, err := m.Credentials(context.Background())
	if err != nil || got.Authorization != fresh || calls != 1 {
		t.Fatal("external replacement triggered unnecessary renewal")
	}
	if state, err := m.Status(); state != "ready" || err != nil {
		t.Fatal("failure of an old credential generation survived replacement")
	}
}
