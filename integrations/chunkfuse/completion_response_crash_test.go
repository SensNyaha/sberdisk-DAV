//go:build linux

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type heldPublicationResponse struct {
	Boundary           completionCrashBoundary
	Pending            sdk.PendingUploadInfo
	MultipartFirstByte bool
}

type observedPublication struct {
	ID                   int64
	CreatedAt, ChangedAt string
}

const multipartResponseStage = "multipart-response"

func heldResponseStage(stage string) bool {
	return stage == "response" || stage == multipartResponseStage
}

func TestOrdinaryCompletionAppliedResponseSIGKILLKernel(t *testing.T) {
	completionCrashStagesRun(t, false, true, []string{"response"})
}

func TestOrdinaryCompletionAppliedResponseSIGKILLReal(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_COMPLETION_RESPONSE") != "1" {
		t.Skip("explicit fresh ordinary applied-response crash opt-in")
	}
	completionCrashStagesRun(t, true, true, []string{"response"})
}

func TestOrdinaryCompletionMultipartResponseSIGKILLKernel(t *testing.T) {
	completionCrashStagesRun(t, false, true, []string{multipartResponseStage})
}

func TestOrdinaryCompletionMultipartResponseSIGKILLReal(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_MULTIPART_RESPONSE") != "1" {
		t.Skip("explicit fresh ordinary multipart response crash opt-in")
	}
	completionCrashStagesRun(t, true, true, []string{multipartResponseStage})
}

func TestOrdinaryCompletionConfirmedMarkerRecoveryKernel(t *testing.T) {
	completionCrashStagesRun(t, false, true, []string{"settle"})
}

func TestOrdinaryCompletionConfirmedMarkerRecoveryReal(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_CONFIRMED_MARKER") != "1" {
		t.Skip("explicit fresh ordinary confirmed marker recovery opt-in")
	}
	completionCrashStagesRun(t, true, true, []string{"settle"})
}

// Observe the first response byte for the selected request, with this trace
// installed only on the final upload's context. The parent independently
// proves the applied object before it sends SIGKILL.
func (p *completionCrashProbe) holdPublicationResponse(ctx context.Context, pub chunkfs.Publication) context.Context {
	var verifiedTLS, multipart, sawMultipartResponse atomic.Bool
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			conn, ok := info.Conn.(*tls.Conn)
			verifiedTLS.Store(ok && len(conn.ConnectionState().VerifiedChains) > 0)
			multipart.Store(false)
		},
		WroteHeaderField: func(key string, values []string) {
			if strings.EqualFold(key, "content-type") && len(values) == 1 && strings.HasPrefix(values[0], "multipart/form-data;") {
				multipart.Store(true)
			}
		},
		GotFirstResponseByte: func() {
			atMultipart := multipart.Swap(false)
			if atMultipart {
				sawMultipartResponse.Store(verifiedTLS.Load())
			}
			match := atMultipart
			if p.cfg.Stage != multipartResponseStage {
				match = !atMultipart && sawMultipartResponse.Swap(false)
			}
			if !match || !verifiedTLS.Load() {
				return
			}
			b, err := p.boundary()
			if err != nil || !b.Sealed || !b.FinalIntent || b.FinalVerified || b.StoreReturned || b.SDKPending != 1 || b.FinalCalls != 1 {
				return
			}
			pending, err := sdk.ListSandboxPendingUploads(p.cfg.Root, filepath.Join(p.cfg.Base, "journal"))
			owner, ownerErr := pub.OwnerSHA256()
			if err != nil || ownerErr != nil || len(pending) != 1 || pending[0].Version != 3 || pending[0].OwnerSHA256 != owner || pending[0].ExpectedSize != pub.Size || pending[0].SourceSHA256 != pub.SHA256 {
				return
			}
			marker := heldPublicationResponse{Boundary: b, Pending: pending[0], MultipartFirstByte: atMultipart}
			if completionCrashWrite(filepath.Join(p.cfg.Base, "response-held.json"), marker) == nil && heldResponseStage(p.cfg.Stage) {
				<-ctx.Done()
			}
		},
	})
}

// Recreate the exact crash image from the original marker captured while it
// was still live. The SDK must complete normally and persist its actual
// receipt first. SIGKILL follows the reconstruction, not the SDK's unlink.
func (p *completionCrashProbe) recreateConfirmedMarker() error {
	var captured heldPublicationResponse
	if err := completionRead(filepath.Join(p.cfg.Base, "response-held.json"), &captured); err != nil {
		return err
	}
	journal := filepath.Join(p.cfg.Base, "journal")
	pending, err := sdk.ListSandboxPendingUploads(p.cfg.Root, journal)
	if err != nil || len(pending) != 0 || !validGCSHA(captured.Pending.PathDigest) || captured.Pending.SourceSHA256 != p.cfg.SHA256 ||
		!captured.Pending.MultipartAcknowledged {
		return errors.New("expected original confirmed upload before reconstructing marker")
	}
	return completionCrashWrite(filepath.Join(journal, captured.Pending.PathDigest+".pending"), captured.Pending)
}

func crashAfterHeldResponse(t *testing.T, ctx context.Context, cfg completionCrashConfig, cmd *exec.Cmd, wait <-chan error, client *sdk.Client) (heldPublicationResponse, error) {
	t.Helper()
	deadline, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	terminal, passed := false, false
	defer func() {
		if passed {
			return
		}
		if !terminal {
			if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				t.Error("failed response fixture could not stop its owner", err)
				return
			}
			select {
			case <-wait:
			case <-time.After(20 * time.Second):
				t.Error("failed response fixture owner termination unconfirmed")
				return
			}
		}
		mnt := filepath.Join(cfg.Base, "mnt")
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			if err := exec.Command("fusermount3", "-uz", mnt).Run(); err != nil {
				t.Error("failed response fixture unmount", err)
			}
		}
	}()
	var held heldPublicationResponse
	for {
		if completionRead(filepath.Join(cfg.Base, "response-held.json"), &held) == nil {
			break
		}
		select {
		case err := <-wait:
			terminal = true
			t.Fatal("owner exited before guarded response", err)
		case <-deadline.Done():
			t.Fatal("guarded response deadline")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if held.Boundary.PID != cmd.Process.Pid || held.Boundary.Stage != cfg.Stage || held.Pending.SourceSHA256 != cfg.SHA256 ||
		held.MultipartFirstByte != (cfg.Stage == multipartResponseStage) ||
		held.Pending.MultipartAcknowledged == held.MultipartFirstByte {
		t.Fatal("wrong held response boundary")
	}
	// This observer runs independently of the mounted owner's locked ledger.
	// Record both bounded downloads and visibility probes before the first
	// GET. This client has no writer or cloud mutation authority.
	probes, interval := 12, 400*time.Millisecond
	if cfg.Live && cfg.Stage == multipartResponseStage {
		// Give the exact first-byte cut a bounded window for provider visibility.
		probes, interval = 24, 2*time.Second
	}
	if err := completionCrashWrite(filepath.Join(cfg.Base, "observer-budget.json"), map[string]int{"reserved_bytes": 2 * (completionCrashBytes + 1), "full_gets": 2, "metadata_observations": probes + 3}); err != nil {
		t.Fatal(err)
	}
	remote := readUnconfirmedPublication(t, deadline, cfg, client, held.Pending, probes, interval)
	if err := completionCrashWrite(filepath.Join(cfg.Base, "remote-before-crash.json"), remote); err != nil {
		t.Fatal(err)
	}
	if err := completionCrashWrite(filepath.Join(cfg.Base, "crash-boundary.json"), held.Boundary); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal("owned response helper kill", err)
	}
	select {
	case err := <-wait:
		terminal, passed = true, true
		return held, err
	case <-deadline.Done():
		t.Fatal("owned response helper did not reach terminal state")
	}
	return held, nil
}

func readUnconfirmedPublication(t *testing.T, ctx context.Context, cfg completionCrashConfig, client *sdk.Client, pending sdk.PendingUploadInfo, probes int, interval time.Duration) observedPublication {
	t.Helper()
	full := cfg.Root + "/files/" + cfg.file()
	journal := filepath.Join(cfg.Base, "journal")
	var before sdk.Entry
	var err error
	for i := range probes {
		before, err = client.Find(ctx, full)
		if !sdk.IsStatus(err, http.StatusNotFound) || i+1 == probes {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("exact final did not become visible", ctx.Err())
		case <-time.After(interval):
		}
	}
	if err != nil || before.IsFolder || before.Name != cfg.file() || before.ID <= 0 || before.Bytes != completionCrashBytes ||
		(before.FilePath != "" && before.FilePath != full && before.FilePath != path.Dir(full)) {
		t.Fatal("unconfirmed final identity unavailable", err)
	}
	if _, err := sdk.ReadSandboxOwnedUploadFor(cfg.Root, journal, full, before.ID, pending.OwnerSHA256); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected confirmed owner receipt")
	}
	var resp sdk.DownloadResponse
	if before.DownloadURL != "" {
		resp, err = client.DownloadURL(ctx, before.DownloadURL, 0)
	} else {
		resp, err = client.Download(ctx, before.ID, 0)
	}
	if err != nil {
		t.Fatal("independent bounded download failed")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, completionCrashBytes+1))
	if err = errors.Join(err, resp.Body.Close()); err != nil || len(data) != completionCrashBytes || reviewSHA(data) != cfg.SHA256 {
		t.Fatal("unconfirmed final bytes differ", err)
	}
	after, err := client.Find(ctx, full)
	if err != nil || after.ID != before.ID || after.Bytes != before.Bytes || after.Name != before.Name || after.IsFolder || after.FilePath != before.FilePath || after.CreatedAt != before.CreatedAt || after.ChangedAt != before.ChangedAt {
		t.Fatal("unconfirmed final changed during independent download", err)
	}
	return observedPublication{ID: before.ID, CreatedAt: before.CreatedAt, ChangedAt: before.ChangedAt}
}

func verifyHeldResponseRecovery(t *testing.T, ctx context.Context, cfg completionCrashConfig, client *sdk.Client, original heldPublicationResponse, q *completionQueue) {
	t.Helper()
	pending, err := sdk.ListSandboxPendingUploads(cfg.Root, filepath.Join(cfg.Base, "journal"))
	if err != nil || len(pending) != 1 || pending[0] != original.Pending {
		t.Fatal("fresh process changed the unresolved upload marker", err)
	}
	j, err := q.readJob(cfg.InfoHash)
	if err != nil || j.State != "blocked" || len(j.Entries) != 1 {
		t.Fatal("unconfirmed final was adopted", err)
	}
	m, err := completionCrashManifest(&namespace{dir: filepath.Join(cfg.Base, "state")}, j.Entries[0].ID)
	if err != nil || m.Final == nil || m.Final.Verified || m.Final.Key != "files/"+cfg.file() || m.Final.SHA256 != cfg.SHA256 {
		t.Fatal("final intent did not survive unverified", err)
	}
	var before observedPublication
	if err := completionRead(filepath.Join(cfg.Base, "remote-before-crash.json"), &before); err != nil {
		t.Fatal(err)
	}
	after := readUnconfirmedPublication(t, ctx, cfg, client, original.Pending, 1, 0)
	if before != after {
		t.Fatal("original unconfirmed provider ID or metadata changed")
	}
	if err := completionCrashWrite(filepath.Join(cfg.Base, "remote-after-restart.json"), after); err != nil {
		t.Fatal(err)
	}
}
