//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

const (
	completionQueueMax          = 64
	completionMaxFailedAttempts = 3
)

type completionFile struct {
	File string
	Size int64
}
type completionTorrent struct {
	InfoHash    string
	PieceLength int64
	Hashes      [][20]byte
	Files       []completionFile
}
type completionBinding struct {
	Version                           int
	State, Backend, Scope, Mountpoint string
	GCProtocol                        int    `json:",omitempty"` // old strict readers refuse before GC starts
	PurgeProtocol                     int    `json:",omitempty"` // old strict owners/producers cannot ignore irreversible fencing
	OwnedCleanupProtocol              int    `json:",omitempty"` // unknown field makes old no-mount producers refuse too
	OwnedPurgeProtocol                int    `json:",omitempty"`
	PublicationProtocol               int    `json:",omitempty"`
	PublicationPrefix                 string `json:",omitempty"`
}
type completionEntry struct {
	File       string
	Size       int64
	SHA256, ID string
}
type completionJob struct {
	Version   int
	InfoHash  string
	Metainfo  []byte
	State     string // registered, pending, verified, blocked, complete
	Attempts  int
	NotBefore time.Time
	Entries   []completionEntry // durable seal BEFORE any final publication
}
type completionQueue struct {
	dir        string
	reviewOnly bool
	cleanup    *completionCleanupWorker // set only by the locked RW mount owner
	ownerPurge *completionOwnerPurgeWorker
}

func parseCompletionTorrent(raw []byte) (completionTorrent, error) {
	var out completionTorrent
	if s, err := chunkmerge.ParseTorrentV1SingleFile(raw); err == nil {
		out = completionTorrent{s.InfoHash, s.PieceLength, s.PieceHashes, []completionFile{{s.Name, s.Length}}}
	} else {
		m, err := chunkmerge.ParseTorrentV1MultiFile(raw)
		if err != nil {
			return out, errNSInvalid
		}
		out = completionTorrent{InfoHash: m.InfoHash, PieceLength: m.PieceLength, Hashes: m.PieceHashes}
		for _, f := range m.Files {
			out.Files = append(out.Files, completionFile{m.Name + "/" + strings.Join(f.Path, "/"), f.Length})
		}
	}
	if len(out.Files) > 128 {
		return completionTorrent{}, errNSInvalid
	}
	// Match the existing finalizer's namespace/key restrictions early.
	for _, f := range out.Files {
		base := path.Base(f.File)
		if len("final/")+32+1+len(base) > 220 || strings.Contains(base, "..") {
			return completionTorrent{}, errNSInvalid
		}
		for _, part := range strings.Split(f.File, "/") {
			if !validName(part) {
				return completionTorrent{}, errNSInvalid
			}
		}
	}
	return out, nil
}
func validCompletionHash(s string) bool {
	p, err := hex.DecodeString(s)
	return err == nil && len(p) == 20 && s == strings.ToLower(s)
}
func openCompletionQueue(dir string) (*completionQueue, error) {
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	return &completionQueue{dir: dir}, nil
}

func openCompletionQueueForReview(dir string) (*completionQueue, error) {
	q, err := openCompletionQueue(dir)
	if err != nil {
		return nil, err
	}
	q.reviewOnly = true
	return q, nil
}

const maxCompletionRecordBytes = 4 << 20

func completionRead(name string, out any) error {
	st, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() <= 0 || st.Size() > maxCompletionRecordBytes {
		return errNSInvalid
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(st, info) {
		return errNSInvalid
	}
	d := json.NewDecoder(io.LimitReader(f, maxCompletionRecordBytes+1))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return errNSInvalid
	}
	return nil
}
func (q *completionQueue) save(name string, value any, exclusive bool) error {
	if q.reviewOnly {
		return syscall.EROFS
	}
	f, err := os.CreateTemp(q.dir, ".completion-next-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	err = json.NewEncoder(f).Encode(value)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if exclusive {
		err = os.Link(tmp, filepath.Join(q.dir, name))
	} else {
		err = os.Rename(tmp, filepath.Join(q.dir, name))
	}
	if err != nil {
		return err
	}
	d, err := os.Open(q.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Lock is held only across local bounded queue IO, never cloud requests.
func (q *completionQueue) locked(ctx context.Context, fn func() error) error {
	name := filepath.Join(q.dir, ".completion-lock")
	flags := os.O_CREATE | os.O_RDWR
	if q.reviewOnly {
		// flock on the existing read-only descriptor still excludes writers.
		flags = os.O_RDONLY
	}
	f, err := os.OpenFile(name, flags, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := os.Lstat(name)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || !os.SameFile(st, info) || st.Mode().Perm()&0077 != 0 {
		return errNSInvalid
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}
func (q *completionQueue) bind(ctx context.Context, b completionBinding) error {
	return q.locked(ctx, func() error {
		if !validPublicationBindingFields(b) {
			return errNSInvalid
		}
		if err := q.validatePublicationBootstrapLocked(b); err != nil {
			return err
		}
		if e := q.checkPolicyRotationFenceLocked(); e != nil {
			return e
		}
		var old completionBinding
		err := completionRead(filepath.Join(q.dir, "binding.json"), &old)
		if errors.Is(err, os.ErrNotExist) {
			if b.PublicationProtocol == 1 {
				entries, e := os.ReadDir(q.dir)
				if e != nil {
					return e
				}
				for _, entry := range entries {
					if entry.Name() != ".completion-lock" {
						return errNSInvalid
					}
				}
			}
			return q.save("binding.json", b, true)
		}
		if err != nil {
			return errNSInvalid
		}
		if !validPublicationBindingFields(old) {
			return errNSInvalid
		}
		if old.GCProtocol < 0 || old.GCProtocol > 3 {
			return errNSInvalid
		}
		upgradeOwned, e := q.validateOwnedBindingLocked(old)
		if e != nil {
			return e
		}
		if upgradeOwned {
			old.GCProtocol = 3
			old.OwnedCleanupProtocol = 1
		}
		b.GCProtocol = old.GCProtocol // never downgrade a cleanup-capable binding
		b.OwnedCleanupProtocol = old.OwnedCleanupProtocol
		upgradePurge, e := q.validateOwnerPurgeBindingLocked(old)
		if e != nil {
			return e
		}
		if upgradePurge {
			old.PurgeProtocol = 2
			old.OwnedPurgeProtocol = 1
		}
		b.OwnedPurgeProtocol = old.OwnedPurgeProtocol
		if old.PurgeProtocol < 0 || old.PurgeProtocol > 2 {
			return errNSInvalid
		}
		b.PurgeProtocol = old.PurgeProtocol
		if old.Version == 1 && b.Version == completionBindingVersion {
			old.Version = completionBindingVersion
			if old != b {
				return errNSInvalid
			}
			return q.save("binding.json", b, false)
		}
		if old != b {
			return errNSInvalid
		}
		if upgradeOwned || upgradePurge {
			return q.save("binding.json", old, false)
		}
		return nil
	})
}
func (q *completionQueue) readJob(hash string) (completionJob, error) {
	a, ae := readCompletionJob(filepath.Join(q.dir, hash+".job"), hash)
	st, err := os.Lstat(filepath.Join(q.dir, "history"))
	if errors.Is(err, os.ErrNotExist) {
		return a, ae
	}
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return completionJob{}, errNSInvalid
	}
	h, he := readCompletionJob(filepath.Join(q.dir, "history", hash+".job"), hash)
	if he != nil && !errors.Is(he, os.ErrNotExist) {
		return completionJob{}, he
	}
	if ae != nil && !errors.Is(ae, os.ErrNotExist) {
		return completionJob{}, ae
	}
	if he == nil {
		if h.State != "complete" || (ae == nil && !reflect.DeepEqual(a, h)) {
			return completionJob{}, errNSInvalid
		}
		return h, nil
	}
	return a, ae
}
func readCompletionJob(name, hash string) (completionJob, error) {
	var j completionJob
	if !validCompletionHash(hash) {
		return j, errNSInvalid
	}
	if err := completionRead(name, &j); err != nil {
		return j, err
	}
	m, err := parseCompletionTorrent(j.Metainfo)
	if err != nil || j.Version != 1 || j.InfoHash != hash || m.InfoHash != hash || j.Attempts < 0 || j.Attempts > completionMaxFailedAttempts {
		return completionJob{}, errNSInvalid
	}
	switch j.State {
	case "registered", "pending", "verified", "reconciling", "blocked", "complete":
	default:
		return completionJob{}, errNSInvalid
	}
	if len(j.Entries) > 0 {
		if len(j.Entries) != len(m.Files) || (j.State != "verified" && j.State != "reconciling" && j.State != "blocked" && j.State != "complete") {
			return completionJob{}, errNSInvalid
		}
		seen := map[string]bool{}
		for i, e := range j.Entries {
			h, err := hex.DecodeString(e.SHA256)
			if e.File != m.Files[i].File || e.Size != m.Files[i].Size || len(e.ID) != 32 || !isHexID(e.ID) || seen[e.ID] || err != nil || len(h) != 32 || e.SHA256 != strings.ToLower(e.SHA256) {
				return completionJob{}, errNSInvalid
			}
			seen[e.ID] = true
		}
	} else if j.State == "verified" || j.State == "reconciling" || j.State == "complete" {
		return completionJob{}, errNSInvalid
	}
	return j, nil
}
func (q *completionQueue) hashes() ([]string, error) {
	files, err := os.ReadDir(q.dir)
	if err != nil {
		return nil, err
	}
	var hashes []string
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".job") {
			continue
		}
		h := strings.TrimSuffix(f.Name(), ".job")
		if !validCompletionHash(h) || !f.Type().IsRegular() {
			return nil, errNSInvalid
		}
		hashes = append(hashes, h)
	}
	if len(hashes) > completionQueueMax {
		return nil, errNSInvalid
	}
	return hashes, nil
}
func (q *completionQueue) register(ctx context.Context, raw []byte) error {
	m, err := parseCompletionTorrent(raw)
	if err != nil {
		return err
	}
	return q.locked(ctx, func() error {
		if err := q.checkGCProducerFenceLocked(m); err != nil {
			return err
		}
		var binding completionBinding
		if err := completionRead(filepath.Join(q.dir, "binding.json"), &binding); err != nil {
			return err
		}
		if old, err := q.readJob(m.InfoHash); err == nil {
			if !bytes.Equal(old.Metainfo, raw) {
				return errNSInvalid
			}
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		hashes, err := q.hashes()
		if err != nil {
			return err
		}
		if len(hashes) >= completionQueueMax {
			// Retain completed evidence separately before applying active
			// backpressure. No blocked/unknown job can be archived here.
			for _, hash := range hashes {
				if err := q.archiveLocked(ctx, hash); errors.Is(err, errCompletionHistoryFull) {
					break
				} else if err != nil {
					return err
				}
			}
			hashes, err = q.hashes()
			if err != nil {
				return err
			}
			if len(hashes) >= completionQueueMax {
				return errNSBusy
			}
		}
		return q.save(m.InfoHash+".job", completionJob{Version: 1, InfoHash: m.InfoHash, Metainfo: raw, State: "registered"}, true)
	})
}
func (q *completionQueue) enqueue(ctx context.Context, hash, downloadDir string, retry bool) error {
	return q.locked(ctx, func() error {
		var b completionBinding
		if err := completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
			return err
		}
		if downloadDir != "" && downloadDir != b.Mountpoint {
			return errNSInvalid
		}
		j, err := q.readJob(hash)
		if err != nil {
			return err
		}
		m, err := parseCompletionTorrent(j.Metainfo)
		if err != nil {
			return err
		}
		if err = q.checkGCProducerFenceLocked(m); err != nil {
			return err
		}
		if retry {
			if j.State != "blocked" {
				return errNSBusy
			}
			j.State = "pending"
			if len(j.Entries) > 0 {
				j.State = "verified"
			}
			j.Attempts = 0
			j.NotBefore = time.Time{}
		} else {
			if j.State != "registered" {
				return nil
			} // duplicate events never reset state
			j.State = "pending"
		}
		return q.save(hash+".job", j, false)
	})
}
