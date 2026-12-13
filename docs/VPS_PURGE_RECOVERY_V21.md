# VPS shared purge recovery v21

Date: 2026-12-06 UTC

## Scope and pre-state

This continues the exact disposable shared-staging scope
`/_go_sberdisk_rwtest_shareden_4b49bf12157e48f9`; it does not touch the
production read-only mount. The original source plan SHA-256 is
`3ec3dda5e5ed0f5a2f49542a2594a0c9c3d0ab2bd94196240f041f89b5c943c6`.
Before recovery the transaction SHA-256 was
`a5b5d12f423a1775d8fa03a68a16ccf0a4d1e550ba468bd368b80ca579c8c8a1`:
1,097 confirmed, one retained, and 138 untouched targets. The v20 actor had
been stopped by its independent guard before its selected targets acquired
any purge attempt receipt. That actor remains preserved and must not be
replayed.

The v20 guard stopped after a transient reservation exceeded its 1 GiB bound
by five bytes. The persisted ledger was independently checked at
34,347,351,812 bytes / 17,211 operations. A local-only owner action raised its
maximum from 36,000,000,000 to 39,000,000,000 bytes. It preserved the exact
reserved byte and operation counters, changed only `state/transfer-budget.json`,
made zero provider requests, and left the transaction hash unchanged.

## GET-only recovery

A fresh one-use wrapper bound the original plan, blocked transaction, ledger,
owner binary SHA-256 `96ea1ec1afb3783f33d4a6cfacf0e1fbc732f6f3834b2067c2b4591f5340900b`,
and production mount PID. The owner ran `recover-completion-purge` without
mutation approval flags, in a 1 CPU / 1.5 GiB systemd unit with no swap and a
separate 1.5 GiB / 5,000 operation ledger guard. The SberDisk token was exposed
to the unit only through a read-only bind. No Remote Desktop Commander was
used.

The invocation `99d05062eb2a4f27a5b8e2db3ffbdf77` exited successfully. The
queue transaction became `recovered`, retaining 1,097 confirmed targets, one
retained target, and all 138 untouched targets. No purge mutation was sent,
no SDK journal file changed, and the test mount is absent. Ledger delta was
637,534,196 bytes / 108 operations, resulting in
34,984,886,008 / 39,000,000,000 bytes and 17,319 operations. The exact
transaction SHA-256 is
`31545c105297ab4cf73463455f27657d5aba37446206a7511a654f3e16789581`,
and the ledger SHA-256 is
`5364e55636267946026262d186ca110f91f7ff9186f143ab68fb3fff369fe267`.

The recovery report SHA-256 is
`6fa79ef0e2b86f19a2dd662ec28b53cd6bea43196b66ad2ef210cd263b354d9a`;
the guard stopped normally at the terminal unit with the same bounded delta.
The production RO service remains active at PID 2123201 with zero restarts.
The local evidence archive is ignored under
`dist/vps-purge-recovery-v21-4b49bf12157e48f9/evidence.tar.gz` and has
SHA-256 `316beCD1C7147A724B1DE282C7AFE4AB1C0E8F1989DC1CF503514BC2B5DC29AA`.

## Bounded resume pass v21

After the recovered transaction, a fresh review selected the exact next 64
unattempted IDs (134,217,728 bytes), sealed by target-list SHA-256
`8517bd399958ac80f538bd940ba20cef8718537412bcfcd6303c94fdf78a704c`.
The actor invocation `35f1cb17072c40dfa42a11dff7f092ad` completed with exit 0.
All 64 targets have confirmed purge outcomes and 128 exact SDK attempt/absence
receipt files. An independent local audit verified each receipt pair's intent
digest, provider ID, size, phase, and transaction confirmation against the
review. Combined transaction is 1,161 confirmed, one retained, and 74
untouched. No unknown POST was replayed.

The pass used 637,534,196 bytes and 236 operations. Ledger is now
35,622,420,204 / 39,000,000,000 bytes and 17,555 operations, without reset.
The transaction SHA-256 is
`792211d2591770065fbcc32f764d717bd5f0f3a8df883d1756b63bd7c9d7407d`; ledger
SHA-256 is `7ee6f236ee28134007e9015ecfa73fc397593f7c4df9891f952af2d79298fae4`.
The pass report SHA-256 is
`58f65691020419169e88dd857f2870eca55d7653e04173a9b113f83febb0b6e9`.
Its evidence archive under `dist/vps-purge-resume-v21-4b49bf12157e48f9/`
has SHA-256
`a13900d2f7f258963e57b53a3a032c5c933b10519591cca1732bd89e377ca485`.

The guard ended normally at +637,534,196 bytes / +236 operations. The test
mount is absent; production RO remains active at PID 2123201 with zero
restarts.

## Remaining work

## Bounded resume pass v22

A fresh review selected the next exact 64 IDs (134,217,728 bytes), sealed by
target-list SHA-256
`bdfac964a1457ed2d3bb5ff5efbd0150177e16821d898ec6faac1b3e9f528054`.
Invocation `0be477a70cfe4d6399533a69390c141c` completed successfully: 64/64
confirmed, reaching 1,225 confirmed, one retained, and 10 untouched. Independent
local verification matched all 128 SDK receipts to each target's ID, size,
phase, and intent digest. The pass used 637,534,196 bytes / 236 operations;
ledger is 36,259,954,400 / 39,000,000,000 bytes and 17,791 operations. The
production RO service remained PID 2123201 with zero restarts. Transaction
SHA-256: `1a881291be9b036cb4290aaf73d163c2e87dfe93c8aa95c49363b31c6143ba89`;
ledger SHA-256: `5b01111f2992097c4d19a28230b4ab531ab831809f8b858e37e7d52f4201cd8f`.
Report SHA-256: `d533481288850b7e5a8246cb8130456e1aa59d21d5bd068995999187e488bc7e`.
The private audit snapshot and full SDK journal are under
`dist/vps-purge-resume-v22-4b49bf12157e48f9/`.

## Final bounded pass v23 and wrapper false negative

The exact final 10 untouched IDs totaled 20,971,520 bytes and were sealed by
target-list SHA-256
`296436459af43f85b8fb63747118fffcfe7c6af12fea37477f5cb791e947a7a9`.
The owner log reports `phase=complete`, 1,235 confirmed source objects, one
retained, all 1,236 accounted for, and an observed quota availability increase
of 2,589,978,624 bytes. The durable transaction is `complete`, with 1,235
confirmed and one retained. The plan's 2,592,079,872 source bytes less the
2,097,152-byte retained object imply 2,589,982,720 bytes of quota return, so
the observed delta is short by 4,096 bytes. Every planned source is an exact
2 MiB block; per-object 4 KiB rounding does not explain the shortfall. At this
checkpoint, the retained evidence had not attributed the difference. The final
10 targets' 20 receipts independently
matched intent digest, provider ID, size, phase, and transaction state. The
unknown earlier POST was not replayed.

A separate provider mutation falls inside the account-wide quota window and
matches the 4,096-byte difference exactly. The owned caller-context canary in
`/_go_sberdisk_rwtest_v133owner_6b2a1fb6e3d94c7a` was confirmed at 15:18:26 UTC
on 2026-12-05 as provider ID `1529965128`, 4,096 bytes, SHA-256
`c79513a4b6b8d0813796f557d2336f00938b501152aba9cc40e9a2f0c9fde121`.
Its separate GET-only owner review at 15:20:51 used verified TLS and made no
mutations. Both times are between the transaction's 11:19:43 `quota-before`
and final `quota-after` sample. The original evidence had no cleanup record.
On 2026-12-13 a fresh verified-TLS GET confirmed the same ID, size, SHA and
unchanged owner receipt with no pending work. A one-shot owner-bound cleanup
then made exactly one soft-delete and one selective-purge POST for that ID;
43 GETs confirmed absence from both active namespace and Trash. `UsedBytes`
fell by exactly 4,096 bytes (109,736,504,939 to 109,736,500,843), while total
quota and Trash bytes were unchanged. This strongly reconciles the historical
shortfall to the concurrent canary, though no object inventory was captured
with the historical final quota sample. The 4-GiB quota difference remains
unexplained. The cleanup report and cumulative ledger are retained under
ignored `dist/p0-02-current-review-20261213/`; no uncertain request was
replayed and no ledger spend was refunded. Do not replay the old purge
transaction.

The wrapper marked this invocation failed because its postcondition accepted
only `paused` or `blocked`, while the owner correctly committed the terminal
`complete` phase after the final targets. This is a wrapper false negative,
not an owner failure. The actor is consumed and must not be rerun. The guard
ended normally at +1,275,068,392 bytes / +214 operations. Ledger is
37,535,022,792 / 39,000,000,000 bytes and 18,005 operations; transaction
SHA-256 is
`d5d8c97afbb9dec07731429fea3c1187a73668963a6b0e51d48911ec0239503d`, ledger
SHA-256 is `0a1afa57de39381451778d47ce9836a6d91720383985f7841d53319fa1023367`.
The guard report is SHA-256
`c7854c319f7e7b0c847c296c3ac937923959da473f070e916aff4a80d44588ad`.
Independent audit results and the exact review/transaction/journal remain
under `dist/vps-purge-resume-v23-4b49bf12157e48f9/`.

The production RO service remains active at PID 2123201 with zero restarts;
the test mount and all writer units are absent. Broader v1 production
acceptance remains open.

## Post-purge cold reads through FUSE and normal rclone

The fresh kernel FUSE reader opened the ordinary-layout root paths
`alpha.bin` and `beta.bin` read-only after all 1,235 selected source objects
had been purged. Both full-file SHA-256 values matched the recorded final
receipts; write-open returned `EROFS` (errno 30). It read 637,534,196 bytes.
The ChunkFS ledger advanced by that amount to 38,172,556,988 / 42,000,000,000
bytes and 19,829 operations. Its source transaction remained `complete` with
1,235 confirmed and one retained.

An independent normal rclone process then downloaded only the two exact
provider paths into a private VPS staging directory. The rclone executable
and read-only plugin hashes matched the local build. Its two complete output
files matched the expected byte counts and full SHA-256 values:

| File | Bytes | SHA-256 |
| --- | ---: | --- |
| `alpha.bin` | 335,544,337 | `188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11` |
| `beta.bin` | 301,989,859 | `3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f` |

The rclone run used the read-only backend, one transfer/checker, one retry,
and a hard 768 MiB per-file transfer ceiling (1.5 GiB combined maximum).
Credentials were supplied from a separate `0600` copy in `/run` tmpfs through
a read-only bind; that temporary copy was removed when the unit finished.
The rclone backend has no write methods. The owner transaction, SDK journal,
and ChunkFS transfer ledger did not change during this separate rclone read.
The rclone run took about 76 seconds. Its shell wrapper returned status 1
after printing both matching SHA-256 values because a PowerShell-created
CRLF line left a carriage return on the final `wc` path. The file byte counts
were confirmed separately with `ls -l`; no API retry was needed.

The first rclone attempts were retained as setup evidence: one used a path
relative to the sandbox and got HTTP 422; another could not write to the
root-owned staging directory. A malformed temporary config was rejected
before requests. The final successful run used the exact sandbox-prefixed
paths. The existing production RO mount remained active at PID 2123201 with
zero restarts. Remote Desktop Commander was not used. Detailed review and
local artifacts are ignored under `dist/postpurge-rclone-v27-7e53a942/`.

These post-purge reads close independent final-file verification for this
scope. They do not complete the broader v1 contract, full fresh ordinary
large-file acceptance, fault/endurance matrix, or production-readiness review.
