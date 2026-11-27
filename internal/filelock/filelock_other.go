//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package filelock

import (
	"errors"
	"os"
)

func privateMode(info os.FileInfo) bool { return info.Mode().Perm()&0077 == 0 }
func acquire(*os.File) error            { return errors.New("file locking unsupported on this OS") }
func release(*os.File) error            { return nil }
