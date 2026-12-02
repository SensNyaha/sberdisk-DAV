# Independently durable torrent range audits

2026-12-01; based on d8c143a. Follow-up to VPS_FULL_PIECE_AUDIT_20261201.md.
The previous GET-only audit invocation 60c3f025ea604e6e81ef23a168525952
exited 1 after 311.708s, after reporting at least 64 logical groups
(256 MiB). Its only terminal classification was deadline. The exact
request phase/cause is not proved. No complete result escaped.
Memory peak 29159424 bytes, swap 0, NRestarts=0.
Copy ledger 14420017115/64000000000 bytes, 7271 operations; SHA
890c8a65820bd1dbed60f2bd5328b499caba65fbab0245e13afe468cbb2023ea.
Manifest and cleared resume hashes unchanged.

## Product changes

AuditTorrentV1RangeStream checks an exact half-open piece interval
against metadata, returning interval offsets, length, bitmap and
SHA-256 of only those bytes. It rejects malformed metadata, invalid
bounds, truncation, surplus bytes, cancellation and I/O errors.
JoinTorrentPieceRangeAudits requires ordered, gap-free, nonoverlapping
coverage of the entire torrent, validates all interval counts,
byte counts, offsets and digest shape, and returns a detached
TorrentPieceCoverage without a whole-file digest. Callers must
independently bind all interval reports to the same frozen snapshot.
An interval digest is not a trusted final-file hash, and neither
function authorizes publication or resume.

ReadForVerificationAt is an explicitly selected unpublished-volume
maintenance read. It refuses pending and final states, and allows
the existing single retry for a signed body timeout, through the
same verified block path and cumulative Store accounting. Ordinary
ReadAt/FUSE policy and mutations are unchanged. Callers must exclude
writers and check StagedVerificationRevision. The prior deadline
is not established to have been a signed body timeout.

## Offline validation

Sealed d8c143a archive SHA
0cff86bf54a30539af7e5fa6db162372073157aaa6f1b4cf0d4e59be8db1361b.
Only four changed/new Go files overlaid, one CPU, 2 GiB,
network disabled. Parallel developer's dirty files excluded.

- Range audit race 1.022s, 12 PASS markers including subtests.
- Explicit verification read race 1.822s, 6 PASS markers including
  subtests: ordinary read unchanged, one retry, persistent error,
  budget refusal, no exposure of failed bytes, stable revision,
  pending/final refusal, normal pending staged read preserved.
  These injected classified errors test the explicit policy;
  existing TLS tests remain in full ChunkFS regression.
- Full ChunkMerge race 21.337s; full ChunkFS race 138.800s.
- Both package vet checks, ChunkFUSE vet and owner build PASS.
- Container exit 0, OOMKilled=false, all memory events zero.
  Owner SHA e118aefcba891e3289cdc24d1618f53fa36b7f2be3b6a27f8a9430c275d91cc4.
Artifacts: dist/d8c143a-range-audit/.

## Real range audit

New one-use GET-only helper built against sealed d8c143a plus the
range and verification-read changes. SHA
afac70b5931d42956c134ffc439962e816b983bdeb48c69ca3f5d4de8eb4492e.
Source and build evidence in dist/fbcc820-recovery-da7d84aea2f44208/.
Unit sberdav-recovery-range-audit-da7d84aea2f44208.service,
invocation 2f74128c65584f5baff74525796b61a5. Nonroot sberdav,
50% CPU, 256 MiB, zero swap, runtime limit 1900s.
Starting cumulative ledger is the failed audit's terminal ledger,
not the old pre-audit baseline. At most 512 admitted logical GETs,
exact 221 current object IDs and SDK receipts, no writer.
Each 256-piece interval is verified against torrent metadata and
persisted via exclusive create, file and directory fsync, with
exact manifest/torrent/resume/candidate hashes, before/after ledger
and interval digest. The helper logs fixed phase and cause labels
for failed reads, without URLs or payloads. It stops on a failed
range, leaving earlier receipts. An independently reviewed
continuation helper must import those receipts and bind current
spend before reading the remaining ranges; automatic cross-run
continuation has not yet been implemented. The first attempt's
partial bytes cannot be reused because it emitted no range proof.

First two completed interval receipts:
- [0,256): 255 verified, mismatch 164; SHA
  46e84df716ef70efe379121ad36d86c9e4407935518364cb9834c8ba6e7c66a5.
- [256,512): 254 verified, mismatches 295 and 509; SHA
  472836a5ffec3667dc31c52cd709fa8c90d78230e3282de1fc7b257c816ac6a5.

128 MiB audited, 509/512 pieces verified, 32 GETs through the end
of the second range. Ledger at that boundary 14554234843 bytes,
7303 ops. Both report hashes match the actor output. These are
mismatching piece hashes, not proof of provider corruption or
that all three pieces were claimed received. Full coverage and
whole-file final proof remain open. No Transmission restart or
cloud mutation. Original 6585-entry frozen inventory verified
unchanged. Production RO PID 2123201 active, no restarts.
No change to the earlier checkpoint admission rules or v1 status.

## Terminal audit verified on 2026-12-02

The original range-audit invocation exited successfully after 501.816s
according to the PID 1 start and terminal records. Its cgroup and test
mount were absent. This is completion of the GET-only audit.

The 16 saved reports form consecutive nonoverlapping ranges covering
all 4096 pieces. The independent bitmap and ledger check reproduced
3335 matching pieces covering 874250240 bytes, with 761 mismatches.
Four mismatching pieces had all blocks marked received by the old
resume. The result marks the file incomplete and records zero cloud
mutations. The prepared cleared resume remains separate.

There were 221 admitted 4 MiB reads. The copy ledger is 15346958299 of
64000000000 bytes over 7492 operations. The copied manifest and all
6585 entries in the original terminal inventory matched their hashes.
The terminal report and per-range receipts are retained in
`dist/fbcc820-recovery-da7d84aea2f44208/range-terminal/`.

| Evidence | SHA-256 |
| --- | --- |
| Complete range result | `b4c5e3c465e365a10f929aaa8cb57274508fa68b2b1f65d6cc4f85bbb4ef6e59` |
| Cumulative copy ledger | `1d3acda8a754a397f602b3019e38d1bba19c1fb4fdcc760864dc55a6c6e369d6` |

## Import a reviewed audit prefix

`scripts/audit_torrent_range_checkpoint.py` checks the saved receipts
locally and reports the next half-open piece interval. Run it on a
stopped audit's evidence directory. Keep `transfer-budget.json` and
the committed range receipts in that directory. The review JSON has
the following fields:

- `version` set to 1, plus the test `scope`, `file_bytes`,
  `piece_bytes`, `block_bytes` and `range_pieces`.
- `snapshot` with `manifest_sha`, `torrent_sha`, `resume_sha` and
  `candidate_sha` from the exact frozen source review.
- `maximum_bytes`, `maximum_operations` and `maximum_audit_gets`.
  The GET ceiling covers the reviewed audit history from its
  starting ledger, including attempts that recorded no interval.
- `starting_ledger` and `starting_ledger_sha256` for the reviewed
  baseline, plus `current_ledger_sha256` for the exact saved ledger.
- `receipts` listing ordered `name` and `sha256` pairs from the
  reviewed receipt inventory, beginning at piece zero.

```sh
python3 scripts/audit_torrent_range_checkpoint.py \
  --evidence "$evidence_dir" --review "$review_json" \
  --review-sha256 "$review_sha"
```

The verifier checks the file pins, common snapshot, interval
geometry, bitmap counters and ledger chain. A monotonic ledger gap
must carry one exact block reservation per charged operation. Such
gaps consume the remaining GET allowance and add no verified pieces.
The output preserves the latest cumulative bytes and operations.
An independent continuation still has to recheck the actual frozen
source and owner fence before reading from the provider. The verifier
only reads evidence and reports coverage and budget.

On the 16 retained VPS receipts it reproduced all 4096 scanned
pieces, 3335 matches and 761 mismatches. A second review imported
only the first two receipts using the same latest cumulative ledger.
It selected `[512, 768)` and kept 189 charged reads outside the
imported intervals. Both retained 15346958299 bytes and 7492 operations.
The reviews and outputs are in `dist/reviewed-piece-range-checkpoint-dec02/`.

| Private result | SHA-256 |
| --- | --- |
| Complete check | `9b3c8afb18986917919f123aa6bf634266208d4681885e35046340b452f92220` |
| Shorter receipt prefix against the latest ledger | `99218bfe8abf6ee9750de00c89d1678327e80ba3ddf76f13600220901bbb05c4` |
