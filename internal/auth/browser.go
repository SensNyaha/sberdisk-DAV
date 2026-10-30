package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/go-sberdisk/pkg/sberdisk"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

const sberdiskBrowserURL = "https://files.sberdisk.ru/"
const sberdiskCookieURL = "https://apigw.sberdisk.ru/"

// BrowserRenewer uses Chrome/Edge with a dedicated persistent user-data-dir.
// Initial sign-in and all required MFA must be completed by the user.
// No passwords or Sber ID cookies are ever exposed to the SDK or auth-agent.
//
// With Headless=true, it reuses the dedicated profile and either refreshes
// the SberDisk JWT using the normal website flow or returns ErrActionRequired.
// It never simulates MFA or guesses undocumented OIDC requests.
type BrowserRenewer struct {
	BrowserPath        string
	ProfileDir         string
	Headless           bool
	InsecureSkipVerify bool // only for SDK-side verification of /profile
	PollInterval       time.Duration
}

type fixedCredentials struct{ value sberdisk.Credentials }

func (s fixedCredentials) Credentials(context.Context) (sberdisk.Credentials, error) {
	return s.value, nil
}

// selectBrowserJWT accepts only a secure Authorization cookie scoped to the
// SberDisk API. It never accepts unrelated Sber ID or browser cookies.
// JWT expiry is an UNVERIFIED hint; the server must still validate the token.
func selectBrowserJWT(cookies []*network.Cookie, now time.Time) string {
	for _, cookie := range cookies {
		if cookie == nil || cookie.Name != "Authorization" || !cookie.Secure ||
			(cookie.Domain != "apigw.sberdisk.ru" && cookie.Domain != ".sberdisk.ru") ||
			!strings.HasPrefix(cookie.Path, "/") {
			continue
		}
		token := strings.TrimSpace(cookie.Value)
		expiry, err := Times(token)
		if err != nil || !expiry.ExpiresAt.After(now.Add(time.Minute)) {
			continue
		}
		return token
	}
	return ""
}

func (b BrowserRenewer) Renew(ctx context.Context) (sberdisk.Credentials, error) {
	if b.BrowserPath == "" || b.ProfileDir == "" {
		return sberdisk.Credentials{}, errors.New("dedicated browser executable and profile directory required")
	}
	if _, err := os.Stat(b.BrowserPath); err != nil {
		return sberdisk.Credentials{}, errors.New("browser executable was not found")
	}
	profile, err := filepath.Abs(b.ProfileDir)
	if err != nil || profile == "" {
		return sberdisk.Credentials{}, errors.New("invalid dedicated browser profile directory")
	}
	if err := os.MkdirAll(profile, 0700); err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("create dedicated browser profile: %w", err)
	}
	interval := b.PollInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}

	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(b.BrowserPath), chromedp.UserDataDir(profile))
	if !b.Headless {
		opts = append(opts, chromedp.VisibleWindow)
	}
	allocator, closeAllocator := chromedp.NewExecAllocator(ctx, opts...)
	defer closeAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()

	if _, err := chromedp.Run(tab, chromedp.Navigate(sberdiskBrowserURL)); err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("%w: browser navigation failed", ErrActionRequired)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		// Only request cookies applicable to the SberDisk API; never list or
		// export Sber ID login cookies, browser storage, or passwords.
		result, err := chromedp.Call(tab, network.GetCookies, network.GetCookiesParams{
			URLs: []string{sberdiskCookieURL},
		})
		if err == nil {
			if jwt := selectBrowserJWT(result.Cookies, time.Now()); jwt != "" {
				creds := sberdisk.Credentials{Authorization: jwt}
				// A parsed JWT is not proof of validity. Confirm server acceptance
				// BEFORE handing it to Manager for atomic persistence.
				verification, err := sberdisk.NewWithOptions(fixedCredentials{value: creds},
					sberdisk.ClientOptions{InsecureSkipVerify: b.InsecureSkipVerify})
				if err != nil {
					return sberdisk.Credentials{}, err
				}
				if err := verification.ProfileReachable(ctx); err == nil {
					return creds, nil
				}
				// Stale cookies must not trigger repeated API requests during
				// an attended sign-in: wait for a different token.
				for {
					select {
					case <-ctx.Done():
						return sberdisk.Credentials{}, ErrActionRequired
					case <-ticker.C:
					}
					again, e := chromedp.Call(tab, network.GetCookies, network.GetCookiesParams{
						URLs: []string{sberdiskCookieURL},
					})
					if e != nil {
						continue
					}
					latest := selectBrowserJWT(again.Cookies, time.Now())
					if latest != "" && latest != jwt {
						break
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return sberdisk.Credentials{}, ErrActionRequired
		case <-ticker.C:
		}
	}
}
