//go:build linux

package main

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

var errNSCompletionRequired = errors.New("namespace requires its original completion queue and intact seals")

type completionQueueIdentity struct {
	Version int
	ID      string
}
type namespaceCompletionSeal struct {
	ID, SHA256 string
	Size       int64
}

const completionNamespaceSealMax = completionHistoryMaxFiles + completionQueueMax*128

// Queue flock is held. Never recreate the identity of a bound namespace.
func (q *completionQueue) identityLocked(create bool) (string, error) {
	var identity completionQueueIdentity
	err := completionRead(filepath.Join(q.dir, "identity.json"), &identity)
	if errors.Is(err, os.ErrNotExist) && create {
		id, err := newID()
		if err != nil {
			return "", err
		}
		identity = completionQueueIdentity{1, id}
		if err = q.save("identity.json", identity, true); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", errNSCompletionRequired
	}
	if identity.Version != 1 || len(identity.ID) != 32 || !isHexID(identity.ID) {
		return "", errNSCompletionRequired
	}
	return identity.ID, nil
}

func validCompletionDisk(d nsDisk) bool {
	if d.Version == 1 {
		return d.PublicationPrefix == "" && d.CompletionQueue == "" && d.CompletionQueueID == "" && len(d.CompletionSeals) == 0
	}
	versionOK := d.Version == 2 && d.PublicationPrefix == "" || d.Version == 3 && d.PublicationPrefix == ordinaryPublicationPrefix
	if !versionOK || !filepath.IsAbs(d.CompletionQueue) || filepath.Clean(d.CompletionQueue) != d.CompletionQueue || len(d.CompletionSeals) > completionNamespaceSealMax {
		return false
	}
	if d.Version == 3 && d.CompletionQueueID == "" {
		return len(d.Items) == 1 && d.Items[0] == (entryMeta{ID: nsRoot, Kind: "dir"}) && len(d.Tombstones) == 0 && len(d.CompletionSeals) == 0
	}
	if len(d.CompletionQueueID) != 32 || !isHexID(d.CompletionQueueID) {
		return false
	}
	seen := map[string]bool{}
	for _, s := range d.CompletionSeals {
		h, err := hex.DecodeString(s.SHA256)
		if len(s.ID) != 32 || !isHexID(s.ID) || seen[s.ID] || s.Size < 0 || err != nil || len(h) != 32 || s.SHA256 != strings.ToLower(s.SHA256) {
			return false
		}
		seen[s.ID] = true
	}
	return true
}
func (n *namespace) loadCompletionDisk(d nsDisk) {
	n.completionQueue, n.completionQueueID = d.CompletionQueue, d.CompletionQueueID
	n.publicationPrefix = d.PublicationPrefix
	n.completionSeals = map[string]namespaceCompletionSeal{}
	n.sealed = map[string]bool{}
	for _, s := range d.CompletionSeals {
		n.completionSeals[s.ID] = s
		n.sealed[s.ID] = true
	}
}
func (n *namespace) completionGuardLocked() error {
	if n.poison {
		return errNSBusy
	}
	if n.completionQueue != "" && !n.completionReady {
		return errNSCompletionRequired
	}
	return nil
}
func (n *namespace) completionGuard() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.completionGuardLocked()
}

// ioMu is held by prepare/process; local namespace metadata is committed
// before exposing the mount or sending any first final POST.
func (n *namespace) attachCompletion(dir, id string, entries []completionEntry, reviewOnly bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.poison {
		return errNSBusy
	}
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || len(id) != 32 || !isHexID(id) {
		return errNSInvalid
	}
	if n.completionQueue != "" && n.completionQueueID == "" && (n.publicationPrefix != ordinaryPublicationPrefix || len(n.nodes) != 1 || len(n.tomb) != 0 || len(n.completionSeals) != 0 || len(entries) != 0) {
		return errNSCompletionRequired
	}
	if n.completionQueue != "" && (n.completionQueue != dir || n.completionQueueID != "" && n.completionQueueID != id || n.completionQueueID == "" && n.publicationPrefix != ordinaryPublicationPrefix) {
		return errNSCompletionRequired
	}
	seals, err := n.validatedCompletionSeals(entries)
	if err != nil {
		return err
	}
	for old, value := range n.completionSeals {
		if seals[old] != value {
			return errNSCompletionRequired
		}
	}
	changed := n.completionQueue != dir || n.completionQueueID != id || !reflect.DeepEqual(n.completionSeals, seals)
	if changed && reviewOnly {
		return errNSCompletionRequired
	}
	n.completionQueue, n.completionQueueID, n.completionSeals = dir, id, seals
	n.sealed = map[string]bool{}
	for key := range seals {
		n.sealed[key] = true
	}
	if changed {
		if err = n.save(n.nodes, n.tomb); err != nil {
			n.poison = true
			return err
		}
	}
	n.completionReady = true
	return nil
}
func (n *namespace) validatedCompletionSeals(entries []completionEntry) (map[string]namespaceCompletionSeal, error) {
	seals := map[string]namespaceCompletionSeal{}
	for _, e := range entries {
		v := n.volumes[e.ID]
		h, err := hex.DecodeString(e.SHA256)
		if v == nil || v.Size() != e.Size || !n.completionSourceReady(v) || len(e.ID) != 32 || !isHexID(e.ID) || err != nil || len(h) != 32 || e.SHA256 != strings.ToLower(e.SHA256) {
			return nil, errNSInvalid
		}
		seal := namespaceCompletionSeal{e.ID, e.SHA256, e.Size}
		if old, ok := seals[e.ID]; ok && old != seal {
			return nil, errNSInvalid
		}
		seals[e.ID] = seal
	}
	if len(seals) > completionNamespaceSealMax {
		return nil, errNSInvalid
	}
	return seals, nil
}
func (n *namespace) addCompletionSeals(entries []completionEntry) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.completionGuardLocked(); err != nil {
		return err
	}
	if n.completionQueue == "" {
		return errNSCompletionRequired
	}
	added, err := n.validatedCompletionSeals(entries)
	if err != nil {
		return err
	}
	all := map[string]namespaceCompletionSeal{}
	for id, seal := range n.completionSeals {
		all[id] = seal
	}
	for id, seal := range added {
		if old, ok := all[id]; ok && old != seal {
			return errNSInvalid
		}
		all[id] = seal
	}
	if len(all) > completionNamespaceSealMax {
		return errNSInvalid
	}
	if reflect.DeepEqual(n.completionSeals, all) {
		return nil
	}
	n.completionSeals = all
	for id := range all {
		n.sealed[id] = true
	}
	if err = n.save(n.nodes, n.tomb); err != nil {
		n.poison = true
		return err
	}
	return nil
}
