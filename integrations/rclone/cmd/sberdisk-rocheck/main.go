// sberdisk-rocheck: explicit opt-in, read-only live metadata check.
// Never prints credentials, object names, paths, URLs or response JSON.
// Does not send a POST, DELETE, PUT, PATCH or create a new session.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"example.com/go-sberdisk-rclone/backend"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

type ProbeResult struct {
	ProfileReachable  bool `json:"profileReachable"`
	RootListReachable bool `json:"rootListReachable"`
	ReadOnly          bool `json:"readOnly"`
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("sberdisk-rocheck", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	token := flags.String("token-file", "", "private token file absolute path, never printed")
	approve := flags.Bool("read-cloud", false, "explicitly allow two READ-ONLY GET requests")
	if err := flags.Parse(args); err != nil {
		return errors.New("invalid flags")
	}
	if len(flags.Args()) != 0 {
		return errors.New("unexpected arguments")
	}
	if !*approve {
		return errors.New("explicit -read-cloud opt-in is required")
	}
	if !filepath.IsAbs(*token) {
		return errors.New("absolute -token-file path is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// TLS verification is mandatory. No insecure bypass in healthcheck.
	c, err := sdk.New(backend.TokenFile{Path: *token})
	if err != nil {
		return errors.New("read-only metadata client initialization failed")
	}
	if err := c.ProfileReachable(ctx); err != nil {
		return errors.New("read-only profile GET failed; check token validity/TLS and network")
	}
	if _, err := c.List(ctx, "/", 1, 1); err != nil {
		return errors.New("read-only root list GET failed; check account access and network")
	}
	return json.NewEncoder(out).Encode(ProbeResult{ProfileReachable: true, RootListReachable: true, ReadOnly: true})
}
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sberdisk-rocheck:", err)
		os.Exit(1)
	}
}
