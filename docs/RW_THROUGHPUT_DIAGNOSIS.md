# RW throughput investigation

## VPS state before the throughput retest (2026-12-18 21:17 UTC)

The account-wide rclone mount at /mnt/sberdisk was already active as
fuse.rclone rw, backed by the sberdisk_rw account plugin. It used a 512 MiB
full VFS cache, 2 s write-back, one transfer and an explicit --bwlimit 2M.
The token was in tmpfs with owner sberdav:sberdav and mode 0600. A service-user
listing succeeded.

The separate /mnt/sberdisk-torrents ChunkFUSE mount is a different write path.
It had a 2 MiB/s application cap, 2 MiB blocks, a 32 MiB per-file stage and
64 MiB total stage. These settings are not the account-wide rclone limit.

The earlier 32 MiB ChunkFUSE write took 2.622 s to stage and 32.269 s to
fsync. A cold read-only full SHA check took 15.089 s and matched. The transfer
ledger reserved 100,663,296 bytes across 12 operations for 33,554,432 bytes of
input. The request trace for the remaining reservation overhead is still not
reconciled; ledger reservations are not wire-byte measurements.

The previous qBittorrent observation of about 118 KiB/s lasted 5 h 16 min and
used 17 external peers. That measures peer-fed torrent acquisition, not remote
disk writes. The account-RW rclone limit of 2 MiB/s capped uploads at about
2 MiB/s, but it does not explain the old 100-200 KiB/s qBittorrent rate by
itself.

## 2026-12-19 real account-RW torrent tests

Both runs used qBittorrent 4.6.3, the same retained v1 torrent, a fresh unique
account-RW test root and a loopback-only HTTP Range webseed. DHT, PeX, LSD,
UPnP and tracker additions were disabled; the qBittorrent service could connect
only to loopback. The complete payload was 2,276,416,686 bytes. The existing
source seed and its cumulative ledger were preserved.

- At the original 2M rclone cap, qBittorrent finished writing to the VFS cache
  in 93 active seconds. Average local torrent acquisition was 23.34 MiB/s,
  with a peak of about 49.8 MiB/s. This is not the remote commit rate.
  Independent 20 s and 30 s upload windows measured about 2.002 and
  2.003 MiB/s, matching the configured rclone cap. The provider upload
  succeeded on its first attempt.
- In a separate fresh test root at an 8M cap, qBittorrent reached 100% in
  117 active seconds. The account-RW rclone log held at 8.00 MiB/s for almost
  the entire provider upload and recorded upload succeeded try #1. This proves
  the account-RW path can exceed the old 2 MiB/s setting on this VPS and this
  object; it does not establish a provider maximum above 8 MiB/s.
- After stopping the writer mount, a separate cacheless rclone GET downloaded
  the cloud object. Its full size and SHA-256 matched the retained source
  seed. The exact test object was soft-deleted once, reconciled by GET after
  an ambiguous response, selectively purged once and confirmed absent from the
  active tree and Trash. The local VFS-cache and cold-read copies were removed
  only after both matched the source SHA. The source seed and private evidence
  remain.

## Production setting after the retest

The production /mnt/sberdisk mount was changed from --bwlimit 2M to the tested
--bwlimit 8M. The previous drop-in was retained as a root-only rollback copy;
the only config difference was the rate limit. No process had an open file
under the mount and no running container bind-mounted it before the restart.
The service restarted successfully, findmnt still reported fuse.rclone rw, and
the service-user API listing passed afterward. The provider plugin still prints
three non-fatal “no overview data found” messages for optional backend overview
data; the GET listing exits successfully.

## Interpretation and limits

The configured 2 MiB/s production cap was a real upload ceiling. Raising it to
the tested 8 MiB/s removes that particular restriction. The old 100-200 KiB/s
number came from a peer-fed qBittorrent run and should not be used as evidence
of SberDisk write throughput. qBittorrent download speed measures how quickly
torrent pieces arrive and enter the local VFS cache; rclone transfer stats and
successful cold GETs measure provider commit and readback.

The 8 MiB/s result is a tested configuration ceiling, not a measured SberDisk
maximum. Higher sustained rates, mixed workloads, multi-file torrents,
disk-pressure behavior and interrupted account-RW uploads with cold restart
remain separate acceptance work. The ChunkFUSE path also remains a separate
implementation and retains its own 2 MiB/s application limit.

Private-network JWT delivery behind NAT is untested, optional and excluded
from v1 by operator decision. No NAT-auth test was performed during this
investigation.
