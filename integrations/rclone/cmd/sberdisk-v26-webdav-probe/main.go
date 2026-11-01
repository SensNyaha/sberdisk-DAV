//go:build sberdisk_offline_lab

// Offline-only WebDAV verifier. It never uses SberDisk cloud credentials.
package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func must(ok bool, message string) {
	if !ok {
		fmt.Fprintln(os.Stderr, "V26_GATEWAY_FAIL", message)
		os.Exit(1)
	}
}
func main() {
	if os.Getenv("SBERDISK_V26_OFFLINE_GATEWAY") != "1" {
		must(false, "offline-only gate required")
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	addr := "http://127.0.0.1:8686"
	var req *http.Request
	var err error
	// Only the TEST bcrypt user bcrypt:bcrypt from rclone's own fixture.
	for i := 0; i < 100; i++ {
		req, _ = http.NewRequest(http.MethodGet, addr+"/sample.txt", nil)
		resp, e := client.Do(req)
		if e == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	req, err = http.NewRequest(http.MethodGet, addr+"/sample.txt", nil)
	must(err == nil, "cannot create GET")
	resp, err := client.Do(req)
	must(err == nil && resp.StatusCode == http.StatusUnauthorized, "unauthenticated GET not denied")
	resp.Body.Close()
	req.SetBasicAuth("bcrypt", "bcrypt")
	resp, err = client.Do(req)
	must(err == nil && resp.StatusCode == http.StatusOK, "authenticated GET missing")
	contents, e := io.ReadAll(io.LimitReader(resp.Body, 100))
	resp.Body.Close()
	must(e == nil && string(contents) == "V26-offline-readonly-fixture\n", "incorrect downloaded fixture")
	// Seekable media players depend on precise HTTP byte-range support.
	req, err = http.NewRequest(http.MethodGet, addr+"/sample.txt", nil)
	must(err == nil, "cannot build range GET")
	req.SetBasicAuth("bcrypt", "bcrypt")
	req.Header.Set("Range", "bytes=4-10")
	resp, err = client.Do(req)
	must(err == nil && resp.StatusCode == http.StatusPartialContent, "HTTP range GET did not return 206")
	must(resp.Header.Get("Content-Range") == "bytes 4-10/29", "incorrect Content-Range")
	partial, pErr := io.ReadAll(io.LimitReader(resp.Body, 100))
	resp.Body.Close()
	must(pErr == nil && string(partial) == "offline", "incorrect ranged file bytes")
	req, err = http.NewRequest(http.MethodHead, addr+"/sample.txt", nil)
	must(err == nil, "cannot build HEAD")
	req.SetBasicAuth("bcrypt", "bcrypt")
	resp, err = client.Do(req)
	must(err == nil && resp.StatusCode == http.StatusOK && resp.ContentLength == 29, "authenticated HEAD missing length")
	resp.Body.Close()
	fmt.Println("V32_WEBDAV_AUTHENTICATED_RANGE_206_AND_HEAD_PASS")
	req, err = http.NewRequest("PROPFIND", addr+"/", nil)
	must(err == nil, "cannot build PROPFIND")
	req.SetBasicAuth("bcrypt", "bcrypt")
	req.Header.Set("Depth", "1")
	resp, err = client.Do(req)
	must(err == nil && resp.StatusCode == 207, "authenticated WebDAV PROPFIND failed")
	resp.Body.Close()
	req, err = http.NewRequest(http.MethodPut, addr+"/injected.txt", bytes.NewBufferString("MUTATE"))
	must(err == nil, "cannot build PUT")
	req.SetBasicAuth("bcrypt", "bcrypt")
	resp, err = client.Do(req)
	must(err == nil && resp.StatusCode >= 400, "read-only gateway allowed PUT")
	resp.Body.Close()
	req, err = http.NewRequest(http.MethodDelete, addr+"/sample.txt", nil)
	must(err == nil, "cannot build DELETE")
	req.SetBasicAuth("bcrypt", "bcrypt")
	resp, err = client.Do(req)
	must(err == nil && resp.StatusCode >= 400, "read-only gateway allowed DELETE")
	resp.Body.Close()
	if _, e := os.Stat("/fixture/injected.txt"); !os.IsNotExist(e) {
		must(false, "backing store unexpectedly modified")
	}
	check, e := os.ReadFile("/fixture/sample.txt")
	must(e == nil && string(check) == "V26-offline-readonly-fixture\n", "backing store changed")
	fmt.Println("V26_REAL_RCLONE_WEBDAV_AUTH_GET_PROPFIND_AND_DENY_WRITE_PASS")
}
