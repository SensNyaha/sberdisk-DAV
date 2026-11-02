# v52 — read-only reconciliation of uncertain cloud compaction

Date: 2026-11-02. Status: implemented and tested on local files and
real Go SDK against a loopback HTTP fixture. **Live cloud not run.**

## Problem

v51 prevents duplicate cloud POST after a crash by leaving the durable
`<manifest>.pending` marker. If a cloud upload DID succeed but the
process died before SaveAtomic, the original manifest did not record
the accepted object. The operator had no tested, read-only recovery
path and must NOT manually delete the marker or repeat the upload.

## Solution

New `chunkmerge.ReconcilePending(ctx, manifestPath, store, bufferBytes)`
uses a **ReadOnlyStore** interface exposing only Open and Verify.
The cloud adapter is constructed with `NewSberDiskReadOnlyStore`,
which has NO SandboxWriter. Its Upload method fails closed.

1. Validate the 0600 pending intent and existing manifest, requiring
   the exact original manifest SHA256 snapshot; check target/range.
2. Reconstruct all adjacent source parts covering the pending range.
3. Download original parts, check each independent source SHA256,
   and compute the expected concatenated SHA256 with a bounded
   128 KiB RAM buffer. No temporary large file is written.
4. Independently read and SHA256-check the existing remote target,
   using its exact length and digest. Missing, truncated or corrupt
   targets are rejected without changing the manifest or intent.
5. Recheck the manifest digest and intent after the potentially long
   remote reads. Commit ONLY a verified result with SaveAtomic; release
   the intent with CompleteIntent. Original cloud source parts remain.
6. If the result was already committed before a crash during local
   completion, use existing LOCAL-ONLY `recover-committed` mode.

Failure conditions (including network timeouts, cancellation, changed
manifest, input corruption and wrong remote output) are fail-closed.
A failed attempt retains the pending barrier. No automatic cloud POST,
DELETE, MOVE, or retries are introduced. No concurrent remote mutation
may be assumed safe by this prototype.

## Operator command

When the credential is available **inside an authorized local
environment**, and after checking the pending object is within the
explicitly disposable sandbox:

```bash
sberdisk-chunkmerge -mode reconcile \
  -manifest /private/job.json \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -token-file /private/token.json \
  -max-reconcile-bytes 104857600
```

The default maximum pending object is 100 MiB, to avoid surprising
unbounded network reads; raise it explicitly only after considering
the bandwidth cost. For a group of N bytes, successful reconciliation
downloads approximately **2N bytes**, plus metadata requests:
N for verified source reconstruction + N for output readback.
It may update ONLY the local manifest and pending marker. It has no
`-approve-cloud-writes` requirement because it does not mutate cloud
objects. The token is never copied into the repository.

This mode is not an unattended cleanup daemon. If the target fails
verification, leave the marker and original source objects intact.

## Tests

- Local success after simulated crash, both compact and final:
  independent readback and local commit, NO upload; all sources intact.
- Missing or corrupted destination, corrupted source, cancellation,
  changed initial manifest and manifest changed during verification:
  fail closed, intent retained.
- Tagged Go SDK HTTP integration uses a mock SberDisk upload session
  to create an output, simulates a crash, then uses a separately
  constructed read-only adapter to verify 3 sources and the output.
  Upload/session counts do not increase during recovery.
- CI's existing `sberdisk_offline_lab` race job automatically
  includes the new HTTP case.

## Remaining work / non-claims

- No live SberDisk reconciliation, >100 MB real upload, real RW FUSE
  or real cloud compaction was run in v52.
- Verification assumes remote source objects are immutable during
  the read sequence and a single authorized local manifest writer.
  Generic concurrent writers and cross-machine locking are NOT
  supported by the experimental workflow.
- Provider permissions still use a broad Authorization cookie;
  application-level absence of Upload does not constitute a
  cryptographic provider-enforced read-only credential.
- The default production FUSE mount must remain read-only.
