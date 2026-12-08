package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type fakeReadOnlyMetadata struct {
	calls      []string
	profileErr error
	listErr    error
}

func (f *fakeReadOnlyMetadata) ProfileReachable(ctx context.Context) error {
	f.calls = append(f.calls, "GET /profile")
	return f.profileErr
}
func (f *fakeReadOnlyMetadata) List(ctx context.Context, parent string, page, count int) (sdk.ListResponse, error) {
	if parent != "/" || page != 1 || count != 1 {
		return sdk.ListResponse{}, errors.New("unsafe broad listing")
	}
	f.calls = append(f.calls, "GET /files")
	return sdk.ListResponse{Data: []sdk.Entry{{Name: "private-path-must-never-be-printed"}}}, f.listErr
}
func TestReadOnlyMetadataProbeSuccessHasNoObjectData(t *testing.T) {
	fake := &fakeReadOnlyMetadata{}
	result, err := probeMetadata(context.Background(), fake)
	if err != nil || !result.ProfileReachable || !result.RootListReachable || !result.ReadOnly {
		t.Fatalf("expected small read-only success: %+v %v", result, err)
	}
	if strings.Join(fake.calls, ",") != "GET /profile,GET /files" {
		t.Fatalf("unexpected metadata calls: %v", fake.calls)
	}
	b, err := json.Marshal(result)
	if err != nil || strings.Contains(string(b), "private-path") || strings.Contains(string(b), "Authorization") {
		t.Fatalf("untrusted object metadata leaked: %v %s", err, b)
	}
}
func TestReadOnlyMetadataProbeDoesNotLogSensitiveErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		fake      fakeReadOnlyMetadata
		wantCalls int
	}{
		{"profile_auth_failure", fakeReadOnlyMetadata{profileErr: errors.New("jwt=topsecret path=/private")}, 1},
		{"listing_tls_failure", fakeReadOnlyMetadata{listErr: errors.New("signed-url=topsecret folder=/private")}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := probeMetadata(context.Background(), &tc.fake)
			if err == nil || result.ReadOnly {
				t.Fatalf("failed probe returned success: %+v %v", result, err)
			}
			if len(tc.fake.calls) != tc.wantCalls {
				t.Fatalf("incorrect stop point: %v", tc.fake.calls)
			}
			if strings.Contains(err.Error(), "topsecret") || strings.Contains(err.Error(), "/private") {
				t.Fatal("provider error details leaked into caller")
			}
		})
	}
}
