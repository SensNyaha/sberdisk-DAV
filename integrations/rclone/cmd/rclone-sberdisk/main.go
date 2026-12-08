// Custom rclone build with SberDisk + local filesystem support.
// Imports only the requested commands to reduce module size.
package main

import (
	_ "github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/cmd"
	_ "github.com/rclone/rclone/cmd/config"
	_ "github.com/rclone/rclone/cmd/copy"
	_ "github.com/rclone/rclone/cmd/lsf"
	_ "github.com/rclone/rclone/cmd/mount"
	_ "github.com/rclone/rclone/cmd/version"
)

func main() { cmd.Main() }
