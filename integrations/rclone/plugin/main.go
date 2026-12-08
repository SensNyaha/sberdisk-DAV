// Build only with the pinned Go toolchain and rclone version.
// PRODUCTION read-only SberDisk plugin; mock RW is in a separate build.
package main

import _ "github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
