package backendrw

import (
	"strings"
	"testing"

	"github.com/rclone/rclone/fs/config/configmap"
)

func TestAccountFsRequiresOptInAndRejectsSandboxConfig(t *testing.T) {
	for _, tt := range []struct {
		config configmap.Simple
		want   string
	}{
		{configmap.Simple{}, "explicit account_rw"},
		{configmap.Simple{"account_rw": "false"}, "explicit account_rw"},
		{configmap.Simple{"account_rw": "true", "sandbox_root": "/existing"}, "sandbox configuration"},
		{configmap.Simple{"account_rw": "true"}, "token_file is required"},
	} {
		f, err := NewAccountFs(t.Context(), "not-live", "", tt.config)
		if f != nil || err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("want %q, got %v, %v", tt.want, f, err)
		}
	}
}
