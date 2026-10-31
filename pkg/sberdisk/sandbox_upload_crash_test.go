package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const crashWorkerEnv = "SBERDISK_V13_TEST_CRASH_CHILD"

// The test worker is a real separate OS process. It never accesses
// SberDisk, SSO or any external address: only the parent's httptest URL.
func TestSandboxHardCrashDuringSession(t *testing.T) {
	if os.Getenv(crashWorkerEnv) == "yes" {
		endpoint := os.Getenv("SBERDISK_V13_MOCK_URL")
		journalDir := os.Getenv("SBERDISK_V13_JOURNAL")
		file := os.Getenv("SBERDISK_V13_FILE")
		client, err := New(fakeSource{c: Credentials{Authorization: "local-fixture"}})
		if err != nil {
			os.Exit(41)
		}
		client.endpoint, client.uploadEndpoint = endpoint, endpoint
		writer := &SandboxWriter{c: client, root: safeConcurrentTestRoot, offlineTest: true}
		writer.journal, err = openSandboxUploadJournal(safeConcurrentTestRoot, journalDir)
		if err != nil {
			os.Exit(42)
		}
		_, _ = writer.Upload(context.Background(), file, "application/octet-stream", 1<<20, strings.NewReader(strings.Repeat("x", 1<<20)))
		os.Exit(43) // An unexpected return is a failed crash simulation.
	}

	requestArrived := make(chan struct{})
	var gets, sessions, multipart atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			if sessions.Add(1) == 1 {
				close(requestArrived)
			}
			// The client is killed while awaiting the session response.
			// The mock may already have reserved the pathname.
			select {
			case <-r.Context().Done():
			case <-time.After(4 * time.Second):
			}
		case "/upload/file/session-v13":
			multipart.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected request route: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := safeConcurrentTestRoot + "/crash-1mib-v13.bin"
	child := exec.Command(os.Args[0], "-test.run=^TestSandboxHardCrashDuringSession$")
	child.Env = append(os.Environ(),
		crashWorkerEnv+"=yes",
		"SBERDISK_V13_MOCK_URL="+srv.URL,
		"SBERDISK_V13_JOURNAL="+dir,
		"SBERDISK_V13_FILE="+file,
	)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-requestArrived:
	case <-time.After(8 * time.Second):
		_ = child.Process.Kill()
		_ = child.Wait()
		t.Fatal("child never reached the session endpoint")
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatalf("cannot simulate hard process crash: %v", err)
	}
	_ = child.Wait() // killed by design, never a successful exit

	writer := persistentMockWriter(t, srv.URL, dir)
	info, err := writer.journal.info(file)
	if err != nil || info.ExpectedSize != 1<<20 {
		t.Fatalf("durable reservation lost after OS crash: %+v / %v", info, err)
	}
	_, err = writer.Upload(context.Background(), file, "application/octet-stream", 1<<20, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("restart should refuse before GET/POST: %v", err)
	}
	if gets.Load() != 1 || sessions.Load() != 1 || multipart.Load() != 0 {
		t.Fatalf("unexpected network after crash: GET=%d POSTsession=%d POSTfile=%d",
			gets.Load(), sessions.Load(), multipart.Load())
	}
	// Listing is allowed, but it must NEVER clear the reservation.
	state, err := writer.InspectUncertainUpload(context.Background(), file, 1<<20)
	if err != nil || state != UploadNotVisible {
		t.Fatalf("post-crash read-only inspect: %s %v", state, err)
	}
	_, err = writer.Upload(context.Background(), file, "application/octet-stream", 1<<20, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 {
		t.Fatal("inspection incorrectly allowed a second session")
	}
	t.Log(fmt.Sprintf("REAL_OS_CRASH_1MIB_SESSION_QUARANTINE_PASS; sessions=%d", sessions.Load()))
}
