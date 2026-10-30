package auth

import (
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
)

func browserToken(expiry time.Time) string {
	payload := fmt.Sprintf(`{"createdAt":1700000000,"expiredAt":%d}`, expiry.Unix())
	return base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`)) + "." +
		base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".fixture-signature"
}

func TestSelectBrowserJWTOnlySecureSberDiskScope(t *testing.T) {
	now := time.Now()
	good := browserToken(now.Add(7 * 24 * time.Hour))
	rejected := []*network.Cookie{
		{Name: "Authorization", Value: good, Domain: "id.sber.ru", Path: "/", Secure: true},
		{Name: "api_session", Value: good, Domain: "apigw.sberdisk.ru", Path: "/", Secure: true},
		{Name: "Authorization", Value: good, Domain: "apigw.sberdisk.ru", Path: "/", Secure: false},
		{Name: "Authorization", Value: good, Domain: "apigw.sberdisk.ru.evil.example", Path: "/", Secure: true},
		{Name: "Authorization", Value: browserToken(now.Add(-time.Hour)), Domain: "apigw.sberdisk.ru", Path: "/", Secure: true},
	}
	if got := selectBrowserJWT(rejected, now); got != "" {
		t.Fatal("accepted a cookie outside the allowed API scope")
	}
	accepted := append(rejected, &network.Cookie{Name: "Authorization", Value: good,
		Domain: ".sberdisk.ru", Path: "/", Secure: true})
	if got := selectBrowserJWT(accepted, now); got != good {
		t.Fatal("did not accept secure SberDisk Authorization JWT")
	}
}

func TestBrowserMissingExecutableFailsWithoutStoringSecrets(t *testing.T) {
	_, err := (BrowserRenewer{BrowserPath: "/nonexistent/browser", ProfileDir: t.TempDir()}).
		Renew(t.Context())
	if err == nil {
		t.Fatal("expected missing browser failure")
	}
}

func TestScopedCookieDeletionPlanPreservesSSO(t *testing.T) {
	cookies := []*network.Cookie{
		{Name: "Authorization", Domain: ".sberdisk.ru", Path: "/", Secure: true},
		{Name: "Authorization", Domain: "apigw.sberdisk.ru", Path: "/auth", Secure: true},
		{Name: "Authorization", Domain: "id.sber.ru", Path: "/", Secure: true},
		{Name: "api_session", Domain: ".sberdisk.ru", Path: "/", Secure: true},
		{Name: "SID", Domain: "online.sberbank.ru", Path: "/", Secure: true},
		{Name: "Authorization", Domain: "apigw.sberdisk.ru.evil.example", Path: "/", Secure: true},
		nil,
	}
	plan := scopedCookieDeletionPlan(cookies)
	if len(plan) != 2 {
		t.Fatalf("must delete exactly the two scoped SberDisk authorization cookies; got %d", len(plan))
	}
	expected := map[string]bool{
		".sberdisk.ru|/":          true,
		"apigw.sberdisk.ru|/auth": true,
	}
	for _, item := range plan {
		if item.Name != "Authorization" || !expected[item.Domain+"|"+item.Path] {
			t.Fatal("plan touched non-SberDisk cookies")
		}
		delete(expected, item.Domain+"|"+item.Path)
	}
	if len(expected) != 0 {
		t.Fatal("missing SberDisk cookie deletion")
	}
}
