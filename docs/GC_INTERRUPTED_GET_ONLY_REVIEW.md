# Interrupted source GC: independent, non-mutating provider review

## 2026-11-24 — real provider proof

The production CLI from the exact `fb11689` archive passed the
GET-only gate on a disposable native Docker copy in 420.51s.
Verified TLS, two full final hashes, 58 full original source hashes
and 48 exact original Trash identities passed. All source state,
transaction, fence and SDK evidence matched byte-for-byte, except
for the copy's cumulative ledger. It advanced from 6321012843 bytes
over 2830 operations to 6845300859 bytes over 3062 operations under
the original 12 GB ceiling. The source copy and its ledger were
preserved. No cloud POST was issued. The runtime exited with no OOM
and discarded its temporary credential. This observation and the
private build receipt are retained under `dist/fb11689-interrupted-gc/`.

The purge planner and executor use batched Trash scans for untouched
targets. The SDK checks every local pre-delete receipt and refuses
prior purge evidence before using the network. The executor checks
confirmed targets in separate batches only after it verifies their
immutable attempted and absent receipts. It must prove their original
IDs are absent throughout the active-parent and complete Trash checks.
Unresolved attempts still receive individual recovery observations.
Each permanent POST uses its own exact ID and durable attempt record.

The transport regression cut five Trash reads to one for five exact
untouched candidates and confirmed zero purge POSTs during planning.
The SDK refused a prior uncertain attempt before any GET. Full SDK
and ChunkFS race tests passed in 31.145s and 44.293s. The focused
ChunkFUSE race suite passed in 160.501s, with vet and a CLI build.
The sealed `3b33047` archive subsequently passed the full Linux
root, rclone and ChunkFUSE race suites, vet and both CLI/helper builds
in 1026.53s. ChunkFUSE reported 435 named passes and 83 gated skips.
These results are offline. Live purge for the 106-source scope
continues to require the completed soft-delete receipt and fresh
provider Trash and quota proof.

The 106-target Linux regression exercises the SDK and local HTTPS
pagination with two protected ordinary finals and one unrelated Trash
entry. Initial review uses four Trash GETs for 107 entries across two
target batches and two pages. Five passes confirm 24, 24, 24, 24 and 10
purges with an owner reopen between passes. The test checks exact source
confirmations, recovered quota, the unrelated Trash entry, both final
byte sequences and a completed GET-only review with zero additional
POSTs. The case passed with race detection in 48.42s. The focused
purge suite had 52 passes and seven gated skips in 182.528s, with vet
and the CLI build passing. The existing SDK-backed kernel FUSE test
also passed in 3.293s with race detection.

For a paused five-target purge with two confirmed receipts, the updated
SDK used two Trash GETs for the confirmed and untouched groups. The
previous build needed three. A failed confirmed-group read discards all
results. Missing completion evidence, the same ID reappearing in Trash
or active-parent restoration during the scan all cause refusal. The
observation carries the original path-reuse result and issues no POST.
SDK and ChunkFS race passed in 31.998s and 48.635s. The focused
Linux race suite passed in 249.559s with 90 passes and 11 gated skips,
including the 106-source case, SIGKILL recovery and kernel FUSE. The
CLI build and all three package vet checks passed.

The offline `scripts/audit_purge_receipt_chain.py` auditor accepts the
106-source case with `--original-plan` and `--original-plan-sha256`.
It binds the five purge receipts to that original GC inventory and the
completed soft-delete receipt. It checks all six deterministic cold read
hashes, the terminal snapshot, the measured quota delta and the cumulative
ledger. Add `--rotation` when the purge copy used a separate offline budget
increase. The 69-source path and its separate cold follow-up still pass
against their preserved real receipts. The complete Python suite passed
122 tests, including five new multifile cases.

## Purpose and proof boundaries

The `review-interrupted-completion-gc` command is a **GET-only
verification gate**, separate from GC resume, GC recovery and purge.
It handles an existing `blocked` or `paused` transaction with a durable
manual pass limit or a scoped owned admission. **Every** recorded source
attempt must be `confirmed`. An `intent` whose POST outcome is unknown
causes immediate refusal.

For the retained 2026-11-23 384 MiB two-file SberDisk test, the
original plan is SHA-256
`3633b22b2f1421bf3dd58a01fab670bf18761eed9f4fc2715f1fd3a8ca7b2018`.
The interrupted transaction is `blocked`, with **48 confirmed**
source objects and **58 unattempted** sources. The local SDK/manifest
cross-check independently passed 117 Python tests at commit
`0e43be1`; that local proof does not establish current cloud state.

## What the new provider review checks

1. The exact approved original v1 dry-run plan, state, queue and
   SHA-256. An active `gc-active.json` fence for that plan must exist.
2. A durable transaction in `paused` or `blocked` phase,
   with at least one prior confirmation but not yet complete. An
   uncertain `intent` or another plan/fence is refused.
3. Namespace/queue fingerprints, verified final metadata, manifest
   source/reference parity and original final publication identities.
   For a scoped owned transaction, the original owned policy admission
   and every source's immutable SDK upload receipt must also match both
   before and after the provider checks.
4. Every retained final object, read **in full** over verified TLS,
   with exact size, full SHA-256, and matching provider object identity
   before and after the read.
5. Every **unattempted** original source object, independently read in
   full with exact ID, size and SHA-256, with stable identity.
6. Every **confirmed** source ID, through the writer-free SDK
   `InspectOwnedSoftDeletes` batch path: all original durable pre-DELETE
   ownership receipts must first match exact ID/size/path, the original
   active parent is checked before **and after** the complete provider
   Trash pagination, and each source is matched by original ID, size
   and name in the genuine Trash group. A maximum of 64 objects is
   checked per batch; a failed batch never silently falls back to
   single-ID inspection. Path disappearance alone never counts.
   The offline emulator retains the separate single-ID fallback.
7. Original GC transaction, active fence and selected manifest bytes
   are unchanged after all checks. On any failure, **no new delete
   attempt** is dispatched and the owner remains blocked.

The result line `CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS` reports counts
only, including `cloud_mutations=0` and
`resume_authorized=false`. This is a fresh observation, **not**
permission to run `resume-completion-gc`, modify the owner policy or
permanently purge any object.

## 2026-12-04 large owned confirmed-prefix review

The earlier CLI refused a stopped mounted GC transaction when its
`MaxSourcesPerPass` was zero. Scoped owned cleanup has a separate durable
admission instead of that manual pass limit. The current review accepts
a blocked owned transaction with a confirmed prefix and remaining
sources, and still rejects an uncertain attempt before spending payload.
It verifies both the existing owned admission and all original upload
receipts. The same receipt validation serves scoped purge.

The TLS fixture recovered an applied response loss without a second
POST, then modeled a clean stop before the third removal. The previous
code refused that confirmed prefix. The new review verified its two
Trash IDs, two active sources and the full final. The transaction,
fence, manifests, policy and SDK files remained byte-identical. Missing
upload provenance or a missing policy ledger failed before metered
reads. The focused profile passed under race in 32.832s, including the
new 1.59s case, and vet and CLI build passed with a one-vCPU, 2 GiB
container and zero memory events. This verifies the read-only reviewer.
The running real 3 GiB owner has its original binary and limits.

## Safe one-use live execution on an independent state copy

Run only within a separately prepared, unmounted native Linux Docker
copy of the stopped actor's `/data/large-multifile` directory.
Keep the original owner volume and immutable actor archive untouched.
Mount the native copy and pre-existing SDK journal as private data
rather than restarting the failed writer. A separately mounted,
temporary 0600 `/run/sberdisk/token.json` is required; do not
log, copy to this repository or persist it in the Docker volume.

Copy the original raw `snapshot/review.json` bytes to an approved
private path, such as `/data/approved-gc-plan.json` on the copy.
**Do not regenerate or rewrite JSON**; the byte-for-byte SHA must match
the original fixed digest. Preserve the transfer ledger from the
original data copy (the retained snapshot showed 6,321,012,843 bytes
reserved out of 12,000,000,000; do not reset or enlarge the ceiling
without its own review).

Invoke the CLI built from the new source with the following values
*inside* that isolated container (no deletion approvals supplied):

```bash
chunkfuse \
  -backend=sberdisk \
  -action=review-interrupted-completion-gc \
  -multi \
  -state=/data/large-multifile/state \
  -completion-queue=/data/large-multifile/queue \
  -mountpoint=/data/large-multifile/mnt \
  -sandbox-root=/_go_sberdisk_rwtest_v148multifile_1d1a018923e34d00 \
  -sdk-journal-dir=/data/large-multifile/journal \
  -token-file=/run/sberdisk/token.json \
  -gc-plan-file=/data/approved-gc-plan.json \
  -gc-plan-sha256=3633b22b2f1421bf3dd58a01fab670bf18761eed9f4fc2715f1fd3a8ca7b2018 \
  -block-bytes=2097152 \
  -stage-max-bytes=201326592 \
  -total-stage-max-bytes=201326592 \
  -max-live-file-bytes=268435456 \
  -max-live-transfer-bytes=12000000000 \
  -network-max-requests=2 \
  -network-rate-mibps=4
```

For this real two-file fixture, the 58 active sources total
121,634,816 bytes and both protected finals total 402,653,200 bytes.
A full original-content proof therefore has a minimum planned
payload of **524,288,016 bytes** (500 MiB + 16 bytes), excluding
additional metadata and incidental verification requests.
The 48 confirmed originals fit in one batch; for two active
source parents and two Trash pages, a stable provider should
need approximately **six parent/Trash-list GETs** (four parent
reads around one two-page Trash scan), instead of many separate
Trash-list searches. Actual request counts depend on pagination
and remote state and have not yet been measured on the provider.

The CLI obtains a **writer-free** SberDisk adapter with normal TLS
verification. The read-only scan reserves its read payload on the
existing cumulative transfer ledger and does not refresh the old
plan or auto-resume. A source/final read, metadata GET or exact Trash
lookup may fail on provider 502, timeouts or changed identities.
Keep the failed review as evidence; retrying **GET-only** independently
is distinct from repeating a mutation. Never treat an error or a
partially completed scan as a pass.

The review may write *local* queue binding/transfer-budget metadata
on its disposable container copy; `cloud_mutations=0` is specifically
a claim about cloud POST/DELETE, not a blanket zero local-write claim.
Record and compare the source copy's transaction/fence/manifests and
the output. There is no automatic Trash purge, no account-wide
deletion and no permission to clear the GC fence.

## Offline regression coverage

`go test -race -count=1 -run TestInterruptedGCReview -v .` covers:

- Complete read-only proof of original finals, remaining sources and
  confirmed deleted IDs, with immutable transaction and active fence;
- Missing not-yet-deleted source and reappearance of a confirmed source;
- Metadata HTTP 502 on final identity and on exact Trash lookup;
- Unknown `intent` rejection, blocked-phase observation without
  transition to `recovered`;
- Original approved SHA binding, actual offline CLI invocation,
  no-cloud-mutation result, and rejection of mutation approval flags;
- Queue/binding drift induced during an otherwise valid provider GET,
  rejected by a mandatory second full dependency-graph validation;
- A single multi-ID batch for confirmed sources; HTTP 502 rejects
  the entire batch without falling back to single-ID checks, and a
  shortened batch result is rejected;
- SDK batch regression on 48 originals across two parents and two
  Trash pages, with exact receipt validation, page drift, changed
  provider ID/size/name, HTTP 502 and restored objects before
  and after the Trash listing;
- Live-role admission without an SDK writer.

These fixtures are **offline** and contain no real SberDisk secrets.
Live two-file provider verification remains open until the safe
read-only command completes with its own fresh evidence.
