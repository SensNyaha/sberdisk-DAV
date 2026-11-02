# v85 — failure-safe CLI telemetry for interrupted torrent peers

Date: 2026-11-02.

## Problem

Since v79, `TorrentPeerSessionResult` and
`TorrentPinnedBatchProgress` retain actual RX/TX and accepted
useful bytes even when a peer disconnects or sends an invalid
response. The network CLI wrappers, however, returned early
on error, hiding those figures from operators.

For constrained links this meant the traffic spent before a
failure was invisible in the CLI output, even though received
fragments may have been safely persisted on disk.

## Change

The four existing explicitly authorized network CLI modes
(`torrent-peer-run`, `torrent-multi-peer-run`,
`torrent-peer-batch`, `torrent-multi-peer-batch`) now emit
a structured summary after a peer-run attempt regardless of
its result:

- `status=success` or `status=failed`
- accepted useful piece response bytes
- measured userspace socket `wire_rx_bytes` and
  `wire_tx_bytes`
- number of successfully received fragments or sessions
- verified stage readiness, if available

The CLI still returns the original error after emitting the
failure summary, so the process exits nonzero. No failure is
misclassified as a successful completed download.

For failed batch runs, `slots_remaining=unknown` explicitly
signals that the coordinator did not produce a final
verified stage snapshot. Operators can run the v75 local-only
batch status command to inspect the precise remaining bytes.

Early input errors, such as missing explicit network
approval or malformed paths, still reject immediately and
do not start peer network traffic. The CLI never exposes
SberDisk Authorization cookies, tokens, sensitive object
URLs, peer IDs or internal authentication details.

The pre-existing v70 create-only fragment spool remains
durable after an interruption. The v66 SHA256+SHA1 checks
continue gating full-stage readiness. The cloud-write
quarantine and production FUSE remain unchanged.

## Offline acceptance

A real CLI binary connects to an ephemeral local TCP peer on
127.0.0.1, receives one valid 4-KiB fragment, and then the
peer deliberately closes without providing the next fragment.

Across single-file/multi-file and session/batch modes, tests
verify:
- the process returns a nonzero exit status;
- the summary explicitly contains `status=failed`;
- exactly 4,096 accepted useful bytes are reported;
- userspace socket RX includes handshake, control and frame
  overhead (4,188 bytes for the local mock);
- socket TX bytes are reported, even after a failed request;
- batch displays `slots_remaining=unknown` instead of
  reporting a misleading zero.

Existing successful CLI regressions remain passing.

Release gates: complete `go test -race -count=1 ./...`,
tagged SDK offline race tests, `go vet ./...`, Windows
cross-build and clean matching Git backup.

No real SberDisk cloud requests or external torrent peers.
