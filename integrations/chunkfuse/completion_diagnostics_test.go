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

	"example.com/go-sberdisk/pkg/chunkfs"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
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
		{errors.Join(chunkfs.ErrPending, context.Canceled), "pending"},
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
