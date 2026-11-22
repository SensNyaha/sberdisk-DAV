package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
)

func main() {
	mode := flag.String("mode", "", "write or verify")
	target := flag.String("target", "", "path")
	flag.Parse()
	if *target == "" {
		panic("missing target")
	}
	f, err := os.OpenFile(*target, os.O_RDWR, 0600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	patch := []byte("v90-DIRTY-RESTART-OK")
	const offset int64 = 137
	switch *mode {
	case "write":
		n, err := f.WriteAt(patch, offset)
		if err != nil || n != len(patch) {
			panic(fmt.Sprintf("write n=%d %v", n, err))
		}
		fmt.Println("V90_DIRTY_WRITE_ACKNOWLEDGED_WITHOUT_FSYNC")
	case "verify":
		have := make([]byte, len(patch))
		n, err := f.ReadAt(have, offset)
		if err != nil || n != len(patch) || !bytes.Equal(have, patch) {
			panic(fmt.Sprintf("read n=%d err=%v bytes-mismatch=%v", n, err, !bytes.Equal(have, patch)))
		}
		if err := f.Sync(); err != nil {
			panic(err)
		}
		fmt.Println("V90_DIRTY_JOURNAL_READBACK_AFTER_KILL_PASS")
	default:
		panic("invalid mode")
	}
}
