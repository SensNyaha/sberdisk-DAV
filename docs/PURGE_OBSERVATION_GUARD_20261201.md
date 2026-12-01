# Strict purge observations and batch admission

2026-12-01. Follow-up to the exact owned-source GC/purge release gates.
The change is independent of the currently running real VPS actor and
of the other developer's delayed-visibility kernel fixture.

## Defects and scope

Untouched purge inspection wrappers dereferenced their receiver before
checking optional capability. A typed-nil wrapper could panic instead
of returning ErrInvalid. Confirmed and untouched wrappers also admitted
empty and oversized batches to the logical operation budget before the
provider adapter rejected them. The real batch limit is 64.

The generic PurgeAndConfirmOwned fallback, confirmed queue-state
validation and GET-only recovery completion used different subsets of
the same observation flags. A contradictory or incomplete observation
could pass some of those checks. This is a defensive consistency fix,
not evidence of an actual wrong deletion on SberDisk.

Both batch modes now reject absent capability, nil context, and batch
length outside 1..64 before acquiring a network permit or reserving
transfer operations. The exact adapter retains its per-object identity
and SDK journal validation. Nil individual wrapper receivers fail
closed. Valid read-only calls still consume one logical operation and
zero reserved payload bytes; admitted backend errors are charged.

ConfirmedOwnedPurge is the shared acceptance predicate for the generic
confirmation fallback, terminal confirmed queue state, and GET-only
recovery completion. It requires the exact original ID absent, both
durable attempt and completion records present, no pending marker or
pending digest, and no contradictory presence in active storage or
Trash. A later object reusing the original pathname does not itself
invalidate evidence of absence of the original ID. The untouched queue
state additionally rejects contradictory absence or a residual digest.
An unresolved intent remains eligible only for the existing GET-only
recovery procedure; no POST replay policy changes.

## Verification

Test input is a sealed archive of 0909e9e, SHA-256
c4c5714bd1ee2b70d354ef3eb2f0f18cca50ee009c314796e276e1eb64cb2058,
with exactly the four changed/new Go files copied into native Linux
container storage. No in-progress changes to the other two integration
tests are included. Network disabled, one CPU, 2 GiB memory.

- ChunkFS focused Race Detector tests: 41 PASS markers (including
  subtests), 1.253s. Both wrapper orders, both batch modes, disabled
  capability, empty/65 targets, nil/canceled context, valid/backend-error
  admission, nil wrapper/adapter, contradictory confirmation and
  atomic effect-plus-proof budget reservation.
- ChunkFUSE focused Race Detector: 12 PASS markers including subtests,
  1.068s, covering the confirmed and untouched queue-state invariants
  and legitimate uncertain-intent recovery.
- ChunkFS vet passed.
- Broad purge regression, final vet/build and current-source live
  acceptance are separate gates; see final test disposition below.

Private test evidence: dist/0909e9e-purge-proof-guard/.

## Non-interference

The existing 4fee90a native 1 GiB invocation
4a481d5314f14edfb02f6071d19e6c56 remains on its original binaries.
Observed 51.0% stock progress, 207 referenced objects, 6136 staging
records, no Volume/SDK pending, 11525947355 / 64000000000 bytes,
4543 ops, 343269376-byte memory peak, all memory events zero.
Production RO PID 2123201 remained active with zero restarts.
No new cloud GET or write was issued for this patch. No service,
state, credential, ledger, or previous checkpoint was modified.

## Final test disposition

Broad TestCompletionPurge race regression: 210.420s, 17 top-level
PASS / 2 SKIP / 0 FAIL. The crash helper's intentional skip is
covered by the successful SIGKILL parent test. The kernel FUSE skip
was closed in a separate network-disabled container with /dev/fuse:
TestCompletionPurgePendingFenceAllowsOnlyROKernelMount PASS (3.692s).
The 172-source recovery and 106-source five-pass tests passed in
87.27s and 55.55s. Lost-response/no-repost, foreign journal, stale
final, unobserved quota and unresolved-intent tests also passed.
Both containers exited 0 with OOMKilled=false and zero memory events.
ChunkFS and ChunkFUSE vet and the owner build passed.
Owner SHA-256:
b436935cbba700b31ec840e8abf7965a8dbf6c6a258db0754275e72b5105553c.
All four Go files in the tested copy match the commit inputs by SHA.
This is isolated regression evidence, not fresh provider acceptance.
