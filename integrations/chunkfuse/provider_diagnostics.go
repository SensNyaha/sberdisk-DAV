//go:build linux

package main

import (
	"errors"
	"log"

	"example.com/go-sberdisk/pkg/chunkfs"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

// Only a fixed whitelist is logged, never Error(), URL, operation text,
// cloud path, session ID or caller-supplied diagnostic text.
func safeProviderLabel(s string) string {
	switch s {
	case "session", "multipart", "probe", "session_response", "multipart_source", "multipart_response", "visibility",
		"transport", "cancelled", "deadline", "dns", "timeout", "tls_unknown_authority", "tls_hostname", "tls_certificate", "tls_verification", "unexpected_eof",
		"json", "session_count", "client_id", "size", "file_path", "session_id", "file_id", "read", "confirmation", "metadata":
		return s
	case "trash_purge":
		return s
	default:
		return "other"
	}
}

func logProviderFailure(err error) {
	var api *sdk.APIError
	var transport *sdk.UploadTransportError
	var protocol *sdk.UploadProtocolError
	httpFound := errors.As(err, &api)
	transportFound := errors.As(err, &transport)
	protocolFound := errors.As(err, &protocol)
	uncertain := errors.Is(err, chunkfs.ErrPending) || errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain)
	if !httpFound && !transportFound && !protocolFound && !uncertain {
		return
	}
	status, stage, kind := 0, "provider", safeProviderLabel(sdk.TransportFailureKind(err))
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
	log.Printf("CHUNKFS_PROVIDER_FAILURE http=%d uncertain=%t stage=%s cause=%s", status, uncertain, stage, kind)
}
