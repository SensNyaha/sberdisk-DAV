// sberdisk-msx-demo generates a PUBLIC-ONLY static MSX manifest
// from an explicitly declared HTTPS same-origin public demo media URL.
// It NEVER reads SberDisk credentials, files or cloud contents.
// This is NOT a private SberDisk -> Media Station X streaming bridge.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Start struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Parameter string `json:"parameter"`
}
type Item struct {
	Title  string `json:"title"`
	Action string `json:"action"`
}
type Content struct {
	Headline string `json:"headline"`
	Items    []Item `json:"items"`
}

func allowedURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Scheme != "https" || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("public HTTPS URL without credentials/query/fragment required")
	}
	h := strings.ToLower(u.Hostname())
	if h == "" || h == "sberdisk.ru" || strings.HasSuffix(h, ".sberdisk.ru") ||
		h == "sberbank.ru" || strings.HasSuffix(h, ".sberbank.ru") {
		return nil, errors.New("SberDisk/Sberbank private or signed content URL is prohibited")
	}
	return u, nil
}
func build(baseURL, mediaURL string) ([]byte, []byte, error) {
	base, err := allowedURL(baseURL)
	if err != nil {
		return nil, nil, err
	}
	if base.Path != "" && base.Path != "/" {
		return nil, nil, errors.New("base HTTPS origin cannot contain a path")
	}
	media, err := allowedURL(mediaURL)
	if err != nil {
		return nil, nil, err
	}
	if media.Host != base.Host {
		return nil, nil, errors.New("media must use the same trusted HTTPS origin as the manifest")
	}
	if media.Path == "" || media.Path == "/" || strings.Contains(media.EscapedPath(), "%2f") || strings.Contains(media.EscapedPath(), "%2F") {
		return nil, nil, errors.New("media requires an explicit safe URL path")
	}
	origin := base.Scheme + "://" + base.Host
	start := Start{Name: "SberDAV public demo", Version: "1.0.0", Parameter: "content:" + origin + "/msx/content.json"}
	content := Content{Headline: "SberDAV public demo (no private SberDisk files)", Items: []Item{
		{Title: "Public example", Action: "video:" + media.String()},
	}}
	a, err := json.MarshalIndent(start, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	b, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return append(a, '\n'), append(b, '\n'), nil
}
func save(outDir string, start, content []byte) error {
	if !filepath.IsAbs(outDir) {
		return errors.New("output directory must be absolute")
	}
	st, err := os.Lstat(outDir)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return errors.New("output directory must be a private, non-symlink directory (0700)")
	}
	if _, err := filepath.EvalSymlinks(outDir); err != nil {
		return err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"start.json", start}, {"content.json", content},
	}
	for _, f := range files {
		_, err := os.Lstat(filepath.Join(outDir, f.name))
		if err == nil {
			return errors.New("refusing to overwrite existing MSX manifest")
		}
		if !os.IsNotExist(err) {
			return err
		}
	}
	for _, f := range files {
		file, err := os.OpenFile(filepath.Join(outDir, f.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(f.data)
		if writeErr == nil {
			writeErr = file.Sync()
		}
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return err
		}
	}
	return nil
}
func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("sberdisk-msx-demo", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	approve := flags.Bool("public-demo-only", false, "explicitly allow public-only static manifest generation")
	origin := flags.String("base-https-origin", "", "public HTTPS origin that hosts /msx/*.json")
	media := flags.String("public-media-url", "", "public HTTPS video on the exact same origin (never SberDisk URL)")
	dir := flags.String("out-dir", "", "existing private destination directory")
	if err := flags.Parse(args); err != nil {
		return errors.New("invalid options")
	}
	if !*approve {
		return errors.New("explicit -public-demo-only authorization required")
	}
	if len(flags.Args()) != 0 || *dir == "" {
		return errors.New("destination and no extra arguments required")
	}
	start, content, err := build(*origin, *media)
	if err != nil {
		return err
	}
	if err := save(*dir, start, content); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "MSX_PUBLIC_DEMO_MANIFEST_CREATED_NO_CLOUD_NO_SECRETS")
	return err
}
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sberdisk-msx-demo:", err)
		os.Exit(1)
	}
}
