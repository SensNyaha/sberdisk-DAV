package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestV104LiveReceiptNeverReusesAbortedID(t *testing.T) {
	dir := t.TempDir()
	id := "v104liveunittest987654"
	root := "/_go_sberdisk_rwtest_unittests1234"
	r := canaryReceipt{Version: 1, Root: root, ID: id, Bytes: finalSize, SHA256: checksum(id)}
	if err := saveReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	if err := saveReceipt(dir, r); !errors.Is(err, os.ErrExist) {
		t.Fatalf("aborted cloud canary could be silently restarted: %v", err)
	}
	got, err := loadReceipt(dir, root, id)
	if err != nil || got != r {
		t.Fatalf("receipt not durable: %+v %v", got, err)
	}
	if _, err := loadReceipt(dir, root, "v104liveother987654"); err == nil {
		t.Fatal("existing receipt rebound to another test ID")
	}
	if _, err := loadReceipt(dir, "/_go_sberdisk_rwtest_other1234", id); err == nil {
		t.Fatal("existing receipt rebound to another cloud root")
	}
	if err := os.WriteFile(filepath.Join(dir, "receipt.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadReceipt(dir, root, id); err == nil {
		t.Fatal("corrupted receipt accepted")
	}
}
func TestV104LiveFixtureExactIndependentDigest(t *testing.T) {
	a := sample("v104livefixture987654", 0)
	b := sample("v104livefixture987654", 1)
	if len(a) != blockSize || len(b) != blockSize {
		t.Fatal("block boundaries wrong")
	}
	if string(a) == string(b) {
		t.Fatal("remote chunks not independently generated")
	}
	if checksum("v104livefixture987654") == checksum("v104livefixture987655") {
		t.Fatal("distinct canary IDs generated same final SHA256")
	}
	if finalSize != 1<<20 || blockCount != 8 {
		t.Fatal("live canary exceeded bounded fixture plan")
	}
}
