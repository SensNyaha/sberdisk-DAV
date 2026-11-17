# Sealed descriptor fsync and unrelated writes — 2026-11-17

P0-02 follow-up to [publication progress](TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md)
(`9b7d361`). Experimental pre-v1; no general production acceptance.

## Change and invariant

Even after the completion worker released global mutation admission, an
existing sealed descriptor's fsync could reacquire it and wait on the
finalizer's Volume mutex across HTTP. Another writer then stopped again.

`namespace.Sync` now checks the namespace guard and snapshots the Volume and
seal under both admission/metadata locks. For a sealed Volume only, it
releases global admission before calling the existing `Volume.Sync`.
The durable clean seal already prohibits subsequent source writes/removal.
Unsealed fsync keeps the prior exclusive behavior. Volume Sync still waits
for and checks its own final/poison/closed/cancellation state; this is not an
unconditional successful fsync or a new POST/retry path.

Changed implementation: [namespace_io.go](../integrations/chunkfuse/namespace_io.go).
Regressions: [verification/seal/progress](../integrations/chunkfuse/completion_test.go),
[kernel/stock clients](../integrations/chunkfuse/completion_fairness_test.go).
SDK, ChunkFS library, ordinary rclone and shared budgets are unchanged.

## Offline validation and failed harness

The strengthened unit test starts sealed fsync while A's final is held,
requires B write/fsync progress, then requires A's fsync to finish only after
the final succeeds. It failed before the fix (**2.517s** package duration),
then passed (**1.540s**). The final full-suite instance passed in **0.47s**.

The first strengthened kernel harness stalled when launching stock B while
the parent already had a pending FUSE fsync. The Go stack showed `Cmd.Start`
waiting in `syscall.forkExec/readlen`; the pre-exec child waited in kernel
`fuse_flush`. The same Go test's FUSE handler had reached the new sealed
`namespace.Sync` branch without global admission and waited on Volume Sync.
This is consistent with exec closing an inherited FUSE descriptor while its
fsync is pending; it was not evidence that B reached the write path.

No live test or real credential was involved in that failed run. An exact
cgroup/name-checked SIGQUIT preserved the offline Go stacks privately and
terminated its userspace owner. One pre-exec child retained the FUSE
connection. After checking its exact task cgroup and mountinfo, only that
connection was aborted using fusectl in a private WSL mount namespace.
All related handles became terminal and the container was removed.
The earlier wrong-root mock's residual connection was similarly identified
through its remaining D-thread and released after its leader was confirmed
zombie. That older container also disappeared. No Docker daemon restart,
other-container signal or cloud mutation occurred during this cleanup.

The corrected harness execs B after A's final HTTP boundary but before the
parent's fsync. B's independent webseed body remains gated until fsync is
pending. B's own hook process has no inherited parent FUSE descriptor.
It then proves B's actual download/fsync/cloud block bytes while both A's
response and A's descriptor fsync remain pending. Operational cleanup
releases the response and joins the fsync before closing the parent FD.

Corrected SDK HTTPS/stock Transmission/kernel FUSE test passed in **7.26s**,
package **8.295s**, B progress **2,705ms** before response release.
Full offline regression, 2 CPU / 2 GiB / Ubuntu 24.04 / Go 1.26.10:

```sh
cd integrations/chunkfuse
SBERDISK_V116_OFFLINE_CRASH_TEST=1 \
SBERDISK_COMPLETION_CLI=/project/dist/sberdisk-chunkfuse-fsync \
go test -race -count=1 -json ./...
go vet ./...
go test -c -o /project/dist/completion-fsync-live.test
```

PASS **148.368s**, **110 passed / 15 gated skips**, vet and both immutable
CLI/test builds passed. The exact stock automatic single/multifile test
passed **8.24s**, strengthened two-client test **7.29s**, and explicitly
enabled stock Transmission SIGKILL/recheck/resume test **28.43s**. Remaining
skips are real-provider/Windows-agent opt-ins and the child-only crash helper;
they are not claimed freshly tested by this offline command.

## Real-provider follow-up

The strengthened real-provider test passed once in **422.75s**, in a fresh
disposable scope with verified TLS and the exact current immutable CLI/test
artifacts. Original sizes, 64-KiB blocks, 5,000,000-byte ledger ceiling,
2 CPU / 2 GiB, private credentials and source-retention policy match the
first report. No size/traffic tier was expanded.

After A's actual final response was held following durable source SHA,
stock B was execed with its webseed gated. A's existing FD fsync then began
waiting. Opening B's webseed gate allowed its actual download, completion
hook, fsync and independent cloud-block comparison to finish in **89,489ms**
while both A's HTTP response and A's descriptor fsync remained pending.
The original response was then released; A's fsync returned successfully,
both queue jobs completed automatically, both FD writes returned EROFS,
independent ordinary-final downloads matched and cold remount matched both
originals. No manual finalize, uncertain POST replay, deletion or purge.

| Measurement | Observed |
|---|---:|
| SDK pending uploads | 0 |
| Retained source blocks | 2 × 65,536 bytes |
| Ordinary finals | 32,771 + 49,157 bytes |
| Provider used-quota increase | **213,000 bytes**, exactly sources + finals |
| Transfer reservation | **557,072 / 5,000,000 bytes** |
| Independent verifier payload outside that ledger | **147,464 bytes** |
| Runtime cgroup memory peak | **34,377,728 bytes** |

Metadata/TLS overhead is outside the payload ledger; this controlled held
HTTP/1.1 response is not general HTTP/2/session-failure or throughput proof.
The first report's 446.24s PASS remains evidence of its earlier schedule.

The live test handle was confirmed terminal (exit 0). Automatic permission
review timed out before a proposed result-reading command executed. By the
later audit the idle runtime had naturally exited **0 / OOM=false** at its
one-hour sleep deadline, after the completed test, discarding tmpfs JWT.
A fresh **network-none, read-only-volume, credential-free** audit then read
the preserved result/namespace/manifests/queue: format 2, two durable seals,
two complete jobs, each with one retained block, zero dirty records/source
pending, Verified=true, Pruning=false and GCDone=false. Both evidence volumes
and all cloud sources remain; private data/binaries are not committed.

## Remaining scope

Original-piece verification and ordinary unsealed writes still use global
admission. Same-Volume reads/fsync can wait for its final operation. One
small two-client schedule does not prove arbitrary scheduling fairness,
long-term memory/disk bounds or multi-GB support. Full lifecycle with owned
source cleanup, selective purge/quota reclamation, larger live tiers,
endurance and broader crash recovery remain unaccepted. Destructive and
expanded live tests require their existing separately scoped approval.
