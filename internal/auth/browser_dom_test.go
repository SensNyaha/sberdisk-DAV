package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// Uses a fresh EMPTY headless profile and about:blank fixtures only. It
// never opens Sber ID, reads cookies, disables TLS or Chromium's sandbox.
func TestV117ConfirmationDOMRequiresNoInteractiveFields(t *testing.T) {
	if os.Getenv("SBERDISK_BROWSER_DOM_TEST") != "1" {
		t.Skip("explicit local browser DOM test opt-in required")
	}
	browser := os.Getenv("SBERDISK_BROWSER_TEST_PATH")
	if !filepath.IsAbs(browser) {
		t.Fatal("absolute test browser path required")
	}
	if _, err := os.Stat(browser); err != nil {
		t.Fatal("test browser unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(browser), chromedp.UserDataDir(t.TempDir()))
	allocator, closeAllocator := chromedp.NewExecAllocator(ctx, opts...)
	defer closeAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()
	if _, err := chromedp.Run(tab, chromedp.Navigate("about:blank")); err != nil {
		t.Fatal("fresh offline browser start failed")
	}
	for _, tc := range []struct {
		name, html, host string
		want             bool
	}{
		{"known_account", `<p>Это вы?</p><button>Да, это я</button>`, "id.sber.ru", true},
		{"phone", `<p>Это вы?</p><input type="tel"><button>Продолжить</button>`, "id.sber.ru", false},
		{"otp", `<p>Это вы? Введите код</p><input inputmode="numeric"><button>Продолжить</button>`, "id.sber.ru", false},
		{"password", `<p>Подтвердите аккаунт</p><input type="password"><button>Да</button>`, "id.sber.ru", false},
		{"qr", `<p>Это вы? Сканируйте QR-код</p><button>Продолжить</button>`, "id.sber.ru", false},
		{"ambiguous", `<p>Это вы?</p><button>Да</button><button>Продолжить</button>`, "id.sber.ru", false},
		{"generic_consent", `<p>Разрешить доступ?</p><button>Продолжить</button>`, "id.sber.ru", false},
		{"hidden_input", `<p>Это вы?</p><input type="hidden"><button>Да</button>`, "id.sber.ru", true},
		{"foreign_host", `<p>Это вы?</p><button>Да</button>`, "id.sber.ru.example.test", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html, _ := json.Marshal(tc.html)
			host, _ := json.Marshal(tc.host)
			script := fmt.Sprintf(`document.body.innerHTML=%s; (%s)(document,{protocol:"https:",hostname:%s})`, html, confirmationSelectorFunction, host)
			selector, err := chromedp.Run(tab, chromedp.Evaluate[string](script))
			if err != nil || (selector != "") != tc.want {
				t.Fatal("unsafe or missing confirmation selection")
			}
		})
	}
	for _, tc := range []struct {
		name, html, host string
		want             bool
	}{
		{"mfa_numeric", `<p>Введите код подтверждения</p><input inputmode="numeric">`, "id.sber.ru", true},
		{"password", `<input type="password">`, "online.sberbank.ru", true},
		{"phone", `<input type="tel">`, "id.sber.ru", true},
		{"captcha", `<p>Подтвердите, что вы не робот</p><div>CAPTCHA</div>`, "id.sber.ru", true},
		{"hidden_input", `<input type="hidden"><p>Это вы?</p><button>Продолжить</button>`, "id.sber.ru", false},
		{"foreign_host", `<input type="password">`, "id.sber.ru.example.test", false},
	} {
		t.Run("interactive_"+tc.name, func(t *testing.T) {
			html, _ := json.Marshal(tc.html)
			host, _ := json.Marshal(tc.host)
			script := fmt.Sprintf(`document.body.innerHTML=%s; (%s)(document,{protocol:"https:",hostname:%s})`, html, interactiveAuthRequiredFunction, host)
			required, err := chromedp.Run(tab, chromedp.Evaluate[bool](script))
			if err != nil || required != tc.want {
				t.Fatalf("interactive auth classification=%t err=%v want=%t", required, err, tc.want)
			}
		})
	}
	t.Log("V117_REAL_CHROME_OFFLINE_DOM_MFA_REJECTION_PASS")
}
