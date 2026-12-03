# Real reviewed source cleanup and final-only reads — 2026-11-17

The user explicitly approved **soft-delete of four exact 64-KiB source
objects (262,144 bytes)** from the private review prepared by the
[normal stock single/multifile run](TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md).
All three ordinary finals had to remain. Permanent purge was excluded.
The bounded healthy manual GC and independent final-only cold reads now
pass. Automatic GC, quota reclamation, real delete-crash recovery and full
production acceptance remain open.

## Actual execution

The immutable production CLI ran `execute-completion-gc` on the original
unmounted namespace/queue with the exact reviewed plan SHA, both cleanup
approval flags, the original **5,000,000-byte** ledger and **1-MiB** final
ceiling. The SDK independently rechecked IDs/sizes, retained durable intents
and pre-delete ownership receipts, sent one soft-delete per selected key
and required exact-ID trash proof before retiring local references.

1. Multifile job: **two sources / 131,072 bytes**, CLI exit 0,
   `phase=complete confirmed_objects=2 complete=true`.
2. The old single-file plan was stale after the first job. A **GET-only
   fresh review (40.73s)** produced a new plan. Before any second execution,
   the operator script compared every immutable field, the exact source
   keys/IDs/sizes/SHA and ordinary-final identity with the approved proposal.
   Only review time, queue fingerprint and the first job's volume fingerprints
   could change. The selected job's manifest and namespace fingerprint
   remained unchanged. The CLI used the new exact SHA; no stale-plan guard
   was bypassed.
3. Single-file job: **two sources / 131,072 bytes**, CLI exit 0 in **47.33s**,
   `phase=complete confirmed_objects=2 complete=true`.

Two complete durable transactions contain exactly four confirmed keys.
No failed delete was retried and no additional source was selected. The
mutator runtime had no FUSE device/capability. It was stopped only after
the exact CLI processes ended and process inventory showed idle sleep.
Its cgroup peak was **19,259,392 bytes**, under 2 CPU / 2 GiB.

## Independent read-only verification

A new process built the SDK adapter with **no writer**, rechecked the exact
approved private review and original plan-file hashes, and required:

- exactly three final-only volumes, no pending/dirty/source references,
  `Verified=true`, `Pruning=true`, `GCDone=true`, two complete queue receipts
  and no active GC fence or SDK quarantine;
- each of the four exact original IDs in the actual Trash group, with the
  pre-delete owned receipt, same name/size, no active original ID or reused
  source path;
- unchanged ordinary-final IDs/sizes and whole SHA-256 against the independent
  original seed, totaling **184,021 bytes**;
- a new kernel RO mount without a completion worker, cold reads of all three
  logical files byte-for-byte equal to the originals, and writable opens
  rejected with **EROFS**; metadata/queue/journal bytes unchanged by the audit.

The final observed verifier **PASS 31.09s**. The kernel mount admitted exactly
**184,021 application bytes** with zero source-cache hits/misses: reads came
from ordinary finals after all source references were removed. The three
files remain **70,001 / 49,003 / 65,017 bytes**. The original cloud source
IDs are retained in trash, not permanently purged.

### Retained first cold-bootstrap failure

The first GET-only verifier read the ordinary finals, then hung on the
kernel FUSE stage. Its own PID was in `request_wait_answer`; a private
SIGQUIT stack dump showed logger `time.Local` initialization/Go timezone
ZIP reads on a FUSE handler stack and another mount-ready logger waiting
on that initialization. This observation **does not prove a causal root
cause**. It is not a PASS or a provider/GC failure diagnosis.

Only that owned read-only helper was sent SIGQUIT. Its exact RO mount was
verified by mount ID/device/path/type and force-detached to release the
remaining kernel wait; helper termination was confirmed before a new owner
was started. No mutation-capable process or pending POST was killed.
Raw stacks and the failed runtime/evidence are retained privately.

The test-only verifier now initializes its standard logger before mounting
and emits an explicit ordinary-final/owned-trash milestone. A fresh process
then passed the same final-only reads on the **same completed fixture**, with
no repeated writer/GC. This was an instrumented test helper. The first
failure and its unknown cause remain in the audit.

A separate native VPS checkpoint exercises the clean-process production CLI
after selective purge. Its sealed controller starts a fresh CLI subprocess
with `-action mount -read-only`, reads all 536870875 final bytes against the
original SHA-256, verifies `EROFS` and confirms that the child exits and
unmounts. The controller and owner hashes match the terminal review. The
controller's later invocation of the ordinary rclone reader failed before a
download, so its overall result is still FAIL. The subprocess evidence
establishes clean CLI startup on that distinct fixture. The original helper
failure remains unexplained. [Native terminal evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-large-retained-reclamation-and-post-purge-final-proven).

## Completed recovery and resources

Actual `recover-completion-gc` CLI calls for **both completed transactions**
passed in **56.89s** total. No mutation approval flags were supplied; the
live role created no SDK writer. Both returned `phase=complete`, two confirmed
objects each, without another deletion. The second call used its refreshed
execution plan, not the never-executed original stale plan.

The same conservative ledger was retained throughout:

| Checkpoint | Reserved payload bytes / 5,000,000 |
|---|---:|
| Initial completed fixture and both private plans | 1,784,660 |
| Both source-GC transactions and second fresh review | 3,062,084 |
| First cold verifier, retained bootstrap failure | 3,246,105 |
| Successful independent ordinary + kernel audit | 3,614,147 |
| Both completed GET-only recovery CLIs | 3,798,168 |

The successful cold-audit runtime peaked at **23,158,784 bytes**; completed
recovery at **16,711,680 bytes**. Each runtime used 2 CPU / 2 GiB. Terminal
helpers/clients were checked before exact idle stops discarded tmpfs JWTs;
all four execution/audit/recovery runtimes were checked exited/OOM=false.
No accounting journal was reset. Payload admission excludes HTTP/TLS
overhead and is not a packet-level traffic measurement.

Available quota after soft-delete remained exactly equal to the prepared
fixture's post-upload observation: **no reclaimed quota was observed**.
This matches retention of the four owned IDs in trash. It does not establish
account-wide exclusivity or authorize clearing any other trash.

Production code was unchanged in this block; a new opt-in read-only verifier
was compiled/vetted and actually exercised. Current production CLI already
had full chunkfuse race/vet **171.312s / 144 pass / 22 gated skips** from the
preceding block. That suite did not include the subsequently added verifier;
its real attempts and limits are recorded above, not counted as a new full
suite. Credentials, raw plans/IDs/paths, stacks and runtime mappings remain
ignored/private and are not committed.

## Remaining work

- An automatic cleanup worker/admission and durable completion delivery
  during GC fencing; current cleanup remains an explicit unmounted action.
- Owned selective permanent purge, actual quota reclamation and its durable
  reconciliation, under a **new separately approved irreversible scope**.
  The four-ID soft-delete consent does not authorize permanent purge.
- Real delete-response-loss/mid-request crash acceptance, fresh-process
  FUSE bootstrap reliability, large workloads and endurance.
- Requested ordinary cloud directory layout: current final paths still use
  `final/<volume-id>/<basename>`. No full P0 task or v1 release gate is closed
  by this small manual cleanup component.

Code: [executor](../integrations/chunkfuse/completion_gc_execute.go),
[cold verifier](../integrations/chunkfuse/completion_gc_cold_audit_test.go),
[owned GET proof](../pkg/sberdisk/sandbox_remove_review.go).
