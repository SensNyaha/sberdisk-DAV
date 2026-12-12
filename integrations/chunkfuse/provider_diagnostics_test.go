//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
)

type pendingDiagnosticStore struct {
	chunkfs.OfflineStore
	puts atomic.Int64
}

type pendingDiagnosticLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *pendingDiagnosticLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}
func (l *pendingDiagnosticLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}
func (l *pendingDiagnosticLog) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf.Reset()
}

func TestSlowPublishedReadLogsDurations(t *testing.T) {
	var output pendingDiagnosticLog
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)

	timing := chunkfs.PublishedReadTiming{
		Lookup: 150 * time.Millisecond, RangeOpen: 2500 * time.Millisecond,
		RangeBody: 300 * time.Millisecond, RangeClose: 50 * time.Millisecond,
	}
	logSlowPublishedRead(chunkfs.PublishedReadTiming{}, 3*time.Second, 1024, 1024)
	logSlowPublishedRead(chunkfs.PublishedReadTiming{Lookup: time.Second}, time.Second, 1024, 1024)
	if got := output.String(); got != "" {
		t.Fatal("short or unobserved request produced a slow-read report", got)
	}
	logSlowPublishedRead(timing, 3*time.Second, 1024, 1024)
	want := "CHUNKFS_SLOW_PUBLISHED_READ elapsed_ms=3000 requested_bytes=1024 read_bytes=1024 lookup_ms=150 range_open_ms=2500 range_body_ms=300 range_close_ms=50"
	if got := strings.TrimSpace(output.String()); !strings.HasSuffix(got, want) || strings.Contains(got, "\n") {
		t.Fatal("incorrect slow-read report", got)
	}
}

func (s *pendingDiagnosticStore) PutOnce(context.Context, string, []byte) error {
	s.puts.Add(1)
	return errors.Join(sdk.ErrSandboxUploadOutcomeUncertain,
		&sdk.APIError{Operation: "/upload/file/{sessionId}", StatusCode: 500},
		errors.New("fixture-private-path token=fixture-secret"))
}

func TestKernelFUSEPendingWritesPreserveOriginalHTTPFailure(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	base, mnt := t.TempDir(), t.TempDir()
	const block = 4096
	store := &pendingDiagnosticStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}}
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store.OfflineStore, block, block, block, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	entry, err := n.create(nsRoot, "fixture-private-name", "file")
	if err != nil {
		t.Fatal(err)
	}
	// Keep the durable namespace identity offline and inject the failure only
	// into this already-created Volume; no namespace type guard is weakened.
	if err := n.volumes[entry.ID].Close(); err != nil {
		t.Fatal(err)
	}
	v, err := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(entry.ID), Store: store, BlockBytes: block, MaxStageBytes: block})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[entry.ID] = v
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Unmount(); server.Wait() }()
	fd, err := os.OpenFile(filepath.Join(mnt, entry.Name), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	if count, err := fd.WriteAt(make([]byte, block), 0); err != nil || count != block {
		t.Fatal("durable initial write failed", err)
	}
	var output pendingDiagnosticLog
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	var checkpoint []byte
	manifest := filepath.Join(n.volumePath(entry.ID), "manifest.json")
	for range 3 {
		output.Reset()
		if count, err := fd.WriteAt([]byte{1}, block); count != 0 || !errors.Is(err, syscall.EIO) {
			t.Fatal("uncertain write was not rejected as EIO", count, err)
		}
		if got := output.String(); !strings.Contains(got, "http=500 uncertain=true stage=multipart cause=http") ||
			!strings.Contains(got, "CHUNKFS_FUSE_WRITE_REJECTED offset=4096 requested=1 committed_prefix=0 errno=5") ||
			strings.Contains(got, "fixture-private") || strings.Contains(got, "fixture-secret") {
			t.Fatal("repeated kernel failure lost original stage/status or exposed private values")
		}
		after, err := os.ReadFile(manifest)
		if err != nil || checkpoint != nil && !bytes.Equal(checkpoint, after) || store.puts.Load() != 1 {
			t.Fatal("rejected kernel write changed pending manifest or replayed upload", err)
		}
		checkpoint = after
	}
}

func TestKernelFUSEPartialWriteReportsRejectedRange(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	base, mnt := t.TempDir(), t.TempDir()
	const block = 4096
	store := &pendingDiagnosticStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}}
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store.OfflineStore, block, block, block, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	entry, err := n.create(nsRoot, "fixture-private-name", "file")
	if err != nil {
		t.Fatal(err)
	}
	if err := n.volumes[entry.ID].Close(); err != nil {
		t.Fatal(err)
	}
	v, err := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(entry.ID), Store: store, BlockBytes: block, MaxStageBytes: block})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[entry.ID] = v
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Unmount(); server.Wait() }()
	fd, err := os.OpenFile(filepath.Join(mnt, entry.Name), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	var output pendingDiagnosticLog
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	payload := bytes.Repeat([]byte{0x71}, 2*block)
	count, err := fd.WriteAt(payload, 0)
	if count != 0 || !errors.Is(err, syscall.EIO) {
		t.Fatal("kernel falsely acknowledged a failed request", count, err)
	}
	if got := output.String(); !strings.Contains(got, "CHUNKFS_FUSE_WRITE_REJECTED offset=0 requested=8192 committed_prefix=4096 errno=5") ||
		strings.Contains(got, entry.Name) || strings.Contains(got, "fixture-secret") {
		t.Fatal("partial-write evidence differs or exposed private values")
	}
	if v.StageBytes() != block || v.Size() != block || !v.HasPending() || store.puts.Load() != 1 {
		t.Fatal("durable prefix or pending state differs")
	}
	got := make([]byte, block)
	if nr, err := fd.ReadAt(got, 0); nr != block || err != nil || !bytes.Equal(got, payload[:block]) {
		t.Fatal("acknowledged staging prefix unavailable", nr, err)
	}
}

func TestV114ProviderDiagnosticsNeverLogRawValuesOrSoftenQuarantine(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	err := errors.Join(chunkfs.ErrPending, context.Canceled, &sdk.APIError{Operation: "/private-session?token=secret-value", StatusCode: 503}, &sdk.UploadTransportError{Stage: "multipart", Kind: "timeout"}, errors.New("private-filename secret-value"))
	if treeErr(err) != syscall.EIO {
		t.Fatal("quarantine softened into interrupted request")
	}
	s := buf.String()
	if strings.Contains(s, "secret") || strings.Contains(s, "private") || !strings.Contains(s, "http=503 uncertain=true stage=multipart cause=timeout") {
		t.Fatalf("bad sanitized diagnostic: %s", s)
	}
	buf.Reset()
	treeErr(errors.Join(chunkfs.ErrPending, &sdk.UploadProtocolError{Stage: "secret-value", Kind: "private-filename"}))
	if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), "private") || !strings.Contains(buf.String(), "stage=other cause=other") {
		t.Fatal("untrusted diagnostic fields leaked")
	}
	buf.Reset()
	if treeErr(errors.Join(chunkfs.ErrPending, &sdk.UploadTransportError{Stage: "session", Kind: "dial"})) != syscall.EIO ||
		!strings.Contains(buf.String(), "uncertain=true stage=session cause=dial") {
		t.Fatal("dial diagnostic changed the required quarantine")
	}
	buf.Reset()
	if treeErr(errNSMissing) != syscall.ENOENT || buf.Len() != 0 {
		t.Fatal("normal lookup was logged")
	}
	if treeErr(context.Canceled) != syscall.EINTR {
		t.Fatal("plain cancellation changed")
	}
	if treeErr(chunkfs.ErrNetworkBusy) != syscall.EBUSY {
		t.Fatal("network queue overload did not remain distinguishable from disk exhaustion")
	}
	if treeErr(errors.Join(chunkfs.ErrPending, chunkfs.ErrBudget)) != syscall.EIO {
		t.Fatal("quarantine softened into disk-full retry")
	}
	buf.Reset()
	if treeErr(errors.Join(chunkfs.ErrPending, &sdk.UploadProtocolError{Stage: "ownership_receipt", Kind: "local_io"}, errors.New("private-filename"))) != syscall.EIO ||
		!strings.Contains(buf.String(), "uncertain=true stage=ownership_receipt cause=local_io") || strings.Contains(buf.String(), "private") {
		t.Fatal("receipt failure lost its safe stage or quarantine")
	}
}

func TestUncertainPreUploadGETDiagnosticsRetainSafeCause(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	// A metadata GET before session creation can fail without an SDK pending
	// marker or typed upload error. The Volume intent is still quarantined.
	err := fmt.Errorf("%w: cloud upload uncertain: %w", chunkfs.ErrPending,
		&url.Error{Op: "GET", URL: "https://private-host/path?token=secret-value", Err: io.ErrUnexpectedEOF})
	if treeErr(err) != syscall.EIO {
		t.Fatal("unknown operation was made retryable")
	}
	got := buf.String()
	if !strings.Contains(got, "http=0 uncertain=true stage=provider cause=unexpected_eof") || strings.Contains(got, "private") || strings.Contains(got, "secret") || strings.Contains(got, "GET") {
		t.Fatal("missing or unsafe pre-upload diagnostic")
	}
	buf.Reset()
	treeErr(errors.Join(chunkfs.ErrPending, errors.New("private-host secret-value")))
	if !strings.Contains(buf.String(), "cause=transport") || strings.Contains(buf.String(), "private") || strings.Contains(buf.String(), "secret") {
		t.Fatal("generic unknown cause leaked raw values")
	}
	buf.Reset()
	err = errors.Join(chunkfs.ErrPending, chunkfs.ErrSignedBlockReadTimeout,
		&url.Error{Op: "GET", URL: "https://private-host/path?token=secret-value", Err: context.DeadlineExceeded})
	if treeErr(err) != syscall.EIO || !strings.Contains(buf.String(), "http=0 uncertain=true stage=signed_download cause=deadline") || strings.Contains(buf.String(), "private") || strings.Contains(buf.String(), "secret") {
		t.Fatal("missing or unsafe signed download timeout diagnostic")
	}
}

func TestMultipartLogsLocalSourceProgressWithoutChangingQuarantine(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	err := errors.Join(chunkfs.ErrPending, &sdk.UploadTransportError{Stage: "multipart", Kind: "transport"},
		&sdk.MultipartSourceProgress{ReadBytes: 65536, ExpectedBytes: 131072})
	if treeErr(err) != syscall.EIO || !strings.Contains(buf.String(),
		"uncertain=true stage=multipart cause=transport source_read_bytes=65536 source_expected_bytes=131072") {
		t.Fatal("missing local source read count or softened quarantine", buf.String())
	}
}

func TestMultipartProducerDiagnosticsPreserveStageAndQuarantine(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	for _, tc := range []struct {
		stage, kind string
		readBytes   int64
	}{
		{"multipart_header", "write", 0},
		{"source_checksum", "local_io", 4 << 20},
		{"multipart_trailer", "write", 4 << 20},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			output.Reset()
			err := errors.Join(chunkfs.ErrPending, sdk.ErrSandboxUploadOutcomeUncertain,
				&sdk.UploadProtocolError{Stage: tc.stage, Kind: tc.kind},
				&sdk.MultipartSourceProgress{ReadBytes: tc.readBytes, ExpectedBytes: 4 << 20},
				errors.New("private-filename fixture-secret"))
			if treeIOErr("write", err) != syscall.EIO {
				t.Fatal("an uncertain upload became retryable")
			}
			want := fmt.Sprintf("http=0 uncertain=true stage=%s cause=%s source_read_bytes=%d source_expected_bytes=4194304", tc.stage, tc.kind, tc.readBytes)
			got := output.String()
			if !strings.Contains(got, want) || strings.Contains(got, "private") || strings.Contains(got, "secret") {
				t.Fatalf("bad multipart producer diagnostic: %s", got)
			}
		})
	}
}

func TestUndispatchedUploadGETDiagnosticsRetainSafeCause(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	preflight := errors.Join(sdk.ErrSandboxUploadNotDispatched, &url.Error{
		Op: "GET", URL: "https://private-host/chunks?signature=fixture-secret", Err: context.DeadlineExceeded,
	})
	if treeIOErr("write", preflight) != syscall.EIO {
		t.Fatal("preflight diagnostic changed the write error")
	}
	got := buf.String()
	if !strings.Contains(got, "http=0 uncertain=false stage=upload_preflight cause=deadline") ||
		strings.Contains(got, "private") || strings.Contains(got, "secret") {
		t.Fatal("preflight cause missing or not sanitized")
	}
	buf.Reset()
	reset := errors.Join(sdk.ErrSandboxUploadNotDispatched,
		fmt.Errorf("private-host fixture-secret: %w", syscall.ECONNRESET))
	if treeIOErr("write", reset) != syscall.EIO ||
		!strings.Contains(buf.String(), "http=0 uncertain=false stage=upload_preflight cause=connection_reset") ||
		strings.Contains(buf.String(), "private-host") || strings.Contains(buf.String(), "fixture-secret") {
		t.Fatal("connection reset cause missing or not sanitized")
	}
	buf.Reset()
	malformed := errors.Join(sdk.ErrSandboxUploadNotDispatched,
		fmt.Errorf("private-host fixture-secret: %w", sdk.ErrInvalidPagination))
	if treeIOErr("write", malformed) != syscall.EIO ||
		!strings.Contains(buf.String(), "http=0 uncertain=false stage=upload_preflight cause=pagination") ||
		strings.Contains(buf.String(), "private-host") || strings.Contains(buf.String(), "fixture-secret") {
		t.Fatal("malformed metadata cause missing or not sanitized")
	}
	buf.Reset()
	if treeIOErr("write", errors.Join(chunkfs.ErrPending, preflight)) != syscall.EIO ||
		!strings.Contains(buf.String(), "uncertain=true stage=provider cause=deadline") ||
		strings.Contains(buf.String(), "stage=upload_preflight") {
		t.Fatal("quarantined intent was described as undispatched")
	}
}

func TestUploadPreflightLogsFixedNetworkFailureLabels(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		label  string
		family string
	}{
		{syscall.ECONNABORTED, "connection_aborted", "syscall"},
		{syscall.ECONNREFUSED, "connection_refused", "syscall"},
		{syscall.EHOSTUNREACH, "host_unreachable", "syscall"},
		{syscall.ENETUNREACH, "network_unreachable", "syscall"},
		{syscall.EPIPE, "connection_closed", "syscall"},
		{&net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}, "connection_reset", "network"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var output bytes.Buffer
			old := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(old)
			wrapped := errors.Join(sdk.ErrSandboxUploadNotDispatched,
				fmt.Errorf("private-host signed-url-secret: %w", tc.cause))
			logProviderFailure(wrapped)
			got := output.String()
			want := "uncertain=false stage=upload_preflight cause=" + tc.label
			if !strings.Contains(got, want) || !strings.Contains(got, "transport_family="+tc.family) || strings.Contains(got, "private-host") || strings.Contains(got, "secret") {
				t.Fatalf("unsafe or missing upload preflight category: %s", got)
			}
		})
	}
}

func TestProviderDiagnosticsReportUnknownPreflightFamilyWithoutCauseText(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	err := errors.Join(sdk.ErrSandboxUploadNotDispatched, errors.New("private-host signed URL secret"))
	logProviderFailure(err)
	got := output.String()
	if !strings.Contains(got, "stage=upload_preflight cause=transport transport_family=other") ||
		strings.Contains(got, "private-host") || strings.Contains(got, "signed URL") || strings.Contains(got, "secret") {
		t.Fatalf("unsafe or missing fixed preflight diagnostics: %s", got)
	}
}

func TestProviderDiagnosticsReportSafeGETTransportFamily(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	err := errors.Join(chunkfs.ErrPending, &net.OpError{Op: "read", Net: "tcp", Err: errors.New("private-host signed-url-secret")})
	logProviderFailure(err)
	got := output.String()
	if !strings.Contains(got, "uncertain=true stage=provider cause=transport transport_family=network") ||
		strings.Contains(got, "private-host") || strings.Contains(got, "signed-url-secret") {
		t.Fatalf("unsafe or missing GET transport-family diagnostics: %s", got)
	}
}

func TestProviderDiagnosticsReportGCRecoveryPhaseWithoutCauseText(t *testing.T) {
	for _, tc := range []struct {
		marker error
		phase  string
	}{
		{chunkfs.ErrGCFinalVerification, "final_verify"},
		{chunkfs.ErrGCSourceReconciliation, "source_reconcile"},
	} {
		var output bytes.Buffer
		old := log.Writer()
		log.SetOutput(&output)
		wrapped := errors.Join(chunkfs.ErrPending, tc.marker,
			fmt.Errorf("private-host signed-url-secret: %w", &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}))
		logProviderFailure(wrapped)
		log.SetOutput(old)
		got := output.String()
		if !strings.Contains(got, "gc_recovery_phase="+tc.phase) ||
			!strings.Contains(got, "cause=connection_reset") ||
			strings.Contains(got, "private-host") || strings.Contains(got, "signed-url-secret") {
			t.Fatalf("missing phase or unsafe provider diagnostic: %s", got)
		}
	}
}

func TestGCRecoveryStepDiagnosticsUseFixedPhaseLabels(t *testing.T) {
	for _, tc := range []struct {
		input, phase, causeLabel, familyLabel string
		cause                                 error
	}{
		{"plan_final_identity", "plan_final_identity", "", "", syscall.ECONNRESET},
		{"volume_recovery", "final_verify", "", "", errors.Join(chunkfs.ErrGCFinalVerification, syscall.ECONNRESET)},
		{"volume_recovery", "source_reconcile", "", "", errors.Join(chunkfs.ErrGCSourceReconciliation, syscall.ECONNRESET)},
		{"volume_recovery", "final_verify", "", "network", errors.Join(chunkfs.ErrGCFinalVerification, &net.OpError{Op: "read", Net: "tcp", Err: syscall.ENOBUFS})},
		{"volume_recovery", "source_reconcile", "source_removal_unconfirmed", "", chunkfs.ErrGCSourceRemovalUnconfirmed},
		{"finish_recovered_final", "finish_recovered_final", "", "", errors.New("private signed URL secret")},
	} {
		var output bytes.Buffer
		old := log.Writer()
		log.SetOutput(&output)
		logGCRecoveryStepFailure(tc.input, tc.cause)
		log.SetOutput(old)
		got := output.String()
		if !strings.Contains(got, "CHUNKFS_GC_RECOVERY_STEP_FAILURE phase="+tc.phase) ||
			(tc.causeLabel != "" && !strings.Contains(got, "cause="+tc.causeLabel)) ||
			(tc.familyLabel != "" && !strings.Contains(got, "transport_family="+tc.familyLabel)) ||
			strings.Contains(got, "private") || strings.Contains(got, "secret") {
			t.Fatalf("unsafe or missing fixed GC recovery phase: %s", got)
		}
	}
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	logGCRecoveryStepFailure("private-stage-secret", errors.New("private cause"))
	log.SetOutput(old)
	if output.Len() != 0 {
		t.Fatal("unapproved phase label reached logs")
	}
	output.Reset()
	log.SetOutput(&output)
	logProviderFailure(chunkfs.ErrGCSourceRemovalUnconfirmed)
	log.SetOutput(old)
	if output.Len() != 0 {
		t.Fatal("known-present source was mislabeled as a provider transport failure")
	}
}

func TestProviderDiagnosticsIdentifyFinalSourcePhase(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	for _, tc := range []struct {
		phase error
		label string
	}{
		{chunkfs.ErrFinalSourceVerification, "verify"},
		{chunkfs.ErrFinalBodyPreparation, "prepare_body"},
	} {
		output.Reset()
		logFinalSourceFailure(errors.Join(tc.phase, chunkfs.ErrSignedBlockReadTimeout,
			&url.Error{Op: "GET", URL: "https://private-host/path?token=secret-value", Err: context.DeadlineExceeded}))
		got := output.String()
		if !strings.Contains(got, "CHUNKFS_FINAL_SOURCE_FAILURE phase="+tc.label+" cause=deadline") ||
			strings.Contains(got, "private") || strings.Contains(got, "secret") {
			t.Fatalf("missing or unsafe final-source diagnostic: %s", got)
		}
	}
	output.Reset()
	logFinalSourceFailure(errors.Join(chunkfs.ErrPending, context.DeadlineExceeded))
	if output.Len() != 0 {
		t.Fatal("an uncertain upload was labelled as source preparation")
	}
}

func TestFUSEIOErrorReportsSanitizedOperation(t *testing.T) {
	var logOutput bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logOutput)
	defer log.SetOutput(old)
	err := &url.Error{Op: "GET", URL: "https://private-host/path?token=fixture-secret", Err: io.ErrUnexpectedEOF}
	if treeIOErr("write", err) != syscall.EIO {
		t.Fatal("IO diagnostic changed the caller's errno")
	}
	got := logOutput.String()
	if !strings.Contains(got, "CHUNKFS_FUSE_IO_FAILURE operation=write cause=unexpected_eof") || strings.Contains(got, "private-host") || strings.Contains(got, "fixture-secret") {
		t.Fatal("missing or unsafe IO diagnostic")
	}
	logOutput.Reset()
	if treeIOErr("write", chunkfs.ErrBudget) != syscall.ENOSPC || logOutput.Len() != 0 {
		t.Fatal("ordinary staging budget refusal changed")
	}
}

type diagnosticCredentialFailure struct{}

func (diagnosticCredentialFailure) Credentials(context.Context) (sdk.Credentials, error) {
	return sdk.Credentials{}, errors.Join(context.DeadlineExceeded, errors.New("fixture-private-key?token=fixture-secret"))
}

func TestFUSEImmutableMetadataFailureReportsOnlySafePhase(t *testing.T) {
	client, err := sdk.New(diagnosticCredentialFailure{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_phasefixture", 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Get(t.Context(), "chunkfs/0123456789abcdef0123456789abcdef/block-000000000000-gen-00000000000000000001")
	if !errors.Is(err, context.DeadlineExceeded) || chunkfs.BlockReadFailurePhase(err) != "metadata" {
		t.Fatal("metadata adapter error lost identity/phase")
	}
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	if treeIOErr("write", errors.Join(chunkfs.ErrPending, err)) != syscall.EIO {
		t.Fatal("diagnostic changed application errno")
	}
	got := output.String()
	if !strings.Contains(got, "operation=write cause=uncertain read_phase=metadata") || strings.Contains(got, "fixture-private") || strings.Contains(got, "fixture-secret") || strings.Contains(got, "chunkfs/") {
		t.Fatal("missing or unsafe immutable read diagnostic")
	}
}

func TestFUSEPublishedExactRangeReportsSafePhase(t *testing.T) {
	const scope = "/_go_sberdisk_rwtest_v96mockonly"
	cloud := newV96Cloud()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/download/file/") && r.Header.Get("Range") != "" {
			w.Header().Set("Content-Range", "fixture-private-range?token=fixture-secret")
			w.WriteHeader(http.StatusPartialContent)
			return
		}
		cloud.ServeHTTP(w, r)
	}))
	defer server.Close()
	gate := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{})}
	defer gate.transport(server)()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(t.TempDir(), "journal")
	if err = os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, scope, journal)
	if err != nil {
		t.Fatal(err)
	}
	author, err := chunkfs.NewSberDiskPublicationAdapter(client, writer, scope, journal, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 4096)
	publication := chunkfs.Publication{
		VolumeID: strings.Repeat("a", 32), Key: "files/fixture-private.bin", Size: 4096, SHA256: reviewSHA(data),
	}
	if err = author.PutPublishedOnce(t.Context(), publication, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	reader, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, scope, journal, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	n, err := reader.ReadPublishedAt(t.Context(), publication, make([]byte, 32), 0)
	if n != 0 || !errors.Is(err, sdk.ErrRangeUnsupported) {
		t.Fatal("published read accepted invalid Content-Range", n, err)
	}
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	if got := treeIOErr("read", err); got != syscall.EIO {
		t.Fatal("invalid published range must remain EIO", got)
	}
	if got := output.String(); !strings.Contains(got, "operation=read cause=range_contract read_phase=published_range_open http=206 range_problem=content_range") ||
		strings.Contains(got, "fixture-private") || strings.Contains(got, "fixture-secret") || strings.Contains(got, scope) {
		t.Fatal("missing or unsafe published range diagnostic", got)
	}
}

func TestKernelFUSEWritePressureReportsCorruptStage(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	base, mnt := t.TempDir(), t.TempDir()
	const block = 4096
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store, block, block, block, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	entry, err := n.create(nsRoot, "fixture-private-name", "file")
	if err != nil {
		t.Fatal(err)
	}
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Unmount(); server.Wait() }()
	fd, err := os.OpenFile(filepath.Join(mnt, entry.Name), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	original := bytes.Repeat([]byte{1}, block)
	if count, err := fd.WriteAt(original, 0); err != nil || count != len(original) {
		t.Fatal("staged fixture missing", err)
	}
	volume := n.volumePath(entry.ID)
	records, err := filepath.Glob(filepath.Join(volume, "stage", "record-*.bin"))
	if err != nil || len(records) != 1 {
		t.Fatal("expected one staged record", err)
	}
	manifest := filepath.Join(volume, "manifest.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(records[0], bytes.Repeat([]byte{2}, block), 0600); err != nil {
		t.Fatal(err)
	}
	var logOutput bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logOutput)
	count, err := fd.WriteAt(original, block)
	log.SetOutput(old)
	if count != 0 || !errors.Is(err, syscall.EIO) {
		t.Fatal("corrupt staging was not reported to the writer", err)
	}
	if got := logOutput.String(); !strings.Contains(got, "CHUNKFS_FUSE_IO_FAILURE operation=write cause=corrupt") || strings.Contains(got, entry.Name) {
		t.Fatal("missing or unsafe staging diagnostic from the mount")
	}
	if after, err := os.ReadFile(manifest); err != nil || !bytes.Equal(before, after) {
		t.Fatal("corrupt staging advanced the manifest", err)
	}
}

type kernelSignedBodyTimeoutStore struct {
	chunkfs.OfflineStore
	failNext atomic.Bool
}

func (s *kernelSignedBodyTimeoutStore) Get(ctx context.Context, key string) ([]byte, error) {
	if s.failNext.Swap(false) {
		return nil, errors.Join(chunkfs.ErrSignedBlockReadTimeout, context.DeadlineExceeded)
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestColdKernelSourceReadRetriesSignedBodyTimeout(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	const block = 4096
	base, mnt := t.TempDir(), t.TempDir()
	state := filepath.Join(base, "state")
	store := &kernelSignedBodyTimeoutStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}}
	ledger, err := chunkfs.NewTransferBudget(store.OfflineStore, state, "kernel-read-timeout", 4*block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	n, err := openNamespaceWithConfig(state, ledger, block, block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	entry, err := n.create(nsRoot, "source.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Repeat([]byte{0xa4}, block)
	if wrote, err := n.WriteAt(t.Context(), entry.ID, want, 0); err != nil || wrote != block {
		t.Fatal("stage the original bytes", wrote, err)
	}
	if err := n.Sync(t.Context(), entry.ID); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(n.volumePath(entry.ID), "manifest.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	n.close()
	if err := ledger.Close(); err != nil {
		t.Fatal(err)
	}
	coldLedger, err := chunkfs.NewTransferBudget(store, state, "kernel-read-timeout", 4*block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer coldLedger.Close()
	cold, err := openNamespaceWithLayout(state, store.OfflineStore, block, block, block, block, namespaceReadOnlyMount, "")
	if err != nil {
		t.Fatal(err)
	}
	defer cold.close()
	// Preserve the production backend identity and replace only the cold
	// volume's store to inject the already-classified response-body fault.
	metered, err := chunkfs.NewNetworkStore(coldLedger, cold.networkBudget, block)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := chunkfs.NewReadCache(metered, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := cold.volume(entry.ID).Close(); err != nil {
		t.Fatal(err)
	}
	cold.volumes[entry.ID], err = chunkfs.Open(chunkfs.Options{
		Dir: cold.volumePath(entry.ID), Store: cache, BlockBytes: block, MaxStageBytes: block, MaxSizeBytes: block,
	})
	if err != nil {
		delete(cold.volumes, entry.ID)
		t.Fatal(err)
	}
	server, err := fs.Mount(mnt, &treeDir{ns: cold, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
		}
		server.Wait()
	}()
	start := coldLedger.Stats()
	store.failNext.Store(true)
	got, err := os.ReadFile(filepath.Join(mnt, entry.Name))
	if err != nil || !bytes.Equal(got, want) || store.failNext.Load() {
		t.Fatal("first cold FUSE read failed with a classified signed body timeout", err)
	}
	after := coldLedger.Stats()
	if after.ReservedBytes-start.ReservedBytes != 2*block || after.AttemptedOps-start.AttemptedOps != 2 {
		t.Fatal("each GET must reserve its own payload", start, after)
	}
	if raw, err := os.ReadFile(manifest); err != nil || !bytes.Equal(raw, before) {
		t.Fatal("readback changed the original manifest", err)
	}
}
