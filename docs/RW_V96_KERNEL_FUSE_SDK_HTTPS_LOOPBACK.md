# v96 — kernel FUSE + SberDisk SDK + HTTPS emulator in one process

Date: 2026-11-03. Strictly **offline** integration. No SberDisk account token or user content is accessed.

## Purpose

Previous milestones individually verified:
- v94: `chunkfs.SberDiskAdapter` uses the production SDK's create-only streaming upload, independent GET verification and journaled deletion against a localhost HTTPS API emulator.
- v95: stock Transmission creates files with genuinely out-of-order POSIX writes through Linux FUSE and the `OfflineStore`, then safely finalizes/removes its temporary objects.

v96 closes the missing interface boundary by exercising **POSIX application I/O → kernel FUSE → chunkfs → real SberDisk SDK client → isolated HTTPS emulator**, including an independent full-object final publication and all source-chunk deletion.

## Fixture

`integrations/chunkfuse/backend_sdk_fuse_integration_test.go` provides `TestV96RealKernelFUSEThroughSDKLoopback`:

- Uses `httptest.NewTLSServer` with modeled `GET /files`, `GET /download/file/{id}` including strict `206 Content-Range`, `POST /upload/multisessions`, `POST /upload/file/{sessionId}`, `POST /files/delete`.
- Instantiates the ordinary production `sdk.New`, `sdk.NewSandboxWriterWithJournal` (private local mode-0700 directory), and `chunkfs.NewSberDiskAdapter`.
- Test-only custom dialer permits **only** the three pinned official SberDisk hostnames, rerouted to the in-process TLS emulator. Any other network destination fails. Test TLS self-signed certificate relaxation is confined to the cloned test transport; production `ClientOptions` is unchanged.
- In the emulated HTTPS endpoint, the incoming multipart upload body is consumed WITHOUT holding the metadata lock: during final streaming the SberDisk adapter reads existing source chunks concurrently.
- Mounts Linux FUSE with `runMultiWithStore(..., adapter, ...)` and a durable namespace bound to the strict test root. Creates `Release/episode.mkv` as a normal file, preallocates its logical length, writes 24 blocks in reversed order, appends tail bytes and calls `fsync`.
- Independently reads byte-exact content through the mounted FUSE filesystem.
- Unmounts the FUSE writer, calls the shared finalization and post-publication cleanup functions against the **SDK adapter**, and verifies the final cloud object.
- Remounts the same namespace and reads the entire file through the kernel FUSE, now served from the verified final object's HTTP range interface, despite its old source chunks being absent.
- Confirms mock cloud contains one final file only and SDK upload-session journal has zero pending entries.

## Observed result

```
V96_KERNEL_FUSE_REAL_SDK_LOOPBACK_FINAL_GC_PASS bytes=98421 uploads=26 deletes=25
PASS
```

- Final object size: **98,421 bytes**.
- Provider SDK uploads: **26** (25 immutable fragments/versions plus one final file).
- Scoped provider SDK delete requests: **25**.
- Remaining provider objects: **one ordinary final file**, identical to the independently generated expected content.
- FUSE remount successfully read that final object using the same stable local namespace.
- The mock network test executes with `go test -race`; mount cleanup is registered for failed assertions as well as successful unmount.

## How to reproduce

Inside the authorized development container with working `/dev/fuse` and `fusermount3`:

```sh
cd /project/integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off \
  go test -race -count=1 -run TestV96RealKernelFUSEThroughSDKLoopback -v ./...
```

This test does NOT require private tokens, external SberDisk connectivity, a real SberDisk sandbox or Internet.

## What remains uncertain

1. v96's HTTPS emulator reproduces observed SDK contracts, not all behaviors of `apigw.sberdisk.ru` and `upload.sberdisk.ru`: final file-size ceiling, upload session expiry, quota, cloud availability and rate limits are still unknown.
2. v95's actual Transmission → FUSE was tested with `OfflineStore`; v96's FUSE → SDK runs with a POSIX Go application. They have both passed separately, but a single **stock Transmission → FUSE → SDK → HTTPS emulator** scenario has not been exercised yet.
3. The actual provider's `/files/delete` may move objects into trash. Whether old chunks are permanently erased and quota reclaimed requires separately controlled real-cloud tests.
4. Live mutations, even limited to 100,000,000 bytes, must remain in an explicitly authorized disposable account sandbox and require the existing command-line approval gates; v96 did **not** invoke them.
5. The latency cost and repeated block re-upload amplification of a remote provider may limit torrent throughput. The localhost test cannot reliably predict VPS-to-SberDisk speeds.

This is an integration milestone, not a production certification.
