//go:build linux && sberdisk_offline_lab

// Linux-only offline FUSE mount command. Importing this package doesn't
// alter the normal RO SberDisk backend; it registers a test-only type.
package main

import (
	_ "github.com/SensNyaha/sberdisk-DAV/integrations/rclone/fuselab"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/cmd"
	_ "github.com/rclone/rclone/cmd/mount"
)

func main() { cmd.Main() }
