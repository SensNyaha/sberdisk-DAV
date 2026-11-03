# v104 — first real-provider cloud SDK write, final publication, source GC, trash quota audit

Date: 2026-11-03. These are **actual observations from the authorized
SberDisk account**, not localhost HTTPS mock claims.

The user explicitly authorized real-provider testing. Operations were
scoped to an already existing top-level `/_go_sberdisk_rwtest_<unique>`
test sandbox. The Authorization credential was read **only by a native
Windows executable on the original authorized computer**; it was never
copied into Docker, the Git repository, a message or a command argument.
Verified TLS and strict official SDK hosts remained enabled. Each
fixture was capped at 1 MiB, below the pre-existing 100 MB limit.

## Live SDK access without moving secrets across security boundaries

`cmd/sberdisk-live-canary/main.go` is a non-FUSE SDK-only Windows canary.
It is cross-built on the offline Ubuntu Docker build environment:

```sh
cd /project
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off \
go build -o /project/sberdisk-v104-live-canary.exe ./cmd/sberdisk-live-canary
```

The executable is **not committed** to Git. It requires a local
`-token-file` absolute path, an exact sandbox root, a unique test ID,
and per-action approval flags. Every SDK upload owns a separate
persistent local SDK upload-session journal and a one-use local
`receipt.json` created O_EXCL before the first cloud POST. A second
`write` action for the same ID is denied.

This Windows canary verifies **real SDK/provider semantics**. It is NOT
a substitute for the Linux FUSE filesystem, whose journal locks and
directory-fsync guarantees are only implemented on Linux.

## Real-provider observations

### Phase A: chunk uploads

The first attempt stopped with HTTP 422 because the target nested
directory was not available. The safe correction was to call
`SandboxWriter.EnsureDirectory` for the nested `chunkfs` and `final`
parents before invoking upload. A new one-use test ID and independent
state were used; the failed ID was not retried.

The second test successfully created **8 immutable chunk files of
131,072 bytes each** (1,048,576 bytes total). Each upload was followed
by an authenticated remote GET and exact byte comparison against the
independent deterministic fixture. One transient GET failure required
a safe resume: remote listing first confirmed the five committed
chunks. A later independent inventory confirmed all eight chunks
present and correct. The resumable action **did not POST an existing
chunk again** and refused pending upload-session markers.

The account's `used.bytes` increased by precisely 1,048,576 bytes
after the eight active chunks were verified.

### Phase B: streamed final vs buffered final

An SDK multipart publication of the ordinary final object, with the
source delivered by `io.Pipe` while remote chunks were fetched
sequentially, returned **HTTP 502**. The SDK retained an upload
quarantine marker. The provider's active listing did not show that
ordinary final pathname afterwards. No POST was retried to the
same ambiguous name.

A separate **new cloud pathname** was tested with a 1-MiB local
memory buffer filled by independently verified remote chunk GETs.
That multipart upload succeeded. The ordinary final object was
independently fetched over the real provider and passed complete
SHA-256, size, and nonzero-offset HTTP Range verification:

```
V104_LIVE_BUFFERED_FINAL_PROBE_VERIFIED
```

This proves provider whole-file upload/readback. It does **not**
establish that a large final object can stream while slowly fetching
remote pieces. The latter is a confirmed unresolved engineering risk.
A bounded producer/prefetch pipeline should be evaluated separately.

### Phase C: active source chunk cleanup

After independent verification of the buffered final, all eight owned
source chunks were removed with the real SDK's `POST /files/delete`,
each followed by read-only absence verification. The final ordinary
file remained readable and independently passed SHA-256 and Range
verification:

```
V104_LIVE_FINAL_ONLY_ACTIVE_OBJECTS_VERIFIED
chunks_deleted=8 final_bytes=1048576
```

The SDK journal still contains **one quarantined session marker** for
the original failed streaming final upload. It was not cleared or
retried. The accepted buffered final has a distinct cloud pathname.

### Phase D: measured effect on quota

Exact one-time API observations:

| Account metric | Before soft-delete | After soft-delete |
| --- | ---: | ---: |
| `used.bytes` | 25,563,928,078 | 25,563,928,078 |
| `all.bytes - used.bytes` | 1,090,053,827,058 | 1,090,053,827,058 |
| `categories.trash.bytes` | 114,907,857 | 115,956,433 |

**Trash increased by exactly 1,048,576 bytes** (the eight source
chunks), while available cloud quota did not increase. The real
provider's ordinary soft-delete does NOT immediately reclaim quota.
This is a critical blocker for repeated large torrent downloads
without an explicit trash-retention/purge policy.

### Phase E: safe trash inspection

Public first-party JS confirms both:
- `POST /trash/files/delete` with `{fileIds}` for selective permanent
  deletion.
- `POST /trash/delete` for an account-wide clear operation. The latter
  must NEVER be invoked by this project.

A public lazy-loaded `TrashPage` bundle shows that the frontend
passes `fileKey:"Trash"` into the `GET /files` query. Read-only
provider tests established that the correct URL parameter encoding is
`filesGroups[]=Trash` (bracketed array), NOT `parent=/trash`
(HTTP 422) or `filesGroups=Trash` (HTTP 400).

The virtual trash listing contained 40 items. It had exactly one
size/name candidate for each of the eight 131,072-byte test chunks.
However trash flattens their `filePath` to `/`, and GET-by-trash-ID
could not independently download their bytes. Names and creation times
alone are **not** sufficient evidence of ownership.

An attempt to invoke real permanent trash deletion was **blocked by
the tool safety boundary before execution**. No permanent deletion
was performed or retried through another path. The eight soft-deleted
chunks remain in the account trash; the prior user's other trash
items were not touched.

## Hardened future selective purge

New SDK code:
- `pkg/sberdisk/operations.go`: fixed-scope read-only Trash group
  listing with query encoding safeguards.
- `pkg/sberdisk/sandbox_trash_receipt.go`: write-once, fsynced local
  `<digest>.trash-owned` receipt of original exact file ID and
  size **BEFORE the first soft-delete POST**.
- `pkg/sberdisk/sandbox_writer.go`: the soft-delete path now stores
  that receipt automatically if a durable SDK journal exists.
- `pkg/sberdisk/trash_purge.go`: selective permanent deletion is
  allowed only when the exact original ID and byte size match a
  previously recorded SDK receipt, a matching trash listing entry is
  independently found, and the operator explicitly authorizes it.
  A second durable, single-object purge intent is recorded BEFORE the
  POST, and the SDK must observe that exact ID absent afterwards.
  There is no retry of an ambiguous permanent deletion.

The original v104 test ran before this new receipt mechanism existed,
so its eight trashed chunks are deliberately ineligible for automatic
permanent purge. They are accounted for, not silently reclassified
as safe to delete.

Unit/mocked tests verify the original-ID journal, duplicate
soft-delete rejection, rejection of wrong ID/size or missing approval,
the original-ID record being present before POST, an exact targeted
`/trash/files/delete` payload, and absence verification afterward.
The **real permanent-delete endpoint has NOT been exercised**.

## Current status and next steps

1. **PROVEN LIVE:** authenticated SDK upload of several immutable
   chunks, independent remote GET/readback, one ordinary buffered
   final object, HTTP Range readback, and separate active-space
   source cleanup. Account quota/trash behavior measured exactly.
2. **NOT YET PROVEN LIVE:** slow-source streaming finalization,
   automatic FUSE restart and stock Transmission onto the REAL
   mounted SberDisk backend, large single-object ceilings,
   safe permanent trash purge and actual quota reclamation.
3. The SDK-only Windows fixture is not a production crash-durable
   Linux FUSE canary. Linux private journal and credential provisioning
   remain a separate deployment acceptance gate.
4. Preserve the original failed streaming upload's uncertain SDK
   marker. Never retry its same pathname until independently reviewed.
5. Never clear the whole SberDisk trash to recover test quota. The
   user account contained other items in trash before these tests.

For latest runnable fixture syntax see `cmd/sberdisk-live-canary/main.go`;
real credentials must remain in an authorized private local file,
not in project scripts, Git or Docker image layers.
