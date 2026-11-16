//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"log"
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
