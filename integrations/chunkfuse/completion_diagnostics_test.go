//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/url"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestCompletionVerificationDiagnosticsKeepPrivateValuesOut(t *testing.T) {
	var logOutput bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logOutput)
	defer log.SetOutput(old)
	for _, tc := range []struct {
		error error
		cause string
	}{
		{&url.Error{Op: "GET", URL: "https://private-host/path?ticket=private-value", Err: io.ErrUnexpectedEOF}, "unexpected_eof"},
		{&sdk.APIError{Operation: "private-operation", StatusCode: 502}, "provider_http"},
		{chunkfs.ErrCorrupt, "corrupt"},
		{chunkfs.ErrBudget, "budget"},
		{chunkfs.ErrNetworkBusy, "network_busy"},
		{chunkfs.ErrInvalid, "invalid"},
		{errNSInvalid, "invalid"},
		{errNSMissing, "missing"},
		{errors.Join(chunkfs.ErrPending, context.Canceled), "pending"},
		{errCompletionSourceChanged, "source_changed"},
		{context.DeadlineExceeded, "deadline"},
		{io.ErrNoProgress, "no_progress"},
		{errors.New("private-value"), "transport"},
	} {
		logOutput.Reset()
		logCompletionVerificationFailure(tc.error)
		got := logOutput.String()
		if !strings.Contains(got, "CHUNKFS_COMPLETION_VERIFICATION_FAILURE cause="+tc.cause+"\n") ||
			strings.Contains(got, "private") || strings.Contains(got, "ticket") {
			t.Fatalf("missing or unsafe verification diagnostic for %s", tc.cause)
		}
	}
}

func TestCompletionPieceMismatchDiagnosticIsStructuredAndRedacted(t *testing.T) {
	err := &completionPieceMismatch{FileIndex: 2, PieceIndex: 745, TorrentOffset: 195297280}
	if !errors.Is(err, chunkfs.ErrCorrupt) {
		t.Fatal("piece mismatch must retain corruption classification")
	}
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	logCompletionVerificationFailure(err)
	got := output.String()
	for _, want := range []string{
		"CHUNKFS_COMPLETION_PIECE_MISMATCH file_index=2 piece_index=745 torrent_offset=195297280",
		"CHUNKFS_COMPLETION_VERIFICATION_FAILURE cause=corrupt",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing structured corruption diagnostic %q: %q", want, got)
		}
	}
	if strings.Contains(got, "private") || strings.Contains(got, "https://") {
		t.Fatalf("piece mismatch diagnostic leaked private context: %q", got)
	}
}
