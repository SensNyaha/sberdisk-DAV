# Interrupted source GC: independent, non-mutating provider review

## Purpose and proof boundaries

The `review-interrupted-completion-gc` command is a **GET-only
verification gate**, separate from GC resume, GC recovery and purge.
It handles an existing `blocked` or `paused` bounded transaction
where **every** recorded source attempt is `confirmed`; an `intent`
whose POST outcome is unknown causes immediate refusal.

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
2. A durable bounded transaction in `paused` or `blocked` phase,
   with at least one prior confirmation but not yet complete. An
   uncertain `intent` or another plan/fence is refused.
3. Namespace/queue fingerprints, verified final metadata, manifest
   source/reference parity and original final publication identities.
4. Every retained final object, read **in full** over verified TLS,
   with exact size, full SHA-256, and matching provider object identity
   before and after the read.
5. Every **unattempted** original source object, independently read in
   full with exact ID, size and SHA-256, with stable identity.
6. Every **confirmed** source ID, through SDK
   `InspectOwnedSoftDelete`: the original durable pre-DELETE ownership
   receipt, consistent active-parent listing and exact provider ID in
   the genuine Trash group. Path disappearance alone never counts.
7. Original GC transaction, active fence and selected manifest bytes
   are unchanged after all checks. On any failure, **no new delete
   attempt** is dispatched and the owner remains blocked.

The result line `CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS` reports counts
only, including `cloud_mutations=0` and
`resume_authorized=false`. This is a fresh observation, **not**
permission to run `resume-completion-gc`, modify the owner policy or
permanently purge any object.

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
- Live-role admission without an SDK writer.

These fixtures are **offline** and contain no real SberDisk secrets.
Live two-file provider verification remains open until the safe
read-only command completes with its own fresh evidence.
