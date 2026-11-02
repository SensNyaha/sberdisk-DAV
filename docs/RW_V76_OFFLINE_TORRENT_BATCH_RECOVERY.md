# v76 — offline recovery of completed torrent peer batch spools

Date: 2026-11-02. Scope: Linux-only local recovery after a
crash between committing the last received peer fragment and
publishing its corresponding v56 sparse stage block. **No peer
TCP connection or SberDisk cloud API is involved.**

## CLI

```bash
sberdisk-chunkmerge -mode torrent-peer-batch-recover \
  -torrent-file /private/torrents/movie.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/peer-batch \
  -peer-request-bytes 4096
```

Use `torrent-multi-peer-batch-recover` for multi-file v1
metadata. The command does NOT take network approval or
SberDisk cloud tokens. It only changes local stage contents
by promoting already complete, durably saved v70 spools.

## Behavior

- Require an existing private 0700 Linux batch root separate
  from the trusted sparse stage. Acquire the v74 batch OS guard
  to coordinate with cooperating network batches.
- Validate the entire batch directory layout and every
  existing spool's metadata against the exact original torrent
  infohash, piece index, expected SHA1, independent trusted
  stage SHA256 and fixed request size. Reject foreign entries.
- For every **fully received** spool whose stage block is still
  missing, call the existing v70 promote operation under the
  spool and stage locks. Reconstruct at most 1 MiB in memory.
- The v66 stage writer checks whole-piece trusted SHA256 and
  torrent SHA1 before publishing the final sparse block.
  Hash mismatches fail closed and do not publish the invalid
  final slot.
- Do not create empty spools, fetch peer data, delete partially
  received fragments, re-upload cloud data or overwrite a
  conflicting committed stage block.
- Re-running a successful recovery is idempotent and requires
  no network connection.
- The result reports examined and completed spools, number of
  newly promoted stage slots, number still missing and full
  trusted verification readiness.
- Recovered local stage bytes do NOT authorize a cloud mutation.
  Existing cloud upload journals, independent remote readback
  and explicit cloud write approvals remain separate.

## Tests

- Simulated crash after the last fragment was durably written,
  before v70 auto-promotion, for two 8 KiB slots of a 16 KiB
  piece. An independent recovery publishes both slots and
  verifies the whole piece.
- Second run reports zero new promotions and ready=true.
- Incomplete spool is left intact without creating a stage
  block.
- Damaged fragment prevents the final stage slot from
  being committed; no untrusted piece is declared ready.
- Multi-file torrent piece crossing file boundaries recovers
  correctly from fully saved fragment spools.
- Foreign files, active batch guard and cancelled context
  reject recovery.
- Actual CLI process tests single- and multi-file recovery
  followed by an idempotent second process invocation.
- Release gates: full Go race suite, tagged offline SDK
  tests, `go vet`, Windows cross-build and Git backup.

No real SberDisk cloud traffic or external BitTorrent peers.
