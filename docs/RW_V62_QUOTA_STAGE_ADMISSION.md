# v62 — bounded logical local sparse-stage admission

Date: 2026-11-02. Scope: Linux-only local spool quota planning
and create-only admission. No cloud requests, credentials or deletion.

## Problem and solution

The target VPS has only 40 GB of local SSD storage. v56 limits each
chunk, and v61 can explicitly reclaim verified local blocks, but an
unbounded number of independent stage directories can still fill the SSD.

v62 adds a private staging **quota root** with an OS-level admission
guard. Every stage *created through this quota API* reserves its
entire declared logical size **before the first block arrives**.

This is not an operating system filesystem quota: the budget counts
only admitted sparse chunk payloads, not allocator metadata, sparse
file overhead, the input fragments kept outside quota root, other
applications or non-cooperating writers. Keep significant additional
free space, and do not use direct `sparse-init` alongside this quota
workflow to claim a global SSD limit.

## Commands

First create an existing Linux directory mode 0700, and initialize
the full job manifest as in v54:

```bash
mkdir -m 700 /private/quota-stages
sberdisk-chunkmerge -mode quota-status \
  -manifest /private/jobs/movie.json \
  -quota-root /private/quota-stages -quota-bytes 8589934592
```

Admit one local stage, reserving its **full** expected size:

```bash
sberdisk-chunkmerge -mode quota-init \
  -manifest /private/jobs/movie.json \
  -quota-root /private/quota-stages \
  -stage-name stage-part0001 \
  -quota-bytes 8589934592 \
  -chunk-offset 0 -chunk-size 67108864 \
  -block-bytes 262144 \
  -chunk-sha256 TRUSTED_LOWERCASE_64_CHARACTER_SHA256
```

The new stage directory is created at
`/private/quota-stages/stage-part0001`. Existing `sparse-put`,
`sparse-status`, `sparse-upload`, `sparse-reconcile` and v61
`sparse-prune-plan` / `sparse-prune` can operate on that directory
using the usual `-stage-dir` flag.

Report the current budget at any time using `quota-status`.
The default requested budget is 8 GiB. It is adjustable up to the
hard maximum 1 TiB and is not inferred from actual free disk space.

## Admission guarantees

1. Root must exist on Linux, be an absolute real directory, with
   permission mode 0700 and no symlink.
2. Root OS `quota-admission.guard` coordinates cooperating
   admissions and quota inspections across processes on one host.
   The guard is never deleted.
3. Only stage directories matching
   `stage-[A-Za-z0-9_-]{2,66}` are recognized. Unknown root entries,
   symlinks and orphan temporary admission directories cause a
   fail-closed error, rather than silently disregarding disk use.
4. Scanning allows at most 4096 stage directories. Every active stage
   must contain a valid `sparse.json`, its stable guard and only
   permitted fixed-slot block filenames or bounded speculative temp.
   Malformed block file type, size or path fails closed.
5. The sum of each active stage's full declared `spec.Size` may
   not exceed the configured logical limit. Admitting a new stage
   needs `spec.Size <= AvailableBytes` before any directory creation.
6. New stages are assembled in a create-only private temporary
   directory, fsynced and then atomically renamed to their final
   root-relative stage name. An existing destination is never
   overwritten or adopted.
7. A crash before rename may leave a `.quota-initializing-*`
   directory. Future admissions refuse it until operator inspection;
   it is never automatically deleted.
8. A fully completed and explicitly approved v61 prune removes
   the old `sparse.json` and blocks, retaining its `sparse.guard`.
   A guard-only pruned stage is counted as zero reserved bytes,
   enabling another admission.
9. This quota gate never deletes local bytes, opens the cloud or
   manipulates either pending upload journal.

## Known limitations

- Logical reservation is **not exact physical filesystem usage**:
  metadata, block allocation, logs and externally stored source
  fragments need independent capacity planning.
- The OS advisory root lock applies only to cooperating processes.
  Direct calls to legacy `InitializeSparseStage` and non-cooperating
  filesystem writers can bypass admission. Stages outside this root
  are not counted; never describe the result as an OS-enforced quota.
- A stage moved out of this root is no longer counted. A user can
  change `-quota-bytes` between calls, but a limit below existing
  reservations causes an error.
- Existing stage blocks and pending upload journals are unaffected.
  There is no automatic garbage collection, remote deletion, or
  repeat of uncertain uploads.
- A crash between quota temp creation and publication leaves an
  orphan requiring manual inspection, not automated cleanup.
- Windows build compiles but quota admission refuses Windows runtime.
  Linux local filesystem with atomic rename and fsync is required.
- No integration with BitTorrent protocol and no real SberDisk traffic.

## Tests

- 8192-byte two-stage admission with exhausted quota, a third stage
  rejected without creating directory, and full reservation before
  any block arrives.
- Stage with its descriptor removed (simulation of v61 successful
  prune): guard remains, reservation freed and reused.
- Unsafe stage names, duplicate destination, insufficient capacity,
  symlinks, unknown root entries and crash-orphan directories rejected.
- Root advisory guard exclusion and hard child-process exit preserving
  committed reservation.
- CLI smoke `quota-init` + `quota-status` under Docker Ubuntu with
  a tiny 8192-byte budget; no cloud or token access.
- Full Go race tests, tagged SDK integration tests, go vet and
  Windows cross-build as final acceptance gates.
