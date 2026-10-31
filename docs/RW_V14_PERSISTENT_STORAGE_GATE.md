# go-sberdisk experimental RW v14 — durable storage preflight

Date: 2026-10-31. **Offline storage validation only.** Production
`/mnt/sberdisk` stays read-only; no VPS deployment or SberDisk writes.

## Verified risk

The experimental v13 container-local journal lived at
`/var/lib/go-sberdisk/rw-v13-journal`. Read-only Linux `statfs`
confirmed its filesystem was **overlayfs**. This survives a process
restart but can be removed during Docker container replacement. It is
not sufficient for protecting unknown-outcome upload sessions.

Also, rclone's standard `--vfs-cache-mode=writes` automatically
retries failed uploads and may write back queued files after restart.
This makes durable journal reservation and a separate persistent VFS
cache particularly important. See rclone's upstream VFS documentation:
https://github.com/rclone/rclone/blob/master/vfs/vfs.md .

## v14 changes

- Experimental `backendrw.NewFs` now rejects a journal on Linux
  overlayfs, tmpfs or ramfs **before any cloud lookup or mutation**.
  FUSE is a Linux-only supported RW target.
- A new **offline-only** command `sberdisk-rwpreflight` checks
  both the journal and VFS cache storage. The two paths must be
  existing absolute private directories, not symlinks or nested
  within one another. It scans the journal for pending reservations
  and prints counts, never paths or tokens.
- The preflight explicitly rejects known ephemeral filesystems for
  **both** locations. Acceptance of ext4/host-backed volumes is a
  compatibility check, **not proof of crash durability** or
  guaranteed safe retry semantics.
- Existing `sberdisk-rwinspect` remains the only read-only
  operator reconciliation tool. Pending markers are NEVER cleared
  automatically. Neither command creates an upload session.

Use a dedicated host-owned directory or Docker named volume for
journal and VFS cache, with separate paths and private permissions.
Do NOT put the journal inside `/tmp`, Docker's writable overlay
layer, RAM disk, or the VFS cache itself.

## Example of local-only check

Create and bind **two distinct host persistent locations**, each
private (0700), to the experimental container. Exact host paths
depend on the deployment; these are illustrative, not deployed.

```sh
sberdisk-rwpreflight \
  -sandbox-root /_go_sberdisk_rwtest_YOUR_UNIQUE_ID \
  -journal-dir /var/lib/go-sberdisk/rw-journal \
  -vfs-cache-dir /var/cache/go-sberdisk/rw-vfs
```

Example JSON response:

```json
{
  "journalFilesystemAllowed": true,
  "vfsCacheFilesystemAllowed": true,
  "pendingUploads": 0
}
```

Here `*FilesystemAllowed` means only **no known ephemeral filesystem
was detected**. Always inspect Docker volume configuration.
A nonzero `pendingUploads` must be investigated before
considering another attempt at the same cloud path.

## Offline results

- Go race tests include kernel filesystem magic checks for
  overlayfs/tmpfs/ramfs, known non-ephemeral filesystems, invalid
  directories, permissions, overlap and symlink rejection.
- `NewFs` test verifies that an overlay-backed journal causes an
  immediate error even with deliberately invalid credentials and
  without reaching the cloud.
- CLI passed on an existing Docker named volume with Linux ext-family
  filesystem; returned two accepted locations and zero pending
  markers, without reading any token or contacting SberDisk.
- No real upload, FUSE mount or remount executed in v14.
  Earlier v13 attempt to create RW FUSE mount was blocked by
  the execution environment and not circumvented.

## Unresolved

1. Provider-side accepted upload-session expiration/abort/status
   contract is undocumented; no safe automatic marker clearing.
2. Fresh real SberDisk FUSE write + independent 1 MiB SHA-256
   readback + remount not yet executed for v13/v14.
3. Docker persistent mount must be verified on the actual final
   deployment, including container deletion/recreation tests.
4. `vfs-cache-mode=writes` recovery must be tested alongside the
   journal to ensure auto-retries never duplicate cloud sessions.
5. Existing-object overwrite remains explicitly disabled.
6. Neither statfs nor a directory mode proves host power-loss
   durability, journaling quality or cloud-side exactly-once writes.

The single-upload upper limit stays 100,000,000 bytes; preferred
future mobile-data test size is 1 MiB. Large old fixtures MUST NOT
be reuploaded just to exercise recovery.
