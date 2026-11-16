//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"example.com/go-sberdisk/pkg/chunkmerge"
)

// Local-only producer: no credentials, SDK client or namespace writer.
func runCompletionCLI(action, queueDir, torrentFile, hash string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	q, err := openCompletionQueue(queueDir)
	if err != nil {
		return errors.New("private completion queue unavailable")
	}
	switch action {
	case "register-completion":
		st, err := os.Lstat(torrentFile)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() <= 0 || st.Size() > chunkmerge.MaxTorrentMetadataBytes {
			return errors.New("private bounded original torrent required")
		}
		f, err := os.Open(torrentFile)
		if err != nil {
			return errNSInvalid
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil || !os.SameFile(st, opened) {
			return errNSInvalid
		}
		raw, err := io.ReadAll(io.LimitReader(f, chunkmerge.MaxTorrentMetadataBytes+1))
		if err != nil || int64(len(raw)) != st.Size() {
			return errNSInvalid
		}
		return q.register(ctx, raw)
	case "enqueue-completion", "retry-completion":
		if hash == "" {
			hash = os.Getenv("TR_TORRENT_HASH")
		}
		hash = strings.ToLower(hash)
		return q.enqueue(ctx, hash, os.Getenv("TR_TORRENT_DIR"), action == "retry-completion")
	case "completion-status":
		counts := map[string]int{}
		err = q.locked(ctx, func() error {
			hashes, err := q.hashes()
			if err != nil {
				return err
			}
			for _, hash := range hashes {
				j, err := q.readJob(hash)
				if err != nil {
					return err
				}
				counts[j.State]++
			}
			return nil
		})
		if err != nil {
			return errors.New("completion queue invalid; retain for review")
		}
		return json.NewEncoder(os.Stdout).Encode(counts)
	}
	return errNSInvalid
}
