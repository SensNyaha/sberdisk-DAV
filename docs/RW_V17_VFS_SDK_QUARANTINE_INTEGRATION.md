# go-sberdisk experimental RW v17 — integrated VFS + SDK fail-closed replay

Date: 2026-10-31. **Offline integrated acceptance PASS** on
Docker Desktop. No SberDisk cloud access, JWT, real FUSE mount,
production backend modification or VPS deployment.

## Why v17 is different

v16 demonstrated real rclone v1.75.2 VFS queue replay into a
local file-backed mock. Separately v11-v15 demonstrated the SDK's
durable quarantine marker. v17 tests both safeguards together:
the actual rclone VFS cache, the actual experimental
`backendrw.Fs.Put`, the actual SDK `SandboxWriter.Upload`, and
a local HTTP mock accepting `POST /upload/multisessions`.

The mock listens ONLY on an ephemeral 127.0.0.1 port; the entire
Docker container runs with `--network none`. There are **no real
SberDisk hosts, credentials, signed URLs or remote cloud requests**.

## Offline-only build isolation

Files:
- `pkg/sberdisk/offline_lab_v17.go`
- `integrations/rclone/backendrw/offline_lab_v17.go`
- `integrations/rclone/cmd/sberdisk-v17-replay-lab/main.go`

The injected client endpoint and mock adapter are compiled ONLY with
`-tags sberdisk_offline_lab`. The default SDK and production rclone
binary builds do not contain these functions. Runtime additionally
requires `SBERDISK_V17_OFFLINE_LAB=1` and
`SBERDISK_OFFLINE_RW_TEST=1`. The SDK allows only literal
`http://127.0.0.1:<port>` without credentials, path or query
in the endpoint URL; tests reject localhost aliases, IPv6,
non-loopback IP, HTTPS, real SberDisk host, userinfo and path.

The mock adapter wraps the normal experimental
`backendrw.Fs.Put` and records the number of actual SDK upload
attempts and errors. Other rclone backend operations use the
existing offline `sberdisk_mockrw` local filesystem fixture,
never the cloud. This retains the full production SDK
session/filename/journal decision path for uploads.

## Reproducible Docker test

Script: `scripts/test_v17_vfs_sdk_quarantine.ps1`.
It creates **three fresh named volumes** per scenario:
`-journal`, `-cache` and `-mock`, and two separate short-lived
Docker containers. All containers have:
- `--network none`
- `--cpus 2 --memory 2g --memory-swap 2g`
- no JWT/token file, no FUSE device
- private journal and VFS cache modes 0700
- rclone v1.75.2 `vfs.CacheModeWrites`

Container 1 writes a deterministic 1,048,576-byte fixture to the
actual VFS disk cache. VFS calls `backendrw.Fs.Put`, which calls
`SandboxWriter.Upload`: a SHA256 pathname reservation is fsynced
before the mock receives a session POST. The mock records that
single POST durably and then simulates an uncertain outcome:
- `-Fault 503`: HTTP status 503
- `-Fault disconnect`: TCP connection closed without HTTP headers

SDK returns `ErrSandboxUploadOutcomeUncertain`; VFS leaves the
file pending for retry. The process exits with `os.Exit(0)`
without calling `VFS.Shutdown()`. Container #1 is removed.

Container #2 is created with the same durable journal and VFS
cache volumes, but a fresh SDK writer, new VFS and new loopback
mock server. It automatically replays pending VFS data: the
instrumented `backendrw.Fs.Put` runs at least **three times**
as rclone backs off across retries. Each time, the SDK sees
the existing `.pending` marker and returns
`ErrSandboxUploadOutcomeUncertain` BEFORE GET/POST, without
reading source bytes or clearing the marker.

## Observed acceptance

Both `503` and `disconnect` scenarios passed after container
deletion and replacement:

| Check | 503 | Dropped HTTP response |
|---|---:|---:|
| Original session POST count | 1 | 1 |
| Multipart upload POST count | 0 | 0 |
| Automatic VFS retry attempts after recreation | 3 | 3 |
| New GET in second container | 0 | 0 |
| New POST in second container | 0 | 0 |
| Journal marker retained | Yes | Yes |
| New cloud file created | No | No |

The source fixture SHA-256 in both scenarios was:
`e6f3f08c33eceb4688e1b0cd03d32ed90bb7c2b29152f2835fd1264e02425f4e`.

Successful acceptance runs use named volumes:
- `sberdisk-v17-20261031-sdk-vfs-a2-*` for HTTP 503;
- `sberdisk-v17-20261031-sdk-vfs-a3-*` for lost response.

Earlier `a1` proved the single retry case; `a2` and `a3`
proved at least three automatic retries. The script refuses to
reuse an existing volume/container name; volumes remain intact
after tests to preserve the quarantine evidence.

## What this does NOT prove

- No real SberDisk server accepted/cancelled an upload session.
  Remote session expiry, idempotency and strict-name conflict
  semantics remain undocumented.
- No Linux kernel FUSE writeback/remount was executed in v17.
  This is the real rclone VFS layer, not the FUSE kernel interface.
- The local test adapter substitutes mock read listings while
  retaining the real experimental Put+SDK upload path.
- No server-side atomic overwrite/replace or in-place writes
  have been enabled. Existing-object overwrite is still blocked.
- rclone will continue retrying quarantined dirty entries in
  background; operational alerting/backoff policy is not yet
  production-hardened.
- This proves fail-closed behavior across container recreation
  on the tested volumes, not host-power-loss durability or
  exactly-once semantics from the provider.

The 100,000,000-byte per-upload SDK limit remains unchanged.
The old 447.55 MiB fixture was never reuploaded. The normal
`/mnt/sberdisk` production mount remains `fuse.rclone ro`.
