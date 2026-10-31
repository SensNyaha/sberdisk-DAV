# go-sberdisk experimental RW v18 — actual Linux FUSE and SDK failure recovery

Date: 2026-10-31. **Isolated real Linux kernel FUSE mount** tested with
the rclone v1.75.2 `mount` command, native VFS writes cache, actual
experimental `backendrw.Fs.Put`, SDK `SandboxWriter.Upload`, and
durable journal. All fault responses were generated on local 127.0.0.1.

## Security boundary

No token/JWT, SberDisk host, real cloud upload, personal file, or VPS
was involved. The existing production `/mnt/sberdisk` mount was
never changed. The existing older mock FUSE mount was not reused.
Each test used **new Docker containers**, named volumes, and mount
point `/mnt/sberdisk-v18-offline` *inside each isolated container*.
The containers had `--network none`, `--cpus 2 --memory 2g`,
`--device /dev/fuse`, `CAP_SYS_ADMIN` and unconfined AppArmor
(for FUSE use inside the test container only).

A test-only rclone backend named `sberdisk_v18_offline` was
registered by `integrations/rclone/fuselab/lab.go`. It is available
ONLY under `-tags sberdisk_offline_lab`, and runtime gates
`SBERDISK_V18_OFFLINE_FUSE=1`,
`SBERDISK_V17_OFFLINE_LAB=1` and
`SBERDISK_OFFLINE_RW_TEST=1`. The local mutation server binds
`127.0.0.1:0`. The production backend is not modified.

Sources:
- `integrations/rclone/cmd/sberdisk-v18-fuse-lab/main.go`
- `integrations/rclone/fuselab/lab.go`
- `integrations/rclone/testdata/v18_fuse_isolated.sh`
- `scripts/test_v18_fuse_sdk_quarantine.ps1`

## End-to-end test

Each test allocates three brand-new Docker named volumes:
`-journal`, `-cache` and `-mock`. The script refuses to reuse
an existing volume or container name; it retains volumes for
forensics even after successful test completion.

In container #1:
1. Linux `findmnt` reports `fuse.rclone rw` on the dedicated
   mount point.
2. The shell writes **1 MiB of zeros** using a normal filesystem
   write (`dd`) through Linux FUSE.
3. rclone VFS calls the experimental backend's normal `Put`
   and SDK `SandboxWriter.Upload` paths. The SDK writes a private
   `.pending` marker BEFORE contacting the local session API.
4. The mock receives exactly one session POST. In one scenario
   it replies HTTP 503; in another it drops the TCP connection
   without sending HTTP response headers.
5. The SDK returns an uncertain outcome, and the VFS retains the
   unsent cached file. Journal and VFS contents are independently
   checked before exiting.
6. The isolated rclone mount process is deliberately killed, and
   its first Docker container is removed **without removing volumes**.

Container #2 mounts the same test remote and cache in a new Linux
FUSE namespace, with new SDK state. The VFS attempts queued file
writeback without any new user write. Each new `Put` is rejected
by the existing journal BEFORE another GET/POST or multipart call.
The journal marker and a full 1 MiB VFS cache file remain intact.
The cache is checked with SHA-256, not only `stat` or mount listing.

## Actual results and important failure found

### Initial exploratory run — zero writeback delay

With `--vfs-write-back=0s`, the first mount correctly produced
one HTTP 503 and a quarantine marker. On the new mount,
rclone logged **`failed to reload item`** after trying one
journal-blocked upload from its disk cache. The original
1 MiB VFS data file *still existed* with correct SHA-256,
but three automatic retries did not occur in the test window.
This configuration FAILED the original acceptance criterion.

This result must not be silently described as successful.
Immediate writeback changes rclone's reload failure path; do not
recommend `--vfs-write-back=0s` for this experimental backend.

### Controlled run — 5-second writeback delay

Set `--vfs-cache-mode=writes --vfs-write-back=5s`.
With HTTP 503, the real FUSE test passed: one original session
POST, an intact pending journal marker, and two new blocked VFS
writeback attempts after the first container was deleted.
Total observed SDK Put calls = **3**; accepted session count = **1**.
No multipart POST, no extra metadata GET, and no real cloud writes.

Full cache SHA-256 of the 1,048,576-byte zero fixture:

```text
30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58
```

The original initial-loopback 503 run succeeded under test prefix
`sberdisk-v18-20261031-fuse-a3`.

### Lost-response fault

The second successful 5-second-delay test returned no HTTP response
at all: the loopback TCP socket was hijacked and closed after the
accepted session request. The Docker containers were deleted and
recreated, and rclone's VFS recovered the existing cache.

Test prefix: `sberdisk-v18-20261031-fuse-a4`.
The observed result matched the HTTP 503 case: one total session POST,
three total `Put` attempts (one before crash, two after), no second
GET or POST, no multipart upload, one retained `.pending` marker,
and a bit-identical full 1 MiB cache fixture.

| Check | HTTP 503 | Lost HTTP response |
|---|---|---|
| Real `fuse.rclone rw` in both containers | PASS | PASS |
| One session POST before process death | PASS | PASS |
| VFS pending bytes survived container replacement | PASS | PASS |
| New SDK retry blocked before HTTP | PASS | PASS |
| Full 1 MiB SHA-256 read from named VFS cache | PASS | PASS |
| Post-crash SDK attempts (5s writeback) | 2 | 2 |
| New session POST after restart | 0 | 0 |
| Production `/mnt/sberdisk` modified | No | No |

Note that rclone uses exponential retry backoff. With 5-second
writeback, the observed next retry delays were **10 s** and **20 s**.
The acceptance script therefore tests a specific minimum of two
recovery attempts and does not assume unlimited retries in 20 s.

## Repeat independently

Build only the offline FUSE executable:

```sh
cd /project/integrations/rclone
GOPROXY=off GOSUMDB=off go build -tags sberdisk_offline_lab \
  -o /tmp/sberdisk-v18-fuse-lab ./cmd/sberdisk-v18-fuse-lab
```

Copy the binary to a local Windows temporary file via `docker cp`
from the trusted Ubuntu build container. Then use a fresh prefix:

```powershell
.\scripts\test_v18_fuse_sdk_quarantine.ps1 `
  -BinaryHostPath "$env:TEMP\go-sberdisk-v18-fuse-lab-linux-amd64" `
  -Fault disconnect `
  -Prefix "sberdisk-v18-NEW-UNIQUE-ID"
```

The script never overwrites existing named volumes or containers.
It does not delete the named volumes after success; previously
failed/exploratory test volumes are also intentionally retained.
Cleanup is an explicit later operator decision, not part of
automatic crash recovery.

## Remaining production blockers

1. **Real SberDisk** upload-session expiry/cancel/status semantics and
   server-side idempotency are unknown. This mock cannot prove them.
2. Failed VFS writeback may be reported only asynchronously: a
   successful `write`/`close` from a FUSE client does not necessarily
   mean the file is safely stored in the cloud. Applications need
   explicit acknowledgement or readback checks.
3. `--vfs-write-back=0s` showed an unwanted reload failure path.
   v18 verifies the 5-second setting but not all possible timing
   and concurrency races or host power failures.
4. Repeated quarantined files can cause ongoing VFS retry noise.
   Operational alerting and an explicit safe resolution workflow
   are still missing.
5. Server-side overwrite/atomic replacement and POSIX in-place
   updates remain disabled; never host a live database on the mount.
6. No real cloud FUSE upload was made in v18, so the actual server
   remains an unverified final integration dependency.

The default production SberDisk backend remains **read-only**.

## Final instrumented rerun

After changing the test observer to count **only**
`errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain)` as
`BLOCK`, rather than counting arbitrary failures, the HTTP 503
FUSE lifecycle was repeated with fresh volumes under
`sberdisk-v18-20261031-fuse-a5` and passed again.
Both prepare and recover reported correct cache SHA-256,
three total upload attempts, three confirmed SDK quarantine
responses and exactly one session POST.

The failed earlier exploratory cases `a1` (zero-delay reload)
and `a2` (higher retry count than allowed by exponential backoff)
are deliberately NOT erased or misrepresented as successes.
Their stopped test containers and evidence volumes remain isolated.
