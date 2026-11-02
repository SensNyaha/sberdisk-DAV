//go:build !linux && !windows

package chunkmerge

import (
	"errors"
	"os"
)

func manifestLockPrivateDir(os.FileInfo) bool  { return false }
func manifestLockPrivateFile(os.FileInfo) bool { return false }
func lockManifestFile(*os.File) error          { return errors.New("manifest locking unsupported on this OS") }
func unlockManifestFile(*os.File) error        { return nil }
