//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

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
	if treeErr(errNSMissing) != syscall.ENOENT || buf.Len() != 0 {
		t.Fatal("normal lookup was logged")
	}
	if treeErr(context.Canceled) != syscall.EINTR {
		t.Fatal("plain cancellation changed")
	}
	if treeErr(errors.Join(chunkfs.ErrPending, chunkfs.ErrBudget)) != syscall.EIO {
		t.Fatal("quarantine softened into disk-full retry")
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
}
