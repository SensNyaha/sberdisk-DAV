package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestHealthOutputContainsOnlyAggregates(t *testing.T) {
	h := sdk.SandboxQuarantineHealth{
		PendingTotal: 3, LegacyV1: 1, PendingBytesKnown: 304,
		OverReviewAge: 2, MissingSourceSHA256: 2, Alert: true,
	}
	var jsonOut bytes.Buffer
	if err := encodeHealth(&jsonOut, "json", h); err != nil {
		t.Fatal(err)
	}
	var decoded sdk.SandboxQuarantineHealth
	if err := json.Unmarshal(jsonOut.Bytes(), &decoded); err != nil || decoded.PendingTotal != 3 || !decoded.Alert {
		t.Fatalf("bad JSON metrics: %v %+v", err, decoded)
	}
	var prom bytes.Buffer
	if err := encodeHealth(&prom, "prometheus", h); err != nil {
		t.Fatal(err)
	}
	metrics := prom.String()
	for _, want := range []string{
		"sberdisk_rw_quarantine_pending_total 3",
		"sberdisk_rw_quarantine_pending_bytes_known 304",
		"sberdisk_rw_quarantine_alert 1",
		"sberdisk_rw_quarantine_legacy_v1 1",
	} {
		if !strings.Contains(metrics, want) {
			t.Fatalf("missing metric %q: %s", want, metrics)
		}
	}
	if strings.Contains(metrics, "sessionId") || strings.Contains(metrics, "filePath") {
		t.Fatal("metrics exposed cloud paths or session keys")
	}
	if err := encodeHealth(&prom, "unsafe", h); err == nil {
		t.Fatal("unsupported output format accepted")
	}
}
