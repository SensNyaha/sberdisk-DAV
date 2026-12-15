package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func help() {
	fmt.Println(`go-sberdisk pre-v1 read-only candidate
Commands:
  sberdisk token import --file PATH [--verify] # JWT from stdin; never argv
  sberdisk token inspect --file PATH   # unverified JWT expiry
  sberdisk doctor --token-file PATH    # GET /profile
  sberdisk list --token-file PATH [--parent /] [--page 1] [--count 50]
  sberdisk trash purge-inspect --token-file PATH --sandbox-root ROOT --journal-dir DIR --state-dir DIR --target FILE --id ID --size BYTES
  sberdisk trash purge-recover --token-file PATH --sandbox-root ROOT --journal-dir DIR --state-dir DIR --target FILE --id ID --size BYTES --confirm-owner-quiesced
  sberdisk replacement inspect --token-file PATH --sandbox-root ROOT --journal-dir DIR --target FILE
  sberdisk replacement recover --token-file PATH --sandbox-root ROOT --journal-dir DIR --target FILE --transaction ID
  sberdisk replacement resume --token-file PATH --sandbox-root ROOT --journal-dir DIR --target FILE --transaction ID
  sberdisk auth-agent serve --listen PRIVATE_IP:PORT --ca CA --cert CERT --key KEY --token-file PATH
  sberdisk auth remote-pull --endpoint https://PRIVATE_IP:PORT --server-name TLS_NAME --ca CA --cert CERT --key KEY --token-file PATH
  sberdisk auth remote-watch [remote-pull options] --interval 5m --attempt-timeout 45s
  sberdisk auth browser-login --browser-path CHROME --profile-dir DEDICATED_PROFILE --token-file PATH
  sberdisk auth browser-renew --browser-path CHROME --profile-dir DEDICATED_PROFILE --token-file PATH
Native read-only rclone is delivered as a separate rclone-sberdisk binary.
Browser SSO (Chrome/Edge, dedicated profile) is available via auth browser-login|browser-renew.
Ordinary rclone writes remain disabled; SDK/chunkfuse writes are experimental.`)
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		help()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	switch args[0] {
	case "trash":
		return runTrash(context.Background(), args[1:])
	case "replacement":
		return runReplacement(args[1:])
	case "auth":
		if len(args) < 2 {
			return errors.New("use: auth remote-pull|remote-watch|browser-login|browser-renew")
		}
		switch args[1] {
		case "remote-pull":
			return runRemotePull(ctx, args[2:])
		case "remote-watch":
			return runRemoteWatch(args[2:])
		case "browser-login":
			return runBrowserAuth(args[2:], true)
		case "browser-renew":
			return runBrowserAuth(args[2:], false)
		default:
			return errors.New("use: auth remote-pull|remote-watch|browser-login|browser-renew")
		}
	case "auth-agent":
		if len(args) < 2 || args[1] != "serve" {
			return errors.New("use: auth-agent serve")
		}
		return runAgentServe(args[2:])
	case "token":
		if len(args) < 2 {
			return errors.New("use: token import|inspect")
		}
		fs := flag.NewFlagSet("token", flag.ContinueOnError)
		file := fs.String("file", os.Getenv("SBERDISK_TOKEN_FILE"), "path to protected token JSON")
		verify := fs.Bool("verify", false, "verify the token with SberDisk GET /profile before saving")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if *file == "" {
			return errors.New("--file or SBERDISK_TOKEN_FILE required")
		}
		switch args[1] {
		case "import":
			if fs.NArg() != 0 {
				return errors.New("read JWT on stdin; positional arguments are not supported")
			}
			var err error
			if *verify {
				err = importTokenVerified(ctx, os.Stdin, *file, verifySberDiskToken)
			} else {
				err = importToken(os.Stdin, *file)
			}
			if err != nil {
				return err
			}
			fmt.Println("Credential saved securely; no token printed")
			return nil
		case "inspect":
			if *verify {
				return errors.New("--verify is available only for token import")
			}
			c, err := (auth.FileSource{Path: *file}).Credentials(ctx)
			if err != nil {
				return err
			}
			times, err := auth.Times(c.Authorization)
			if err != nil {
				return err
			}
			fmt.Println("Expires at (UTC):", times.ExpiresAt.Format(time.RFC3339))
			if !times.CreatedAt.IsZero() {
				fmt.Println("Created at (UTC):", times.CreatedAt.Format(time.RFC3339))
			}
			return nil
		default:
			return errors.New("use: token import|inspect")
		}
	case "doctor", "list":
		fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
		tokenFile := fs.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "protected token JSON")
		parent := fs.String("parent", "/", "SberDisk folder path")
		page := fs.Int("page", 1, "page number")
		count := fs.Int("count", 50, "items per page")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *tokenFile == "" {
			return errors.New("--token-file or SBERDISK_TOKEN_FILE required")
		}
		client, err := sberdisk.New(auth.FileSource{Path: *tokenFile})
		if err != nil {
			return err
		}
		if args[0] == "doctor" {
			if err := client.ProfileReachable(ctx); err != nil {
				return err
			}
			fmt.Println("SberDisk API: HTTP 200 (authorized)")
			return nil
		}
		response, err := client.List(ctx, *parent, *page, *count)
		if err != nil {
			return err
		}
		for _, item := range response.Data {
			kind := "file"
			if item.IsFolder {
				kind = "dir"
			}
			fmt.Printf("%s\t%d\t%d\t%s\n", kind, item.ID, item.Bytes, strconv.Quote(item.Name))
		}
		fmt.Printf("Page %d/%d; total %d\n", response.Meta.CurrentPage, response.Meta.LastPage, response.Meta.Total)
		return nil
	default:
		help()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func importToken(input io.Reader, file string) error {
	return importTokenVerified(context.Background(), input, file, nil)
}

func importTokenVerified(ctx context.Context, input io.Reader, file string, verify func(context.Context, string) error) error {
	const maxInput = 16 << 10
	data, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	if err != nil {
		return errors.New("cannot read JWT from stdin")
	}
	if len(data) > maxInput {
		return errors.New("JWT input exceeds 16 KiB")
	}
	token := strings.TrimSpace(string(data))
	if token == "" || strings.ContainsAny(token, "\x00\r\n \t") {
		return errors.New("expected a single nonempty JWT on stdin")
	}
	if _, err := auth.Times(token); err != nil {
		return errors.New("expected a JWT with a readable expiration on stdin")
	}
	if verify != nil {
		if err := verify(ctx, token); err != nil {
			return fmt.Errorf("SberDisk token verification failed; existing credential was retained: %w", err)
		}
	}
	if verify != nil {
		_, err := auth.SaveIfChanged(file, sberdisk.Credentials{Authorization: token})
		return err
	}
	return auth.Save(file, sberdisk.Credentials{Authorization: token})
}

type fixedTokenSource struct{ token string }

func (s fixedTokenSource) Credentials(context.Context) (sberdisk.Credentials, error) {
	return sberdisk.Credentials{Authorization: s.token}, nil
}

func verifySberDiskToken(ctx context.Context, token string) error {
	client, err := sberdisk.New(fixedTokenSource{token: token})
	if err != nil {
		return err
	}
	return client.ProfileReachable(ctx)
}
