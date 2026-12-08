package auth

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestV120Server401OverridesDistantExpiryOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(20 * 24 * time.Hour))}
	next := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(30 * 24 * time.Hour))}
	if Save(file, old) != nil {
		t.Fatal("fixture save")
	}
	var calls atomic.Int32
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) { calls.Add(1); return next, nil }))
	step := verifiedRenewalStep(m, func(_ context.Context, c sberdisk.Credentials) error {
		if c == old {
			return &sberdisk.APIError{StatusCode: http.StatusUnauthorized}
		}
		if c != next {
			t.Error("unexpected credential generation")
		}
		return nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := step(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("renewal calls=%d", calls.Load())
	}
	got, _ := m.Store.Credentials(context.Background())
	if got != next {
		t.Fatal("server-authorized replacement not retained")
	}
}

func TestV120OnlyUnauthorizedStartsBrowser(t *testing.T) {
	for _, rejected := range []error{context.DeadlineExceeded, errors.New("TLS fixture failure"), &sberdisk.APIError{StatusCode: 403}, &sberdisk.APIError{StatusCode: 429}, &sberdisk.APIError{StatusCode: 503}} {
		file := filepath.Join(testtemp.Dir(t), "token.json")
		old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(30 * 24 * time.Hour))}
		if Save(file, old) != nil {
			t.Fatal("fixture save")
		}
		calls := 0
		m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
			calls++
			return sberdisk.Credentials{}, ErrActionRequired
		}))
		_, err := verifiedRenewalStep(m, func(context.Context, sberdisk.Credentials) error { return rejected })(context.Background())
		got, _ := m.Store.Credentials(context.Background())
		if !errors.Is(err, rejected) || calls != 0 || got != old {
			t.Fatal("non-401 caused renewal or replaced the token")
		}
	}
}

func TestV120RejectedTokenFailureSharesCooldown(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(30 * 24 * time.Hour))}
	if Save(file, old) != nil {
		t.Fatal("fixture save")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{}, ErrActionRequired
	}))
	step := verifiedRenewalStep(m, func(context.Context, sberdisk.Credentials) error { return &sberdisk.APIError{StatusCode: 401} })
	for i := 0; i < 10; i++ {
		if _, err := step(context.Background()); !errors.Is(err, ErrActionRequired) {
			t.Fatal("renewal failure hidden")
		}
	}
	got, _ := m.Store.Credentials(context.Background())
	if calls != 1 || got != old {
		t.Fatal("cooldown bypass or credential loss")
	}
}

func TestV120ReplacementVerificationDoesNotRefreshTwice(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(20 * 24 * time.Hour))}
	if Save(file, old) != nil {
		t.Fatal("fixture save")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(30 * 24 * time.Hour))}, nil
	}))
	_, err := verifiedRenewalStep(m, func(context.Context, sberdisk.Credentials) error { return &sberdisk.APIError{StatusCode: 401} })(context.Background())
	if !sberdisk.IsStatus(err, 401) || calls != 1 {
		t.Fatal("replacement failure was hidden or caused recursive login")
	}
}

func TestV120UsableFallbackDoesNotHideFailedPreemptiveRenewal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(time.Hour))}
	if Save(file, old) != nil {
		t.Fatal("fixture save")
	}
	calls := 0
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		calls++
		return sberdisk.Credentials{}, ErrActionRequired
	}))
	step := verifiedRenewalStep(m, func(context.Context, sberdisk.Credentials) error { return nil })
	if _, err := step(context.Background()); !errors.Is(err, ErrActionRequired) {
		t.Fatal("provider-accepted fallback hid the renewal failure")
	}
	got, _ := m.Store.Credentials(context.Background())
	if calls != 1 || got != old {
		t.Fatal("fallback lost or browser retried after successful profile probe")
	}
}
