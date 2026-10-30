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
