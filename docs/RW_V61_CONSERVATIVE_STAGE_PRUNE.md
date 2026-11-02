# v61 — conservative local sparse-stage space reclamation

Date: 2026-11-02. Status: implemented, tested only with local Go
stores and the actual SberDisk SDK pointed at an HTTP loopback mock.
**No real cloud operations or real local stage deletions were performed.**

## Motivation

The target VPS has limited local SSD storage. Earlier v56-v60
deliberately retained every staged local block after verified upload,
which protects recovery but prevents sustained bounded-disk ingestion.

v61 provides a *strictly optional* way to reclaim **only** the local
staging files of a verified cloud chunk. It does not implement garbage
collection for remote files and does not delete any cloud objects.

## Commands

First inspect the candidate (read-only cloud verification, no deletion):

```bash
sberdisk-chunkmerge -mode sparse-prune-plan \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -journal-dir /private/sdk-journal \
  -token-file /private/token.json \
  -max-ingest-bytes 104857600
```

Only after explicitly choosing a fully reviewed stage and accepting
the loss of its local recovery copy:

```bash
sberdisk-chunkmerge -mode sparse-prune \
  -approve-local-prune \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -journal-dir /private/sdk-journal \
  -token-file /private/token.json \
  -max-ingest-bytes 104857600
```

The CLI DOES NOT use `-approve-cloud-writes`: the cloud adapter is
strictly `NewSberDiskReadOnlyStore`, with no SDK writer constructed.
`-approve-local-prune` is mandatory only for deletion.

**Do not execute this on valuable local staging data unless you
independently accept that its only remaining copy is cloud-backed.**

## Mandatory eligibility conditions

All must hold; otherwise the process fails before deleting any block:

1. Linux private, local metadata/staging directories with the existing
   v53 OS lock/permissions safety policy. Windows is rejected.
2. Acquire manifest and stage OS guards in that order.
3. Application `<manifest>.pending` must be ABSENT.
4. Manifest must durably contain one exact verified, level-zero part
   whose logical offset, length, SHA256 match the fully verified local
   stage and whose ID is in the dedicated sandbox.
5. Existing local stage must be complete with the exact trusted
   whole-chunk SHA256; every block must have the expected length.
6. The SDK sandbox upload journal must contain **zero** unresolved
   pending markers, including markers for other cloud paths. Malformed
   SDK marker metadata is a hard error.
7. Stage directory must contain exactly the stage descriptor,
   permanent guard, and expected block filenames; unexpected files
   abort deletion to prevent accidental damage.
8. Independent authenticated **cloud GET and SHA256 readback** must
   match both expected size and trusted digest.
9. Before deletion, recheck application pending, manifest hash,
   SDK quarantine and stage directory, still holding both locks.
10. No cloud POST, DELETE, MOVE or upload retry is possible through
    the read-only storage interface.

## Cleanup behavior

Once explicitly approved, remove only `block-XXXXX` files, fsync
the staging directory, then remove `sparse.json` and fsync again.
Retain `sparse.guard` and the directory itself. The existing cloud
manifest entry stays unchanged.

Crash in the middle of local unlinking may leave an **incomplete**
stage. Do not automatically redo the deletion or retry cloud upload.
Manual inspection and independent cloud verification are necessary.
The verified cloud object still exists as of the prior readback, but
the provider's future immutability is NOT guaranteed.

A cloud object may be removed or modified later, and this safety
check cannot prevent loss of the only remaining copy in that event.
For important files, preserve another independently verified backup.

## Offline acceptance

- Dry-run verifies cloud without removing any bytes.
- Explicit opt-in prune removes staged blocks and descriptor, retains
  guard and exact verified manifest record, with zero cloud mutations.
- Missing cloud object, corrupted local block, wrong manifest entry,
  unknown stage files, over-budget object, held stage guard and both
  kinds of pending journals block pruning before cloud mutation.
- Actual SDK over loopback HTTP: one GET in dry-run, one GET in
  explicitly approved test deletion; no POST or upload session.
- Final repository `go test -race ./...`, tagged offline SDK test,
  `go vet ./...` and Windows cross-build (not Windows prune approval).

## Out of scope

This is NOT automatic garbage collection, multihost locking, cloud
immutability guarantees, general-purpose OS disk quota enforcement,
BitTorrent protocol support or production writable FUSE. No live cloud
uploads or writes were performed during v61 development.
