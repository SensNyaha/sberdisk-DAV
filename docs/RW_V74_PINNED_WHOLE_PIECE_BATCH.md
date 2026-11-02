# v74 — bounded, restartable whole-piece pinned-peer batch

Date: 2026-11-02. This stage extends v73's explicitly authorized, pinned
peer dial into **sequentially processing multiple missing v56 sparse slots**
of one BitTorrent v1 piece. All network integration tests use only an
ephemeral TCP listener on 127.0.0.1. There are no SberDisk cloud calls.

## CLI

First prepare the trusted stage (independent whole-piece SHA256) with
v56 sparse-init, then an empty private Linux directory mode 0700 outside
the stage/quota directories:

```bash
mkdir -m 700 /private/peer-batch
sberdisk-chunkmerge -mode torrent-peer-batch \
  -torrent-file /private/torrents/movie.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/peer-batch \
  -peer-request-bytes 4096 -peer-batch-bytes 8192 \
  -peer-address 192.0.2.10:6881 -peer-allow-ip 192.0.2.10 \
  -approve-peer-network
```

192.0.2.10 is a documentation-only TEST-NET address, not a known
BitTorrent peer. The authorized operator must select their own endpoint.

For multi-file v1 metadata use `torrent-multi-peer-batch`. The
batch root contains separate `slot-00000`, `slot-00001` etc.
private spools, each bound to an exact piece and trusted stage.

## Behavior

- Requires an exact literal pinned IP and `-approve-peer-network`
  before any network dial. A provider's cloud-write approval does
  not authorize peer connections (and vice versa).
- Acquires `torrent-batch.guard` for the batch root, refuses
  unexpected files and checks that the stage and spool roots are
  distinct, non-overlapping paths.
- Uses v68 read-only stage planning to skip already committed
  slots. It initializes individual v70 create-only fragment
  spools as needed, and calls v73's one-shot pinned peer sessions.
- Maximum planned received payload per CLI invocation is **1 MiB**.
  Each peer fragment is 1–16 KiB (1 KiB granularity). Maximum
  peer-session count is 32, and each session requests at most 64
  fragment ranges.
- The budget is consumed by received bytes (not a precise network
  packet or monthly quota). Handshakes, TCP framing, retry overhead
  and failed attempts can add actual network bytes.
- Re-running the CLI after a crash or intentional short budget
  uses the pre-existing immutable spool and sparse blocks. Slots
  that are already saved are not redownloaded; completed stages
  return ready=true with no peer connection.
- The final sparse-stage slot remains guarded by v66's independent
  trusted SHA256 and torrent SHA1, and v67 durable proof can later
  be created if required. A failed SHA check never marks a stage
  ready or authorizes any cloud operation.

## Limits

This version does not discover peers, manage a swarm, handle DHT,
trackers, magnet links, manage concurrent download leases, implement
multiple-peer retries, verify remote peer identity or seed torrents.
A per-piece batch coordinates one explicitly pinned endpoint and
only one piece at a time.

The private spool is physically stored outside the v62 logical
quota root and its temporary bytes must be accounted for separately.
The project does not reserve exact wire-level bandwidth; operators
on constrained internet links should choose smaller budgets.

The strict permissions require an explicitly created 0700 Linux
directory. Shell-created temporary directories with broader
permissions are intentionally rejected.

## Acceptance

- Unit tests exercise a 16 KiB piece split into four local 4 KiB
  slots and two invocations with an 8 KiB budget each.
- Multi-file torrent pieces crossing file boundaries are received
  and verified using global BEP3 offsets.
- Permission approval, unexpected files in spool root, overlapping
  stage roots and invalid traffic budgets are rejected.
- CLI subprocess tests build the real executable, deny a run without
  explicit peer approval, and complete single/multi-file pieces in
  two separate 8 KiB runs.
- Full `go test -race -count=1 ./...`, tagged offline SDK tests,
  `go vet`, Windows cross-compilation and clean Git backup are
  required acceptance gates.

No live SberDisk requests, uploads or production FUSE RW operations.
