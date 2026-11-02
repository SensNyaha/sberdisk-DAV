# v57 — integrity-checked streaming reader over sparse staging

Date: 2026-11-02. Scope: local Go reader + SDK loopback integration.
**No actual SberDisk cloud uploads or reads occurred.** Production
FUSE remains read-only.

## Motivation

v56 commits a chunk in out-of-order, fixed-size local block files with
a full SHA-256 verification step. Without a streaming reader, handing
that chunk to the existing sandbox uploader would require another
full-size assembled file on local SSD.

v57 adds `OpenSparseVerifiedReader(ctx, stageDir)`, which exposes
`io.ReadCloser` plus the existing `SparseStageSpec` with exact length
and trusted whole-chunk digest. It opens at most one block file at a
time; no second concatenated file is produced.

## Integrity and lifecycle contract

1. `OpenSparseVerifiedReader` acquires the same OS advisory
   `sparse.guard` used by `sparse-put` and
   `sparse-register`, validates complete coverage and hashes the
   **entire assembled chunk before returning any bytes**.
2. The downstream reader opens each block in ascending offset order,
   using checked regular-file sizes and inode equality. Its `Read`
   rehashes all bytes again while streaming through a single block.
3. On the final nonempty read, it compares the streamed digest with
   the trusted expected SHA-256. Any modification of content after
   the first preflight verification is detected. A mismatched digest
   reports `ErrCorrupt` and must NEVER be interpreted as a successful
   upload, even if a server has partially received bytes.
4. `Close` is required in all paths. It releases the OS guard even
   after an error. Closing before the final verified byte returns
   `ErrUnverified`. Repeated Close is safe. Read after Close fails.
5. Concurrent cooperative staging operations receive
   `ErrManifestBusy` while the reader is open.
6. Context cancellation is respected. A canceled or partial stream
   cannot claim verified completion. There is no automatic cloud
   retry, orphan deletion or upload session resumption.
7. This is a local staging reader; it has no cloud client, no write
   credentials, no HTTP logic, and no capability to bypass the SDK
   SandboxWriter journal.

The scanner uses a bounded 128 KiB buffer and the reader opens one
block descriptor at a time. Each local chunk is still bounded by the
existing v56 staging policy (64 MiB by default, hard 256 MiB).
The two local passes read about 2x the chunk size and do not allocate
a second full-size data buffer.

## Go usage contract

```go
reader, spec, err := chunkmerge.OpenSparseVerifiedReader(ctx, "/private/stages/chunk001")
if err != nil {
    return err
}
// spec.Size is the exact streaming Content-Length.
// Here we test the stream WITHOUT issuing any cloud request.
_, streamErr := io.CopyN(io.Discard, reader, spec.Size)
closeErr := reader.Close()
if streamErr != nil {
    return streamErr
}
return closeErr

// A separate, explicitly approved, isolated and journaled uploader
// MAY consume reader instead. Always inspect BOTH the upload result
// and Close. Never retry after an ambiguous provider POST.
```

The example intentionally does not issue a live cloud request. Existing
sandbox authorization, directory scoping, write journaling and exact
Content-Length rules remain required for any future uploader integration.

## Acceptance

- Local reader tests under `-race`: full ordered bytes and EOF,
  preflight refusal for incomplete stage, early Close without success,
  guard release, cancellation, conflict with concurrent stage writes,
  and adversarial mutation after opening.
- SDK test with `sberdisk_offline_lab` build tag:
  a fully verified random-order spool was streamed **only** to a
  127.0.0.1 HTTP mock via the existing journaled SDK SandboxWriter.
  The mock received exactly the expected bytes with one upload
  session and one upload body, then an independent GET/SHA256 readback
  passed. No second assembled file was written to local SSD.
- The mock cloud POST is solely an offline test! No real cloud request
  or live permission flag was used.

## Out of scope

This does NOT yet add a live `sparse-upload` command, real-provider
multipart verification, BitTorrent peer protocol, torrent piece hashes,
distributed locks, cloud immutability or unrestricted production
writable FUSE. Real-world upload success, throughput and provider
limits remain unverified.
