# v68 — local-only torrent v1 sparse-piece gap planning

Date: 2026-11-02. Scope: read-only planning for one exact
BitTorrent v1 piece bound to a v56 sparse stage. No network peers,
tracker access, provider cloud traffic or stage mutation.

## Motivation

v66 receives independently supplied blocks out of order into
crash-durable local slots. v67 can persist evidence of full SHA1
and SHA256 verification.

A future torrent peer coordinator needs a precise answer to:
*which local blocks of a selected piece remain missing?*
This must not be confused with verified cloud data.

v68 implements a bounded, read-only plan for a selected torrent v1
piece. It works with one-file and multi-file v1 torrent layouts.

## CLI

Single-file:

```bash
sberdisk-chunkmerge -mode torrent-piece-plan \
  -torrent-file /private/torrents/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001
```

Multi-file (global BEP3 piece indexes, possibly crossing file
boundaries):

```bash
sberdisk-chunkmerge -mode torrent-multi-piece-plan \
  -torrent-file /private/torrents/album.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/quota-stages/stage-piece0000
```

Both commands require no job manifest, SberDisk Authorization cookie,
cloud token, local write approval or internet connection.

## Output and semantics

The plan includes:

- Zero-based piece index, absolute logical offset and piece length.
- Fixed sparse slot size, count of present slots, count of all slots.
- Present local bytes (NOT independently trusted until complete).
- Logical remaining bytes based on missing slots.
- Missing sparse block indexes, and lowest missing block as `next`.
- `ready` only after full trusted local SHA256 and v1 torrent SHA1
  match. A complete slot map with a wrong SHA1 fails closed.

The Go API returns the entire bounded missing-slot list (maximum
16384 as defined by v56). The CLI shows at most the first **64**
indexes, prints `missing_count` and `truncated`, and never
silently claims the displayed list is exhaustive when it is not.

When no slots are missing, `next=-1`; otherwise `next` is the
lowest missing index. It is merely a deterministic candidate, NOT
a torrent download strategy and NOT a reservation.

## Validation and concurrency

1. Validate the canonical infohash and v1 torrent piece layout.
2. Acquire the stable local sparse stage OS guard, coordinating with
   v56/v66 block writers.
3. Revalidate stage descriptor and **exact** piece offset and size.
4. Inspect each fixed block's existence, exact length, regular-file
   type and private mode. Unknown or damaged staged blocks fail.
5. If full, independently check whole SHA256 and expected torrent
   SHA1 while holding the same OS guard.
6. Return a local-only snapshot, never delete files, write another
   block, register cloud chunks or touch upload quarantine.

No peer sessions, tracker queries, distributed lock or automatic
piece scheduling are included. OS locks protect only cooperating
processes on one host.

## Acceptance

- Empty 16 KiB stage: slots 0..3 missing, next=0, remaining=16384.
- Out-of-order partial block arrivals: exact missing slots and
  received/remaining counts.
- Complete piece: both hashes match, next=-1 and ready=true.
- Tampered SHA1 metadata rejects a fully populated stage.
- Multi-file global piece crossing file boundaries.
- Held OS lock, cancellation, corrupted block and wrong offset
  fail closed without changing the stage.
- Real CLI process: both single/multi plans before and after
  receiving all required piece blocks, with no cloud access.
- Final release checks: full `go test -race -count=1 ./...`,
  tagged SDK offline tests, `go vet`, Windows cross-build.

No live SberDisk cloud requests were made.
