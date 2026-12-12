package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// Normal website login entry point; no direct OIDC code/state manipulation.
const sberdiskBrowserURL = "https://files.sberdisk.ru/auth/login"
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

// sberDiskAuthCookie strictly identifies SberDisk's API cookie.
func sberDiskAuthCookie(c *network.Cookie) bool {
	return c != nil && c.Name == "Authorization" &&
		(c.Domain == "apigw.sberdisk.ru" || c.Domain == ".sberdisk.ru") &&
		strings.HasPrefix(c.Path, "/")
}

// scopedCookieDeletionPlan never touches Sber ID cookies. Deleting ONLY the
// SberDisk Authorization cookie from the dedicated profile ensures browser
// renewal cannot simply return the old JWT as if it had been refreshed.
func scopedCookieDeletionPlan(cookies []*network.Cookie) []network.DeleteCookiesParams {
	var result []network.DeleteCookiesParams
	for _, cookie := range cookies {
		if sberDiskAuthCookie(cookie) {
			result = append(result, network.DeleteCookiesParams{
				Name: "Authorization", Domain: cookie.Domain, Path: cookie.Path,
			})
		}
	}
	return result
}

// selectBrowserJWT accepts only a secure Authorization cookie scoped to the
// SberDisk API. It never accepts unrelated Sber ID or browser cookies.
// JWT expiry is an UNVERIFIED hint; the server must still validate the token.
func selectBrowserJWT(cookies []*network.Cookie, now time.Time) string {
	for _, cookie := range cookies {
		if !sberDiskAuthCookie(cookie) || !cookie.Secure {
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

// clickSberDiskLoginButton only activates a single visible, enabled
// control inside the website's known Sber ID login widget. It does not
// interact with Sber ID account confirmation, passwords, QR, MFA or OTP.
// The helper is opportunistic: if an iframe or layout differs, normal
// interactive sign-in is required rather than guessing a control.
func clickSberDiskLoginButton(parent context.Context) bool {
	const selectorScript = `(() => {
		if (location.hostname !== "files.sberdisk.ru") return "";
		const root = document.querySelector("#SberIDButton");
		if (!root) return "";
		const matches = [...root.querySelectorAll("button, a, [role='button']")]
			.filter(el => {
				const box = el.getBoundingClientRect();
				const style = getComputedStyle(el);
				return box.width > 0 && box.height > 0
					&& style.visibility !== "hidden" && style.display !== "none"
					&& !el.disabled && el.getAttribute("aria-disabled") !== "true";
			});
		if (matches.length !== 1) return "";
		const el = matches[0];
		if (el.matches("button")) return "#SberIDButton button";
		if (el.matches("a")) return "#SberIDButton a";
		return "#SberIDButton [role='button']";
	})()`
	ctx, cancel := context.WithTimeout(parent, 2500*time.Millisecond)
	defer cancel()
	selector, err := chromedp.Run(ctx, chromedp.Evaluate[string](selectorScript))
	if err != nil || selector == "" {
		return false
	}
	_, err = chromedp.Run(ctx, chromedp.Click(chromedp.CSS(selector)))
	return err == nil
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

	// Start the dedicated browser profile without visiting SberDisk, then
	// capture only its current SberDisk API cookie. Removing this cookie,
	// while preserving all Sber ID SSO cookies, allows a normal new login.
	if _, err := chromedp.Run(tab, chromedp.Navigate("about:blank")); err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("%w: browser start failed", ErrActionRequired)
	}
	existing, err := chromedp.Call(tab, network.GetCookies, network.GetCookiesParams{
		URLs: []string{sberdiskCookieURL},
	})
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("%w: cannot inspect SberDisk cookies", ErrActionRequired)
	}
	previousJWT := selectBrowserJWT(existing.Cookies, time.Now())
	for _, parameters := range scopedCookieDeletionPlan(existing.Cookies) {
		if _, err := chromedp.Call(tab, network.DeleteCookies, parameters); err != nil {
			return sberdisk.Credentials{}, fmt.Errorf("%w: cannot renew scoped cookie", ErrActionRequired)
		}
	}

	if _, err := chromedp.Run(tab, chromedp.Navigate(sberdiskBrowserURL)); err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("%w: login page navigation failed", ErrActionRequired)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastRejected := ""
	loginAttempts := 0
	lastLoginAttempt := time.Time{}
	approvalAttempts := 0
	lastApprovalAttempt := time.Time{}
	for {
		// The browser only exposes cookies applicable to apigw.sberdisk.ru.
		// Never read Sber ID SSO cookies, passwords, or OIDC codes.
		result, err := chromedp.Call(tab, network.GetCookies, network.GetCookiesParams{
			URLs: []string{sberdiskCookieURL},
		})
		if err == nil {
			jwt := selectBrowserJWT(result.Cookies, time.Now())
			// A valid old JWT is NOT proof that renewal succeeded.
			if jwt != "" && jwt != previousJWT && jwt != lastRejected {
				creds := sberdisk.Credentials{Authorization: jwt}
				verification, err := sberdisk.NewWithOptions(fixedCredentials{value: creds},
					sberdisk.ClientOptions{InsecureSkipVerify: b.InsecureSkipVerify})
				if err != nil {
					return sberdisk.Credentials{}, err
				}
				// The unverified expiry must never substitute for the
				// server's actual authorization response.
				if verification.ProfileReachable(ctx) == nil {
					return creds, nil
				}
				// Do not flood the API with the same rejected JWT.
				lastRejected = jwt
			}
		}
		// Only the first step is automated headlessly: the uniquely visible
		// Sber ID widget button on files.sberdisk.ru. Any subsequent Sber ID
		// identity confirmation, QR, password or MFA needs the user.
		if b.Headless && loginAttempts < 3 &&
			(lastLoginAttempt.IsZero() || time.Since(lastLoginAttempt) >= 12*time.Second) {
			lastLoginAttempt = time.Now()
			loginAttempts++
			if clickSberDiskLoginButton(tab) {
				fmt.Fprintln(os.Stderr, "SSO: SberDisk login button clicked")
			} else {
				fmt.Fprintln(os.Stderr, "SSO: SberDisk login button not found or not clickable")
			}
		}
		// Match the former Playwright behaviour at the recognised Sber ID
		// account-selection screen. Never click a generic approval button,
		// phone, QR or MFA form. Limit to two attempts with a cooldown.
		if b.Headless && approvalAttempts < 2 &&
			(lastApprovalAttempt.IsZero() || time.Since(lastApprovalAttempt) >= 12*time.Second) {
			lastApprovalAttempt = time.Now()
			if clickRecognizedAccountConfirmation(tab) {
				approvalAttempts++
				fmt.Fprintln(os.Stderr, "SSO: recognized-account confirmation clicked")
			}
		}
		if b.Headless && ssoInteractionRequired(tab) {
			return sberdisk.Credentials{}, ErrActionRequired
		}
		select {
		case <-ctx.Done():
			return sberdisk.Credentials{}, ErrActionRequired
		case <-ticker.C:
		}
	}
}
