# v116 — unfinished stock Transmission crash/resume harness

**Historical checkpoint before 03:13 UTC on 2026-11-16.** The diagnosis
and execution have since advanced; see
[the current v116 report](RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md).
The original observations below describe the earlier unfinished state.

Date: 2026-11-16. **Not accepted. No v116 real API writes were run.**
The current verified project stage remains v115.

## Intended acceptance

The new Linux test uses a 1-MiB independent random private torrent with
64-KiB pieces, a loopback-only webseed and stock Transmission 4.0.5.
The webseed initially gates aggregate response body bytes at 512 KiB.
The intended sequence requires partial FUSE data and at least two remote
blocks, freezes the owned client, waits for no pending immutable/SDK
operation and records an exclusive crash receipt before SIGKILL. Only the
Transmission client is killed; FUSE has a graceful unmount/remount lifecycle.

A new namespace/cache must preserve at least two complete verified pieces.
Transmission then rechecks the same torrent/config/data and fetches only
the remaining parts. Completion must pass explicit fsync, full SHA-256,
fresh-mount full SHA-256, unchanged old block references and ordinary final
verification. A retained ledger caps payload admission at 64,000,000 bytes;
no cloud deletion is implemented in this harness. This would prove one
client crash/recheck case, not a simultaneous FUSE crash, a mid-POST failure,
or production-scale torrent acceptance.

## Observed failures

Two actual offline `-race` runs under 2 CPU/2 GiB with `/dev/fuse` mounted
reached the 90-second partial-state guard and failed. Transmission stayed
at 0% and the FUSE network budget admitted zero backend operations; no
file-volume manifest appeared. The first run ended in 90.59 seconds and
the second in 90.58 seconds. Both jobs returned terminal exit 1; their
temporary `--rm` runtimes ended. They were not restarted on observation
timeouts. No crash, successful partial-piece recovery or final publication
was established by either run.

Local HTTP logs showed announces and a request for the expected fixture,
then requests outside the exact expected file path. The original coarse
logging did not retain those paths/Range values. Adding HEAD support did
not make the second run pass. The cause remains unproven; client buffering
and interaction between the aggregate gate and its requested ranges need
diagnosis, not an assumed provider fix.

Subsequent edits explicitly set the fixture client's `cache-size-mb` to
zero and add bounded local-only path/Range and gate-count diagnostics.
Cleanup now stops the client and mount before closing the backend ledger.
It also retains the gate/mount if that exact client's termination remains
unconfirmed, instead of releasing more fixture data after a wait timeout.
**Those final edits have not been executed or vetted.** Both offline/live
crash tests are explicit opt-ins; a default skip must not be counted as
acceptance. The production SDK/backend code was not changed in this stage.

## Reproduction and next step

`scripts/test_v116_transmission_crash_limited.cmd` prepares an execution
against the existing `go-sberdisk-v103-torrent:test` image with network
disabled, no credential mounts, 2 CPU/2 GiB/zero swap and kernel FUSE.
It sets `SBERDISK_V116_OFFLINE_CRASH_TEST=1`, runs only the offline case
with `-race` and checks all required positive markers so a skip cannot pass.
The script itself is new and unexecuted.

The last requested Docker execution was **not started**: automatic approval
review could not complete because its service usage limit had been reached.
That was a review availability failure, not a safety rejection. Do not bypass
the review through another launcher. Once review availability is restored,
run the offline command, inspect the new bounded diagnostics, correct the
harness and require all positive assertions before any live v116 run.

There is no v116 live-run metadata or cloud sandbox to resume. Earlier
v111-v115 pending state, source objects and final files remain untouched.
