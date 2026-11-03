# v90 — cloud-backed positional writes: delivery plan + first offline kernel FUSE milestone

Date: 2026-11-03. **Experimental offline-only**. No actual SberDisk POST,
DELETE, cloud upload, torrent peer traffic, or customer data was used.

## Goal

Keep an existing qBittorrent/Transmission installation unchanged.
Its destination is a writable FUSE mount. The filesystem converts
out-of-order positional writes to bounded dirty staging plus immutable
cloud objects. Upon a separately confirmed download-complete event,
stream all verified immutable objects into one ordinary final cloud
file using limited RAM/SSD, independently read back, then and ONLY then
garbage-collect old objects and the superseded chunk generations.

A standard rclone mount cannot deliver this low-SSD behavior because its
writable VFS stores dirty whole files in local cache; use a dedicated
FUSE layer at the WriteAt boundary. Rclone may remain a separate
read-only mount for already completed cloud objects.

## Delivery milestones and acceptance gates

| Milestone | Implementation | Verifiable completion gate |
|---|---|---|
| A. Durable single-volume engine | File-sized logical address space; out-of-order WriteAt, overwrite, sparse zero holes, read-after-write, immutable blocks, durable index, OS writer lock, restart | Race tests, corrupted journal rejection, copy-on-write block generations, no duplicate remote PUT after ambiguous result |
| B. Bounded staging and backpressure | Bounded dirty payload and record count, block eviction and remote verification, physical-disk accounting and cache-limit policy | Writes beyond local cache while testing hard local disk/resource budgets |
| C. POSIX filesystem facade | FUSE nested directories and multiple torrent files; create/open/read/write/fsync/close; truncate/fallocate, rename, unlink; coherent stat and readdir | Real qBittorrent and Transmission client can write, pause, resume, perform hash recheck, and rename while mounted |
| D. Production SberDisk block adapter | Reuse the SDK write sandbox journal, create-only chunk sessions, GET independent SHA256; strict test scope; no blind retry; process-wide session reconciliation | Explicitly authorized, scoped <=100 MB cloud RW test, zero sensitive logging |
| E. Completion and streaming finalizer | Explicit client completion hook or independent verified completion signal; freeze generation; stream cloud blocks in logical order through VPS to one uploaded provider object; independent full hash/size readback | File larger than local SSD cache becomes one normal final object without giant local spool |
| F. Garbage collection | Durable map of active and retired generations, final publish receipt, deletion intents and independent confirmation before chunk pruning | Crash after any GC step is safe, no temporary objects remain after successful cleanup |
| G. Full acceptance | POSIX fault matrix, actual torrent app, random re-writes, recovery, 2 vCPU/2 GiB RAM/40 GiB SSD resource budget, real cloud tests explicitly authorized | End-to-end traffic/resource/byte-exact/clean-cloud evidence; only then consider 1.0 |

Milestones B/C/D/E/F are **not** complete. They may require multiple
iterations rather than arbitrary version-number targets.

## Implemented in v90

Package `pkg/chunkfs`:
- `Volume.WriteAt` splits writes across fixed-size immutable block
  boundaries, persists each acknowledged payload and manifest with
  fsync, and supports arbitrary overwrite and sparse zero holes.
- Local dirty payload budget (configurable, default 32 MiB); a bound
  on pending record count (2048); pressure synchronously flushes the
  oldest dirty block before accepting further writes. This is
  backpressure, not unlimited local queuing.
- Per-volume randomly generated unique object namespace. Multiple
  volumes do not collide on shared underlying object storage.
- `Sync` writes **create-only** candidate objects, independently reads
  each back with SHA-256, updates the manifest only after verification,
  then safely drops referenced staging payloads.
- Durable pending intent is persisted BEFORE PUT. If the upload result
  is uncertain, further writes are denied. `Recover` reads/verifies
  the previously attempted object, never repeats the cloud PUT.
- Older superseded immutable block refs are retained in a durable
  `Retired` list for later post-final cleanup; no automatic remote
  deletion.
- Stable logical size, local disk journal, re-open verification,
  exclusive Linux flock, orphaned precommit record pruning,
  read-after-write and consistent clean `OpenStream` that loads at
  most one verified immutable block at a time. OpenStream is NOT an
  indication of torrent completion.
- `OfflineStore` models create-only remote storage on a separate
  local directory with atomic publication. No credentials or actual
  SberDisk mutation.
- Windows binary builds get fail-closed `ErrInvalid` for this
  unreviewed Linux-specific exclusive locking workflow.

New nested module `integrations/chunkfuse`:
- Built against cached go-fuse v2.10.1 and compiled entirely offline.
- Explicitly **OFFLINE ONLY**, requires `-offline-cloud` local path.
- Actual Linux kernel FUSE mount supporting one created regular file:
  lookup/readdir, direct read, write, fsync, stat and re-open.
- Intentionally refuses truncate changes, rename and deletion;
  no directories, no multiple files, no genuine torrent client yet.
- A separate module avoids altering production read-only rclone plugin
  or adding FUSE as a dependency of the portable SDK.

## Actual offline test evidence

To reproduce in the Ubuntu test container (kernel /dev/fuse available):

```sh
cd /project/integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go build -o /tmp/chunkfuse-v90 .
sh /project/integrations/chunkfuse/testdata/v90_offline_random_fuse.sh
```

The real Linux FUSE process receives **64 random-order positional
WriteAt calls of 128 KiB each, 8 MiB total**, in a single file.
Configured block size 256 KiB, dirty staging limit 1 MiB, so the
eventual file exceeds local dirty staging by 8x. It verifies:

1. 8 MiB byte-exact independent readback over FUSE.
2. One logical final file with 32 verified immutable 256 KiB
   objects in the offline cloud emulator, zero pending local records
   after fsync, zero pending remote intent.
3. Unmount, remount from the same journal and emulator objects,
   independently read the same exact content.
4. Write additional dirty bytes without fsync, forcibly SIGKILL the
   FUSE service, detach the dead mount, remount with the unchanged
   journal and emulator, read back those bytes and fsync again.
5. No custom BitTorrent engine or BitTorrent peer protocol is used.

Observed markers:
- `V90_32_IMMUTABLE_REMOTE_BLOCKS_CONFIRMED`
- `V90_REAL_KERNEL_FUSE_RANDOM_WRITE_RESTART_PASS`
- `V90_DIRTY_WRITE_ACKNOWLEDGED_WITHOUT_FSYNC`
- `V90_DIRTY_JOURNAL_READBACK_AFTER_KILL_PASS`
- `V90_FUSE_DIRTY_CRASH_RESTART_FSYNC_PASS`

## Outstanding engineering risks and required safeguards

1. **Block upload amplification.** Random writes into many dispersed
   blocks can trigger repeated read-modify-upload cycles. A 16 KiB
   client write may cause a 256 KiB or 4 MiB cloud object transfer.
   Increase cache size intelligently; track complete block coverage,
   dirty block occupancy and upload throughput; benchmark realistic
   torrents. Older immutable generations accumulate until safe GC.
2. **Physical staging footprint.** Current max checks payload bytes
   and record count, not total on-disk directory overhead, journal
   metadata, or emulator storage. Implement free-space reservations,
   physical headroom and quotas before deployment on a 40 GiB VPS.
3. **POSIX filesystem gap.** Current FUSE only handles a single
   regular file. Real torrent clients may create nested folders,
   preallocate/truncate, rename temporary files, change modes, unlink
   or write through multiple descriptors. All must be implemented
   and tested before mounting as a torrent destination.
4. **No durable torrent-complete evidence.** File close/fsync is not
   completion. Finalizer must require explicit completion and
   independently verify final SHA-256/size against trusted data.
5. **Unknown provider object limits.** JS browser blocks files above
   10,485,760,000 bytes, but server-side maximum single object and
   whether long streaming uploads work remain unconfirmed. If SberDisk
   refuses the final single object, no local FUSE logic can force it.
6. **Quota.** Safely uploading the aggregate requires temporary
   coexistence of all active/retired source chunks and final object.
   With many overwrites the peak cloud quota could exceed 2x.
7. **Failure-safe deletion.** Never delete active or retired chunks
   until exact final size/hash and durable publication receipt exist.
   Deletion itself needs a durable journal and independent confirmation.
8. **Store adapter.** `Store` currently transfers one block as
   bounded memory byte slice. The real SberDisk adapter will need
   create-only session semantics, TLS verification, Authorization
   without token leakage, SDK quarantine and explicit sandbox gates.
9. **Multi-process/distributed ownership.** A Linux flock prevents
   two local writers to the same volume; cross-machine shared mounts
   are not supported and cloud-wide locking is not implemented.
10. **Acceptance boundary.** No claim of completed production
    writable SberDisk FUSE, general torrent support, server-side
    compose, >10 GiB final object or clean cloud after torrent.

## Operating policy

No real cloud POST/DELETE without a separately explicit isolated
sandbox approval; any approved real test object stays <=100 MB
unless the user removes that limit. Never copy or commit JWTs.
Keep production rclone and read-only cloud mounts unchanged.
