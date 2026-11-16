# v121 — bounded batch publication of completed files

Date: 2026-11-16. **Real production-CLI batch publication passed in 648.68s.**
The ordinary rclone backend remains read-only. This command
belongs to the experimental chunkfuse/immutable-block workflow.

## Operation

After stopping the FUSE writer/client and retaining the original state,
create a private manifest using independent completed-file sizes/hashes:

```json
[
  {"file":"Torrent/alpha.bin","size":34603107,"sha256":"REPLACE_WITH_INDEPENDENT_LOWERCASE_SHA256"},
  {"file":"Torrent/beta.bin","size":34607203,"sha256":"REPLACE_WITH_INDEPENDENT_LOWERCASE_SHA256"}
]
```

The hash placeholders must be replaced with actual 64-character SHA-256
values from the trusted client/source. The manifest must be a regular
private 0600 file, at most 128 KiB, with 1..128 unique relative file paths.
Unknown fields, trailing JSON, invalid paths and hashes are rejected.

Use the same namespace/sandbox, SDK journal, block/file/staging parameters
and original transfer cap as the preceding mount. For example, given an
existing mount configuration with 1-MiB blocks, 2/4-MiB stage limits,
48-MiB per-file cap and an 850,000,000-byte transfer ledger:

```bash
sberdisk-v121-chunkfuse -backend sberdisk -multi \
  -action finalize-batch -final-manifest /secure/completed-files.json \
  -confirm-client-complete -approve-live-writes \
  -state /persistent/state -sdk-journal-dir /persistent/sdk-journal \
  -sandbox-root /_go_sberdisk_rwtest_UNIQUE_EXISTING_SCOPE \
  -token-file /run/sberdisk/token.json \
  -block-bytes 1048576 -stage-max-bytes 2097152 \
  -total-stage-max-bytes 4194304 -max-live-file-bytes 50331648 \
  -max-live-transfer-bytes 850000000 \
  -network-max-requests 8 -network-rate-mibps 8
```

This example does not authorize resetting a ledger or changing an existing
mount's binding. Offline mode also supports finalize-batch with its
existing `-offline-cloud` store. Deletion/single-file options cannot be
combined with batch mode. No source cleanup is performed.

The command acquires the exclusive namespace lock and preflights the
**whole list** before creating any final intent or source GET. Files must
already have the requested sizes and be clean, without staged or pending
writes. It never flushes dirty source uploads implicitly. Unresolved or
different existing final intents block the batch.

The scheduler starts at most two files, fitting each group to the existing
shared RAM reservation. Two parallel-source finalizers reserve 48 MiB of
the default 64-MiB namespace budget. Larger-block strategies requiring
40 MiB each run singly. Source GET permits, cache and payload pacing remain
shared. Resource logs distinguish admitted reservations from actual RSS.

Completion is per-file, not atomic across the list. Both started jobs settle
before returning a failure; later groups are not launched after a failure.
SIGINT/SIGTERM cancels batch work. A completed verified final is idempotent;
an uncertain final retains its durable intent and blocks another POST.
Use existing read-only recovery to inspect that file before proceeding.

## Validation

- Root chunkfs race/vet passed; full chunkfuse race/vet passed (53.599s).
  Focused batch race tests passed again after fixing the live action gate.
- Tests cover simultaneous reservations, serialization when a pair cannot
  fit, whole-list preflight, partial failure/quarantine, no re-POST,
  idempotent verified results and manifest validation.
- The first real attempt failed in 18.31s during source preparation:
  finalize-batch was accepted as a write action but omitted from SDK-writer
  construction. The adapter rejected both puts before HTTP upload.
  The fix shares action classification between approval and construction;
  a regression test requires a writer for an approved batch and forbids
  it for RO/recovery actions.
- That failed scope/volume is preserved: two conservative local block
  intents, 2,097,152 reserved bytes/two attempts, **zero SDK journal files**.
  Read-only cloud listing found only the pre-created `chunkfs/v111` folder.
  No final was attempted and no uncertain POST was replayed. Runtime stopped.
- A new scope was created after the code fix. Automatic approval review then
  failed on service usage quota before credential provisioning/test start.
  After the user confirmed quota restoration, inspection proved no test
  state/intents existed. Its idle runtime had exited 0 on its one-hour timer;
  the same unstarted scope was started, without state reset. This is not a
  restart of an observed upload/test.
- The corrected real test used two independent random sources,
  **33 MiB + 99** and **33 MiB + 4,195** bytes, and the actual production CLI.
  Both sources were fsynced as 34 immutable blocks each. The production
  batch command verified both ordinary finals, and the independent harness
  reopened the namespace through a fresh RO adapter for complete SHA-256
  and three Range comparisons per file. All 68 sources remain. No deletion.

Final output:

```text
CHUNKFS_BATCH_FINALS_INDEPENDENTLY_VERIFIED files=2
CHUNKFS_BATCH_RESOURCE_STATS reserved_peak_bytes=50331648 reserved_now_bytes=0 reservation_limit_bytes=67108864 active_gets=0 peak_gets=8
V121_INDEPENDENT_FINAL_SHA256_RANGE_PASS file=alpha.bin bytes=34603107
V121_INDEPENDENT_FINAL_SHA256_RANGE_PASS file=beta.bin bytes=34607203
--- PASS: TestV121RealConcurrentBatchFinals (648.68s)
```

- Actual cgroup memory peak: **239,046,656 bytes**, under the runtime's
  2 CPU / 2-GiB / no-additional-swap limits. The 48-MiB reservation is an
  application estimate, separate from that measured container memory.
- Durable reserved payload: **492,845,848 / 850,000,000 bytes**, 284
  operations. This includes pessimistic reservations, not all TLS wire
  traffic or every SDK-internal HTTP request.
- Quota available: **1,087,129,633,929 → 1,086,989,120,451 bytes**.
  Difference **140,513,478** equals 68 padded 1-MiB sources plus the two
  ordinary finals (**69,210,310** bytes). No quota reclamation is claimed.
- Zero SDK pending files remained. The test/CLI were terminal before
  stopping the idle sleep runtime; OOMKilled=false. Explicit runtime stop
  produced container exit 137 and discarded tmpfs JWT. Non-secret audit
  volume and private Windows setup receipts are retained.
- After the live pass, preflight was tightened to reject final object keys
  exceeding the existing backend limit before another file can start.
  A regression test covers this entire-list preflight failure.

The live source-writing stage uses production Volume WriteAt/Sync APIs;
this test does not claim a new live FUSE mount. JWT was provisioned directly
through stdin to private tmpfs for this storage test, not through an agent;
the separate v118–v120 tests cover mTLS handoff. Existing 100,000,000-byte
per-file ceiling, 1-GB maximum ledger ceiling, actual Internet NAT,
multi-GB workloads and ordinary rclone RW remain open.
