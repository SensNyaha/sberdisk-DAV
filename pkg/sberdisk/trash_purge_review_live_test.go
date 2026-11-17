//go:build linux

package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type purgeReviewGETTransport struct {
	next     http.RoundTripper
	gets     atomic.Int64
	verified atomic.Bool
}

func (tr *purgeReviewGETTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "apigw.sberdisk.ru" || tr.gets.Add(1) > 64 {
		return nil, errors.New("bounded GET-only purge review refused request")
	}
	res, err := tr.next.RoundTrip(r)
	if err == nil && res.TLS != nil && len(res.TLS.VerifiedChains) > 0 {
		tr.verified.Store(true)
	}
	return res, err
}

func purgeReviewRead(file string, max int64) ([]byte, error) {
	st, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > max {
		return nil, ErrWriteContractUnverified
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, ErrWriteContractUnverified
	}
	return b, nil
}

func purgeReviewEvidenceDigest(base string) (string, error) {
	h := sha256.New()
	count, total := 0, int64(0)
	for _, name := range []string{"state", "queue", "journal"} {
		err := filepath.WalkDir(filepath.Join(base, name), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			b, err := purgeReviewRead(p, 4<<20)
			if err != nil {
				return err
			}
			count++
			total += int64(len(b))
			if count > 512 || total > 16<<20 {
				return ErrWriteContractUnverified
			}
			rel, err := filepath.Rel(base, p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			fmt.Fprintf(h, "%s\x00%x\n", rel, sum)
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SDK-only real GET acceptance. Original completed GC evidence is /source RO;
// /audit is separate output. This is NOT an irreversible execution plan:
// cloud final payloads/dependencies are not freshly rereviewed here.
func TestOwnedPurgeReviewRealProviderGETOnly(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_OWNED_PURGE_REVIEW") != "1" {
		t.Skip("explicit readonly owned-trash inspection")
	}
	raw, err := purgeReviewRead("/approval/review.json", 4<<20)
	sha := sha256.Sum256(raw)
	want := os.Getenv("SBERDISK_APPROVED_GC_REVIEW_SHA256")
	if err != nil || !validPendingDigest(want) || hex.EncodeToString(sha[:]) != want {
		t.Fatal("exact original private GC review required")
	}
	var approved struct {
		Root  string `json:"root"`
		Plans []struct {
			SHA  string `json:"plan_sha256"`
			File string `json:"container_plan_file"`
		} `json:"plans"`
	}
	if json.Unmarshal(raw, &approved) != nil || len(approved.Plans) != 2 || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(approved.Root) {
		t.Fatal("retained exact scope required")
	}
	const oldBase = "/data/completion-gc-prepare"
	const base = "/source/completion-gc-prepare"
	before, err := purgeReviewEvidenceDigest(base)
	if err != nil {
		t.Fatal("retained evidence unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := New(v115TokenSource{file: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal("read-only client unavailable")
	}
	tr := &purgeReviewGETTransport{next: c.httpClient.Transport}
	c.httpClient.Transport = tr
	c.uploadHTTPClient.Transport = tr
	type candidate struct {
		Key          string
		ID, Bytes    int64
		SourceSHA256 string
		Observation  PurgeObservation
	}
	var candidates []candidate
	files := 0
	ids := map[int64]bool{}
	for _, entry := range approved.Plans {
		if !strings.HasPrefix(entry.File, oldBase+"/gc-plans/") || filepath.Clean(entry.File) != entry.File {
			t.Fatal("original plan path invalid")
		}
		p, err := purgeReviewRead(strings.Replace(entry.File, oldBase, base, 1), 4<<20)
		h := sha256.Sum256(p)
		if err != nil || hex.EncodeToString(h[:]) != entry.SHA {
			t.Fatal("original plan bytes changed")
		}
		var plan struct {
			Scope string
			Files []struct {
				ID, VolumeID string
				Sources      []struct {
					Key, SHA256 string
					Identity    struct{ ID, Size int64 }
				}
			}
		}
		if json.Unmarshal(p, &plan) != nil || plan.Scope != approved.Root {
			t.Fatal("original source scope changed")
		}
		for _, file := range plan.Files {
			if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(file.ID) {
				t.Fatal("volume id invalid")
			}
			b, err := purgeReviewRead(filepath.Join(base, "state/volumes", file.ID, "manifest.json"), 4<<20)
			var manifest struct {
				VolumeID string
				Pending  any
				Records  []any
				Blocks   map[string]any
				Retired  []any
				Final    *struct {
					Verified, Pruning, GCDone bool
					GCKey                     string
				}
			}
			if err != nil || json.Unmarshal(b, &manifest) != nil || manifest.VolumeID != file.VolumeID || manifest.Pending != nil || len(manifest.Records)+len(manifest.Blocks)+len(manifest.Retired) != 0 || manifest.Final == nil || !manifest.Final.Verified || !manifest.Final.Pruning || !manifest.Final.GCDone || manifest.Final.GCKey != "" {
				t.Fatal("local completed GC evidence changed")
			}
			files++
			for _, source := range file.Sources {
				if !regexp.MustCompile(`^chunkfs/[a-f0-9]{32}/block-[0-9]{12,19}-gen-[0-9]{20}$`).MatchString(source.Key) || source.Identity.ID <= 0 || source.Identity.Size != 65536 || ids[source.Identity.ID] || !validPendingDigest(source.SHA256) {
					t.Fatal("bounded owned candidate invalid")
				}
				ids[source.Identity.ID] = true
				obs, err := c.InspectOwnedTrashPurge(ctx, approved.Root, filepath.Join(base, "journal"), approved.Root+"/"+source.Key, source.Identity.ID, source.Identity.Size)
				if err != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.ExpectedAbsent || obs.AttemptRecorded || obs.CompletionRecorded || obs.PendingRecorded || obs.PathReused {
					t.Fatal("candidate not freshly observed as unattempted owned trash")
				}
				candidates = append(candidates, candidate{source.Key, source.Identity.ID, source.Identity.Size, source.SHA256, obs})
			}
		}
	}
	after, err := purgeReviewEvidenceDigest(base)
	if err != nil || after != before || len(candidates) != 4 || files != 3 || !tr.verified.Load() {
		t.Fatal("full readonly scope/evidence/TLS check failed")
	}
	out, err := os.OpenFile("/audit/owned-purge-review.json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("one-use private audit output unavailable")
	}
	err = json.NewEncoder(out).Encode(map[string]any{"version": 1, "root": approved.Root, "observation_only": true, "mutation_authorized": false, "requires_fresh_execution_review": true, "cloud_final_readback_included": false, "files": files, "source_objects": len(candidates), "source_bytes": 262144, "get_requests": tr.gets.Load(), "tls_verified": true, "evidence_unchanged": true, "candidates": candidates})
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		t.Fatal(err)
	}
	t.Logf("OWNED_PURGE_SDK_REAL_GET_ONLY_PASS files=%d candidates=%d bytes=262144 gets=%d writer=false evidence_unchanged=true", files, len(candidates), tr.gets.Load())
}
