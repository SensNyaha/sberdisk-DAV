# Changelog

## 2026-10-30 — pre-v1 read-only candidate

- Expanded existing Go SDK: paginated listing, parent-based lookup, stream
  downloads, guarded Range resume, typed HTTP errors, bounded GET retry,
  cancellation and 401 token-source refresh hook.
- Added AuthManager with five-day pre-expiry trigger, atomically swapped
  token store, concurrency control and action_required fallback.
- Added private overlay mTLS auth-agent and remote JWT pull CLI.
- Added a native rclone fs.Fs/fs.Object backend with explicitly disabled
  writes; custom rclone build targets rclone v1.75.2 and Go 1.26.
- Added mocked SDK tests, auth manager tests, docs, sample systemd units and CI.

### Not implemented / blocked

- Interactive Sber ID chromedp bootstrap and unattended local/remote login.
- Write API payload contracts: upload sessions, mkdir, rename, move, delete.
- Live SberDisk rclone lsf/copy/mount/Range verification and FUSE smoke test.
- Public repository module path (starter uses example.com/go-sberdisk).
- Formal release v1 acceptance criteria.

## 2026-10-30 — dynamic rclone module integration test

- Added the Ubuntu 24.04 container build/test harness.
- Built a rclone v1.75.2 host WITHOUT linking the SberDisk backend;
  compiled the Go backend as a separate dynamically loaded .so module.
- Verified plugin absent without `RCLONE_PLUGIN_PATH` and present with it.
- Verified `lsf`, `copy`, FUSE `mount` and read-only enforcement
  through a local HTTPS test double, not the live cloud.
- Captured the Ubuntu-matched rclone host and plugin in `dist/rclone-ubuntu24.04`.

## Native rclone plugin release hardening

- Fixed live SberDisk signed downloads through the pinned download host.
- Verified real FUSE reads at offsets zero and four MiB.
- Added signed URL refresh-on-401/403, with single retry and file ID checks.
- Created immutable plugin upgrade and read-only remount helpers.
- Added CI validation for a separately loaded Go plugin.
- Created local Git history and ignored secrets/binaries.
