# v113 — real-provider recovery of acknowledged dirty writes after SIGKILL

Date: 2026-11-15. This adds one controlled real crash acceptance gate;
it does not complete v1 or establish recovery from an uncertain HTTP POST.

## New test client and guards

`cmd/sberdisk-fuse-crash-probe` is a Linux-only, bounded filesystem test
client. It never reads credentials, sends HTTP requests directly or deletes
cloud objects. It requires the actual `chunkfs-sberdisk-sandbox` mount,
checks the persistent namespace backend/scope, and uses exclusive creation
for its private fixture and receipt. It refuses to reinitialize an old run.

The client creates a 192-KiB independent random fixture on persistent ext4,
fsyncs that source/receipt, then creates `CrashV113/payload.bin` through the
real-provider FUSE mount. It fsyncs the first 64 KiB to the cloud, then
acknowledges a further 128 KiB through `WriteAt` without another fsync.
Direct-I/O FUSE writes are backed by durable journal records before ACK.

Before permitting crash injection, the client checks the exact manifest:

- Logical size 196,608 bytes, block size 65,536 bytes.
- One committed remote block at index 0.
- Exactly 131,072 acknowledged dirty bytes covering blocks 1 and 2,
  with no gaps/overlap or overflow in record offsets.
- No volume immutable-upload intent and no SDK pending upload marker.
- A separate full FUSE byte comparison matches the independent fixture.

Negative race tests refuse an in-flight intent, short/incomplete records,
wrong block indices/size, integer-overflow offsets and overlapping records
whose naive length sum would otherwise look complete. The clean-state
guard requires all three exact remote indices and no dirty records.

## Actual real-disk crash sequence

The existing v112 named volume, namespace, SDK journal and unchanged
40,000,000-byte transfer budget were reused. The previously verified files
and old uncertain state were not reset. Runtime limits remained 2 vCPU,
2 GiB RAM, zero swap; JWT only in tmpfs 0600, verified TLS throughout.

1. The first real 64-KiB upload/fsync completed. The next 128 KiB were
   acknowledged and independently compared without fsync.
2. The guard observed one source block, 131,072 dirty bytes and pending=0.
3. The injector verified PID >1, the exact FUSE executable under `/proc`,
   and its exact sandbox-root/state/journal arguments. An exclusive
   private injection receipt was fsynced before sending **one SIGKILL**.
4. Process termination was confirmed. The dead connection was detached
   afterwards; there was no cooperative FUSE close/unmount before the kill.
5. The local manifest still contained the same one-source/128-KiB-dirty
   state. A new FUSE process opened the same namespace and budget.
6. All 192 KiB matched the independent fixture: the first block came from
   the actual cloud after the old cache died; the rest came from durable
   local journal records. No replacement upload was needed for this read.
7. Explicit recovery fsync published only the two dirty blocks. The guard
   then observed three remote blocks, zero dirty bytes, pending=0.
8. An independent authenticated provider listing found exactly those three
   64-KiB objects. The original block-0 key/hash matched its preflush
   checkpoint, with no retired/replacement generation.
9. A second fresh FUSE process read all 192 KiB from remote sources with
   zero local dirty records, again matching the complete fixture.
10. After unmounting, the normal production Linux finalizer published a
    new ordinary 196,608-byte final object, using the independent fixture
    SHA-256. Full independent remote final readback passed.

| Checkpoint | Cloud blocks | Dirty bytes | Pending |
| --- | ---: | ---: | ---: |
| Before SIGKILL | 1 | 131,072 | 0 |
| After SIGKILL/reopen | 1 | 131,072 | 0 |
| After recovery fsync | 3 | 0 | 0 |
| After cold cloud read/final publication | 3 | 0 | 0 |

The fixed fixture SHA-256 for this run:
`35a548f88174addab95ffec73ad40eaf5ea65f4c38139c257674e2ff6569b40a`.

Key observed outputs:

```text
V113_FIRST_64K_REAL_CLOUD_FSYNC_PASS
V113_ACKNOWLEDGED_DIRTY_WRITE_PASS bytes=196608
V113_MANIFEST_CRASH_GUARD_PASS dirty_bytes=131072 source_blocks=1 pending=0
V113_REAL_FUSE_SIGKILL_CONFIRMED
V113_STALE_MOUNT_DETACHED_JOURNAL_UNCHANGED
V113_FUSE_INDEPENDENT_BYTE_COMPARE_PASS bytes=196608
V113_RECOVERED_DIRTY_BLOCKS_REAL_FSYNC_PASS
V113_MANIFEST_CRASH_GUARD_PASS dirty_bytes=0 source_blocks=3 pending=0
V113_REAL_CLOUD_EXACT_THREE_SOURCE_OBJECTS_ORIGINAL_BLOCK_UNCHANGED_PASS
CHUNKFS_V92_FINAL_INDEPENDENTLY_VERIFIED
V113_RECOVERED_FILE_ORDINARY_FINAL_VERIFIED_PASS bytes=196608
```

Mount startup is asynchronous. A check initially reached the readiness
guard before the new mount was attached; it made no write. The SAME live
mount PID was polled until ready and was not restarted on that observation.
Neither a state file alone nor an observation timeout is evidence that a
process has terminated.

## Resource, quota and ownership observations

The durable ledger retained its original cap and progressed from v112's
2,760,704 reserved bytes / 34 logical operations to **4,005,888 reserved
bytes / 49 operations**, still under 40,000,000 bytes. It was not recreated
after the crash. This is conservative application-payload accounting,
not a count of exact WAN bytes or internal SDK HTTP requests.

Actual runtime cgroup values: `cpu.max=200000 100000`,
`memory.max=2147483648`, `memory.swap.max=0`. Observed peak during this
small live run was **24,985,600 bytes**, including the test client/backend.
It does not predict memory consumption for large or concurrent torrents.

Available account capacity changed from v112's 1,087,217,321,196 bytes to
**1,087,216,927,980 bytes**, a difference of exactly **393,216 bytes**:
three retained 64-KiB source objects plus the 192-KiB ordinary final.
Trash remained **115,956,433 bytes**. No cloud soft-delete or permanent
delete was executed. The separately requested approval for v112's three
older temporary blocks has not been inferred from this continuation.

The final manifest has `Verified=true`, `GCDone=false`, three source
references, no retired sources and no dirty/pending intent. Sources remain
intact; post-GC final-only FUSE reading is not claimed by this test.

## Reproduction and preserved evidence

Build on Linux with the pinned Go toolchain:

```sh
go build -o dist/sberdisk-v113-crash-probe ./cmd/sberdisk-fuse-crash-probe
go test -race ./cmd/sberdisk-fuse-crash-probe
go vet ./cmd/sberdisk-fuse-crash-probe
```

The test fixture client expects the established guarded mount at
`/data/mnt`, persistent namespace `/data/state-fixed`, SDK journal
`/data/sdk-journal-fixed`, 64-KiB blocks and at least 128 KiB of available
staging allowance. The namespace scope must be a dedicated
`/_go_sberdisk_rwtest_v112_<16 hex>` root. A new test needs a fresh fixture
path/state; never delete an old receipt or reset a budget to rerun it.

Actions in order:

```sh
/opt/sberdisk/sberdisk-v113-crash-probe -action prepare -approve-live-writes
/opt/sberdisk/sberdisk-v113-crash-probe -action inspect-dirty
/opt/sberdisk/sberdisk-v113-crash-probe -action check
# Verify the exact recorded FUSE PID/exe/scope/state and persist a one-use
# crash intent before SIGKILL. Never kill during a pending SDK operation.
# Confirm actual termination, detach the stale mount, reopen SAME state.
/opt/sberdisk/sberdisk-v113-crash-probe -action check
/opt/sberdisk/sberdisk-v113-crash-probe -action inspect-dirty
/opt/sberdisk/sberdisk-v113-crash-probe -action flush -approve-live-writes
/opt/sberdisk/sberdisk-v113-crash-probe -action inspect-clean
# Clean unmount/reopen again, then cold cloud readback:
/opt/sberdisk/sberdisk-v113-crash-probe -action check
```

The actual injection receipt and original-block checkpoint are in the
private operator store; independent fixture/receipt and all journal data
remain in the dedicated named volume. They are not source/release assets.
The root test/race/vet suite passed; focused guard race/vet tests and a
new client build passed after strengthening overflow/coverage checks.

After final verification there was no mounted FUSE writer; the dedicated
runtime was stopped, preserving its named volume, fixture, receipts and
unchanged budget. The tmpfs JWT copy is not persisted. Further tests must
restore the existing runtime/credential copy without reinitializing state.

## Remaining gates

- A kill while an actual upload response is uncertain, provider/network
  failure reconciliation and refusal of duplicate POST under that real
  failure. This run intentionally killed only at a quiescent known point.
- Actual Transmission process/FUSE crash-resume, not just v112's clean
  client completion and v113's bounded filesystem client.
- Larger real streamed finals above 32 MiB and concurrent/sustained traffic.
- Separately approved temporary-source cleanup and final-only FUSE readback;
  no automatic Trash purge or assumed quota reclamation.
- Automatic SSO renewal, remote NAT topology, production rclone RW and the
  remaining full v1 acceptance contract.
