// Command sberdisk-rwpreflight only inspects local storage and journal.
// It never opens a network connection, reads credentials or mutates files.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backendrw"
)

func run() error {
	root := flag.String("sandbox-root", "", "absolute dedicated SberDisk sandbox root")
	journal := flag.String("journal-dir", "", "existing private durable journal directory")
	cache := flag.String("vfs-cache-dir", "", "existing private durable VFS cache directory")
	flag.Parse()
	if *root == "" {
		return fmt.Errorf("-sandbox-root is required")
	}
	result, err := backendrw.InspectRWStorage(*root, *journal, *cache)
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(result)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sberdisk-rwpreflight:", err)
		os.Exit(1)
	}
}
