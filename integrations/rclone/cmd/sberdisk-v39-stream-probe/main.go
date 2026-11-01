//go:build sberdisk_offline_lab

// Offline-only player-style ranged streaming probe against actual rclone
// WebDAV binary. It never knows SberDisk credentials or cloud endpoints.
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const endpoint = "http://127.0.0.1:8686/video.bin"

func check(ok bool, message string) {
	if !ok {
		fmt.Fprintln(os.Stderr, "V39_STREAMING_FAIL", message)
		os.Exit(1)
	}
}
func newRequest(method, rangeHdr string, authorized bool) *http.Request {
	r, e := http.NewRequest(method, endpoint, nil)
	check(e == nil, "build request")
	if authorized {
		r.SetBasicAuth("bcrypt", "bcrypt")
	}
	if rangeHdr != "" {
		r.Header.Set("Range", rangeHdr)
	}
	return r
}
func execute(client *http.Client, r *http.Request) (*http.Response, []byte, error) {
	resp, err := client.Do(r)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 9<<20))
	return resp, body, err
}
func verifyRange(client *http.Client, fixture []byte, start, end int) error {
	hdr := fmt.Sprintf("bytes=%d-%d", start, end)
	resp, body, err := execute(client, newRequest("GET", hdr, true))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("range %s returned status %d", hdr, resp.StatusCode)
	}
	expectRange := fmt.Sprintf("bytes %d-%d/%d", start, end, len(fixture))
	if resp.Header.Get("Content-Range") != expectRange {
		return fmt.Errorf("range %s wrong Content-Range", hdr)
	}
	if !bytes.Equal(body, fixture[start:end+1]) {
		return fmt.Errorf("range %s differs from source", hdr)
	}
	return nil
}
func main() {
	check(os.Getenv("SBERDISK_V39_OFFLINE_STREAM") == "1", "offline gate absent")
	src, err := os.ReadFile("/fixture/video.bin")
	check(err == nil && len(src) == 8<<20, "fixture missing or not precisely 8 MiB")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < 100; i++ {
		resp, e := client.Do(newRequest("HEAD", "", false))
		if e == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	resp, body, err := execute(client, newRequest("GET", "bytes=0-1023", false))
	check(err == nil && resp.StatusCode == 401, "anonymous ranged GET must fail")
	check(len(body) < 1024, "unauthenticated response returned media payload")
	resp, _, err = execute(client, newRequest("HEAD", "", true))
	check(err == nil && resp.StatusCode == 200 && resp.ContentLength == int64(len(src)), "authenticated HEAD metadata incorrect")
	resp, body, err = execute(client, newRequest("GET", "", true))
	check(err == nil && resp.StatusCode == 200, "full GET failed")
	check(sha256.Sum256(body) == sha256.Sum256(src), "full GET SHA256 differs")
	for _, v := range [][2]int{
		{0, 0}, {0, 1023}, {1024, 2047}, {(8 << 20) - 8192, (8 << 20) - 1},
		{123456, 132455}, {(4 << 20) - 1, (4 << 20) + 65536},
	} {
		if e := verifyRange(client, src, v[0], v[1]); e != nil {
			check(false, e.Error())
		}
	}
	// Simulate eight concurrent seeking clients; cap the traffic and memory.
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			start := (i * 779317) % (len(src) - 65536)
			results <- verifyRange(client, src, start, start+65535)
		}(i)
	}
	wg.Wait()
	close(results)
	for e := range results {
		check(e == nil, fmt.Sprint(e))
	}
	// An out-of-bounds seek must not silently return a different full object.
	resp, _, err = execute(client, newRequest("GET", "bytes="+strconv.Itoa(len(src))+"-", true))
	check(err == nil && (resp.StatusCode == http.StatusRequestedRangeNotSatisfiable),
		"out-of-bounds range was not rejected with 416")
	// Media clients should not be able to write even using WebDAV operations.
	for _, method := range []string{"PUT", "DELETE", "MKCOL", "MOVE", "COPY", "PROPPATCH"} {
		req := newRequest(method, "", true)
		if method == "MOVE" || method == "COPY" {
			req.Header.Set("Destination", strings.Replace(endpoint, "video.bin", "moved.bin", 1))
		}
		resp, _, err = execute(client, req)
		check(err == nil && resp.StatusCode >= 400, "write method accepted: "+method)
	}
	after, err := os.ReadFile("/fixture/video.bin")
	check(err == nil && bytes.Equal(after, src), "source bytes mutated")
	_, err = os.Stat("/fixture/moved.bin")
	check(os.IsNotExist(err), "unexpected destination file created")
	fmt.Println("V39_ACTUAL_ROOTLESS_WEBDAV_VIDEO_SHA256_RANGES_CONCURRENT_SEEKS_AND_DENY_WRITE_PASS")
}
