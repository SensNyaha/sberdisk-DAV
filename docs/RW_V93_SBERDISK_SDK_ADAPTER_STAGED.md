# v93 — gated SberDisk SDK storage adapter (compiled, NO live mutation)

Date: 2026-11-03. **Not wired into writable FUSE and not run on
real SberDisk**. No additional JWT access or cloud POST/DELETE was used.

## Implemented adapter

`pkg/chunkfs/sberdisk_adapter.go` provides a typed
`SberDiskAdapter` implementing:

- `Store.PutOnce`: immutable chunk upload via the EXISTING
  `sdk.SandboxWriter.Upload` (create-only, session-journal gated,
  exact multipart Content-Length). No hand-rolled HTTP mutating API.
- `Store.Get`: authorized SDK metadata lookup, signed-link/full
  content GET, bounded whole-chunk read. The chunkfs engine separately
  verifies each SHA256.
- `FinalStore.PutStreamOnce`: the SDK writer uploads one ordinary
  whole-file object using the pre-existing streaming multipart path;
  the chunkfs finalizer independently checks full-file SHA256/size.
- `FinalStore.OpenFinal` and `ReadFinalAt`: read the published object
  through authorized SDK download/range handling without local whole-file
  buffering. Positive offsets require provider HTTP 206.
- `GCStore.DeleteChunk`: existing `SandboxWriter.Remove`, which
  checks the SDK's own upload-session quarantine and uses the observed
  deletion API; `ChunkExists` uses independently checked SDK metadata.
- File keys are strictly mapped into a unique
  `/_go_sberdisk_rwtest_.../chunkfs/...` or
  `/_go_sberdisk_rwtest_.../final/...` sandbox root. Invalid roots,
  directory traversal, unrelated prefixes or non-regular files are
  rejected; the Volume loader further pins block keys to its own
  random volume namespace.
- Constructor requires a pinned official SDK `Client` and the
  operator-provided `SandboxWriter`; no automatic creation of the
  cloud sandbox, no SSO automation, no certificate validation bypass.
- Default safety ceiling `DefaultLiveObjectMax = 100 MiB`.
  Caller sets a chunk size cap no larger than 16 MiB and the
  final-object limit at most 100 MiB. This is a test safety bound,
  NOT a claim that the provider rejects larger files.

The existing SDK writer must be built through
`sdk.NewSandboxWriterWithJournal(c, root, persistentJournalDir)` before
any mutation is allowed. An adapter with no writer can read but cannot
upload/delete. Supplying a writer without its durable journal causes
the SDK itself to reject uploads.

## Important outstanding work

1. This adapter has **not** been plugged into the FUSE mount CLI
   and therefore cannot accidentally mutate real cloud objects by
   selecting `-multi`. The FUSE CLI still constructs only
   `chunkfs.OfflineStore`.
2. Run a loopback SDK integration suite for chunkfs adapter before
   introducing a gated production mount mode. The current unit tests
   check sandbox scoping, path validation, missing writer rejection
   and size gates without network.
3. Any future live mount MUST require separately explicit approved
   test sandbox root, private token path, SDK journal directory,
   a hard traffic budget and an affirmative opt-in for cloud writes
   and subsequent deletion. Retain default TLS verification.
4. The SDK `SandboxWriter.Remove` uses `/files/delete` and moves
   objects into the service trash. That does NOT by itself prove
   permanent erasure from the cloud account or immediate quota
   reclamation; trash purge requires another specifically reviewed
   operation and test-sandbox-only deletion scope.
5. Actual provider upload limits above the web client's ~9.77 GiB
   threshold remain UNKNOWN. The 100-MiB cap must not be removed
   on a guess; large final-file support is not verified.
6. A real qBittorrent/Transmission client, file locking/fallocate
   behavior and full 2-vCPU/2-GiB resource load tests are pending.
7. The user's ongoing torrent files must not be used as a production
   acceptance test; stage with a disposable file under 100 MB.

## Offline build verification

```sh
cd /project
go test -race -count=1 ./pkg/chunkfs
go vet ./pkg/chunkfs
```

No credential values, private cloud filenames or raw server responses
are written to the test output.
