# v124 — experimental native rclone Update with retained backup

Date: 2026-11-16. Actual `rclone copyto` through the dynamically loaded
Go backend replaced an existing test file. A fresh ordinary read-only
backend independently downloaded and compared new target and old backup.
The first writer harness exited 1 on a listing-output assertion; follow-up
verification exited 0 without repeating any upload or rename.

## Configuration and semantics

The isolated `sberdisk_rw_test` backend now accepts:

```ini
[rwlab]
type = sberdisk_rw_test
token_file = /run/sberdisk/token.json
sandbox_root = /_go_sberdisk_rwtest_UNIQUE_EXISTING_SCOPE
journal_dir = /persistent/sdk-journal
vfs_cache_dir = /persistent/rclone-cache
replace_with_backup = true
```

The remote still requires an existing dedicated sandbox and separate
private persistent journal/cache directories. `--cache-dir` must match
vfs_cache_dir. Pair the host/plugin built from the same pinned module/toolchain.
For example, after configuring that remote and creating its test directory:

```bash
RCLONE_PLUGIN_PATH=/path/to/matched/plugins rclone-host \
  --config /secure/rclone.conf --cache-dir /persistent/rclone-cache \
  --retries 1 --low-level-retries 1 \
  copyto /synthetic/new.bin rwlab:case/payload.bin --ignore-times
```

This explicitly opts into the [v123 SDK protocol](RW_V123_CLIENT_MANAGED_REPLACEMENT.md):
verified candidate upload, old-to-backup rename, candidate-to-target rename,
then independent verification. It is **non-atomic**, briefly removes the
target name between renames, and retains a visible
`.go-sberdisk-previous-<transaction>.bin` beside it. Listings/copies/syncs
will see that backup. There is no automatic pruning or rollback. Use
exclusive access to the fixture, not independent concurrent cloud clients.

The option defaults to false; disabled Update does not read its input or
start a replacement. `Put` on an existing destination uses the same Update
path only when enabled. Unknown input sizes or missing provider IDs fail
before reading the body. Ordinary `sberdisk` mutations still return ErrReadOnly.

The rclone object snapshots its immutable delegate during concurrent reads
and serializes updates. After SDK success, refreshed metadata must match
the new ID and size before the original wrapper changes. A different source
filename does not redirect the destination. Metadata refresh failures retain
the prior wrapper and return a non-retryable reconciliation error.

Uncertain SDK write errors preserve their typed cause and expose both
rclone high-level and low-level no-retry interfaces. These are the pinned
[rclone error contracts](https://github.com/rclone/rclone/blob/v1.75.2/fs/fserrors/error.go);
object Update/ID behavior follows
[fs/types.go](https://github.com/rclone/rclone/blob/v1.75.2/fs/types.go).
Since [rclone copy verification can remove a failed destination](https://github.com/rclone/rclone/blob/v1.75.2/fs/operations/copy.go),
SDK Remove now also rejects an active/corrupt replacement plan even when
preparation failed before ordinary target `.pending` markers were acquired.
A fresh-writer test proves it sends no deletion POST in that state.

## Actual execution and harness correction

The host and plugin were newly built together: rclone **v1.75.2-DEV**
(module pinned to v1.75.2), **Go 1.26.10**, linux/amd64, CGO/dynamic linking,
Ubuntu 24.04. The host imports no SberDisk backend; registration comes from
`librcloneplugin_backend_sberdisk_rw_test.so`, which also imports the RO backend.

The one-use script created a **65,549-byte** random original under a fresh
v124 root, copied it back and compared exact bytes. A separate create-only
remote then rejected copying a **131,109-byte** replacement over that name;
another read matched the original and no replacement/pending marker existed.
The enabled remote's single `copyto --ignore-times` returned 0, and its new
readback matched the replacement bytes.

The script then failed because it counted merged stdout/stderr from `lsf`:
two known nonfatal overview-metadata warnings plus two filenames made four
lines instead of two. This was a **harness failure**, not a clean whole-script
PASS. That original log and fixture remain unchanged. Writer/verification
scripts now separate stderr from listing data.

No writer stage was rerun. `verify_v124_real_rclone_update.sh` selected the
ordinary **read-only** sberdisk type and made a fresh listing and downloads
of both names. Both comparisons passed, the candidate name was absent,
one completed replacement record remained, and zero pending markers existed:

```text
V124_REAL_PLUGIN_INITIAL_COPY_BYTES_PASS
V124_REAL_PLUGIN_DEFAULT_REJECTS_UPDATE_ORIGINAL_RETAINED
# original writer harness: exit 1 at listing line count
V124_FRESH_RO_BACKEND_NEW_AND_BACKUP_BYTES_PASS_NO_UPDATE_REPLAY
# read-only follow-up verifier: exit 0
```

- New file SHA-256: `391bbbbdad0af15071a05d02065bf85e568b1c15d52ead3babcefba3e7bafc75`.
- Retained old SHA-256: `260a3bff6af711ac8ef82c05fcda1046c551ad029d340a086480c26aafa859a1`.
- Runtime: 2 CPU / 2 GiB, no additional swap, read-only root;
  measured cgroup peak **48,242,688 bytes**. No account quota delta or exact
  HTTP operation count was separately measured in this run.
- No deletion stage or update replay was performed. Both cloud versions and
  the private audit volume remain. All test/rclone processes were terminal
  before stopping idle PID 1 (container exit 137, OOMKilled=false); tmpfs JWT
  was discarded. Service JWT was provided directly over stdin for this
  storage test; it was not a new SSO/mTLS topology acceptance test.
- Host SHA-256: `acc0b87e47850a70b2e78c36f7983059b656de4d32c2953767787bedb6702639`.
- Plugin SHA-256: `9e84f58d31c67a661a0eb3885512cc77371a5a9f6c9ba400dea1ba1643822c8a`.

## Validation and open work

Full SDK race/vet passed (8.361s), both backend packages' race/vet passed,
and additional Update contract/race tests passed after adding edge cases.
They cover opt-in/default rejection, Put(existing), different source names,
metadata refresh/mismatched IDs, unknown size, no-retry typing and concurrent
readers/serialized updates. Both shell scripts passed syntax checks.
After the live run, metadata-refresh errors additionally retained their
typed cause through Unwrap while keeping raw URLs out of the rendered
message; this error-only branch was checked by a focused regression test.
The hashes above identify the preserved pair actually used in the live run.

This proves native plugin **CLI copyto/Update**, not replacement through a
live rclone FUSE writeback mount. Actual mid-rename process crash/recovery,
VFS retry behavior after uncertain replacement, general account-wide RW,
multi-GB workloads, backup pruning and full v1 remain open. The corrected
whole writer script was not rerun merely to turn its original exit into a PASS.
