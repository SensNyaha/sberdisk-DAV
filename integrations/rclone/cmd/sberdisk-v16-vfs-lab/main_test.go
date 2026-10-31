package main

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestOfflineFixtureDeterministicSizeAndDigest(t *testing.T) {
	a := fixture()
	if len(a) != fileSize {
		t.Fatalf("fixture size: %d", len(a))
	}
	sum := sha256.Sum256(a)
	const expected = "2c02594e2ef00a807639b2a5f61074902e6ab8104d4cca7f65191c6991960517"
	if hex.EncodeToString(sum[:]) != expected {
		t.Fatal("offline VFS fixture digest changed")
	}
}
