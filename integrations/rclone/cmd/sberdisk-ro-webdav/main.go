// Standalone SberDisk read-only gateway: native rclone WebDAV server.
// Experimental sberdisk_rw_test backend is NOT linked in this executable.
// Operators must use --htpasswd and --read-only in the guarded launcher.
package main

import (
	_ "github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/cmd"
	_ "github.com/rclone/rclone/cmd/serve/webdav"
	_ "github.com/rclone/rclone/cmd/version"
)

func main() { cmd.Main() }
