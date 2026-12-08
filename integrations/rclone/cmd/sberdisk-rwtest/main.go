// Command sberdisk-rwtest performs ONE opt-in cloud mutation smoke test
// in a new, uniquely named SberDisk sandbox folder. It never touches
// existing personal folders or existing objects and does not log tokens.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func main() {
	root := flag.String("sandbox-root", "", "absolute unique /_go_sberdisk_rwtest_<suffix>")
	token := flag.String("token-file", "/run/sberdisk/token.json", "private JWT file")
	journal := flag.String("journal-dir", "", "required persistent 0700 upload journal directory")
	insecure := flag.Bool("insecure-skip-verify", false, "disable TLS identity verification (insecure)")
	approve := flag.Bool("approve-test-cloud-writes", false, "explicitly permit sandbox-only cloud changes")
	resume := flag.Bool("resume-existing-sandbox", false, "resume the same pre-created sandbox only")
	flag.Parse()
	if !*approve || *root == "" || *journal == "" {
		fmt.Fprintln(os.Stderr, "explicit sandbox root, -journal-dir and -approve-test-cloud-writes required")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, err := sdk.NewWithOptions(backend.TokenFile{Path: *token}, sdk.ClientOptions{InsecureSkipVerify: *insecure})
	if err != nil {
		fmt.Fprintln(os.Stderr, "client init:", err)
		os.Exit(1)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, *root, *journal)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sandbox init:", err)
		os.Exit(1)
	}
	if *resume {
		folder, findErr := client.Find(ctx, *root)
		if findErr != nil || !folder.IsFolder {
			fmt.Fprintln(os.Stderr, "sandbox resume: root is not an existing folder")
			os.Exit(1)
		}
		fmt.Println("SANDBOX_FOLDER_REUSED")
	} else {
		if _, err = writer.CreateSandboxRoot(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "sandbox creation:", err)
			os.Exit(1)
		}
		fmt.Println("SANDBOX_FOLDER_CREATED")
	}
	sub := *root + "/cycle"
	if *resume {
		folder, findErr := client.Find(ctx, sub)
		if findErr == nil && folder.IsFolder {
			children, listErr := client.ListAll(ctx, sub)
			if listErr != nil || len(children) != 0 {
				fmt.Fprintln(os.Stderr, "sandbox resume: test subfolder is not empty")
				os.Exit(1)
			}
			fmt.Println("TEST_SUBFOLDER_REUSED")
		} else if sdk.IsStatus(findErr, 404) {
			if _, err = writer.Mkdir(ctx, sub); err != nil {
				fmt.Fprintln(os.Stderr, "create test subfolder:", err)
				os.Exit(1)
			}
			fmt.Println("TEST_SUBFOLDER_CREATED")
		} else {
			fmt.Fprintln(os.Stderr, "sandbox resume: invalid test subfolder state")
			os.Exit(1)
		}
	} else {
		if _, err = writer.Mkdir(ctx, sub); err != nil {
			fmt.Fprintln(os.Stderr, "create test subfolder:", err)
			os.Exit(1)
		}
		fmt.Println("TEST_SUBFOLDER_CREATED")
	}
	content := make([]byte, 16384)
	if _, err = rand.Read(content); err != nil {
		fmt.Fprintln(os.Stderr, "random fixture:", err)
		os.Exit(1)
	}
	dest := sub + "/probe.bin"
	entry, err := writer.Upload(ctx, dest, "application/octet-stream", int64(len(content)), bytes.NewReader(content))
	if err != nil {
		fmt.Fprintln(os.Stderr, "upload:", err)
		os.Exit(1)
	}
	fmt.Println("BINARY_UPLOAD_OK")
	var response sdk.DownloadResponse
	if entry.DownloadURL != "" {
		response, err = client.DownloadURL(ctx, entry.DownloadURL, 0)
	} else {
		response, err = client.Download(ctx, entry.ID, 0)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "download:", err)
		os.Exit(1)
	}
	downloaded, err := io.ReadAll(io.LimitReader(response.Body, int64(len(content))+1))
	response.Body.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "download stream:", err)
		os.Exit(1)
	}
	a := sha256.Sum256(content)
	b := sha256.Sum256(downloaded)
	if len(downloaded) != len(content) || a != b {
		fmt.Fprintln(os.Stderr, errors.New("download data failed integrity check"))
		os.Exit(1)
	}
	fmt.Println("BINARY_SHA256_READBACK_OK")
	if err = writer.Remove(ctx, dest); err != nil {
		fmt.Fprintln(os.Stderr, "remove test file:", err)
		os.Exit(1)
	}
	if err = writer.Remove(ctx, sub); err != nil {
		fmt.Fprintln(os.Stderr, "remove test subfolder:", err)
		os.Exit(1)
	}
	fmt.Println("TEST_ARTIFACTS_CLEANED")
	fmt.Println("SBERDISK_CLOUD_SANDBOX_RW_SMOKE_PASS")
	// Intentionally retain empty sandbox root for future isolated FUSE tests.
}
