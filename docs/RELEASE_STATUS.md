# Release candidate audit — 2026-10-30

## Current checkpoint — 2026-12-13

**v1 is not ready for production.** The 4 GiB stock publication, cleanup of all
1,491 source chunks, independent cold full-SHA read, and EROFS check passed.
The source plan sums to 6,253,707,264 bytes; provider `UsedBytes` fell by
6,245,169,684 bytes, a shortfall of 8,537,580. All 1,491 reviewed source
proofs have unique `(SHA-256,size)` pairs, so content duplication within that
set does not account for the difference. Its cause remains unproven.

A follow-up read-only `GET /quote` at 2026-12-12 19:37:35 UTC, 32m01s after
the previous sample, returned the same total, used, and available quota. It
used one operation and zero payload bytes; the original 8,537,580-byte
shortfall remains. The second sample rules out a short propagation delay over
that interval, but does not explain the provider's quota accounting.

A later read-only quota audit reconciled the separate 3,233,808,372-byte
increase after the purge snapshot exactly to the independently audited
608-MiB two-client lifecycle performed in between. It does not account for the
original 8,537,580-byte difference. SberDisk's [storage documentation](https://www.sberdisk.ru/sberdisk/web/topics/storage_mydisk.html)
lists Trash as a storage category and says clearing it frees space, but does
not specify per-object quota accounting; the precise cause remains unproven.

The original fresh 4-GiB preflight recorded account `UsedBytes` at
100,133,979,527 while the exact test root was absent. Before purge, the
account-wide value was 114,058,586,251. The test's final plus all planned
sources total 10,548,674,523 bytes, leaving 3,375,932,201 bytes of net account
growth between those snapshots that the test plan cannot attribute. The
purge transaction has only whole-run quota snapshots; its 24 bounded passes
have per-object mutation receipts but no intermediate quota samples. The
8,537,580-byte difference therefore cannot be assigned to any one source or
to concurrent account activity from current evidence. Do not repeat the
consumed purge; historical provider-side accounting or a separately isolated
measurement is needed to close this gate.

An unsent, credential-free provider accounting question is prepared under
ignored `dist/quota-observer-4g/provider-accounting-question.md`.

The separate retained alpha cleanup transaction is settled: 612/613 source
removals are confirmed and one uncertain source remains retained. GET-only
recovery marked the transaction `retained` and released the shared queue fence
without changing the final, manifest, or live source reference. The final
`files/alpha.bin` (335,544,337 bytes, SHA-256
`188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11`) remains
unchanged; `GCDone` remains false and the retained object is purge-ineligible.
The unknown DELETE was not replayed. Full plans, receipts, hashes and logs are
preserved under ignored `dist/gc-recovery-retry/` and
`dist/gc-retained-terminal-20261213/`.

Passes 4–8 and GET-only recoveries advanced the original 64 GB ledger from
32,214,548,891 bytes / 12,550 operations to 36,954,112,581 bytes / 14,328
operations, without reset or refund. The terminal-retained action added two
metadata GETs, zero payload bytes and zero provider mutations.

Attended Sber ID/MFA, verified-TLS `GET /profile`, and one protected credential
handoff to VPS tmpfs passed. Headless renewal still returns `action_required`;
unattended refresh, reconnect, expiry, reboot recovery and credential rotation
remain open. The production mount remains read-only.

The focused Linux `-race` regression for the confirmed-key crash cut passed.
The sealed Git source archive audit for HEAD `62cf1e5` passed with 952 files;
`git diff --check` is clean. Two local CI matcher fixes are in the unpushed
four-commit range. Hosted CI has not rerun for that range. No hosted run is
claimed.

An internal Linux/amd64 RC was built twice from the same sealed source archive
on the 1 CPU VPS using a pinned Go 1.26.11 image, no network, and a 1.5 GiB
container memory limit. Both builds passed artifact, ABI, plugin-isolation,
dependency, and OOM-counter audits. The six binary SHA-256 values matched
exactly between builds; measured cgroup peaks were 882,171,904 and 410,173,440
bytes, with all OOM counters zero. Both independently packaged and verified
RC ZIPs matched byte-for-byte (`070cc6ce92822260888f87b8e80982612001ec062f5cfe90b74928c6d800503c`).
The package is explicitly internal and `production_accepted=false`; it does not
replace real-provider or target-host acceptance.

During these builds VPS SSD use rose from 70% (12.48 GB free) to 72% (11.83 GB
free). After copying and verifying all outputs locally under ignored
`dist/rc-current-62cf1e5/`, the exact completed remote build directory and its
source archive were removed, freeing 242,715,850 bytes. The latest sample is
71% used with 12.08 GB free; relative to the pre-build sample, 406,806,528
bytes remain in use, primarily in the reusable Go build cache, now 1.1 GB.
The module cache is 805 MB. Docker reports 3.789 GB build cache, of which
2.711 GB is reclaimable; it was left intact because it is shared and useful for
future builds. RAM available during the run stayed about 2.15–2.52 GB, swap
was disabled, both build cgroups reported zero OOM events, and production
`/mnt/sberdisk` remained the same read-only rclone mount (PID 2123201, zero
restarts). No test mount or container remains.

The 2026-12-13 alpha GET-only r2 reconciliation preserved the same state and
ledger bytes, added two metadata GET operations, and reported zero payload or
provider mutations. VPS SSD ended at 71% used / 12,075,143,168 bytes free;
available RAM was 2,539,786,240 bytes, swap and OOM were zero, and the
production mount PID/restart count remained 2123201/0. Four action-scoped
temporary files were removed, reclaiming 13,053,952 bytes by `df`; logs and
durable recovery evidence remain.

R3 alpha retained-terminal update, 2026-12-13: the 612-confirmed/one-retained
transaction is now settled in the local `retained` state. GET-only recovery
released its global queue fence; the final, manifest, and single live source
reference remain unchanged, with `GCDone=false`. The unknown DELETE was not
replayed. A targeted Linux regression passed on the VPS and proved an
independent cleanup can proceed while retained history stays purge-ineligible.
The action used two metadata GETs, zero payload bytes, and zero provider
mutations. The original 64 GB ledger now records 36,954,112,581 bytes / 14,328
operations (no reset/refund). Evidence is retained under ignored
`dist/gc-retained-terminal-20261213/`.

Latest VPS resources after temporary-file cleanup: SSD 71% used, 12,074,893,312
bytes free; available RAM 2,557,911,040 bytes; swap/OOM 0. Production
`/mnt/sberdisk` remains read-only at PID 2123201 with zero restarts. Removed
only the three completed R3 runner/binary/plan copies, reclaiming 13,979,648
bytes by `df`; durable logs and recovery evidence remain.

## Remaining release gates

- Preserve the retained alpha DELETE evidence; do not replay. Complete beta GC
  and scoped purge where exact references and owner receipts allow it.
- Establish causal quota-release evidence and explain the 4 GiB discrepancy.
- Complete mixed-workload endurance and crash/recovery acceptance.
- Validate unattended auth renewal, reconnect, expiry, reboot and rotation.
- Publish the reviewed four-commit range only after authorization, then obtain
  green hosted CI for that exact range.
- Complete production rollout, rollback and final v1 acceptance.
