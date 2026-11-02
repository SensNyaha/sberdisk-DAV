# v54 — durable verified-chunk ingestion (offline)

Date: 2026-11-02.
Status: local implementation + unit tests + loopback SDK HTTP acceptance.
**No real SberDisk cloud read or write was performed.**

## Purpose

v53 could compact verified chunks already present in a manifest,
but did not provide a safe way to register newly uploaded chunks one
at a time. v54 adds incremental, restart-safe metadata ingestion,
without making an experimental torrent filesystem or opening
unrestricted cloud write access.

An external component must first upload each complete, independently
verified chunk under an isolated test sandbox. Ingestion then
checks the existing cloud file and records its logical byte range.

## Commands

The manifest directory MUST be a local, private 0700 directory on
Linux, not a shared network filesystem. Production RO mount remains
untouched.

Create a metadata-only empty job (no cloud credentials needed):

```bash
sberdisk-chunkmerge -mode init \
  -manifest /private/jobs/movie.json \
  -name movie.mkv \
  -file-bytes 83886080
```

After an external authorized sandbox uploader has finished creating
an immutable object and the trusted source knows its expected SHA256:

```bash
sberdisk-chunkmerge -mode ingest \
  -manifest /private/jobs/movie.json \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -token-file /private/token.json \
  -chunk-path /_go_sberdisk_rwtest_EXAMPLE/chunk-0001.bin \
  -chunk-offset 0 \
  -chunk-size 1048576 \
  -chunk-sha256 <64-lowercase-hex-from-trusted-source>
```

The default `-max-ingest-bytes` is 104857600 (100 MiB), per chunk;
larger reads require explicit opt-in. The `-mode ingest` command
does **not** accept `-approve-cloud-writes`, construct a
`SandboxWriter`, POST, DELETE, overwrite or upload data. Its only
cloud operation is independent readback through SDK `Verify`.
It does not download or write full chunk contents to local SSD.

Display local metadata progress without a network operation:

```bash
sberdisk-chunkmerge -mode plan -manifest /private/jobs/movie.json
```

The fields `verified`, `remaining`, `chunks`, `complete` count
currently recorded non-overlapping verified byte ranges.
`complete=true` indicates full logical coverage, **not** torrent
metadata/piece verification, cloud immutability, or a final materialized
file. The existing plan/final workflow remains separate.

## Ingestion contract

- Only complete positive-sized objects with a trusted 64-character
  lowercase SHA256 are accepted, with offset/length inside total size.
- The existing cloud object's whole content and length are independently
  read and checked before `Verified: true` is persisted.
- `<manifest>.guard` is locked before reading manifest and held across
  remote SHA256 readback and local SaveAtomic. An active writer returns
  `ErrManifestBusy` without any remote call.
- Ingestion refuses any existing `<manifest>.pending` marker, including
  malformed ones. It never removes/repairs an uncertain compaction.
- Overlapping byte ranges, reused cloud IDs with different metadata,
  and out-of-bounds spans are rejected without changing the manifest.
- Repeated registration of an EXACT previously committed record is
  idempotent: no extra GET or manifest rewrite. The original verification
  result is reused; it is not continuously rechecked on every call.
- Gaps are allowed while ingesting. Chunks can arrive out of order;
  SaveAtomic sorts and fsyncs metadata. Once all ranges cover the file,
  PlanFinal can create a merge group. No sources are deleted.
- No implicit cloud reupload is attempted on timeouts or failures.
- If a process exits before SaveAtomic, unregistered chunks remain
  outside the manifest: safely re-run the read-only registration.
  If it exits after SaveAtomic, the identical call is idempotent.

## Tests performed

- Empty manifest init and plan CLI smoke in Ubuntu.
- Offline unit tests: out-of-order 3-chunk ingestion, gaps, restart,
  OS-process exit before and after manifest commit, idempotence,
  bad/missing bytes, invalid checksums, changed ID, overlap,
  out-of-bounds and size caps,
  cancel, active guard and pending compaction barrier.
- Tagged actual Go SDK over loopback HTTP: 3 existing cloud-like
  objects were SHA256-verified and added without any POSTs; only three
  GET downloads, even after duplicate registration.

## Non-claims / limitations

- This is a verified **cloud object metadata registrar**. It does
  NOT implement a torrent adapter, piece hashing against a .torrent,
  partial piece assembly, atomic cloud upload, session management,
  parallel multi-host ingestion, cloud-side append, or writable FUSE.
- The expected hash must come from an independent trusted source;
  hashes supplied by the untrusted provider alone cannot establish
  original source integrity.
- A verified cloud object is assumed immutable after registration.
  Provider-side modification/deletion is not monitored.
- Windows file mode does not confirm NTFS ACL security, and full
  Windows crash-safe compaction remains unaccepted; use the Linux
  private metadata directory.
- Real 80 GiB streaming compaction and provider limits remain
  unverified. Production SberDisk FUSE stays read-only.
