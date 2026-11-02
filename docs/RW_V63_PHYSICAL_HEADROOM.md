# v63 — conservative physical disk headroom before quota admission

Date: 2026-11-02. Linux-only filesystem checks, verified on
Docker Ubuntu. **No real SberDisk requests or file deletions.**

## Why this is needed

v62 reserves each prospective chunk's FULL logical byte count
before admitting new sparse stages. This prevents cooperative
admissions exceeding a configured logical budget (default 8 GiB),
but does not guarantee there is actual free disk space.

v63 introduces an additional filesystem check performed before
creating any temporary or final stage directory.

The `quota-init` CLI uses this by default:

```bash
sberdisk-chunkmerge -mode quota-init \
  -manifest /private/jobs/movie.json \
  -quota-root /private/quota-stages \
  -stage-name stage-part0001 \
  -quota-bytes 8589934592 \
  -min-free-bytes 2147483648 \
  -chunk-offset 0 -chunk-size 67108864 \
  -block-bytes 262144 \
  -chunk-sha256 TRUSTED_LOWERCASE_SHA256
```

The default minimum real filesystem free space is **2 GiB**.
`quota-status` additionally reports `disk_available_snapshot`
in bytes; this is NOT a locked guarantee about future free space.

## Verification contract

1. Validate the private Linux directory and hold the same root
   quota admission OS guard as v62.
2. Scan the current stages and sum their full declared expected
   chunk sizes, **including blocks not yet physically allocated**.
3. Sample filesystem `statfs.Bavail * Bsize`, i.e. bytes available
   to nonprivileged processes on the filesystem containing quota root.
   A non-Linux OS or invalid statfs result fails closed.
4. Require sufficient available bytes for **all** currently reserved
   logical bytes, the prospective new chunk, the configured minimum
   free-space floor, one 1 MiB speculative block, and an estimated
   4096 bytes per block of filesystem overhead.
5. Use subtraction-only arithmetic so large limits cannot overflow
   signed 64-bit calculations into a false success.
6. If the check fails, create no stage or temporary directory and
   send no cloud requests. Continue to reject v62 invalid names,
   malformed stages, exceeded logical quota and unexpected files.
7. Only after passing both logical and physical checks does v62
   create, fsync and atomically publish the new stage.

This check is deliberately **conservative**: bytes already allocated
for active stages may be counted again as future reservations.
Therefore an operation may be refused even when there is enough
physical space. That is preferred to overcommitting a small SSD.

## Important limits

This is not an OS-enforced quota or a guarantee against another
process writing immediately after the snapshot. Unrelated applications,
incoming fragment files outside the quota root, Docker image growth,
logs, filesystem metadata and remote block changes are not controlled.

Even the full expected stage reservation is approximate: filesystem
overhead and data duplication outside the root are not fully measured.

Old callers using the v62 API
`InitializeSparseStageWithQuota` use the conservative physical
check with zero mandatory `minFree`, for backward compatibility.
New callers should use
`InitializeSparseStageWithPhysicalHeadroom` with an explicitly
chosen minimum free space. The CLI now uses this function.

Windows builds compile but stage quota admission remains Linux-only.
The provider's immutable object guarantees and cloud uploads are
outside this feature's scope.

## Tests

- Pure integer overflow and exact-boundary tests for the
  available/reserved/next/minFree/overhead calculation.
- Real Linux statfs test rejects an admission that cannot leave
  the configured free-space floor, without creating a stage.
- Successful admission with sufficient physical headroom and
  a reported filesystem available-byte snapshot.
- Invalid negative/excessively large floor fails before touching
  root or stage directories.
- Existing v62 quota admission and crash recovery tests pass.
- Linux CLI smoke reports logical and physical state, with a
  2 GiB minimum free-space floor.
- Full `go test -race ./...`, tagged SDK test, `go vet` and Windows
  cross-build are final acceptance checks.
