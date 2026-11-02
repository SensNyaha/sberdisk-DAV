package chunkmerge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Manifest is small local persistent metadata (NOT the media itself).
// Parts may have gaps while a torrent is being downloaded. Source cloud
// chunks are never deleted by a manifest mutation.
type Manifest struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Parts   []Part `json:"parts"`
}

func (m Manifest) Validate() error {
	if m.Version != 1 || m.Name == "" || strings.ContainsAny(m.Name, "/\\\x00\r\n") || m.Name == "." || m.Name == ".." || m.Size <= 0 {
		return ErrInvalid
	}
	if len(m.Parts) == 0 {
		return nil
	}
	orderedParts, e := ordered(m.Parts)
	if e != nil {
		return e
	}
	ids := make(map[string]struct{}, len(orderedParts))
	for _, p := range orderedParts {
		if p.Offset > m.Size || p.Size > m.Size-p.Offset {
			return ErrInvalid
		}
		if _, exists := ids[p.ID]; exists {
			return ErrInvalid // same cloud object cannot supply multiple byte ranges
		}
		ids[p.ID] = struct{}{}
	}
	return nil
}

// ReplaceGroup swaps a fully verified group for its independently verified
// aggregate; rejected if inputs are not exactly the current manifest state.
// Persisting the resulting manifest uses SaveAtomic. No deletions are made.
func (m *Manifest) ReplaceGroup(g Group, merged Part) error {
	if m == nil {
		return ErrInvalid
	}
	if e := m.Validate(); e != nil {
		return e
	}
	if !merged.Verified || merged.Offset != g.Offset || merged.Size != g.Size || merged.Level < 1 {
		return ErrInvalid
	}
	if _, e := ordered([]Part{merged}); e != nil {
		return e
	}
	expected, e := PlanFinalAt(g.Parts, g.Offset, g.Size)
	if e != nil {
		return e
	}
	current := make(map[string]Part, len(m.Parts))
	for _, p := range m.Parts {
		current[p.ID] = p
	}
	if _, exists := current[merged.ID]; exists {
		return fmt.Errorf("%w: output object already belongs to manifest", ErrInvalid)
	}
	for _, p := range expected.Parts {
		seen, ok := current[p.ID]
		if !ok || seen != p {
			return fmt.Errorf("%w: group was already changed", ErrInvalid)
		}
		if merged.Level <= p.Level {
			return ErrInvalid
		}
	}
	output := make([]Part, 0, len(m.Parts)-len(g.Parts)+1)
	for _, p := range m.Parts {
		if _, exists := currentGroupID(expected.Parts, p.ID); exists {
			continue
		}
		output = append(output, p)
	}
	output = append(output, merged)
	sort.Slice(output, func(i, j int) bool { return output[i].Offset < output[j].Offset })
	candidate := Manifest{Version: m.Version, Name: m.Name, Size: m.Size, Parts: output}
	if e := candidate.Validate(); e != nil {
		return e
	}
	*m = candidate
	return nil
}
func currentGroupID(parts []Part, id string) (Part, bool) {
	for _, p := range parts {
		if p.ID == id {
			return p, true
		}
	}
	return Part{}, false
}

// SaveAtomic fsyncs a small local JSON manifest before publishing its path.
// The temporary file lives in the same directory; no media bytes are cached.
func SaveAtomic(file string, m Manifest) error {
	if e := m.Validate(); e != nil {
		return e
	}
	dir := filepath.Dir(file)
	info, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalid
	}
	data, e := json.MarshalIndent(m, "", "  ")
	if e != nil {
		return e
	}
	if len(data) > 8<<20 {
		return errors.New("manifest exceeds 8 MiB bound")
	}
	temp, e := os.CreateTemp(dir, ".chunkmerge-manifest-*")
	if e != nil {
		return e
	}
	tmp := temp.Name()
	defer os.Remove(tmp)
	if e = temp.Chmod(0600); e != nil {
		temp.Close()
		return e
	}
	_, writeErr := temp.Write(append(data, '\n'))
	if writeErr == nil {
		writeErr = temp.Sync()
	}
	closeErr := temp.Close()
	if writeErr != nil || closeErr != nil {
		return errors.Join(writeErr, closeErr)
	}
	if e = os.Rename(tmp, file); e != nil {
		return e
	}
	fd, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer fd.Close()
	return fd.Sync()
}
func Load(file string) (Manifest, error) {
	var m Manifest
	linkInfo, e := os.Lstat(file)
	if e != nil {
		return m, e
	}
	if !linkInfo.Mode().IsRegular() || linkInfo.Mode()&os.ModeSymlink != 0 {
		return m, ErrInvalid
	}
	f, e := os.Open(file)
	if e != nil {
		return m, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return m, e
	}
	if !os.SameFile(linkInfo, info) || !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return m, ErrInvalid
	}
	dec := json.NewDecoder(io.LimitReader(f, (8<<20)+1))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&m); e != nil {
		return Manifest{}, e
	}
	var extra any
	if e = dec.Decode(&extra); e != io.EOF {
		return Manifest{}, ErrInvalid
	}
	if e = m.Validate(); e != nil {
		return Manifest{}, e
	}
	return m, nil
}
