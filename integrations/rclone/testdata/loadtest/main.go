//go:build linux

// Read-only, bounded FUSE load generator. No filenames, content or hashes logged.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type file struct {
	path string
	size int64
}
type sample struct {
	bytes    int64
	duration time.Duration
	failed   bool
}
type report struct {
	Phase                string  `json:"phase"`
	BallastMiB           int     `json:"ballast_mib"`
	Workers              int     `json:"workers"`
	Operations           int     `json:"operations"`
	Successful           int     `json:"successful"`
	Errors               int     `json:"errors"`
	TotalBytes           int64   `json:"bytes"`
	DurationSec          float64 `json:"seconds"`
	ThroughputMiBS       float64 `json:"mib_per_sec"`
	P50ms                float64 `json:"p50_ms"`
	P95ms                float64 `json:"p95_ms"`
	Maxms                float64 `json:"max_ms"`
	FileBytes            int64   `json:"file_bytes"`
	CgroupMemoryPeakMiB  float64 `json:"memory_peak_mib"`
	CgroupMemoryLimitMiB float64 `json:"memory_limit_mib"`
	CgroupCPUQuota       string  `json:"cpu_quota"`
}

func number(name string) int64 {
	var n int64
	b, e := os.ReadFile(name)
	if e == nil {
		fmt.Sscan(string(b), &n)
	}
	return n
}
func choose(root string, small bool) (file, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return file{}, err
	}
	all := []file{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		st, er := e.Info()
		if er == nil && st.Size() > 0 {
			all = append(all, file{filepath.Join(root, e.Name()), st.Size()})
		}
	}
	if len(all) == 0 {
		return file{}, fmt.Errorf("no regular files")
	}
	sort.Slice(all, func(i, j int) bool { return all[i].size < all[j].size })
	if small {
		return all[0], nil
	}
	return all[len(all)-1], nil
}
func percent(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sort.Float64s(vals)
	return vals[int(float64(len(vals)-1)*p+0.999999)]
}
func execute(f file, mode string, ordinal int, block int64) sample {
	start := time.Now()
	fd, err := os.Open(f.path)
	if err != nil {
		return sample{duration: time.Since(start), failed: true}
	}
	defer fd.Close()
	count := block
	if mode == "full" {
		count = f.size
	}
	if count > f.size {
		count = f.size
	}
	if count <= 0 {
		return sample{duration: time.Since(start), failed: true}
	}
	var offset int64
	if mode != "full" {
		slots := (f.size-count)/(1024*1024) + 1
		if mode == "seq" {
			offset = int64(ordinal*int(count/(1024*1024))%int(slots)) * (1024 * 1024)
		}
		if mode == "rand" {
			var n [8]byte
			binary.LittleEndian.PutUint64(n[:], uint64(ordinal*271828+314159))
			digest := sha256.Sum256(n[:])
			offset = int64(binary.LittleEndian.Uint64(digest[:8])%uint64(slots)) * (1024 * 1024)
		}
	}
	b := make([]byte, 256*1024)
	var got int64
	for got < count {
		need := int64(len(b))
		if count-got < need {
			need = count - got
		}
		n, e := fd.ReadAt(b[:int(need)], offset+got)
		got += int64(n)
		if (e != nil && e != io.EOF) || int64(n) != need {
			return sample{duration: time.Since(start), bytes: got, failed: true}
		}
	}
	return sample{duration: time.Since(start), bytes: got}
}
func main() {
	root := flag.String("root", "/mnt/sberdisk", "mount")
	mode := flag.String("mode", "seq", "full|seq|rand")
	workers := flag.Int("workers", 1, "parallel clients")
	loops := flag.Int("loops", 3, "operations per client")
	size := flag.Int64("mib", 8, "MiB per operation")
	seed := flag.Int("seed", 0, "deterministic offset seed for repeatability")
	ballastMiB := flag.Int("ballast-mib", 0, "touched RAM ballast for 2 GiB pressure test")
	flag.Parse()
	if *workers < 1 || *workers > 16 || *loops < 1 || *loops > 40 || *size < 1 || *size > 128 || *ballastMiB < 0 || *ballastMiB > 1536 || (*mode != "full" && *mode != "seq" && *mode != "rand") {
		os.Exit(2)
	}
	f, err := choose(*root, *mode == "full")
	if err != nil {
		fmt.Println("NO_REGULAR_FILES")
		os.Exit(2)
	}
	block := *size * 1048576
	if *mode != "full" && f.size < block {
		fmt.Println("FILE_TOO_SMALL")
		os.Exit(2)
	}
	// Touch each page, not just a virtual allocation. Hold it live until
	// after I/O so cgroup memory pressure is real and measurable.
	ballast := make([]byte, *ballastMiB*1048576)
	for i := 0; i < len(ballast); i += 4096 {
		ballast[i] = byte(i)
	}
	samples := make(chan sample, *workers**loops)
	var wg sync.WaitGroup
	var maxMem atomic.Int64
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				v := number("/sys/fs/cgroup/memory.current")
				for {
					old := maxMem.Load()
					if v <= old || maxMem.CompareAndSwap(old, v) {
						break
					}
				}
			}
		}
	}()
	start := time.Now()
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < *loops; i++ {
				samples <- execute(f, *mode, worker**loops+i+*seed, block)
			}
		}(w)
	}
	wg.Wait()
	close(samples)
	close(done)
	elapsed := time.Since(start)
	r := report{Phase: *mode, BallastMiB: *ballastMiB, Workers: *workers, Operations: *workers * *loops, FileBytes: f.size, DurationSec: elapsed.Seconds(), CgroupMemoryPeakMiB: float64(maxMem.Load()) / 1048576, CgroupMemoryLimitMiB: float64(number("/sys/fs/cgroup/memory.max")) / 1048576}
	cpu, _ := os.ReadFile("/sys/fs/cgroup/cpu.max")
	r.CgroupCPUQuota = strings.TrimSpace(string(cpu))
	lat := make([]float64, 0, r.Operations)
	for s := range samples {
		r.TotalBytes += s.bytes
		if s.failed {
			r.Errors++
		} else {
			r.Successful++
		}
		lat = append(lat, float64(s.duration.Microseconds())/1000)
	}
	r.ThroughputMiBS = float64(r.TotalBytes) / 1048576 / elapsed.Seconds()
	r.P50ms = percent(lat, .5)
	r.P95ms = percent(lat, .95)
	r.Maxms = percent(lat, 1)
	runtime.KeepAlive(ballast)
	output, _ := json.Marshal(r)
	fmt.Println(string(output))
	if r.Errors != 0 {
		os.Exit(1)
	}
}
