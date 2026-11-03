# v92 — offline verified whole-file publication and crash-safe chunk cleanup

Date: 2026-11-03. This is an **OFFLINE** implementation.
No SberDisk API mutations, live provider downloads, user JWTs, real torrent
peers, or files >100 MB were involved. It does not establish the provider's
maximum single-object size.

## Goal and result

An existing torrent client should ultimately see one regular final file
without exposing temporary immutable pieces. The new code realizes this
transition inside the offline emulator:

1. qBittorrent-style random writes are accepted through actual kernel FUSE.
2. Dirty stage is converted to immutable cloud-emulator chunks with fsync
   and independent SHA-256 readback.
3. Operator explicitly confirms the client has completed and verified
   the file and supplies an independently trusted final file size/SHA-256.
4. `Finalize` streams the complete source object, one small block at a time,
   checks the hash BEFORE uploading, persists a final publication intent,
   then sends a known-length streaming upload for ONE ordinary object.
5. It independently opens the just-published final object, hashes every
   byte and verifies the exact size before committing the `Verified` flag.
6. A separate **explicitly approved** `cleanup` checks the final
   object again, switches read traffic to its range reader, journals
   deletion of every currently active and retired source chunk, deletes,
   confirms absence, and updates the manifest after each deletion.
7. A FUSE remount can still read the logical file from the single final
   object AFTER all source chunks for this file have gone away.

No original cloud object is ever removed prior to durable final
verification. Source blocks and the final object coexist during
publication; cloud quota must temporarily accommodate both (potentially
more than 2x the file size with superseded block generations).

## Implemented public Go APIs

- `chunkfs.Volume.Finalize(ctx, key, expectedSize, expectedSHA256)`
- `chunkfs.Volume.RecoverFinal(ctx)` (read-only remote verification)
- `chunkfs.Volume.GarbageCollect(ctx)`
- `chunkfs.Volume.RecoverGC(ctx)` (read-only delete reconciliation)
- `chunkfs.Volume.FinalState()`, `Volume.VolumeID()`.
- `chunkfs.FinalStore`: length-aware streaming publication, independent
  readback, and random range read for the final object.
- `chunkfs.GCStore`: explicit immutable chunk deletion and existence check.
- `OfflineStore` implements both interfaces in a local directory. It
  never allocates a buffer of the full final file size.

These interfaces are distinct from `chunkfs.Store`: the production
SberDisk adapter must enforce its own sandbox, token, upload journal,
provider-size limits, redirect safety and exact deletion receipt.

## Durable state machine

- After the trusted SHA/size preflight, a non-retriable publication
  intent is persisted to the existing private file manifest BEFORE
  attempting to create the final object.
- Unknown POST result: the `Final` intent remains, the file is sealed
  against further WriteAt/Truncate. No automatic retry.
  `RecoverFinal` independently verifies the exact output and marks
  it published if the content matches. Missing/corrupt output leaves
  the quarantine in place.
- Cleanup first rechecks the final content and sets `Pruning=true`
  BEFORE deleting the first source chunk. ReadAt then uses the
  final object's range interface, so removing old chunks does not
  break later FUSE reads.
- Every individual DELETE receives a durable `GCKey` intent, is
  performed once, then independently checked for absence before
  its active/retired reference is removed from the manifest.
- If a DELETE response was lost, `RecoverGC` only checks whether
  the source chunk is already absent and advances metadata. It
  never sends a second delete itself. A still-present object
  remains quarantined pending operator review.
- `GCDone` is written only after all source references are gone.
- All paths are namespaced by the same randomly generated
  volume identifier; the journal loader validates active, retired
  and in-flight source keys against this namespace.

## Offline command workflow

The FUSE writer must be unmounted before invoking these separate
administrative actions because the persistent namespace and volumes
have exclusive writer locks.

```sh
# ONLY illustrative offline-emulator paths:
cd /project/integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go build -o /tmp/chunkfuse-v92 .

/tmp/chunkfuse-v92 \
  -multi -state /private/state -offline-cloud /private/offline-cloud \
  -block-bytes 262144 -stage-max-bytes 1048576 \
  -action finalize -file "Release/episode1.mkv" \
  -expected-size 8388608 -expected-sha256 "<trusted-64-hex-digest>" \
  -confirm-client-complete

/tmp/chunkfuse-v92 \
  -multi -state /private/state -offline-cloud /private/offline-cloud \
  -block-bytes 262144 -stage-max-bytes 1048576 \
  -action cleanup -file "Release/episode1.mkv" \
  -approve-chunk-delete
```

Read-only reconciliation commands are `-action recover-final` and
`-action recover-cleanup`, with the same scope flags.
No action is ever permitted to contact the SberDisk endpoint; the CLI
uses `OfflineStore` unconditionally.

## Actual tests

```sh
cd /project
go test -race -count=1 ./pkg/chunkfs
cd integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 ./...
sh testdata/v92_offline_final_publish_gc.sh
```

- Independent expected hash mismatch is rejected before output creation.
- One completed source file produces exactly ONE final object in
  `final/<volume-id>/<filename>`. The artifact is verified on disk by
  external `sha256sum` and precise length checks.
- Explicit cleanup leaves ZERO active or retired source chunks for
  that finalized file. A separate deleted file's tombstoned data is
  intentionally not covered by that file's cleanup.
- After a new FUSE mount, bytes are still identical to the initial
  trusted digest, served through the final range reader.
- Unit fault injection: an upload succeeds but its reply is lost;
  second upload is prohibited; separate `RecoverFinal` performs
  only independent readback and commits success.
- Unit fault injection: a chunk DELETE succeeds but its reply is
  lost; no automatic repeat; separate `RecoverGC` independently
  observes absence and advances the durable journal.
- Finalized files refuse new WriteAt/Truncate.

Expected final markers:

- `V92_ONE_FINAL_NORMAL_OBJECT_STREAMED_PASS`
- `V92_FINAL_ONLY_NO_TEMP_CHUNKS_PASS`
- `V92_FINAL_READABLE_THROUGH_FUSE_AFTER_GC_PASS`

## Still NOT implemented or established

- A real SberDisk `FinalStore/GCStore` adapter and permission-gated
  cloud POST/DELETE; current code uses only the offline emulator.
- Provider maximum ordinary-object size, true streaming support,
  long-upload timeout handling and cloud quota headroom.
- Integration with the torrent client's own complete/verify callback.
  Current action requires explicit external confirmation; FUSE
  cannot infer completion from close/fsync.
- Genuine qBittorrent/Transmission downloads have NOT been run yet.
- Bounded total physical SSD including metadata and process memory
  under a realistic large torrent and cloud error injection.
- Garbage collection of unrelated tombstoned files; per-file final
  cleanup only clears the completed file's active/retired chunks.
- Production-grade HTTPS authentication, SberDisk TLS verification,
  retries/quarantine integration with existing SDK, provider session
  cleanup, real cloud post-download readback and deletion.
- Live files >100 MB, files >browser 9.77GiB threshold, and
  permanent one-object support at arbitrary sizes.

Do not label v92 or the current repository production-ready v1.0.
