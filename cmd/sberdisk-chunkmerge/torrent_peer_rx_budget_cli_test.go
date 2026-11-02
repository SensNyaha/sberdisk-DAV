package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV80CLIMandatoryPositiveWireReadBudget(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "chunkmerge-v80")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("binary build %v %s", err, out)
	}
	for _, mode := range []string{"torrent-peer-run", "torrent-multi-peer-run",
		"torrent-peer-batch", "torrent-multi-peer-batch"} {
		for _, limit := range []string{"0", "-1", "16777217"} {
			out, err := exec.Command(bin, "-mode", mode,
				"-peer-wire-rx-limit", limit).CombinedOutput()
			if err == nil || !strings.Contains(string(out), "-peer-wire-rx-limit") {
				t.Fatalf("CLI mode %s accepted invalid wire budget %s: %v %s", mode, limit, err, out)
			}
		}
	}
	// An explicit zero cannot be used to disable the CLI's default
	// positive userspace RX ceiling. There are no network calls here.
}
