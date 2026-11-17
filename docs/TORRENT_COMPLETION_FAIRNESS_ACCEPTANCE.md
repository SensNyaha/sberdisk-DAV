# Completion publication and unrelated torrent progress — 2026-11-17

P0-02/P0-05 bounded acceptance. Experimental pre-v1; neither release gate
A nor B is accepted. No source deletion, purge or enlarged live tier.

Subsequent [sealed-descriptor fsync work](TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md)
addresses the remaining admission dependency identified below and records
cleanup of both failed offline harnesses without restarting Docker. This
report retains the evidence and limits of its original schedule.

## Problem and change

The completion worker held the namespace mutation mutex throughout remote
final publication. A slow final for torrent A prevented torrent B from
creating/writing/fsyncing its own file. Releasing that mutex alone was not
sufficient: global stage accounting acquired A's Volume mutex, which the
finalizer holds across HTTP.

The worker now keeps mutation exclusion through original-piece verification,
the verified queue receipt and namespace seal commit. Only then does it
release the namespace mutation mutex before GET reconciliation/publication.
Sealed files and their parents remain protected from write/truncate/rename/
unlink. The stage scan excludes sealed volumes whose zero dirty/pending
source state was checked before sealing. Cold open rejects inconsistent
sealed state before recovery or stage accounting can omit it.

The queue still has one worker; each existing batch still allows at most
two finals. Shared stage/RAM/GET/network/transfer limits are unchanged. This
does not implement general concurrent namespace writes or fair scheduling.

Sources: [worker](../integrations/chunkfuse/completion_worker.go),
[seal admission](../integrations/chunkfuse/completion_binding.go),
[cold validation](../integrations/chunkfuse/namespace.go),
[stage admission](../integrations/chunkfuse/namespace_io.go).

## Offline evidence and test coverage correction

The new verification/seal/progress regression failed against the previous
implementation (2.257s package duration): unrelated write/fsync/read could
not finish while the first final was held. With both locks addressed it
passed (1.422s package duration). Mutation remains excluded while original
source verification is gated; sealed mutation promptly returns refusal.
A separate regression rejects dirty seal admission and corrupted cold
sealed metadata without changing the valid durable state.

The actual stock-client/production-CLI automatic completion test previously
silently skipped when `SBERDISK_COMPLETION_CLI` was absent. The history and
namespace-binding full-suite runs did omit it. Their basic stock Transmission
tests ran, but their broad suite descriptions must not be read as a rerun of
`TestCompletionStockTransmissionSDKKernelFUSE`. Historical v126 live evidence
is unchanged. The offline test now builds the current CLI when no explicit
path is supplied; live acceptance requires an explicit immutable artifact.
The duplicate-event verifier also reads retained proofs under the queue lock
from active or history storage, avoiding a race with completed archival.

Current validation, Ubuntu 24.04 / Go 1.26.10 / Transmission 4.0.5,
network-none Docker, 2 CPU / 2 GiB and actual kernel FUSE:

- Full chunkfuse `go test -race -count=1 -json ./...`: **120.326s**, 109
  passed, 16 explicitly skipped. `go vet ./...`, current CLI and live test
  binary builds passed. The original completion stock-client test and new
  held-response two-client test both passed, rather than skipped.
- The original automatic single/multifile stock-client test also passed
  without a CLI environment override: **9.06s**, package **10.084s**.
- New two-client held-response SDK HTTPS/kernel test: **7.34s**, package
  **8.370s**, second torrent progress **2,736ms** before response release.
- Separate explicit `SBERDISK_V116_OFFLINE_CRASH_TEST=1` regression passed:
  **28.19s**, package **29.219s**. Stock client SIGKILL, cold verification of
  nine partial pieces, recheck/resume, fsync, cold 8-MiB SHA and final passed.
  This test was opt-in skipped in the full suite, then actually run here.

The other skipped cases are opt-in real-provider/Windows-agent acceptances
and the child-only crash helper. No current live auth/crash/endurance matrix
is inferred from them. Root SDK/ChunkFS library/rclone source did not change.

An initial offline harness used a root rejected by the strict mock. That
attempt failed before the intended boundary, without real credentials or
network. The root and early blocked-job observation were corrected before
the independent passing mock run. Docker retained a stale running entry for
that first task-owned container: stop/removal returned a missing exit-event
error and exec could not open its absent init IPC namespace. It is not
claimed terminal. No Docker daemon restart was performed because unrelated
user services are running; the stale container has no real-data/token bind.

## Real-provider acceptance

`TestCompletionRealProviderStockTransmissionProgressWhileFinalHTTPHeld`
passed once in **446.24s**, using a fresh disposable scope, verified TLS,
two stock Transmission clients and the current production completion CLI.
Originals were independently generated **32,771** and **49,157** bytes;
each source occupied one padded **64-KiB** immutable block. The runtime had
2 CPU / 2 GiB, read-only root and private tmpfs credentials.

1. Register both original private torrents through the production CLI.
2. Download A into real FUSE. Its original-piece verification and both
   durable seals complete before final publication.
3. Test-only transport holds one actual upload response after the SDK has
   persisted the expected source SHA-256. Normal TLS verification remains
   enabled; other connections continue normally.
4. Start stock client B only after that boundary. While A remains held,
   B's actual completion hook enqueues its job, its FD fsync commits the
   source block, its FD reads the original bytes, and an independent SDK
   GET verifies the full padded cloud block. A is still verified/in flight;
   B is pending behind the serial completion worker. This took **75,482ms**.
5. Release the original buffered response. Both jobs automatically complete.
   Both existing writable descriptors reject mutation with EROFS. Stop the
   exact owned clients, normally unmount, independently download both ordinary
   finals and compare bytes, then cold-remount and compare both FUSE files.

Final observed counters:

| Measurement | Observed |
|---|---:|
| Ordinary final bytes | 81,928 |
| Retained source bytes | 131,072 (2 blocks) |
| Measured provider used-quota increase | **213,000**, exactly both totals |
| SDK pending upload markers | **0** |
| Persisted transfer reservation | **557,072 / 5,000,000 bytes** |
| Independent verifier payload outside that ledger | **147,464 bytes** |
| Runtime cgroup memory peak | **34,725,888 bytes** |

Profile/list/quota requests and HTTP/TLS overhead are outside the payload
ledger. The same existing cap and smaller-than-policy files were used; no
traffic/size tier was expanded. The test does not measure a long-term RSS
bound. All sources and private local evidence are retained. No GC/purge,
uncertain POST replay, new public service or VPS deployment occurred.

After the test exited 0, process inventory contained only idle sleep and
the observation command; mountpoint reported absent. Only then the exact
idle runtime was stopped, discarding its tmpfs JWT. OOM=false; exit 137 is
the explicit stop of idle sleep, not a test crash. No runtime data, cloud
paths, original torrent bytes, credentials or binaries are committed.

## Remaining limits and next work

Original-piece verification still excludes namespace mutations. Operations
on the same sealed Volume may wait for its final HTTP operation. In
particular, `namespace.Sync` still holds global mutation admission while
waiting on that Volume; a concurrent fsync from an existing sealed FD can
therefore delay another writer. This is a specific remaining P0-02 case,
not covered by the successful two-client schedule above.

Next: test and remove that sealed-FD fsync dependency while preserving
poison/closed/cancellation checks. General resource accounting, ENOSPC,
multi-torrent endurance, large live tiers, queue history retirement,
HTTP/session/combined-client-and-FUSE crashes and automatic source GC/purge
remain open. Destructive and expanded live tests retain separate approval
gates. P0-02 stays IN_PROGRESS; no composite task is PRODUCTION_ACCEPTED.
