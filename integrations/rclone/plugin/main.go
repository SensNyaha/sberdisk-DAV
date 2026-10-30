// Build only with the pinned Go toolchain and rclone version.
// PRODUCTION read-only SberDisk plugin; mock RW is in a separate build.
package main

import _ "example.com/go-sberdisk-rclone/backend"
