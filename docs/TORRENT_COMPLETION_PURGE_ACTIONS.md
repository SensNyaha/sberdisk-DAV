# Reviewed completed-torrent purge actions — 2026-11-17

Subsequent checkpoint: separately approved healthy four-ID real purge/quota,
independent three-file cold audit, completed GET-only repeat and offline
owned-process SIGKILL tests are now recorded in
[the new acceptance report](TORRENT_COMPLETION_REAL_PURGE.md).
The initial planning-only observations below remain historical.

## 2026-11-30 combined purge confirmation

The concrete SberDisk path now uses the SDK's durable absence proof
directly. After a successful POST the SDK performs a fresh Trash scan,
rechecks the original active parent, writes the absence receipt and
clears the exact pending marker before returning. ChunkFUSE verifies
that the writer is bound to the requested journal and reserves both
operations before dispatch. It then records queue confirmation without
another full Trash scan. Existing uncertain intents still take the
separate writer-free GET recovery path.

On a five-source trusted-loopback HTTPS fixture, execution needed 12
Trash GETs instead of 17, including both whole-list checks. Both flows
used five single-ID POSTs. The first implementation bypassed an embedded
store override in the SIGKILL test. The fixed version uses the combined
path only on the concrete SDK adapters and wrappers. Decorators keep
their original calls for both purge and source GC.

The final focused Linux race suite passed 28 tests and subtests in
75.254s. It covered exact quota and retained history, unknown POST
recovery, five owned SIGKILL boundaries and the foreign-journal refusal.
ChunkFS and SDK race passed in 106.320s and 37.937s. Vet and owner build
passed. Native loopback invocation `d2e82336c9904694b8491b996f9a11ab`
passed four focused tests in 28.926s at one CPU and 1 GiB, with a
79892480-byte cgroup peak, zero memory events and no access to credentials.
The existing 937-source actor continues on its sealed earlier build.

The larger trusted-loopback SDK race cases also passed. The 172-source
case took 83.14s, recovered the lost response at source 145 without
replaying it, and checked the exact quota and original final. The
106-source case took 49.62s over five bounded passes. The combined
verification exited 0 with zero memory events and a 1560145920-byte
cgroup peak. Full Linux race, vet and binary build started from
`2e91953`, source SHA-256
`571aa951acb8f215d2bdd11a31cf7b33e3c277d4d9099324d1c0644282d94bf6`.

P0-03 now has an explicit **unmounted whole-list purge CLI**. The actions and
SDK HTTPS fault states are `IMPLEMENTED/OFFLINE_TESTED`; the production
**planner only** is `LIVE_TESTED`. No permanent-delete request has been sent
to the real provider, no quota reclamation is accepted, and automatic cleanup
is not enabled. The earlier consent covered four soft-deletes only.

## Target selection and admission

`plan-completion-purge` derives exact source keys/provider IDs/sizes/SHA from
retained **completed source-GC transactions**, never a trash-name search.
Completed purge receipts exclude already confirmed targets from later plans.
The original private state, namespace, queue ID/binding and unmounted owner
are required. It repeats the existing uncached ordinary-final ID/size/whole-SHA
review and all live/tombstoned/source-generation dependencies. Every selected
volume must be GCDone/Pruning with no source reference, dirty or pending state.
The physical volume inventory, persisted manifests, namespace, queue, seals
and retained GC/purge history are bound to the plan and checked again.

The plan is exclusive 0600 under 0700, bounded to 4 MiB, 64 contexts, 128
final files and 4096 sources. Raw plan bytes and canonical plan must match the
supplied SHA256. Review timestamps and quota observations alone may change
during fresh comparison; quota is never a target authorization. The shared
durable payload ledger and network admission remain in force. Metadata
operations reserve zero payload bytes; final verification consumes the
existing ledger. GET-only roles create no SDK writer and reject mutation flags.

## Actions and recovery

All actions require `-backend sberdisk -multi`, the original `-state`,
`-completion-queue`, `-mountpoint`, `-sandbox-root`, private `-sdk-journal-dir`
and token file, plus the original resource/transfer settings. Mountpoint is
an identity here; these actions do not mount FUSE.

| Action | Additional options | Cloud effect |
|---|---|---|
| `plan-completion-purge` | `-purge-plan-output /private/new-plan.json` | GET only; no approval flags |
| `execute-completion-purge` | `-purge-plan-file … -purge-plan-sha256 … -approve-trash-purge -approve-live-cleanup` | Fresh whole-list review, then one selective POST per untouched exact ID |
| `recover-completion-purge` | Same plan file/SHA, **no approval flags** | GET and local commits only; never POST |
| `resume-completion-purge` | Same plan/SHA and both purge/cleanup approvals | Only untouched IDs, after separate intent reconciliation |

Before any POST, the executor persists a queue transaction/fence and per-key
intent. Binding gains `PurgeProtocol=1`: update mount and producer binaries
together; older strict decoders refuse the new binding. Unfinished receipts
also fence RW/producer/source-GC work when the small active-marker file is
missing. Existing kernel RO final reads retain the ordinary read path.
There are at most 64 purge transactions / 64 MiB of retained purge history;
there is no TTL or automatic evidence deletion.

The SDK then records its exclusive attempted receipt and sends at most one
single-ID `POST /trash/files/delete`. Queue confirmation requires observed
absence and the SDK durable completion receipt. A failed/unknown request
retains both fences/evidence. With the old owner terminal and exclusive
ownership re-established, recovery can reconcile that exact SDK intent by
GET and retire only its own marker; unrelated SDK quarantine blocks recovery.
Untouched IDs are not sent during recovery. An intent before SDK evidence is
conservatively blocked, including the apparent unsent crash window; no claim
of general automatic recovery is made. Do not remove receipts/fences or replay
POST to get past a block.

After all confirmations, ordinary finals are independently verified again.
The executor records a best-effort quota-after snapshot and its observed
available-byte delta. Failure of that observation is explicit
`quota_observed=false`; completion is not a claim of reclaimed space.
Completed repeats perform GET/final verification without another purge.
Absence means the expected ID was not observed at its original path or in
Trash, not an account-wide proof against independent move/restore operations.

## Inspect cleanup from the local queue

```sh
sberdisk-chunkfuse -action=completion-cleanup-status -completion-queue "$queue"
```

Use the private queue directory of the existing mount. The command
acquires its existing lock through a read-only descriptor and reports
`soft_delete` and `purge` separately. Each section includes completed
transaction count and any fenced or unfinished transaction's durable
phase, confirmed objects, recorded intents and untouched objects.
`recorded_intents` can include a request still in flight. Check the owning
process separately before treating it as interrupted. `needs_review`
flags a blocked phase, an unfinished transaction without its fence, or
a completed transaction with a lingering fence. An unmatched fence or
unreadable receipt returns an error. The command uses no provider access
and emits no paths, IDs, hashes or credentials. Verify quota via the
terminal purge evidence.

The focused Linux race run passed in 7.772 seconds, with a read-only
bind mount and the interrupted provider loopback fixture. The test
confirmed one durable purge receipt, one recorded intent and the
untouched sources after the second request returned HTTP 503. A missing
fence remained visible as requiring review, and a mismatched fence
returned a sanitized error. The first test run expected the internal
error text instead of the public CLI message. The corrected test
checks the exact internal cause and the public message separately.

The native VPS proof `5d0579946fb84cd2ad1763a17e8bd819` read the live
3 GiB queue and a separately locked local snapshot, both mounted
read-only. An independent count matched 790 confirmed purges, one
recorded intent and 134 untouched IDs, with one completed soft-delete
transaction. The snapshot contents matched before and after the proof.
The service exited zero in 362 ms at a quarter vCPU, with a 6918144-byte
peak and zero memory events. Its network had only loopback, and the
production credential was hidden. The production read-only mount kept
its original PID and zero restarts.

## Validation and real read-only observation

- Full root `go test -race -count=1 ./...` and `go vet ./...` passed:
  SDK 9.834s, ChunkFS 36.786s. Native rclone backend/backendrw/mockrw race/vet
  passed (1.055/1.241/1.068s).
- Full chunkfuse race/vet passed in 237.263s: 154 named tests/subtests passed,
  23 gated skips. Real-provider tests remain opt-in; this suite included the
  existing offline kernel/stock-client/crash gates, not real purge.
- Focused HTTPS/race suite passed in 30.753s, with a trusted test CA and
  actual SDK calls: whole-list selection, exact private plan bytes, retained
  foreign trash, quota delta, completed idempotence, historical exclusion,
  applied/unapplied 503, writer-free reopen/recovery, untouched-only resume,
  missing active marker, unrelated quarantine, final corruption, persisted
  metadata edit and actual CLI consent rejection. These are fault-state
  tests, **not actual process SIGKILL of purge**.
- Final added queue-intent-without-SDK-evidence regression passed race in
  4.728s, followed by chunkfuse vet: fresh writer-free recovery remained
  blocked, kept the producer fence and sent zero POSTs. Production sources
  were unchanged after the full suites above.
- Actual production `plan-completion-purge` on the approved single/multifile
  fixture exited 0 in **34.09s**, with verified TLS and no writer/delete
  approval. It reverified all three finals / 184,021 bytes, and observed the
  four exact previously soft-deleted owned IDs / 262,144 bytes in Trash.
  A host comparison proved exact key/ID/size/SHA equality to the prior
  four-source review. Plan SHA256:
  `872f545005d038adf61ffb6b923c18ee0f53e4911b08392930954ba0df9c6f75`.
- Original durable ledger advanced only by final verification:
  **3,798,168 → 3,982,189 / 5,000,000**, with no reset. Binding retained
  GCProtocol=1 without PurgeProtocol; no purge transaction or SDK attempted/
  completed purge receipt appeared. Helper termination was confirmed before
  stopping its exact idle runtime; OOM=false, private tmpfs JWT discarded.

Private plan, exact IDs/paths, raw result and ledger remain in ignored `dist/`
and the original Docker data volume; they are not release artifacts. Separate
irreversible consent is still required for this concrete four-ID plan.

## Open acceptance

Actual selective permanent-delete schema/visibility/quota and independent
post-purge cold reads are unverified here. Actual purge process-crash cuts,
pending-purge kernel acceptance, restore/move races, broader fault/resource
tests and large workloads remain open. Prior source-GC/SDK reports retain
their earlier failures and observations. Automatic GC/purge admission/events,
user-facing final layout and both full v1 release gates remain unaccepted.


## Reserve an independent bounded ordinary readback

For a stopped namespace, after reviewing the exact final identity/size and
current cumulative ledger SHA-256, the local CLI can reserve one bounded
ordinary reader (two identity listings and one copy):

```sh
sberdisk-chunkfuse -action=reserve-readback-budget -backend=sberdisk -multi \
  -state "$state" -completion-queue "$queue" -sandbox-root "$scope" \
  -max-live-file-bytes "$max_file_bytes" -readback-bytes "$final_bytes" \
  -transfer-ledger-sha256 "$reviewed_ledger_sha" -approve-readback-budget-reservation
```

This reserves final size plus one byte and three logical operations. It
never opens a token or sends a request. Scope and ceiling stay fixed;
namespace, queue and ledger must be the original bound local state and
exclusively owned. Active cleanup fences, insufficient byte/operation
budget and stale SHA are refused. No refund is made for a failed reader.
The command is conservative local accounting only: it does not verify a
provider identity or enforce an external application's network behavior.
Use a separately reviewed read-only plugin and hard payload/retry limits.
Focused Linux race/vet/build passed; native use on the stopped real
3 GiB state is not yet accepted.
