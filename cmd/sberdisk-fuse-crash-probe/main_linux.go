//go:build linux

// This bounded live-test client never opens credentials or deletes objects.
// It deliberately leaves acknowledged dirty FUSE records for a separately
// guarded SIGKILL test; restarting it must not recreate an existing fixture.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	base         = "/data/v113-crash"
	state        = "/data/state-fixed"
	mount        = "/data/mnt"
	target       = mount + "/CrashV113/payload.bin"
	blockBytes   = 65536
	fixtureBytes = 3 * blockBytes
)

var scopePattern = regexp.MustCompile(`^/_go_sberdisk_rwtest_v112_[a-f0-9]{16}$`)
var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type receipt struct {
	Version int
	Scope   string
	Bytes   int
	SHA256  string
}
type treeEntry struct{ ID, Parent, Name, Kind string }
type tree struct {
	Version        int
	Backend, Scope string
	Items          []treeEntry
}
type record struct{ Block, Length, Offset int64 }
type manifest struct {
	Size, BlockBytes int64
	Blocks           map[string]json.RawMessage
	Records          []record
	Pending          *json.RawMessage
}

func readJSON(name string, out any) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(out)
}

func readTree() (tree, error) {
	var tr tree
	if err := readJSON(filepath.Join(state, "tree.json"), &tr); err != nil {
		return tr, err
	}
	if tr.Version != 1 || tr.Backend != "sberdisk" || !scopePattern.MatchString(tr.Scope) {
		return tr, errors.New("not the guarded real-provider namespace")
	}
	return tr, nil
}

func mounted() error {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || fields[4] != mount {
			continue
		}
		for i, f := range fields {
			if f == "-" && i+2 < len(fields) && fields[i+2] == "chunkfs-sberdisk-sandbox" {
				return nil
			}
		}
	}
	return errors.New("guarded real SberDisk FUSE is not mounted")
}

func saveExclusive(name string, p []byte) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, err := f.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func loadFixture() (receipt, []byte, error) {
	var r receipt
	if err := readJSON(filepath.Join(base, "receipt.json"), &r); err != nil {
		return r, nil, err
	}
	if r.Version != 1 || r.Bytes != fixtureBytes || !scopePattern.MatchString(r.Scope) {
		return r, nil, errors.New("invalid receipt")
	}
	f, err := os.Open(filepath.Join(base, "fixture.bin"))
	if err != nil {
		return r, nil, err
	}
	p, err := io.ReadAll(io.LimitReader(f, fixtureBytes+1))
	err = errors.Join(err, f.Close())
	if err != nil {
		return r, nil, err
	}
	h := sha256.Sum256(p)
	if len(p) != fixtureBytes || hex.EncodeToString(h[:]) != r.SHA256 {
		return r, nil, errors.New("independent fixture is corrupt")
	}
	tr, err := readTree()
	if err != nil {
		return r, nil, err
	}
	if tr.Scope != r.Scope {
		return r, nil, errors.New("receipt scope changed")
	}
	return r, p, nil
}

func prepare() error {
	if err := mounted(); err != nil {
		return err
	}
	tr, err := readTree()
	if err != nil {
		return err
	}
	if err = os.Mkdir(base, 0700); err != nil {
		return err
	} // Never reset an old attempt.
	p := make([]byte, fixtureBytes)
	if _, err = rand.Read(p); err != nil {
		return err
	}
	h := sha256.Sum256(p)
	r := receipt{1, tr.Scope, fixtureBytes, hex.EncodeToString(h[:])}
	if err = saveExclusive(filepath.Join(base, "fixture.bin"), p); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = saveExclusive(filepath.Join(base, "receipt.json"), b); err != nil {
		return err
	}
	if err = os.Mkdir(mount+"/CrashV113", 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if n, e := f.WriteAt(p[:blockBytes], 0); e != nil || n != blockBytes {
		return errors.New("first acknowledged write failed")
	}
	if err = f.Sync(); err != nil {
		return fmt.Errorf("first real cloud fsync: %w", err)
	}
	fmt.Println("V113_FIRST_64K_REAL_CLOUD_FSYNC_PASS")
	if n, e := f.WriteAt(p[blockBytes:], blockBytes); e != nil || n != 2*blockBytes {
		return errors.New("dirty acknowledged write failed")
	}
	// Intentionally no second Sync: these acknowledged bytes must survive
	// solely through the durable journal until the process is SIGKILLed.
	if err = f.Close(); err != nil {
		return err
	}
	fmt.Printf("V113_ACKNOWLEDGED_DIRTY_WRITE_PASS bytes=%d sha256=%s\n", fixtureBytes, r.SHA256)
	return nil
}

func check(flush bool) error {
	if err := mounted(); err != nil {
		return err
	}
	r, want, err := loadFixture()
	if err != nil {
		return err
	}
	flags := os.O_RDONLY
	if flush {
		flags = os.O_RDWR
	}
	f, err := os.OpenFile(target, flags, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	got, err := io.ReadAll(io.LimitReader(f, fixtureBytes+1))
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New("recovered FUSE data differs from independent source")
	}
	if flush {
		if err = f.Sync(); err != nil {
			return err
		}
		fmt.Println("V113_RECOVERED_DIRTY_BLOCKS_REAL_FSYNC_PASS")
	}
	fmt.Printf("V113_FUSE_INDEPENDENT_BYTE_COMPARE_PASS bytes=%d sha256=%s\n", len(got), r.SHA256)
	return nil
}

func loadManifest() (manifest, error) {
	var m manifest
	r, _, err := loadFixture()
	if err != nil {
		return m, err
	}
	tr, err := readTree()
	if err != nil {
		return m, err
	}
	if tr.Scope != r.Scope {
		return m, errors.New("scope mismatch")
	}
	dirID, fileID := "", ""
	for _, e := range tr.Items {
		if e.Parent == "root" && e.Name == "CrashV113" && e.Kind == "dir" {
			if dirID != "" {
				return m, errors.New("ambiguous directory")
			}
			dirID = e.ID
		}
	}
	for _, e := range tr.Items {
		if e.Parent == dirID && e.Name == "payload.bin" && e.Kind == "file" {
			if fileID != "" {
				return m, errors.New("ambiguous file")
			}
			fileID = e.ID
		}
	}
	if !idPattern.MatchString(fileID) {
		return m, errors.New("fixture inode missing")
	}
	err = readJSON(filepath.Join(state, "volumes", fileID, "manifest.json"), &m)
	return m, err
}

func validateManifest(m manifest, dirty bool) error {
	if m.Size != fixtureBytes || m.BlockBytes != blockBytes || m.Pending != nil {
		return errors.New("unexpected size/block or in-flight immutable intent")
	}
	var staged int64
	var ranges [2][]record
	for _, r := range m.Records {
		if r.Length <= 0 || r.Length > blockBytes || r.Offset < 0 || r.Offset > blockBytes-r.Length || r.Block < 1 || r.Block > 2 {
			return errors.New("unexpected dirty record")
		}
		staged += r.Length
		ranges[r.Block-1] = append(ranges[r.Block-1], r)
	}
	if dirty {
		if len(m.Blocks) != 1 || m.Blocks["0"] == nil || staged != 2*blockBytes {
			return errors.New("not the exact quiescent mixed cloud/dirty crash point")
		}
		for _, spans := range ranges {
			sort.Slice(spans, func(i, j int) bool { return spans[i].Offset < spans[j].Offset })
			var end int64
			for _, span := range spans {
				if span.Offset != end {
					return errors.New("dirty crash ranges overlap or leave a gap")
				}
				end += span.Length
			}
			if end != blockBytes {
				return errors.New("dirty crash block is incomplete")
			}
		}
	} else {
		if len(m.Blocks) != 3 || m.Blocks["0"] == nil || m.Blocks["1"] == nil || m.Blocks["2"] == nil || staged != 0 {
			return errors.New("dirty records not fully published")
		}
	}
	return nil
}

func inspect(dirty bool) error {
	m, err := loadManifest()
	if err != nil {
		return err
	}
	if err = validateManifest(m, dirty); err != nil {
		return err
	}
	pending, err := filepath.Glob("/data/sdk-journal-fixed/*.pending")
	if err != nil {
		return err
	}
	if len(pending) != 0 {
		return errors.New("SDK has an uncertain request; crash injection forbidden")
	}
	var staged int64
	for _, r := range m.Records {
		staged += r.Length
	}
	fmt.Printf("V113_MANIFEST_CRASH_GUARD_PASS dirty_bytes=%d source_blocks=%d pending=0\n", staged, len(m.Blocks))
	return nil
}

func run() error {
	action := flag.String("action", "check", "prepare, check, flush, inspect-dirty, inspect-clean")
	approve := flag.Bool("approve-live-writes", false, "explicit approval for bounded test writes")
	flag.Parse()
	if (*action == "prepare" || *action == "flush") && !*approve {
		return errors.New("live write approval missing")
	}
	switch *action {
	case "prepare":
		return prepare()
	case "check":
		return check(false)
	case "flush":
		return check(true)
	case "inspect-dirty":
		return inspect(true)
	case "inspect-clean":
		return inspect(false)
	default:
		return errors.New("unknown action")
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "V113_CRASH_PROBE_FAILED", err)
		os.Exit(1)
	}
}
