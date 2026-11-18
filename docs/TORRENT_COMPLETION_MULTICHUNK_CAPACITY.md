# Multi-chunk stock lifecycle: retained capacity refusal — 2026-11-18

Later exact local capacity rotation plus a separate retained-job owner cleanup
PASS386.07s, all ten sources purged/cold12/old data preserved. That continuation
does not reclassify this original actor's failure. [Exact scope and limits](TORRENT_COMPLETION_RETAINED_CLEANUP.md).

The new test uses stock Transmission4.0.5 through the production mount CLI,
a deterministic varied file of524,305 bytes (512KiB+17),33 torrent pieces,
and64-KiB blocks. It extends the earlier4-KiB lifecycle helper to verify every
source/confirmed receipt, padded source quota and actual final byte count.
The original one-source and concurrent stock scenarios retain their defaults.

Offline verified-loopback/kernel validation PASS: new nine-block scenario
18.29s, original one-block13.46s, focused race package69.805s including both
concurrent name variants. Vet/helper builds pass. Final gated entrypoints were
compiled/vetted separately; no production source changed from the full SDK
EOF baseline (root588/chunkfuse326/rclone57 named race passes, vet/build).

The original-volume local production CLI rotation10M→25M preserved8,180,061
reserved bytes/654 operations, six old admissions and all original records.
Next policies permit seven lifetime jobs,15 sources/983,040 bytes, retaining
four prior policy revisions. This adds one job/nine sources to the six already
consumed. User payload and necessary owned-test mutation authority persist.
No cloud or credentials were used to plan/apply this local change.

## Observed real result

The real actor **FAIL523.20s / host523.52s**, deliberately stopped after a
proven capacity refusal. Automatic torrent verification/final publication
completed, but the manifest contained **nine current blocks plus one Retired
source**. One prior immutable version remained; its precise write-order cause
has not been proved. Source cleanup must
count both current and retired references; nine logical blocks do not prove
that only nine cloud source objects exist. This observed difference was absent
in the offline run and is not a corrupted final or a transport EOF.

The nine-new-source policy correctly refused admission for ten sources.
Both cumulative ledgers remained at six admissions; no new GC/purge tx,
delete/purge intent or request was created. All ten sources and the completed
final remain. SDK pending count is zero. Do not replay the consumed stock
actor, clear Retired references, reset spend, or weaken the capacity check.

A direct ordinary unmount initially returned busy because the test deliberately
held an old final FD. The exact owned Transmission child was then stopped with
SIGTERM after PID/PPID/comm verification. The same helper failed on client exit
and its helper/CLI/client processes became terminal. The host runner still
observed a mount and stopped its finalization before claiming clean unmount.
The runtime later exited normally at its own sleep1500 lifetime deadline,
ExitCode0/OOM=false; its tmpfs JWT was discarded. A later finalizer correctly
found the runtime already terminal and did not restart it. **Pre-exit mount
absence and cgroup peak were not proved**; do not claim either. No Docker daemon
restart, FUSE connection abort or replay was performed.

Independent host/readonly-volume audit verified **61 old queue files,29 old SDK
files and24 old state files byte-identical** (state excludes mutable tree and
budget). Both admission ledgers/history are unchanged. The new archived job is
complete; new queue/SDK evidence is retained. At that stop the ledger was
10,633,968/25,000,000 bytes,713 operations, without reset. Ten earlier ordinary
finals/four old Trash/two active references are retained; this failed actor did
not complete its cold read/quota checks, so the earlier healthy cold11 proof
must not be presented as new multi-chunk cold acceptance.

## Next action and limits

Separate writer-free actual production CLI `plan-completion-gc` **PASS49.83s**
independently verified the retained524,305-byte final and all ten current+
retired source ID/size/SHA values,655,360 source bytes. No SDK writer or cloud
mutation was used. All state/queue/SDK bytes except the cumulative budget were
identical. The review runtime was terminal/exited/OOM=false/JWT discarded.
Latest original ledger is **11,813,633/25,000,000 bytes,746 operations**, no reset.
The private exact GET-only plan is `dist/multichunk-retained-get-plan.json`;
its SHA starts0fa17b0f. It is observation only, never deletion authority.

Next prepare a new exact local policy review that preserves all original spend and
admits the actual retained source set, before a separate cleanup continuation.
Never rerun Transmission to obtain a more convenient source count.

A subsequent fresh full lifecycle needs a reviewed, bounded allowance for
retired immutable versions, with an explicit limit-refusal result when it is
exceeded. The owner currently safely skips over-capacity jobs without an
operator-facing capacity diagnostic; improving that observability remains
open. Broad resource/fault/endurance acceptance, ordinary torrent layout and
full v1 remain open. Exact private artifacts are ignored under
`dist/multichunk-*`; the full actor remains FAIL even if later GET/cleanup
continuations succeed.
