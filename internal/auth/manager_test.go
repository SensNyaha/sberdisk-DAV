package auth

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/sberdisk"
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
func TestManagerExpiredNeedsAction(t *testing.T) {
	store := filepath.Join(t.TempDir(), "token.json")
	_ = Save(store, sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(-time.Hour))})
	mgr := NewManager(store, nil)
	_, err := mgr.Credentials(context.Background())
	if err != ErrActionRequired {
		t.Fatalf("expected action required, got %v", err)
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
