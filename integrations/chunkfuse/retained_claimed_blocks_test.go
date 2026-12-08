//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"fmt"
	"io"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

type retainedReceivedAudit struct {
	ReceivedBlocks, MissingBlocks int
	VerifiedBytes                 int64
}

// This fixture audit knows the original seed independently. It checks every
// claimed 16-KiB block, including partial pieces, and checks that the seed's
// piece hashes match the original torrent. Missing blocks may contain holes.
func auditRetainedReceivedBlocks(ctx context.Context, reader, seed io.ReaderAt, meta completionTorrent, claims []bool) (retainedReceivedAudit, error) {
	var out retainedReceivedAudit
	const block = chunkmerge.TransmissionResumeBlockBytes
	if len(meta.Files) != 1 || meta.Files[0].Size <= 0 || meta.PieceLength < block || meta.PieceLength%block != 0 || meta.PieceLength > 16<<20 ||
		len(claims) != int((meta.Files[0].Size+block-1)/block) || len(meta.Hashes) != int((meta.Files[0].Size+meta.PieceLength-1)/meta.PieceLength) {
		return out, errNSInvalid
	}
	actual, want := make([]byte, meta.PieceLength), make([]byte, meta.PieceLength)
	for index, offset := 0, int64(0); offset < meta.Files[0].Size; index, offset = index+1, offset+meta.PieceLength {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		length := min(meta.PieceLength, meta.Files[0].Size-offset)
		n, err := seed.ReadAt(want[:length], offset)
		if int64(n) != length || err != nil && err != io.EOF {
			return out, fmt.Errorf("original seed read failed at piece=%d", index)
		}
		if sha1.Sum(want[:length]) != meta.Hashes[index] {
			return out, fmt.Errorf("original seed differs from torrent at piece=%d", index)
		}
		first, last := int(offset/block), int((offset+length+block-1)/block)
		needRead := false
		for _, have := range claims[first:last] {
			needRead = needRead || have
		}
		if needRead {
			n, err = reader.ReadAt(actual[:length], offset)
			if int64(n) != length || err != nil && err != io.EOF {
				return out, fmt.Errorf("retained source read failed at piece=%d: %w", index, err)
			}
		}
		for at := first; at < last; at++ {
			if !claims[at] {
				out.MissingBlocks++
				continue
			}
			left := int64(at)*block - offset
			right := min(left+block, length)
			if !bytes.Equal(actual[left:right], want[left:right]) {
				return out, fmt.Errorf("received block mismatch index=%d piece=%d offset=%d", at, index, int64(at)*block)
			}
			out.ReceivedBlocks++
			out.VerifiedBytes += right - left
		}
	}
	return out, nil
}
