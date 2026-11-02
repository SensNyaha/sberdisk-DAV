package chunkmerge

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type TorrentV1File struct {
	Path   []string
	Length int64
}
type TorrentV1MultiFile struct {
	Name        string
	TotalLength int64
	PieceLength int64
	Files       []TorrentV1File
	PieceHashes [][20]byte
	InfoHash    string
}

const MaxTorrentV1Files = 2048
const MaxTorrentV1PathDepth = 16

// ParseTorrentV1MultiFile accepts strictly canonical BEP3 v1 multi-file
// layouts. It refuses a conflicting length field, v2 hybrid metadata,
// untrusted paths and duplicate/ancestor-conflicting file names.
func ParseTorrentV1MultiFile(data []byte) (TorrentV1MultiFile, error) {
	var out TorrentV1MultiFile
	if len(data) == 0 || int64(len(data)) > MaxTorrentMetadataBytes {
		return out, ErrInvalid
	}
	parser := torrentParser{data: data}
	root, err := parser.parse(0)
	if err != nil || parser.offset != len(data) || root.kind != 'd' {
		return out, ErrInvalid
	}
	info, ok := root.dict["info"]
	if !ok || info.kind != 'd' {
		return out, ErrInvalid
	}
	for _, field := range []string{"length", "file tree", "meta version"} {
		if _, bad := info.dict[field]; bad {
			return out, ErrInvalid
		}
	}
	name, ok := info.dict["name"]
	if !ok || name.kind != 's' || !validTorrentName(name.str) {
		return out, ErrInvalid
	}
	pieceLength, ok := info.dict["piece length"]
	if !ok || pieceLength.kind != 'i' || pieceLength.num < 16<<10 ||
		pieceLength.num > 64<<20 || pieceLength.num&(pieceLength.num-1) != 0 {
		return out, ErrInvalid
	}
	listed, ok := info.dict["files"]
	if !ok || listed.kind != 'l' || len(listed.list) == 0 || len(listed.list) > MaxTorrentV1Files {
		return out, ErrInvalid
	}
	paths := make(map[string]bool, len(listed.list))
	out.Files = make([]TorrentV1File, 0, len(listed.list))
	for _, item := range listed.list {
		if item.kind != 'd' {
			return TorrentV1MultiFile{}, ErrInvalid
		}
		length, ok := item.dict["length"]
		if !ok || length.kind != 'i' || length.num < 0 || length.num > MaxTorrentV1FileBytes {
			return TorrentV1MultiFile{}, ErrInvalid
		}
		rawPath, ok := item.dict["path"]
		if !ok || rawPath.kind != 'l' || len(rawPath.list) == 0 ||
			len(rawPath.list) > MaxTorrentV1PathDepth {
			return TorrentV1MultiFile{}, ErrInvalid
		}
		file := TorrentV1File{Length: length.num, Path: make([]string, 0, len(rawPath.list))}
		for _, part := range rawPath.list {
			if part.kind != 's' || !validTorrentName(part.str) {
				return TorrentV1MultiFile{}, ErrInvalid
			}
			file.Path = append(file.Path, string(part.str))
		}
		key := strings.Join(file.Path, "\x00")
		if paths[key] {
			return TorrentV1MultiFile{}, ErrInvalid
		}
		paths[key] = true
		if out.TotalLength > MaxTorrentV1FileBytes-file.Length {
			return TorrentV1MultiFile{}, ErrInvalid
		}
		out.TotalLength += file.Length
		out.Files = append(out.Files, file)
	}
	// A file cannot also be a parent directory of another listed file.
	for _, file := range out.Files {
		for i := 1; i < len(file.Path); i++ {
			if paths[strings.Join(file.Path[:i], "\x00")] {
				return TorrentV1MultiFile{}, ErrInvalid
			}
		}
	}
	if out.TotalLength <= 0 {
		return TorrentV1MultiFile{}, ErrInvalid
	}
	hashes, ok := info.dict["pieces"]
	if !ok || hashes.kind != 's' || len(hashes.str)%sha1.Size != 0 {
		return TorrentV1MultiFile{}, ErrInvalid
	}
	count := 1 + (out.TotalLength-1)/pieceLength.num
	if count > MaxTorrentV1Pieces || count != int64(len(hashes.str)/sha1.Size) {
		return TorrentV1MultiFile{}, ErrInvalid
	}
	out.PieceHashes = make([][20]byte, int(count))
	for i := range out.PieceHashes {
		copy(out.PieceHashes[i][:], hashes.str[i*sha1.Size:(i+1)*sha1.Size])
	}
	out.Name = string(name.str)
	out.PieceLength = pieceLength.num
	hash := sha1.Sum(data[info.start:info.end])
	out.InfoHash = hex.EncodeToString(hash[:])
	return out, nil
}
func ReadTorrentV1MultiFile(path string) (TorrentV1MultiFile, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return TorrentV1MultiFile{}, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > MaxTorrentMetadataBytes {
		return TorrentV1MultiFile{}, ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return TorrentV1MultiFile{}, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		_ = f.Close()
		return TorrentV1MultiFile{}, ErrInvalid
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, MaxTorrentMetadataBytes+1))
	closeErr := f.Close()
	if e := errors.Join(readErr, closeErr); e != nil {
		return TorrentV1MultiFile{}, e
	}
	if int64(len(raw)) != st.Size() {
		return TorrentV1MultiFile{}, ErrCorrupt
	}
	return ParseTorrentV1MultiFile(raw)
}

// torrentV1MultiReader maps concatenated BEP3 file segments to ReaderAt.
// It never concatenates files on disk and opens at most one file per read.
type torrentV1MultiReader struct {
	meta     TorrentV1MultiFile
	dataRoot string
	starts   []int64
}

func checkTorrentRealDirectory(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return ErrInvalid
	}
	return nil
}
func torrentSafeLocalPath(root string, name string, parts []string) (string, error) {
	if !validTorrentName([]byte(name)) || len(parts) == 0 ||
		len(parts) > MaxTorrentV1PathDepth {
		return "", ErrInvalid
	}
	if err := checkTorrentRealDirectory(root); err != nil {
		return "", err
	}
	current := filepath.Join(root, name)
	if err := checkTorrentRealDirectory(current); err != nil {
		return "", err
	}
	for i, part := range parts {
		if !validTorrentName([]byte(part)) {
			return "", ErrInvalid
		}
		current = filepath.Join(current, part)
		if i+1 < len(parts) {
			if err := checkTorrentRealDirectory(current); err != nil {
				return "", err
			}
		}
	}
	return current, nil
}
func (r *torrentV1MultiReader) openFile(index int) (*os.File, error) {
	file := r.meta.Files[index]
	local, err := torrentSafeLocalPath(r.dataRoot, r.meta.Name, file.Path)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(local)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() != file.Length {
		return nil, ErrInvalid
	}
	opened, err := os.Open(local)
	if err != nil {
		return nil, err
	}
	fdInfo, err := opened.Stat()
	if err != nil || !os.SameFile(st, fdInfo) {
		_ = opened.Close()
		return nil, ErrInvalid
	}
	return opened, nil
}
func openTorrentV1MultiReader(meta TorrentV1MultiFile, root string) (*torrentV1MultiReader, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root ||
		!validTorrentName([]byte(meta.Name)) || len(meta.Files) == 0 ||
		len(meta.Files) > MaxTorrentV1Files || meta.TotalLength <= 0 ||
		meta.TotalLength > MaxTorrentV1FileBytes ||
		meta.PieceLength < 16<<10 || meta.PieceLength > 64<<20 ||
		meta.PieceLength&(meta.PieceLength-1) != 0 ||
		int64(len(meta.PieceHashes)) != 1+(meta.TotalLength-1)/meta.PieceLength {
		return nil, ErrInvalid
	}
	if err := checkTorrentRealDirectory(root); err != nil {
		return nil, err
	}
	reader := &torrentV1MultiReader{meta: meta, dataRoot: root,
		starts: make([]int64, len(meta.Files))}
	var size int64
	seen := make(map[string]bool, len(meta.Files))
	for i, file := range meta.Files {
		if len(file.Path) == 0 || len(file.Path) > MaxTorrentV1PathDepth ||
			file.Length < 0 || file.Length > MaxTorrentV1FileBytes-size {
			return nil, ErrInvalid
		}
		for _, part := range file.Path {
			if !validTorrentName([]byte(part)) {
				return nil, ErrInvalid
			}
		}
		key := strings.Join(file.Path, "\x00")
		if seen[key] {
			return nil, ErrInvalid
		}
		seen[key] = true
		reader.starts[i] = size
		size += file.Length
		f, err := reader.openFile(i)
		if err != nil {
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	}
	if size != meta.TotalLength {
		return nil, ErrInvalid
	}
	for _, file := range meta.Files {
		for i := 1; i < len(file.Path); i++ {
			if seen[strings.Join(file.Path[:i], "\x00")] {
				return nil, ErrInvalid
			}
		}
	}
	return reader, nil
}
func (r *torrentV1MultiReader) ReadAt(p []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, ErrInvalid
	}
	if len(p) == 0 {
		return 0, nil
	}
	if offset >= r.meta.TotalLength {
		return 0, io.EOF
	}
	wanted := int64(len(p))
	if wanted > r.meta.TotalLength-offset {
		wanted = r.meta.TotalLength - offset
	}
	total := 0
	for int64(total) < wanted {
		at := offset + int64(total)
		idx := sort.Search(len(r.starts), func(i int) bool {
			return r.starts[i]+r.meta.Files[i].Length > at
		})
		if idx >= len(r.starts) {
			return total, io.ErrUnexpectedEOF
		}
		within := at - r.starts[idx]
		length := min(wanted-int64(total), r.meta.Files[idx].Length-within)
		if length <= 0 {
			return total, ErrCorrupt
		}
		f, err := r.openFile(idx)
		if err != nil {
			return total, err
		}
		n, readErr := f.ReadAt(p[total:total+int(length)], within)
		closeErr := f.Close()
		total += n
		if readErr != nil || closeErr != nil || n != int(length) {
			return total, errors.Join(readErr, closeErr, io.ErrUnexpectedEOF)
		}
	}
	if int64(len(p)) > wanted {
		return total, io.EOF
	}
	return total, nil
}

// VerifyTorrentV1MultiFiles checks SHA1 across file boundaries in BEP3
// order. No second full file or large in-memory buffer is created.
func VerifyTorrentV1MultiFiles(ctx context.Context, meta TorrentV1MultiFile,
	root string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	r, err := openTorrentV1MultiReader(meta, root)
	if err != nil {
		return 0, err
	}
	layout := TorrentV1SingleFile{Length: meta.TotalLength,
		PieceLength: meta.PieceLength, PieceHashes: meta.PieceHashes}
	for i := range meta.PieceHashes {
		if err := VerifyTorrentV1Piece(ctx, layout, i, r); err != nil {
			return i, fmt.Errorf("torrent multi piece %d: %w", i, err)
		}
	}
	return len(meta.PieceHashes), nil
}
