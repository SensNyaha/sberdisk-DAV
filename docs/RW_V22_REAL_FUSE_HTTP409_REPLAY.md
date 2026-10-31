# v22 — real Linux FUSE recovery after HTTP 409 upload-session response

Date: 2026-10-31. **Offline acceptance PASS**.

This is an integrated regression test for the SDK v20
security correction: a 409 during session creation is ambiguous,
not proof that the provider cancelled/resolved an upload session.

The actual `integrations/rclone/fuselab/lab.go` offline-only
backend was extended to provide a `conflict` fault response:
`POST /upload/multisessions` receives HTTP 409 after the mock
records exactly one request. The isolated PowerShell driver
`scripts/test_v18_fuse_sdk_quarantine.ps1` now accepts
`-Fault conflict` alongside HTTP 503 and TCP disconnect.

The test used NEW isolated Docker named volumes and two separate
Linux kernel FUSE containers:
- Prefix: `sberdisk-v22-20261031-fuse409-a1`.
- `--network none`; no JWT, SberDisk network or production mount.
- `--cpus 2 --memory 2g --memory-swap 2g`.
- `--vfs-cache-mode=writes --vfs-write-back=5s`.
- Dedicated `/dev/fuse`, `CAP_SYS_ADMIN` and unconfined
  AppArmor inside the test containers only.

Sequence:
1. Mount real Linux `fuse.rclone rw` and write 1 MiB zeros
   using `dd` through the kernel filesystem interface.
2. VFS calls real `backendrw.Fs.Put` and SDK
   `SandboxWriter.Upload`. The SDK fsyncs its journal marker
   before the loopback mock receives one session POST.
3. The mock returns HTTP 409. The corrected SDK retains the
   marker and returns `ErrSandboxUploadOutcomeUncertain`.
4. Kill the test rclone process with SIGKILL; delete the first
   container while preserving its journal, cache and mock volumes.
5. Create a second, fresh FUSE container with the same volumes.
6. rclone recovers its pending disk-cache item. The SDK rejects
   each replay BEFORE HTTP or source streaming.
7. Verify exactly ONE recorded session POST total, no additional
   GET or multipart POST, pending marker retained, and unchanged
   full 1 MiB cache data SHA-256.

Observed output:

```text
V18_REAL_FUSE_MOUNTED_PHASE_prepare
V18_FUSE_SDK_QUARANTINE_PHASE_prepare PASS sessions=1 attempts=1 blocked=1
V18_REAL_FUSE_MOUNTED_PHASE_recover
V18_FUSE_SDK_QUARANTINE_PHASE_recover PASS sessions=1 attempts=3 blocked=3
V18_REAL_FUSE_VFS_SDK_QUARANTINE_PASS fault=conflict
```

Both FUSE containers were removed successfully. Named volumes
`sberdisk-v22-20261031-fuse409-a1-{journal,cache,mock}`
remain intact and are valid targets for read-only v21 monitoring.

SHA-256 of cached 1 MiB fixture:
`30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58`.

## Do NOT infer real provider contract

A local HTTP mock can test SDK policy and rclone/FUSE restart
behavior but **cannot establish the real provider's server
session expiry, cancellation, conflict or idempotency contract**.
No SberDisk POST/rename/delete was executed. Real cloud RW
remains experimental. The existing production
`/mnt/sberdisk` is still `fuse.rclone ro`.
