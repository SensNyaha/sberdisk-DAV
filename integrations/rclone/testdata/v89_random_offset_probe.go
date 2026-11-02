// v89_random_offset_probe simulates a torrent client's out-of-order,
// positional writes through an actual FUSE mount. It never contacts peers.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"time"
)

const (
	blockSize  = 128 * 1024
	blockCount = 64
	totalSize  = blockSize * blockCount
)

func block(index int) []byte {
	b := make([]byte, blockSize)
	for j := range b {
		b[j] = byte((index*131 + j*17 + j/251) & 255)
	}
	return b
}

func verify(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() != totalSize {
		return fmt.Errorf("size=%d expected=%d", st.Size(), totalSize)
	}
	b := make([]byte, blockSize)
	for i := 0; i < blockCount; i++ {
		if _, err := io.ReadFull(f, b); err != nil {
			return err
		}
		if !bytes.Equal(b, block(i)) {
			return fmt.Errorf("mismatch at block %d", i)
		}
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || !errors.Is(err, io.EOF) {
		return fmt.Errorf("extra bytes n=%d err=%v", n, err)
	}
	fmt.Println("V89_INDEPENDENT_BACKEND_READBACK_PASS")
	return nil
}

func write(path string, hold time.Duration) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, index := range rand.New(rand.NewSource(20261102)).Perm(blockCount) {
		data := block(index)
		n, err := f.WriteAt(data, int64(index*blockSize))
		if err != nil {
			return fmt.Errorf("WriteAt block %d: %w", index, err)
		}
		if n != len(data) {
			return fmt.Errorf("short write at block %d: %d", index, n)
		}
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	fmt.Println("V89_ALL_RANDOM_PIECES_WRITTEN_FD_OPEN")
	if hold > 0 {
		time.Sleep(hold)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	fmt.Println("V89_RANDOM_WRITE_FD_CLOSED")
	return nil
}

func main() {
	mode := flag.String("mode", "write", "write or verify")
	target := flag.String("target", "", "file path within isolated test fixture")
	hold := flag.Duration("hold", 0, "hold file open after all writes")
	flag.Parse()
	if *target == "" {
		fmt.Fprintln(os.Stderr, "missing -target")
		os.Exit(2)
	}
	var err error
	switch *mode {
	case "write":
		err = write(*target, *hold)
	case "verify":
		err = verify(*target)
	default:
		err = fmt.Errorf("invalid mode %q", *mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "V89_PROBE_ERROR:", err)
		os.Exit(1)
	}
}
