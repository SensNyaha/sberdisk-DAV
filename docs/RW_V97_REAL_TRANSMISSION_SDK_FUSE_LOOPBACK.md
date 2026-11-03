# v97 — stock Transmission through kernel FUSE and real SDK HTTPS loopback

Date: 2026-11-03. **Entirely offline from SberDisk**, using only loopback HTTP(S)
network endpoints. No account token, real cloud POST/DELETE, public tracker,
external torrent peer, or user file is involved.

## End-to-end path

\`\`\`
local webseed (127.0.0.1) → stock Transmission 4.0.5
  → kernel FUSE filesystem
  → chunkfs immutable random-offset block engine
  → production go-sberdisk SDK (cookie/session multipart)
  → pinned official HTTPS hostnames transparently mapped to a
    localhost TLS test server
  → independent SHA-256 comparison before and after finalization
  → journaled per-chunk garbage collection
  → one ordinary final cloud-emulator object per completed file
  → FUSE remount → byte-exact normal-file readback
\`\`\`

This combines three earlier, separately tested boundaries:
- v95: actual Transmission → real FUSE → offline block store;
- v96: real FUSE → real SDK → HTTPS test emulator;
- v97: **Transmission → real FUSE → real SDK → HTTPS emulator** together.

## Test implementation

\`integrations/chunkfuse/backend_transmission_sdk_integration_test.go\`
provides \`TestV97RealTransmissionKernelFUSESDKHTTPSLoopback\`.

The test creates its own tiny private multi-file \`.torrent\` with the
installed \`transmission-create\` CLI. The private HTTP tracker returns
an EMPTY peer list, and the webseed serves byte ranges of two independently
generated fixtures through \`httptest.NewServer\` on 127.0.0.1.
A stock \`transmission-cli\` client downloads the torrent to a mountpoint
created by \`runMultiWithStore\`, using \`chunkfs.SberDiskAdapter\`.

The SDK is the actual production SDK, including
\`NewSandboxWriterWithJournal\` and its strict session-quarantine
semantics. The outbound HTTPS transport is a cloned **TEST-ONLY**
\`http.DefaultTransport\` which rejects every host except the three
pinned official SberDisk API/download hostnames, dialed to the in-process
HTTPS emulator. Only this mock's self-signed certificate skips TLS
verification; no insecure-TLS option is enabled in the product CLI.

After Transmission reports verification complete through its
\`-f\` hook, the test independently compares both mounted files'
size and SHA-256 to the seed originals. It stops Transmission,
unmounts FUSE, invokes explicit per-file \`finalize\` and \`cleanup\`
through the same shared codepath, then remounts the original
journal and verifies both normal files again.

The final mock inventory must contain **exactly two final ordinary
objects** under the dedicated test root, and **zero** source
\`chunkfs/\` objects. The SDK upload journal must contain **zero**
pending session markers.

### Proven acceptance (first test execution)

\`\`\`
V97_REAL_TRANSMISSION_KERNEL_FUSE_SDK_HTTPS_FINAL_GC_PASS files=2 bytes=1310720 uploads=24 deletes=22
PASS
\`\`\`

- Two files totaling 1,310,720 bytes (1.25 MiB).
- Per-file staging budget: 256 KiB.
- Aggregate staging budget: 512 KiB.
- 24 upload operations using official SDK, including two final objects;
  22 SDK deletion operations.
- Independent byte identity before and after finalization, and after
  unmount/remount.
- No real SberDisk traffic or mutations.

The integration test uses \`go test -race\` and is skipped gracefully
on systems without real Linux FUSE or the stock Transmission binary.

## Reproduce in the existing Ubuntu development container

\`\`\`sh
cd /project/integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off \
  go test -race -count=1 -timeout=180s \
  -run TestV97RealTransmissionKernelFUSESDKHTTPSLoopback -v ./...
\`\`\`

For the separate v95 real Transmission crash recovery acceptance test:

\`\`\`sh
V95_INJECT_CRASH=1 sh testdata/v95_transmission_real_client_offline.sh
\`\`\`

## Important remaining limits

1. This is a local, mocked cloud test. There has NOT been a production
   successful full torrent download to a real SberDisk account.
2. The real API's upload session expiration, maximum *one ordinary
   final object* size, throttling, chunk delete-to-trash semantics and
   free quota response must be tested separately.
3. This does NOT establish measured transfer speed or data amplification
   over a VPS → SberDisk WAN link. Under network latency, each randomly
   overwritten block can cost extra cloud GET and immutable POST.
4. The live guard still limits individual test files to
   **100,000,000 decimal bytes** and reserves 2 GiB of local SSD
   headroom. It is not yet a full 1 TB provider-backed deployment.
5. Completion notification depends on the genuine torrent client's
   verified completion hook; FUSE does not infer it from close or fsync.
6. The virtual filesystem currently lacks some POSIX features and
   physical-quota accounting needed for general-purpose production
   use. Stock Transmission and measured offline test workloads have
   passed, not all possible torrent clients and modes.
7. The real provider's deletion may move old chunks into trash.
   A successful SDK delete API response alone does NOT prove permanent
   quota reclamation.

Do not label the project production-ready before dedicated live
test-sandbox validation and a clean negative-fault suite.
