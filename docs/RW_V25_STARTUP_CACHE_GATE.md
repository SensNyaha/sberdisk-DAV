# v25 — enforce durable, separately mounted rclone VFS cache at startup

## Problem

The SDK journal gate rejects ephemeral overlayfs/tmpfs storage.
But the experimental `sberdisk_rw_test` backend previously only
required `journal_dir` at initialization. A safe journal coupled
with an **ephemeral** rclone `--cache-dir` can lose the pending
1 MiB data after container recreation, making recovery impossible.
v18 also demonstrated that immediate
`--vfs-write-back=0s` follows a less reliable reload path.

## Fail-closed correction

The experimental RW backend now requires two explicit INI options:

```ini
[sberdisk_rw_test]
type = sberdisk_rw_test
token_file = /run/sberdisk/token.json
sandbox_root = /_go_sberdisk_rwtest_FRESH_UNIQUE
journal_dir = /persist/rw-journal
vfs_cache_dir = /persist/vfs-cache
```

Initialization calls `InspectRWStorage` on BOTH dirs before
constructing any cloud client. It rejects:
- absent/nonabsolute/insecure dirs, directory symlinks
- overlayfs, tmpfs, ramfs, which are unsafe for restart continuity
- journal=cache or either directory nested within the other
- unknown or malformed journal entries
- a configured `vfs_cache_dir` not exactly matching rclone's
  **actual** `--cache-dir` resolved through `config.GetCacheDir`

Example invocation (NOT run against cloud):

```sh
rclone mount sberdisk_rw_test: /mnt/sberdisk-test \
  --cache-dir /persist/vfs-cache \
  --vfs-cache-mode=writes --vfs-write-back=5s \
  --config /etc/rclone/rclone.conf
```

**This is still a sandbox-only experimental backend.** Do not
point it at the user's live production mount. Do not store
databases or writable application state on it.

The filesystem-type checks disallow known ephemeral storage
but CANNOT prove physical persistence, Docker volume bind
configuration, crash atomicity, fsync semantics of remote
host filesystems, or survival of full host power loss.
A separate operator inspection of Docker volume mounts and
off-host backup is still mandatory.

Actual FUSE writeback 5s passed in v18/v22. Zero-delay
writeback is NOT accepted. The SDK quarantine remains fail-closed
and will not automatically retry an uncertain upload.
Separate tests demonstrate missing cache, overlap, missing
path, and mismatch vs actual rclone cache config all fail.
