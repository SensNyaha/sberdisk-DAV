// Command sberdisk-chunkmerge compacts verified cloud chunks without
// loading chunks into RAM or caching full output on local SSD.
// It is experimental and can write ONLY inside a dedicated sandbox.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	merge "example.com/go-sberdisk/pkg/chunkmerge"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

type credentials struct{ file string }

func (f credentials) Credentials(context.Context) (sdk.Credentials, error) {
	info, e := os.Lstat(f.file)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return sdk.Credentials{}, errors.New("credential file must be regular and private 0600")
	}
	if info.Size() <= 0 || info.Size() > 16<<10 {
		return sdk.Credentials{}, errors.New("invalid token file size")
	}
	data, e := os.ReadFile(f.file)
	if e != nil {
		return sdk.Credentials{}, e
	}
	var creds sdk.Credentials
	if e = json.Unmarshal(data, &creds); e != nil {
		return sdk.Credentials{}, errors.New("invalid token JSON")
	}
	creds.Authorization = strings.TrimSpace(creds.Authorization)
	if creds.Authorization == "" {
		return sdk.Credentials{}, errors.New("missing authorization")
	}
	return creds, nil
}

func run() error {
	mode := flag.String("mode", "plan", "plan | compact | final")
	manifestPath := flag.String("manifest", "", "path to private local metadata manifest")
	root := flag.String("sandbox-root", "", "existing unique sandbox root")
	token := flag.String("token-file", "", "private 0600 token file for mutations")
	journal := flag.String("journal-dir", "", "persistent private 0700 writer journal")
	approve := flag.Bool("approve-cloud-writes", false, "explicit permission to mutate only the chosen sandbox")
	minParts := flag.Int("min-parts", 8, "minimum adjacent raw chunks to combine")
	maxParts := flag.Int("max-parts", 100, "maximum chunks in one aggregate")
	maxBytes := flag.Int64("max-group-bytes", 128<<20, "maximum bytes per first-pass aggregate; tune ONLY after provider tests")
	flag.Parse()
	if *manifestPath == "" {
		return errors.New("-manifest required")
	}
	m, e := merge.Load(*manifestPath)
	if e != nil {
		return e
	}
	policy := merge.Policy{MinParts: *minParts, MaxParts: *maxParts, MaxBytes: *maxBytes}
	switch *mode {
	case "plan":
		groups, e := merge.PlanFirstPass(m.Parts, policy)
		if e != nil {
			return e
		}
		fmt.Printf("ready=%d total=%d bytes groups=%d\n", len(m.Parts), m.Size, len(groups))
		for i, g := range groups {
			fmt.Printf("group=%d offset=%d size=%d inputs=%d\n", i, g.Offset, g.Size, len(g.Parts))
		}
		if _, e = merge.PlanFinal(m.Parts, m.Size); e == nil {
			fmt.Println("whole-file-coverage=ready")
		} else {
			fmt.Println("whole-file-coverage=incomplete")
		}
		return nil
	case "compact", "final":
	default:
		return errors.New("mode must be plan, compact or final")
	}
	if !*approve || *token == "" || *root == "" || *journal == "" {
		return errors.New("cloud mutation requires explicit -approve-cloud-writes, -sandbox-root, -token-file and -journal-dir")
	}
	if path.Dir(*root) != "/" || !strings.HasPrefix(path.Base(*root), "_go_sberdisk_rwtest_") {
		return errors.New("must choose a dedicated sandbox root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	client, e := sdk.New(credentials{file: *token})
	if e != nil {
		return e
	}
	writer, e := sdk.NewSandboxWriterWithJournal(client, *root, *journal)
	if e != nil {
		return e
	}
	store, e := merge.NewSberDiskStore(client, writer, *root)
	if e != nil {
		return e
	}
	if *mode == "final" {
		g, e := merge.PlanFinal(m.Parts, m.Size)
		if e != nil {
			return e
		}
		destination := path.Join(*root, m.Name)
		result, e := merge.Merge(ctx, store, g, destination, 128<<10)
		if e != nil {
			return e
		}
		// The final file is now an ORDINARY verified cloud file. No chunk removal.
		// The durable local manifest tracks its exact identity after readback.
		m.Parts = []merge.Part{result}
		if e = merge.SaveAtomic(*manifestPath, m); e != nil {
			return e
		}
		fmt.Printf("VERIFIED_FINAL_FILE_PUBLISHED size=%d level=%d\n", result.Size, result.Level)
		return nil
	}
	groups, e := merge.PlanFirstPass(m.Parts, policy)
	if e != nil {
		return e
	}
	if len(groups) == 0 {
		fmt.Println("NO_ELIGIBLE_GROUPS")
		return nil
	}
	// A single group per invocation minimizes damage from a network outage.
	// Call repeatedly only after inspecting the preceding confirmed result.
	g := groups[0]
	var nonce [12]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e
	}
	destination := path.Join(*root, "_chunkmerge_"+hex.EncodeToString(nonce[:])+".bin")
	result, e := merge.Merge(ctx, store, g, destination, 128<<10)
	if e != nil {
		return e
	}
	if e = m.ReplaceGroup(g, result); e != nil {
		return e
	}
	if e = merge.SaveAtomic(*manifestPath, m); e != nil {
		return e
	}
	fmt.Printf("VERIFIED_GROUP_COMPACTED offset=%d size=%d parts=%d\n", result.Offset, result.Size, len(g.Parts))
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "chunkmerge:", e)
		os.Exit(1)
	}
}
