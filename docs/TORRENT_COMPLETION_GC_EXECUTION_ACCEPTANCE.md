# Reviewed completed-torrent cleanup — 2026-11-17

Subsequent [real reviewed four-source GC](TORRENT_COMPLETION_REAL_REVIEWED_GC.md)
passed under explicit user consent, followed by exact owned-trash proof,
final-only kernel reads and writer-free completed recovery. The offline-only
status below describes this earlier implementation checkpoint. General
automatic GC, purge/quota and production acceptance remain open.

Subsequent component: [external source-reader pins](TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md)
now protect Stream dependencies/owner lifetime, with offline and real GET-only
coverage. Automatic worker/admission integration remains open.

Subsequent [normal stock-client preparation](TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md)
passed on a new independent scope and produced concrete private cleanup
plans. The failed preparations below remain retained; the statement about
no ready fixture describes their earlier checkpoint. No real deletion is
accepted by the preparation result.

P0-03 now has an explicit, **unmounted** source-cleanup executor. This is
`IMPLEMENTED` and `OFFLINE_TESTED`, not real-provider destructive acceptance
or `PRODUCTION_ACCEPTED`. No automatic GC, selective purge or quota
reclamation is claimed. The ordinary rclone backend remains read-only.

## 2026-12-12 retained active source recovery

The owner transaction now has an explicit `retained` source disposition for
the case where GET-only reconciliation proves that an earlier uncertain
DELETE left the exact source active. The owner receipt is durably saved before
the Volume clears `GCKey`; normal resume skips that retained source and may
delete only untouched, freshly reviewed sources. The final remains readable,
the retained source reference remains present, `GCDone` stays false, and the
transaction reports `partial` with a separate retained-object count. The
active GC fence stays owned; the mounted worker does not adopt this state as
an automatically recovered transaction.

A later GET-only recovery may keep the transaction partial while that source
is active. If an independent exact check establishes that it has disappeared,
the owner records `confirmed` before removing the local reference. Recovery is
idempotent across both queue/Volume crash windows. It never retries the
uncertain DELETE. This code path is offline-tested only; the retained alpha
transaction has not been resumed on the VPS and no remote state was changed.

The focused Linux tests passed in the existing offline WSL runtime:
`TestGCExecutionRetainsKnownPresentUncertainSourceAndContinues`,
`TestGCExecutionLostResponseRecoveryAndResumeNeverReplay`,
`TestGCRecoveryClassifiesKnownPresentSourceWithoutProviderFailure`,
`TestGCRecoveryDiagnosticsPreserveSourceReconciliationPhase`,
`TestGCExecutionBoundedPassPersistsAcrossReopenAndUnknownRecovery`, and
`TestCompletionCleanupStatusClassifiesRetainedGCSource`. Linux cross-build
and `go vet ./...` passed. No provider API, token, VPS disk, or production
mount was used.

## 2026-12-01 — GET-only recovery transport

The ChunkFUSE live backend selects the verified-TLS read-only SDK
client for actions without a writer, including recovery and the
read-only mount. The API transport rejects non-GET methods before
network dispatch. The upload transport rejects every request.
Sandbox writer construction also refuses this client before SDK
journal admission. Exact plan and receipt checks still govern local
reconciliation.

The SDK regression exercises a normal verified-TLS profile GET,
attempted delete and purge requests, and refused upload access.
The GC recovery fixture now uses the read-only client for both
applied and unapplied lost delete responses.

Full SDK race passed in 60.518s and ChunkFS race in 146.577s. The
focused ChunkFUSE suite passed in 249.723s, including verified-TLS
GC and purge recovery and the stock/kernel lifecycle. The kernel
case exercised 15 synthetic source deletes and purges and read back
all 33554469 final bytes with full SHA and EROFS. Vet and CLI build
passed. The one-CPU, 2 GiB network-isolated container exited 0 with
zero memory events. The active real 1 GiB actor remains pinned to
its original running build.

## 2026-11-30 removal confirmation

On a reviewed source delete, ChunkFUSE now waits for the original provider
ID and path to disappear in one consistent parent listing, then verifies
the exact ID, name and size in Trash against the pre-delete receipt. This
replaces the separate path-visibility and active-ID scans after a successful
POST. The provider ID and size are still checked before the POST. The
cumulative ledger reserves both operations before dispatch. The live
confirmation is valid only for the immediately following Volume step.
Recovery after interruption always obtains a fresh GET-only proof.

The 937-entry SDK fixture measured 30 parent-page GETs with the earlier
flow and 20 with the combined proof. Both flows used one POST and one
positive Trash GET. This measures request counts on a fixed fixture.
The live 937-source VPS transaction continues on its original binary.

Full root race and vet passed with 946 passes and 14 gated skips. The
focused ChunkFUSE suite passed in 38.829s with 28 passes and five gated
skips; vet and the owner build also passed. The HTTPS resume test counted
one parent scan and one Trash lookup per acknowledged source and checked
writer-free recovery for both applied and unapplied lost responses.
The focused runtime also covered the owned SIGKILL fence.

Native one-CPU VPS invocation `4ade0803c1004636ae6ee460addf6030`
passed the SDK, budget and ChunkFUSE race probes in 7.876s. Its cgroup
peak was 47112192 bytes and every memory event counter was zero. All
traffic stayed on loopback and credentials were inaccessible.

The separate kernel run passed in 215.79s with real stock Transmission,
kernel FUSE and loopback HTTPS. It published and verified all 33554469
final bytes, confirmed soft-delete and purge for 14 source objects
(29360128 bytes), and verified the cold read and EROFS. The cold read
used 34 payload GETs. The first direct launch exited during test argument
parsing. A fresh container with quoted arguments ran the fixture and
exited 0, with OOMKilled=false.

A full Linux race, vet and RC build started from the sealed `a52b16d`
source archive with SHA-256
`e551bc7e3d9f40a881db91afde18b114f72ad1a4ee4a74e5a31b37a1f963a862`.

## Contract and recovery

`execute-completion-gc` accepts the private observation-only plan produced
by `plan-completion-gc`, its exact canonical-file SHA-256 and separate
deletion approvals. It repeats the whole original review under exclusive
namespace ownership: original queue/seals, every manifest/dependency,
uncached final/source bytes and current provider IDs. Every field except
review time must still match. The plan alone grants no permission.

Before pruning or a remote mutation, the owner upgrades queue binding with
`GCProtocol=1`, persists a per-plan transaction and installs a durable queue
fence. Old strict queue decoders reject the new field: upgrade mount and
producer CLI together. Registration/enqueue and RW mounts refuse incomplete
GC; RO mounts can recover seals and read verified ordinary finals. Missing
fences do not hide incomplete transaction receipts. Completed receipts are
retained: at most 64 / 64 MiB, with 4 MiB per receipt. Capacity produces
backpressure, never evidence deletion.

Each source has a Volume GC key, durable transaction intent and SDK-owned
pre-delete receipt before the one soft-delete POST. `RemoveExpected` checks
the current file ID/size before sending. No mutation POST is blindly retried.
The exact original ID must subsequently be observed in trash with the same
name/size and matching durable receipt; path disappearance alone is
insufficient. A replacement at the old path is left untouched. Confirmation
is durable before the Volume reference is retired.

`recover-completion-gc` has **no SDK writer** and rejects deletion approvals.
It verifies ordinary finals and reconciles already attempted sources using
GET-only owned-trash evidence. It retains the fence when untouched sources
remain. `resume-completion-gc` requires deletion approval again and sends
only the first operation for untouched keys after fresh checks; it refuses
a pending Volume key until separate recovery. A completed repeat verifies
finals/zero source references and does not delete again. CLI output includes
phase, confirmed-object count and `complete=true|false`.

An intent whose request was never sent can remain safely blocked: a crash
after the Volume key but before the SDK receipt is not permission to resend
or clear evidence. This implementation does not solve every GC crash cut.
Provider checks are not server-side compare-and-swap; exclusive cooperative
ownership remains required.

## Commands

Retain the same backend, state, queue, mountpoint, sandbox, journal and
resource/transfer-policy flags used by the original mount. Supply the exact
private plan and SHA in addition:

```sh
# Destructive; only after separately scoped approval of this exact plan.
sberdisk-chunkfuse <original flags> -multi -action execute-completion-gc \
  -gc-plan-file /private/plan.json -gc-plan-sha256 <reviewed-sha256> \
  -approve-chunk-delete -approve-live-cleanup

# GET-only recovery; no mutation approval flags, no SDK writer.
sberdisk-chunkfuse <original flags> -multi -action recover-completion-gc \
  -gc-plan-file /private/plan.json -gc-plan-sha256 <reviewed-sha256>

# Only untouched keys; requires scoped consent as above.
sberdisk-chunkfuse <original flags> -multi -action resume-completion-gc \
  -gc-plan-file /private/plan.json -gc-plan-sha256 <reviewed-sha256> \
  -approve-chunk-delete -approve-live-cleanup
```

These are argument templates, not an authorization to run a live deletion.
Offline execution requires `-approve-chunk-delete` but has no live-cleanup
approval. Two independently prepared plans fingerprint the whole namespace
and queue: completing the first makes the other stale. Generate and review
a fresh second plan rather than bypassing the fingerprint check.

## Validation

Network-none containers use Ubuntu 24.04, Go 1.26.10, stock Transmission
4.0.5, actual kernel FUSE, 2 CPU / 2 GiB and retained module/build caches.

- Full root `go test -race -count=1 ./...` and `go vet ./...` PASS:
  ChunkFS **26.273s**, SDK **8.428s**.
- Full chunkfuse race/vet PASS **157.391s**, **141 passed / 17 gated skips**,
  with current CLI and explicitly enabled stock Transmission crash test.
  This run preceded the additional child-SIGKILL and actual CLI-consent
  regressions; those ran in the final focused suite below.
- Final `go test -race -run TestGCExecution -count=1 -v -timeout 3m`, vet
  and immutable artifact builds PASS **7.488s** package duration. Tests cover
  multi-file retirement/final SHA, stale plan and file-hash refusal, missing
  CLI consent before binding changes, completed idempotence, RW fence/RO
  kernel reads, applied/absent lost response, fresh-owner GET recovery and
  untouched-only resume. The HTTPS SDK fixture uses a trusted test CA and
  the actual writer, positive IDs and durable trash receipts; no TLS bypass.
- An actual owned child PID was SIGKILLed after offline source unlink but
  before Volume observation/commit; wait status confirmed SIGKILL. A new
  owner recovered using reads and resumed untouched sources without replay.
  This is an **offline** crash, not a real mid-HTTP delete crash.
- Dependent native rclone backend/backendrw/mockrw race tests and vet PASS
  **1.045s / 1.269s / 1.066s**. This is regression coverage, not new live
  rclone acceptance.

The first preparation-only real-provider test failed **46.70s** at quota
GET, after successful verified-TLS profile access and before root creation.
No deletion action was invoked. The retained volume had zero SDK journal
files and no namespace tree. A separate writer-free audit mounted that
volume **read-only**, verified profile/quota access and observed the exact
root as HTTP 404. It wrote only a separate audit volume. The failed writer
test was not replayed. Terminal helper/idle inventory was checked before
stopping the two exact runtimes; no OOM was observed and tmpfs JWTs were
discarded. The quota diagnostic's generic `transport` category on a nil
error is not evidence of a transport failure: `quota_ok=true` is authoritative.

A subsequent independent preparation used a new root/volume and the
unchanged 5,000,000-byte transfer ceiling. Its first invocation failed on
PowerShell argument parsing before Go tests/API; the corrected argument
array started the test. Actual FUSE mounted and the first stock client
produced one sealed file/source, but preparation **FAIL 206.45s** before
the guarded final-response boundary. Queue state was one `blocked` sealed
job and one `registered` job; one SDK pending marker retained the complete
source digest for the 32,771-byte final. No plan files were produced.

The terminal preparation owner/clients were absent from process inventory
before stopping its runtime. A new immutable test-only audit helper was
compiled and vetted offline, then used a separate runtime with the exact
evidence volume mounted **read-only**, no writer and a separate output
volume. Independent final metadata GET returned **HTTP 404**: read-only
audit **FAIL 5.64s**, SDK marker byte-for-byte unchanged, no payload read.
This is not SHA verification or permission to resend: an unobserved upload
session can still have an unknown outcome. Both failed preparations, the
cloud source, local journals/seals and private audit results are retained.
No writer harness was replayed and no source delete/purge was invoked.
There is no ready concrete destructive-test fixture at this checkpoint.

## Remaining gates

- Separately approve a concrete, freshly reviewed real soft-delete plan;
  prove actual provider ID/trash behavior, cold final-only reads and retained
  nonselected sources. Old evidence fixtures remain retained.
- Automatic cleanup needs active-reader leases/pins and durable completion
  admission during cleanup. The unmounted executor is not that worker.
- Selective purge, actual quota reclamation, every unsent/mid-request crash
  cut, general HTTP/session recovery, large tiers and endurance remain open.
  Soft-delete does not prove reclaimed quota; account-wide trash deletion
  remains prohibited.

Code: [executor](../integrations/chunkfuse/completion_gc_execute.go),
[exact-ID store](../pkg/chunkfs/reviewed_gc_store.go),
[GET-only receipt inspection](../pkg/sberdisk/sandbox_remove_review.go),
[SDK tests](../pkg/sberdisk/sandbox_remove_review_test.go),
[executor tests](../integrations/chunkfuse/completion_gc_execute_test.go),
[SDK recovery tests](../integrations/chunkfuse/completion_gc_execute_sdk_test.go),
[owned SIGKILL](../integrations/chunkfuse/completion_gc_execute_crash_test.go),
[preparation/audit](../integrations/chunkfuse/completion_gc_execute_live_test.go).
## Real provider cleanup across limited passes

The `370211c` stock Transmission and kernel FUSE preparation retained
four 64 KiB sources and three verified ordinary finals in a new scope.
Preparation and cold read-only checks passed in 248.95s including
setup. The producer and owner terminated before execution.

The exact two-source plan for the multi-file job ran on a new copy of
its original state. `execute-completion-gc` with a pass limit of one
confirmed one source and saved `phase=paused`. `resume-completion-gc`
inherited the limit from the transaction, confirmed the other source,
and released the fence. A separate GET-only trash review matched the
two selected IDs. Fresh proof matched all three final IDs and SHA-256
digests and both sources of the other job. The seven original upload
receipts were byte-identical.

The cumulative ledger advanced from 1784660 of 20000000 bytes in 48
operations to 2883513 bytes in 105 operations. Execution and independent
review passed in 169.42s, with normal TLS and no permanent purge. The
runtime exited without OOM and discarded its temporary credential.

## Recheck the exact large-file sources before the first soft-delete

The accepted 256 MiB stock run left 69 exact source IDs. A three-pass
real GC action with a limit of 24 sources per pass stopped in 642.98s
on `block_read unexpected_eof` during the second source proof. The
transaction stayed prepared with zero deletion attempts and no active
source delete intent. All 69 references, the verified final and the
owner receipts were retained. The ledger reached 2382476453 of
6000000000 bytes in 926 operations. The runtime exited without OOM and
discarded its temporary credential.

The execution recheck now uses the immutable block read policy, as the
initial plan already did. One transient interruption allows another GET
of the exact key under the existing transfer ledger. Identity checks and
the complete SHA-256 still gate the first POST. The old build reproduced
the stop after one interrupted read. The new regression survives a
single interruption and keeps repeated failures in the prepared phase
with zero mutations. Five focused race repetitions passed in 6.190s. The
GC/purge and stock regression passed under race in 83.657s, with vet and
the Linux CLI build.

## Real permanent purge across limited passes

The sealed `4b5f7f3` build passed the full Linux race suite, vet and build
in 1002.81s with 407 named FUSE passes and 79 opt-in skips. A separate
real-provider run took the exact two 64 KiB source IDs from the previous
trash review. `execute-completion-purge` with a limit of one committed
one confirmed attempt and paused. `resume-completion-purge` inherited the
limit, confirmed the second attempt and completed the transaction. The
quota snapshot showed 131072 bytes newly available. The independent
GET-only recovery left the terminal receipt byte-identical.

The original other job retained both of its source proofs. A cold kernel
mount verified all three ordinary finals against their SHA-256 digests
and refused writes with EROFS. The persistent ledger advanced from
2883513 bytes in 105 operations to 3785758 of 20000000 bytes in 157
operations. The purge and independent checks passed in 183.30s. The
mount was absent before the runtime exited without OOM and discarded its
temporary credential. The exact action and snapshots remain private.

## Mounted cleanup transfer admission

The mounted worker now checks the cumulative transfer ledger before proof
traffic for a new GC transaction. It uses the same lower bound as manual
execution for both independent proofs, the Volume's final read and each
source deletion with its confirmation. It rechecks after ownership metadata
and again before the first durable admission. The final recheck counts only
the work still ahead. Dispatch still meters each request and any retry.

If the minimum cannot fit, the worker defers that candidate for the current
owner and lets other candidates continue. Existing transactions follow the
same recovery and resume paths. The checks preserve original ownership,
policy and provider identity requirements.

The scoped ordinary test used three original 4096-byte sources. A one-byte
or one-proof-operation shortage spent zero bytes and operations. An
ownership-operation shortage spent only the three metadata operations.
All three cases preserved the manifest and verified final, created no
transaction or owned admission and dispatched no delete. The exact budget
completed all three deletes and reached both ceilings exactly. The prior
one-byte-short control stopped the mounted worker.

The four-case regression passed race in 4.01s. The combined owned/manual GC
and large review matrix passed in 45.523s, with vet and owner build. The
isolated container exited 0 with a 701177856-byte peak and zero memory events.

## Bounded SDK pending-marker scan

The SDK checks for pending markers before each exact reviewed soft-delete.
The journal retains ownership, Trash and purge receipts after completion.
The earlier existence check loaded and sorted the entire directory even
when the first pending name was enough to block the operation. The SDK
now reads names in batches of 128 and checks for cancellation between
batches. Any name with the pending suffix still blocks admission,
including malformed marker files and directories. No marker or receipt
is touched and each operation still performs a fresh scan.

The paired local Linux benchmark used 4096 synthetic files with the
same four receipt suffixes and no pending marker. Each run made 100
admission checks on one CPU. Across three runs, allocation per scan fell
from 862822 to 503520 bytes and from 8211 to 4356 allocations. Scan time
ranged from 3.06 to 3.19 ms in the control and 2.12 to 3.00 ms with the
new scan. These are local journal costs, independent of provider
requests and elapsed time for an end-to-end cleanup.

The full SDK race suite passed in 41.969s with 356 passes and 12 gated
skips. The focused kernel race passed in 23.993s. It included stock
Transmission through three ordinary finals, four confirmed soft deletes
and purges, and cold readback and EROFS. SDK and ChunkFUSE vet and the
owner build passed. The one-CPU container exited 0 with 863690752 peak
bytes and zero memory events.

The three admission regressions also passed on Windows/amd64 and
natively on the VPS. Native invocation
`f34a4c83b56e4a5881af7f199d6ad48f` exited 0 in 1.309s with half a CPU,
512 MiB and no swap. Peak memory was 20721664 bytes and all memory
events were zero. It ran with credentials and external networking
inaccessible.
