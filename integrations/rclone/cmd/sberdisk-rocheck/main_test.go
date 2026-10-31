package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadOnlyCloudProbeRequiresExplicitConsent(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no_flags", nil, "explicit -read-cloud"},
		{"token_without_opt_in", []string{"-token-file", "/nonexistent/private/token.json"}, "explicit -read-cloud"},
		{"no_token", []string{"-read-cloud"}, "absolute -token-file"},
		{"relative_token", []string{"-read-cloud", "-token-file", "token.json"}, "absolute -token-file"},
		{"extra_operation", []string{"-read-cloud", "-token-file", "/nonexistent/token.json", "POST"}, "unexpected arguments"},
		{"tls_bypass_refused", []string{"-read-cloud", "-token-file", "/nonexistent/token.json", "-insecure-skip-verify"}, "invalid flags"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(tc.args, &out)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected fail-closed %q, got %v", tc.want, err)
			}
			if out.Len() != 0 {
				t.Fatal("failed CLI must not print token or cloud data")
			}
		})
	}
}
