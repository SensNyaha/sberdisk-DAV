package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testBcrypt = "viewer:$2y$10$K/b3mVXUA6X857TOTYIL9.Lbaeg9oBjMQwUX5NefpVUCcYP0Z5KY2\n"
const testConfig = "[sberdisk]\ntype = sberdisk\ntoken_file = /run/secrets/sberdisk-token.json\ninsecure_skip_verify = false\n"

func TestV35PinnedROBackendConfig(t *testing.T) {
	if err := checkROConfig([]byte(testConfig)); err != nil {
		t.Fatal(err)
	}
	if err := checkROConfig([]byte("; safe comment\r\n" + testConfig)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(testConfig, "type = sberdisk", "type = sberdisk_rw_test", 1),
		strings.Replace(testConfig, "insecure_skip_verify = false", "insecure_skip_verify = true", 1),
		strings.Replace(testConfig, "token_file = /run/secrets/sberdisk-token.json", "token_file = /tmp/token.json", 1),
		testConfig + "[other]\ntype = local\n",
		testConfig + "type = sberdisk\n",
		testConfig + "chunk_size = 1GB\n",
		strings.Replace(testConfig, "[sberdisk]", "[remote]", 1),
		"type = sberdisk\n" + testConfig,
		"",
	} {
		if err := checkROConfig([]byte(bad)); err == nil {
			t.Fatalf("unsafe RO config accepted: variant %d", len(bad))
		}
	}
}
func TestV35BcryptPasswordsOnly(t *testing.T) {
	if err := checkHtpasswd([]byte(testBcrypt)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"viewer:password\n",
		strings.Replace(testBcrypt, "$2y$10$", "$2y$05$", 1),
		strings.Replace(testBcrypt, "$2y$10$", "$2y$14$", 1),
		strings.Replace(testBcrypt, "viewer:", "viewer::", 1),
		testBcrypt + testBcrypt,
		testBcrypt + "# comment\n",
		"",
	} {
		if err := checkHtpasswd([]byte(bad)); err == nil {
			t.Fatal("unsafe password file accepted")
		}
	}
}
func TestV35ValidateLocalFilesWithoutParsingJWT(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "rclone.conf")
	token := filepath.Join(root, "token.json")
	passwd := filepath.Join(root, "htpasswd")
	for file, data := range map[string]string{
		config: testConfig, token: "not-a-JWT-and-must-not-be-decoded", passwd: testBcrypt,
	} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := validate(config, token, passwd); err != nil {
		t.Fatalf("valid mock config refused: %v", err)
	}
	if err := os.Chmod(token, 0644); err != nil {
		t.Fatal(err)
	}
	if err := validate(config, token, passwd); err == nil {
		t.Fatal("world-readable token accepted")
	}
	if err := os.Chmod(token, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(passwd, 0620); err != nil {
		t.Fatal(err)
	}
	if err := validate(config, token, passwd); err == nil {
		t.Fatal("group-writable password file accepted")
	}
	if err := os.Chmod(passwd, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "token-symlink")
	if err := os.Symlink(token, link); err != nil {
		t.Fatal(err)
	}
	if err := validate(config, link, passwd); err == nil {
		t.Fatal("secret symlink accepted")
	}
	missing := filepath.Join(root, "missing")
	if err := validate(config, missing, passwd); err == nil {
		t.Fatal("missing secret accepted")
	}
}
