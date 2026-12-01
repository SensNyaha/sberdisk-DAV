# Full snapshot piece audit for an interrupted torrent

2026-12-01; based on 888f7c8. Follow-up to
[VPS missing piece history](VPS_MISSING_PIECE_RESUME_GUARD_20261201.md).
The current 416-reference recovered copy is not the previously reviewed
591-reference continuation. The existing retained lifecycle admission
is not weakened or reused for this different checkpoint.

## Product API

AuditTorrentV1Stream streams the full single-file logical snapshot
against the exact BitTorrent v1 metadata. A complete mismatching piece
is recorded as false; it does not terminate the scan. The result
contains the verified piece map, piece and byte counts, and SHA-256
of the observed logical bytes. That digest describes the observed
snapshot, including holes, not an expected final file digest.
The input must be stable, and callers must bind the result to that
snapshot. This function is not mutation, publication, or resume
authorization. It does not mark unverified received blocks correct.

The scanner bounds metadata shape, uses a 128 KiB reusable buffer,
checks context, all read counts, the exact logical length, and EOF.
A short read, extra byte, read error (including a full read with an
error), cancellation or zero-progress read returns a zero result,
never a partial bitmap. The existing strict final verification and
publication gates are unchanged.

## Tests

Sealed 888f7c8 archive SHA
daccc19638a5d6ec8ea543bd1e54cbb33bd8547de36ee01227d3a0049a60772d.
Network-disabled Linux containers, one CPU, 2 GiB. Only the two
new Go files and the explicitly changed stock resume test overlaid.
The other developer's in-progress files were excluded.

Focused race: nine PASS markers including subtests, 1.069s.
Coverage: correct and missing pieces, incorrect nonzero bytes,
short final piece, exact snapshot SHA, fragmented reads, truncation,
trailing bytes, invalid read count, no progress, read errors,
cancellation and invalid metadata. Full ChunkMerge race 20.853s.
Actual kernel FUSE stock Transmission fixture: initial map exactly
one verified 256 KiB piece and three missing; cleared resume and
forced disk verification; cold namespace re-open then full content
and four verified pieces, zero missing. PASS 5.579s.
ChunkMerge and ChunkFUSE vet and owner build PASS.
Both containers exited 0, OOMKilled=false, all memory events zero.
Owner SHA b7752d849fdaa085bdceb7bef5d65d0d0d6c6a8156d2f279b115c06e61ca2caf.
Artifacts: dist/888f7c8-piece-audit/.

## Real VPS scan, not acceptance

One-use helper built from the same sealed source plus the audit API:
8c12c353373b03a6671e89d01ebd5d3d2387894e09b58a24fd01b07b228c687a.
It pins the recovered manifest, original torrent and resume,
cleared candidate and previous group-31 reports and cumulative ledger.
Local SDK receipts for every one of the 221 current references
must match exact provider ID, size and digest. The nil-writer SDK
uses NewReadOnly. Each logical GET enters TransferBudget first,
then reads the exact ID and checks it again afterward. The Volume
verifies the full immutable SHA and overlays only verified staging.
The scan reads logical groups sequentially, including sparse holes,
with a 4 MiB read buffer. The original seed is independently
checked against all 4096 piece hashes and its known full SHA.
At most 512 admitted logical GETs; no refund or ledger reset.

Copy: /var/lib/sberdav-recovery-da7d84aea2f44208-fbcc820.
Unit sberdav-recovery-piece-audit-da7d84aea2f44208.service,
invocation 60c3f025ea604e6e81ef23a168525952.
User sberdav, 50% CPU, 256 MiB MemoryMax, zero swap,
runtime cap 1900s. Input manifest SHA
298a46dc08b7a024e9b16ace14f46bf4f5e7c7141aae95922f3cd9a7466b1b6e.
Starting ledger 14147387355 / 64000000000 bytes, 7206 ops,
SHA cf728921c772b20e9721b31fb40226fcada9426d5b6e082d9c0a5b88f114d5b9.
The helper writes a new complete report only after the scan,
exact input rechecks and final cumulative accounting. The report
explicitly separates scan completion from file completion and
does not authorize a writer.

The scan was observed active and had read its first 16 logical
groups (64 MiB). No successful complete result was observed yet.
No stock resume, original checkpoint mutation, cloud write, GC,
purge, or production restart was performed. Original failed
actor and cleared resume candidate remain frozen. No claim that
the missing piece root cause is fixed or that v1 is accepted.
Helper sources and build evidence:
dist/fbcc820-recovery-da7d84aea2f44208/.
