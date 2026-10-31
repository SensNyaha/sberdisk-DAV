# HAR upload 469,287,776 bytes — Docker RW FUSE v4 repeat

**Date:** 2026-10-31. Experimental isolated SberDisk sandbox ONLY.
Existing production `sberdisk` plugin v6, `/mnt/sberdisk`, remains RO.

## Observed browser HAR

- One upload session followed by **one** multipart POST.
- File size: **469,287,776 bytes** (447.55 MiB).
- Request Content-Length: **469,288,069 bytes**.
- Upload request duration: around 46.3 seconds in the browser.
- Browser client-side request correlation `id=2` (not always 1).
- Follow-up cloud listing confirmed matching file name/path/size.
- Actual multipart payload content was omitted from HAR due to size.
- **No evidence of multipart chunking/resumability** in this HAR.

## SDK implementation changes in v4

- `SandboxWriter.Upload` uses an atomic, per-writer increasing
  client correlation id instead of assuming id=1.
- `calculateMultipartOverhead` serializes headers, path field
  and boundaries into a counting-only sink. Known file size is
  added to obtain exact `Content-Length` without buffering file
  content; no `Transfer-Encoding: chunked` for streamed multipart.
- Upload still passes bytes via `io.Pipe`, with exact-size
  `io.CopyN` and no automatic retry after uncertain POST outcome.
- Local `httptest` validates the full multipart wire length,
  absence of chunked encoding, client correlation id=2 and
  the 469,287,776-byte analytical length without allocating
  the full file. `go test -race ./pkg/sberdisk` passes.
- Whole project and rclone backend race tests, vet and
  experimental v4 plugin build pass.

## Real test at 2 vCPU / 2 GiB RAM, no swap

Experimental v4 mount: `/mnt/sberdisk-rw-test` with
`--vfs-cache-mode=writes --vfs-write-back=0s
--vfs-cache-max-size=256M --buffer-size=1M`.
The `ro` production mount was not changed.

Script: `integrations/rclone/testdata/live-rw-fuse-har447m.sh`.
It generated 469,287,776 bytes of random data on local test
storage and copied them to a unique `har447m-20261031v4`
subfolder of the isolated SberDisk test namespace.
A separate rclone process polled for the new cloud object,
with intent to download and SHA-256 compare before cleanup.

**Outcome: NOT PASSED.** Local FUSE copy returned successfully,
but independent cloud listing did not show the object after
~594 seconds. The script exited 12
(`UPLOAD_NOT_VISIBLE_FROM_FRESH_RCLONE`).
Do not represent this as verified successful 447.55 MiB cloud upload.

A separate small FUSE diagnostic run also did not produce a
verifiable cloud file during its short check. In contrast, direct
SDK v4 resumed the known empty sandbox, uploaded 16 KiB,
independently downloaded and compared SHA-256, then cleaned its
test file and child directory (`DIRECT_V4_SDK_EXIT=0`).

Observed cgroup memory around 500–512 MiB during the large
pending writeback, memory.events: oom=0, oom_kill=0, max=0.
`/root/.cache/rclone` occupied around 448 MiB.
These figures include page cache and VFS write cache.
Container network bytes sent continued to rise slowly,
which indicates activity but NOT proof of successful upload.

**Do not release to VPS.** This failure currently implicates
large-file transfer reliability / VFS writeback throughput,
possibly cloud network or retries, and has not been diagnosed.

## State and cleanup caution

The test created only these synthetic subfolders under the
dedicated cloud test root:
- `har447m-20261031v4`
- `v4-small-diagnostic`

At the final independent cloud listing the folders existed;
the large file did NOT appear in the cloud listing.
The local RW VFS still held a pending cached file of 469,287,776
bytes. A future background retry may still cause it to appear
remotely, so inspect cloud state before cleanup. Never touch
personal cloud files; do not delete the test root.
The diagnostic scripts intentionally retain test artifacts on
failure for debugging, instead of deleting unverified transfers.

## Next diagnostic gate

1. Enable a dedicated redacted rclone logfile on **only** the
   experimental mount; inspect x509 and HTTP upload errors.
2. Compare direct rclone `copy` (no VFS) with FUSE writeback
   on new isolated test paths; include progress and outbound
   HTTP byte count/latency without logging JWT or file content.
3. Tune VFS cache size to accommodate files larger than 256 MiB,
   and test writeback with the full 469,287,776-byte payload.
4. After independent cloud SHA-256 success, test explicit
   cleanup, interrupted uploads and retries; only then
   consider this size supported for RW FUSE.
