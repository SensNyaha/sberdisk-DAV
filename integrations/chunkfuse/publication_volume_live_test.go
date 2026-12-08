//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type publicationVolumeObservation struct {
	Root        string
	Files       []publicationVolumeFile
	Ledger      chunkfs.TransferBudgetStats
	Connections int64
	VerifiedTLS bool
}
type publicationVolumeFile struct {
	Dir            string
	Proof          chunkfs.Publication
	Identity       chunkfs.ObjectIdentity
	Sources        []chunkfs.BlockRef
	SourceIdentity chunkfs.ObjectIdentity
}

func publicationVolumeTrace(t *testing.T, limit int64) (context.Context, func(), *atomic.Int64, *atomic.Bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	connections, verified := &atomic.Int64{}, &atomic.Bool{}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		if connections.Add(1) > limit {
			cancel()
			return
		}
		if connection, ok := info.Conn.(*tls.Conn); ok {
			state := connection.ConnectionState()
			if len(state.VerifiedChains) > 0 {
				verified.Store(true)
			}
		}
	}})
	return ctx, cancel, connections, verified
}

func publicationVolumeClient(t *testing.T) *sdk.Client {
	t.Helper()
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPublicationRealVolumeOwnedRoutes(t *testing.T) {
	if os.Getenv("SBERDISK_PUBLICATION_VOLUME_LIVE") != "1" {
		t.Skip("fresh independent real Volume route canary")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("owned write authority required")
	}
	root := os.Getenv("SBERDISK_PUBLICATION_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v134pub_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("fresh exact root required")
	}
	const base = "/data/publication-volume"
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal("one-use state; never replay", err)
	}
	journal := base + "/journal"
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel, connections, verified := publicationVolumeTrace(t, 128)
	defer cancel()
	c := publicationVolumeClient(t)
	if err := c.ProfileReachable(ctx); err != nil {
		t.Fatal("server authority", err)
	}
	w, err := sdk.NewSandboxWriterWithJournal(c, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("fresh root; never repeat", err)
	}
	a, err := chunkfs.NewSberDiskPublicationAdapter(c, w, root, journal, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, base+"/budget", root, 1_000_000, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	network, err := chunkfs.NewNetworkBudget(2, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	ns, err := chunkfs.NewNetworkStore(b, network, 4096)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := chunkfs.NewReadCache(ns, 16384)
	if err != nil {
		t.Fatal(err)
	}
	observation := publicationVolumeObservation{Root: root}
	for i, dir := range []string{"alpha", "beta"} {
		data := bytes.Repeat([]byte{byte(181 + i)}, 4096)
		sha := reviewSHA(data)
		volumeDir := filepath.Join(base, "volumes", dir)
		v, err := chunkfs.Open(chunkfs.Options{Dir: volumeDir, Store: cache, BlockBytes: 4096, MaxStageBytes: 4096, MaxSizeBytes: 4096})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = v.WriteAt(ctx, data, 0); err != nil {
			v.Close()
			t.Fatal("source write; no replay", err)
		}
		if err = v.Sync(ctx); err != nil {
			v.Close()
			t.Fatal("source sync; retain uncertainty", err)
		}
		key := "files/torrent/" + dir + "/same.bin"
		if err = v.BindPublication(ctx, key); err != nil {
			v.Close()
			t.Fatal("immutable route", err)
		}
		if err = v.Finalize(ctx, key, 4096, sha); err != nil {
			v.Close()
			t.Fatal("final; retain all evidence, no replay", err)
		}
		r, err := v.InspectReferences()
		if err != nil || len(r.References) != 1 || r.Final == nil || !r.Final.Verified || r.PublicationKey != key {
			v.Close()
			t.Fatal("source/final review", err)
		}
		p := chunkfs.Publication{VolumeID: v.VolumeID(), Key: key, Size: 4096, SHA256: sha}
		id, err := b.InspectObject(ctx, key)
		if err != nil || id.ID <= 0 || id.Size != 4096 {
			v.Close()
			t.Fatal("provider final identity", err)
		}
		sourceID, err := b.InspectObject(ctx, r.References[0].Key)
		if err != nil || sourceID.ID <= 0 || sourceID.Size != 4096 {
			v.Close()
			t.Fatal("source identity", err)
		}
		v.Close()
		observation.Files = append(observation.Files, publicationVolumeFile{Dir: volumeDir, Proof: p, Identity: id, Sources: r.References, SourceIdentity: sourceID})
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("pending evidence", err)
	}
	if !verified.Load() {
		t.Fatal("verified TLS trace missing")
	}
	observation.Ledger = b.Stats()
	observation.Connections = connections.Load()
	observation.VerifiedTLS = true
	if err = completionCrashWrite(base+"/result.json", observation); err != nil {
		t.Fatal(err)
	}
	t.Logf("REAL_PUBLICATION_VOLUME_ROUTES_PASS files=2 same_basename=true source_objects=2 retained=true namespace=false gc=false ledger=%d connections=%d tls_verified=true", observation.Ledger.ReservedBytes, observation.Connections)
}

func TestPublicationRealVolumeAdmissionRefusal(t *testing.T) {
	if os.Getenv("SBERDISK_PUBLICATION_ADMISSION_LIVE") != "1" {
		t.Skip("fresh real publication admission test")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("owned write authority required")
	}
	root := os.Getenv("SBERDISK_PUBLICATION_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v143admission_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("fresh exact root required")
	}
	const base = "/data/publication-admission"
	const block = 4096
	const key = "files/torrent/original.bin"
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal("one-use state; never replay", err)
	}
	journal := base + "/journal"
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel, connections, verified := publicationVolumeTrace(t, 128)
	defer cancel()
	if err := validateCloudDNS(ctx); err != nil {
		t.Fatal("public provider DNS", err)
	}
	client := publicationVolumeClient(t)
	if err := client.ProfileReachable(ctx); err != nil {
		t.Fatal("server authority", err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("fresh root; never repeat", err)
	}
	adapter, err := chunkfs.NewSberDiskPublicationAdapter(client, writer, root, journal, block, block)
	if err != nil {
		t.Fatal(err)
	}
	budgetDir := base + "/budget"
	budget, err := chunkfs.NewTransferBudget(adapter, budgetDir, root, 4*block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	network, err := chunkfs.NewNetworkBudget(2, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store, err := chunkfs.NewNetworkStore(budget, network, block)
	if err != nil {
		t.Fatal(err)
	}
	volumeDir := base + "/volume"
	open := func() *chunkfs.Volume {
		t.Helper()
		v, err := chunkfs.Open(chunkfs.Options{Dir: volumeDir, Store: store, BlockBytes: block, MaxStageBytes: block, MaxSizeBytes: block})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { v.Close() })
		return v
	}
	v := open()
	data := bytes.Repeat([]byte{0x79}, block)
	sha := reviewSHA(data)
	if n, err := v.WriteAt(ctx, data, 0); err != nil || n != len(data) {
		t.Fatal("stage source", n, err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal("source upload outcome retained", err)
	}
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal("ordinary route", err)
	}
	refs, err := v.InspectReferences()
	if err != nil || len(refs.References) != 1 {
		t.Fatal("one source required", err)
	}
	manifest := filepath.Join(volumeDir, "manifest.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Finalize(ctx, key, block, sha); !errors.Is(err, chunkfs.ErrBudget) || errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("expected local admission refusal before final POST", err)
	}
	if after, err := os.ReadFile(manifest); err != nil || !bytes.Equal(before, after) {
		t.Fatal("refusal changed durable evidence", err)
	}
	refused := budget.Stats()
	if refused.ReservedBytes != 4*block || refused.AttemptedOps != 5 {
		t.Fatal("refusal changed cumulative accounting", refused)
	}
	proof := chunkfs.Publication{VolumeID: v.VolumeID(), Key: key, Size: block, SHA256: sha}
	if err := budget.PreflightPublication(ctx, proof, false); err != nil {
		t.Fatal("confirm exact final absent", err)
	}
	source := refs.References[0]
	beforeSource, err := budget.InspectObject(ctx, source.Key)
	if err != nil || beforeSource.ID <= 0 || beforeSource.Size != block {
		t.Fatal("source identity", err)
	}
	beforeReceipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+source.Key, beforeSource.ID)
	if err != nil || beforeReceipt.SourceSHA256 != sha || beforeReceipt.FileBytes != block {
		t.Fatal("source upload receipt", err)
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("unexpected SDK intent", err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = open()
	if _, exists := v.FinalState(); exists || v.PublicationKey() != key || v.VolumeID() != proof.VolumeID {
		t.Fatal("cold route or intent differs")
	}
	ledger, err := os.ReadFile(filepath.Join(budgetDir, "transfer-budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := budget.IncreaseLimit(ctx, reviewSHA(ledger), 8*block); err != nil {
		t.Fatal("local ceiling review", err)
	}
	if stats := budget.Stats(); stats.ReservedBytes != refused.ReservedBytes || stats.AttemptedOps != 7 {
		t.Fatal("ceiling increase changed prior accounting", stats)
	}
	if err := v.Finalize(ctx, key, block, sha); err != nil {
		t.Fatal("first admitted final; preserve evidence", err)
	}
	if final, ok := v.FinalState(); !ok || !final.Verified || final.SHA256 != sha {
		t.Fatal("first admitted final lacks verification")
	}
	identity, err := budget.InspectObject(ctx, key)
	if err != nil || identity.ID <= 0 || identity.Size != block {
		t.Fatal("final identity", err)
	}
	if afterSource, err := budget.InspectObject(ctx, source.Key); err != nil || afterSource != beforeSource {
		t.Fatal("source identity changed", err)
	}
	if afterReceipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+source.Key, beforeSource.ID); err != nil || afterReceipt != beforeReceipt {
		t.Fatal("source upload receipt changed", err)
	}
	if receipts, err := filepath.Glob(journal + "/*.upload-owned"); err != nil || len(receipts) != 2 {
		t.Fatal("expected one source and one final receipt", err)
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("unexpected SDK pending after final", err)
	}
	stats := budget.Stats()
	if stats.ReservedBytes != 8*block || stats.AttemptedOps != 14 || !verified.Load() || connections.Load() > 128 {
		t.Fatal("metered proof or verified TLS differs", stats)
	}
	observation := struct {
		Refused, Current chunkfs.TransferBudgetStats
		Final, Source    chunkfs.ObjectIdentity
		VerifiedTLS      bool
		Connections      int64
	}{refused, stats, identity, beforeSource, true, connections.Load()}
	if err := completionCrashWrite(base+"/result.json", observation); err != nil {
		t.Fatal(err)
	}
	t.Logf("REAL_PUBLICATION_ADMISSION_PASS refused_payload=%d final_payload=%d attempts=%d connections=%d", refused.ReservedBytes, stats.ReservedBytes, stats.AttemptedOps, connections.Load())
}

func TestPublicationRealVolumeGETOnlyReview(t *testing.T) {
	if os.Getenv("SBERDISK_PUBLICATION_VOLUME_REVIEW") != "1" {
		t.Skip("separate retained Volume route GET-only review")
	}
	const base = "/data/publication-volume"
	var original publicationVolumeObservation
	if err := completionRead(base+"/result.json", &original); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v134pub_[a-f0-9]{16}$`).MatchString(original.Root) || original.Root != os.Getenv("SBERDISK_PUBLICATION_ROOT") || len(original.Files) != 2 {
		t.Fatal("exact retained scope")
	}
	ctx, cancel, connections, verified := publicationVolumeTrace(t, 64)
	defer cancel()
	c := publicationVolumeClient(t)
	a, err := chunkfs.NewSberDiskPublicationAdapter(c, nil, original.Root, base+"/journal", 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, base+"/budget", original.Root, 1_000_000, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Stats() != original.Ledger {
		t.Fatal("original spend changed; no reset")
	}
	for i, file := range original.Files {
		if file.Dir != filepath.Join(base, "volumes", []string{"alpha", "beta"}[i]) || file.Proof.Key != "files/torrent/"+[]string{"alpha", "beta"}[i]+"/same.bin" || file.Proof.Size != 4096 || len(file.Sources) != 1 {
			t.Fatal("unexpected original route")
		}
		before, err := os.ReadFile(filepath.Join(file.Dir, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		v, err := chunkfs.Open(chunkfs.Options{Dir: file.Dir, Store: b, BlockBytes: 4096, MaxStageBytes: 4096, MaxSizeBytes: 4096})
		if err != nil {
			t.Fatal("nil-writer cold reopen", err)
		}
		if v.PublicationKey() != file.Proof.Key {
			v.Close()
			t.Fatal("persisted route changed")
		}
		f, ok := v.FinalState()
		v.Close()
		if !ok || !f.Verified || f.Key != file.Proof.Key || f.SHA256 != file.Proof.SHA256 || f.Pruning {
			t.Fatal("final/source state changed")
		}
		sourceID, err := b.InspectObject(ctx, file.Sources[0].Key)
		if err != nil || sourceID != file.SourceIdentity {
			t.Fatal("source identity changed", err)
		}
		source, err := b.Get(ctx, file.Sources[0].Key)
		if err != nil || len(source) != 4096 || reviewSHA(source) != file.Sources[0].SHA256 {
			t.Fatal("original source bytes", err)
		}
		id, err := b.InspectObject(ctx, file.Proof.Key)
		if err != nil || id != file.Identity {
			t.Fatal("original final identity", err)
		}
		r, err := b.OpenPublished(ctx, file.Proof)
		if err != nil {
			t.Fatal("readonly owner proof", err)
		}
		data, err := io.ReadAll(io.LimitReader(r, 4097))
		err = errors.Join(err, r.Close())
		if err != nil || len(data) != 4096 || reviewSHA(data) != file.Proof.SHA256 {
			t.Fatal("ordinary bytes", err)
		}
		foreign := file.Proof
		foreign.VolumeID = strings.Repeat("f", 32)
		if r, err = b.OpenPublished(ctx, foreign); !errors.Is(err, chunkfs.ErrPending) {
			if r != nil {
				r.Close()
			}
			t.Fatal("foreign volume adopted matching ordinary file", err)
		}
		out := make([]byte, 17)
		if n, err := b.ReadPublishedAt(ctx, file.Proof, out, 5); err != nil || n != 17 || !bytes.Equal(out, data[5:22]) {
			t.Fatal("ordinary 206 range", err)
		}
		owner, err := file.Proof.OwnerSHA256()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = sdk.ReadSandboxOwnedUploadFor(original.Root, base+"/journal", original.Root+"/"+file.Proof.Key, id.ID, owner); err != nil {
			t.Fatal("local exact origin", err)
		}
		after, err := os.ReadFile(filepath.Join(file.Dir, "manifest.json"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("readonly cold reopened manifest changed", err)
		}
	}
	// Ordinary SDK output view sees only original torrent paths, no sources.
	dirs, err := c.ListAll(ctx, original.Root+"/files/torrent")
	if err != nil || len(dirs) != 2 {
		t.Fatal("ordinary torrent tree", err)
	}
	seen := map[string]bool{}
	for _, dir := range dirs {
		if !dir.IsFolder || (dir.Name != "alpha" && dir.Name != "beta") || seen[dir.Name] {
			t.Fatal("unexpected output entry")
		}
		seen[dir.Name] = true
	}
	for _, entry := range []struct {
		parent, name string
		folder       bool
	}{{original.Root + "/files", "torrent", true}, {original.Root + "/files/torrent/alpha", "same.bin", false}, {original.Root + "/files/torrent/beta", "same.bin", false}} {
		list, err := c.ListAll(ctx, entry.parent)
		if err != nil || len(list) != 1 || list[0].Name != entry.name || list[0].IsFolder != entry.folder {
			t.Fatal("ordinary output tree", err)
		}
	}
	if !verified.Load() {
		t.Fatal("TLS trace missing")
	}
	if err = completionCrashWrite(base+"/review.json", map[string]any{"files": 2, "writer": false, "mutations": 0, "sources_retained": true, "original_ids_sha": true, "foreign_volume_rejected": true, "ordinary_tree": true, "range": true, "manifests_unchanged": true, "connections": connections.Load(), "tls_verified": true, "ledger": b.Stats()}); err != nil {
		t.Fatal(err)
	}
	t.Logf("REAL_PUBLICATION_VOLUME_GET_ONLY_PASS files=2 original_ids_sha=true foreign_refused=true ordinary_tree=true range=true writer=false ledger=%d", b.Stats().ReservedBytes)
}

func reviewSHA(data []byte) string {
	// Kept independent of the chunkfs unexported digest helper.
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
