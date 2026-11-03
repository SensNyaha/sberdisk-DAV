//go:build linux

package chunkfs

import "syscall"

func freeFilesystemBytes(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	if st.Bsize <= 0 {
		return 0, ErrBudget
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}
