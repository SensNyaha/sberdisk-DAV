//go:build linux

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const nsRoot = "root"

var (
	errNSExist       = errors.New("entry already exists")
	errNSMissing     = errors.New("entry missing")
	errNSNotDir      = errors.New("not a directory")
	errNSDirNotEmpty = errors.New("directory not empty")
	errNSInvalid     = errors.New("invalid namespace")
	errNSBusy        = errors.New("namespace cannot be changed")
	errNSSealed      = errors.New("completed torrent data is sealed")
)

type entryMeta struct {
	ID     string
	Parent string
	Name   string
	Kind   string // "file" or "dir"
}
type nsDisk struct {
	Version           int // v1 unbound; v2 requires queue identity and durable seals
	Items             []entryMeta
	Tombstones        []string                  // retired file IDs, kept for safe future cloud GC
	Backend           string                    // offline or sberdisk
	Scope             string                    // immutable backend-specific store identifier
	CompletionQueue   string                    `json:",omitempty"`
	CompletionQueueID string                    `json:",omitempty"`
	CompletionSeals   []namespaceCompletionSeal `json:",omitempty"`
	PublicationPrefix string                    `json:",omitempty"` // namespace3 only; immutable ordinary output layout
}
type namespace struct {
	lock              *os.File
	mu                sync.Mutex
	ioMu              namespaceIOLock
	dir               string
	store             chunkfs.Store
	readCache         *chunkfs.ReadCache
	networkBudget     *chunkfs.NetworkBudget
	spoolBudget       *chunkfs.SpoolBudget
	finalRAMBudget    *chunkfs.FinalRAMBudget
	blocks            int64
	budget            int64
	totalBudget       int64
	maxLogical        int64
	backend           string
	scope             string
	nodes             map[string]entryMeta
	volumes           map[string]*chunkfs.Volume
	tomb              []string
	poison            bool
	sealed            map[string]bool // durable namespace seals, attested against queue; protected by mu
	completionQueue   string
	completionQueueID string
	completionSeals   map[string]namespaceCompletionSeal
	completionReady   bool
	publicationPrefix string

	autoReconcilePublication bool
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func (n *namespace) statePath() string           { return filepath.Join(n.dir, "tree.json") }
func (n *namespace) volumePath(id string) string { return filepath.Join(n.dir, "volumes", id) }
func (n *namespace) save(nodes map[string]entryMeta, tomb []string) error {
	if n.poison {
		return errNSBusy
	}
	list := make([]entryMeta, 0, len(nodes))
	for _, it := range nodes {
		list = append(list, it)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	disk := nsDisk{Version: 1, Items: list, Tombstones: tomb, Backend: n.backend, Scope: n.scope}
	if n.completionQueue != "" {
		disk.Version, disk.CompletionQueue, disk.CompletionQueueID = 2, n.completionQueue, n.completionQueueID
		for _, seal := range n.completionSeals {
			disk.CompletionSeals = append(disk.CompletionSeals, seal)
		}
		sort.Slice(disk.CompletionSeals, func(i, j int) bool { return disk.CompletionSeals[i].ID < disk.CompletionSeals[j].ID })
	}
	if n.publicationPrefix != "" {
		if n.publicationPrefix != ordinaryPublicationPrefix || n.completionQueue == "" {
			return errNSInvalid
		}
		disk.Version, disk.PublicationPrefix = 3, n.publicationPrefix
	}
	blob, err := marshalNamespaceTree(disk)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(n.dir, ".tree-next-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(blob); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(temp, n.statePath()); err != nil {
		return err
	}
	dd, err := os.Open(n.dir)
	if err != nil {
		n.poison = true
		return err
	}
	err = dd.Sync()
	dd.Close()
	if err != nil {
		n.poison = true
		return err
	}
	n.nodes = nodes
	n.tomb = tomb
	return nil
}
func checkTree(nodes map[string]entryMeta, tomb []string) error {
	root, ok := nodes[nsRoot]
	if !ok || root.Kind != "dir" || root.Parent != "" || root.Name != "" {
		return errNSInvalid
	}
	children := make(map[string]bool, len(nodes))
	for id, it := range nodes {
		if id != it.ID {
			return errNSInvalid
		}
		if id == nsRoot {
			continue
		}
		if len(id) != 32 || !isHexID(id) || !validName(it.Name) ||
			(it.Kind != "file" && it.Kind != "dir") {
			return errNSInvalid
		}
		parent, ok := nodes[it.Parent]
		if !ok || parent.Kind != "dir" {
			return errNSInvalid
		}
		key := it.Parent + "\x00" + it.Name
		if children[key] {
			return errNSInvalid
		}
		children[key] = true
		seen := map[string]bool{id: true}
		cursor := it.Parent
		for cursor != nsRoot {
			if seen[cursor] {
				return errNSInvalid
			}
			seen[cursor] = true
			ancestor, ok := nodes[cursor]
			if !ok {
				return errNSInvalid
			}
			cursor = ancestor.Parent
		}
	}
	seenTomb := map[string]bool{}
	for _, id := range tomb {
		if len(id) != 32 || !isHexID(id) || seenTomb[id] {
			return errNSInvalid
		}
		if _, exists := nodes[id]; exists {
			return errNSInvalid
		}
		seenTomb[id] = true
	}
	return nil
}
func isHexID(id string) bool {
	if strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func openNamespace(dir string, store chunkfs.Store, block, budget int64) (*namespace, error) {
	return openNamespaceWithTotal(dir, store, block, budget, budget*4)
}
func openNamespaceWithTotal(dir string, store chunkfs.Store, block, budget, totalBudget int64) (*namespace, error) {
	return openNamespaceWithConfig(dir, store, block, budget, totalBudget, 0)
}
func identity(s chunkfs.Store) (string, string, error) {
	switch store := s.(type) {
	case chunkfs.OfflineStore:
		if store.Root == "" {
			return "", "", errNSInvalid
		}
		return "offline", filepath.Clean(store.Root), nil
	case *chunkfs.TransferBudget:
		return identity(store.Underlying())
	case *chunkfs.SberDiskAdapter:
		if store.SandboxRoot() == "" {
			return "", "", errNSInvalid
		}
		return "sberdisk", store.SandboxRoot(), nil
	default:
		return "", "", errNSInvalid
	}
}

// networkPolicy applies to every backend operation of one locked FUSE
// namespace. A zero-value policy is not implicitly unlimited.
type networkPolicy struct {
	MaxRequests              int
	BytesPerSecond           int64
	FinalSpoolMaxBytes       int64
	AutoReconcilePublication bool
}

func defaultNetworkPolicy() networkPolicy {
	return networkPolicy{MaxRequests: chunkfs.DefaultNetworkConcurrentRequests,
		BytesPerSecond: chunkfs.DefaultNetworkBytesPerSecond}
}
func openNamespaceWithConfig(dir string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, opts ...networkPolicy) (*namespace, error) {
	return openNamespaceForReview(dir, store, block, budget, totalBudget, maxLogical, false, opts...)
}

type namespaceOpenMode uint8

const (
	namespaceMount namespaceOpenMode = iota
	namespaceReadOnlyMount
	namespaceProofReview
)

// Cleanup review refuses source uncertainty rather than committing recovery
// as a side effect of planning. Ordinary mounts retain their existing path.
func openNamespaceForReview(dir string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, review bool, opts ...networkPolicy) (*namespace, error) {
	mode := namespaceMount
	if review {
		mode = namespaceProofReview
	}
	return openNamespaceWithLayout(dir, store, block, budget, totalBudget, maxLogical, mode, "", opts...)
}

func openNamespaceWithLayout(dir string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, mode namespaceOpenMode, publicationQueue string, opts ...networkPolicy) (*namespace, error) {
	review := mode == namespaceProofReview
	if publicationQueue != "" && (!filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !filepath.IsAbs(publicationQueue) || filepath.Clean(publicationQueue) != publicationQueue) {
		return nil, errNSInvalid
	}
	if review {
		var disk nsDisk
		if err := completionRead(filepath.Join(dir, "tree.json"), &disk); err != nil {
			return nil, err
		}
	}
	if len(opts) > 1 {
		return nil, errNSInvalid
	}
	policy := defaultNetworkPolicy()
	if len(opts) == 1 {
		policy = opts[0]
	}
	if dir == "" || store == nil || block < 4096 || budget < block || totalBudget < block || maxLogical < 0 {
		return nil, errNSInvalid
	}
	if err := os.MkdirAll(filepath.Join(dir, "volumes"), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".tree-lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errNSBusy
	}
	backend, scope, bErr := identity(store)
	if bErr != nil {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		return nil, bErr
	}
	// One process-local network admission controller per locked FUSE
	// namespace. It sits BELOW the shared read cache so cache hits are
	// local, while all backend GET/PUT/Final/GC traffic is admitted.
	// Offline test stores use the same constraints to prove behaviour.
	networkBudget, netErr := chunkfs.NewNetworkBudget(policy.MaxRequests, policy.BytesPerSecond)
	if netErr != nil {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		return nil, netErr
	}
	metered, netErr := chunkfs.NewNetworkStore(store, networkBudget, block)
	if netErr != nil {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		return nil, netErr
	}
	cache, cacheErr := chunkfs.NewReadCache(metered, 16<<20)
	if cacheErr != nil {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		return nil, cacheErr
	}
	minFree := int64(0)
	if backend == "sberdisk" {
		minFree = 2 << 30
	}
	// Across all file volumes of this locked namespace, no more than
	// 64 MiB of verified intermediate finals can be resident on SSD by
	// default. The cloud backend preserves 2 GiB of free space.
	sharedSpool, e := chunkfs.NewSpoolBudget(64<<20, minFree)
	if policy.FinalSpoolMaxBytes != 0 {
		sharedSpool, e = chunkfs.NewLargeFinalSpoolBudget(policy.FinalSpoolMaxBytes, 2<<30)
	}
	if e != nil {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		return nil, e
	}
	sharedRAM, e := chunkfs.NewFinalRAMBudget(64<<20, 8)
	if e != nil {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
		return nil, e
	}
	n := &namespace{lock: lock, ioMu: make(namespaceIOLock, 1), dir: dir, store: cache, readCache: cache, networkBudget: networkBudget, spoolBudget: sharedSpool, autoReconcilePublication: policy.AutoReconcilePublication, finalRAMBudget: sharedRAM, blocks: block, budget: budget, totalBudget: totalBudget, maxLogical: maxLogical, backend: backend, scope: scope, nodes: map[string]entryMeta{}, volumes: map[string]*chunkfs.Volume{}}
	content, err := readNamespaceTree(n.statePath())
	if errors.Is(err, os.ErrNotExist) {
		n.nodes[nsRoot] = entryMeta{ID: nsRoot, Kind: "dir"}
		if publicationQueue != "" {
			if err = checkFreshPublicationState(dir); err != nil {
				n.close()
				return nil, err
			}
			n.publicationPrefix, n.completionQueue = ordinaryPublicationPrefix, publicationQueue
		}
		err = n.save(n.nodes, nil)
	} else if err == nil {
		var data nsDisk
		err = json.Unmarshal(content, &data)
		if err == nil && (!validCompletionDisk(data) ||
			(data.Backend == "" && backend != "offline") ||
			(data.Backend != "" && (data.Backend != backend || data.Scope != scope))) {
			err = fmt.Errorf("%w: completion metadata or backend identity is invalid", errNSInvalid)
		}
		if err == nil {
			for _, it := range data.Items {
				if _, ok := n.nodes[it.ID]; ok {
					err = errNSInvalid
					break
				}
				n.nodes[it.ID] = it
			}
			n.tomb = data.Tombstones
			if err == nil {
				err = checkTree(n.nodes, n.tomb)
			}
			if err == nil {
				n.loadCompletionDisk(data)
			}
		}
	}
	if err != nil {
		n.close()
		return nil, err
	}
	if n.publicationPrefix != "" && n.completionQueueID == "" {
		entries, e := os.ReadDir(filepath.Join(dir, "volumes"))
		if e != nil || len(entries) != 0 {
			n.close()
			return nil, errNSInvalid
		}
	}
	allFileIDs := make(map[string]bool, len(n.nodes)+len(n.tomb))
	for id, it := range n.nodes {
		if it.Kind == "file" {
			allFileIDs[id] = true
		}
	}
	// Tombstoned volumes must remain accounted for until explicit GC.
	// Otherwise deleting filenames could bypass the global staging limit
	// while leaving their durable payloads on the VPS disk.
	for _, id := range n.tomb {
		allFileIDs[id] = true
	}
	if review {
		if len(allFileIDs) > cleanupPlanMaxVolumes {
			n.close()
			return nil, chunkfs.ErrBudget
		}
		var metadataBytes int64
		// Bound metadata BEFORE opening every Volume, rather than discover
		// an excessive reference set after materializing the whole namespace.
		for id := range allFileIDs {
			st, e := os.Lstat(filepath.Join(n.volumePath(id), "manifest.json"))
			if privateDir(n.volumePath(id)) != nil || e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() <= 0 || st.Size() > 4<<20 {
				n.close()
				return nil, errNSInvalid
			}
			metadataBytes += st.Size()
			if metadataBytes > cleanupReviewMaxMetadataBytes {
				n.close()
				return nil, chunkfs.ErrBudget
			}
		}
	}
	for id := range allFileIDs {
		v, e := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(id), BlockBytes: n.blocks, MaxStageBytes: n.budget, MaxSizeBytes: n.maxLogical, SpoolBudget: n.spoolBudget, FinalRAMBudget: n.finalRAMBudget, Store: n.store})
		if e != nil {
			n.close()
			return nil, fmt.Errorf("file volume %s: %w", id, e)
		}
		if n.sealed[id] && !n.completionSourceReady(v) {
			_ = v.Close()
			n.close()
			return nil, fmt.Errorf("%w: sealed file source state is not ready", errNSInvalid)
		}
		if v.HasPending() {
			if review {
				_ = v.Close()
				n.close()
				return nil, chunkfs.ErrPending
			}
			// A crash may happen after an immutable remote PUT committed,
			// but before the response was journaled. Reconcile the exact
			// known object by read-only GET and digest verification. Never
			// replay an uncertain PUT. Read-only mounts can expose the old
			// refs and staged records when the exact cloud name is absent.
			// The deadline covers the paginated lookup and the signed body.
			recoveryCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			recoveryErr := v.Recover(recoveryCtx)
			cancel()
			if recoveryErr != nil {
				var status *sdk.APIError
				if mode != namespaceReadOnlyMount || backend != "sberdisk" || !errors.As(recoveryErr, &status) || status.Operation != "find" || status.StatusCode != http.StatusNotFound {
					_ = v.Close()
					n.close()
					return nil, fmt.Errorf("file %s: uncertain cloud upload remains quarantined: %w", id, recoveryErr)
				}
				log.Print("CHUNKFS_PENDING_BLOCK_RETAINED_READ_ONLY")
			}
		}
		n.volumes[id] = v
	}
	for id, seal := range n.completionSeals {
		v := n.volumes[id]
		item, ok := n.nodes[id]
		if v == nil || !ok || item.Kind != "file" || v.Size() != seal.Size || !n.completionSourceReady(v) {
			n.close()
			return nil, errNSInvalid
		}
	}
	if err := n.validatePublicationRoutes(); err != nil {
		n.close()
		return nil, err
	}
	if _, used := n.stagePressure(); used > n.totalBudget {
		n.close()
		return nil, chunkfs.ErrBudget
	}
	return n, nil
}
func (n *namespace) close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, v := range n.volumes {
		_ = v.Close()
	}
	n.volumes = nil
	if n.lock != nil {
		_ = syscall.Flock(int(n.lock.Fd()), syscall.LOCK_UN)
		_ = n.lock.Close()
		n.lock = nil
	}
}
func (n *namespace) copyNodes() map[string]entryMeta {
	copy := make(map[string]entryMeta, len(n.nodes)+1)
	for k, v := range n.nodes {
		copy[k] = v
	}
	return copy
}
func (n *namespace) findChild(parent, name string) (entryMeta, bool) {
	for _, it := range n.nodes {
		if it.Parent == parent && it.Name == name && it.ID != nsRoot {
			return it, true
		}
	}
	return entryMeta{}, false
}
func (n *namespace) child(parent, name string) (entryMeta, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.findChild(parent, name)
}
func (n *namespace) children(parent string) []entryMeta {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := []entryMeta{}
	for _, it := range n.nodes {
		if it.Parent == parent && it.ID != nsRoot {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func (n *namespace) create(parent, name, kind string) (_ entryMeta, err error) {
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.completionGuardLocked(); err != nil {
		return entryMeta{}, err
	}
	if !validName(name) || (kind != "file" && kind != "dir") {
		return entryMeta{}, errNSInvalid
	}
	p, ok := n.nodes[parent]
	if !ok || p.Kind != "dir" {
		return entryMeta{}, errNSNotDir
	}
	if _, ok = n.findChild(parent, name); ok {
		return entryMeta{}, errNSExist
	}
	id, err := newID()
	if err != nil {
		return entryMeta{}, err
	}
	if _, collide := n.nodes[id]; collide {
		return entryMeta{}, errNSBusy
	}
	item := entryMeta{ID: id, Parent: parent, Name: name, Kind: kind}
	if kind == "file" {
		dir := n.volumePath(id)
		if err = os.Mkdir(dir, 0700); err != nil {
			return entryMeta{}, err
		}
		defer func() {
			if err == nil {
				return
			}
			if v := n.volumes[id]; v != nil {
				err = errors.Join(err, v.Close())
				delete(n.volumes, id)
			}
			// An error after the tree rename leaves its durability unknown.
			// Keep the volume in that case so recovery can follow the tree.
			if !n.poison {
				err = errors.Join(err, os.RemoveAll(dir), syncCompletionDir(filepath.Dir(dir)))
			}
		}()
		v, err := chunkfs.Open(chunkfs.Options{Dir: dir, BlockBytes: n.blocks, MaxStageBytes: n.budget, MaxSizeBytes: n.maxLogical, SpoolBudget: n.spoolBudget, FinalRAMBudget: n.finalRAMBudget, Store: n.store})
		if err != nil {
			return entryMeta{}, err
		}
		n.volumes[id] = v
		// Persist the new volume directory entry before naming it in the tree.
		if err = syncCompletionDir(filepath.Dir(dir)); err != nil {
			return entryMeta{}, err
		}
	}
	nodes := n.copyNodes()
	nodes[id] = item
	if err = n.save(nodes, n.tomb); err != nil {
		return entryMeta{}, err
	}
	return item, nil
}
func (n *namespace) volume(id string) *chunkfs.Volume {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.volumes[id]
}
func (n *namespace) unlink(parent, name string, dir bool) error {
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.completionGuardLocked(); err != nil {
		return err
	}
	item, ok := n.findChild(parent, name)
	if !ok {
		return errNSMissing
	}
	if n.hasCompletionSeal(item.ID) {
		return errNSSealed
	}
	if dir && item.Kind != "dir" || !dir && item.Kind != "file" {
		return errNSNotDir
	}
	for _, child := range n.nodes {
		if child.Parent == item.ID {
			return errNSDirNotEmpty
		}
	}
	nodes := n.copyNodes()
	delete(nodes, item.ID)
	tomb := append([]string(nil), n.tomb...)
	if item.Kind == "file" {
		tomb = append(tomb, item.ID)
	}
	return n.save(nodes, tomb)
}
func (n *namespace) rename(parent, name, destParent, destName string, noReplace bool) error {
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.completionGuardLocked(); err != nil {
		return err
	}
	if !validName(destName) {
		return errNSInvalid
	}
	src, ok := n.findChild(parent, name)
	if !ok {
		return errNSMissing
	}
	if n.hasCompletionSeal(src.ID) {
		return errNSSealed
	}
	parentMeta, ok := n.nodes[destParent]
	if !ok || parentMeta.Kind != "dir" {
		return errNSNotDir
	}
	if parent == destParent && name == destName {
		return nil
	}
	// Moving a directory into its own subtree would create a cycle.
	for cur := destParent; cur != nsRoot; {
		if cur == src.ID {
			return errNSInvalid
		}
		ancestor, ok := n.nodes[cur]
		if !ok {
			return errNSInvalid
		}
		cur = ancestor.Parent
	}
	nodes := n.copyNodes()
	tomb := append([]string(nil), n.tomb...)
	if target, exists := n.findChild(destParent, destName); exists {
		if n.hasCompletionSeal(target.ID) {
			return errNSSealed
		}
		if noReplace {
			return errNSExist
		}
		if target.Kind != src.Kind {
			return errNSInvalid
		}
		for _, child := range nodes {
			if child.Parent == target.ID {
				return errNSDirNotEmpty
			}
		}
		if target.Kind == "file" {
			tomb = append(tomb, target.ID)
		}
		delete(nodes, target.ID)
	}
	src.Parent = destParent
	src.Name = destName
	nodes[src.ID] = src
	return n.save(nodes, tomb)
}
