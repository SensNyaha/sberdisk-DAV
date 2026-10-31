# Mobile-data test limit and one-shot 64 MiB FUSE test (2026-10-31)

The operator is away from broadband and uses a mobile connection.
**New test objects must not exceed 100 MB each.** Until this
restriction changes, never execute the 447.55 MiB test scripts.
Prefer a single controlled test; do not repeatedly run uploads.

Single test: `integrations/rclone/testdata/live-rw-fuse-mobile64m.sh`.

- Fixture: 67,108,864 bytes (64 MiB, approximately 67.1 MB).
- Expected traffic for one upload and one independent download:
  at least 128 MiB plus TLS and metadata overhead.
- New isolated cloud subfolder: `rwt64-20261031-mobile01`,
  within the pre-existing unique sandbox root.
- Experimental plugin v7, mounted with its own
  `--cache-dir=/tmp/sberdisk-rw-v7-cache-64m`,
  `--vfs-cache-max-size=512M`, `--vfs-write-back=0s`.
- Old 447.55 MiB pending VFS cache in `/root/.cache/rclone`
  is never mounted or automatically requeued by this test.
- The main production `/mnt/sberdisk` remains read-only.
- Test sequence: one local-to-FUSE 64 MiB write; bounded cloud
  visibility polling; one independent cloud-to-local download
  and byte-for-byte comparison; then delete only test objects.
- On error, stop; no retry of data uploads. Preserve diagnostics.

## Actual single-trial result

**PASS**: `REAL_FUSE_64M_MOBILE_SINGLE_TRIAL_PASS`,
script process exit code 0.

- Mount: experimental v7, isolated cache directory, 512 MiB
  VFS cache maximum; production read-only v6 untouched.
- Exactly 67,108,864 bytes of synthetic test content.
- FUSE write was accepted, file was later visible in fresh
  rclone cloud listing.
- Independent `rclone copyto` downloaded the file.
- `cmp` verified the complete data stream byte-for-byte.
- File and temporary cloud test directory were deleted via
  FUSE; subsequent independent listing confirmed directory removal.
- Total cycle to verified cleanup: **285 seconds**
  (script process runtime approx. 297 seconds).
- `memory.events` after test: `max=0`, `oom=0`,
  `oom_kill=0`; no memory-limit breach.
- Experimental FUSE unmounted after the successful run;
  primary `/mnt/sberdisk` confirmed `ro` and
  `SBERDISK_HEALTH_OK`.
- No test file >100 MB was uploaded.
- Previous 447.55 MiB fixture remains in its separate historical
  cache for debugging; the 64 MiB mount deliberately used its
  own cache directory and did not requeue that fixture.

Historical large-file scripts now fail closed unless the operator
specifically sets `SBERDISK_ALLOW_TEST_OVER_100MB=YES` after
connectivity improves. Do not remove that guard while the user
is relying on mobile Internet.
