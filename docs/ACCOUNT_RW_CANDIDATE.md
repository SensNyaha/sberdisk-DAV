# SberDisk account RW mount

## Current VPS observation

On 2026-12-18 21:17 UTC, the VPS had this plugin active at `/mnt/sberdisk`
through the `90-account-rw.conf` systemd drop-in. `findmnt` reported
`fuse.rclone rw`; the service used the matched 1.1.0 host/plugin revision,
full VFS cache, `--vfs-write-back 2s`, one transfer and `--bwlimit 2M`. A
GET-only directory listing succeeded under `sberdav`. This records observed
state; it does not mean the account-wide RW acceptance checklist below is
complete. Do not copy this active mount's config or cache into another test.
The separate torrent ChunkFUSE mount remains an isolated sandbox.

The Linux rclone plugin included starting with 1.1.0 is registered as `sberdisk_rw`. It reads and
mutates the same account namespace. It is not a switch for the stable
read-only `sberdisk` plugin, and it does not widen `sberdisk_rw_test`.

Do not replace an existing mount before the acceptance checks below pass.
Use a matched rclone host and plugin build, a dedicated account credential,
and a separate private, persistent journal and VFS cache. Never reuse
the sandbox cache or journal or rotate a credential into another account.

```ini
[account-rw]
type = sberdisk_rw
account_rw = true
token_file = /run/sberdav-credentials/token.json
journal_dir = /var/lib/sberdav-account-rw/journal
vfs_cache_dir = /var/lib/sberdav-account-rw/cache
replace_with_backup = false
```

Load only the archive's plugins-rw-account directory using RCLONE_PLUGIN_PATH. The stage-rw subcommand of scripts/package_offline_rc.py verifies the archive SHA-256 and installs just the matched host, account plugin and inspector into a new revision directory, without activating it. Keep the prior host/plugin pair for rollback.

With a matching plugin host and those directories provisioned on durable
storage with mode 0700, a staging mount uses:

```sh
rclone mount account-rw: /mnt/sberdisk-account-stage \
  --config /etc/sberdav/account-rw.conf \
  --cache-dir /var/lib/sberdav-account-rw/cache \
  --vfs-cache-mode full --vfs-cache-min-free-space 2Gi \
  --retries 1 --low-level-retries 1
```

- The account root cannot be deleted. Deleting a file sends it to the
  provider trash; removing a nonempty directory is refused.
- With `replace_with_backup = false` writes are create-only. With
  `replace_with_backup = true` a replacement is **not atomic**: a separate
  recoverable transaction retains the previous file as a visible backup.
  Do not auto-retry a failed replacement or delete its journal.
- Directory moves and cross-directory rename+move are not advertised as
  atomic operations. Use a copy with independent verification before
  removing an original, and do not assume POSIX filesystem semantics.
- Do not retry an ambiguous upload. Keep the cache and journal until the
  file is verified against the provider by ID, size and digest.

## Acceptance before replacing the stable mount

1. Confirm the plugin loads in the matched Linux rclone host. From one stage
   mount, list existing files and read one independently. Create uniquely
   named test objects at the root and in two different directories. Download
   through a fresh independent read-only client and compare SHA-256.
2. On only owned test objects, exercise rename, move between directories,
   soft-delete, empty-directory removal and replacement with backup.
3. Interrupt an upload, cold restart with the same cache and journal and
   verify that unresolved writes are not replayed. Test replacement recovery,
   credential renewal for the same account, disk pressure and a real torrent.
4. Save the original unit and config. Switch the stable path only after
   the stage passes; on failure restore the original read-only unit without
   clearing dirty cache or the journal.
