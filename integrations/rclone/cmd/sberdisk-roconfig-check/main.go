// sberdisk-roconfig-check is a local, offline, fail-closed preflight
// for the immutable read-only WebDAV gateway. It never reads JWT contents,
// prints usernames/password hashes, or calls the SberDisk network.
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	configPath = "/etc/sberdisk/rclone.conf"
	tokenPath  = "/run/secrets/sberdisk-token.json"
	passwdPath = "/run/secrets/htpasswd"
)

var bcryptHash = regexp.MustCompile(`^\$2[aby]\$1[0-2]\$[./A-Za-z0-9]{53}$`)

func checkROConfig(data []byte) error {
	if len(data) == 0 || len(data) > 4096 {
		return errors.New("unsafe read-only gateway configuration")
	}
	section, lines, keys := "", 0, map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		s := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
			continue
		}
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			if section != "" || s != "[sberdisk]" {
				return errors.New("unexpected backend section")
			}
			section = "sberdisk"
			continue
		}
		if section != "sberdisk" {
			return errors.New("setting outside expected backend")
		}
		key, value, ok := strings.Cut(s, "=")
		if !ok {
			return errors.New("malformed backend setting")
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if _, exists := keys[key]; exists {
			return errors.New("duplicate backend setting")
		}
		if key != "type" && key != "token_file" && key != "insecure_skip_verify" {
			return errors.New("unexpected read-only backend option")
		}
		keys[key] = value
		lines++
	}
	if section != "sberdisk" || lines != 3 ||
		keys["type"] != "sberdisk" ||
		keys["token_file"] != tokenPath ||
		keys["insecure_skip_verify"] != "false" {
		return errors.New("read-only backend must be strictly configured")
	}
	return nil
}

func checkRegularPrivateFile(file string, maxSize int64) (os.FileInfo, error) {
	st, err := os.Lstat(file)
	if err != nil {
		return nil, errors.New("required private service file unavailable")
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 ||
		st.Size() <= 0 || st.Size() > maxSize ||
		st.Mode().Perm()&0007 != 0 || st.Mode().Perm()&0020 != 0 {
		return nil, errors.New("unsafe private service file")
	}
	return st, nil
}

func checkHtpasswd(data []byte) error {
	if len(data) == 0 || len(data) > 8192 {
		return errors.New("invalid private password file")
	}
	names := make(map[string]struct{})
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		s := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if s == "" || strings.HasPrefix(s, "#") {
			return errors.New("empty or commented password entry")
		}
		username, hash, ok := strings.Cut(s, ":")
		if !ok || username == "" || len(username) > 64 || !bcryptHash.MatchString(hash) {
			return errors.New("password file requires bcrypt cost 10-12")
		}
		for _, ch := range username {
			if !(ch >= 'a' && ch <= 'z') && !(ch >= 'A' && ch <= 'Z') &&
				!(ch >= '0' && ch <= '9') && ch != '-' && ch != '_' && ch != '.' {
				return errors.New("invalid password username")
			}
		}
		if _, exists := names[username]; exists {
			return errors.New("duplicate password username")
		}
		names[username] = struct{}{}
	}
	if len(names) == 0 {
		return errors.New("missing password accounts")
	}
	return nil
}

func validate(config, token, passwd string) error {
	// Configuration file is nonsecret but paths/values are not printed.
	cfg, err := os.ReadFile(config)
	if err != nil {
		return errors.New("gateway backend configuration unavailable")
	}
	if err := checkROConfig(cfg); err != nil {
		return err
	}
	if _, err := checkRegularPrivateFile(token, 256*1024); err != nil {
		return err
	}
	// Open/close the token only to verify read permission as the non-root
	// service user. No JWT bytes are ever read, decoded or copied.
	f, err := os.Open(token)
	if err != nil {
		return errors.New("token file unreadable by gateway user")
	}
	if err := f.Close(); err != nil {
		return errors.New("token descriptor failure")
	}
	if _, err := checkRegularPrivateFile(passwd, 8192); err != nil {
		return err
	}
	data, err := os.ReadFile(passwd)
	if err != nil {
		return errors.New("password file unreadable by gateway user")
	}
	return checkHtpasswd(data)
}

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "RO_GATEWAY_UNSAFE_CONFIGURATION")
		os.Exit(2)
	}
	if err := validate(configPath, tokenPath, passwdPath); err != nil {
		// Deliberately do not include path, option values, JWT or hashes.
		fmt.Fprintln(os.Stderr, "RO_GATEWAY_UNSAFE_CONFIGURATION")
		os.Exit(2)
	}
}
