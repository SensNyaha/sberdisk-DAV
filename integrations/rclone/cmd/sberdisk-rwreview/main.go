// Command sberdisk-rwreview is READ-ONLY. It compares a local VFS
// cache candidate against the cloud object using GET and bounded
// download, NEVER a POST, marker release, or upload retry.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/go-sberdisk-rclone/backend"
	"example.com/go-sberdisk-rclone/backendrw"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

func openCandidate(cacheDir, source string) (*os.File, error) {
	if !filepath.IsAbs(cacheDir) || !filepath.IsAbs(source) {
		return nil, errors.New("cache directory and candidate must be absolute paths")
	}
	cache, err := filepath.EvalSymlinks(cacheDir)
	if err != nil {
		return nil, err
	}
	sourceReal, err := filepath.EvalSymlinks(source)
	if err != nil {
		return nil, err
	}
	// rclone data files live in <cache-dir>/vfs/, not vfsMeta/.
	// Enforce a separate, explicit candidate file inside this tree.
	dataDir := filepath.Join(cache, "vfs")
	rel, err := filepath.Rel(dataDir, sourceReal)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, errors.New("candidate must be strictly inside rclone VFS data cache")
	}
	st, err := os.Lstat(source)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("candidate must be a real regular file")
	}
	f, err := os.Open(source)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(st, opened) {
		f.Close()
		return nil, errors.New("candidate file changed during opening")
	}
	return f, nil
}

func run() error {
	root := flag.String("sandbox-root", "", "dedicated sandbox root")
	journal := flag.String("journal-dir", "", "private durable upload journal")
	cache := flag.String("vfs-cache-dir", "", "private durable rclone VFS cache directory")
	full := flag.String("path", "", "full cloud path, never printed")
	file := flag.String("candidate-file", "", "absolute local VFS cached data file, never printed")
	cloud := flag.Bool("read-cloud", false, "explicit opt-in for GET metadata and bounded download")
	token := flag.String("token-file", "", "private JWT JSON file, never printed")
	max := flag.Int64("max-download-bytes", 4<<20, "readback maximum (default 4 MiB, hard cap 100 MB)")
	flag.Parse()
	if !*cloud {
		return errors.New("read-only remote GET must be explicitly enabled using -read-cloud")
	}
	if *root == "" || *journal == "" || *cache == "" || *full == "" || *file == "" || *token == "" {
		return errors.New("required: sandbox-root, journal-dir, vfs-cache-dir, path, candidate-file, token-file")
	}
	if *max < 0 || *max > sdk.SandboxMaxUploadBytes {
		return errors.New("invalid maximum download limit")
	}
	preflight, err := backendrw.InspectRWStorage(*root, *journal, *cache)
	if err != nil {
		return err
	}
	if !preflight.JournalFilesystemAllowed || !preflight.VFSCacheFilesystemAllowed {
		return errors.New("unsafe journal or VFS cache filesystem")
	}
	pending, err := sdk.ReadSandboxPendingUpload(*root, *journal, *full)
	if err != nil {
		return errors.New("pending path not found or invalid")
	}
	if pending.ExpectedSize < 0 || pending.ExpectedSize > *max {
		return errors.New("pending upload unknown size or exceeds read-only download limit")
	}
	candidate, err := openCandidate(*cache, *file)
	if err != nil {
		return err
	}
	defer candidate.Close()
	st, err := candidate.Stat()
	if err != nil {
		return err
	}
	if st.Size() != pending.ExpectedSize {
		return errors.New("candidate size differs from journal; no cloud GET")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	client, err := sdk.New(backend.TokenFile{Path: *token})
	if err != nil {
		return err
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, *root, *journal)
	if err != nil {
		return err
	}
	review, err := writer.InspectUncertainUploadWithCandidate(ctx, *full, candidate)
	if err != nil {
		return fmt.Errorf("read-only review failed: %w", err)
	}
	stAfter, err := candidate.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(st, stAfter) || stAfter.Size() != st.Size() || !stAfter.ModTime().Equal(st.ModTime()) {
		return errors.New("candidate changed during read-only review; discard report")
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(review)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sberdisk-rwreview:", err)
		os.Exit(1)
	}
}
