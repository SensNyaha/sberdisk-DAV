package main

import (
	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backendrw"
	"github.com/rclone/rclone/fs"
)

func init() {
	fs.Register(&fs.RegInfo{
		Name:        "sberdisk_rw",
		Description: "SberDisk account read/write candidate (explicit opt-in)",
		NewFs:       backendrw.NewAccountFs,
		Options: []fs.Option{
			{Name: "account_rw", Default: false, Help: "Explicitly allow changes across the account"},
			{Name: "token_file", Required: true, Help: "Account credential file"},
			{Name: "journal_dir", Required: true, Help: "Dedicated persistent private account journal"},
			{Name: "vfs_cache_dir", Required: true, Help: "Dedicated persistent private cache; must match --cache-dir"},
			{Name: "replace_with_backup", Default: false, Help: "Non-atomic replacement; keeps the old file as a backup", Advanced: true},
		},
	})
}
