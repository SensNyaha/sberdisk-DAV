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

The next step is a separate review of the next 64 untouched IDs.
After all remaining owned targets are resolved, run independent cold final
reads and an ordinary rclone readback. Broader v1 production acceptance
remains open.
