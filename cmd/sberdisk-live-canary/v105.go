package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// doV105PrefetchFinal uses the SAME fixed-window pipeline as production
// Volume.Finalize, but drives a small disposable real-provider canary.
// Importantly, prefetch GETs happen BEFORE multipart session creation.
// This never retries v104's quarantined ordinary.bin name.
func doV105PrefetchFinal(ctx context.Context, s *chunkfs.SberDiskAdapter, state, root, id string) error {
	pending, err := sdk.ListSandboxPendingUploads(root, filepath.Join(state, "sdk-journal"))
	if err != nil || len(pending) > 0 {
		return errors.New("SDK has unresolved upload session; no new final POST")
	}
	key := prefetchKey(id)
	n, err := s.FinalSize(ctx, key)
	if err == nil {
		if n != finalSize {
			return errors.New("existing v105 final metadata mismatch")
		}
		_, err = verifyKey(ctx, s, id, key)
		if err == nil {
			fmt.Println("V105_EXISTING_FINAL_INDEPENDENT_READBACK_PASS")
		}
		return err
	}
	if !sdk.IsStatus(err, 404) {
		return err
	}
	fetchCtx, cancel := context.WithCancel(ctx)
	source := cloudStream(fetchCtx, s, id)
	pref, err := chunkfs.NewPrefetchedReader(fetchCtx, source, finalSize, chunkfs.FinalPrefetchBytes)
	if err != nil {
		cancel()
		_ = source.Close()
		return err
	}
	defer func() { cancel(); _ = pref.Close() }()
	if err := pref.Warm(ctx); err != nil {
		return errors.New("remote chunk prefetch failed BEFORE multipart session")
	}
	fmt.Printf("V105_LIVE_FIXED_PREFETCH_WARM_PASS bytes=%d window_cap=%d\n", finalSize, chunkfs.FinalPrefetchBytes)
	h := sha256.New()
	if err := s.PutStreamOnce(ctx, key, finalSize, io.TeeReader(pref, h)); err != nil {
		// The SDK keeps its durable one-use quarantine marker on uncertain
		// response; do not retry this final pathname.
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != checksum(id) {
		return errors.New("v105 POST consumed incorrect source bytes")
	}
	if _, err := verifyKey(ctx, s, id, key); err != nil {
		return err
	}
	fmt.Println("V105_LIVE_PROVIDER_PREFETCHED_NORMAL_FINAL_SHA256_RANGE_PASS")
	return nil
}
