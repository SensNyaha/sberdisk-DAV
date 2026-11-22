// v91_tree_probe runs plain POSIX operations through real kernel FUSE.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const sizeA = 2*1024*1024 + 31
const sizeB = 1536*1024 + 19

func pattern(i int) []byte {
	p := make([]byte, 4096)
	for j := range p {
		p[j] = byte((j*29 + i*127 + i/5) & 255)
	}
	return p
}
func need(err error) {
	if err != nil {
		panic(err)
	}
}
func verifyFile(path string, expected []byte) {
	f, err := os.Open(path)
	need(err)
	defer f.Close()
	st, err := f.Stat()
	need(err)
	if st.Size() != int64(len(expected)) {
		panic(fmt.Sprintf("%s wrong size %d", path, st.Size()))
	}
	got, err := io.ReadAll(f)
	need(err)
	if !bytes.Equal(got, expected) {
		panic(fmt.Sprintf("%s bytes differ", path))
	}
}
func expectedA() []byte {
	p := make([]byte, sizeA)
	for i := 0; i < 15; i++ {
		copy(p[i*131072+50:], pattern(i))
	}
	return p
}
func expectedB() []byte {
	p := make([]byte, sizeB)
	for i := 0; i < 8; i++ {
		copy(p[i*181043+101:], pattern(100+i))
	}
	return p
}
func main() {
	base := flag.String("root", "", "FUSE directory")
	mode := flag.String("mode", "write", "write/verify/edit/final/crashwrite/crashverify")
	flag.Parse()
	if *base == "" {
		panic("need -root")
	}
	a := filepath.Join(*base, "Release", "Season 01", "episode1.part")
	b := filepath.Join(*base, "Release", "Season 01", "episode2.part")
	moved := filepath.Join(*base, "Release", "episode1.mkv")
	finalB := filepath.Join(*base, "Release", "Season Final", "episode2.part")
	switch *mode {
	case "write":
		need(os.MkdirAll(filepath.Dir(a), 0700))
		f, err := os.OpenFile(a, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		need(err)
		need(f.Truncate(sizeA))
		for i := 14; i >= 0; i-- {
			p := pattern(i)
			n, e := f.WriteAt(p, int64(i*131072+50))
			if e != nil || n != len(p) {
				panic(fmt.Sprintf("A WriteAt: %d %v", n, e))
			}
		}
		need(f.Sync())
		need(f.Close())
		f, err = os.OpenFile(b, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		need(err)
		need(f.Truncate(sizeB))
		for i := 7; i >= 0; i-- {
			p := pattern(100 + i)
			n, e := f.WriteAt(p, int64(i*181043+101))
			if e != nil || n != len(p) {
				panic(fmt.Sprintf("B WriteAt: %d %v", n, e))
			}
		}
		need(f.Sync())
		need(f.Close())
		verifyFile(a, expectedA())
		verifyFile(b, expectedB())
		fmt.Println("V91_CREATE_NESTED_MULTIFILE_RANDOM_WRITE_PASS")
	case "verify":
		verifyFile(a, expectedA())
		verifyFile(b, expectedB())
		fmt.Println("V91_MULTIFILE_RESTART_READBACK_PASS")
	case "edit":
		need(os.Rename(a, moved))
		need(os.Rename(filepath.Join(*base, "Release", "Season 01"), filepath.Join(*base, "Release", "Season Final")))
		need(os.Truncate(moved, 123456))
		need(os.Truncate(moved, sizeA))
		p := expectedA()
		copy(p[123456:], make([]byte, len(p)-123456))
		verifyFile(moved, p)
		verifyFile(finalB, expectedB())
		need(os.Remove(finalB))
		if _, err := os.Stat(finalB); !errors.Is(err, os.ErrNotExist) {
			panic("deleted file still visible")
		}
		need(os.Remove(filepath.Join(*base, "Release", "Season Final")))
		fmt.Println("V91_CROSSDIR_RENAME_DIR_RENAME_TRUNCATE_UNLINK_RMDIR_PASS")
	case "final":
		p := expectedA()
		copy(p[123456:], make([]byte, len(p)-123456))
		verifyFile(moved, p)
		if _, err := os.Stat(b); !errors.Is(err, os.ErrNotExist) {
			panic("old path resurrected")
		}
		if _, err := os.Stat(finalB); !errors.Is(err, os.ErrNotExist) {
			panic("removed target resurrected")
		}
		if _, err := os.Stat(filepath.Dir(finalB)); !errors.Is(err, os.ErrNotExist) {
			panic("removed directory resurrected")
		}
		fmt.Println("V91_PERSISTENT_NAMESPACE_RESTART_PASS")
	case "crashwrite":
		f, err := os.OpenFile(moved, os.O_RDWR, 0600)
		need(err)
		n, err := f.WriteAt([]byte("DIRTY-V91"), 777)
		if err != nil || n != 9 {
			panic(fmt.Sprintf("crash write %d %v", n, err))
		}
		need(f.Close())
		fmt.Println("V91_MULTIFILE_ACK_DIRTY_WRITE_NO_FSYNC_PASS")
	case "crashverify":
		f, err := os.OpenFile(moved, os.O_RDWR, 0600)
		need(err)
		got := make([]byte, 9)
		n, err := f.ReadAt(got, 777)
		if err != nil || n != 9 || string(got) != "DIRTY-V91" {
			panic(fmt.Sprintf("crash read %d %v %q", n, err, got))
		}
		need(f.Sync())
		need(f.Close())
		fmt.Println("V91_MULTIFILE_DIRTY_RECOVERY_PASS")
	default:
		panic("invalid mode")
	}
}
