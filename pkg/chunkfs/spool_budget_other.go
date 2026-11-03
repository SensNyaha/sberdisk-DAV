//go:build !linux

package chunkfs

// Linux production enforces the actual available device bytes. Other
// platforms can build/test SDK clients but cannot mount the Linux FUSE VFS.
func freeFilesystemBytes(string) (uint64, error) { return ^uint64(0), nil }
