package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"example.com/go-sberdisk/pkg/sberdisk"
)

// FileSource reads on every request so a future auth-agent can atomically
// replace the file without restarting the rclone backend.
type FileSource struct{ Path string }

func (s FileSource) Credentials(_ context.Context) (sberdisk.Credentials, error) {
	if s.Path == "" {
		return sberdisk.Credentials{}, errors.New("token file path is empty")
	}
	info, err := os.Lstat(s.Path)
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("stat token file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return sberdisk.Credentials{}, errors.New("token file must be a regular, non-symlink file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return sberdisk.Credentials{}, errors.New("token file permissions must be 0600 or stricter")
	}
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("read token file: %w", err)
	}
	var c sberdisk.Credentials
	if err := json.Unmarshal(b, &c); err != nil {
		return c, errors.New("token file contains invalid JSON")
	}
	c.Authorization = strings.TrimSpace(c.Authorization)
	c.APISession = strings.TrimSpace(c.APISession)
	if c.Authorization == "" {
		return c, errors.New("authorization is empty")
	}
	return c, nil
}

// Save atomically writes private token data; no secrets go to stdout or logs.
func Save(file string, c sberdisk.Credentials) error {
	if strings.TrimSpace(c.Authorization) == "" {
		return errors.New("authorization cannot be empty")
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".sberdisk-token-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Chmod(0600); err != nil {
		temp.Close()
		return err
	}
	enc := json.NewEncoder(temp)
	if err := enc.Encode(c); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), file)
}
