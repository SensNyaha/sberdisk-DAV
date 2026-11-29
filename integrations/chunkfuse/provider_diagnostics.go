//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"syscall"

	"example.com/go-sberdisk/pkg/chunkfs"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

// Only a fixed whitelist is logged, never Error(), URL, operation text,
// cloud path, session ID or caller-supplied diagnostic text.
func safeProviderLabel(s string) string {
	switch s {
	case "session", "multipart", "probe", "session_response", "multipart_source", "multipart_response", "visibility", "ownership_receipt", "http",
		"transport", "cancelled", "deadline", "pagination", "dns", "dial", "timeout", "tls_unknown_authority", "tls_hostname", "tls_certificate", "tls_verification", "unexpected_eof",
		"json", "session_count", "client_id", "size", "file_path", "session_id", "file_id", "read", "confirmation", "metadata", "identity", "local_io", "not_visible":
		return s
	case "trash_purge":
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

func logProviderFailure(err error) {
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
	}
	var source *sdk.MultipartSourceProgress
	if errors.As(err, &source) {
		suffix += fmt.Sprintf(" source_read_bytes=%d source_expected_bytes=%d", source.ReadBytes, source.ExpectedBytes)
		if cause, status := source.SourceFailure(); cause != "" {
			suffix += " source_cause=" + safeProviderLabel(cause)
			if status >= 100 && status <= 599 {
				suffix += fmt.Sprintf(" source_http=%d", status)
			}
		}
	}
	log.Printf("CHUNKFS_PROVIDER_FAILURE http=%d uncertain=%t stage=%s cause=%s%s", status, uncertain, stage, kind, suffix)
}

// Report the FUSE operation when its error reaches the application as EIO.
// Operation labels come from the file callbacks, with causes chosen locally.
func treeIOErr(operation string, err error) syscall.Errno {
	status := treeErr(err)
	if status != syscall.EIO {
		return status
	}
	cause := "unknown"
	switch {
	case errors.Is(err, chunkfs.ErrPending):
		cause = "uncertain"
	case errors.Is(err, chunkfs.ErrCorrupt):
		cause = "corrupt"
	case errors.Is(err, chunkfs.ErrInvalid):
		cause = "invalid"
	case errors.Is(err, context.DeadlineExceeded):
		cause = "deadline"
	case errors.Is(err, io.ErrUnexpectedEOF):
		cause = "unexpected_eof"
	case errors.Is(err, os.ErrClosed), errors.Is(err, io.ErrClosedPipe):
		cause = "closed"
	case errors.Is(err, os.ErrNotExist):
		cause = "missing"
	case errors.Is(err, os.ErrExist):
		cause = "exists"
	case errors.Is(err, syscall.EIO):
		cause = "local_io"
	default:
		var api *sdk.APIError
		if errors.As(err, &api) {
			cause = "provider_http"
		} else if kind := safeProviderLabel(sdk.TransportFailureKind(err)); kind != "other" && kind != "transport" {
			cause = kind
		}
	}
	readPhase := ""
	if phase := chunkfs.BlockReadFailurePhase(err); phase != "" {
		readPhase = " read_phase=" + phase
	}
	log.Printf("CHUNKFS_FUSE_IO_FAILURE operation=%s cause=%s%s", operation, cause, readPhase)
	return status
}
