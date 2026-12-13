# Completion queue: process-crash acceptance

Date: 2026-11-16. Backlog [P0-02](TODO_TORRENT_PIPELINE.md#p0-02).
This extends the [stock Transmission automatic-completion acceptance](TORRENT_COMPLETION_ACCEPTANCE.md).
It does not certify production, power-loss durability, multipart/session
recovery, source GC or trash reclamation.

## Method and exact boundaries

[The Linux test](../integrations/chunkfuse/completion_crash_test.go) uses
the production namespace, queue worker, file seals, finalizer, SDK,
durable transfer ledger and actual kernel FUSE. Each case first writes
and fsyncs an independent 16,507-byte random source through FUSE. The
original and metainfo remain in private persistent state. It registers
the metainfo but does not enqueue until the initial mount has exited.
Source preparation here is a bounded filesystem client, not a new torrent
client; the preceding acceptance already covers stock Transmission/hook.

An owned child opens the SAME state/journal/ledger/queue, restores seals,
mounts FUSE, and runs the normal queue worker. Test-only Store wrappers
observe boundaries without production fault flags or SDK protocol changes.
No root is reset, no unknown HTTP operation is retried, no TLS verification
is disabled. A fresh helper after each confirmed crash restores the same
metadata before exposing its mount, compares all source bytes through FUSE,
checks EROFS, and independently reads any completed ordinary final.

| Boundary | Durable state at SIGKILL | Required fresh-process result |
|---|---|---|
| pending | queue pending, no seal/final intent | verify again, one first final upload |
| sealed | queue verified/sealed, no final intent | restore seal, one first final upload |
| intent | queue verified, Volume final intent, SDK not yet called | block, no second attempt, source readable |
| receipt | SDK upload returned success, Volume has not observed it | GET-only final verification, no upload |
| verified | Volume final verified, queue still verified | complete local queue commit, no upload |
| complete | queue complete/fsynced | retain completed receipt, no upload |

The **receipt** cut is after SDK return and before ChunkFS observes that
return. The SDK has already verified its own upload metadata and cleared
its successful marker. It is not the earlier v115 cut before SDK receipt
observation, not a mid-body kill, and not proof of server session expiry.
Every case asserts zero SDK pending markers at its guarded crash boundary.

For the **verified** cut, a test reader checks the final readback and pauses
its Close. The parent acquires the existing queue flock, releases Close,
then observes the Volume's durable Verified record while queue completion
is blocked by that flock. It fsyncs an exclusive boundary receipt, kills
only its own child handle, waits for SIGKILL status, then releases the lock.
Other cuts use guarded self-SIGKILL in the owned child. Receipt PID, phase,
clean source records, final-intent/verified state and call counts are checked.

Only a confirmed terminal SIGKILL permits stale mount detach. A timeout
is never used as evidence of death or as a reason to restart a helper.
Kernel mount IDs need not increase; lifetimes are established by owned
process handles, successful mounts, wait status and terminal unmount.

The **intent** case deliberately dies before calling the SDK. The test
knows no HTTP was sent, but a general restarted client cannot infer this
from a final intent alone. It therefore remains blocked. This is safe
quarantine, **not successful publication**. Clearing the intent or
resubmitting to turn that case into a completed download is forbidden.

## Offline evidence

The final focused six-case matrix passed under race in **16.622s**
(package duration). Every SDK dial was pinned to a loopback HTTPS mock
with its own verified CA/hostname; external Internet was disabled.
The unmodified producer/worker/finalizer/SDK paths performed real requests
to that mock. Five cases completed, one stayed safely blocked; no uncertain
final upload was retried, and no immutable source upload was attempted
by a recovery helper. The full chunkfuse module race/vet passed in
**81.003s**, including existing kernel/stock-client acceptance.

## Actual provider result

The single live matrix completed through its original handle with
**exit 0 in 505.02s**. All six source preparations, crashes, fresh-process
mounts and expected terminal states passed. The source fixture for each
case was independently compared through its new FUSE mount; all five
published ordinary finals were also independently downloaded and compared.
No crash/recovery stage or upload was replayed to obtain this result.

```text
COMPLETION_CRASH_RECOVERY_PASS stage=pending state=complete new_final_calls=1
COMPLETION_CRASH_RECOVERY_PASS stage=sealed state=complete new_final_calls=1
COMPLETION_CRASH_RECOVERY_PASS stage=intent state=blocked new_final_calls=0
COMPLETION_CRASH_RECOVERY_PASS stage=receipt state=complete new_final_calls=0
COMPLETION_CRASH_RECOVERY_PASS stage=verified state=complete new_final_calls=0
COMPLETION_CRASH_RECOVERY_PASS stage=complete state=complete new_final_calls=0
COMPLETION_SIX_SIGKILL_BOUNDARIES_FRESH_PROCESS_FUSE_READ_SEALS_NO_UNCERTAIN_POST_REPLAY_PASS
--- PASS: TestCompletionRealProviderQueueSIGKILL (505.02s)
```

The first two new final calls are first attempts with no earlier durable
final intent. The four later recovery helpers attempted **zero** final
uploads. All recovery helpers attempted zero immutable source uploads.
The `intent` stage's observed blocked result is intentionally retained,
not counted as a successfully published sixth final.

- Available quota: **1,086,988,051,554 → 1,086,987,846,139** bytes.
  The **205,415-byte** difference equals all 30 padded source blocks and
  five ordinary finals. No soft-delete or permanent purge was executed.
- Aggregate durable ledger reservations: **718,645 / 30,000,000** payload
  bytes. Each case kept its own original 5-MB cap across both processes.
- Runtime: 2 CPU / 2 GiB / no additional swap / read-only root. Cgroup
  peak: **28,499,968 bytes**, including helpers; this is not standalone RSS
  or a prediction for large/concurrent torrents.
- Only the service JWT entered private 0600 tmpfs through stdin. Provider
  TLS remained verified; browser/SSO state did not enter Linux.
- Before stopping the idle runtime, process inspection showed only sleep;
  all six mounts had confirmed mountpoint exit 32. Explicit stop gave exit
  137 with OOMKilled=false and discarded the tmpfs credential. The named
  volume, source bytes, queue/Volume/SDK journals, ledger and receipts remain.

The test binary uses test-only Store observers and a real kernel mount;
this is not a new whole stock-client crash run or fault-injected production
CLI build. No fault option was added to the production filesystem.

## Resource and scope limits

Six separate one-use namespace/queue/SDK-journal directories share one
new disposable cloud root. Each ledger keeps its original 5,000,000-byte
payload admission cap across both helpers; aggregate maximum is 30 MB.
File ceiling is 1 MiB, stage 8/16 KiB, shared network admission four
logical operations / 4 MiB/s. Ledger payload reservations are not WAN bytes.
No previous source, backup, quarantined upload or user trash is touched.

Five 4-KiB padded blocks per source and five expected ordinary finals
total **205,415 retained bytes**. The sixth final is intentionally absent
and retains its local intent/blocked job. Account-wide quota readings
are separate observations, not a provider transactional accounting API.

## Remaining work

The provider-side session-creation and multipart-body interruption cuts are
accepted below. Bounded normal unmount while a final upload response is held
after dispatch, followed by same-fixture GET-only recovery, is accepted in the
[shutdown report](TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md). A separate
graceful worker cancel during a read-only source GET preserves the pending
attempt and is recorded in the 2026-12-09 section below. These checks do not
prove every cancellation phase. Live simultaneous client/FUSE crash,
corrupt/missing local metadata and power loss remain unaccepted. P0-02 also
needs the blocked recovery runbook/notification. Queue history retention and
large-torrent fairness remain open. GC must not interpret a callback or a
safely blocked case as permission to delete sources. P0-03 destructive/live
quota tests still require separately scoped approval.

## Operator runbook: blocked completion

Use the original queue and registered infohash from the torrent/client,
not a guessed cloud basename. The local diagnostic requires no token:

```sh
sberdisk-chunkfuse -action completion-status -completion-queue /persistent/completion
sberdisk-chunkfuse -action completion-status \
  -completion-queue /persistent/completion -completion-infohash REGISTERED_V1_INFOHASH
```

The selected form returns only state, file/seal counts, attempt count,
needs_review and local_state_only. It omits paths, metainfo, hashes, object
IDs and provider URLs. It does not prove that a worker is running or the
provider has a verified final. Confirm the actual owner process/service
separately; a queue/lock file is not a live process handle.

- `registered`: no accepted completion event yet; verify client completion
  and the configured hook/destination. Do not mark data complete manually.
- `pending`: waiting for independent verification; `verified`: sources
  verified/sealed, but cloud publication may still be incomplete.
- `blocked`: inspect sanitized worker logs and preserve the exact namespace,
  queue, SDK journal and transfer ledger. Retain every source object.
  The selected diagnostic distinguishes an unsealed preflight failure
  (`sealed_files=0`) from a sealed transaction that needs reconciliation.
- After resolving the cause or making the provider available, an explicit
  `retry-completion` for the SAME infohash lets the owner inspect an existing
  uncertain final with GET-only RecoverFinal. This does not authorize a
  second POST. If the final cannot be proven, the job blocks again.

```sh
sberdisk-chunkfuse -action retry-completion \
  -completion-queue /persistent/completion -completion-infohash REGISTERED_V1_INFOHASH
```

In particular, the intent-before-HTTP crash remains blocked even though
the test injector knows no request was sent. A real restart has no such
proof. Do not remove an intent/pending marker, recreate a queue or reset
a transfer ledger. Successful readback also does not prove expiry of an
unknown provider upload session. Unresolved SDK quarantine is separate
from a queue status and must remain accounted for.

For planned shutdown, stop the client and confirm its process terminated
before normal unmount. If writer/HTTP termination is unconfirmed, inspect
that SAME runtime; do not start a second owner or detach a live writer to
force progress. The crash harness detaches a stale mount only after the
exact owned child has a terminal SIGKILL wait status.

Default aggregate status stays compatible. The selected status regression
checks no job rewrite/retry or private-data serialization. The new CLI was
also checked against a copy of the actual live blocked case's queue in a
separate network-disabled container, with the original evidence volume
read-only and no credentials. It reported one sealed file and needs_review.
This is a local-state validation, not a new cloud mutation/acceptance run.
After adding the selected-status branch, the complete chunkfuse race/vet
regression passed again in **82.947s**, using the freshly built CLI for
stock-client acceptance. Changed Go files are gofmt-clean.
## 2026-12-03 — Transmission and FUSE owner SIGKILL during an active write

The loopback TLS fixture holds the independent GET of the third
uploaded source block. The ordinary FUSE owner logs
`phase=pressure_verify returned=false` from the active write. The
test matches the provider ID and SDK receipt to the current pending
intent and confirms the callback and finalization have not started.
The controller sends `SIGKILL` to stock Transmission 4.0.5 and the
separate owner before waiting for both exact signal statuses.

A fresh GET-only owner reconciles the original block on the same ledger.
The read-only kernel mount returns `EROFS` for a write open and
matches all three complete pieces and every staged range at the time
of the crash. The source pieces are compared to an independent seed.
The staged range check includes Transmission's one-byte sparse-file
extension. Recovery makes zero POSTs and retains the other 16 records.

The next stock process runs `--verify` using the original profile
and reuses the three pieces. It downloads 7602176 bytes and triggers
the ordinary automatic publication path. The provider-side SDK
download and a new cold FUSE owner both match the original 8388608-byte
SHA-256 `9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262`.
The original SDK receipt remains exact. The HTTP observer counts
one session request and one multipart request for the interrupted
source across the complete scenario. The ledger reaches 43515904
bytes and 106 operations.

Both repetitions passed under race in 125.96s and 124.71s. The
adjacent client-only crash test passed twice. ChunkFUSE vet and the
kernel mount absence check passed. The network-isolated one-CPU,
2 GiB Docker run exited 0 with peak memory 801878016 bytes and zero
memory events. Its private race log SHA-256 is
`7d47b5e6ffbaba09ea25ef384498e269577dfab90c4b242dae6c57d5c3f7e5ec`.
The preliminary logs retain a sparse-tail expectation error and a
test counter that compared against the emulator's consumed sessions.
Live dual-crash, reboot, unknown multipart and corrupt-journal
disposition are separate acceptance boundaries.

## 2026-12-06 — current checkout, native VPS dual-SIGKILL rerun

The existing `TestStockTransmissionAndOwnerSIGKILLDuringWrite` passed on the
VPS from the current checkout under `systemd-run` with `PrivateNetwork`,
`PrivateMounts`, `PrivateTmp`, one CPU and a 2 GiB memory ceiling. It used the
loopback TLS emulator and stock `transmission-cli`; no SberDisk token or API
was available to the unit. The test binary was built with `-race` and the
matching current completion CLI was built from the same checkout.

During `pressure_verify`, the test confirmed two committed blocks and 32
durable staged records, then delivered SIGKILL to the exact Transmission and
FUSE-owner processes while the verification GET was held. A fresh GET-only
FUSE owner recovered three source pieces and retained the unrelated staged
records without a POST. Stock Transmission resumed, reused 7,602,176 webseed
bytes, and completed the original 8,388,608-byte torrent. The final SHA-256
matched `9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262`.
The interrupted source session and multipart request were each observed once;
the durable ledger ended at 43,515,904 bytes and 106 operations.

The final run passed in 64.11s, with 89.3 MiB peak unit memory, 8.514 CPU
seconds and no swap. Production read-only mount PID 2123201 remained active.
The VPS test binaries and log were removed after copying the private log into
ignored `dist/vps-dual-crash-review.log` (SHA-256
`fc48268fdb7384e486b02e2da7968d296c59c903cd4ac2a9dda1084802369808`). This
confirms the offline loopback crash path on the VPS kernel; it does not close
live-provider dual-crash, reboot, unknown multipart or corrupt-journal gates.

## 2026-12-08 — live provider request-cut acceptance

Two fresh one-use scopes passed `TestOrdinaryCompletionInterruptedRequestReal`
on the actual SberDisk API under `-race`, Go 1.26.11, and kernel FUSE. TLS
verification remained enabled. The exact test source is commit `2dba1e1`; its
949-file source archive passed the private-content audit with SHA-256
`1789659da3efcd9b942796e45af45a5eaa71c7ec368d44b1c2fd6fb955ac9c95`.

The session case killed the owner on the first response byte from the verified
TLS session-creation POST, before multipart data was sent. The body case killed
it after a 32,768-byte multipart prefix had been read and 34,100 TCP bytes had
been acknowledged. Both fresh-process recoveries retained the exact pending
marker, left the job blocked, observed an empty final directory, verified the
original staged bytes through read-only FUSE, and made zero new final POSTs.
Both mounts returned EROFS for writes. The unknown session/upload outcomes,
source objects, local journals and original evidence remain retained; neither
scope performed GC, soft-delete, or purge.

The separate 5,000,000-byte ledgers ended at 114,934 bytes / 24 operations for
the session cut and 409,674 bytes / 72 operations for the body cut. Runtime
was 35.11s and 86.28s. Container memory peaks were 180,240,384 and 314,429,440
bytes respectively, with 2 GiB maximum, zero swap and zero OOM events. Go test
itself exited successfully in both cases. The outer SSH wrapper returned 1
after printing each PASS marker because PowerShell CRLF was passed to its final
`df` path argument; a separate post-run VPS check succeeded. The initial
launcher invocation without live opt-in variables skipped before any API call
and its log is retained separately.

These two request boundaries are now live-tested. Separately, graceful
completion-worker cancellation during a blocked read-only source GET passed
with the pending job unchanged at attempt 0 and no seal. Normal unmount during
a held final POST response and same-fixture GET-only recovery are covered by
the [shutdown report](TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md). These do not
establish every cancellation phase or live simultaneous client/FUSE crash.
The live request cuts do not prove the provider's internal transaction
semantics or session expiry; power-loss, corrupt-journal, hosted CI, and the
remaining P0/P1 release gates remain open.

## 2026-12-08 — live Transmission and FUSE-owner dual SIGKILL

`TestV116RealProviderTransmissionAndOwnerDualSIGKILL` passed on the actual
SberDisk API in a fresh one-use scope. The sealed plan SHA-256 is
`5bb71828270f2349802fe2f13235b97553d188830da8ba841178d11b4df17975`; the
scope is `/_go_sberdisk_rwtest_v116dual_2ac1d36a63574c2f`. The independent
8 MiB seed SHA-256 is
`f05d7fc1a3a636e5acdaee76a78350a1fdb28d6e4aabd6c10a9ec0fc5cf6e366`.

During active writes, the test SIGKILLed the exact stock Transmission process
and FUSE owner. A fresh read-only owner recovered all eight committed blocks
and 48 staged records, confirmed provider identities unchanged, and enforced
EROFS. The client resumed, completed the file, and the final full SHA matched
the seed. All owners were terminal and the test mount was absent. The test
passed in 150.71 seconds; its durable ledger ended at 29,360,128 payload bytes
and 112 operations. No GC, soft-delete, or purge ran. The provider's available
quota changed from 1,021,033,792,106 to 1,021,025,403,498 bytes, a measured
8,388,608-byte decrease matching the seed size.

The systemd invocation exited 0 with a 44,716,032-byte memory peak and zero
restarts. The production read-only mount remained on PID 2123201. Exact JSON
receipts and the service journal are preserved in ignored
`dist/vps-v116-dualcrash-live-20261208/`; the VPS scope and its evidence remain
intact. This closes the live simultaneous stock/FUSE-owner SIGKILL subcase.
It does not close power-loss, corrupt-journal, remaining request-boundary,
mixed-endurance, hosted-CI, or production acceptance.
