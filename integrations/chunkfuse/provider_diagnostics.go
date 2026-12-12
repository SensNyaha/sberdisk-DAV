//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Only a fixed whitelist is logged, never Error(), URL, operation text,
// cloud path, session ID or caller-supplied diagnostic text.
func safeProviderLabel(s string) string {
	switch s {
	case "session", "multipart", "probe", "session_response", "multipart_header", "multipart_source", "source_checksum", "multipart_trailer", "multipart_response", "multipart_acknowledgment", "visibility", "ownership_receipt", "http", "http2", "network", "syscall", "tls",
		"transport", "cancelled", "deadline", "pagination", "dns", "dial", "timeout", "tls_unknown_authority", "tls_hostname", "tls_certificate", "tls_verification", "unexpected_eof", "connection_reset", "connection_aborted", "connection_refused", "host_unreachable", "network_unreachable", "connection_closed",
		"json", "session_count", "client_id", "size", "file_path", "session_id", "file_id", "read", "write", "confirmation", "metadata", "identity", "local_io", "not_visible", "source_changed", "source_removal_unconfirmed":
		return s
	case "trash_purge", "trash_purge_response", "trash_purge_confirmation":
		return s
	default:
		return "other"
	}
}

// Record the phase on the individual finalizer error before the batch joins
// errors from different volumes. The joined error still drives quarantine.
func logFinalSourceFailure(err error) {
	var phase string
	switch {
	case errors.Is(err, chunkfs.ErrFinalSourceVerification):
		phase = "verify"
	case errors.Is(err, chunkfs.ErrFinalBodyPreparation):
		phase = "prepare_body"
	default:
		return
	}
	log.Printf("CHUNKFS_FINAL_SOURCE_FAILURE phase=%s cause=%s", phase, safeProviderLabel(sdk.TransportFailureKind(err)))
}

func logSlowPublishedRead(timing chunkfs.PublishedReadTiming, elapsed time.Duration, requested, read int) {
	if timing == (chunkfs.PublishedReadTiming{}) || elapsed < 2*time.Second {
		return
	}
	log.Printf("CHUNKFS_SLOW_PUBLISHED_READ elapsed_ms=%d requested_bytes=%d read_bytes=%d lookup_ms=%d range_open_ms=%d range_body_ms=%d range_close_ms=%d",
		elapsed.Milliseconds(), requested, read, timing.Lookup.Milliseconds(), timing.RangeOpen.Milliseconds(), timing.RangeBody.Milliseconds(), timing.RangeClose.Milliseconds())
}

func logProviderFailure(err error) {
	// This is a known reconciliation result: removal was not independently
	// confirmed. It is not a provider transport failure and no mutation is retried.
	if errors.Is(err, chunkfs.ErrGCSourceRemovalUnconfirmed) {
		return
	}
	var api *sdk.APIError
	var transport *sdk.UploadTransportError
	var protocol *sdk.UploadProtocolError
	httpFound := errors.As(err, &api)
	transportFound := errors.As(err, &transport)
	protocolFound := errors.As(err, &protocol)
	signedTimeout := errors.Is(err, chunkfs.ErrSignedBlockReadTimeout)
	blockInterrupted := errors.Is(err, chunkfs.ErrBlockReadInterrupted)
	uncertain := errors.Is(err, chunkfs.ErrPending) || errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain)
	undispatched := !uncertain && errors.Is(err, sdk.ErrSandboxUploadNotDispatched)
	if !httpFound && !transportFound && !protocolFound && !signedTimeout && !blockInterrupted && !uncertain && !undispatched {
		return
	}
	status, stage, kind := 0, "provider", safeProviderLabel(sdk.TransportFailureKind(err))
	if signedTimeout {
		stage = "signed_download"
	} else if blockInterrupted {
		stage = "block_read"
	} else if undispatched {
		stage = "upload_preflight"
	}
	if httpFound {
		kind = "http"
		if api.StatusCode >= 100 && api.StatusCode <= 599 {
			status = api.StatusCode
		}
		switch api.Operation {
		case "/files":
			stage = "metadata"
		case "/upload/multisessions":
			stage = "session"
		case "/upload/file/{sessionId}":
			stage = "multipart"
		case "/trash/files/delete":
			stage = "trash_purge"
		case "signed download":
			stage = "signed_download"
		}
	}
	if transportFound {
		stage = safeProviderLabel(transport.Stage)
		kind = safeProviderLabel(transport.Kind)
	}
	if protocolFound {
		stage = safeProviderLabel(protocol.Stage)
		kind = safeProviderLabel(protocol.Kind)
	}
	suffix := ""
	if transportFound && !protocolFound {
		if phase := transport.RequestPhase(); phase != "" {
			suffix = " phase=" + phase
		}
		if connection := transport.ConnectionReuse(); connection != "" {
			suffix += " connection=" + connection
		}
		if alpn := transport.TLSALPN(); alpn != "" {
			suffix += " tls_alpn=" + alpn
		}
		if elapsed, ok := transport.RequestElapsed(); ok {
			suffix += fmt.Sprintf(" request_elapsed_ms=%d", elapsed.Milliseconds())
		}
		if budget, ok := transport.StartDeadlineBudget(); ok {
			suffix += fmt.Sprintf(" request_start_budget_ms=%d", budget.Milliseconds())
		}
	}
	family := sdk.TransportFailureFamily(err)
	if undispatched && (kind == "transport" || family != "other") {
		suffix += " transport_family=" + safeProviderLabel(family)
	} else if kind == "transport" && family != "other" {
		suffix += " transport_family=" + safeProviderLabel(family)
	}
	switch {
	case errors.Is(err, chunkfs.ErrGCFinalVerification):
		suffix += " gc_recovery_phase=final_verify"
	case errors.Is(err, chunkfs.ErrGCSourceReconciliation):
		suffix += " gc_recovery_phase=source_reconcile"
	}
	var source *sdk.MultipartSourceProgress
	if errors.As(err, &source) {
		suffix += fmt.Sprintf(" source_read_bytes=%d source_expected_bytes=%d", source.ReadBytes, source.ExpectedBytes)
		if reading, observed := source.ReadingAtTransportFailure(); observed {
			suffix += fmt.Sprintf(" source_read_at_failure=%t", reading)
		}
		if age, observed := source.SourceProgressAge(); observed {
			suffix += fmt.Sprintf(" source_progress_age_ms=%d", age.Milliseconds())
		}
		if cause, status := source.SourceFailure(); cause != "" {
			suffix += " source_cause=" + safeProviderLabel(cause)
			if status >= 100 && status <= 599 {
				suffix += fmt.Sprintf(" source_http=%d", status)
			}
		}
	}
	log.Printf("CHUNKFS_PROVIDER_FAILURE http=%d uncertain=%t stage=%s cause=%s%s", status, uncertain, stage, kind, suffix)
}

// A nonzero FUSE status rejects the entire callback; count describes only
// the locally committed prefix, not a successful kernel write reply.
// Keep enough numeric evidence to correlate failed ranges with torrent
// pieces without logging file names, payloads, or provider URLs.
func treeWriteResult(offset int64, requested, count int, err error) (uint32, syscall.Errno) {
	if err == nil && count == requested {
		return uint32(count), 0
	}
	if err == nil {
		err = io.ErrShortWrite
	}
	status := treeIOErr("write", err)
	log.Printf("CHUNKFS_FUSE_WRITE_REJECTED offset=%d requested=%d committed_prefix=%d errno=%d", offset, requested, count, status)
	return 0, status
}

// Report the FUSE operation when its error reaches the application as EIO.
// Operation labels come from the file callbacks, with causes chosen locally.
func treeIOErr(operation string, err error) syscall.Errno {
	status := treeErr(err)
	if status != syscall.EIO {
		return status
	}
	phase, diagnosticErr := chunkfs.PublishedReadFailure(err)
	httpStatus, rangeProblem := sdk.ExactRangeFailure(diagnosticErr)
	var api *sdk.APIError
	var syntax *json.SyntaxError
	var field *json.UnmarshalTypeError
	cause := "unknown"
	switch {
	case errors.Is(diagnosticErr, chunkfs.ErrPending):
		cause = "uncertain"
	case errors.Is(diagnosticErr, chunkfs.ErrCorrupt):
		cause = "corrupt"
	case errors.Is(diagnosticErr, chunkfs.ErrInvalid):
		cause = "invalid"
	case errors.Is(diagnosticErr, sdk.ErrRangeUnsupported):
		cause = "range_contract"
	case errors.Is(diagnosticErr, sdk.ErrUnsafeDownloadURL):
		cause = "unsafe_download_url"
	case errors.Is(diagnosticErr, context.DeadlineExceeded):
		cause = "deadline"
	case errors.Is(diagnosticErr, io.ErrUnexpectedEOF):
		cause = "unexpected_eof"
	case errors.Is(diagnosticErr, syscall.ECONNRESET):
		cause = "connection_reset"
	case errors.Is(diagnosticErr, syscall.EPIPE):
		cause = "broken_pipe"
	case errors.Is(diagnosticErr, os.ErrClosed), errors.Is(diagnosticErr, io.ErrClosedPipe):
		cause = "closed"
	case errors.Is(diagnosticErr, os.ErrNotExist):
		cause = "missing"
	case errors.Is(diagnosticErr, os.ErrExist):
		cause = "exists"
	case errors.Is(diagnosticErr, syscall.EIO):
		cause = "local_io"
	case errors.As(diagnosticErr, &api):
		cause, httpStatus = "provider_http", api.StatusCode
	case errors.As(diagnosticErr, &syntax), errors.As(diagnosticErr, &field):
		cause = "metadata_json"
	default:
		if kind := safeProviderLabel(sdk.TransportFailureKind(diagnosticErr)); kind != "other" && kind != "transport" {
			cause = kind
		}
	}
	if phase == "" {
		phase = chunkfs.BlockReadFailurePhase(err)
	}
	suffix := ""
	if phase != "" {
		suffix += " read_phase=" + phase
	}
	if httpStatus >= 100 && httpStatus <= 599 {
		suffix += fmt.Sprintf(" http=%d", httpStatus)
	}
	if rangeProblem != "" {
		suffix += " range_problem=" + rangeProblem
	}
	log.Printf("CHUNKFS_FUSE_IO_FAILURE operation=%s cause=%s%s", operation, cause, suffix)
	return status
}
