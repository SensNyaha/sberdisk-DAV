//go:build windows

package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// Read-only contract discovery: save only public JS assets from the normal
// app, never API responses, DOM/file listings, cookies, headers or SSO URLs.
// Raw upstream assets stay private/outside the source and release archive.
func TestV122ReadOnlyPublicBrowserAssets(t *testing.T) {
	if os.Getenv("SBERDISK_V122_PUBLIC_ASSETS") != "1" {
		t.Skip("explicit read-only public-asset discovery opt-in")
	}
	private := filepath.Join(os.Getenv("LOCALAPPDATA"), "go-sberdisk")
	dir := os.Getenv("SBERDISK_V122_CONTRACT_DIR")
	if !filepath.IsAbs(dir) || filepath.Dir(dir) != private || !regexp.MustCompile(`^contract-v122-[a-f0-9]{16}$`).MatchString(filepath.Base(dir)) {
		t.Fatal("unique private discovery directory required")
	}
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("one-use discovery directory exists or unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	browser := os.Getenv("SBERDISK_BROWSER_TEST_PATH")
	if !filepath.IsAbs(browser) {
		t.Fatal("absolute dedicated test browser path required")
	}
	if _, err := os.Stat(browser); err != nil {
		t.Fatal("test browser unavailable")
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(browser), chromedp.UserDataDir(filepath.Join(private, "dedicated-chrome-profile")))
	allocator, closeAllocator := chromedp.NewExecAllocator(ctx, opts...)
	defer closeAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()
	if _, err := chromedp.Run(tab, chromedp.Navigate("https://files.sberdisk.ru/")); err != nil {
		t.Fatal("normal app navigation failed; no TLS/sandbox bypass")
	}
	// Wait only for app-loaded script references. No account confirmation or
	// auth control is clicked, and no page text is read or persisted.
	var scripts []string
	for i := 0; i < 20; i++ {
		var err error
		scripts, err = chromedp.Run(tab, chromedp.Evaluate[[]string](`(()=>{if(location.hostname!=="files.sberdisk.ru")return [];return [...new Set([...document.scripts].map(s=>s.src).concat(performance.getEntriesByType("resource").filter(r=>r.initiatorType==="script").map(r=>r.name)))].filter(s=>{try{const u=new URL(s);return u.protocol==="https:"&&u.hostname==="files.sberdisk.ru"&&u.pathname.endsWith(".js")&&!u.search&&!u.hash}catch{return false}}).slice(0,128)})()`))
		if err != nil {
			t.Fatal("public script inventory unavailable")
		}
		if len(scripts) > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("normal app readiness timeout")
		case <-time.After(time.Second):
		}
	}
	if len(scripts) == 0 {
		t.Fatal("no public app scripts; normal login/user action may be required")
	}
	type asset struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
		Bytes  int    `json:"bytes"`
	}
	var assets []asset
	total := 0
	seen := map[string]bool{}
	for _, raw := range scripts {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host != "files.sberdisk.ru" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasSuffix(u.Path, ".js") {
			t.Fatal("non-public script URL rejected")
		}
		quoted, _ := json.Marshal(raw)
		body, err := chromedp.Run(tab, chromedp.Evaluate[string](`(async()=>{const r=await fetch(`+string(quoted)+`,{credentials:"omit",redirect:"error"});if(!r.ok)throw new Error("public script unavailable");const t=await r.text();if(t.length>16777216)throw new Error("asset too large");return t})()`, chromedp.EvalAwaitPromise))
		if err != nil {
			t.Fatal("public asset fetch failed; no credential fallback")
		}
		total += len(body)
		if total > 64<<20 {
			t.Fatal("public asset aggregate bound exceeded")
		}
		h := sha256.Sum256([]byte(body))
		digest := hex.EncodeToString(h[:])
		if !seen[digest] {
			if os.WriteFile(filepath.Join(dir, digest+".js"), []byte(body), 0600) != nil {
				t.Fatal("private asset save failed")
			}
			seen[digest] = true
		}
		assets = append(assets, asset{raw, digest, len(body)})
	}
	data, _ := json.Marshal(assets)
	if os.WriteFile(filepath.Join(dir, "public-assets.json"), data, 0600) != nil {
		t.Fatal("public asset receipt save failed")
	}
	t.Logf("V122_PUBLIC_JS_ASSETS_ONLY_PASS files=%d bytes=%d", len(assets), total)
}
