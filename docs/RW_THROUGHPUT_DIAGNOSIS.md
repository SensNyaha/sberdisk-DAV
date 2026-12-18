# RW throughput investigation

## VPS state observed on 2026-12-18 21:17 UTC

Read-only inspection found two active write paths:

- `/mnt/sberdisk` is `fuse.rclone rw`, backed by the `sberdisk_rw` account
  plugin selected by the `90-account-rw.conf` drop-in. The active mount uses a
  512 MiB full VFS cache, 2 s write-back, one transfer, and `--bwlimit 2M`.
  The token is in tmpfs with owner `sberdav:sberdav` and mode `0600`; a
  top-level listing succeeded as `sberdav`. The prior release snapshot that
  describes this mount as read-only is stale. No production config or mount
  was changed during this inspection.
- `/mnt/sberdisk-torrents` is a separate active ChunkFUSE mount backed by an
  isolated test inbox. Its configured application limit is 2 MiB/s, with
  2 MiB blocks, a 32 MiB per-file stage and 64 MiB total stage.

The host had about 3.15 GB available RAM, no swap, and 11.96 GB free on the
filesystem holding test state. These figures are a point-in-time observation.

## Measurements already available

The isolated 32 MiB ChunkFUSE write used 8 MiB immutable blocks. Local `write`
took 2.622 s (12.2 MiB/s); `fsync`, which waited for provider commits, took
32.269 s (about 0.99 MiB/s of file data). Four source objects were created.
After stopping the writer and reopening read-only, a cold full SHA-256 read
matched the input in 15.089 s (2.12 MiB/s). This separates fast local staging
from slower remote commit and readback.

The durable transfer ledger advanced by 100,663,296 bytes and 12 operations
for a 33,554,432-byte file. The source code deliberately reserves one PUT and
an independent full-block GET for each immutable block; those explain at
least two payload passes. The observed three-pass ledger total is not yet
reconciled with the exact request trace and remains an investigation item.
Do not treat ledger reservations as wire-byte measurements.

The earlier completed qBittorrent file is 2,276,416,686 bytes and has 1,072
current ChunkFUSE blocks. Its prior measured download rate was about 118
KiB/s over 5 h 16 min with 17 external peers. That run does not measure disk
or SberDisk write speed: peer availability can dominate it. The retest mount
also had a 2 MiB/s application cap. The account-wide rclone mount has its own
2 MiB/s `--bwlimit`, which is a cap, not evidence that the provider sustains
that rate. Neither setting explains a measured 100–200 KiB/s by itself.

The FUSE owner fix in this checkpoint sets inode UID/GID to the mount
process's effective UID/GID. Before the fix, default-zero attributes reported
`root:root` for private nodes even when mounted by `sberdav`; this made normal
owner permission checks fail. The two Linux owner-attribute tests passed on
the target VPS, and the Linux/amd64 candidate was built and installed in the
isolated test directory. This permission defect is real, but it does not
explain the prior slow transfer: qBittorrent did complete and store that
2.27 GB file.

## 2026-12-19 read-only legacy large-file gate

The source namespace still contains the original 2,276,416,686-byte file and
has no staged bytes. Its tree and cumulative transfer-ledger hashes still
match the retained review. The first fixed-owner read-only remount refused to
open it because the legacy 100,000,000-byte writable-file cap was also being
used as a read bound. No payload GET or cloud mutation occurred in that
refused start.

Read-only mount validation and writerless SberDisk adapters now accept an
explicit existing-file bound up to the 4-GiB read ceiling. Writable legacy
mounts retain the 100-MB file cap. A writerless transfer budget rejects PUT,
stream upload and chunk-delete calls before recording a reservation. The
focused ChunkFUSE and SDK-adapter tests passed under `-race` in the pinned
Go 1.26.11 Linux container; the SDK-adapter test verifies that the refused
mutation leaves its ledger unchanged. This opens a safe path to copy the
retained torrent source for a loopback webseed; it does not yet measure the
new qBittorrent download.

## Next measurement

Repeat the same existing v1 torrent with a loopback-only HTTP Range webseed
and a fresh, unique SberDisk test root, ChunkFUSE state, queue, and SDK
journal. Disable DHT, PeX, LSD and trackers. Record webseed delivery, FUSE
write, `fsync`, final publication, and cold read separately. Preflight every
path, owner, executable hash, token mode, forced-command restriction and
service-user API access before starting the qBittorrent actor. Keep the
existing production and retest mounts untouched. Preserve the cumulative
source and destination ledgers; never replay an uncertain upload.

Private-network JWT delivery behind NAT is untested, remains optional, and
is excluded from v1 by operator decision. No NAT-auth test is part of this
throughput investigation.
