package backend

import (
	"context"
	"encoding/json"
	"errors"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"os"
	"runtime"
	"strings"
)

// TokenFile is a read-only, reload-on-every-request credential source.
// The auth manager or remote puller replaces this file atomically, so no remount is needed.
type TokenFile struct{ Path string }

func (f TokenFile) Credentials(context.Context) (sdk.Credentials, error) {
	st, err := os.Lstat(f.Path)
	if err != nil {
		return sdk.Credentials{}, errors.New("cannot stat token file")
	}
	if !st.Mode().IsRegular() {
		return sdk.Credentials{}, errors.New("token must be a regular file")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return sdk.Credentials{}, errors.New("token permissions must be 0600")
	}
	bytes, err := os.ReadFile(f.Path)
	if err != nil {
		return sdk.Credentials{}, errors.New("cannot read token file")
	}
	if len(bytes) > 16*1024 {
		return sdk.Credentials{}, errors.New("token file too large")
	}
	var c sdk.Credentials
	if err := json.Unmarshal(bytes, &c); err != nil {
		return sdk.Credentials{}, errors.New("invalid token JSON")
	}
	c.Authorization = strings.TrimSpace(c.Authorization)
	if c.Authorization == "" {
		return sdk.Credentials{}, errors.New("missing token")
	}
	return c, nil
}
