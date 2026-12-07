// Package chunkfs implements an experimental durable random-offset volume.
// No SberDisk mutation is possible without an explicit Store implementation.
package chunkfs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

// Limit persisted manifest memory independently of the logical file size.
// 64 MiB accommodates hundreds of thousands of small block references;
// a larger manifest requires a format/scheduler review before acceptance.
const maxManifestBytes int64 = 64 << 20

var (
	ErrBusy        = errors.New("chunkfs: another writer holds the volume")
	ErrNetworkBusy = errors.New("chunkfs: network request queue is full")
	ErrPending     = errors.New("chunkfs: uncertain remote put; reconcile before writing")
	ErrCorrupt     = errors.New("chunkfs: content differs from durable journal")
	ErrBudget      = errors.New("chunkfs: staging budget exceeded")
	ErrInvalid     = errors.New("chunkfs: invalid configuration or state")
)

// Only the admission wrappers set this when the upload never reached their
// underlying Store.
var errPutNotDispatched = errors.New("chunkfs: upload not dispatched")

// Store must create immutable objects only. An ambiguous PutOnce error must
// never result in an automatic retry. Get must return the entire object.
type Store interface {
	PutOnce(context.Context, string, []byte) error
	Get(context.Context, string) ([]byte, error)
}
type Options struct {
	Dir            string
	BlockBytes     int64
	MaxStageBytes  int64
	MaxSizeBytes   int64           // 0 means unlimited; live test mode sets 100,000,000
	SpoolBudget    *SpoolBudget    // shared across all file volumes in a locked namespace
	FinalRAMBudget *FinalRAMBudget // shared source-GET and RAM budget during finalization
	Store          Store
	FinalStore     FinalStore
}
type BlockRef struct {
	Key    string
	SHA256 string
}
type Record struct {
	Seq    uint64
	Block  int64
	Offset int64
	Length int64
	SHA256 string
}
type Intent struct {
	Block  int64
	Key    string
	SHA256 string
}
type manifest struct {
	VolumeID       string
	Version        int
	BlockBytes     int64
	Size           int64
	Seq            uint64
	Blocks         map[string]BlockRef
	Retired        []BlockRef
	Records        []Record
	Pending        *Intent
	Final          *FinalRecord
	PublicationKey string                  `json:",omitempty"` // immutable ordinary route
	Superseded     []SupersededBlockIntent `json:",omitempty"` // manifest3; unresolved uploads excluded from use and cleanup
}

// Volume serializes calls within one process. A kernel lock also prevents
// a second process from opening the same directory at the same time.
type Volume struct {
	mu             sync.Mutex
	dir            string
	stage          string
	maxStage       int64
	maxSize        int64
	spoolBudget    *SpoolBudget
	finalRAMBudget *FinalRAMBudget
	store          Store
	finalStore     FinalStore
	m              manifest
	revision       uint64 // changes with each successful manifest commit
	stageBytes     atomic.Int64
	logicalSize    atomic.Int64 // last committed manifest size
	lock           *os.File
	closed         bool
	poisoned       bool
	pendingCause   error // process-local original block failure; never serialized
	streamReaders  int   // external snapshots retain source objects and owner lock
}

func Open(o Options) (*Volume, error) {
	return openVolume(o, true)
}

// OpenExisting acquires the normal exclusive owner lock without creating a
// volume or removing unreferenced staging files. It is for local maintenance.
func OpenExisting(o Options) (*Volume, error) {
	return openVolume(o, false)
}

func openVolume(o Options, create bool) (*Volume, error) {
	if o.Dir == "" || o.Store == nil || o.MaxSizeBytes < 0 {
		return nil, ErrInvalid
	}
	if o.BlockBytes == 0 {
		o.BlockBytes = 1 << 20
	}
	if o.MaxStageBytes == 0 {
		o.MaxStageBytes = 32 << 20
	}
	if o.BlockBytes < 4096 || o.BlockBytes > 16<<20 ||
		o.BlockBytes&(o.BlockBytes-1) != 0 ||
		o.MaxStageBytes < o.BlockBytes || o.MaxStageBytes > 8<<30 {
		return nil, ErrInvalid
	}
	flags := os.O_RDWR
	if create {
		if err := os.MkdirAll(filepath.Join(o.Dir, "stage"), 0700); err != nil {
			return nil, err
		}
		flags |= os.O_CREATE
	}
	lock, err := os.OpenFile(filepath.Join(o.Dir, ".volume-lock"), flags, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockExclusive(lock); err != nil {
		lock.Close()
		return nil, err
	}
	finalStore := o.FinalStore
	if finalStore == nil {
		if fs, ok := o.Store.(FinalStore); ok {
			finalStore = fs
		}
	}
	spoolBudget := o.SpoolBudget
	if spoolBudget == nil {
		spoolBudget = defaultSpoolBudget()
	}
	ramBudget := o.FinalRAMBudget
	if ramBudget == nil {
		ramBudget = defaultFinalRAMBudget()
	}
	v := &Volume{dir: o.Dir, stage: filepath.Join(o.Dir, "stage"), maxStage: o.MaxStageBytes, maxSize: o.MaxSizeBytes, spoolBudget: spoolBudget, finalRAMBudget: ramBudget, store: o.Store, finalStore: finalStore, lock: lock}
	raw, err := readBoundedDurableJSON(filepath.Join(o.Dir, "manifest.json"), maxManifestBytes)
	if create && errors.Is(err, os.ErrNotExist) {
		var idBytes [16]byte
		if _, err = rand.Read(idBytes[:]); err == nil {
			v.m = manifest{VolumeID: hex.EncodeToString(idBytes[:]), Version: 1, BlockBytes: o.BlockBytes, Blocks: map[string]BlockRef{}, Records: []Record{}}
			_, err = v.persist(v.m)
		}
	} else if err == nil {
		err = json.Unmarshal(raw, &v.m)
		if err == nil && v.m.BlockBytes != o.BlockBytes {
			err = ErrInvalid
		}
		if err == nil {
			err = v.validate()
		}
	}
	if err == nil && v.maxSize > 0 && v.m.Size > v.maxSize {
		err = ErrBudget
	}
	if err == nil && create {
		err = v.cleanUnreferencedTemp()
	}
	if err != nil {
		v.Close()
		return nil, err
	}
	v.stageBytes.Store(v.stagedBytes())
	v.logicalSize.Store(v.m.Size)
	return v, nil
}
func isLowerHex(s string) bool {
	if strings.ToLower(s) != s || len(s)%2 != 0 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func validDigest(s string) bool {
	return len(s) == 64 && isLowerHex(s)
}
func digest(p []byte) string {
	sum := sha256.Sum256(p)
	return hex.EncodeToString(sum[:])
}
func (v *Volume) recPath(seq uint64) string {
	return stageRecordPath(v.stage, seq)
}

func stageRecordPath(stage string, seq uint64) string {
	return filepath.Join(stage, fmt.Sprintf("record-%020d.bin", seq))
}

// Only unreferenced record names left by pre-commit process interruption
// may be pruned. Committed records and pending intents are never removed.
func (v *Volume) cleanUnreferencedTemp() error {
	live := make(map[string]bool, len(v.m.Records))
	for _, rec := range v.m.Records {
		live[filepath.Base(v.recPath(rec.Seq))] = true
	}
	entries, err := os.ReadDir(v.stage)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if live[name] || !strings.HasPrefix(name, "record-") ||
			!strings.HasSuffix(name, ".bin") || len(name) != len("record-")+20+len(".bin") {
			continue
		}
		if _, err := strconv.ParseUint(name[7:27], 10, 64); err != nil {
			continue
		}
		if err := os.Remove(filepath.Join(v.stage, name)); err != nil {
			return err
		}
	}
	return syncDir(v.stage)
}
func syncDir(dir string) error {
	fd, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer fd.Close()
	return fd.Sync()
}
func (v *Volume) validate() error {
	stagedPublication := v.m.Version == manifestWithStagedPublication && validPublicationKey(v.m.PublicationKey) &&
		v.supportsStagedPublication() && v.m.Pending == nil && (len(v.m.Records) != 0 || v.m.Final != nil && v.m.Final.Verified)
	versionOK := len(v.m.Superseded) == 0 && (v.m.Version == 1 && v.m.PublicationKey == "" || v.m.Version == 2 && validPublicationKey(v.m.PublicationKey)) ||
		v.m.Version == manifestWithSupersededBlocks && len(v.m.Superseded) > 0 && (v.m.PublicationKey == "" || validPublicationKey(v.m.PublicationKey)) ||
		stagedPublication
	if !versionOK || len(v.m.VolumeID) != 32 || !isLowerHex(v.m.VolumeID) ||
		v.m.BlockBytes < 4096 || v.m.Size < 0 ||
		v.m.Blocks == nil || v.m.Seq == ^uint64(0) {
		return ErrInvalid
	}
	if v.m.PublicationKey != "" {
		store, ok := v.finalStore.(PublicationStore)
		if !ok {
			return ErrInvalid
		}
		if err := store.CheckPublicationRoute(v.m.PublicationKey); err != nil {
			return err
		}
	}
	prefix := "chunkfs/" + v.m.VolumeID + "/"
	for i, ref := range v.m.Blocks {
		idx, err := strconv.ParseInt(i, 10, 64)
		if err != nil || idx < 0 || !strings.HasPrefix(ref.Key, prefix) || !validDigest(ref.SHA256) {
			return ErrInvalid
		}
	}
	for _, ref := range v.m.Retired {
		if !strings.HasPrefix(ref.Key, prefix) || !validDigest(ref.SHA256) {
			return ErrInvalid
		}
	}
	var prev uint64
	var staged int64
	var recordBuf stagedRecordBuffer
	for i, rec := range v.m.Records {
		if rec.Seq == 0 || rec.Seq > v.m.Seq || (i > 0 && rec.Seq <= prev) ||
			rec.Block < 0 || rec.Length <= 0 || rec.Length > v.m.BlockBytes ||
			rec.Offset < 0 || rec.Offset > v.m.BlockBytes-rec.Length ||
			!validDigest(rec.SHA256) {
			return ErrInvalid
		}
		prev = rec.Seq
		staged += rec.Length
		if staged > v.maxStage {
			return ErrBudget
		}
		if _, err := recordBuf.read(v.recPath(rec.Seq), rec); err != nil {
			return err
		}
	}
	if v.m.Pending != nil && (v.m.Pending.Block < 0 || !strings.HasPrefix(v.m.Pending.Key, prefix) ||
		!validDigest(v.m.Pending.SHA256)) {
		return ErrInvalid
	}
	if err := v.validateSupersededBlocks(); err != nil {
		return err
	}
	if v.m.Final != nil {
		f := v.m.Final
		if !v.acceptsFinalKey(f.Key) || f.Size != v.m.Size ||
			!validDigest(f.SHA256) || f.GCKey != "" && !strings.HasPrefix(f.GCKey, prefix) ||
			f.Pruning && !f.Verified || f.GCDone && !f.Pruning || f.GCDone && f.GCKey != "" ||
			f.GCDone && (len(v.m.Blocks) > 0 || len(v.m.Retired) > 0) ||
			len(v.m.Records) > 0 && (v.m.Version != manifestWithStagedPublication || f.Verified) {
			return ErrInvalid
		}
		if f.Pruning && v.finalStore == nil {
			return ErrInvalid
		}
	}
	return nil
}

// marshalManifestBounded applies the same limit to writer and reader.
// A successfully persisted manifest must always be reopenable by this build.
func marshalManifestBounded(m manifest, maxBytes int64) ([]byte, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, ErrBudget
	}
	return raw, nil
}

// persist reports whether the manifest rename was attempted. A failure
// before that point leaves the current manifest untouched.
func (v *Volume) persist(m manifest) (bool, error) {
	raw, err := marshalManifestBounded(m, maxManifestBytes)
	if err != nil {
		return false, err
	}
	// The temporary manifest coexists with the committed copy and any
	// outstanding staging or finalization reservations in the namespace.
	release, err := v.spoolBudget.ReserveStageWrite(v.dir, int64(len(raw)))
	if err != nil {
		return false, err
	}
	defer release()
	f, err := os.CreateTemp(v.dir, ".manifest-next-*")
	if err != nil {
		return false, err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return false, err
	}
	if _, err = f.Write(raw); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Close(); err != nil {
		return false, err
	}
	if err = os.Rename(temp, filepath.Join(v.dir, "manifest.json")); err != nil {
		return true, err
	}
	return true, syncDir(v.dir)
}
func (v *Volume) save(m manifest) error {
	renameAttempted, err := v.persist(m)
	if err != nil {
		// ENOSPC or the manifest admission budget before rename leaves the old
		// manifest authoritative. A failed replacement still quarantines.
		if renameAttempted || !errors.Is(err, syscall.ENOSPC) && !errors.Is(err, ErrBudget) {
			v.poisoned = true
		}
		return err
	}
	v.m = m
	v.stageBytes.Store(v.stagedBytes())
	v.logicalSize.Store(m.Size)
	v.revision++
	return nil
}

// Close stops Volume operations. External streams must be closed separately;
// the ownership lock remains held until their last Close, so a new owner
// cannot collect source generations still being read by this process.
func (v *Volume) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = true
	if v.streamReaders != 0 {
		return nil
	}
	return v.closeLockLocked()
}
func (v *Volume) closeLockLocked() error {
	if v.lock == nil {
		return nil
	}
	unlockErr := unlock(v.lock)
	closeErr := v.lock.Close()
	v.lock = nil
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}
func (v *Volume) releaseStream() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.streamReaders <= 0 {
		return ErrInvalid
	}
	v.streamReaders--
	if v.closed && v.streamReaders == 0 {
		return v.closeLockLocked()
	}
	return nil
}

// CheckWritable checks the local write fence without issuing a Store request.
// Mutations still check the fence again under the Volume lock.
func (v *Volume) CheckWritable() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.check()
}

func (v *Volume) check() error {
	if v.closed {
		return os.ErrClosed
	}
	if v.poisoned || v.m.Pending != nil || v.m.Final != nil || v.m.Version == manifestWithStagedPublication {
		return v.pendingError()
	}
	return nil
}

// Called under mu. Repeated rejected writes retain the original error chain
// without replaying a request or persisting potentially private error text.
func (v *Volume) pendingError() error {
	if v.m.Pending != nil && v.pendingCause != nil {
		return errors.Join(ErrPending, v.pendingCause)
	}
	return ErrPending
}

// Size returns the durable logical length without waiting for provider I/O.
func (v *Volume) Size() int64 { return v.logicalSize.Load() }

// CommittedBlock returns the current immutable generation for local receipt
// recovery. Pending generations must first be recovered through Volume.Recover.
func (v *Volume) CommittedBlock(index int64) (BlockRef, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(); err != nil {
		return BlockRef{}, err
	}
	ref, exists := v.m.Blocks[strconv.FormatInt(index, 10)]
	prefix := fmt.Sprintf("chunkfs/%s/block-%012d-gen-", v.m.VolumeID, index)
	suffix, matches := strings.CutPrefix(ref.Key, prefix)
	generation, err := strconv.ParseUint(suffix, 10, 64)
	// An immutable upload uses Seq+1, but committing it does not consume
	// a staging-record sequence. The latest committed key can still use it.
	if !exists || !matches || err != nil || generation == 0 || generation > v.m.Seq+1 || ref.Key != immutableBlockKey(v.m.VolumeID, index, generation) {
		return BlockRef{}, ErrInvalid
	}
	return ref, nil
}

func (v *Volume) VolumeID() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.m.VolumeID
}
func (v *Volume) stagedBytes() int64 {
	var count int64
	for _, rec := range v.m.Records {
		count += rec.Length
	}
	return count
}
func (v *Volume) StageBytes() int64 {
	return v.stageBytes.Load()
}
func (v *Volume) RemoteBlocks() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	keys := make([]string, 0, len(v.m.Blocks))
	for _, ref := range v.m.Blocks {
		keys = append(keys, ref.Key)
	}
	sort.Strings(keys)
	return keys
}

// RetiredBlocks are durable references to obsolete cloud versions.
// This component never deletes cloud objects; garbage collection is a
// separate post-finalization step after independent output verification.
func (v *Volume) RetiredBlocks() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	keys := make([]string, 0, len(v.m.Retired))
	for _, ref := range v.m.Retired {
		keys = append(keys, ref.Key)
	}
	sort.Strings(keys)
	return keys
}
