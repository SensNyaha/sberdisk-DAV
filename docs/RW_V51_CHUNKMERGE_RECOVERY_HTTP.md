# v51 — crash-safe compaction intent, cost estimator, real SDK HTTP test

Date: 2026-11-02.
Status: implementation + local/offline acceptance PASS;
real-cloud large-object/merging acceptance NOT RUN.

## Purpose

v50 already implemented streaming chunk compaction, but exposed a
dangerous crash window: a provider may accept an aggregate file,
then the process may exit before updating the manifest. A restart
could repeat the entire upload under another name. This can waste
hundreds of GiB and produce orphan objects.

v51 makes retries fail-closed by persisting a small transaction
intent `<manifest>.pending` BEFORE beginning any new cloud upload.

## New transaction protocol

1. Load and validate the complete manifest. Validate the proposed
   compaction input group against the exact current source object
   IDs, offsets, byte counts and SHA-256 checksums.
2. Allocate a unique create-only destination for the group, or
   use the final ordinary filename under the test sandbox.
3. Durably create `manifest.json.pending` with O_EXCL, permissions
   0600, fsync the file and containing 0700 directory. Record
   the old manifest SHA-256 digest, mode, destination and byte range.
4. Stream sources with bounded 128 KiB buffer into SDK's existing
   multipart `io.Pipe` upload, using normal create-only server
   sessions. Keep all input objects.
5. Independently download and hash-check the created ordinary file;
   only a verified output is inserted in the local manifest.
6. Atomically save/fsync the modified manifest.
7. Remove the pending marker and fsync the directory.

A crash or ambiguous network response in steps 3–6 leaves the
pending marker. The same manifest cannot start a second compaction
automatically. **Neither cloud content nor the pending marker is
silently deleted.**

For the narrow crash window AFTER the updated manifest was
successfully fsynced but BEFORE pending marker removal, use
`-mode recover-committed`. This is local-only; it checks the
verified output exists in the committed manifest, matches the
pending target and byte range, and that the manifest digest
has changed. It then removes the pending marker. It never
initiates any cloud call and cannot resolve orphaned uploads
that failed before manifest commit.

The manifest and pending files cannot be symlinks. Manifest
directories must be private 0700, and pending files 0600.
A stale/mismatched group is rejected. Source objects are
never automatically deleted.

## Cost estimates: full independent SHA256 readback included

For an **80 GiB** ordinary final file split into **4096 × 20 MiB**
verified cloud chunks, ignoring retries/metadata:

| Strategy | Initial chunk PUT | Pass 1 GET+PUT+VERIFY GET | Final GET+PUT+VERIFY GET | Total |
|---|---:|---:|---:|---:|
| Direct one-pass final | 80 GiB | 0 | 240 GiB | 320 GiB |
| 8 × 10 GiB aggregates, then final | 80 GiB | 240 GiB | 240 GiB | 560 GiB |

Without independent readback verification the lower-bound totals
would be 240 GiB and 400 GiB, respectively. The larger figures
are what this implementation actually plans to use for a
correctness-sensitive first release.

The new `EstimateNetworkCost` is metadata-only and refuses
invalid/incomplete inputs or overflowing int64 calculations.
`PlanFirstPass` now caps its internal metadata allocation
to the ACTUAL number of parts, even if the user mistakenly
sets a huge `-max-parts`.

## Actual offline acceptance (executed)

- Two-pass streaming compaction, 128 MiB local output, separate
  full-file readback verification, intentionally corrupted
  input rejection: PASS.
- Immediate uploader rejection without consuming pipe:
  merger returns without goroutine deadlock: PASS.
- Simulated transfer disconnect retains every original
  object and never publishes an unverified output: PASS.
- Process exits after persisting the intent; a second
  process refuses to repeat the upload: PASS.
- Crash between manifest SaveAtomic and intent cleanup;
  metadata-only recovery completes safely: PASS.
- Changed input group, duplicate source ID, symlinked
  manifest/intent, stale snapshot and wrong output:
  appropriately rejected.
- 80 GiB estimate, 8 first-pass groups and optional skipped
  first pass: PASS.
- **Real Go SDK over loopback HTTP** (tag
  `sberdisk_offline_lab`): three 4 MiB cloud-like source
  objects read via SDK /files and /download/file, one
  multipart /upload/multisessions + /upload/file with exact
  streamed size, then one independently downloaded output
  and byte comparison. HTTP fixture observed 3 source GET
  downloads, one output verify GET, one upload session and
  one file upload: PASS.
- All package and SDK race tests + Go vet: PASS.

The SDK HTTP integration is synthetic, on local loopback only.
No provider credentials, actual SberDisk cloud traffic or
personal files were involved.

## Usage

No credentials are required for a plan:

```bash
sberdisk-chunkmerge -mode plan -manifest /private/job.json
```

A completed local commit may be recovered without credentials:

```bash
sberdisk-chunkmerge -mode recover-committed -manifest /private/job.json
```

If a pending intent still describes an output absent from the
manifest, these commands intentionally REFUSE to re-upload it.
Resolve the cloud-side object's existence and content with
READ-ONLY checks first. A separate manual reconciliation tool
is future work; NEVER delete a pending marker just to unblock
an uncertain upload.

## Remaining non-claims

- Live SberDisk native 80 GiB upload remains unverified, as does
  streaming merge over the actual provider with independent
  SHA-256 readback. No server-side append/concat contract exists
  in the project's observed API evidence.
- General-purpose production RW FUSE, concurrent writers,
  mutable sparse files, torrent client block reception,
  long-running auth refresh and cloud upload resumability
  are NOT implemented/accepted by this test.
- Initial compaction batches can only be selected from fully
  verified, adjacent chunks. A torrent adapter will need
  separate durable piece verification/ingestion machinery.
- Cloud API test must run explicitly on a sandbox with a
  credential inside an authorized execution environment;
  this iteration made no cloud writes. Production remains RO.
