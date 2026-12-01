# Missing piece history and explicit resume progress invalidation

2026-12-01; based on 1a95acf. Follow-up to
[VPS signed reset recovery](VPS_SIGNED_RESET_RECOVERY_20261201.md).
The interrupted 4fee90a scope da7d84aea2f44208 remains a failed actor.
The earlier audit found a received-claim mismatch at block 8144,
torrent piece 509, group 31, absolute offset 133431296.

## Exact historical read-only proof

All three existing 4 MiB group-31 generations were bound to exact
durable SDK receipts and the copied manifest. A one-use NewReadOnly
SDK helper checked provider identity/path/size/revision before and
after each full body GET, and exact SHA-256. The deterministic seed
for the group was independently checked against all 16 original
torrent SHA-1 piece hashes. No file contents, credentials or URLs
were logged.

| Generation | Provider ID | Correct 16 KiB blocks | All-zero blocks | Other | Previously correct blocks lost |
|---|---:|---:|---:|---:|---:|
| 17829 | 1520606400 | 128 | 128 | 0 | 0 |
| 34230 | 1520663081 | 192 | 64 | 0 | 0 |
| 51212 | 1520754286 | 240 | 16 | 0 | 0 |

All 16 wrong blocks of the latest generation are 8144..8159, one
entire 256 KiB torrent piece 509. They are all zero in all three
generations and have no staging overlay. Transmission's terminal
resume claims all sixteen received. There is no evidence of a
previously correct block regressing in this group; the data was
absent from all saved generations. This does not establish whether
stock never submitted those writes, discarded them following an
error, or another cause prevented staging. No inference of actual
provider corruption or confirmed root cause.

GET-only helper SHA 549dfccc315fa20207f1e21724b1617b438cee3ad08345d4e425036b20f2bfd0.
Unit sberdav-recovery-history-da7d84aea2f44208.service, exit 0,
9.089s. Conservative pre-reservation: 24 MiB/1024 ops, no refund.
Final cumulative copy ledger 14147387355/64000000000 bytes,
7206 logical/reserved operations. Ledger SHA
cf728921c772b20e9721b31fb40226fcada9426d5b6e082d9c0a5b88f114d5b9.
History report SHA
33adf002904557e72a73a98806f76229f5eb5daf0dfdc1fceb16e1ddbfaa5b24.
All 6585 original inventory entries verified unchanged afterward.

## Product changes

ClearTransmission4ResumeProgress validates the existing bounded
canonical resume and replaces the complete progress dictionary
with blocks=none and pieces=none. This also invalidates stale
progress mtimes and the legacy have claim. Top-level fields remain
byte-identical and the returned bytes do not alias the input.
This is a pure offline transformation, not automatic writer admission.
A real continuation still requires the exact stopped checkpoint,
retained source, explicit plan, reviewed isolated namespace and
forced disk verification before restarting stock.

Both FUSE file implementations now use treeWriteResult. A failed
callback returns zero acknowledged bytes and its original classified
errno; the locally committed prefix is not a successful kernel reply.
The new numeric rejection diagnostic records offset, requested size,
committed prefix and errno without logging path, payload, URL or
credentials. No new mutation retry or altered durability policy.
The diagnostic cannot retrospectively explain the missing piece;
it improves future evidence.

## Offline validation

Sealed 1a95acf archive SHA
2d72166c1603b87ac0d34f9e638fc51eb94e5fd07120b5d18dfa793ecee1a9f6.
Tested only the explicit changed files on an isolated Linux copy,
one CPU, 2 GiB, network disabled. No other developer's in-progress
integration fixtures included.

Full ChunkMerge race passed 21.372s, vet passed. Tests cover legacy
have, bitmaps, all/none, invalid input, idempotency, exact unrelated
fields, and input immutability. Four stock Transmission controls:
- unchecked stale resume reproduced wrong bytes at callback;
- forced disk verification alone repaired the fixture;
- progress invalidation alone repaired the fixture;
- both together repaired the fixture.

The final stock control regression passed 13.658s. Actual kernel
FUSE + stock test repaired a deliberately sparse missing 256 KiB
piece with 4 MiB ChunkFS blocks and confirmed all bytes again after
unmount/reopening the durable namespace (5.774s).
Kernel partial-write test passed 1.121s: an 8192-byte pwrite
committed its first 4096 bytes locally, then a single uncertain
upload failed. Kernel returned EIO and zero acknowledged bytes,
the locally staged prefix remained readable, pending preserved,
no repeat upload. The repeated-pending diagnostic kernel test
passed 1.111s. ChunkFUSE vet and owner build passed, exit 0,
OOMKilled=false, all six memory event counters zero.
Owner SHA b3a8e36ebc58c9ed13143a306bdcd29c0d355ac06c91422e8225f20563416af0.
An initial kernel container invocation failed due to shell quoting;
the corrected invocation passed. Full current-source live acceptance
and broad current-source regression are separate remaining gates.

Artifacts: dist/1a95acf-resume-progress-guard/,
dist/1a95acf-resume-kernel/.

## Prepared but not installed resume candidate

On the isolated recovered copy, a network-disabled non-root
one-use helper bound the exact current ledger, manifest, history
report, original torrent and resume hashes. It wrote a new
cleared-resume.candidate and report, with 53424 -> 0 received claims.
It did not replace the original stock resume. The candidate must
be installed only in a reviewed continuation namespace with
forced disk verification and independent publication/cleanup proof.

Prepare helper SHA e3b635981b1fac0e1ca6ac043ae3aa13c691f2e5e0630561f8fa9912d9e29e33,
unit invocation a9d4e7c94efd4fb09fca20e12f9b594c, exit 0, 59ms.
Candidate SHA 75baf9811709454435a12aa25aa82dd8ffa161b8c599cb9a3be36cbe5fd3628a.
Report SHA 6abeaa3f5beba3a760b7be3b1fa544341cfeb710cb320db906944b35797447bd.
Original resume SHA 11acc3c80929f1cea9e77ad9bb79acaa56caa7803595ce8aa778c3cd8da82513.
Manifest and ledger unchanged by preparation. Both reports copied
to dist/fbcc820-recovery-da7d84aea2f44208/ and hash-matched.
Original 6585-entry terminal inventory verified once more.
No cloud writes, deletions, restart or new writer actor. At final
observation production RO PID 2123201 active, NRestarts=0.
Fresh uninterrupted 1 GiB lifecycle, actual cause of missing
received claims, and v1 acceptance remain open.
