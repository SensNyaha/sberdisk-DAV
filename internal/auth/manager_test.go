package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func makeJWT(exp time.Time) string {
	json := fmt.Sprintf(`{"expiredAt":%d}`, exp.Unix())
	return "header." + base64.RawURLEncoding.EncodeToString([]byte(json)) + ".sig"
}
func TestManagerRefreshAndAtomicStore(t *testing.T) {
	store := filepath.Join(t.TempDir(), "token.json")
	if err := Save(store, sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(2 * time.Hour))}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	fresh := makeJWT(time.Now().Add(30 * 24 * time.Hour))
	mgr := NewManager(store, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{Authorization: fresh}, nil
	}))
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, e := mgr.Credentials(context.Background())
			if e == nil && c.Authorization != fresh {
				e = fmt.Errorf("stale token")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if calls != 1 {
		t.Fatalf("expected single refresh; got %d", calls)
	}
	persisted, e := (FileSource{Path: store}).Credentials(context.Background())
	if e != nil || persisted.Authorization != fresh {
		t.Fatalf("persisted: %v", e)
	}
}

func TestManagerCancelledWaitersDoNotStartAnotherRenewal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := makeJWT(time.Now().Add(time.Hour))
	fresh := makeJWT(time.Now().Add(30 * 24 * time.Hour))
	if err := Save(file, sberdisk.Credentials{Authorization: old}); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		if calls == 1 {
			close(started)
			<-release
		}
		return sberdisk.Credentials{Authorization: fresh}, nil
	}))
	var workers sync.WaitGroup
	defer workers.Wait()
	finish := sync.OnceFunc(func() { close(release) })
	defer finish()
	renewal := make(chan error, 1)
	workers.Go(func() {
		_, err := m.ForceRefresh(t.Context())
		renewal <- err
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("renewal did not reach its source")
	}

	for _, tc := range []struct {
		name string
		call func(context.Context) error
	}{
		{"credentials", func(ctx context.Context) error { _, err := m.Credentials(ctx); return err }},
		{"forced refresh", func(ctx context.Context) error { _, err := m.ForceRefresh(ctx); return err }},
		{"401 refresh", func(ctx context.Context) error { return m.RefreshIfUnchanged(ctx, old) }},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
		defer cancel()
		result := make(chan error, 1)
		workers.Go(func() { result <- tc.call(ctx) })
		select {
		case err := <-result:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("%s lost its deadline: %v", tc.name, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s waited past its deadline for another renewal", tc.name)
		}
	}
	if current, err := m.Store.Credentials(t.Context()); err != nil || current.Authorization != old {
		t.Fatal("a cancelled waiter changed the credential file", err)
	}
	finish()
	if err := <-renewal; err != nil {
		t.Fatal(err)
	}
	workers.Wait()
	if current, err := m.Credentials(t.Context()); err != nil || current.Authorization != fresh || calls != 1 {
		t.Fatalf("expected the original renewal to commit once, got %d calls and %v", calls, err)
	}
}

func TestManagerExpiredNeedsAction(t *testing.T) {
	store := filepath.Join(t.TempDir(), "token.json")
	_ = Save(store, sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(-time.Hour))})
	mgr := NewManager(store, nil)
	_, err := mgr.Credentials(context.Background())
	if err != ErrActionRequired {
		t.Fatalf("expected action required, got %v", err)
	}
}

func TestManagerKeepsCredentialsPublishedDuringRenewal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: "original"}
	imported := sberdisk.Credentials{Authorization: old.Authorization, APISession: "new-session"}
	if err := Save(file, old); err != nil {
		t.Fatal(err)
	}
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		// Model another process publishing while the renewal request is in flight.
		if err := Save(file, imported); err != nil {
			return sberdisk.Credentials{}, err
		}
		return sberdisk.Credentials{Authorization: "slow-candidate"}, nil
	}))
	if got, err := m.ForceRefresh(t.Context()); err != nil || got != imported {
		t.Fatal("renewal did not return the credentials already published", err)
	}
	if got, err := m.Store.Credentials(t.Context()); err != nil || got != imported {
		t.Fatal("renewal overwrote credentials already published", err)
	}
}
func TestOverlayIP(t *testing.T) {
	for _, test := range []struct {
		IP string
		OK bool
	}{
		{"127.0.0.1", true}, {"100.100.1.2", true}, {"10.5.5.1", true},
		{"192.168.2.7", true}, {"172.16.0.1", true}, {"fd7a:115c::1", true},
		{"8.8.8.8", false}, {"1.1.1.1", false}, {"example.org", false},
	} {
		if got := OverlayIP(test.IP); got != test.OK {
			t.Errorf("%s: %v", test.IP, got)
		}
	}
}
