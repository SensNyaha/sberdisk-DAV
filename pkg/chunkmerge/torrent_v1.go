package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// TorrentV1SingleFile is a bounded, strictly parsed BitTorrent v1 SINGLE-file
// descriptor. It does not establish trust in the .torrent metadata itself.
// SHA-1 is required by the protocol, and is not collision resistant.
type TorrentV1SingleFile struct {
	Name        string
	Length      int64
	PieceLength int64
	PieceHashes [][20]byte
	InfoHash    string
}

const MaxTorrentMetadataBytes int64 = 2 << 20
const MaxTorrentV1Pieces = 100000
const MaxTorrentV1FileBytes int64 = 1 << 40

type torrentBValue struct {
	kind       byte
	num        int64
	str        []byte
	dict       map[string]torrentBValue
	list       []torrentBValue
	start, end int
}
type torrentParser struct {
	data   []byte
	offset int
	nodes  int
}

func (p *torrentParser) parse(depth int) (torrentBValue, error) {
	var v torrentBValue
	if depth > 16 || p.offset >= len(p.data) || p.nodes >= 30000 {
		return v, ErrInvalid
	}
	p.nodes++
	v.start = p.offset
	switch p.data[p.offset] {
	case 'i':
		p.offset++
		end := bytes.IndexByte(p.data[p.offset:], 'e')
		if end < 0 {
			return v, ErrInvalid
		}
		literal := string(p.data[p.offset : p.offset+end])
		if literal == "" || literal == "-0" || strings.HasPrefix(literal, "+") ||
			len(literal) > 1 && literal[0] == '0' ||
			len(literal) > 2 && strings.HasPrefix(literal, "-0") {
			return v, ErrInvalid
		}
		n, err := strconv.ParseInt(literal, 10, 64)
		if err != nil {
			return v, ErrInvalid
		}
		v.kind = 'i'
		v.num = n
		p.offset += end + 1
	case 'l':
		p.offset++
		v.kind = 'l'
		for {
			if p.offset >= len(p.data) {
				return torrentBValue{}, ErrInvalid
			}
			if p.data[p.offset] == 'e' {
				p.offset++
				break
			}
			item, err := p.parse(depth + 1)
			if err != nil {
				return torrentBValue{}, err
			}
			v.list = append(v.list, item)
		}
	case 'd':
		p.offset++
		v.kind = 'd'
		v.dict = make(map[string]torrentBValue)
		var last []byte
		for {
			if p.offset >= len(p.data) {
				return torrentBValue{}, ErrInvalid
			}
			if p.data[p.offset] == 'e' {
				p.offset++
				break
			}
			key, err := p.parseString()
			if err != nil {
				return torrentBValue{}, err
			}
			if last != nil && bytes.Compare(last, key) >= 0 {
				return torrentBValue{}, ErrInvalid
			}
			last = key
			item, err := p.parse(depth + 1)
			if err != nil {
				return torrentBValue{}, err
			}
			v.dict[string(key)] = item
		}
	default:
		data, err := p.parseString()
		if err != nil {
			return torrentBValue{}, err
		}
		v.kind = 's'
		v.str = data
	}
	v.end = p.offset
	return v, nil
}
func (p *torrentParser) parseString() ([]byte, error) {
	if p.offset >= len(p.data) {
		return nil, ErrInvalid
	}
	start := p.offset
	for p.offset < len(p.data) && p.data[p.offset] >= '0' && p.data[p.offset] <= '9' {
		p.offset++
	}
	if start == p.offset || p.offset >= len(p.data) || p.data[p.offset] != ':' ||
		p.offset-start > 1 && p.data[start] == '0' {
		return nil, ErrInvalid
	}
	n, err := strconv.ParseUint(string(p.data[start:p.offset]), 10, 64)
	if err != nil {
		return nil, ErrInvalid
	}
	p.offset++
	if n > uint64(len(p.data)-p.offset) {
		return nil, ErrInvalid
	}
	s := p.data[p.offset : p.offset+int(n)]
	p.offset += int(n)
	return s, nil
}

// ParseTorrentV1SingleFile accepts canonical bencoding and rejects hybrid/v2
// torrents, multifile layouts, unsafe filenames, oversized metadata and
// invalid piece counts. The SHA-1 infohash is over the EXACT bencoded info
// value, not over reconstructed or reordered dictionary fields.
func ParseTorrentV1SingleFile(data []byte) (TorrentV1SingleFile, error) {
	var out TorrentV1SingleFile
	if len(data) == 0 || int64(len(data)) > MaxTorrentMetadataBytes {
		return out, ErrInvalid
	}
	p := torrentParser{data: data}
	root, err := p.parse(0)
	if err != nil || p.offset != len(data) || root.kind != 'd' {
		return out, ErrInvalid
	}
	info, ok := root.dict["info"]
	if !ok || info.kind != 'd' {
		return out, ErrInvalid
	}
	if _, bad := info.dict["files"]; bad {
		return out, ErrInvalid
	}
	if _, bad := info.dict["file tree"]; bad {
		return out, ErrInvalid
	}
	if _, bad := info.dict["meta version"]; bad {
		return out, ErrInvalid
	}
	length, ok := info.dict["length"]
	if !ok || length.kind != 'i' || length.num <= 0 || length.num > MaxTorrentV1FileBytes {
		return out, ErrInvalid
	}
	pieceLength, ok := info.dict["piece length"]
	if !ok || pieceLength.kind != 'i' || pieceLength.num < 16<<10 ||
		pieceLength.num > 64<<20 || pieceLength.num&(pieceLength.num-1) != 0 {
		return out, ErrInvalid
	}
	name, ok := info.dict["name"]
	if !ok || name.kind != 's' || !validTorrentName(name.str) {
		return out, ErrInvalid
	}
	pieces, ok := info.dict["pieces"]
	if !ok || pieces.kind != 's' || len(pieces.str) == 0 || len(pieces.str)%sha1.Size != 0 {
		return out, ErrInvalid
	}
	count := 1 + (length.num-1)/pieceLength.num
	if count > MaxTorrentV1Pieces || count != int64(len(pieces.str)/sha1.Size) {
		return out, ErrInvalid
	}
	out.Name = string(name.str)
	out.Length = length.num
	out.PieceLength = pieceLength.num
	out.PieceHashes = make([][20]byte, int(count))
	for i := range out.PieceHashes {
		copy(out.PieceHashes[i][:], pieces.str[i*sha1.Size:(i+1)*sha1.Size])
	}
	sum := sha1.Sum(data[info.start:info.end])
	out.InfoHash = hex.EncodeToString(sum[:])
	return out, nil
}
func validTorrentName(s []byte) bool {
	if !utf8.Valid(s) || len(s) == 0 || len(s) > 255 {
		return false
	}
	value := string(s)
	if value == "." || value == ".." || strings.ContainsAny(value, "/\\\x00\r\n:") {
		return false
	}
	if strings.HasSuffix(value, " ") || strings.HasSuffix(value, ".") {
		return false
	}
	return true
}
func ReadTorrentV1SingleFile(file string) (TorrentV1SingleFile, error) {
	st, err := os.Lstat(file)
	if err != nil {
		return TorrentV1SingleFile{}, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > MaxTorrentMetadataBytes {
		return TorrentV1SingleFile{}, ErrInvalid
	}
	f, err := os.Open(file)
	if err != nil {
		return TorrentV1SingleFile{}, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		_ = f.Close()
		return TorrentV1SingleFile{}, ErrInvalid
	}
	b, readErr := io.ReadAll(io.LimitReader(f, MaxTorrentMetadataBytes+1))
	closeErr := f.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return TorrentV1SingleFile{}, err
	}
	if int64(len(b)) != st.Size() {
		return TorrentV1SingleFile{}, ErrCorrupt
	}
	return ParseTorrentV1SingleFile(b)
}

// VerifyTorrentV1Piece streams exactly one global file piece via ReaderAt.
// It checks the *torrent* SHA-1 only. It does not derive a trusted SHA-256
// or authorize uploading/committing a cloud object.
func VerifyTorrentV1Piece(ctx context.Context, t TorrentV1SingleFile, index int, src io.ReaderAt) error {
	if src == nil || index < 0 || t.PieceLength < 16<<10 || t.PieceLength > 64<<20 ||
		t.PieceLength&(t.PieceLength-1) != 0 || t.Length <= 0 ||
		t.Length > MaxTorrentV1FileBytes ||
		int64(len(t.PieceHashes)) != 1+(t.Length-1)/t.PieceLength ||
		index >= len(t.PieceHashes) {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	offset := int64(index) * t.PieceLength
	size := t.PieceLength
	if size > t.Length-offset {
		size = t.Length - offset
	}
	hasher := sha1.New()
	source := io.NewSectionReader(src, offset, size)
	buf := make([]byte, 128<<10)
	for written := int64(0); written < size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := source.Read(buf[:min(int64(len(buf)), size-written)])
		if n > 0 {
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return ErrCorrupt
			}
			return err
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
	if subtle.ConstantTimeCompare(hasher.Sum(nil), t.PieceHashes[index][:]) != 1 {
		return ErrUnverified
	}
	return nil
}
func VerifyTorrentV1LocalFile(ctx context.Context, t TorrentV1SingleFile, file string) (int, error) {
	if t.Length <= 0 || t.PieceLength <= 0 || len(t.PieceHashes) == 0 {
		return 0, ErrInvalid
	}
	info, err := os.Lstat(file)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() || info.Size() != t.Length {
		return 0, ErrInvalid
	}
	f, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = f.Close()
		return 0, ErrInvalid
	}
	defer f.Close()
	for i := range t.PieceHashes {
		if err := VerifyTorrentV1Piece(ctx, t, i, f); err != nil {
			return i, fmt.Errorf("torrent piece %d: %w", i, err)
		}
	}
	return len(t.PieceHashes), nil
}
