# v53 — local single-writer locking and interrupted recovery

Date: 2026-11-02.
Scope: offline reliability and regression checks. No live cloud mutation.

## Why v53 was necessary

v52 rechecked manifest SHA256 before committing a verified cloud result.
A read/check/write sequence by itself is not atomic: a second process
could replace the manifest between that last check and SaveAtomic.

v53 adds an OS-managed advisory mutex held for the entire compaction
lifecycle. The lock is bound to `<manifest>.guard`, not the manifest
itself, because SaveAtomic replaces the manifest inode.

## Implementation

- `AcquireManifestLock` uses nonblocking Linux `flock(LOCK_EX |
  LOCK_NB)` or Windows `LockFileEx`. A second cooperative worker
  gets `ErrManifestBusy` and **does not attempt any cloud read/write**.
- The stable `<manifest>.guard` sidecar is deliberately not unlinked
  on release; the OS releases the lock when the process exits, even
  after a hard crash. An unlinked/recreated guard would allow two
  independent lock inodes, so operators must never remove this file
  while compaction is in use.
- The CLI acquires the lock **before Load** for compact/final and retains
  it through intent creation, cloud upload, independent verification,
  SaveAtomic and CompleteIntent.
- `ReconcilePending` / `ReconcilePendingBounded` acquire the same
  lock before inspecting intent. The bounded variant enforces the
  maximum pending size AFTER acquiring the lock, before any download.
- `RecoverCommittedIntent` also acquires the same lock.
- `BeginIntent` refuses a passed manifest snapshot whose SHA256 no
  longer matches the on-disk manifest. Its original create-only
  `.pending` barrier and all fail-closed protections remain.
- Explicit offline fixture network disconnect while reading a source
  must not publish a verified output, remove sources or clear intent.

## Platform and threat boundaries

These locks coordinate **cooperating processes on one local host**.
They do not protect against uncooperative writers, attacks by an owner
able to replace the guard file, shared network filesystems with
uncertain lock semantics, or cloud operations by other devices.

Linux requires the metadata directory to have no group/other mode
bits and `.guard` to be a private regular file; symlinks are denied.
Windows Go FileMode is NOT sufficient to check NTFS ACLs. The
Windows LockFileEx mutual-exclusion primitive was tested on Windows,
but the complete CLI write/recovery workflow is NOT security-accepted
on Windows until the manifest/credential/journal NTFS ACL handling is
properly implemented and verified. Use the Linux container for
compaction operations, not the Windows host.

Read-only cloud recovery still requires a provider Authorization cookie
for GET operations; the authorization scope is not provider-enforced
read-only. The no-write property of this recovery path is enforced by
the constructed application adapter, not by SberDisk credentials.

## Verification

Offline checks include:
- 20 simultaneous local goroutines: exactly one lock holder;
- separate OS process cannot acquire held guard;
- OS process exit without Close releases lock;
- weak permissions and symlink guard denied on Linux;
- Windows native lock tests for mutual exclusion and crash release;
- stale manifest snapshot cannot create a new upload intent;
- recovery refuses to act while another process holds the lock;
- read-only reconciliation rejects over-budget files BEFORE cloud IO;
- injected mid-source-read network failure retains intent/sources;
- previously established v51/v52 HTTP+SDK readback integration.

The v51 3 x 4 MiB tagged loopback HTTP test occasionally stalled
under Go race instrumentation. The mock server used to hold a global
metadata mutex while writing multi-MiB download bodies, causing
backpressure and lock contention with concurrent upload streams.
The fixture now releases that mutex before sending immutable download
content. A three-run tagged race replay of the affected test passed.
The explicitly build-tagged local lab timeout was also raised from
5 seconds to 15 seconds. Production API client settings and all
full-content verification requirements are unchanged.

The existing CI tagged race test covers all new lock and recovery tests,
and CI now additionally cross-compiles the Windows chunk merger
and Windows package test binary.

## Operations / rollout

No cloud upload was performed while implementing v53. The active
production FUSE mount is not modified and must remain read-only.

The following are NOT validated by these changes: distributed locks,
multi-writer torrent ingestion, general-purpose RW FUSE, real cloud
object recovery, live uploads greater than 100 MB, and reliable
multi-gigabyte cloud merge on the actual provider.
