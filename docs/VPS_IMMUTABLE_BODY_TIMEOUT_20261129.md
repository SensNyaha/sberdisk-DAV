# Native 1 GiB body timeout: retained failure and bounded GET fix

2026-11-29. The independent real VPS actor `759ec30623794cd3`,
invocation `c98bd4fafdc44d8184647fd4a2d53a02`, sealed source
`3486f84`, failed at **66.1%** after 7126.99 s. This is not a
successful 1 GiB lifecycle or v1 acceptance.

## Observations

During the stall the ledger did not advance for over 11 minutes;
Transmission still printed progress. The stock event thread was waiting
in kernel `pwrite64 -> fuse_direct_write_iter -> request_wait_answer`
for a 16 KiB write. The matching FUSE connection had one waiting request.
The local webseed TCP connections remained established. No signals,
debugger attachment, FUSE abort, remount or restart were used.

The actor then exited with stock EIO. The owner reported:

```text
CHUNKFS_PROVIDER_FAILURE http=0 uncertain=false stage=signed_download cause=timeout
CHUNKFS_FUSE_IO_FAILURE operation=write cause=timeout read_phase=download_body
```

The exact earlier transport mechanism is not proved. The known code defect
is that the SDK intentionally has no total streaming body timeout; an
immutable-block GET could exhaust the entire ten-minute detached
post-PUT context before its existing retry could start.

## Terminal evidence

The new journal-bound collector from `77dd995` collected the same failed
invocation after the cgroup and mount disappeared. The controller had
recorded mount_absent=false at its earlier teardown point; do not rewrite
that observation. The later terminal collector proved both absent.
The independent acceptance auditor correctly rejected this failed actor.

| Evidence | Value |
|---|---|
| Local inventory entries | 6784 (files and directories) |
| Verified original source refs / receipts | 590 / 590 |
| Verified staged records | 6144 / 100646913 bytes |
| Extra pending Volume block | 18 |
| Pending SDK markers | 0 |
| Pending block SDK upload receipt | ID 1516805461, 4194304 bytes, exact path/size/SHA |
| Receipt SHA-256 | 51798aff6818f6a8b7386f7a245e45f208c1bc8501da9df1fe8b460f86cdd024 |
| Pending source SHA-256 | d3a4a867d367f9894453dbdfc613f1a5dbba5214c7c905d1a8ec7afbddd873e1 |
| Local staging records covering pending block | 32 |
| Ledger | 16156458971 / 64000000000 bytes / 5647 ops |
| Peak memory | 233684992 bytes; all memory events zero |
| Final / GC / purge | absent / zero / zero |
| Production RO | PID 2123201; active; zero restarts |

The additional owned receipt is a local SDK-confirmed upload, not a new
independent full provider GET. The Volume pending remains. No POST was
repeated, no cloud GET or mutation was made by the diagnosis, and the
ledger was not altered. Any follow-up must use separately reviewed exact
GET evidence and a copied checkpoint, preserving accumulated spend.

Exact terminal review SHA:
`277d8f6905c10444c176a83ddc8e20e84b7e8bf8263649cb4956cbcb6617e8e9`.
Inventory:
`e44d41b1cbca50d21ebd8f1fae7b90a1ee3a8d742d60461fddbb50b7ef4f0749`.
Raw journal:
`6fd0c8bf49046e9af90a9f715274ecfa53e22a7d3e44d3c38012f130f7480547`.
Controller:
`39a4b9a8f4c04cbf489c27df75fe297c02e8e3b444fd7ab5981aae694fcf17ef`.
Matching copies reside in ignored `dist/vps-fresh1g-759ec30623794cd3/`.

## Product changes

- Each immutable-block download (max 16 MiB) gets a two-minute child
  deadline covering response headers and body. Metadata lookup and
  large ordinary-final streaming are unchanged. The deadline is a
  conservative engineering default, not a measured provider SLA.
- Classify the child timeout against the original parent context.
  Existing signed verification retry can proceed only while the
  parent remains live, with a fresh durable reservation. No added
  retry count, no ordinary signed-body retry policy change, no POST retry.
- Mounted writes now emit a bounded `CHUNKFS_SLOW_WRITE` diagnostic:
  after 30 seconds, then up to two further reports 60 seconds apart,
  and a final return marker for a slow request. Request-local atomic
  phases distinguish namespace/volume admission, block assembly, intent,
  upload, verification and local commit/prune. No paths, offsets, data,
  tokens or signed URLs are emitted. The tracker carries through the
  detached commit context. It does not impose a new write cancellation.

## Validation

- Local isolated TLS partial-body stall tests: transient recovers with
  one upload and two separately budgeted GETs; persistent stalls preserve
  pending, single original upload, and staged bytes; retry budget refusal
  performs no additional GET. All three pass with race detector.
- Four focused write-progress tests pass with race detector: phase
  propagation through actual pressure flush, context isolation, quiet
  fast return, bounded slow reports. Focused vet checks passed.
- Original failed actor remains immutable, no new real 1 GiB launch.
  The deadline fix still needs new native/live acceptance.

- Full offline Linux ChunkFS race suite passed in 124.690s; vet passed,
  container exit 0 and OOMKilled=false.

## Retry before a rewrite intent

A partial block rewrite or tail truncation may need to read the previous
immutable generation. That read now also uses the existing single retry
for a signed body timeout. Each attempt keeps its two-minute download
deadline and goes through the same durable transfer budget. The FUSE
caller's context still governs the operation during this phase. A failed
source read leaves the old reference and staging intact before a new
write intent can be persisted. The ordinary range-read and POST policies
are unchanged.

The rewrite regression covers a transient body timeout, two failed reads,
and refused retry admission. It checks the old block and staged bytes on
failure and the exact GET, PUT and cumulative ledger counts in all cases.
The Linux ChunkFS race checks took 8.24s, including the TLS body deadline
test after PUT and truncation cancellation. The one-CPU kernel FUSE checks
passed in 9.92s with stock Transmission, pending-write diagnostics and
three ENOSPC boundaries. Vet and owner build passed.

The already running retained VPS actor uses its sealed earlier binary.
At 70.1% it had reserved 18647875547 of 64000000000 bytes over 7261
operations. Its memory peak was 126046208 bytes with no cgroup memory
events. These are observations of progress before the new rewrite retry
is deployed.
