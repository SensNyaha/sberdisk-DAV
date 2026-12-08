//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestPublicationVolumeSDKOriginAndCloseIdentity(t *testing.T) {
	for _, mode := range []string{"healthy", "changed-id-on-close", "foreign-owner"} {
		t.Run(mode, func(t *testing.T) {
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
			ctx := context.Background()
			w, err := sdk.NewSandboxWriterWithJournal(f.client, f.root, f.journal)
			if err != nil {
				t.Fatal(err)
			}
			a, err := chunkfs.NewSberDiskPublicationAdapter(f.client, w, f.root, f.journal, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			v, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(t.TempDir(), "volume"), Store: a, BlockBytes: 4096, MaxStageBytes: 4096})
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			data := bytes.Repeat([]byte{187}, 4096)
			if _, err = v.WriteAt(ctx, data, 0); err != nil {
				t.Fatal(err)
			}
			if err = v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			key := "files/torrent/sub/ordinary.bin"
			if err = v.BindPublication(ctx, key); err != nil {
				t.Fatal(err)
			}
			if err = v.Finalize(ctx, key, 4096, reviewSHA(data)); err != nil {
				t.Fatal(err)
			}
			p := chunkfs.Publication{VolumeID: v.VolumeID(), Key: key, Size: 4096, SHA256: reviewSHA(data)}
			ro, err := chunkfs.NewSberDiskPublicationAdapter(f.client, nil, f.root, f.journal, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "foreign-owner" {
				p.VolumeID = strings.Repeat("f", 32)
				if r, err := ro.OpenPublished(ctx, p); !errors.Is(err, chunkfs.ErrPending) {
					if r != nil {
						r.Close()
					}
					t.Fatal("foreign SDK origin adopted", err)
				}
				return
			}
			r, err := ro.OpenPublished(ctx, p)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(got, data) {
				r.Close()
				t.Fatal("SDK ordinary bytes", err)
			}
			if mode == "changed-id-on-close" {
				f.cloud.mu.Lock()
				f.cloud.ids[f.root+"/"+key] += 100000
				f.cloud.mu.Unlock()
			}
			err = r.Close()
			if mode == "healthy" && err != nil || mode != "healthy" && err == nil {
				t.Fatal("post-read identity not checked", err)
			}
			if repeated := r.Close(); !errors.Is(repeated, err) {
				t.Fatal("close lost its original proof error", repeated)
			}
			if f.cloud.deletes != 0 || f.cloud.purges != 0 {
				t.Fatal("ownership proof deleted sources")
			}
		})
	}
}

func TestPublicationVolumePreRouteCLIRefusesBeforeFinalIntent(t *testing.T) {
	cli := os.Getenv("SBERDISK_PRE_PUBLICATION_CLI")
	if cli == "" {
		t.Skip("explicit prior production CLI required")
	}
	if info, err := os.Stat(cli); err != nil || !info.Mode().IsRegular() {
		t.Fatal("prior CLI missing", err)
	}
	base := t.TempDir()
	cloud, state := filepath.Join(base, "cloud"), filepath.Join(base, "state")
	store := chunkfs.OfflineStore{Root: cloud}
	n, err := openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	item, err := n.create(nsRoot, "ordinary.bin", "file")
	if err != nil {
		n.close()
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte{191}, 4096)
	if _, err = n.WriteAt(context.Background(), item.ID, data, 0); err != nil {
		n.close()
		t.Fatal(err)
	}
	if err = n.Sync(context.Background(), item.ID); err != nil {
		n.close()
		t.Fatal(err)
	}
	v := n.volume(item.ID)
	if err = v.BindPublication(context.Background(), "files/ordinary.bin"); err != nil {
		n.close()
		t.Fatal(err)
	}
	if _, ok := v.FinalState(); ok {
		n.close()
		t.Fatal("binding already created final intent")
	}
	n.close()
	for _, dir := range []string{"queue", "journal"} {
		if err := os.Mkdir(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	cloudSnapshot := func() map[string]string {
		out := map[string]string{}
		if err := filepath.WalkDir(cloud, func(file string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			h, err := rotationFileSHA(file)
			if err == nil {
				out[file] = h
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	cloudBefore := cloudSnapshot()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "-multi", "-backend=offline", "-state="+state, "-offline-cloud="+cloud, "-block-bytes=4096", "-stage-max-bytes=8192", "-total-stage-max-bytes=16384", "-action=finalize", "-file=ordinary.bin", "-expected-size=4096", "-expected-sha256="+reviewSHA(data), "-confirm-client-complete")
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil || err == nil || !bytes.Contains(output, []byte("chunkfs: invalid configuration or state")) {
		t.Fatal("old CLI did not refuse new manifest before intent", err, string(output))
	}
	after, err := gcEvidenceDigest(base)
	if err != nil || after != before {
		t.Fatal("old CLI mutated route/source evidence", err)
	}
	if !reflect.DeepEqual(cloudBefore, cloudSnapshot()) {
		t.Fatal("old CLI mutated emulator objects")
	}
	n, err = openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0)
	if err == nil {
		n.close()
		t.Fatal("new namespace owner accepted ordinary Volume under legacy tree")
	}
	// The standalone Volume format remains readable, but its namespace must
	// explicitly carry the new layout/queue fence before exposing this route.
	v, err = chunkfs.Open(chunkfs.Options{Dir: filepath.Join(state, "volumes", item.ID), Store: store, BlockBytes: 4096, MaxStageBytes: 8192})
	if err != nil {
		t.Fatal("standalone new Volume reader", err)
	}
	defer v.Close()
	if v.PublicationKey() != "files/ordinary.bin" {
		t.Fatal("new Volume lost route")
	}
}

func TestPublicationVolumeSDKTargetPreflightNeverMutates(t *testing.T) {
	for _, kind := range []string{"occupied", "parent-is-file"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
			w, err := sdk.NewSandboxWriterWithJournal(f.client, f.root, f.journal)
			if err != nil {
				t.Fatal(err)
			}
			a, err := chunkfs.NewSberDiskPublicationAdapter(f.client, w, f.root, f.journal, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			v, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(t.TempDir(), "volume"), Store: a, BlockBytes: 4096, MaxStageBytes: 4096})
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			data := bytes.Repeat([]byte{197}, 4096)
			if _, err = v.WriteAt(ctx, data, 0); err != nil {
				t.Fatal(err)
			}
			if err = v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			if err = w.EnsureDirectory(ctx, f.root+"/files"); err != nil {
				t.Fatal(err)
			}
			occupied, key := f.root+"/files/ordinary.bin", "files/ordinary.bin"
			if kind == "parent-is-file" {
				occupied, key = f.root+"/files/torrent", "files/torrent/sub/ordinary.bin"
			}
			if _, err = w.Upload(ctx, occupied, "application/octet-stream", 4096, bytes.NewReader(data)); err != nil {
				t.Fatal(err)
			}
			f.cloud.mu.Lock()
			uploads, deletes, purges := f.cloud.uploads, f.cloud.deletes, f.cloud.purges
			originalID := f.cloud.ids[occupied]
			f.cloud.mu.Unlock()
			if err = v.BindPublication(ctx, key); err != nil {
				t.Fatal(err)
			}
			err = v.Finalize(ctx, key, 4096, reviewSHA(data))
			if err == nil {
				t.Fatal("occupied target/ancestor accepted")
			}
			if _, ok := v.FinalState(); ok {
				t.Fatal("known collision created final intent")
			}
			f.cloud.mu.Lock()
			defer f.cloud.mu.Unlock()
			if f.cloud.uploads != uploads || f.cloud.deletes != deletes || f.cloud.purges != purges || f.cloud.ids[occupied] != originalID || !bytes.Equal(f.cloud.files[occupied], data) {
				t.Fatal("GET preflight mutated occupied object")
			}
		})
	}
}
