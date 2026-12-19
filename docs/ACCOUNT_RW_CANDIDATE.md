# SberDisk account RW mount

## Latest verified VPS state: 2026-12-19

The production mount at /mnt/sberdisk is the matched Linux rclone account
plugin, sberdisk_rw, and findmnt reports fuse.rclone rw. It uses a 512 MiB
full VFS cache, 2 s write-back, one transfer and an explicit --bwlimit 8M.
The rate cap was raised from 2M after a real qBittorrent test saturated both
values. The previous systemd drop-in is retained in a root-only rollback copy.
Only the bandwidth flag changed; the service restarted successfully and a
service-user account listing passed.

The 8M test used a fresh test root, isolated cache and journal, and a
loopback-only Range webseed. qBittorrent wrote a 2.28 GB single-file torrent
to the account-RW mount; rclone uploaded it at the configured 8 MiB/s cap. A
separate cacheless full GET matched the source size and SHA-256. The owned
test object was selectively purged and GET-confirmed absent. Exact IDs, paths,
tokens and hashes are kept in ignored private test evidence, not in this
document.

This is live evidence for the single-file account-RW happy path. It does not
complete acceptance of all mutations or recovery cases. Do not copy the
production mount's config, cache or journal into a test.

## Plugin behavior and operational boundaries

The Linux rclone account plugin is registered as sberdisk_rw. It reads and
mutates the account namespace. It is not the read-only sberdisk plugin and
does not widen sberdisk_rw_test.

The account root cannot be deleted. File deletion moves an object to provider
Trash; removing a nonempty directory is refused. Writes are create-only when
replace_with_backup is false. When replacement is enabled, it is non-atomic:
a recoverable transaction retains the previous file as a visible backup.
Directory moves and cross-directory rename are not advertised as atomic. Do
not retry an ambiguous upload; keep its cache and journal until the provider
object is independently verified by ID, size and digest.

Errors from account-RW mkdir, rmdir, copy, move/rename and remove are marked
non-retryable at both rclone retry levels. If a command reports an error, use
GET-only reconciliation before starting a new command; the provider may have
applied the POST even when its response was lost.

For account-root test objects, the SDK now has PurgeAccountTrashedOwned and
GET-only recovery methods. They require a private account-root journal, an
exact pre-delete ownership receipt, and a path below one validated dedicated
test root. A purge sends at most one exact-ID POST. Unknown outcomes stay
quarantined and are reconciled with GETs; they are never replayed.

## Example isolated account-RW configuration

Use a matched rclone host/plugin build, dedicated account credentials, and
separate private persistent journal and VFS-cache directories. Never reuse
the sandbox cache or journal or rotate a credential into another account.

    [account-rw]
    type = sberdisk_rw
    account_rw = true
    token_file = /run/sberdav-credentials/token.json
    journal_dir = /var/lib/sberdav-account-rw/journal
    vfs_cache_dir = /var/lib/sberdav-account-rw/cache
    replace_with_backup = false

Load only the archive's plugins-rw-account directory using RCLONE_PLUGIN_PATH.
The stage-rw subcommand of scripts/package_offline_rc.py verifies the archive
SHA-256 and installs the matched host, account plugin and inspector into a new
revision directory without activating it. Keep the prior host/plugin pair
for rollback.

A staging mount can use:

    rclone mount account-rw: /mnt/sberdisk-account-stage \
      --config /etc/sberdav/account-rw.conf \
      --cache-dir /var/lib/sberdav-account-rw/cache \
      --vfs-cache-mode full --vfs-cache-min-free-space 2Gi \
      --retries 1 --low-level-retries 1

## Remaining account-RW acceptance

The following broader cases remain open for the account plugin, even though
related SDK and ChunkFUSE primitives have separate coverage:

1. Multi-file and multi-directory torrent writes with independent readback
   through a separate read-only client.
2. Rename and cross-directory move behavior, empty-directory removal, and
   live replacement with backup.
3. An interrupted account-RW upload followed by a cold restart using the same
   cache and journal, including proof that an unknown upload is never replayed.
4. Disk-pressure behavior, mixed-workload endurance, and a higher sustained
   throughput measurement beyond the currently tested 8 MiB/s cap.
5. A future deployment must preserve a tested rollback path and must not clear
   dirty cache or the journal during recovery.

The current v1 token path uses restricted one-shot SSH delivery. Automatic JWT
delivery from a trusted device behind NAT remains untested and is optional,
outside v1, and not a release gate.
