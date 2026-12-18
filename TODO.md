Current v1 scope excludes private-network authentication behind NAT by
operator decision. This mode is untested. Keep the Windows JWT task manual
and one-shot. Historical overlay and hourly delivery notes below are
superseded. See [current evidence](docs/RELEASE_STATUS.md).

2026-12-19 RW investigation: read-only VPS checks found the account-wide
`sberdisk_rw` mount active as `fuse.rclone rw` with `--bwlimit 2M`, plus a
separate active ChunkFUSE torrent inbox limited to 2 MiB/s. The previous
release report's RO state is stale. A 32 MiB write staged at 12.2 MiB/s,
`fsync` completed at about 0.99 MiB/s, and cold readback matched at 2.12
MiB/s. The earlier 118 KiB/s torrent run was peer-fed, so it does not
establish disk speed. Next: repeat the same torrent over loopback HTTP Range
webseed in a new bounded scope and reconcile the 3x transfer-ledger payload.
See [RW throughput diagnosis](docs/RW_THROUGHPUT_DIAGNOSIS.md). No NAT auth
test is planned.

2026-12-17 P1-04 live two-client restart passed in 241.57 s with two
8 MiB final digests independently matched via RO rclone. Retain the completed
actor. A separate live `action_required` challenge in a new Chrome profile,
attended login, restricted one-shot delivery and full read on the same
production mount passed. Verify the exact candidate before tagging. See
the release audit above for limits and separate download/publication times.

2026-12-17 earlier checkpoint: exact hosted CI run `49886530235` passed 8/8 for source
commit `70401a99baaab48bb10abdc9c8ef63c1f11d1d14`. A sealed-source A/B check,
two audited binary roots and two current-source verified RC package
assemblies passed. The candidate then passed the controlled production
read-only switch, API listing, both sentinel SHA/size checks, EROFS and the
same checks after service restart; the 180-second rollback watchdog was
disarmed after success. Production is `fuse.rclone ro`, PID 22454, restarts 0.
No cloud mutation or VPS reboot occurred. A primary-evidence review also
confirmed the fresh two-Transmission 11h11m10s live endurance PASS: 637,534,196
final bytes, 1,178/1,178 owned source purges, exact 2,470,445,056-byte provider
quota release, cold full SHA/EROFS for both finals, 155,971,584-byte measured
peak and OOM=0. The installed ChunkFUSE binary SHA matches this candidate;
the relevant runtime and test sources are unchanged from the actor's source
commit. The terminal transfer-ledger snapshot is unavailable and remains a
recorded evidence limit. This closes the uninterrupted endurance result, not
restart-under-load or the broader fault matrix. The historical 8,537,580-byte
quota variance remains accepted by the user. v1.0 is not published. Private-
network authentication behind NAT is an untested optional feature and is
excluded from v1 by the operator's 2026-12-18 decision; it is not a release
gate. Future attended recovery from `action_required` remains a separate
release question.
A new isolated network-loss test also passed: a shadow FUSE reader recovered
after its unit-only egress block was removed, with same-PID full-SHA proof;
production stayed unchanged. The latest documentation head still needs exact
hosted CI. See `docs/RELEASE_STATUS.md` and
`docs/SHARED_STAGING_TWO_STOCK_LIVE.md`.

2026-12-16 final-acceptance update: hosted run `49676620294` passed all 8/8
jobs on documentation checkpoint `dfecd69a21c5b910b939ec4bf66ef45e3bea64b9`;
its 59,460,245-byte RC artifact SHA-256 is
`f193d5ce5f1219397d010c08789413824dc45cabbe90bd474504e83b9a059c05`.
Task Scheduler completed four consecutive hourly intervals at 21:41:15,
22:41:16, 23:41:18 and 00:41:21 UTC, each with `renewal=ok-or-not-due
delivery=provider-verified`. This confirms periodic delivery of the still-valid
JWT, not refresh after expiry. No SSO/MFA prompt.

Follow-up: the running Task Scheduler worker recorded one delivery failure at
01:43:25 UTC, then recovered on its next hourly invocation at 02:43:27 UTC
and delivered successfully again at 03:43:29 UTC. Both cycles recorded
`delivery=provider-verified`. This is evidence that the scheduled retry
recovers on a later interval; the cause of the failed delivery is unknown.
Read-only comparison confirmed the installed private runner is older than the
repository runner and lacks both the manual-login stop guard and enum-only SSH
failure diagnostics. At that checkpoint, the active task was left running and
was not replaced or restarted; it was updated later in the controlled 04:03
acceptance below. This does not prove JWT expiry refresh, mount
reconnect/restart, or whole-host reboot recovery.

At 04:03:52 UTC, after the user was available, the exact repository runner
from commit `9798357` was installed and SHA-256 verified. The prior private
runner was retained as a hash-verified backup. Only the Windows delivery task
was stopped/restarted; its first run recorded
`renewal=ok-or-not-due delivery=provider-verified`, with no MFA prompt. This
confirms the updated runner's live delivery path, but still does not exercise
JWT expiry refresh or restart/reconnect of the VPS mount.

2026-12-16 prior final-acceptance update: hosted run `49648562269` passed all 8/8
jobs on `b10ab9854576b51114410f3bc92c6ee50f60adca`, including the qBittorrent/
kernel-FUSE gate after adding bounded apt transport retries while retaining
exact dependency pins. RC artifact SHA-256 is
`55cb79428051cf476eef1d239b7891a3c4cd93f3f3e955e8630d72d43f5bbebc`.
The earlier `d7c4790` run's apt installation failure is preserved in history.

2026-12-16 hosted/auth acceptance checkpoint. GitHub run `49633823278` is
green 8/8 for `6a3eff1`; hosted RC artifact digest
`f7b7530dab0d6ae2897aa949a57199f58eef5fc5c81a405f672c2b0999f153b6`.
Local Docker A/B reproducible binaries are verified from `bcafe38`; the only
changes through the hosted-green commit are documentation/backlog files.
The dedicated restricted SSH delivery key/helper and scheduled hourly worker
are now installed. Both a headless one-shot and an actual Scheduler invocation
delivered a provider-verified token without SSO/MFA; the token is `0600`
`sberdav:sberdav` in tmpfs and matched the trusted PC's Authorization field
without revealing its value. Candidate service-user API listing, shadow RO
FUSE/EROFS, explicit service restart, and no-token `PathChanged` recovery
simulation passed. All test mounts/units/temp token copies were removed.
Production `/mnt/sberdisk` remains PID 2123201, RO, restarts 0; production
service was not switched. VPS ended at 69% SSD / 12,957,794,304 bytes free,
2,562,027,520 bytes RAM available, swap 0. Hosted run `49848789042` then
passed 8/8 on exact candidate source `dd99645`. The user accepted the historical
8,537,580-byte quota variance as a documented limitation because a later
isolated upload scope showed `UsedBytes` increase exactly equal to uploaded
sources plus finals (3,198,156,788 bytes); no provider response is required.
Still open: recovery from a future `action_required` state, external-carrier/
NAT overlay behavior, automatic mount activation
after token delivery during boot (the 2026-12-16 reboot succeeded, but the
incumbent mount needed one manual start), mixed-workload endurance/fault
recovery, production rollout/rollback and final v1 acceptance. An hourly recovery trigger is
installed; an isolated scheduled action recovered after forced termination,
and the actual task delivered after reinstallation. The production manifest
remains `production_accepted=false` until the remaining gates close.

2026-12-15 current candidate `bcafe38`: full Docker A/B package and verifier
passed, ZIP SHA-256
`d08fda6703922a19d60567c6b5772e42d2a098b304d1d008dfb76e50ea0c6d87`;
source archive SHA-256
`fcedcd685dfdc4b9746d51c713e83080b59a964bf8de4d84cfbda892121fecb2`.
Memory peaks 587182080/558096384 bytes, OOM counters zero. Linux/amd64
compile-only package build passed. Hosted rerun must confirm the new teardown.

2026-12-15 current exact-HEAD `ca5d48a`: full Docker A/B package and verifier
passed. RC SHA-256
`ad70673e7b3c3948f8f5b1d36f32ce009a11aa0b8cf31497bf6dd816a8471b08`;
memory peaks 584323072/568066048 bytes, OOM counters zero. Hosted CI for the
range is still pending.

2026-12-15 preflight: current `/opt/sberdav/current` points to old release
`052ec614`; its auth CLI rejects `token import --verify`. The forced delivery
helper/key must wait until the compatible verified RC CLI is staged in an
isolated release directory. No import was attempted. With a temporary
`0600 sberdav` tmpfs token, the exact production rclone binary/plugin/config
passed a read-only API listing as `sberdav`; current configured token remains
root-only. Production mount PID 2123201 was not changed.

2026-12-15 exact-HEAD local package `a037b71`: Docker A/B and package
verification passed, ZIP SHA-256
`426f9b748bd81c95c1a53d40ab0e74eef3c5c800ebfce8f22352039cb4f6d4d4`, source
commit `a037b7163b116a1c98aaa9efeffbe7be07c4c86a`, OOM counters zero. Hosted
run `49626951231` passed 7/8; the one failure was kernel read-only test teardown
after the read/EROFS assertions had passed. Added a lazy-unmount fallback and
diagnostic logging; fresh hosted CI remains required.

2026-12-15 final candidate `45a8901`: corrected Docker A/B packaging and
exact RC verification passed. Package SHA-256
`562d37b21c23b00219dee2cc5daa7117eb6c4dd374a935aefb5021b5b49a2c94`, source
archive SHA-256
`d42249820cb9013ef74cf22326776a8c424ae356d7060324dbbfbf9a66092616`; memory
peaks 576278528/564707328 bytes and OOM counters zero. Static service guard
passed (5 tests/1 platform skip); sealed-image `sh -n` passed. Hosted CI is
still pending for this commit.

2026-12-15 final-acceptance preflight / RC reproducibility update. Corrected
local Docker A/B packaging passed on `5d72ad2`, exact package verification
passed (ZIP SHA-256
`902c3c6af87a4670779e5444d9991d23b14c21aba42bdcd5eedc67aaf83d4843`), both
builds byte-matched, six binary/plugin hashes matched the prior hosted RC, and
OOM counters were zero. Hosted CI for this fix is still pending. Before live
recovery tests, comprehensive read-only preflight found the dedicated SSH key
is not authorized and no forced importer is installed. More critically, the
active mount's token file is root-only and unreadable by its `sberdav` service
user; an exact-environment read-only API listing stopped at local credential
read. Production mount PID 2123201 was left untouched. No reconnect/restart
test should begin until credential staging, forced delivery and service-user
API preflight pass. See `docs/RELEASE_STATUS.md` and `docs/TODO_RELEASE.md`.

2026-12-14 shared-scope post-purge acceptance: the distinct `c2f4920fbe5c4a31`
scope completed all 1,221 permanent purges and released exactly 2,560,622,592
quota bytes. Independent cold FUSE full SHA-256 and EROFS passed for both
finals (637,534,196 bytes); all 4,903 protected files are unchanged. Ledger
is 48,026,910,104 / 96,000,000,000 bytes and 25,078 ops, without reset.
Audit unit is inactive/success, test mount/cgroup absent, memory events zero,
observed peak 54,210,560 bytes and no restarts. Production RO PID 2123201 is
unchanged. SSD 72%, free 11,794,632,704 bytes; five helper duplicates reclaimed
24,576 bytes. The original r3 writer remains failed at source review;
uninterrupted mixed endurance is still open. Full record:
`docs/SHARED_STAGING_TWO_STOCK_LIVE.md`.

R3 update supersedes the alpha status below: its 612-confirmed/one-retained
GC transaction is settled as `retained`; GET-only recovery released the shared
queue fence without replaying DELETE or changing the final, manifest, or live
source reference. `GCDone=false`, retained object remains purge-ineligible.
Targeted Linux recovery regression passed on VPS; independent cleanup is now
unblocked. Ledger is 36,954,112,581 bytes / 14,328 ops; this action added two
GET ops and zero payload/mutations. Latest VPS: SSD 71% used, 12,074,893,312
bytes free; RAM available 2,557,911,040; swap/OOM 0; production RO PID 2123201,
restarts 0. R3 binary/runner/plan copies removed, 13,979,648 bytes reclaimed;
logs and recovery state retained. See `dist/gc-retained-terminal-20261213/`.

Current beta cleanup update, 2026-12-13: all 625/625 exact sources
(1,310,720,000 bytes) reached terminal GC; the original final remains intact,
with zero source refs and `GCDone=true`. The earlier GET-only planner error was
misclassified as provider transport; local inspection found it was a planner
scope bug caused by unrelated terminal-retained alpha history. The planner
now excludes retained transactions from purge candidates while preserving
their remaining live reference. A focused `-race` regression passed on VPS.
Fresh purge plan SHA-256 `6317e45079f512562626088f679b98885fbdaf0fad122956bbf040e95bf9583a`
matched all 625 exact source IDs/paths/sizes/SHA and protected the final.
Permanent purge completed in ten bounded passes: 625/625 exact targets are
confirmed, with no unknown or retained purge outcomes. Provider UsedBytes fell
and AvailableBytes rose by exactly 1,310,720,000 bytes, matching the reviewed
source sum. Final ID/SHA and the zero-reference `GCDone=true` manifest were
preserved. The cumulative ledger is 55,973,183,315 / 64,000,000,000 bytes and
23,387 operations, with no reset/refund. Purge transaction SHA-256
`601d9a31ad8f409c453edddb3300784d7abef819544e43cc37466145bc9b7402`.
VPS after the run: SSD 72% used / 11,892,150,272 bytes free; RAM available
2,566,692,864 bytes; test cgroup peak 22,106,112 bytes; `oom_kill=0`.
Production RO PID 2123201 remained active with zero restarts; test mount and
purge cgroup are absent. No VPS temporary artifacts were removed in this run;
the 625 owned SberDisk trash objects returned 1,310,720,000 bytes of provider
quota. Evidence remains under ignored `dist/beta-gc-r3/` and the VPS scope.
See `docs/RELEASE_STATUS.md`.

P0-03/P0-04/P1-03/P1-04 current checkpoint, 2026-12-13. The 4 GiB
source cleanup (1,491/1,491) and independent cold final SHA/EROFS audit passed.
Quota reconciliation remains open: the exact source purge sum was 6,253,707,264
bytes, while provider `UsedBytes` fell by 6,245,169,684, a difference of
8,537,580 bytes. The 1,491 source proofs have no duplicate `(SHA-256,size)`
entries; deduplication within that reviewed set does not explain the gap.
A follow-up read-only quota GET 32m01s later returned the exact same total,
used, and available values (one operation, zero payload bytes); short-term
quota propagation does not explain the 8,537,580-byte difference. See the
private sample in ignored `dist/quota-observer-4g/result-followup-20261212.json`.

The separate retained alpha GC transaction is settled: 612/613 source
removals are confirmed and one uncertain source remains retained. GET-only
recovery marked the transaction `retained` and released the shared queue fence
without changing the final, manifest, or live source reference; `GCDone` stays
false and the retained object is purge-ineligible. The unknown DELETE was not
replayed. The original 64 GB ledger is 36,954,112,581 bytes / 14,328 ops; no
reset or refund. Full evidence remains in ignored `dist/gc-recovery-retry/`
and `dist/gc-retained-terminal-20261213/`.

Latest VPS check after R3 cleanup: SSD 71% used, 12,074,893,312 bytes free;
available RAM 2,557,911,040 bytes, swap 0, OOM 0. Production read-only mount
PID 2123201 remained active with zero restarts. Three R3 temporary files were
removed, reclaiming 13,979,648 bytes by `df`; durable logs, receipts, and
recovery state were retained.

Attended Sber ID/MFA, verified-TLS profile checks and the protected token
handoff were confirmed. Automated renewal/reconnect/expiry/reboot remain open.
Targeted Linux recovery diagnostics and vet passed; full private evidence is in
ignored `dist/`.

Hosted CI update, 2026-12-14: run `49212665711` passed all eight jobs on
source commit `723f380c454100f9e71413312ebe5e54ac075a16`, including kernel
FUSE/crash recovery and reproducible RC packaging. Historical pending-hosted
notes below are superseded for that commit; source changes require fresh CI.

Historical 2026-12-14 gate list (superseded): the user accepted the 4 GiB
quota variance on 2026-12-16; production rollout passed on 2026-12-17.
Current open gates are listed at the top of this file and in
docs/RELEASE_STATUS.md.
The separate 4,096-byte two-job purge shortfall is strongly reconciled to a
concurrent owned 4-KiB canary: a fresh verified-TLS review found the exact
object, then its bounded selective purge reduced `UsedBytes` by exactly 4,096
bytes and confirmed absence from active namespace and Trash. The historical
final quota sample had no object inventory, so exact in-window presence is not
directly recorded. See `docs/RELEASE_STATUS.md` for evidence. The 4-GiB
8,537,580-byte quota variance was not reconstructed for that historical
account-wide window. The user accepted it under the updated criterion on
2026-12-16, so it is a documented limitation, not a release gate.

VPS cleanup checkpoint 2026-12-13: removed two completed, SHA-verified
operational binaries after confirming no live process used them. This reclaimed
30,613,504 bytes by `df`; durable evidence and recovery state remain. VPS is
71% used with 12,050,255,872 bytes free, available RAM 2,565,636,096 bytes,
swap off, `oom_kill=0`, production RO PID 2123201 and zero restarts.
Hosted run `49073157222` for `df7776c` exposed a fixture error in the repeated
read-only replacement-inspector selection: its journal directory was not
created with the required `0700` mode. Setting the mode explicitly fixed the
selection; Linux `-race -count=5` and Windows `-count=5` each produced ten
PASS lines. Hosted rerun is still pending. The fix is local and not yet in
`origin/main`; production rollout and acceptance remain blocked on the other
open gates.
After this bounded repro, VPS SSD had 11,891,044,352 bytes free (72% used),
2,563,588,096 bytes RAM available, swap/OOM 0; production RO stayed at PID
2123201 with zero restarts. Exact remote diagnostic artifacts were removed
after copying logs, reclaiming 109,449,216 bytes by `df`; the local Windows
cache was removed (115,768,045 bytes), while logs and the sealed archive remain
under ignored `dist/ci-diagnose-df7776/`.
See `docs/RELEASE_STATUS.md`,
`docs/TODO_TORRENT_PIPELINE.md` and `docs/TODO_RELEASE.md`.
R3 alpha retained-terminal update, 2026-12-13: the 612 confirmed source
removals and one retained source are now a settled `retained` transaction.
GET-only recovery released the shared queue fence while preserving the live
source reference, final, manifest and `GCDone=false`; the uncertain DELETE was
not replayed. A targeted Linux regression passed on the VPS and verified an
independent cleanup can proceed while retained history stays purge-ineligible.
Two metadata GETs advanced the original ledger from 36,954,112,581 / 14,326 to
36,954,112,581 / 14,328; payload and provider mutations were zero. VPS ended
71% used / 12,074,893,312 bytes free, RAM available 2,557,911,040 bytes,
swap/OOM 0; production RO PID 2123201, restarts 0. Removed only R3 temporary
binary/runner/plan copies (13,979,648 bytes by `df`); durable evidence remains.
Evidence: ignored `dist/gc-retained-terminal-20261213/`.

Historical checkpoints below are superseded by this current summary.
P0-04, 2026-12-10. The direct retained 4 GiB `execute-completion-gc` attempt for
`v151large_427b23417cd641d0` stopped on a source metadata deadline with its
durable transaction still `prepared`, zero source attempts and no delete or
purge POST. The exact plan/fence, receipts, finals and cumulative ledger are
preserved. The mounted owner worker's large GC/purge pass timeout is now 12
hours (legacy stays 10 minutes); its existing focused Linux policy test and
vet passed on the VPS. This policy is separate from the direct CLI timeout and
does not explain/fix r5. The exact-hash local ledger increase to 128 GB is
applied with spend/counters preserved. Resume the same prepared GC with the
current Linux owner only after rechecking plan/fence/attempts and finals. See
`docs/RELEASE_STATUS.md`.

P0-04/P1-05, 2026-12-09. Commit `8437fc2` passed the focused immutable
metadata timeout retry regression under `-race` on the Ubuntu VPS using the
pinned Go 1.26.11 Docker image (4.542s, exit 0, sampled RSS 348 MiB, no OOM or
restart). The test was offline/loopback only. This validates the safe GET
retry change but does not close retained 4 GiB cleanup, hosted CI or production
acceptance. Exact resource and cleanup records are in
`docs/RELEASE_STATUS.md`.

P0-04, 2026-12-09. The retained GC plus purge cannot fit the old 96 GB ledger
ceiling with 31.668 GB remaining. The large-file ceiling is raised locally to
112 GB, preserving the 64 GB regular tier and 500 MB default; the live ledger
is still 96 GB and unchanged. Before any run, regenerate exact GC/purge plans,
calculate bounded retries and ops against both phases, then use the exact-hash
increase action without resetting spend. See `docs/RELEASE_STATUS.md`.

P0-04, 2026-12-09. The retained 4 GiB cleanup attempt for
`v151large_427b23417cd641d0` failed before a transaction on a source metadata
GET timeout. No delete/purge POST occurred; the original receipts, objects and
ledger are retained at 64,331,710,242 / 96,000,000,000 bytes and 19,514 ops.
Immutable metadata GETs now permit up to three consecutive-timeout retries;
the complete local `pkg/sberdisk` suite passes, while the race and VPS CI
results for this change are pending. Read the exact state and resource record
in `docs/RELEASE_STATUS.md`; do not replay this action or infer cleanup success.

P0-04, 2026-12-09. Corrected the cleanup budget forecast: first GC execution
performs a fresh complete source/final review before transaction admission, in
addition to execution proofs; purge has a separate fresh review and two final
proofs. The 112 GB ceiling could leave insufficient room for purge, so the
large-file cap is now 128 GB. The active r5 binary and ledger remain at their
already-open 112 GB cap; after r5 releases its lock, increase the exact ledger
limit by hash without resetting spend, then continue only from recorded phase.
See `docs/RELEASE_STATUS.md`.

P0-02, 2026-12-09. Linux ChunkFUSE CI now repeats durable queue corruption,
rebinding/overflow, unsafe history directory and corrupt receipt refusals five
times under `-race`, with explicit PASS counts. These fixtures are local-only;
hosted execution remains pending. See `docs/TODO_TORRENT_PIPELINE.md`.

P0-02, 2026-12-09. Linux ChunkFUSE CI now repeats source GET cancel/deadline
classification and graceful worker shutdown while the immutable GET is
blocked, five times each under `-race`. The workflow requires five explicit
PASS records per test; hosted execution is pending. No new provider traffic or
state mutation is part of these cases. See `docs/TODO_TORRENT_PIPELINE.md`.

P1-05, 2026-12-08 follow-up. The sealed source for commit
`585ad95cb4044d488614a2120da6ef522fe23775` passed the private-content audit
(949 files, source SHA-256
`e797e8d40a19d04a4938c8ceba2d876afd4241b60ff3fe65349caabc1ea9cf71`). Two
offline Linux/amd64 RC builds from the exact pinned Go 1.26.11 Trixie image
passed binary allowlist, ABI/plugin loading, dependency and checksum audits;
their six-binary checksums and two ZIPs matched byte-for-byte. RC ZIP SHA-256
`0739b15520aff77ed2fa426b44e24ca79e22267e6f590df955cfe072cb8e285a`,
59,384,703 bytes, with `production_accepted=false`. Build memory peaks were
889,036,800 and 390,238,208 bytes, all OOM counters zero. Local package
verification passed again; ZIP and evidence are retained in ignored `dist/`.
VPS disk peaked at 86% (5.89 GB free) and ended at 84% (6.71 GB free) after
removing 797,557,585 bytes of temporary files and workdirs plus the exact
tagged builder image; host RAM available at teardown was 2.53 GB, swap 0.
Production RO PID 2123201 had zero restarts/OOM events. Hosted CI, external
clone/build, deployment A/B and production acceptance remain open.

P1-01, 2026-12-08 follow-up. The required stock Transmission/owner active-write
SIGKILL CI selection passed twice under `-race` on the Ubuntu 24.04 VPS, each
cycle in about 65s. Both cycles recovered acknowledged staged bytes without
reposting the uncertain upload, then resumed Transmission and verified the
complete 8 MiB final at SHA-256
`9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262`.
Invocation `fd3a71af85324c9eba8157c4aff33c56`, race binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`; systemd
limited the unit to 50% CPU and 512 MiB with no swap, reporting peak 333.9 MiB.
Exit was zero; test mounts/processes were gone. Production RO PID 2123201 had
zero restarts and zero service OOM events. Disk used rose 94208 bytes (free
6942224384 -> 6942130176); host available RAM changed from 2574561280 to
2545295360 bytes, swap remained zero. No test artifact needed manual removal.
Hosted CI and separate provider-side crash acceptance remain open.

P0-02, 2026-12-08 follow-up. `TestOrdinaryCompletionInterruptedRequestKernel`
passed both required boundaries on the Ubuntu 24.04 VPS under `-race` in
7.54s: session-creation response cut and multipart body cut after 32768 source
bytes, with 33630 TCP ACKed bytes. Both recovery states remained blocked with
zero new final calls/replay. Invocation
`0748ef6f6910497fbef8b266ebce2d36`, race binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`; loopback
fixture, no provider credentials/API. The 50% CPU / 512 MiB / no-swap unit
exited cleanly and its test mounts were removed. Hosted CI and real-provider
request-cut acceptance remain open.

P0-02, 2026-12-08 follow-up. The current kernel-FUSE
`TestCompletionShutdownDuringUnknownHTTP` CI selection passed on the Ubuntu
24.04 VPS in 4.66s under `-race`; both `applied` and `absent` subtests emitted
PASS markers. Each recovered on cold RO FUSE, rejected writes with EROFS and
never replayed the unknown upload. The fixture used loopback only, no SberDisk
credentials/API. It ran in a systemd cgroup capped at 50% CPU and 512 MiB RAM
with swap disabled, invocation
`0d404aba920544f99cced81ec434415f`, race binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a5`. After
teardown the test mount and cgroup were absent; production RO PID 2123201
remained active, restart count 0, service OOM events 0. Hosted GitHub CI and
provider-side crash acceptance remain open. VPS disk used bytes increased by
24576 (free 6942269440 -> 6942244864); available host RAM changed from
2578817024 to 2583101440 bytes, with swap still 0. No temp artifacts needed
manual removal.

P0-01, 2026-12-08 follow-up. A fresh, unique ordinary-layout scope
`/_go_sberdisk_rwtest_v153qbittorrent_a4dc1f85b96e3c72` passed the real
qBittorrent 4.6.3/libtorrent 2.0.10 kernel-FUSE writer under `-race` on the
Ubuntu 24.04 VPS in 43.22s. The harness required namespace3 `files/` binding
before download. Both finals passed cold read-only FUSE size/SHA and EROFS;
the continuously mounted production read-only rclone filesystem independently
read the exact ordinary paths and matched both full SHA-256 values:
`files/Release/alpha/a.bin` (196625 B,
`f1157f3aad4bdd0d4185a25d35a06514e6b5df2bfb81c400bbdf5ac9e723c92e`) and
`files/Release/beta/b.bin` (134153 B,
`24040bd90d17e9f6161a7080437844eb0b8e3753799405244997161ff0964b39`).
The plan SHA-256 was
`be0ff326cfeb13cba1b97d68402046e75895bd9228178c03bc82393b4f9e53a4`; the
durable ledger ended at 2037812/8388608 bytes and 29 operations with no reset.
Provider sources/finals were retained; this scope performs no GC, soft-delete
or purge. Test FUSE mount was absent after teardown and production RO PID
2123201 remained active with zero restarts. Disk remained at 84% (6.94 GB
free), available RAM 2.57 GB, swap 0. Hosted CI and wider scaling/recovery/
endurance gates remain open.

P0-01, 2026-12-08. The opt-in real qBittorrent 4.6.3/libtorrent 2.0.10
provider writer completed on the target Ubuntu 24.04 VPS under `-race` in
50.589s (test 49.56s), but a follow-up production-mount review found that the
harness used namespace2: the cloud root exposed only `chunkfs/` and `final/`,
not the planned ordinary `files/` tree. Treat this as a legacy-path writer and
cold-read pass, not ordinary-layout acceptance. Exact prepared scope root
`/_go_sberdisk_rwtest_v153qbittorrent_9ed13986f1604a47`, infohash
`44c76dfba73a6acf328abd79e03888ab46bc85f0`, and plan SHA-256
`d824b68e529ac07736339c8aedd86e38f0f29d14ad7ed1758a55f1699aa45a21`.
Two finals passed cold read-only FUSE SHA/size checks and writes failed with
EROFS in that legacy namespace: `Release/alpha/a.bin` 196625 B, SHA-256
`f1157f3aad4bdd0d4185a25d35a06514e6b5df2bfb81c400bbdf5ac9e723c92e`, ID
`93b5781c03743c9d4a068dd4393bc0fa`; `Release/beta/b.bin` 134153 B, SHA-256
`24040bd90d17e9f6161a7080437844eb0b8e3753799405244997161ff0964b39`, ID
`b4eb47ce93f57d953081434cefef4fa1`. Ledger ended at 2037812/8388608 bytes
and 25 operations, no reset; measured application transfer was 1699584 B,
cold read traffic 458752 B. Sources and finals were retained; no GC/delete/
purge was run. qBittorrent and test mount were absent at teardown; production
RO mount PID 2123201 remained unchanged. The durable consumed marker forbids
writer replay. The ordinary-rclone path check returned ENOENT because the
ordinary files were never published; this exposed a harness defect, not an
SSH blocker. The qBittorrent harness now requires namespace3; a new unique
ordinary-layout scope is required. Hosted CI and wider scaling/recovery/
endurance gates remain open.

P0-02/P0-04, 2026-12-08. Current committed `TestCompletionBindingKernelReadOnlyRestoresWithoutWorker` passed the exact Ubuntu CI selection five times under `-race` on the target Ubuntu 24.04 VPS: 5/5 explicit PASS, package 1.681s. It checks cold final bytes, EROFS, and unchanged durable job, queue and namespace across the review-only read-only mount. No provider API is used. Production `/mnt/sberdisk` remained read-only; hosted CI is still pending. Source commit `0406c5e4899c8c19173a03e026936fa17fc5b990`.

P0-01, 2026-12-08. Historical credential-free qBittorrent PREPARE_ONLY evidence for root `/_go_sberdisk_rwtest_v153qbittorrent_9ed13986f1604a47`, infohash `44c76dfba73a6acf328abd79e03888ab46bc85f0`, 330778 source bytes, plan SHA-256 `d824b68e529ac07736339c8aedd86e38f0f29d14ad7ed1758a55f1699aa45a21`. The plan was subsequently consumed by the live writer described above; do not treat it as pending or replay it.

P0-04, 2026-12-08. Retained GET-only v4b cold FUSE acceptance PASS4868.77s:
4,294,967,259 bytes, full SHA-256
`8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`, three
ranges and EROFS. Exact plan/final identity and queue/namespace digests matched;
SDK mutations were blocked. The cumulative ledger advanced without reset or
refund from 50,247,139,217/96,000,000,000 bytes and 14,096 ops to
54,542,204,780 bytes and 18,195 ops. Independent teardown confirmed scope and
cgroup absent, test mount absent, production RO PID 2123201 unchanged. Preserve
the earlier v3 timeout; never replay the writer. Invocation
`e1bbc5784cf9444183f85364d50a15dc`, test binary SHA-256
`6f5e69c3ee492f49bce86a95777fa90931a34d49d9e289ae3e4f2a44c81b899f`.

P0-01/P0-05, 2026-12-08. The required Ubuntu kernel-FUSE job runs
`TestKernelStagingCompactsRecordsWithNoTransfer` under `-race` and requires an
explicit PASS line. The exact test passed on the target Ubuntu 24.04 VPS in
10.671s (Go 1.26.0): 6,144 fragmented 16 KiB records, 192 MiB staging cap,
durable acknowledged reads after local compaction, and zero provider traffic.
The test teardown completed and production `/mnt/sberdisk` remained RO. Hosted
GitHub kernel-FUSE execution remains pending; no hosted result is claimed.

P1-05, 2026-12-08. The sealed source archive at commit
`6803daa212f0586002e1c95191c2a36a62186d1c` passed the private-content scanner:
949 files, 9,144,320 archive bytes, SHA-256
`9ff6c4ac1da016dee92eee01a4671f4f0b5939d8cc95be36b69adc5401440b35`.
Hosted CI and fresh external clone/build remain pending.

P0-02/P0-04, 2026-12-08. Linux FUSE CI now repeats the queue-bound read-only
mount/no-worker regression five times under `-race` and requires five explicit
PASS results. The regression checks exact queue and namespace digests as well
as the completed job before/after. The mount opens the queue through
review-only locking; a required binding write fails closed. Linux/amd64
cross-compilation and vet passed; hosted Linux execution is pending.

P0-04, 2026-12-08. Added an opt-in retained 4 GiB cold read-only acceptance
path for the completed `v151large_427b23417cd641d0` scope. It binds to the exact
retained plan SHA, final ID/size/SHA, and queue/namespace digests; the SDK client
is GET-only, and the original cumulative ledger is reopened without reset. It
requires full cold SHA-256, range checks, EROFS, unchanged queue/namespace and
ledger growth within the existing ceiling. Read-only FUSE opens the completion
queue in review-only mode so a required binding write fails closed. The first
live reader used small `cat` reads and was stopped after 64,094,208 output bytes
in 4 minutes at about 16 MiB/min. Ledger spend was preserved: 46,001,356,689 /
96,000,000,000 bytes, 10,044 ops (delta 66,289,664 bytes / 563 ops); plan SHA
remained exact, test mount absent, production RO unchanged. The consumer now
uses 1 MiB `dd` reads. Linux/amd64 test binary cross-compilation and vet passed;
full SHA/EROFS remain open. See `docs/ORDINARY_LARGE_FILE_TIER.md`.

P0-04 read-deadline follow-up, 2026-12-08. A live 1 MiB-block reader reached
558 MiB after 11.5 minutes; one provider range read took 62 seconds across
metadata lookup/open. The 2-hour outer test bound still applies; the cold
consumer deadline is raised to 110 minutes so bounded transport delays do not
force a false timeout. Full size/SHA/EROFS and the original ledger ceiling stay
mandatory. Current 90-minute binary remains active and is not restarted.

P0-01, 2026-12-08. Added a dedicated Ubuntu 24.04 qBittorrent FUSE gate using
exact apt versions qBittorrent 4.6.3-1build2 / libtorrent 2.0.10-1.1build2.
The test configures and verifies POSIX disk I/O, downloads a private multi-file
torrent from a loopback-only tracker/webseed into the real kernel ChunkFUSE
mount, checks exact bytes/SHA, and verifies the production completion wrapper
enqueues the client's `%I` exactly once. The real local completion queue and
worker publish the offline final; a cold read-only FUSE mount reads those final
bytes and rejects writes with EROFS. No SberDisk credentials or API are used.
Linux cross-compilation and vet passed locally; Docker/FUSE is unavailable here,
so hosted Linux runtime remains unverified. Live cloud publication from
qBittorrent remains a separate P0-01 gate. An opt-in real-provider harness is
now implemented with exact root-pattern, verified-TLS/auth and quota preflight,
an 8 MiB cumulative payload ledger, separate prepare-only plan generation and
exact plan-SHA approval before cloud writes, retained sources/finals,
provider-ID receipts and a fresh cold read-only audit. Offline Linux unit cases
assert deterministic plan bytes, exact SHA approval and the hard payload ceiling;
they still need runtime execution on Linux CI.
A durable consumed marker prevents rerunning a scope after writer start. It has
not run against SberDisk; no GC, soft-delete or purge is in this scenario.

P0-01 follow-up, 2026-12-08. The stock qBittorrent FUSE test now requires
successful SIGINT and a zero exit code from qBittorrent after the download and
completion-hook assertions. Linux/amd64 test-binary cross-compilation and
ChunkFUSE vet passed locally; actual kernel execution still requires hosted
Linux CI because the local Docker engine is unavailable.

P1-05, 2026-12-08. Added an Ubuntu CI job that builds the internal Linux RC
from an audited `git archive`, pins the Go 1.26.11 amd64 image digest, resolves
all three module graphs before the isolated phase, and runs two builds with no
network, no capabilities, read-only root filesystem, 2 CPU/2 GiB and bounded
PIDs. It independently audits both six-binary outputs, compares binary
checksums, packages/verifies both ZIPs and requires byte-identical archives.
The five applicable offline packager tests passed locally (two Linux staging
tests skipped); the Docker build and Linux runtime remain unverified locally
because the daemon is unavailable. The sealed `34c3c1d` source archive passed
the production private-content scanner: 947 files, 9,041,920 bytes, SHA-256
`9d272e6153b0f4ca2f240bbc1f6fe08f96eb31b5eeb6ed3987c24d1942415e55`.
Hosted execution remains required.

P1-05 security maintenance, 2026-12-08. Updated CI and active Docker build
toolchains from Go 1.26.10 to the patched 1.26.11 release, pinned the offline
RC, rclone test and RO WebDAV builder images to the linux/amd64 Trixie manifest
digest, and aligned the RC builder/auditors and fixtures. Historical build
records remain unchanged. The Docker daemon was unavailable in this session,
so image pull/build and hosted CI validation remain pending.

P1-05, 2026-12-08. Added a dedicated Ubuntu CI job that dynamically builds
the rclone host and plugin from the same module graph, then exercises
registration, `lsf`, `copy`, a read-only kernel FUSE mount, exact file bytes,
and exact `EROFS` write rejection using only the TLS loopback mock. The runner must expose
`/dev/fuse`; missing FUSE is a hard failure. The mock now accepts an isolated
state directory so its CA remains inside the test's private temp scope. The
driver pins the API hostname to loopback, refuses conflicting overrides and
unsets proxy variables before using a dummy credential. Locally, `bash -n`,
`go test ./testdata/mockapi`, `go vet ./testdata/mockapi`, and diff checks
passed; kernel runtime execution is unavailable on Windows. The sealed archive
for `daf84cf` passed the production private-content scanner: 948 files,
9,062,400 bytes, SHA-256
`80f8a1abac7e49096a87676f4eb686e50a2162e658f3f74bce8541276e2976b8`.
The EROFS assertion checks the Linux errno directly, rather than treating an
arbitrary failed write as acceptance. The sealed archive for `c6a93e9` passed
the production source scanner: 948 files, 9,062,400 bytes, SHA-256
`de684ac5c5d3378ab230592c6c1307b46fa92ffdf898dda1fa366081cacdf007`.
Hosted Linux FUSE execution remains pending.

Follow-up `7bd913c` clears any inherited `RCLONE_PLUGIN_PATH` before the
negative host-embedding check. The shell syntax check and sealed source audit
passed; archive SHA-256 is
`8270e152c84f7b941645cfb397e8945970353a1dbb46e10373cb60b11d099af1`.

P1-01, 2026-12-08. Added a dedicated Ubuntu Linux CI job for
`TestStockTransmissionAndOwnerSIGKILLDuringWrite`, installing stock
Transmission and kernel FUSE, requiring `/dev/fuse`, and running the test
twice under `-race`. The step counts explicit `PASS` lines so missing
prerequisites or a test skip cannot count as acceptance. This is the offline
loopback crash/resume gate, not live-provider crash acceptance. Hosted
execution remains pending.

P1-02/P1-05, 2026-12-09. Linux SDK CI now requires five explicit PASS lines
for the isolated subprocess SIGKILL cut after the replacement candidate receipt,
under `-race`. A missing or renamed test can no longer make an empty `-run`
selection look green. This strengthens the offline CI gate; hosted execution
and the remaining replacement acceptance are still open.

P1-02/P1-05, 2026-12-09 follow-up. Windows CI now requires ten explicit
read-only transport/inspector PASS lines across five repeats; Linux requires the
same under `-race`. The exact Windows workflow command produced all ten PASS
lines locally. GitHub-hosted status remains unverified because `gh` is absent
and the GitHub Actions endpoints were not accessible from this environment.

P1-02/P1-03/P1-05, 2026-12-09. Added an opt-in real-provider cleanup follow-up
for the candidate-receipt SIGKILL fixture. It binds a sealed plan and prior
crash/result hashes, rechecks both full object hashes and exact sandbox contents,
then permits only the two reviewed soft-deletes and two same-ID purges. A durable
transport ledger carries forward the accepted 61 attempts/2,967,266 reserved
bytes, caps crash recovery at 128 operations and exact cleanup at 144 total
operations (both within 8 MiB), and stops on any unresolved POST. The
first replacement cleanup worker performed the two exact planned soft-deletes
and the provider IDs were later recorded absent from Trash, but its final root
listing hit the 128-op ceiling. The result file was not written. This exposed
that purge uses a fresh HTTP client which the cleanup transport had not wrapped;
the two purge requests therefore bypassed the harness observer. Never replay
this consumed cleanup actor. The client now wraps all three transports. A
separately planned GET-only audit confirmed both exact IDs absent from active
namespace and Trash and the provider root empty; cumulative use is 140
attempts/3,491,606 bytes, with no reset. All three new transport guards passed
five Linux repetitions; hosted CI and a fresh instrumented cleanup acceptance
remain open. The follow-up candidate-receipt canary in a fresh scope also
failed during GET recovery: two exact rename POSTs were admitted, then the
provider reported an accepted rename not yet visible. The actor has two
unresolved local intents and no terminal result; preserve it and do not replay
or clean it until a separate GET-only identity review. Production mount stayed
read-only and unchanged.

P1-02, 2026-12-09 follow-up. The retained scope
`/_go_sberdisk_rwtest_v1replacecrash_6661403471634310` was inspected with the
exact sealed plan and a mutation-blocked `NewReadOnly` client. The target matched
candidate ID 1537132087 / 65,712 bytes / SHA-256
`4dafaa5d08eb1a99142c0245449bd4a26e7c23d830a7af4176b0e106b463d3a7`; the
backup matched previous ID 1537132033 / 16,401 bytes / SHA-256
`6d49335db326d5202de13e1b1e2c23a96a0634b72947f3235df126dcadc4cd31`; the
candidate path and old target identity were absent. `replacement recover` then
reverified both complete files and the exact namespace via GET, and committed
the existing local journal to `complete` with zero pending markers and zero
cloud mutations. The admitted plan and writer/observer attempt files remained
byte-identical. This closes only the candidate-receipt crash scope; no cleanup
was run. Receipt SHA-256
`130074657d76cfe092c73c78ebb1f3839e6598edaf7ded1d1b017bc6cab94afb`;
inspection JSON SHA-256
`b0a4f0f7c24d363c0b3d26ea9e8bf045f165c418e2c0a7240081019a0fec5622`.
The production RO mount remained PID 2123201; actor and cleanup limits were
not reset. Other replacement crash boundaries and production acceptance remain
open.

The separate shared-staging endurance actor completed two finals and cold
full-SHA/EROFS checks but its raw quota assertion failed after 2h45m. A strict
GET-only inventory later found exactly 1,251 files / 3,256,877,044 bytes in its
scope, matching both finals and all 1,249 chunk sources by path, ID and size;
all 1,251 receipts matched by ID, size and SHA, with no pending receipts. The
observed account-wide delta was 3,256,959,157 bytes. A separate owned
replacement-crash test created a 65,712-byte candidate and 16,401-byte backup
after the endurance before-snapshot, then purged them only after its
after-snapshot. Their exact 82,113-byte sum reconciles the account delta to
3,256,877,044 bytes. Preserve both actors and do not replay. The original raw
test remains failed; no quota snapshot followed the later replacement purge.
GET-only inventory, reconciliation and hashes are under ignored
`dist/vps-cleanup-20261213/`.

P0-02, 2026-12-08. The FUSE-required Linux CI job now also runs
`TestCompletionShutdownDuringUnknownHTTP` under `-race` and requires explicit
PASS for both provider-applied and provider-absent outcomes. The test exercises
normal unmount, durable blocked/quarantine state, cold FUSE read/EROFS, and
GET-only recovery without an upload replay; it uses only the loopback mock.
The Linux/amd64 test package cross-compiled locally. The sealed source archive
for `ca72adf` passed the production private-content scanner: 947 files,
9,052,160 bytes, SHA-256
`9f4879fd0929e7a0d7185c03b4dede38d0f98969592b7a750ff6f42f9e1612cf`.
Hosted kernel-FUSE race execution remains pending.

P1-03, 2026-12-08. Remote token sync now checks caller cancellation after
`Renewer.Renew` and after provider verification. A non-cooperative stage that
returns success after cancellation cannot trigger later verification or
credential persistence. The regression checks both cancellation boundaries,
no extra save, and preservation of the existing token file. Commit `cba50e3`
passed 50 local repetitions, the complete `go test ./internal/auth -count=1`
suite and `go vet ./internal/auth`; Linux CI repeats it five times under
`-race`. The full auth test binary also cross-compiled for Linux/amd64. Its
sealed source archive passed the production
private-content scanner: 947 files, SHA-256
`8c04d1bea399725fd2cac774f69a97b444d619fef2918fc035976e4342dee612`.
Hosted Linux race execution remains pending.

P1-03, 2026-12-08. Remote-token replacement now preserves
`ErrCredentialDurabilityUncertain` even if cancellation arrives after atomic
rename while syncing the containing directory. The regression proves the new
credential is visible and the uncertain durability state is reported both with
and without concurrent cancellation. The focused case passed five local
repetitions and `go vet ./internal/auth` passed; hosted Linux race execution
remains pending.

CI gate commit `704f839` passed the production source archive audit: 947 files,
9,052,160 bytes, SHA-256
`3a456492934ee99560d91a881d810fc65cbe7160ea22152902c9316815821147`.
The focused Linux/amd64 ChunkFUSE test package cross-compiled locally and
`git diff --check` passed. Hosted Linux/FUSE execution is still required.

P0-02/P0-03, 2026-12-08. Linux CI now repeats four offline GC/purge lost-response
recovery cases five times under `-race`, covering owner cleanup, worker snapshot
freezing, GC resume and purge recovery; the SDK CI also repeats owned purge
writer-free recovery five times. The SDK test passed five local repetitions,
and the Linux/amd64 ChunkFUSE test binary compiled locally. The first local
race attempt could not run because this Windows environment has cgo disabled;
hosted Linux race execution remains pending. CI change `3040f3f` is committed.

P0-01, 2026-12-08. Linux ChunkFUSE CI now repeats four ordinary-publication
guards five times under `-race`: whole-list foreign collision before any final
intent, lost producer binding, old producer/owner refusal and namespace format
selection. The Linux/amd64 test binary cross-compiled locally; hosted Linux
execution and live qBittorrent cloud acceptance remain open.

P0-02, 2026-12-08. The focused Linux completion race selection now also repeats
`TestCompletionSingleAndCrossFilePiecesPublishAndSeal` five times. This covers
cross-file piece verification, per-file final SHA/seals, duplicate callback
idempotence and seal recovery after namespace reopen. Linux/amd64 test-binary
cross-compilation passed locally; hosted Linux race execution remains pending.

P0-05, 2026-12-08. Linux network-admission CI now repeats ten cases covering
global permits across mixed operations, streaming permits, aggregate rate,
pre-dispatch cancellation, final/range pacing, bounded FIFO, cancellation
cleanup and paced-turn fairness. The five existing V110 regressions and two
new cancellation/fairness cases passed five local Windows repetitions; hosted
Linux race remains pending.

P1-05, 2026-12-08. Linux CI now creates a sealed `git archive HEAD` and runs
the production package private-content scanner against it. This makes source
archive releaseability a workflow gate rather than a manual-only check. Hosted
execution remains pending.

P1-05, 2026-12-08. The current source archive was correctly rejected because a
packager unit test embedded a JWT-shaped synthetic fixture as contiguous source
text. The fixture now concatenates fragments, preserving the runtime redaction
test while keeping credential scanning strict. The seven package unit checks
passed (two Linux staging skips). The sealed `8aacc3b` source archive passed
the existing private-content audit: 945 files, 9,031,680 bytes, SHA-256
`16aa4261180d5fe80ce5a4c92464bcc67534249632cfde11249eda79d93e30ac`.
After the fixture change, the complete offline Python audit passed 379 tests
in 33.789s with three Linux-only skips. The Linux binary ZIP remains unbuilt
because Docker is unavailable.

P1-03, 2026-12-08. Linux auth CI now repeats five server-authoritative JWT
rotation regressions under `-race`: only 401 triggers renewal, 403/429/5xx do
not start the browser, cooldown is shared, replacement verification does not
refresh recursively, and preemptive renewal failure remains visible. All five
passed five local Windows repetitions; hosted Linux race remains pending.

P0-02/P0-05, 2026-12-08. The Linux ChunkFUSE repeated race selection now also
includes `TestCompletionUnknownFinalRecoveryNeverReposts`, which verifies both
applied and absent unknown final outcomes across restart without a second POST.
Its Linux/amd64 test binary cross-compiles locally; Windows excludes this
Linux-only package at build time, so hosted Linux race execution remains open.

P1-02/P1-05, 2026-12-08. Windows CI now repeats the offline replacement
phase-transition and recovery evidence matrix five times, covering preparation,
strict refusal with incomplete proof, publication of only the unattempted
rename, exact post-publication recovery and foreign/missing evidence. The six
selected tests passed five local Windows repetitions in 9.180s. Provider-side
crash acceptance and hosted Linux race remain open. The expanded eight-case
selection, including both uncertain-rename no-replay guards, passed five local
Windows repetitions. Linux CI now repeats all eight under `-race`; hosted
execution remains pending.
The existing 16-test Windows focused step had one initial `t.TempDir`
`RemoveAll` failure (`directory is not empty`) in its release-failure case;
that case passed 10 isolated repetitions and the exact full step passed five
repetitions on rerun. Preserve the transient and watch hosted Windows results.

P1-05, 2026-12-08. In an isolated temporary Go module cache, all 15 rclone
workflow package targets passed Linux/amd64 `go test -c` (test-bearing packages
compiled their tests); the tagged offline-lab backend test also compiled.
Linux-target `go vet` and `go mod verify` passed. This used `CGO_ENABLED=0` and
proves neither Linux runtime/race tests nor cgo plugin builds; hosted CI remains
open.

P0-04, 2026-12-08. The fresh bounded `a59a5a7` 4 GiB actor completed automatic
publication and independent GET-only final/source review, then timed out after
8h during the full cold FUSE SHA read. Three cold ranges passed; full cold SHA
and the later EROFS check are unproven. At terminal state the durable ledger
was 45935067025/96000000000 reserved bytes and 9481 operations; transfer-budget
attempted bytes were 34598813622 in 6718 attempts. Systemd peak was
1044930560 bytes with zero swap. The unit failed at 2026-12-08 06:30:51 UTC;
its stale test mount was explicitly unmounted after verifying the exact
disposable path, and production read-only PID 2123201 remained mounted.
No GC/delete/purge or replay occurred. Evidence remains on the VPS. The cold
full-SHA harness now has a 90-minute bounded external consumer and progress
logging; exact byte count and SHA remain required. Linux runtime verification
of this fix and the 4 GiB live acceptance remain open.

P0-02/P0-05, 2026-12-08. The offline publication-timeout matrix now reopens
the namespace and queue after a dispatched upload enters `ErrPending` quarantine,
then verifies a further worker poll preserves the exact blocked job and causes
no additional upload, ledger reservation or operation. The test is in the
five-repeat Linux ChunkFUSE race selection; Linux-target test-binary compile,
vet, gofmt and diff checks passed. Runtime remains for hosted Linux CI.

P0-05/P0-02, 2026-12-08. The network-admission completion regression now
closes and reopens the namespace and queue after a definitely pre-dispatch
`ErrNetworkBusy`, asserts that the exact `NotBefore` and attempt count survive,
then advances only the fixture clock/state and proves publication succeeds.
Linux-target ChunkFUSE test-binary compilation, `go vet ./...`, gofmt and
`git diff --check` passed; runtime race acceptance remains for hosted Linux CI.

P1-03/P1-05, 2026-12-08. Linux CI now repeats both auth polling deadline
regressions five times under race: a status check must honor its caller deadline
while another renewal holds the manager, and a late successful poll result is
reported as a retry after the attempt deadline. The tests use local files and
injected verification; no browser, provider API or credentials are required.
Hosted Linux execution remains open.

P1-05, 2026-12-08. The rclone module CI now race-tests and vets every
`cmd/...` package. These command packages already had unit tests but were
previously only formatted or built indirectly; the full module command test
scope is now explicit. Local hosted-runner execution remains unverified.

P1-02/P1-05, 2026-12-08. Linux CI now repeats the offline replacement
subprocess SIGKILL cut after the durable candidate receipt five times under
`-race`. The cut requires exact child SIGKILL, retained preparing state, one
upload/no rename before restart, then exact recovery without replay. Linux
test-binary cross-compilation and vet passed; hosted runtime acceptance remains
open.

P1-02/P1-05, 2026-12-08. Windows focused CI now repeats three replacement
recovery boundaries five times: lost backup/publication rename responses stay
blocked after writer restart, and recovery never dispatches a previously
uncertain rename again. All three passed five local Windows repetitions.
Provider-side crash acceptance and hosted Linux race remain open.

P0-02, 2026-12-08. A completion job record corrupted after the mounted worker
starts is now quarantined in that worker's bounded in-memory review set after
the first invalid read while its hash remains active. It remains on disk;
unrelated jobs continue, and the worker emits one fixed diagnostic instead of
rescanning/logging it every 500 ms. A Linux regression corrupts a later
registered record while an earlier job is held in verification, then requires
the valid job to complete and the corrupt record to remain. Linux-target
test-binary compilation and vet passed; runtime/race acceptance remains with
hosted Linux CI.

P0-02, 2026-12-08. A stable completion verification failure carrying
`ErrCorrupt`, `ErrInvalid`, `ErrPending`, or a missing namespace entry now
durably blocks the job on its first failed pass. This avoids rereading a
confirmed bad torrent piece up to the generic retry ceiling; transport,
resource and source-change errors retain bounded retry. The false-completion
regression now asserts one attempt/no final, and CI repeats it five times.
Linux-target ChunkFUSE build, vet and test-binary compile passed; runtime/race
execution awaits hosted Linux CI.
The associated diagnostics use fixed labels for corruption, missing entries,
source changes and network admission pressure; regressions reject private
URLs/paths and this diagnostic case is repeated in Linux CI.
If the worker cannot durably save a failed-pass, verified-seal, or terminal
complete transition, it now returns a dedicated sentinel and stops instead of
rereading or republishing. Read-only-queue regressions verify that pending
records remain unchanged and no final intent appears; Linux
build/vet/test-binary compilation passed.

P1-05, 2026-12-08. The Linux formatting gate now checks every tracked Go file
with NUL-safe Git path enumeration, including standalone plugins and nested
modules, while ignoring private ignored artifacts under `dist/`. The same
tracked-file check returned no unformatted files locally. Hosted CI remains
unrun.

P0-05, 2026-12-08. Completion workers now persist bounded backoff after a
definite pre-dispatch `ErrNetworkBusy`; an `ErrPending`/unknown upload result
still blocks without replay. The queue saturation and worker-backpressure
Linux regressions passed five repetitions under `PrivateNetwork`, 5% CPU and
256 MiB before a test-only deferred-close cleanup. Final Linux-target
ChunkFUSE build, vet and test-binary compile passed after that cleanup, and
the CI repeat selection includes the new regression. Commit `a67407a`.
Hosted Linux race execution remains open. Windows package-wide ChunkFS tests
are not evidence here because sandbox temp-directory fsync is denied. A fresh
VPS status query was denied by automatic review when routed through Desktop
Commander; local OpenSSH has no available agent/key access in this sandbox, so
the independent 4 GiB actor was not inspected or changed.

P1-03/P1-05, 2026-12-08. Remote credential import no longer strips
`ErrCredentialDurabilityUncertain` into a generic persistence error. A fault
regression proves the caller receives the safe sentinel, not the injected
filesystem detail, and can re-read the visible replacement. Ten focused
Windows repetitions, full auth tests, vet and Linux/amd64 test-binary
cross-compile passed.

P1-03/P1-05, 2026-12-08. A failure syncing the credential directory happens
after atomic rename and can leave the new value visible without confirmed
crash durability. Auth now exposes `ErrCredentialDurabilityUncertain`; an
injected directory-sync failure regression proves the caller can distinguish
this state and re-read the visible replacement. Ten focused Windows
repetitions, full auth tests, vet and Linux/amd64 test-binary cross-compile
passed. Actual Linux filesystem failure injection remains untested.

P1-03/P1-05, 2026-12-08. Credential replacement now syncs the containing
directory after the private temporary file is flushed and atomically renamed,
so Linux reports success only after the new directory entry is durable. The
Windows path retains its existing atomic-rename behavior because Go does not
provide reliable directory-handle sync there. Full Windows auth tests, auth/
CLI vet and Linux/amd64 test-binary cross-compile passed; actual Linux fsync
execution remains for hosted CI.

P0-02/P1-05, 2026-12-08. Added a pre-dispatch cancellation recovery regression
that forces durable pending-marker release to fail. The upload remains
classified as uncertain, never as definitely undispatched; no session POST is
sent and the original pending evidence remains recoverable. Ten focused
Windows repetitions, the full Windows SDK suite (62.449s), SDK/auth vet and
Linux/amd64 SDK test-binary cross-compile passed. The Windows journal CI
selection now repeats this boundary five times; that exact selection passed
locally in 18.983s. This covers local release failure classification, not a
provider-side crash boundary.

P0-04, 2026-12-08. Retry-After parsing now supports delta-seconds and HTTP-date
without multiplying untrusted large integers before capping them at ten
seconds. Past, malformed, zero, future-date, maximum-uint and bounded numeric
cases pass. Five focused repetitions, the full Windows SDK suite (62.667s),
SDK/auth vet and Linux/amd64 SDK test-binary cross-compile passed.

P1-05, 2026-12-08. Windows focused CI now repeats the new upload-preflight
timeout/503 full-list restart and pre-dispatch cancellation boundaries five
times, in addition to the complete SDK regression suite.

P0-04, 2026-12-08. Upload preflight now disables per-page transport and
retryable-status retries. A timeout or 429/5xx on any page returns to the
owner, which restarts from page one under the existing bounded whole-list
policy; the last pass uses a fresh connection and honors bounded Retry-After.
Malformed pagination still receives its existing single fresh whole-list
check. New two-page regressions prove page-two timeout and HTTP 503 restart at
page one and refuse the target without any session POST. The 503 regression
also verifies a one-second `Retry-After` is observed. Focused matrices passed
three repetitions; the full SDK package passed on Windows in 60.976s with
vet. Linux runtime remains unverified locally.

P0-02/P0-04, 2026-12-08. Upload now checks caller cancellation after a
successful absent-target GET and immediately before the non-replayable session
dispatch boundary. If already cancelled there, it releases the durable claim
as definite no-dispatch rather than creating a false uncertain-upload
quarantine. A deterministic test cancels after the GET response and proves
one GET, zero POSTs, preserved context error and no pending marker. Ten focused
repetitions, full Windows SDK tests (61.220s), SDK vet and current Linux/amd64
test-binary cross-compile passed. This does not change classification once
the mutation dispatch boundary is crossed.

P1-03/P1-05, 2026-12-08. A source-wide Windows run exposed one remaining
SDK temp cleanup race in `TestConfirmedOwnedUploadPendingRelease`; its fixture
now uses the bounded repository helper. This only addresses cleanup and does
not alter journal assertions. The same run also confirmed the expected
platform boundary: `chunkmerge`'s directory fsync and symlink tests require
Linux and are not part of the Windows gate.

The next full SDK repetition exposed the same cleanup race in
`TestSandboxRecoveryDetectsReplacementDuringReadback`; that fixture also now
uses the helper. Both focused regressions passed ten repetitions, and the full
SDK package passed on Windows in 61.362s afterward.

P1-05, 2026-12-08. The Windows journal CI selection now repeats the completed
replacement-history archive recovery and consecutive immutable-timeout
regression five times. These cases were already in Linux's full race suite;
this closes the Windows-specific coverage gap for archive recovery and makes
the retry contract explicit in the focused job.

The Windows CI job now also runs the complete SDK and auth package suites
after the repeated boundary tests. Both full packages passed locally on
Windows; GitHub-hosted execution remains pending.

P0-04/P1-05, 2026-12-08. Immutable lookup retry now grants the extra attempt
only when pre-response timeouts are consecutive; any intervening HTTP response
resets the timeout streak while preserving the total transport retry budget.
Regression covers `timeout -> 500 -> timeout` stopping without a fourth GET,
and the existing two-consecutive-timeout recovery remains covered. Full
`pkg/sberdisk` passed in 61.340s; auth tests, vet and diff checks passed too.

P1-03/P1-05, 2026-12-08. Two Windows tests that reproduced intermittent
`t.TempDir` cleanup races now use the repository's bounded `testtemp.Dir`
cleanup helper. Each passed ten focused repetitions. Full `pkg/sberdisk`
and `internal/auth` passed afterward; this addresses Windows temp cleanup,
not the separate Linux race/hosted CI gates.

P1-02, 2026-12-08. The replacement history regression now covers both archive
crash cuts: resuming a partial exact prefix and accepting a fully written exact
archive while the completed active record remains. Ten repetitions, vet and
diff checks passed on Windows; unrelated archive bytes still block.

P1-03/P1-05, 2026-12-08. Added static regression checks tying the native mTLS
auth watcher to its `LoadCredential` inputs, private tmpfs token path, and
mount path/service gate. The checks reject inline credential Environment and
assert service identity, 0700 runtime directory, 0077 umask and hardening.
Full Python CI passed 379 tests / 3 platform skips. These static checks do not
replace systemd reboot, disconnect/reconnect or overlay ACL acceptance.

P1-02, 2026-12-08. After interrupted completed-generation archive recovery,
the full `go test ./pkg/sberdisk -count=1` passed on Windows in 60.438s;
`go vet ./pkg/sberdisk`, `git diff --check`, and clean worktree passed.
The VPS actor remained active and unchanged. Linux CI and live-provider crash
acceptance remain open.

P1-02, 2026-12-08. Completed replacement-journal archiving now resumes after
a crash that left an exact byte-prefix in its generation archive. It appends
only bytes proven against the still-active completed record; conflicting or
non-prefix archives remain blocked. Regression preserves the old bytes and
proves the next generation succeeds. The full replacement/V123 selection,
vet and diff checks passed on Windows; Linux CI remains necessary.

P1-05, 2026-12-08. CI now runs `go mod verify` in each of the root,
ChunkFUSE and rclone modules after their tests. Local verification passed for
root and ChunkFUSE; rclone needed an uncached `bazil.org/fuse` module file and
the network proxy reset the request. Hosted CI must confirm this new step.

P1-05, 2026-12-08. The standalone release ZIP verifier now bounds source-TAR
inspection to 16 MiB per regular member and 64 MiB total, and ZIP inputs to
512 MiB, entries to 256 MiB, and total uncompressed data to 1 GiB. Container
size is checked on the opened descriptor. Regression tests cover each bound
and prove refusal before output/staging. Full Python CI passed 377 tests / 3
platform skips before the final fstat refactor; focused packaging tests and
compile/diff checks passed after it. Linux-only stage-ro cases remain CI.

P1-02, 2026-12-08. Expanded replacement-journal refusal coverage: duplicate
keys, unknown fields, >8 KiB input, and group/world-readable mode all must
retain the original evidence and cause zero provider requests; the existing
Linux symlink case remains. Focused recovery tests passed three Windows
repetitions with vet/diff checks. Linux permission/symlink execution awaits
the Linux CI job. Provider crash acceptance remains separate.

P1-02, 2026-12-08. After strict replacement-journal decoding, the complete
offline replacement/recovery test selection (`go test ./pkg/sberdisk -run
'(Replacement|V123)'`) passed on Windows; `go vet ./pkg/sberdisk` passed.
Provider crash acceptance remains separate.

P1-02/P1-05, 2026-12-08. Replacement journal reads now bind Lstat to the
opened regular file, enforce private mode and an 8 KiB bound, and reject
duplicate or unknown JSON fields before interpreting transaction state.
Duplicate-key/recovery tests passed three Windows repetitions; Windows CI
repeats the gate five times, while Linux CI exercises symlink refusal.

P1-03, 2026-12-08. Added a Linux symlink refusal regression for token files:
FileSource must not follow the link to the credential target. The test is
included in the existing Linux full race job; the local Windows invocation
skipped it by platform. Docker Engine was not reachable locally, so Linux
runtime evidence awaits that CI job.

P1-03/P0-05, 2026-12-08. Token files now use bounded reads (64 KiB maximum,
including growth after open) and bounded atomic writes; oversized or heavily
escaped credentials are rejected before replacing the current file. A 24 KiB
credential remains supported. Five native Windows repetitions, auth vet and
diff checks passed; Windows CI repeats the read/write bound regression.

P1-03/P1-05, 2026-12-07. Added mTLS agent rate-limit acceptance: the first
authenticated JWT fetch succeeds, an immediate repeat receives HTTP 429, and
the endpoint recovers after the one-second window. Five native Windows runs
and auth vet passed; Windows CI repeats the test five times.

P1-03/P1-05, 2026-12-07. Local token-file parsing now rejects duplicate
JSON object keys, including case-folded aliases, while preserving valid
`authorization`/`api_session` files with unrelated legacy fields. Five native
Windows repetitions and auth vet passed; Windows CI repeats the regression.

P1-03, 2026-12-07. The mTLS response decoder now also rejects duplicate
`authorization` keys; it accepts exactly one object field, one bounded JSON
value and no trailing data. Valid, duplicate/trailing/oversized, unknown-field
and untrusted-client-CA cases passed five Windows repetitions; auth vet passed.

P1-03, 2026-12-07. Added a negative mTLS agent test using a client
certificate signed by a different CA; the handshake is rejected. Five native
Windows repetitions and auth vet passed; Windows CI repeats the case. Live
overlay ACL/revocation and attended SSO remain open.

P1-03/P1-05, 2026-12-07. The mTLS credential client now bounds agent responses,
rejects unknown JSON fields and requires exactly one JSON value before
accepting a JWT. Native Windows tests passed three repetitions with valid
credential-only transfer plus trailing-object/text, unknown-field and oversized
response refusals; auth vet passed. Windows CI repeats these cases five times.
Fresh SSO/MFA and real overlay rotation remain open.

P1-02, 2026-12-07. The replacement subprocess exclusion regression now exits
its lock-owning process without running cleanup, proving the OS releases the
sidecar after process termination. The writer remains blocked before provider
I/O while the process lives and succeeds after its exit. Five native Windows
runs, SDK vet and diff checks passed; Linux hosted CI execution remains pending.

P1-05, 2026-12-07. The sealed source ZIP audit now rejects private material
under nested `.ssh` directories and common SSH key filenames, in addition to
PEM/JWT signatures and existing runtime-secret paths. New nested SSH, opaque
key-file and JWT negative fixtures pass in the full 375-test Python suite
(3 platform-specific skips). Hosted CI and licensing/TOS review remain open.

P1-02/P1-05, 2026-12-07. Replacement target exclusion now has a subprocess
regression: a second process holds the exact journal sidecar, the writer is
refused before provider I/O, and replacement proceeds after the owner exits.
The test passed five times in native Windows; `go vet ./pkg/sberdisk` passed.
Windows CI repeats it five times; Linux CI includes it in the root package race
suite. Hosted CI and real-provider conflicting-client behavior remain open.

P1-03/P1-05, 2026-12-07. Windows CI now repeats the exact-host SSO URL,
unique top-level account target and non-interactive confirmation DOM tests
five times; `go vet` also covers `internal/auth` on Windows. The focused native
Windows run and vet passed locally. This adds platform regression coverage;
fresh attended SSO/MFA and hosted GitHub Actions acceptance remain open.

P0-02, 2026-12-07. Windows journal portability review found that an
existing directory at a pending-marker path can make `CreateFile` report
access denied rather than `os.ErrExist`. The upload journal now checks for an
existing path after any create-exclusive error and retains the uncertain
upload quarantine. Windows permission assertions now account for ACL-based
protection instead of POSIX mode bits. Full `go test ./pkg/sberdisk` passed
on Windows; the affected quarantine/privacy tests passed five repetitions and
`go vet ./pkg/sberdisk` passed. Linux VPS/live acceptance is unchanged.

P0-01/P0-02, 2026-12-07 UTC. Current-head VPS checks completed the next
fragmented-stage and upload-preflight review. Seven `pkg/chunkfs` regressions
passed, including 3,072 sparse 16 KiB records with 144 MiB byte headroom,
record-limit compaction, tiny fragments and manifest-preserving failures.
SDK upload-preflight classifier, full-list restart, fresh-connection HTTP/2
escape, retry-boundary and cancellation regressions passed three repetitions.
Both Linux binaries ran in `PrivateNetwork`, without credentials/API or swap;
SHA-256 values were `5da96fe869e13e594c818ddd64e98aa7433a2b157364509bb5d6718b35445aaa`
and `e586cb4b5fc5d0b325b8f295d6154957eb5b07a2669607bb6b0195f4ec9fd5bf`.
The provider cause of the earlier real upload-preflight failure remains
unknown; no production API retry behavior was expanded by these checks.

P0-01, 2026-12-07 UTC. Added a qBittorrent completion wrapper for the already
registered v1 torrent queue: it accepts exactly one 40-hex infohash from
qBittorrent's `%I` expansion and invokes only local `enqueue-completion`.
Focused Linux hook tests compile for linux/amd64; the shell wrapper smoke test
passed under Git Bash with spaces in both executable and queue paths (exact argv,
invalid/v2-only hashes rejected, no injection). CI now repeats the hook boundary
tests five times with `-race`.
Linux runtime tests and real qBittorrent 4.6.3 through FUSE remain open.
Docker Engine and WSL were
unavailable in this session, and VPS SSH currently has no usable key. The
runbook records POSIX disk I/O (`disk_io_type=2`), hook configuration and the
separate end-to-end acceptance gate.

P0-01/P0-02, 2026-12-07 UTC. Bounded the stock completion test's FUSE teardown
to a shared 20-second unmount/termination deadline. A full offline VPS
ChunkFUSE suite then passed: 314 PASS, 111 explicit opt-in SKIP, 0 FAIL in
18m18s, under PrivateNetwork/1 CPU/2 GiB/no swap and without credentials or
SberDisk API. The suite exposed a flaky test that removed the first globbed
upload receipt rather than a receipt bound to its GC plan; the fixture now
removes the exact planned source receipt and passed 10 consecutive VPS runs.
Sampled memory peak was 382,922,752 bytes, OOM counters were zero, and
production RO PID 2123201 remained unchanged. Linux ChunkFUSE `go vet .`
passed. Binary SHA-256 `0042edf10a735f6aae346986ed4d3f61427c37ae8aac59a64f56be8143664b23`;
log SHA-256 `26a8c2c46d614338d70cd6947b3f95af19ca307c94071f7735f6d9ecdecfc219`.
See `docs/VPS_KERNEL_PREFLIGHT.md`; full log stays private in ignored `dist`.

P0-02, 2026-12-06 UTC. Coordinated the immutable metadata reset retry with
upload preflight's complete-listing retry. Upload preflight now suppresses
the per-GET retry and keeps its bounded whole-list restart; immutable readers
retain one safe GET retry. This fixes two observed suite failures that could
otherwise exceed preflight's request budget. Four focused local regressions,
`go vet ./pkg/sberdisk`, and the complete Linux `pkg/sberdisk` test suite on
the VPS passed. The VPS run used `PrivateNetwork`, 1 CPU/512 MiB, no credentials
or SberDisk API and exited 0 in 61.5s. Binary SHA-256
`45ee5485302aadd40575ed44368b65a903dda8f0e9cca8612651c675a7e81464`.
See `docs/VPS_KERNEL_PREFLIGHT.md`; initial failed suite evidence is retained
under `dist/vps-sberdisk-linux-package-20261206/`.

P0-02/P0-01, 2026-12-07 UTC. Commit `bbbadfd` serializes upload-journal
inspection with marker updates and adds bounded Windows sharing-violation
rename retries without deleting the old marker. Focused Windows checks/vet
passed. Full Linux `pkg/sberdisk` and `pkg/chunkfs` suites passed on the VPS
under `PrivateNetwork`, 1 CPU/2 GiB and no swap. Full ChunkFUSE reported
313 PASS/111 explicit opt-in SKIP and one stale 12-hour expectation for the
4 GiB publication-ceiling case; that test now expects 16 hours. The focused
fixed test passed on VPS; a full rerun stalled in
`TestCompletionStockTransmissionSDKKernelFUSE` after both test finals were
published; the same test passed in the preceding suite and in a separate
9.45-second focused VPS run. A Go dump and logs are preserved for diagnosis.
No provider API or credentials were available, and
production RO PID 2123201 stayed active. See `docs/VPS_KERNEL_PREFLIGHT.md`.

P0-04, 2026-12-06 UTC. Fresh candidate-build read-only cold FUSE run on the
same 3 GiB final passed after `Client.Find` gained the bounded immutable GET
connection-reset retry. It read 3,221,225,435 bytes with the original full
SHA-256, enforced EROFS, unmounted, and made zero provider mutations. Ledger
advanced without reset from 91,152,292,562/96,000,000,000 bytes and 40,620
ops to 94,390,295,213 bytes and 49,851 ops. Peak was 67,768,320 bytes; OOM
counters were zero; production RO PID 2123201 remained unchanged. This proves
the full large cold-read path on the fixed candidate, but no real reset was
observed in this pass. Earlier launcher/preflight failures and the original
read failure are preserved, not replayed. See
`docs/VPS_KERNEL_PREFLIGHT.md`; private evidence is in ignored
`dist/fresh3gib-find-reset-live-r6-20261206/`.

P0-01, 2026-12-06 UTC. Fresh VPS ordinary-layout stock test passed the full
mounted owner-policy final→GC→purge path. Two jobs produced three ordinary
final files, then automatically soft-deleted and purged exactly four source
chunks (262144 bytes). Independent SDK listing, nil-writer final reads and
cold read-only FUSE matched final bytes; all source IDs were absent and writes
returned EROFS. Ledger 3273880/20M bytes, 150 ops, no reset. 1 CPU/2 GiB unit
peaked at 19.5 MiB with zero OOM events; production RO PID 2123201 unchanged.
Deployed normal rclone then copied all three files after purge and matched
their seed SHA/size; its separate 372145-byte/21-operation reservation leaves
the same ledger at 3646025/20M and 171 ops. rclone emitted a non-fatal overview
diagnostic despite exit 0. No cloud writes or additional cleanup occurred.
This closes the small fixture's automatic cleanup gate, not broader v1
acceptance. See docs/VPS_KERNEL_PREFLIGHT.md and ignored
dist/vps-auto-cleanup-4ffa7501abb24628/.

P0-01, 2026-12-06 UTC. Continued the fresh v146 ordinary staging-progress
scope with exact GET-reviewed GC and purge: 7+2 sources soft-deleted, then
exactly 9 source chunks (589824 bytes) purged. The first stale second-job GC
plan was rejected before transaction/effects after queue binding changed;
its replacement GET plan proved the same IDs/path digests/SHA and finals.
Quota available increased exactly 589824 bytes. Cold final-only FUSE read
matched all three full SHA values and returned EROFS. Normal RO rclone 1.75.2
copied the same three files (507249 bytes) and matched all SHA values, though
it emitted an overview diagnostic with exit 0. Ledger 11213176/20M bytes,
441 operations; no reset. Production RO PID 2123201 unchanged. This validates
manual exact GC/purge and post-purge reads for this scope; mounted owner-policy
cleanup, fault acceptance and endurance remain open. See
docs/VPS_KERNEL_PREFLIGHT.md and ignored dist/vps-ordinary-stagefair-0430c95c78cd4b14/gc-purge-review.json.

P0-01, 2026-12-06 UTC. Fresh real-API ordinary staging fairness test passed on
the VPS: second file write/fsync/read completed while the first file still had
24 staged records; both stock Transmission jobs published three ordinary
finals (507249 bytes) and cold nil-writer checks verified final/source bytes
and EROFS. All nine sources remain. No cleanup or purge POSTs. Ledger
4388292/20M bytes, 78 operations, no reset. Unit peak 23.4 MiB, 1 CPU/2 GiB
limit, production RO PID 2123201 unchanged. This advances P0-01 testing only;
broader P0 acceptance remains open. See docs/VPS_KERNEL_PREFLIGHT.md.

P0-01/P0-02, 2026-12-06 UTC. Commit `b350c64` marks Linux-lock-dependent
fragmented-staging tests to skip on unsupported Windows builds. From that
commit, full `pkg/chunkfs` and `pkg/sberdisk` tests and three ordinary-layout
stock Transmission/kernel/FUSE loopback cases passed on the native VPS under
1 CPU/2 GiB systemd limits, with external network and credentials hidden.
Delayed visibility and signed-GET reset cases did not replay mutations.
Production RO PID 2123201 remained active with zero restarts. These were
non-race offline tests; real API and endurance gates remain open. See
`docs/VPS_KERNEL_PREFLIGHT.md`.

P0-03, 2026-12-06 UTC. VPS shared purge: v22 completed 64 exact targets;
independent audit verified 128 receipt files. v23 covered the final 10 and
owner log plus durable queue record Phase=complete: 1235 confirmed, one
retained, no unattempted targets. The v23 wrapper's postcondition rejected
valid terminal phase complete (false negative); actor remains consumed and
was not rerun. Independent receipt audit verified all 20 exact receipts.
Observed quota availability increased 2589978624 bytes. Ledger
37535022792/39000000000 bytes/18005 ops. Post-purge cold FUSE and normal
rclone independently read both final files; full SHA and size matched, and
FUSE rejected writes with EROFS. Production RO PID 2123201 unchanged. This
closes readback for that scope; broader P0-01/03/04/05 acceptance remains open.
See docs/VPS_PURGE_RECOVERY_V21.md.

P0-02, 2026-12-06 UTC. Upload-preflight diagnostics now retain only a fixed
transport family (`network`, `syscall`, `http2`, `tls`, `http`, or `other`)
when the specific error kind is unknown or its layer adds information. No
raw error text, host, path, URL, or credentials are logged. This does not
change the bounded GET retry policy or mutation quarantine. SDK and ChunkFUSE
focused race tests passed offline; the Linux test binaries also passed on the
VPS under `PrivateNetwork`, without credentials or API access. The failed
1-GiB actor is unchanged and must not be replayed. See
`docs/VPS_KERNEL_PREFLIGHT.md`.

P0-03, 2026-12-06 UTC. VPS bounded resume v21 passed on the exact next
64 reviewed IDs (134217728 bytes). Independent local audit matched all 128 SDK
attempt/absence receipts to intent digest, provider ID, size and phase.
Combined state: 1161 confirmed, 1 retained, 74 untouched. Pass delta
637534196 bytes/236 ops; cumulative ledger 35622420204/39000000000 bytes,
17555 ops. Guard normal, mount absent, production RO PID 2123201 unchanged.
Next: review/resume next 64, finish exact remaining owned targets, then cold
final and rclone readbacks. See docs/VPS_PURGE_RECOVERY_V21.md.

P0-03, 2026-12-06 UTC. VPS shared purge recovery v21: v20 guard stopped
before any selected purge receipt; preserve that actor and never replay it.
The local-only ledger cap increase 36 -> 39 GB preserved 34347351812 reserved
bytes and 17211 ops. Fresh GET-only recovery passed: 1097 confirmed, 1
retained, 138 untouched; +637534196 bytes/+108 ops, ledger
34984886008/39000000000 bytes/17319 ops. Zero purge mutations, SDK journal
unchanged. Production RO PID 2123201 unchanged. Next: separately reviewed
resume of the exact next 64 targets, then remaining cleanup and independent
cold final/rclone readback. See docs/VPS_PURGE_RECOVERY_V21.md.

# Backlog v1.0 — Torrent Storage и общая интеграция

P0-03, 2026-12-06 UTC. VPS pass v19 прошёл после независимой сверки от v18:
ровно следующие 64 ID (134217728 байт) удалены и подтверждены 128 SDK
receipt-файлами. Combined transaction: 1097 confirmed, 1 retained,
138 untouched. Ledger 33911144179/36000000000 байт и 17130 ops без сброса;
delta pass 637534196 байт/236 ops. Локальный аудит подтвердил, что targets
были ровно первыми 64 отсутствующими ID из tx v18, а обе квитанции каждого
ID содержат совпадающие digest/ID/size. Owner exit 0; production RO PID
2123201 без рестартов. Архив — ignored
`dist/current-purge-resume-v19-*`; повторять нельзя. Далее остаётся 138
источников, затем cold read, normal reader и production acceptance.

P0-03, 2026-12-06 UTC. Следующий independently-reviewed VPS pass завершился
успешно: точные следующие 64 чанка (134217728 байт) подтверждены purge и
128 SDK receipt-файлами. Combined transaction: 1033 confirmed, один
retained, 202 untouched. Ledger 33273609983/36000000000 байт и 16894 ops,
без reset; delta pass 637534196 байт/236 ops. Независимая локальная проверка
пересчитала следующие 64 targets от tx v17, их ID/path-digest/SHA и обе
квитанции на каждый ID. VPS owner exit 0, mount отсутствует, production RO
PID 2123201 без рестартов. Архив и scope в ignored `dist/current-purge-resume-v18-*`;
v18 consumed, не повторять. Открыто 202 source object, затем cold read,
обычный reader и production acceptance.

P0-03, 2026-12-06 UTC. После сохранения bounded recovery поведения для
ошибки чтения immutable final новый GET-only recovery на VPS перевёл
combined purge из `blocked` в `recovered`, сохранив 905 confirmed, один
retained и 330 untouched. Ledger вырос на 637534196 байт/108 ops. Следующий
точно проверенный pass завершился: 64/64 чанка (134217728 байт) получили
purge confirmation и 128 exact SDK receipt-файлов; retained ID не тронут.
Состояние этого исторического cleanup scope: 969 удалений подтверждены, один неопределённый объект оставлен без повтора, 266 объектов не затронуты. Накопительный бюджет не сбрасывался; подробные receipts остаются локально в ignored `dist/`.
Накопительный бюджет без сброса; этот pass использовал часть заранее зарезервированного объёма.
637534196 байт/236 ops. VPS 1 CPU/1 GiB, пик около 33 MB, swap/OOM 0,
test mount отсутствует, production RO mount без рестартов. Подробные runtime планы и receipts находятся локально в ignored `dist/`; consumed v17 нельзя повторять.
приватные планы и receipt evidence находятся в ignored `dist/`; consumed
v17 нельзя повторять. Следующий pass должен заново закрепить текущие SHA
transaction/ledger и следующие 64 ID. Полная очистка, cold read, rclone и
production acceptance остаются открытыми.

P0-02, 2026-12-05 UTC. Upload preflight допускает ограниченный повтор
полного `/files` GET после дополнительно классифицированных отказа соединения
и сетевой недоступности. Connection-refused/network-unreachable пройдены в
end-to-end race и на VPS при `PrivateNetwork`; HTTP/cancel/unknown controls
остались без повтора. Новый live-кандидат на VPS синтетически ввёл один
`ECONNREFUSED`, после чего повторный многостраничный listing и owner upload
прошли на реальном API. Было ровно 4 разрешённых POST и 4096 байт; отдельный
GET-only аудит подтвердил provider ID, полный SHA, receipt и 0 mutations.
Основной тест остановился после upload из-за слишком строгой проверки
`preflight_GETs == 2` (реально listing занял 3 GET); повторять writer нельзя.
Проверка исправлена на нижнюю границу, Linux SDK race/vet прошли, а объект
проверен отдельным GET-only клиентом. См. [live evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#real-provider-retry-after-injected-connection-refusal).

P0-03 и P0-04, 2026-12-05 UTC. VPS-тест 3 ГиБ остановил purge
перед записью следующего намерения. Две квитанции каждого из 632
подтверждённых удалений совпали. GET-only восстановление сверило
весь финал и сохранило журнал. Отдельный запуск продолжает по 293
оставшимся ID. Холодное чтение и rclone ждут точной сверки квоты.
Независимая сверка beta подтвердила 610 источников второго файла из
прогона 608 МиБ. [Отчёт 3 ГиБ](docs/ORDINARY_LARGE_FILE_TIER.md#native-purge-stopped-at-the-effects-window-boundary) ·
[Отчёт 608 МиБ](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#separate-get-only-review-of-the-beta-sources).

P0-03, 2026-12-05 UTC. Отдельный GET-only осмотр незакрытого intent в
combined purge подтвердил, что точный ID 1524174472 (2 МиБ) всё ещё в
корзине. В SDK-журнале нет purge-attempt receipt; новый локальный recovery
переход `intent` → `retained` фиксирует этот точный ID только после
повторного GET, который подтверждает его неизменное состояние в Trash.
Retained ID пропускается навсегда в этой транзакции; другие ранее
reviewed ID могут продолжиться, но POST по нему не повторяется. Linux
race покрывает state transition и реальный SIGKILL fixture. VPS successor
с новым recovery-кодом ещё не запускался; исходная транзакция остаётся
blocked, другие 650 ID не затронуты. См. [отчёт](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#get-only-inspection-of-the-unresolved-combined-purge-intent).
[Отчёт shared staging](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#get-only-inspection-of-the-unresolved-combined-purge-intent).

P0-03, 2026-12-04 UTC. Отдельный GET-аудит 3 ГиБ подтвердил полный
SHA-256 финала, 911 исходных ID в корзине и 14 ещё активных чанков.
Журнал накопленного трафика поднят с 80 до 90 ГБ с сохранением
54 419 898 072 потраченных байт и 14 101 операции. Отдельное
GET-восстановление повторно сверило полный финал и перевело журнал
в `recovered`, сохранив 911 подтверждений. Новый VPS-запуск подтвердил
оставшиеся 14 soft-delete и завершился. Отдельный purge 925 исходных
ID запущен после независимого терминального аудита и офлайн-допуска.
[Аудит и расчёт бюджета](docs/ORDINARY_LARGE_FILE_TIER.md#mounted-cleanup-stopped-before-the-next-source-intent).

P0-03/P0-04, 2026-12-04 UTC. Прогон 3 ГиБ из `c08d3d1` прошёл
публикацию, полный холодный SHA-256, EROFS и сверку квоты на VPS с одним
vCPU и лимитом 2 ГиБ. Терминальный журнал содержит 33 500 004 204 байта
и 8790 операций. Для отдельной очистки сверены ровно 925 исходных
чанков и сохранённый финал. Нижняя оценка совокупного трафика после
очистки и повторного чтения составляет 67 029 270 085 байт.
[Терминальный аудит и бюджет](docs/ORDINARY_LARGE_FILE_TIER.md#native-3-gib-publication-and-cold-read-passed).

P0-04, 2026-12-04 UTC. Непрерывный прогон 1 ГиБ на VPS прошёл полный
цикл stock Transmission, публикацию, GC и purge 554 чанков и холодное
чтение. Прирост занятой квоты равен размеру финала. Штатный rclone отдельно
подтвердил полный SHA-256 и исходный ID объекта. Прогон прошёл с одним vCPU
и лимитом 2 ГиБ без событий OOM.
[Терминальный аудит](docs/ORDINARY_LARGE_FILE_TIER.md#uninterrupted-native-1-gib-lifecycle-passed).

P1-05/P2-02, 2026-12-03 UTC. Добавлены штатный `sberdav-mount.service`,
read-only конфигурация и запуск из проверенной пары rclone/плагин.
На VPS прошли запуск по `.path`, видимый хосту FUSE, EROFS и откат
на локальном контрольном файле. Перезагрузка VPS остаётся отдельной проверкой.
[Установка и отчёт](docs/OFFLINE_RC_BUILD.md#install-the-native-read-only-service).

P1-05, 2026-12-03 UTC. Внутренний Linux ZIP из `5014308` совпал с шестью
бинарниками повторной сборки. Форматирование, race и vet прошли, включая
617 проверок ChunkFUSE. Распаковка и загрузка плагинов приняты в Docker,
read-only пара прошла отдельную проверку на VPS. SHA-256 ChunkFUSE в архиве
совпадает с бинарником живого прогона 1 ГиБ.
[Сборка и отчёты](docs/OFFLINE_RC_BUILD.md#linux-candidate-from-5014308).

P1-05, 2026-12-03. Внутренний Windows ZIP из `72be2f8` прошёл повторную
сборку и нативные тесты, 248 проверок и шесть пропусков. Исправлена очистка
тестовых журналов SDK. Windows проверен для чтения rclone, импорта JWT
и проверки файлов торрента. Дисковый staging проверяется на Linux.
[Сборка и отчёты](docs/OFFLINE_RC_BUILD.md#windows-fixture-cleanup-at-the-owned-directory-boundary).

P0-04, 2026-12-03. Новый прогон 1 ГиБ с реальным API запущен на VPS после
точной сверки квоты. Stock Transmission начал запись через FUSE. Отдельный
наблюдатель ждёт завершения того же invocation для проверки финального SHA-256,
GC, purge и холодного чтения. Рабочий read-only сервис работает без перезапуска.
Сверены первые 27 квитанций SDK, после того как объём staging достиг 191889409
байт до первой загрузки чанка.
[Запуск и границы сценария](docs/ORDINARY_LARGE_FILE_TIER.md#fresh-1-gib-run-with-multipart-timing-diagnostics).

P0-04, 2026-12-03. VPS-проверка допустила передачу квоты от завершившегося
теста 1 ГиБ с неизвестным результатом загрузки блока 140. Учтены 272
сохранённых чанка и резерв 1077936091 байт с учётом этого блока. Для нового
каталога требуется отдельное GET-подтверждение баланса и отсутствия пути.
[Проверка допуска](docs/ORDINARY_LARGE_FILE_TIER.md#admit-the-successor-after-a-failed-immutable-block-upload).

P0-04, 2026-12-03. У ошибок multipart теперь есть длительность запроса,
остаток лимита на старте и время с последнего чтения данных. Эти поля
помогут установить, сколько времени запрос был без продвижения перед
таймаутом. Таймаут и карантин исходного ключа сохранены.
[Диагностика multipart](docs/ORDINARY_LARGE_FILE_TIER.md#timing-the-immutable-multipart-deadline).

P0-04, 2026-12-03. Штатный CLI применил ротацию блока 140 к офлайн-копии
на VPS. Изменился один манифест. Старый ключ и SHA-256 маркера сохранены
в истории, номер следующего поколения увеличен. Сверка
подтвердила 6137 staged-записей, исходную очередь и журнал SDK, ledger
12272533469/64 ГБ в 4751 операции и 6461 запись исходного теста.
[Офлайн-проверка](docs/ORDINARY_LARGE_FILE_TIER.md#offline-generation-rotation-for-the-retained-1-gib-state).

P0-04, 2026-12-03. Две выборки СберДиска подтвердили ID и размер каждого
из 272 сохранённых чанков. Незавершённый ключ блока 140 отсутствовал.
Из проверенного предыдущего блока и 33 записей staging восстановлены все
4 МиБ с исходным SHA-256. Сверка подтвердила 6461 запись исходного теста.
В отдельном ledger 12272533469/64 ГБ и 4751 операция. Исходный POST
остаётся с неизвестным результатом.
[Отчёт GET-проверки](docs/ORDINARY_LARGE_FILE_TIER.md#read-only-provider-evidence-for-block-140).

P0-04, 2026-12-03. VPS-прогон 1 ГиБ остановился на 59,6% по
таймауту передачи multipart в новом HTTP/2-соединении. Терминальная
сверка подтвердила 6461 запись, 272 исходные квитанции и исходный
неподтверждённый блок. Публикация и очистка не начались.
[Терминальный отчёт](docs/ORDINARY_LARGE_FILE_TIER.md#terminal-multipart-deadline-at-596-percent).

P0-04, 2026-12-03. Последний разрешённый GET-проход перед загрузкой
теперь использует свежее соединение после двух временных ошибок.
HTTP/2-фикстура подтвердила восстановление запроса, сохранение активного
потока и карантин исходной попытки POST. Linux race и локальный тест
на VPS прошли. [Проверка SDK](docs/LARGE_AUTOMATIC_LIFECYCLE.md#fresh-connection-for-the-final-upload-preflight).

P0-04, 2026-12-03. Отдельный локальный наблюдатель запущен на VPS для
точного invocation теста 1 ГиБ. После выхода он сохранит терминальные
доказательства и при успешном результате сверит финал, квоту, GC/purge и
холодное чтение. В первой проверке Transmission достиг 54,9%.
[Сценарий и наблюдатель](docs/ORDINARY_LARGE_FILE_TIER.md#account-for-the-failed-3-gib-writer-before-the-successor).

P1-05, 2026-12-03. Полная Linux-регрессия `3157722` прошла с проверками
gofmt, race и vet. Все 617 проверок ChunkFUSE прошли, а независимая
сверка подтвердила совпадение шести повторно собранных бинарников с ZIP.
[Отчёт и проверка архива](docs/OFFLINE_RC_BUILD.md#2026-12-03-linux-and-windows-candidates-from-3157722).

P1-05, 2026-12-03. Сбой очистки Windows воспроизведён на файле,
созданном стандартной библиотекой Go. Затронутые тестовые фикстуры
auth и SDK теперь повторяют очистку при `ERROR_DIR_NOT_EMPTY`.
Повторные Windows-тесты и Linux race/vet прошли.
[Проверка очистки](docs/OFFLINE_RC_BUILD.md#windows-fixture-cleanup-after-atomic-replacement).

P1-05, 2026-12-03. Из `3157722` воспроизводятся внутренние ZIP для
Linux и Windows. Проверены распаковка и запуск, а на целевом VPS прошла
отдельная проверка точной пары rclone и read-only плагина.
[Сборки и проверка VPS](docs/OFFLINE_RC_BUILD.md#2026-12-03-linux-and-windows-candidates-from-3157722).

P0-04, 2026-12-03. VPS-аудит сопоставил ID и размеры всех 246 чанков,
оставшихся после сбоя 3 ГиБ. Два замера квоты подтвердили расход ровно
1031798784 байт. Шлюз допуска принимает отдельный запечатанный отчёт о
сбое. Новый GET подтвердил тот же баланс и свободный каталог. Отдельный
сценарий 1 ГиБ запущен с лимитом 1 CPU и 2 ГиБ. Его итоговая проверка открыта.
[Сверка квоты](docs/ORDINARY_LARGE_FILE_TIER.md#account-for-the-failed-3-gib-writer-before-the-successor).

P0-04, 2026-12-03. Штатная команда восстановила квитанцию SDK одного
подтверждённого блока 4 МиБ в отдельной копии на VPS. Совпали ID объекта,
размер и полный SHA-256. Сохранились 245 исходных квитанций и весь журнал
остановленного сценария 3 ГиБ. Остались открыты сквозной прогон 3 ГиБ и
передача окна квоты следующему независимому тесту.
[Проверка квитанции](docs/ORDINARY_LARGE_FILE_TIER.md#recover-the-acknowledged-block-receipt).

P0-04, 2026-12-03. Реальный VPS-тест 3 ГиБ завершился на ожидании
видимости одного подтверждённого multipart блока. Отдельный GET
подтвердил его полный SHA-256, 245 исходных ID и размеры, а также
точный прирост занятой квоты за 246 чанков. Итоговый файл отсутствует.
Сохранены два незакрытых намерения и исходный результат FAIL.
[Терминальный отчёт](docs/ORDINARY_LARGE_FILE_TIER.md#terminal-3-gib-visibility-failure-and-exact-block-readback).

P0-04, 2026-12-03. Реальный сценарий 3 ГиБ требует точного
баланса квоты из предварительной проверки. Он сохраняет обе
квоты и сверяет прирост с финалом и сохранёнными чанками.
Офлайн проверены отказы при отсутствующем или неверном допуске,
проверки квоты под race и штатный stock/kernel прогон 112 МиБ.
[Сценарий 3 ГиБ](docs/ORDINARY_LARGE_FILE_TIER.md#reproducible-3-gib-stock-scenario).

P0-04, 2026-12-03. Независимый read-only rclone прочитал весь
готовый файл 1 ГиБ с совпавшими ID и SHA-256. Исходный полный
сценарий остановился на очистке корзины после 492 удалений.
Отдельный GET нашёл чанк с неизвестным исходом в корзине.
[Контроль rclone](docs/LARGE_AUTOMATIC_LIFECYCLE.md#full-rclone-read-of-the-retained-1-gib-publication).

P0-02, 2026-12-03. Перед публикацией тест сохраняет точную копию
манифеста рядом с доказательством чтения исходных чанков. После
очистки аудитор сравнивает исходные ссылки и SHA-256 с планами
GC/purge. Полный цикл и ошибка чтения при удержанном callback
прошли под kernel FUSE и race. Действующий VPS-прогон использует
исходный зафиксированный артефакт.
[Сверка манифеста](docs/NATIVE_ONE_OWNER_TERMINAL_AUDIT.md#original-manifest-proof-after-cleanup).

P0-04, 2026-12-03. Полное холодное чтение 1 ГиБ из копии
состояния после сбоя прошло за 537,458 с с совпадающим SHA-256
и EROFS. Отдельный аудит подтвердил 241 GET по ledger копии
и сохранность исходного состояния. После этого свежий сквозной
тест 1 ГиБ прошёл GET-допуск и запустился на VPS.
[Холодная проверка](docs/LARGE_AUTOMATIC_LIFECYCLE.md#full-native-read-only-recovery-of-the-staged-1-gib-source)
и [новый прогон](docs/LARGE_AUTOMATIC_LIFECYCLE.md#start-the-fresh-native-1-gib-lifecycle).

P0-04/P0-05/P1-04, 2026-12-03. Два Transmission опубликовали
608 МиБ на реальном VPS с одним CPU и лимитом 2 ГиБ. Отдельная
сверка подтвердила 1236 исходных чанков и оба финала. Холодное
чтение обоих файлов прошло с полным SHA-256 и EROFS. Квота
сошлась до байта, пик RAM 175329280 байт, событий OOM нет.
[Терминальный аудит](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance).

P0-04 next 1 GiB successor, 2026-12-03. The corrected owner and
early-source-proof fixture are staged on the VPS. The preflight
refused while the preceding 608 MiB writer was active. Local
sealing controls and the 324-test Python suite passed.
[Prepared successor](docs/LARGE_AUTOMATIC_LIFECYCLE.md#retain-the-source-proof-before-the-prepublication-kernel-read).

P1-05 Linux candidate, 2026-12-03. The full `0fe299e` race and
vet checks passed. The internal Linux archive reproduced its SHA-256
and loaded its matching rclone plugins after extraction. Its FUSE
owner matches the staged 1 GiB read-only verifier.
[Build and archive](docs/OFFLINE_RC_BUILD.md#2026-12-03-internal-candidate-from-0fe299e).

P0-02 prepublication evidence, 2026-12-03. The fixture retains
the source ID, size and digest proof before full kernel readback.
A forced kernel EIO preserved the proof, manifest and held callback.
The healthy automatic lifecycle and both focused race cases were checked.
[Kernel fault and lifecycle](docs/LARGE_AUTOMATIC_LIFECYCLE.md#retain-the-source-proof-before-the-prepublication-kernel-read).

P0-04 independent cold source read, 2026-12-03. The corrected
owner and exact 1 GiB state clone passed the offline VPS mount-namespace
probe. The cold reader inherits the original spend and has a cap of
520 new GETs. Its launcher waits for the active two-client writer.
[Prepared cold read](docs/LARGE_AUTOMATIC_LIFECYCLE.md#stage-the-independent-cold-source-read-on-the-vps).

P0-04/P0-05 native two-client run, 2026-12-03. The source-only
quota verifier checked the original 1 GiB failure and retained the
older unresolved reserve. Fresh GET admission passed. The 608 MiB
VPS actor started with one CPU, 2 GiB and two advancing clients.
[Admission and runtime](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#launch-after-a-predecessor-stopped-before-publication).

P0-02 ordinary FUSE source reads, 2026-12-03. The cold kernel
regression reproduced the signed body-timeout EIO on the old
code. The fixed path verifies the exact block after one metered
GET retry. Full ChunkFS race, focused FUSE race and vet passed.
[Failure and regression](docs/LARGE_AUTOMATIC_LIFECYCLE.md#retry-a-signed-body-timeout-in-ordinary-fuse-reads).

P1-01 active-write dual crash, 2026-12-03. Both Linux race
repetitions matched the original source receipt, recovered
staged bytes through GET-only FUSE, resumed stock Transmission
and verified the complete automatic final through SDK and cold FUSE.
[Crash and recovery evidence](docs/TORRENT_COMPLETION_CRASH_ACCEPTANCE.md#2026-12-03--transmission-and-fuse-owner-sigkill-during-an-active-write).

P0-04 native 1 GiB, 2026-12-03. The `a3e3bb2` VPS actor
reached the held Transmission callback and failed the full
kernel read on a signed response-body deadline. The terminal
collector matched 553 source receipts and all 6049 stage records.
A separate GET-only observer matched all 553 IDs and sizes and
the exact retained quota. The separate 608 MiB successor started
after verifying this admission. Independent 1 GiB cold read remains open.
[Terminal audit](docs/LARGE_AUTOMATIC_LIFECYCLE.md#terminal-signed-body-deadline-before-publication).

P0-04/P0-05 quota handoff, 2026-12-02. The next 608 MiB
bundle is staged on the VPS. It binds the predecessor's audited
balance, the fresh preflight and its metadata reservation. The
88 MiB two-client kernel test passed both full cold reads and
EROFS. The VPS launcher refused while the 1 GiB writer was active.
[Controls and staged bundle](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#prepare-the-next-native-608-mib-bundle).

P1-02 early replacement recovery, 2026-12-02. Resume can use the
exact transaction-owned candidate receipt or the verified v2 state
before the first rename. Eight actual Linux SIGKILL repetitions
recovered the same candidate and backup through loopback.
[Replacement evidence](docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md#resume-before-the-first-rename).

P1-02 provider candidate receipt cut, 2026-12-02. The next
real-provider SIGKILL fixture is staged on the VPS. It carries
the original budget and admits the two exact renames in order
after a separate read-only proof. Native loopback controls passed.
[Prepared test](docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md#prepare-the-real-provider-candidate-receipt-cut).

P1-05 offline candidate, 2026-12-02. The full `30da7f1` race
and vet checks passed. The internal Linux archive reproduced
its SHA-256 and loaded the packed rclone plugins after extraction.
[Build and archive](docs/OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-30da7f1).

P1-03/P1-05 Windows CLI, 2026-12-03. The Windows read-only
rclone builds with pinned Go and `-mod=readonly`. Native
auth, SDK and rclone controls passed. Malformed JWT input
preserves the original credential on both Linux and Windows.
[Native checks](docs/OFFLINE_RC_BUILD.md#2026-12-03-native-windows-checks-with-pinned-go).

P0-02 metadata reset, 2026-12-02. The immutable block presence
lookup retries one verified TLS connection reset. The fixed path
committed the identical block and preserved the intent on two
resets with one upload. Upload preflight retained its existing
request count after the reset retry was scoped to immutable reads.
[Failure and regression](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#terminal-result-of-the-extended-visibility-608-mib-run).

P0-02 parent lookup failure, 2026-12-02. A verified pre-create
GET failure now clears a file intent through the existing
undispatched path. An uncertain directory POST retains the
intent. Block sync and ordinary publication passed SDK and
ChunkFS race, rclone race and the native VPS control.
[Evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md#parent-lookup-failure-before-create).

P1-05 read-only upgrade rehearsal, 2026-12-02. The private
VPS mount verified the same file ID, all 70001 bytes and EROFS
before upgrading, on the candidate and after rollback.
[Native proof](docs/OFFLINE_RC_BUILD.md#native-read-only-upgrade-and-rollback-rehearsal).

P0-02/P0-04 streaming allocations, 2026-12-02. Reused multipart
packets and a single bounded source GET buffer reduce allocation
traffic. Exact-body, failure, full ChunkFS race/vet and the
stock/kernel lifecycle passed. [Benchmarks and checks](docs/LARGE_AUTOMATIC_LIFECYCLE.md#reuse-upload-buffers-and-reserve-the-listed-source-block-size).

P0-05/P1-04 concurrent acceptance, 2026-12-02. The 608 MiB
VPS actor reached 53.5% and 63.7% before a metadata reset
stopped both clients. The independent GET audit matched all
748 retained IDs and the exact quota change.
[VPS result](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#terminal-result-of-the-extended-visibility-608-mib-run).

P0-02 acknowledged upload visibility, 2026-12-02. Twelve
observations now cover up to 121.6s of pauses after a multipart
acknowledgment. SDK race, vet and kernel FUSE cases passed.
The prior 608 MiB scope has a separate exact quota disposition
for all 324 retained objects. [Visibility tests](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#spread-acknowledged-upload-observations-over-a-longer-window) ·
[Quota](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#retained-quota-after-the-december-2-two-client-failure).

P0-02 streamed publication admission, 2026-12-02. When sources
and an upload share a network gate, large streamed finals leave
a request slot for the source GETs. A one-request setting refuses
before the final intent. Focused and full ChunkFS race, vet and
the stock/kernel lifecycle passed. [Evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#leave-a-source-get-slot-during-streamed-publication).

P0-02 multipart diagnostics, 2026-12-02. Transport errors now
record a fixed ALPN label and sample the source reader before local
cancellation. Controlled TLS and pending-journal tests verify the
observations. [Evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#sample-the-source-at-the-transport-failure-boundary).

P0-02 multipart failure cancellation, 2026-12-02. A transport
failure now cancels the dedicated ChunkFS source before the SDK
joins the producer. The uncertain pending marker and retry fence
passed offline, with full SDK/ChunkFS race and a kernel lifecycle
control. [Results](docs/LARGE_AUTOMATIC_LIFECYCLE.md#cancel-the-source-after-a-multipart-transport-failure).

P0-05/P1-04 concurrent acceptance, 2026-12-02. The 608 MiB VPS
fixture stopped on source visibility after a complete multipart
acknowledgment. The local audit matched the SDK and Volume markers,
323 receipts and 320 staged records. A separate GET verified the
later-visible original chunk and its full SHA-256. See
[the VPS readback](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#exact-get-after-the-december-2-visibility-failure).

P0-02/P0-04 1 GiB VPS terminal result, 2026-12-02. Independent
proof matched all 548 source IDs and hashes and the entire
original kernel file. The multipart request then timed out during
body write. The unverified intent and pending3 remain. Two
independent GETs observed an empty final directory.
See [the terminal report](docs/LARGE_AUTOMATIC_LIFECYCLE.md#terminal-multipart-timeout-after-full-source-proof).

P1-05 offline candidate, 2026-12-02. The `a81f52e` source passed
full Linux race and vet. The separate Python and build runs
completed, and the ZIP passed independent verification.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-a81f52e).

P0-03 exact per-source GC proof, 2026-12-02. A small SberDisk
source set now uses the observed provider ID and size for its
payload GET and one charged signed-timeout retry. Changed identity
and insufficient ledger coverage stop proof. Focused race and vet
passed. See [the proof and controls](docs/VPS_PREPUBLICATION_REVIEW_20261201.md#identity-bound-proof-for-small-cleanup-sets).

P0-04 full cold kernel read, 2026-12-02. The one-CPU, 2 GiB
offline ext4 profile passed stock publication, the independent
934-source audit and an exact SHA-256 across the entire 3 GiB
cold mount. The projection includes that full read. The
real-provider 3 GiB gate stays open.
[Kernel result](docs/ORDINARY_LARGE_FILE_TIER.md#2026-12-02--full-cold-3-gib-kernel-read).

P0-05/P1-04 quota admission, 2026-12-02. One VPS attempt now binds
predecessor and provider reports to the 608 MiB action. The staged
launcher and sealer refused the active predecessor and missing attempt.
See [the admission checks](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#bind-one-preflight-attempt-to-the-608-mib-action).

P1-05 offline candidate, 2026-12-02. The `3103bac` Linux package
passed full race and vet and independent ZIP verification. Its owner
matches the staged 608 MiB VPS binary.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-3103bac).

P0-03/P0-04 whole-lifecycle quota, 2026-12-02. The next one-owner
fixture saves the initial quota before the first provider mutation
and binds both end-to-end observations to the durable purge proof.
The stock/kernel FUSE race and independent audit controls passed.
See [the quota evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#persist-whole-lifecycle-quota-observations).

P1-05 Windows platform checks, 2026-12-02. Native offline auth,
SDK reads, browser launcher ACLs and single-file/multifile torrent
verification passed. The full Windows test failure remains recorded.
See [the platform evidence](docs/OFFLINE_RC_BUILD.md#2026-12-02-native-windows-checks-from-3103bac).

P0-05/P1-04 quota handoff, 2026-12-02. The read-only VPS check binds
the exact predecessor invocation and its sealed evidence before
a new quota baseline. It refused the running 1 GiB writer on the
VPS. The full preflight launcher also refused it before creating an
attempt or unit. See [the verified quota handoff](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#verify-the-predecessor-before-taking-a-new-quota-baseline).

P0-05/P1-04 native endurance, 2026-12-02. The `3103bac` 608 MiB
build matches the 24 GB metered payload ceiling to its initial free
quota check. The prepared bundle and terminal auditor passed VPS
artifact checks. Provider admission waits for the 1 GiB quota window.
See [the updated native bundle](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#december-2-quota-bounded-native-bundle).

P1-05 offline candidate, 2026-12-02. The `c4d43f8` Linux package
passed full race and vet and independent ZIP verification.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-c4d43f8).

P0-02/P0-04 signed final streaming, 2026-12-02. A clean early EOF
with missing range bytes uses the existing one-retry path for the
exact remainder. Verified HTTP/2 control, full ChunkFS race and
focused FUSE race passed. See [the range proof](docs/PUBLISHED_SEQUENTIAL_READS.md#retry-an-early-eof-in-a-lengthless-range).

P0-05/P1-04 native endurance, 2026-12-02. The same-binary local
608 MiB ext4 rehearsal verified both full finals, 1254 retained
sources and cold EROFS in 1925.27s. The container recorded
23677 memory-limit events and zero OOM events. The live quota
test remains open. See [the rehearsal result](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#december-2-native-ext4-rehearsal-completed).

P0-02/P0-04 signed final range, 2026-12-02. A classified TCP reset
selects an independent TLS connection for the existing signed range
retry. The HTTP/2 control kept another signed stream active and
verified exact bytes from both streams. See [the range retry evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#isolated-signed-range-retry-after-a-tcp-reset).

P0-02/P0-04 verification stream, 2026-12-02. Clean and staged
torrent verification use the existing bounded signed body-timeout
retry. Serial and parallel tests prove exact data, separate charges
and persistent-failure and budget refusal. Full ChunkFS race, focused
FUSE race, both vet checks and owner build passed. See [the stream policy](docs/LARGE_AUTOMATIC_LIFECYCLE.md#retry-a-signed-body-timeout-during-torrent-verification).

P1-05 offline candidate, 2026-12-02. The `8fc8160` Linux package
passed full race and vet and independent ZIP verification. Its
ChunkFUSE binary matches the active 1 GiB VPS owner.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-8fc8160).

P0-05/P1-04 native endurance, 2026-12-02. The fresh `593e422`
608 MiB two-Transmission bundle and terminal auditor passed VPS
artifact checks. Fresh provider admission waits for the 1 GiB accounting
window to close. See [the prepared endurance bundle](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#december-2-bundle-staged-for-the-next-native-run).

P0-04 range audit recovery, 2026-12-02. A local evidence verifier
imports an exact saved prefix and preserves the latest cumulative GET
ledger, including charged attempts without a selected interval.
The complete 4096-piece review and a shorter-prefix control passed
against the retained VPS reports. See [the retained audit workflow](docs/VPS_RANGE_PIECE_AUDIT_20261201.md#import-a-reviewed-audit-prefix).

P0-02/P0-04 signed source reset, 2026-12-02. A verified-TLS
loopback cut reproduced the provider reset through stock
Transmission and kernel FUSE. The second GET used a different
connection, the original receipt matched, and finalization through
purge and cold readback passed. The negative control stayed pending.
See [the signed reset regression](docs/VPS_SIGNED_RESET_RECOVERY_20261201.md#stock-transmission-and-kernel-fuse-regression).

P0-02/P0-04 native lifecycle, 2026-12-02. The fresh `8fc8160`
1 GiB run started on the one-vCPU VPS with a 2 GiB limit and
zero swap. The private FUSE mount and stock Transmission startup
were confirmed. Publication, purge, quota and cold full-file verification
are pending. See [the fresh provider checkpoint](docs/LARGE_AUTOMATIC_LIFECYCLE.md#fresh-provider-lifecycle-with-signed-get-reset-recovery).

P0-02/P0-04 native lifecycle, 2026-12-02. The `4fee90a` real
1 GiB actor failed at 81.4% on a signed GET connection reset.
The independent read-only audit of a recovered copy verified
3335 of 4096 pieces. Four mismatches were already marked received.
The original terminal inventory matched all 6585 entries.
See [the terminal range audit](docs/VPS_RANGE_PIECE_AUDIT_20261201.md#terminal-audit-verified-on-2026-12-02).

P1-05 offline candidate, 2026-12-02. The `4fee90a` package
passed full race and vet and independent ZIP verification.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-4fee90a).

P0-02/P0-05 upload visibility, 2026-12-01. Acknowledged multipart
reuses the existing 12-lookups ceiling, spreading successive
complete missing-path observations over a longer bounded window.
The delayed SDK fixture, deadline and non-replay controls, full
root/rclone and focused kernel regressions passed. A native VPS
loopback check passed. See [upload visibility validation](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#longer-bounded-waits-for-acknowledged-upload-visibility).

P0-02/P0-05/P1-04 terminal VPS, 2026-12-01. The second 608 MiB
two-Transmission invocation stopped on post-acknowledgment visibility.
The independent collector matched 869 receipts, 383 staged records and
the linked SDK and Volume pending markers. Both original manifests and
the ledger are frozen. Two independent full GETs later proved the
original predecessor and the newly visible pending object against
the same reconstructed SHA-256. See [the disposition](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#late-provider-visibility-confirmed-by-get).

P0-02/P0-04 signed final range recovery, 2026-12-01. The bounded
range GET retry uses its own TLS connection while another HTTP/2
stream continues. The fixture proves full interval replacement for
FUSE and exact unread-remainder recovery for streaming verification.
See [range retry evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#isolated-signed-range-retry-after-a-timeout).

P0-02/P0-05 multiplexed GET recovery, 2026-12-01. The bounded
signed-block GET retry uses its own TLS connection while another
HTTP/2 read remains active. The focused race fixture reproduced the
second timeout with idle retirement alone and verified both complete
reads with the new transport. See [concurrent stream evidence](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#retrying-while-another-http2-stream-remains-active).

P1-05 offline candidate, 2026-12-01. The `cd78c68` Linux candidate
passed full race and vet and independent ZIP verification. It
includes the signed range retry. See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-01-internal-candidate-from-cd78c68).

P1-01 retained 608 MiB copy, 2026-12-01. A local network-isolated
FUSE race test recovered the exact pending 2 MiB block with the
original absolute completion-queue path and a read-only TLS SDK
fixture. The copy passed full SHA and EROFS with the queue and
journal byte-identical. Native recovery remains open after approval
review declined access involving the original queue path. The
real GET-only disposition stands.
See [the copy outcomes](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#read-only-mount-of-a-separate-copy).

P0-02/P0-04 1 GiB preparation, 2026-12-01. The sealed `d240b85`
one-owner bundle passed the offline build and VPS artifact checks.
The `2047005` offline 1 GiB run passed the complete stock/FUSE
lifecycle, all 545 confirmed GC and purge effects, quota, full cold
SHA-256 and EROFS. Fresh real 1 GiB acceptance remains open.
See [prepared 1 GiB evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#current-one-owner-bundle-with-independent-signed-retry).

P0-02/P1-01 retained block, 2026-12-01. The first 608 MiB trial's
pending Volume block passed a separate native GET-only ID and full
SHA proof under the original SDK receipt. The original 480-entry
checkpoint is byte-identical and combined spend includes the
observer reservation. See [retained block proof](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#exact-get-only-proof-of-the-retained-confirmed-block).

P1-05 offline candidate, 2026-12-01. The `2047005` Linux candidate
passed full race and vet and independent ZIP verification.
The later `51f0940` full regression is active.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-01-internal-candidate-from-2047005).

P0-05/P1-04 live VPS, 2026-12-01. The `51f0940` two-Transmission
608 MiB build started in a fresh scope after verified-TLS GET
admission. Both clients and the durable ledger are active.
The first failed scope remains sealed.
See [the fresh action](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#fresh-provider-run-after-the-http2-change).

P0-02/P0-05 signed GET recovery, 2026-12-01. A local TLS HTTP/2
fixture reproduced a retry on the same stalled connection. ChunkFS
now retires idle read connections on the classified signed deadline
within the original attempt budget. SDK, ChunkFS, rclone and focused
FUSE race passed.
See [the verified retry](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#retiring-idle-get-connections-after-a-signed-deadline).

P0-05/P1-04 terminal VPS, 2026-12-01. The first 608 MiB
two-Transmission invocation stopped on a signed download body
deadline during block verification. Its exact original receipts,
pending Volume block, 383 staged records and cumulative ledger
remain intact. The original scope is consumed.
See [failed terminal evidence](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#failed-terminal-disposition).

P1-05 offline candidate, 2026-12-01. The `82394b8` Linux candidate
passed full race and vet and independent ZIP verification.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-01-internal-candidate-from-82394b8).

P0-05/P1-04 live VPS, 2026-12-01. The isolated `a60ffbb`
608 MiB two-Transmission action passed fresh GET preflight and
started. Independent terminal outcome is pending.
See [native launch evidence](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#real-native-launch-on-december-1).

P0-02/P0-04 terminal VPS, 2026-12-01. The earlier `71e7113` 1 GiB
actor reached Seeding, then stopped during source verification
before publication. The cause was unclassified. The original state
and ledger are frozen. See [sealed terminal evidence](docs/VPS_PREPUBLICATION_REVIEW_20261201.md).

P0-05/P1-04 terminal audit, 2026-12-01. The staged 608 MiB native
audit binds the exact systemd invocation to the report and rechecks
the two finals, resource and receipt evidence. Local tests and VPS
matching of the pinned controller passed. The prepared-only action
was refused. See [the audit boundary](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#terminal-audit-for-the-prepared-live-scope).

P1-05 offline candidate, 2026-12-01. The `a60ffbb` Linux candidate
passed full race and vet, the six-artifact build check and the ZIP
audit. The packaged owner matches the staged 608 MiB VPS binary.
The later `82394b8` package has its own completed audit.
See [the matched VPS build](docs/OFFLINE_RC_BUILD.md#2026-12-01-internal-candidate-from-a60ffbb).

P0-02 post-acknowledgment visibility, 2026-12-01. One additional GET
observation can recover a truncated listing while retaining the
original session and multipart counts. Persistent failure keeps
the pending marker. Linux race, vet and kernel stock/SIGKILL passed.
See [the visibility regression](docs/LARGE_AUTOMATIC_LIFECYCLE.md#one-additional-observation-after-a-transport-failure).

P1-05 offline candidate, 2026-12-01. The durable multipart-acknowledgment
build `95ad85c` passed the full Linux race and vet and independent
ZIP audit. The later `a60ffbb` regression is running separately.
See [the verified package](docs/OFFLINE_RC_BUILD.md#2026-12-01-internal-candidate-from-95ad85c).

P0-05/P1-04 VPS preparation, 2026-12-01. The current two-Transmission
608 MiB bundle passed local review and native SHA and action format
checks on the VPS. The one-CPU, 2 GiB native service profile also
passed an isolated loopback stock/kernel FUSE lifecycle. The live
test remains prepared pending the 1 GiB terminal result and a
fresh independent provider scope/quota preflight.
See [staged native artifacts](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#current-native-artifacts-staged-on-the-vps).

P0-02/P1-01 upload evidence, 2026-12-01. A repeated provider ID can
invalidate absence even when the listing totals match. The regression
now returns a definite non-dispatch result after four GETs and zero
POSTs. Pending inspection also refuses symbolic links and public
marker files before reaching the provider. Linux race, vet, stock and
SIGKILL/cold FUSE passed. See [upload preflight](docs/LARGE_AUTOMATIC_LIFECYCLE.md#rejecting-repeated-provider-ids-when-proving-absence)
and [pending inspection](docs/RW_RECOVERY_READONLY_V12.md#operator-cli).

P0-01/02/03/04 fresh VPS checkpoint, 2026-12-01. The bounded upload
visibility candidate `71e7113` started a new one-owner 1 GiB action
with its own fresh provider scope and cumulative ledger. See [the fresh action](docs/LARGE_AUTOMATIC_LIFECYCLE.md#fresh-provider-run-of-the-bounded-visibility-retry).

P0-02/04 VPS terminal checkpoint, 2026-12-01. The fresh `b043366`
1 GiB actor stopped at 42.6 percent on a post-acknowledgment listing
pagination failure. The original 160 receipts, 6125 staged records
and one exact pending source remain frozen. An independent GET proved
the whole 4 MiB pending object under the provider ID and full SHA.
See [the terminal evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#terminal-visibility-failure-and-independent-get-disposition).

P0-02 follow-up, 2026-12-01. Inconsistent listing pages during
acknowledged-upload visibility now use the remaining GET poll
budget. The SDK keeps pending state on persistent error. Local
race, stock/kernel and vet passed. See [the bounded observation changes](docs/LARGE_AUTOMATIC_LIFECYCLE.md#bounded-retries-for-post-acknowledgment-list-observations).

P0-02/P1-01 inspection, 2026-12-01. The operator pending and VFS
review commands use the GET-only SDK transport and enforce the read
cap against the exact retained marker. A changed marker invalidates
the proof. SDK/rclone race, vet and Linux CLI checks passed.
See [writer-free inspection](docs/RW_RECOVERY_READONLY_V12.md#2026-12-01-writer-free-commands).

P0-02/P1-01 crash evidence, 2026-12-01. The current pending marker
records a complete multipart acknowledgment before visibility. The
SDK and held-response kernel SIGKILL tests verified both sides of
that boundary and retained quarantine. See [the response boundary](docs/LARGE_AUTOMATIC_LIFECYCLE.md#persisting-the-multipart-response-boundary).

P0-01/03/04 fresh VPS checkpoint, 2026-12-01. The sealed `b043366`
one-owner 1 GiB actor started with separate GC proof and serial windows.
The scope preflight, mount and prepaid observation ledger are verified.
The live end-to-end gate remains open until the same invocation reaches
terminal proof. See [the fresh action](docs/LARGE_AUTOMATIC_LIFECYCLE.md#2026-12-01-fresh-real-1-gib-actor-with-separate-gc-deadlines).

P0-05/P1-04 concurrent acceptance, 2026-12-01. The opt-in 608 MiB
two-stock profile now has native ext4 credential/state admission, a
24 GB cumulative transfer cap, exact source receipt and quota checks,
and two complete cold kernel SHA checks. Local 88 MiB and 608 MiB
ext4 race passed. The long fixture verified 1220 source references
and reached the 2 GiB memory limit with zero OOM. See [the endurance results](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#complete-local-608-mib-ext4-race-result).

P0-03 follow-up, 2026-12-01. The ChunkFUSE SDK client for observation
and recovery now enforces GET on the API transport and disables
the upload transport. The local writer constructor refuses that client.
See [the recovery transport check](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md#2026-12-01--get-only-recovery-transport).

P0-01/03/04 VPS terminal checkpoint, 2026-12-01. The prepared-source
stock actor published a verified 1 GiB final and reached the two-hour
GC deadline after 740 confirmed deletes of 826. Independent GETs found
the exact source from the remaining intent in Trash. Local recovery is
pending and 85 sources remain unattempted. The original actor remains
failed and frozen. A separate earlier retained final passed
whole-kernel SHA/EROFS, and the isolated one-vCPU stock compaction
profile completed all 537 source purges and cold 1 GiB readback.
See [fresh actor evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#terminal-result-of-the-prepared-source-provider-actor),
[retained read evidence](docs/VPS_PENDING_RECOVERY_759EC306_20261129.md#native-full-cold-fuse-read-of-the-retained-1-gib-final)
and [local compaction evidence](docs/ORDINARY_LARGE_FILE_TIER.md#paired-replay-using-native-staging-geometry).

P0-03 follow-up, 2026-12-01. The mounted large GC worker starts a separate
two-hour serial phase after its independent proofs and stops starting
new source attempts five minutes before that phase's deadline. Focused
Linux race, vet and CLI build passed. See [the deadline regression](docs/LARGE_AUTOMATIC_LIFECYCLE.md#separate-deadlines-for-mounted-large-gc).

P0-05 cold FUSE checkpoint, 2026-11-30. An ordinary read-only SberDisk
mount can negotiate 1 MiB direct requests. Two kernel runs compared
454 to 197 final metadata GETs with the same 35 signed payload GETs,
full SHA, EROFS and retry proof. Full ChunkFS race and vet passed.
The isolated native kernel test also passed. See [cold read evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#larger-direct-requests-on-read-only-chunkfuse-mounts).

P0-02/04 upload preflight checkpoint, 2026-11-30. An upload may run
one delayed full metadata lookup after two classified transient GET
failures, before any session dispatch. The original durable claim,
unknown-POST quarantine and upload count hold. Stock FUSE passed
two truncated TLS metadata responses followed by four sources,
three finals, GC/purge and cold EROFS. See [upload preflight evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#one-delayed-get-retry-before-dispatching-an-upload-session).

P0-02/05 paged lookup checkpoint, 2026-11-30. An exact path lookup
retains at most one matching entry as it scans each page. Absence
requires consistent metadata and a complete positive total when
supplied. The 937-entry benchmark retained ten GETs and allocated
about 15% fewer bytes. SDK, rclone, FUSE and Windows checks passed.
A new VPS GET-only test proved original identity and absent-name scans
over six real pages each. See [paged lookup evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#stream-path-lookups-and-reject-inconsistent-pagination).

P0-02/03 upload and cleanup checkpoint, 2026-11-30. An HTTP 404 from
the listing endpoint is a lookup error. The SDK and ChunkFS now require
a valid exhausted listing before treating the target as absent. The
sealed control reproduced a session POST after an incomplete listing
and a false confirmation of removal. See [upload and cleanup evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#require-a-complete-listing-before-treating-a-path-as-missing).

P0-03/05 SDK journal checkpoint, 2026-11-30. Cleanup admission scans
the current journal in bounded batches and still blocks on any pending
marker. A 4096-receipt comparison measured 862822 to 503520 allocated
bytes per scan. Full SDK race and vet, native VPS and Windows focused
tests, and the stock/kernel final-through-purge smoke passed. See
[journal scan evidence](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md#bounded-sdk-pending-marker-scan).

P0-05 SDK cache checkpoint, 2026-11-30. Pass the observed exact
publication revision into the SDK range and reuse its close proof for
cache admission. The SDK/TLS control saved four metadata GETs and four
ledger operations across four fills. Each hit retains fresh ownership
and revision proof. Full ChunkFS race, isolated native SDK race and
kernel stock/final/GC/purge/cold retry passed. Real-provider performance
comparison remains open. See [sequential read evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#sdk-cache-fills-reuse-the-exact-range-close-proof).

P0-04/05 staging checkpoint, 2026-11-30. At the 6144-record cap, a
bounded local compaction can free record slots before another 4 MiB
PUT. The control uploaded one block. The new path preserved overlapping
and sparse data on reopen. Full ChunkFS race and native kernel FUSE
passed, with zero metered transfer in the kernel pressure fixture.
The paired replay of 2048 synthetic writes on native record geometry
used 27 fewer operations and 108 MiB less payload through explicit Sync,
with identical complete 1 GiB SHA after reopen. The full stock 1 GiB
loopback lifecycle is active. Long-run real-provider savings remain open.
See [staging evidence](docs/ORDINARY_LARGE_FILE_TIER.md#local-compaction-at-the-staging-record-ceiling).

P0-01/04 prepared-source checkpoint, 2026-11-30. ChunkFUSE now journals
the immutable block source digest before opening the upload session.
Root/rclone race, focused FUSE tests, Windows SDK, and the 32 MiB
stock/kernel final-through-purge lifecycle passed. The new real 1 GiB
invocation is active. A local observer verified one complete 4 MiB
transition from a prepared marker to the original owner receipt and
committed Volume reference. Full acceptance remains open.
See [lifecycle evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#prepare-the-source-checksum-before-block-upload).

P0-01/04 VPS checkpoint, 2026-11-30. The fresh 1 GiB `d098fc4` actor
stopped at 60.8% with write EIO and one uncertain 4 MiB upload. The
terminal audit matched 457 original receipts and both pending records
and verified teardown. The new multipart diagnostics passed negative
control, focused Linux race, vet and build. The separate GET-only review
matched the pending object and predecessor by ID, size and full SHA-256,
and reconstructed the pending bytes from 64 exact stage records. On a
reviewed copy, the standard nil-writer startup committed the block and
kernel FUSE proved its full SHA-256 and EROFS. Stock resume and the SDK
ownership receipt remain pending.
See [lifecycle evidence](docs/LARGE_AUTOMATIC_LIFECYCLE.md#read-only-fuse-startup-recovery-on-the-exact-copied-checkpoint).

P0-03 VPS checkpoint, 2026-11-30. Isolated invocation
`90787a503da14fb281a63f140f3206e4` verified the protected 1 GiB final
and completed all 937 exact source soft deletes by 12:16 UTC. The
independent terminal observer matched every original SDK receipt and
the final-only manifest with zero remaining source references. The
ledger reached 48309993176 of 64000000000 bytes over 17320 operations.
Separate GET-only invocation `6dab04085c4a4e1cba1c0f86a8f479c4`
passed the current Trash, whole final and provider quota review.
Selective purge invocation `c3457a5cce984e00b8b499299395680e` exited 0.
The independent audit verified all 937 purges, 3930062848 bytes of quota
return, the protected final and the original frozen checkpoint. A separate
ordinary rclone invocation read all 1073741787 bytes in 272.44s with the
original ID and SHA-256. A separate full cold FUSE reader of that 1 GiB
final is active on an independently verified copy with cumulative spend.
See [VPS evidence](docs/VPS_PENDING_RECOVERY_759EC306_20261129.md#native-full-cold-fuse-read-of-the-retained-1-gib-final).

P0-05 VPS checkpoint, 2026-11-30. The separate complete cold read of the
retained 512 MiB final passed with the packaged `475c9e8` owner. Its
independent audit matched the original ID, full SHA-256, EROFS,
2045 non-budget files and terminal teardown. The cumulative ledger
reached 15857433754 of 20000000000 bytes over 43169 operations.
See [read evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#native-full-file-read-of-the-475c9e8-release-candidate).

P0-03 implementation checkpoint, 2026-11-30. Combine the reviewed
post-delete path/active-ID visibility scan with the existing exact Trash
proof. The 937-entry fixture used 20 parent-page GETs per source instead
of 30 and retained the single POST, source approval, durable receipt
and fresh writer-free recovery. Full root, focused FUSE and one-CPU
native VPS race probes passed. The independent 32 MiB stock/kernel
lifecycle also passed through GC, purge and cold EROFS. See
[execution evidence](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md#2026-11-30-removal-confirmation).

P0-03 purge implementation checkpoint, 2026-11-30. Reuse the SDK's
durable absence proof for the start of each new exact purge, saving a
repeat Trash scan. One-CPU native tests passed. The trusted-loopback
five-source execution measured 12 Trash GETs instead of 17 while
retaining both whole-list checks and separate GET-only recovery.
The 106- and 172-source SDK race scenarios passed on the same change.
See [purge evidence](docs/TORRENT_COMPLETION_PURGE_ACTIONS.md#2026-11-30-combined-purge-confirmation).

P0-05 implementation checkpoint, 2026-11-30. Preserve sequential
publication read adjacency across a short unaligned FUSE fragment.
The same offline cold kernel workload used 34 payload GETs instead of
193 for 33554469 bytes and passed full SHA-256 and EROFS. The same current
fixture passed natively on one CPU with 34 cold payload GETs and no
remaining mounts. The prior-owner 512 MiB actor reached 256 MiB before
its two-hour timeout. A separate real 112 MiB comparison matched the
same 8 MiB prefix in 186.576s with the prior owner and 59.383s with the
new owner, then passed the whole 112 MiB SHA-256 and EROFS. The new
512 MiB cold run reached 64 MiB in 530.881s and has since passed 128 MiB
within its private read-only namespace. Full SHA-256 and teardown remain
pending.
See [read evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#short-fragments-from-unaligned-direct-reads).

P0-05 verification checkpoint, 2026-11-30. Bound stalls within each
metered ordinary-final window. The existing single retry refills only
the unread remainder after fresh ID/revision and receipt proof.
Trusted TLS tests reproduced a stalled body in the prior implementation
and passed locally and on the one-CPU VPS with credentials hidden.
See [verification limits](docs/PUBLISHED_SEQUENTIAL_READS.md#stall-limits-for-large-publication-verification).

P0-05 direct FUSE stall checkpoint, 2026-11-30. Extend the active
range deadline to ordinary publication reads and cache fills. Trusted TLS
reproduced the prior stall until the outer deadline and passed the direct
read limit with one metered GET, including the isolated one-CPU VPS run.
The earlier full 512 MiB live actor failed on a timeout at 178 MiB. Its
terminal audit confirmed mount/cgroup teardown and all 2045 non-budget
files. A fresh full-file provider SHA with the updated owner remains open.
See [direct read evidence](docs/PUBLISHED_SEQUENTIAL_READS.md#stall-limit-for-direct-fuse-publication-reads).

P0-05 direct FUSE recovery checkpoint, 2026-11-30. One metered repeat of
the exact range can recover a transient direct publication failure. The
TLS regression covers full replacement, stopped recovery when revision
changes, and no additional cache GET after a rejected retry admission.
Full ChunkFS race and one-CPU native TLS checks passed. A fresh 512 MiB
actual-provider read with the revised owner is active and independently
observed to terminal.
See [direct read recovery](docs/PUBLISHED_SEQUENTIAL_READS.md#one-metered-retry-for-a-direct-publication-read).

P0-05 provider-read diagnostic checkpoint, 2026-11-30. The full 512 MiB
reader with bounded retry failed after its 192 MiB checkpoint with EIO
and an unclassified cause. Terminal audit matched all 2045 non-budget
files and confirmed teardown. A new TLS regression verifies the fixed
read phase, HTTP status and exact-range classification without private
values. Whole-size provider SHA and diagnosis of the actual failure
remain pending.
See [read diagnostics](docs/PUBLISHED_SEQUENTIAL_READS.md#stage-and-http-diagnostics-for-published-reads).

P0-01/04 retained continuation implementation, 2026-11-29: a dedicated
1 GiB lifecycle runner now pins the recovered manifest/tree/ledger, queue
identity/job/binding, both policy ledgers, Transmission torrent/resume/client
state and the completed claim/kernel audit results. It accepts only a reviewed
copy bind-mounted at the original paths, forces stock disk verification, proves
all source identities/receipts and requires final→GC→purge→SDK/cold-FUSE
terminal evidence. A network-disabled preflight and synthetic checkpoint pass
under race; vet passes. The native checkpoint check passed on the exact VPS
copy and unit `sberdav-retained-live1g-759ec306.service` entered stock disk
verification. Observe the same invocation through terminal evidence.
See [recovery evidence](docs/VPS_PENDING_RECOVERY_759EC306_20261129.md).

P0-01/04 recovery checkpoint, 2026-11-29: exact GET-only proof of the
4 MiB pending object and predecessor passed. A separate offline copy
reconstructed block 18 from 32 staged records, committed the existing
object via Volume.Recover without PUT, and retained all 591 source refs.
Original 6784-entry inventory unchanged. Copy ledger carried forward
16173236187 bytes / 6671 ops before pre-resume claim audit. All 43,312
claimed Transmission blocks passed the independent audit, and three
claimed ranges passed a real kernel FUSE read from the recovered copy.
Its latest ledger is 17133731803/64GB bytes and 6900 ops. Current
38bc403 six-test kernel FUSE race preflight passed. No resumed stock,
publication, GC/purge or fresh 1 GiB acceptance yet.
See [recovery evidence](docs/VPS_PENDING_RECOVERY_759EC306_20261129.md).
P0-01/04 terminal VPS checkpoint, 2026-11-29: the independent 1 GiB
actor 759ec30623794cd3 failed at 66.1% / 7126.99s on signed download_body
timeout during a FUSE write. The original invocation, 590 confirmed source
refs, 6144 staged SHA records and one Volume pending with a matching
extra SDK owned upload receipt are retained. The collector proved terminal
cgroup/mount absence; the acceptance auditor rejected the failure.
No replay, reset or new provider request. Immutable chunk downloads now
have a separate two-minute child deadline, and slow FUSE writes report
bounded local phases. Focused TLS/diagnostic tests, full ChunkFS race and
vet pass. Fresh native/live acceptance and separately reviewed GET-only
pending recovery remain open. See
[terminal evidence and fix](docs/VPS_IMMUTABLE_BODY_TIMEOUT_20261129.md).
P0-01/04 historical active VPS checkpoint, 2026-11-29: independent fresh current-build
1 GiB actor `759ec30623794cd3` is running, systemd invocation
`c98bd4fafdc44d8184647fd4a2d53a02`. GET-only preflight proved the
new scope absent and quota sufficient; the first live poll found one stock
test and the expected conservative prepayment. Observe this exact unit to
terminal; do not infer success from startup. The earlier `a784c560ecb94f2d`
actor remains failed and retained. See
[the action and limits](docs/LARGE_AUTOMATIC_LIFECYCLE.md#2026-11-29--independent-current-build-1-gib-vps-actor-started).
The terminal collector's exact source-receipt matching logic passed a
network-free read-only control for all 549 prior confirmed refs; the prior
pending source still lacks a receipt and remains quarantined. The new actor
was running at 32.1% at that checkpoint.

P0-01/04 live checkpoint, 2026-11-29: the fresh sealed one-owner 1 GiB
VPS actor failed at 63.3%/5577.29s, before callback/final/GC/purge.
Its exact 4 MiB pending source has a complete local SHA; 549 other source
receipts and 6144 staged records are retained, no unknown POST was replayed.
Terminal inventory, ledger and resource evidence are preserved in
[the lifecycle report](docs/LARGE_AUTOMATIC_LIFECYCLE.md#2026-11-29--fresh-real-1-gib-actor-retained-at-633).
The SDK now reports an observed early multipart HTTP status alongside a
stream failure, with a full-source/early-503 no-replay race regression and
full SDK race/vet/build pass. The old actor's HTTP status remains unknown.
The exact bounded GET-only pending audit subsequently found the provider
object with the original 4 MiB SHA and stable ID/revision, without replay,
marker release or cloud mutation. Ledger is 15661531099 / 64 GB / 6039 ops,
including the original observer prepayment and new conservative reservation.
The exact predecessor was then verified by GET against its original SDK
receipt and full SHA, with zero mutation; ledger now 15669919707 / 64 GB /
6551 ops. A byte-identical local copy of the terminal state passed the
sealed CLI pending-block rotation with no network or token. Only its manifest
and new plan differ: seq 41534, active pending null, old generation 41534
and marker retained as superseded. The original actor/ledger remain exact.
Next: bounded same-scope continuation from the reviewed copy, including
explicit accounting and GC deferral, and a fresh uninterrupted large actor;
full v1 acceptance remains open.

P0-05 read checkpoint, 2026-11-29: sequential ordinary finals now share
bounded 1 MiB payload windows while each hit freshly proves provider
identity/revision and original receipt. Full root and FUSE race/vet/build
passed (FUSE 1417.772s, 270 pass / 100 opt-in skip). A revision-backed
33 MiB stock/full cleanup/cold fixture passed Docker race224.48s and
native one-vCPU race265.79s with 34 cold GETs/full SHA/EROFS and zero
memory events. The separate actualAPI readonly canary passed70.31s:
16MiB+two32KiB/seedSHA/EROFS/111hits16misses, no mutations and all2046
evidence files except budget exact. Old512 ledger14410133023/20GB/15468;
same-condition full throughput and v1 acceptance remain open. The old failed
1 GiB actor is not restarted. See [read behavior](docs/PUBLISHED_SEQUENTIAL_READS.md).

P0-01/03 test checkpoint, 2026-11-28: a new uninterrupted one-RW-owner
stock → ordinary final → GC → selective purge fixture passed local kernel
race at 33 MiB (242.77s, 13 sources) and explicit local TLS at 112 MiB
(832.50s, 101 sources). Both require exact quota, original source identities,
normal SDK full final SHA and cold full FUSE SHA/EROFS. A fresh real 1 GiB
gate started once on the VPS, invocation
`a805268248954b70a3b7a4d85aa73213`, and failed in 2904.52s at 27.5% on
an undispatched upload target lookup error. Exact underlying cause remains
unproven. Preserve its 375 source refs/receipts and 3037 SHA-verified staged
records; no final/GC/purge/pending, no OOM, mount/cgroup absent. Ledger
13572767707 / 64 GB / 5031 retains all prepayment. Native offline
one-vCPU race passed in 256.16s with zero memory events. Do not restart or
replay the consumed actor; v1 acceptance stays open. See
[one-owner lifecycle](docs/LARGE_AUTOMATIC_LIFECYCLE.md).

P0-03 VPS checkpoint, 2026-11-28: the separate automatic retained-job owner
confirmed all 507 soft-delete and 507 selective purge effects, returning
exactly 1063256064 bytes of quota. Old FD, full cold 536870875-byte FUSE SHA
and EROFS passed; source refs/records/pending are zero, 508 original upload
receipts remain exact. The original actor is FAIL because its later reader
script invoked an unregistered rclone `cat` command. A separate GET-only
`copyto` observer then passed the same final ID/full SHA in 61.74s, preserving
all 2046 evidence files except the cumulative budget. Latest ledger:
14393159199 / 20 GB / 15306 operations, no refund/reset. Both original
owners exited 0, mounts/cgroups absent, memory events zero, production RO
unchanged. This is a retained-job consumer, not uninterrupted stock-to-GC
on the first writer. See [result and limits](docs/VPS_KERNEL_PREFLIGHT.md#2026-11-28-large-retained-reclamation-and-post-purge-final-proven).

Current P0-05 checkpoint, 2026-11-28: fresh independent VPS 512 MiB stock
trial on `70a012b` **PASS 4498.73s** on one vCPU / 2 GiB with 64 MiB
staging. Automatic ordinary final, full independent SHA of the final and
all 507 current/retired sources, cold kernel RO ranges and EROFS passed.
A separate native RO rclone host/plugin pair verified the same provider ID,
536870875 bytes and full SHA in 61s. Peak cgroup memory was 206229504 bytes;
all memory events were zero. Cumulative ledger after rclone: 7419821932 /
12 GB / 3669 operations, without reset. Its sources were later reclaimed
by the separate bounded owner above. Old failed
actors remain failed and retained. Full v1 acceptance stays open. See
[VPS evidence](docs/VPS_KERNEL_PREFLIGHT.md#2026-11-28-fresh-native-512-mib-stock-and-independent-rclone-pass).

P0-05 native VPS checkpoint, 2026-11-27. The Ubuntu 24.04 VPS has one
vCPU and 4 GB RAM. The six mandatory stock Transmission and kernel
FUSE race tests passed with a 2 GiB service limit, ext4 work files
and a 138522624-byte memory peak. The same runner passed the two-vCPU
Docker profile. The separate read-only rclone deployment matched the full
1 GiB test object's SHA through both direct copy and kernel FUSE.
The native VPS stock write fixture completed two jobs, three automatic
ordinary finals and four retained source proofs in 60.71s. Cold FUSE and
independent rclone ID/SHA readback passed. The later two GC passes moved
all four exact sources to Trash. Approved purge returned exactly 262144
bytes of quota. GET-only recovery and final-only cold FUSE passed.
The native live 112 MiB tier passed automatic publication, the full
final SHA, 53 source proofs, cold FUSE and independent rclone readback.
The native 256 MiB run passed publication, full SDK review of the
final and 253 sources, cold FUSE and separate rclone readback.
The native 512 MiB actor stopped on repeated FUSE write timeout errors
at 85.9%. A separately bounded continuation reached 100%, but automatic
publication was refused after piece 745 mismatched; its job is blocked,
with no final and no pending SDK markers. Preserve both failed actors;
the received-block audit and separately reviewed repair are described below.
The
608 MiB native offline two-stock endurance fixture then passed in
1908.99s on one vCPU / 2 GiB: 637534196 final bytes, 1280 source
references, 32 MiB payload staging and 34635776 bytes physical peak.
There were no OOM events, but its cgroup `memory.events max` counter
reached 917 and peak reached 2 GiB; this is not production memory
headroom acceptance. Correction: the original pinned Transmission resume
claims none of piece 57's sixteen blocks as received. Its mismatch does not
prove source corruption. The earlier full-file pre-resume gate was incorrect
for incomplete downloads; it now checks every received 16-KiB block against
the independently torrent-verified fixture seed. Missing blocks are counted
separately. The corrected real audit then stopped in 380.18s at received
block 11920, piece 745, offset 195297280. That mismatch predates the earlier
continuation; its I/O cause remains unknown. All 1127 original files stayed
exact except 94 GET reservations on the original ledger (now 2503999488
bytes / 1194 operations). Known same-scope fork spend joins to 3856662528
bytes / 1839 operations after removing the shared initial prefix; neither
original ledger was reset. Retained stock launches now force disk verification.
Any repair continuation needs a separate reviewed copy, joined spend and
fresh source generations above the previous continuation's sequence 5315.

That copy is now prepared and locally validated on the VPS: sequence 5316,
next generation 5317, joined spend 3856662528 bytes / 1839 operations, same
12 GB ceiling. All 1127 original checkpoint files and the prior copy stay
exact; all 527 prior owned sources match SDK receipts. Only the new copy's
manifest and ledger changed during preparation. A separately bounded stock
repair has since started on that copy with all received/checked claims
cleared and forced disk verification. After verification it reached 93.5%
but stopped on repeated FUSE write timeouts. Its exact stock process exited
after TERM, the fixture failed in 1856.93s and mounts are absent. No final or
pending marker exists. All 1127 original files and 432 receipts stayed exact;
660 staged records passed local SHA. Preserve this consumed repair too.
Strict final SHA, independent final/source GET review and cold RO remain
required; fresh 512 MiB live acceptance remains open.
A separate verified-TLS GET-only metadata canary passed: early source
presence used one page rather than six, with the same ID and size and no
file payload or mutations. The active repair keeps its original binary.
That repair is now stopped. Its next pressure source passed a 2 MiB GET and
full SHA, but RO received-block audit then stopped at block 17384 / piece
1086. All 1165 files except ledger remained exact; cumulative spend is
4926210048 / 12 GB / 2349 operations. Preserve the bad cached claims and
require a separately reviewed forced-verification repair. SDK idle GET pool
retirement fixes a locally reproduced HTTP/2 repeated-timeout case; it is
not yet a proven cause or fresh 512 MiB live acceptance.
See `docs/VPS_KERNEL_PREFLIGHT.md`.
Higher native live tiers and
production endurance remain open.
See [kernel preflight](docs/VPS_KERNEL_PREFLIGHT.md)
and [VPS release evidence](docs/RELEASE_STATUS.md).

P0-05 update, 2026-11-28. A separate fresh 512 MiB VPS actor on
`3cf63aa` failed at 56.9% with repeated FUSE write EIO after HTTP 500 from
multipart upload. Exact one-key nil-writer GET returned 404 for its
2 MiB pending source. That proves no completed object currently exists at
the key, but it does not settle the original multipart POST outcome.
Do not replay the POST or resume the actor. Its job is registered,
has no final, and retains the one pending intent. The existing ledger is now
1040187392 / 12000000000 bytes and 496 operations; this includes one
conservative 2 MiB reservation for the 404 metadata read. Manifest, tree,
binding, job and SDK marker hashes remain exact. The failed fixture and
one-use GET-only plan are preserved; higher live tier acceptance remains
open. See `docs/VPS_KERNEL_PREFLIGHT.md`.

The original owner log identifies HTTP 500 on multipart upload. Rejected
write/fsync calls now retain that original cause until verified recovery
in the same process; no error text is persisted. Full ChunkFS race and a
native VPS kernel FUSE race regression passed with one fake upload attempt
and three unchanged-manifest EIO rejections. Fresh live acceptance remains
open; the consumed actor is preserved.

P0-05 recovery update, 2026-11-28. The saved pending block 60 has a
committed predecessor and twelve staged records with gaps, so staging alone
cannot prove its full bytes. The local rotation API and CLI now accept
explicit predecessor bytes with exact manifest size/SHA binding, reassemble
and verify the pending intent, and preserve unknown generations and their
cleanup fence. Network-disabled native VPS race passed (three core tests,
one proof-file guard). Full ChunkFS race/vet and CLI build passed. Obtaining
the actual predecessor under a bounded GET plan and reviewing a disposable
copy subsequently passed as recorded below. A separately bounded
continuation remains open.

P0-05 real recovery proof, 2026-11-28. A nil-writer predecessor GET passed
in 4.31s: original ID 1512979424, exact 2097152 bytes and full source SHA.
The original cumulative ledger advanced to 1042284544 / 12000000000 bytes
and 497 operations. Current CLI plan/apply then passed on an exact copy in
2.777s with network disabled. Only the copied manifest changed; all 945
original files stayed exact after unmount. Old pending marker and unknown
intent are retained, consumed plan repeat was refused, and no writer or
Transmission actor was started. This proves copied-state local rotation,
not completed torrent recovery or healthy fresh live acceptance. See
`docs/VPS_KERNEL_PREFLIGHT.md`.

P0-04 large-file checkpoint, 2026-11-27. The current standard 3 GiB
stock test passed on native ext4, including 1194 exact source proofs
and the full final readback. The measured projection is 35.27 GB
before retries against the 64 GB ceiling. The fresh real 3 GiB stock
run stopped at 24.6% after a DNS failure during block verification.
The pending block matches its SDK receipt locally and through a
separate verified-TLS VPS readback. A bounded delayed retry after
two transient DNS failures passed the isolated VPS race test. A separate
later fresh 1 GiB run stopped at 57.6% with an unresolved SDK upload marker.
The retained 1 GiB final and all 598 sources passed
independent real GET and cold FUSE checks. A separate from-empty
1 GiB run stopped on a signed source GET timeout. The frozen fixture
has no final intent and passed local receipt and staging checks.
The nil-writer full piece review exited without a verified result.
From-empty 1 GiB and full
real 3 GiB acceptance remain open. See `docs/ORDINARY_LARGE_FILE_TIER.md`.

P0 real 130-source two-stock cleanup and quota, 2026-11-26 **ACCEPTED**.
The independent verified-TLS ext4 review matched both original final
hashes and all 130 source IDs, sizes and hashes. The carried 6 GB
ledger reached 2749562832 bytes and 1393 operations with all other
evidence byte-identical. The first bounded pass confirmed 24
alpha soft deletions with a paused receipt. A separate GET-only
check matched those 24 Trash IDs, the 34 active alpha sources and
the original full alpha SHA. The next two passes confirmed
24+10 more alpha soft deletions, completing all 58 with zero
source references and an unchanged beta manifest. An independent
read proved all 58 alpha Trash IDs and the full final. The beta
final payload check stopped with `unexpected_eof`. The native ledger preserves
4104323114 bytes / 2115 operations through that failure. A separate
`5d4b9d3` read proved the whole beta final and all 72 beta sources.
Three subsequent bounded passes confirmed all 72 beta soft
deletions, leaving both verified finals with zero source references.
The combined nil-writer review matched 130 Trash IDs, both full
final hashes, six cold kernel ranges and `EROFS` for both files.
The six purge passes then confirmed all 130 and returned exactly
272629760 bytes of quota. The carried ledger reached 7652900624
bytes / 3494 operations on the 12 GB clone. The independent
post-purge run then proved all 130 absent, both original final hashes,
six cold ranges and `EROFS`. The audited final ledger was
7896366852 bytes / 3509 operations. A separate packaged RO rclone
run verified both complete ordinary finals through native ext4
copies and a kernel read-only mount. A network-disabled observer
confirmed both ext4 copies.
See `docs/SHARED_STAGING_TWO_STOCK_LIVE.md`.

P0 real 512 MiB cleanup and quota, 2026-11-25 **ACCEPTED**. A fresh
verified-TLS GET-only review reproduced the exact original final and
all 172 source IDs, sizes and full hashes. The 24 GB cumulative ledger
then carried 4716198066 reserved bytes and 2316 operations. The first
bounded GC run confirmed 48 soft deletions and stopped before recording
another intent. A separate verified-TLS GET-only run proved the original
final, 124 active sources and 48 exact Trash IDs. It preserved all
non-budget evidence and advanced the ledger to 9598367700 bytes and
4712 operations. The continuation confirmed 24 more soft deletions,
then its container exited 255 during the fourth pass with 72 confirmed
IDs and no new durable intent. A fresh native GET-only review later
proved the original final, 100 active sources and 72 exact Trash IDs.
The optimized continuation completed all five remaining passes and
confirmed 172 exact Trash IDs. A fresh provider read checked the
protected final and generated an exact purge plan. All 172 permanent
deletions completed, returning 360710144 bytes of quota. A separate
provider GET and cold kernel FUSE check confirmed the original final
and `EROFS`. See `docs/INTERRUPTED_LIVE_CHECKPOINT_20261125.md`.

Offline VPS kernel preflight, 2026-11-24 **ACCEPTED**:
The sealed 193032d fixture passed six required kernel/stock-client tests
under 2 vCPU / 2 GiB with no skips, zero memory max/OOM events and a
296480768-byte cgroup peak. A reproducible runner builds/vets the CLI,
pins its hash and refuses unexpected resource or environment settings.
See `docs/VPS_KERNEL_PREFLIGHT.md`. Actual VPS deployment and live
provider acceptance remain open; no account credentials were used.

P0 two-stock shared staging endurance, 2026-11-24 **OFFLINE ACCEPTED**:
The sealed fa45442 fixture completed 608 MiB with 32 MiB shared staging,
1241 source references, both independent ordinary finals and cold
FUSE range/EROFS checks. Peak physical staging 34508800 bytes (48 MiB
guard); Docker exited 0 and ext4/loop released. Memory-limit pressure
from local emulator cache remains a qualification; this is not a
real-provider or production memory acceptance. See
`docs/SHARED_STAGING_ENDURANCE_OFFLINE.md`. The 232 MiB real two-stock
test remains separately accepted. Real 1 GiB publication and target
VPS acceptance still need independent evidence.

P0 real two-stock shared staging 2026-11-24 **ACCEPTED**:
Two independent stock Transmission downloads totaling 243269620
bytes completed on the actual SberDisk provider via one FUSE
owner and a 64 MiB shared staged-payload budget. Both final
SHA-256 values, 130 exact source objects, concurrent progress,
six cold kernel reads, `EROFS`, exact used-quota delta
515899380 bytes, terminal cleanup, no OOM and credential
disposal were confirmed. The pinned evidence is documented
in `docs/SHARED_STAGING_TWO_STOCK_LIVE.md`. Live endurance, target
VPS acceptance and bounded cleanup of the 130 sources remain open.

P0-03/P0-04 GC+purge preflight cancellation 2026-11-24:
`runCleanupChecks` checks caller cancellation after all
read-only checks finish, including no-source, serial and
parallel paths. Prevents late cancellation of the last
GET from reporting proof success. New race tests also
verify original corruption error precedence and unchanged
success on valid reads. The ongoing 232 MiB live
two-stock actor uses its pinned build; it was not restarted.

P0-04 static 512 MiB live-inventory gate, 2026-11-24:
`scripts/audit_512_gc_plan.py` independently checks the original
SHA-pinned canonical 172-source plan against `review.json`.
Original exact IDs, 2 MiB source sizes, 512 MiB final identity,
256-bit digests, 8× bounded pass policy and original budget
check out. The run is token-free / offline-only, with zero
provider calls and no authorization for a DELETE or purge.
10 new tests plus full 132-test Python regression PASS.
The **next distinct step** is the fresh live-provider GET-only
review of the retained protected final and all source IDs
before any actual 512 MiB cleanup. Keep this separate from
the currently executing two-client shared-staging live test.

P0-04 512 MiB source cleanup dry-run, 2026-11-24:
`TestGCExecution172SourcesEightBoundedOfflinePasses` now covers the
complete 172-source / eight-pass GC transaction with the frozen
24-source limit and owner cold reopen between passes. The fifth
pass receives a synthetic metadata HTTP 502 after 96 confirmed
deletes: its earlier receipt remains byte-identical, no deletion
is sent, the fence stays active and a later approved continuation
succeeds. Final SHA, bytes, and no-replay-on-completion are checked.
**This is an offline race test; no real 512 MiB source deletions are
claimed.** The original 512 MiB provider plan remains for separate
fresh credential, exact-ID, full-final and quota acceptance.
The 232 MiB two-stock live shared-staging test is independent.

P0-03 real 384 MiB cleanup checkpoint, 2026-11-24. The independent
GET-only review verified 48 original Trash IDs, 58 active originals and
both final hashes. A separate continuation confirmed all 58 remaining
IDs in 24, 24 and 10 passes. A fresh review verified all 106 exact Trash
IDs and both protected final hashes. The separate five-pass purge
confirmed all 106 permanent deletions and recovered exactly 222298112
bytes of quota. A writer-free repeat preserved the receipt byte-for-byte.
Both finals passed full hashes and six cold ranges with `EROFS`. The
original interrupted snapshot and cumulative spend are retained. The
two-stock 232 MiB shared-staging test is now running on the real API.

P0-03 GET-only optimization 2026-11-23: exact-ID batch
`InspectOwnedSoftDeletes` (max 64 original IDs) now validates
each durable SDK pre-DELETE receipt **before provider calls**,
reads the original parent directories, exhausts one consistent
Trash snapshot, and rechecks the active parents for restoration.
The 48/106 stopped GC case fits in one batch (two active
parents/two Trash pages = six GETs in a deterministic mock).
Tests cover wrong/absent receipt, restored ID before/after Trash,
page drift, wrong Trash ID/size/name, HTTP 502, failed batch
cannot fall back and no replayed DELETE. Next gate unchanged:
independent verified-TLS **real** SberDisk GET-only review
of 48 confirmed and 58 active objects and both protected finals;
no resumed soft-delete or permanent purge before that proof.

P0-03 next-stage 2026-11-23: implemented
`review-interrupted-completion-gc`, an independent no-cloud-mutation
verification gate for existing `paused`/`blocked` GC. It reads both
protected finals in full, proves every unattempted source ID/size/SHA,
and verifies all confirmed exact original IDs in provider Trash with
the SDK pre-delete receipt. Unknown intents, stale/faulted cloud GETs,
changed seals and unexpected source state fail closed. The active fence
and transaction are retained; no deletion, auto-recovery or purge is
authorized. 11 new Go race tests, full `TestGCExecution`,
`TestCompletionGCPlan` race tests and vet PASS. Offline real CLI
permission checks PASS. See
`docs/GC_INTERRUPTED_GET_ONLY_REVIEW.md`. **Outstanding:** run the
command on a separate native copy with ephemeral private credential
and existing 12 GB cumulative ledger; review 48 Trash IDs, 58 active
source IDs and two full final SHA values on SberDisk. This live gate
has not run and the provider GC is still BLOCKED at 48/106.

P0-03 2026-11-23: second-level interrupted GC audit now PASSes the
actual preserved 384 MiB two-final snapshot with all **108 upload
ownership receipts** (106 source v1 + two final v2), all **48 exact
soft-delete markers**, zero SDK pending entries, both original final
ID/SHA bindings and both version-4 source manifests. The completed
alpha manifest has zero source refs / GCDone; the partial beta retains
exactly 58 original key/SHA refs / Pruning. New negative tests reject
extra/missing receipts, changed IDs/hashes/sizes, wrong ownership
versions, pending markers, vanished/reappearing blocks, mismatched
finals and premature completion. **117 Python tests PASS**.
No new remote request, delete or purge was authorized by this audit.
Next gate: independently recheck provider active/Trash IDs and two
finals with verified TLS under an explicit read-only transfer budget.
The original real transaction remains blocked at 48/106, not complete.

P0-03 follow-up 2026-11-23: a new Linux race regression
`TestGCExecutionResumeHTTP502MetadataCannotReplayConfirmedDeletes`
proves that a metadata HTTP 502 during read-only GC resume preflight
does not change receipts, dispatch new source deletes, or release
the GC fence. After the mock provider recovers, only unattempted
keys are removed. This does NOT constitute live-provider recovery;
the real 106-source transaction remains blocked at 48 confirmed.

P0-03 real multifile 106-source GC (2026-11-23): the cloud
soft-delete run committed 24+24=48 source confirmations, then
failed closed on HTTP 502 during third-pass metadata GET.
The durable `gc-tx-3633b22b...json` is `blocked`, retaining
all 48 `confirmed` attempts, 0 new intents and `gc-active.json`
fence. `scripts/audit_interrupted_multifile_gc.py` independently
validated preserved real evidence against the external canonical
plan SHA-256 and both protected finals: **PASS / BLOCKED_REVIEW_REQUIRED**.
58 source IDs remain unconfirmed, no cloud Trash/quota proof exists,
and no replay/purge has been authorized. Twelve new unit tests PASS.
Next: fresh exact GET-only active/Trash/final review and fail-closed
recovery under a new controlled budget; do not replay unknown writes
or infer purged quota from local receipts.

P0-03 follow-up 2026-11-23: offline GC regression now also matches
**the two-file 34+72 source distribution** of the accepted 384 MiB
real-provider stock Transmission run. New Linux race test
`TestGCExecution106SourcesTwoFinalsFiveBoundedOfflinePasses` PASS:
5 durable passes (24+24+24+24+10), cold owner reopen, GC fence,
all 106 source deletions once, both protected final SHA-256 values
unchanged during cleanup and after cold reopen. Existing one-final
106-source race test also PASS. Python script suite 88 PASS.
**Neither scenario mutates the provider nor authorizes real GC.**

P0-03 follow-up 2026-11-23: a new race-tested local
`TestGCExecution106SourcesFiveBoundedOfflinePasses` verified
106 distinct source objects through five pass counts
24+24+24+24+10 with durable transaction and owner reopen
at each pass, strict no replay, persistent cleanup fence,
cold verified final and no source references. A separate
actual kernel FUSE test for incomplete GC RW denial/RO
final access now PASSes instead of being skipped. These
results establish local GC scalability to the real 384 MiB
source-count, not actual cloud deletion or quota reclamation.
The 106-object real v148 dry-run remains non-actionable.

P0-03 / 2026-11-23: ChunkFUSE current Go GC implementation:
`go vet .` and focused network-none Linux race tests
`TestGCExecution` (12.874s) / `TestCompletionGCPlan` (4.862s)
PASS. Crash/SIGKILL/lost-POST unknown outcomes, exact SDK
receipt recovery, bounded pass, stale plan, concurrent
dependency review and offline CLI approvals covered. All live
provider tests gated by explicit consent were SKIP. This is
**NOT** the live 106-source cleanup or quota-recovery gate.
Next: after the active 1 GiB live write test completes,
freshly revalidate protected two-file finals and all 106
current provider IDs/SHA, and only then execute independently
approved bounded soft-delete and purge transactions with
exact receipts. The dry-run inventory cannot authorize them.

P0-04 live 1 GiB real provider monitor hardened on 2026-11-23.
Use `python scripts/monitor_live_1gib_4mib.py --action
dist/fresh1gib-4mib-live-20261123-0aba11e510ad4e94/action.json`.
It validates the exact pinned owner/helper/wrapper/archived source,
live scope, transfer, memory and staging bounds, full owner final
evidence, cleaned SDK queue, independent SHA/cold FUSE and
controller teardown. Status IN_PROGRESS is never promoted to
PASS on Transmission progress alone. Live at 26.9%, 34 receipts,
one SDK pending, no OOM. Separate from the retained earlier
failed 1 GiB actor; no quarantined cloud POST is replayed.

P0-03 multifile real source GC dry-run plan (2026-11-23):
`scripts/prepare_multifile_gc_dryrun.py` selected exactly
106 owned 2 MiB source objects from the accepted 384 MiB
provider test, partitioned into five bounded groups:
24+24+24+24+10 = 222,298,112 bytes. Protected final IDs/SHA
excluded. A sealed one-use inventory, SHA-256
`5df095d36c0200a543f585407257c6377939e2320dac26ac6611fb8ef42decc0`,
is retained at `dist/fresh384-multifile-live-20261123-1d1a018923e34d00/gc-106-source-dryrun-plan.json`.
**NO cloud deletion or quarantine release**. A fresh real-provider
ID/size/SHA check, transactional receipts and safe bounded
soft-delete + quota-verified purge are the next acceptance gates.
Seven new negative unit tests, all 83 Python tests PASS.

P0-04 real 1 GiB new 4 MiB-chunk trial started on 2026-11-23.
Fresh `go-sberdisk-fresh1024-0aba11e510ad4e94` uses the
byte-identical `c2516a2` source archive that passed offline,
custom one-use live wrapper with **4 MiB blocks, 192 MiB staging,
196 MiB aggregate staging, 2 CPU/2 GiB RAM and a 24 GB
cumulative transfer budget**. All scoped cloud uploads target
`/_go_sberdisk_rwtest_v147large_0aba11e510ad4e94`.
The old 1 GiB failed actor and verified uncertain block remain
untouched; never replay a pending POST. Initial independent
monitor: Transmission 8.5%, 0 receipts, 0 pending, no OOM.
**IN PROGRESS**, not production-ready or provider-accepted.
Live pass requires full SHA, automatic final, original source
proofs, three cold FUSE read ranges, EROFS, no OOM and teardown.

P0-04 completed 2026-11-23: uninterrupted real SberDisk
multi-file 384 MiB (167,772,123 + 234,881,077 bytes) with
stock Transmission and native FUSE **PASS** in 3872.5s.
106 exact 2 MiB source objects and both independent full SHA
finals verified; six cold FUSE reads/EROFS, 108 owned receipts,
clean queue/pending/teardown, no OOM. Peak 362,409,984 bytes.
The 624,951,312-byte used-quota delta exactly matches final
plus sources. 106 sources remain pending explicit scoped GC;
dry-run review alone does not authorize deletion.

P0-04 offline 1 GiB/4 MiB block tier **PASS**:
1,073,741,787 final bytes, 587 source objects, full SHA,
three cold read-only ranges, 2730.60s and no OOM. Reported
peak memory exceeded the nominal 2 GiB cap by 245,760 bytes
— investigate resource headroom. This is OFFLINE, not the
missing uninterrupted 1 GiB real-provider acceptance.

New `scripts/audit_completed_large_tiers.py` independently
checks both retained successes, exact source/final ID/SHA/size,
the SDK journal's domain-separated path digest and the
GC review's different path-digest contract. 76 Python PASS.
Next: live 1 GiB under controlled resource and network limits,
then exact scoped garbage-collection and quota recovery for
the preserved multi-file source objects.

P0-04 / 2026-11-23: two-file real SberDisk stock tier
(160 MiB minus 37 bytes + 224 MiB plus 53 bytes) remains under
active observation. `scripts/monitor_live_multifile_stock.py`
can now check the pinned v148 actor and refuses to promote
callback/progress to acceptance without exact final, receipt,
cold FUSE and cleanup evidence. Python monitor regression
17 PASS; full Python suite 70 PASS. Do not run another
concurrent real upload while this live actor is finalizing.

P0-04 / 2026-11-23: uninterrupted real 512 MiB stock Transmission,
kernel FUSE and automatic 536870875-byte final passed with sealed
`98020da`. Full independent SHA-256, 172 source proofs, three cold
ranges, EROFS and clean teardown passed in 4192.95s. The original
failed v145 actor is retained. The uninterrupted 1 GiB tier remains
open. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#2026-11-23--uninterrupted-512-mib-transmission-on-real-sberdisk).

P0-04 offline recovery plan check PASS: exact block126 pending
generation5416 -> distinct generation5417 planned on an
isolated, networkless and credentialless clone. No plan APPLY.
The first local external verifier incorrectly compared the
raw manifest-file SHA with the canonical typed Go manifest SHA
and produced FAIL; a separate independent verifier proved both
contracts, the exact tree/budget/marker/queue identities and
unchanged cloned/original manifest. Original marker and 166
owned cloud blocks remain untouched. Plan digest:
`ccebb2a09ee84b61a484512a03bb60f6ec21b2f6fb4103c4d276b152b2e1c9df`.

P0-04 ACTUAL 512 MiB LIVE RESULT (2026-11-22) — **FAIL retained**.
`go-sberdisk-fresh512-3dcfc9c2f6e843c5` reached 100% in
stock Transmission but `unexpected_eof phase=response_headers
connection=reused` during multipart POST forced FUSE EIO.
No final was published; original `result.json` remains
`passed=false`. Memory peak 345,501,696/2 GiB, OOM false,
runtime exited, mount absent, credentials destroyed, snapshot
copied. 166 owned blocks, 1,997 local staged records totaling
201,211,904 bytes, one pending SHA-verified block 126 and SDK
marker, job registered/0 attempts, 765,460,480 bytes reserved
over 365 attempts in unchanged 12 GB budget. Independent
offline integrity check PASS. Separate one-use GET-only
provider review PASS (pending target `not_visible` four times;
existing control readback SHA twice); no POST or quarantine
release. The original failed run must remain preserved.
Mitigation on future binary: upload POSTs use fresh verified
TLS connections; do NOT replay the uncertain multipart.
Next gate: safely review/rotate the quarantined generation
on a disposable copy, preserve original actor, then a new
one-use full 512 MiB provider run. Even 100% displayed
torrent progress is not final provider SHA acceptance.

P0 performance follow-up (2026-11-22): bounded final-file
`ReadPublishedAt` GET implemented using strict signed/ID Range
(offset through offset+read length-1), rather than streaming
the rest of a potentially 512 MiB or 1 GiB file for every
tiny direct-I/O read. Verified on real SberDisk by a separate
no-mutation 256 MiB 3-range 32 KiB exact GET probe, with
immutable published ID/size recheck. Local TLS loopback,
full Linux ChunkFS+SDK, full Linux -race and vet PASS.
The revision-checked namespace LRU shares 32 KiB windows for small
published reads. One real cold 512-byte-request test passed in 34.03s
for 32 KiB, with one payload window and 64 hits across two descriptors.
The original files and receipt were retained. Per-read provider metadata
is still checked. Sustained concurrent live workloads remain open.

P0-04 new continuous 512 MiB live stock run (2026-11-22):
`go-sberdisk-fresh512-3dcfc9c2f6e843c5` uses a new one-use
v145 sandbox, separate Docker volume, pinned owner/test binary,
12 GB admission budget and 2 GiB cgroup. Started only after
the 256 MiB GC/purge/quota/cold-FUSE split-proof acceptance.
At first read-only monitor checkpoint: Transmission 45.2%,
11 confirmed cloud receipts, one current pending operation,
no OOM. **IN PROGRESS**, not a provider-final PASS.
The read-only monitor now validates all three strict size
profiles (256, 512, 1024 MiB); Python 63 PASS.

P0-03 FULL REAL 256 MiB SOURCE CLEANUP accepted (split evidence,
2026-11-22): all 69 IDs permanently purged in 24+24+21 passes,
provider quota returned 144,703,488 bytes, GET-only terminal recovery
PASS. The original purge controller returned FAIL because its cold
FUSE test used default 512-byte dd requests. Another isolated clone
using `dd bs=32768` passed 3 range SHA proofs, EROFS, unmount and
preserved final SHA/manifest. Read-only composite audit
`combined_acceptance_passed=true`, while original `passed=false`
is retained. Next release gates: uninterrupted real 512 MiB and
1 GiB Transmission, plus optimize 512-byte FUSE read amplification.

P0-03 independent 69-source PURGE verifier (2026-11-22):
`scripts/audit_purge_receipt_chain.py` validates the exact dry-run
and protected final, all 3 bounded purge receipts, no replay or
unapproved cloud operations, quota-before/after delta and cold FUSE
terminal proof. Eight synthetic tests and 52 Python tests PASS;
targeted Go purge race tests PASS. The separate real permanent purge
was running at that checkpoint; the full acceptance is recorded
above. The verifier makes NO provider calls and cannot substitute
for SDK quota evidence.

P0-03 / 2026-11-22: real 256 MiB accepted Transmission final
retained after 69 exact source blocks were soft-deleted in
three bounded passes (24+24+21); independent provider GET-only
trash review PASS. Canonical purge dry-run
`7a058405c8dc8428ea195056a06412bd756d8e7d4e2e48eafa94b9f5206d0d52`
was retained and was not executed in that soft-delete test.
The separate purge has since completed (composite PASS above).
Local read-only GC receipt auditor PASS; Python 44 PASS
at this earlier checkpoint. That cleanup gate is now accepted
using the separate exact quota and cold FUSE evidence above.

P0-04 fresh real 256 MiB, 2026-11-22. `b551737` stock Transmission and
kernel FUSE finished in 1746.09s. Automatic 268435419-byte final, original
full SHA, 69 exact source proofs and three cold FUSE ranges passed.
Ledger 1680479744/6GB/629, final verified with staging and SDK pending at
zero. Mount absent, runtime exited, no OOM. Sealed root/rclone/FUSE
race/vet/build PASS. The 512 MiB and 1 GiB uninterrupted gates and larger
cleanup remain open. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#2026-11-22--uninterrupted-256-mib-stock-transmission-on-real-sberdisk).

P0-04 incident review 2026-11-22: independent verified-TLS,
GET-only metadata inspection of old 27.0%-failed 1 GiB sandbox
returned `not_visible` for exact pending block (v2 journal,
2,097,152 expected bytes, source digest absent). Pending/journal
and source cloud objects are preserved; **not** safe to replay
session POST, clear quarantine, or purge any old sources.
A separate `ba2ca21` fresh run stopped at 50.8% during a session TLS
handshake EOF, with 269 receipts, one pending SDK marker and no final.
A bounded direct TLS redial now covers EOF before HTTP dispatch. SDK
and ChunkFS race tests and vet pass. Fresh end-to-end live acceptance
remains open. The failed scope is retained with its original ledger.
Retained incident review: `dist/uncertain-session-review-v147/result.json`.
Do not count this read-only observation as completed recovery.

P0-04 fresh live 1 GiB incident / 2026-11-22: an isolated stock
Transmission run ended FAIL at 27.0% after a reused upload
connection lost the session POST response headers (unexpected EOF).
Retained manifest: Pending block 24; 61 confirmed source receipts,
one v2 pending journal, no final, 272,629,760 metered bytes and
no OOM. This is an uncertain provider mutation: never replay
the session POST or remove the scoped source without review.
SDK idle upload connections are now evicted before each new
non-idempotent session POST. The offline TLS regression and
SDK race test PASS; a **new** live run, full SHA/cold FUSE and
large-source GC are not yet accepted. See
`docs/ORDINARY_LARGE_FILE_TIER.md`.

P0-04 fresh live 1 GiB (2026-11-22): a new one-use v147 real-provider
stock Transmission -> kernel FUSE run was started from the sealed
`fb68e46` source archive after a verified-TLS profile preflight.
That run is now **FAILED at 27.0%** due to an uncertain upload
session response EOF; 24 GB budget and OOM gates were respected.
No final SHA, automatic finalization, cold FUSE or GC/purge
acceptance is claimed. Evidence and exact action are
retained privately under `dist/fresh1gib-live-20261122-*/`.
For safe read-only monitoring:
`python scripts/monitor_live_large_stock.py --action dist/fresh1gib-live-20261122-<nonce>/action.json`.
No token is read by this monitor; sources and existing finals are not
deleted. Do not repeat the test in the same namespace on an uncertain
cloud failure.

P0-04 3 GiB OFFLINE prototype (2026-11-22): sealed full stock
Transmission+kernel-FUSE acceptance PASS in 6004.08s (3,221,225,435
bytes), automatic final, independent full final/source SHA, three
cold FUSE ranges, 2253 source objects, no staged/pending state,
no OOM kill. The experiment explicitly overrode 3 GiB and 6144
record ceilings, allowed 768 MiB staging, and reached the 2 GiB
memory limit. Does NOT close the unmodified-code/live-provider
3 GiB production gate. See `docs/ORDINARY_LARGE_FILE_TIER.md`.

P0-04 long review observability (2026-11-22): future single-file
large-stock runs stream exact `plan-completion-gc` subprocess output
into private `retained-plan.log` from the beginning, log start/end
and 30s heartbeats, and preserve the failure/cancellation evidence
with the existing opt-in persistent workspace. Focused -race tests
PASS. The already active sealed 3 GiB offline run does NOT use the
new code. This does not satisfy final offline acceptance.

P0-04 recovered large-final acceptance checkpoint (2026-11-22):
the 1,073,741,787-byte real-provider final passed independent complete
signed-range GET and original SHA-256 from a nil writer (566.88s),
then separate cold read-only kernel FUSE with three exact 32 KiB seed
ranges, EROFS, clean unmount and no OOM (36.72s). The historical
publication-controller FAIL is retained, its 862 original receipts remain,
one final receipt was added, and no large-source GC/purge was attempted.
Neither fresh uninterrupted 1 GiB stock nor all production gates are
accepted. See `docs/ORDINARY_LARGE_FILE_TIER.md`.

P0-04 retained 1 GiB publication posthoc check (2026-11-22):
`scripts/verify_large_publication_evidence.py` read-only validation of
old source manifests/seal, completed final manifest/queue, 862 exact
old source receipts, one new receipt, no pending/staging, budget and
independent unmount evidence PASS. All 27 Python tests PASS including
7 new fail-closed fixtures. The historical controller `passed=false`
remains unchanged. This is **NOT** an independent full provider GET
or continuous-from-empty 1 GiB acceptance.

P0-04 controller observation (2026-11-22): mountpoint exit 32 means an
existing unmounted directory; exit 1 for a removed path requires an
independent successful absence probe. A reusable guarded classifier and
six offline unit tests were added, and the local ignored 1 GiB test driver
now records both raw codes. The previously failed report is unchanged and
continuous provider acceptance is NOT implied.

P0-04 checkpoint (2026-11-22). Stock Transmission on the real provider
completed and sealed the 1 GiB source. A signed source GET timed out
before the first final upload, preserving 862 receipts, 2048 staged
records and the cumulative ledger. Source reads during finalization can
now retry one signed timeout through the same admission policy. The
sealed `cc17add` root, rclone and ChunkFUSE race and vet passed in
1269.01s, including 404 named FUSE passes and 79 opt-in skips. Fresh
uninterrupted provider acceptance and the full lifecycle remain open.

P0-03 checkpoint (2026-11-22). The private version 2 observation report
verified all 5225 source objects and the 3 GiB final on a retained
offline disk. A separate exact-SHA execution attempt refused the report
with state and queue hashes preserved. The next cleanup gate is bounded
source-GC execution and recovery across successive passes while retaining
exact final ownership, active references and per-object attempts.
[Disk evidence](docs/ORDINARY_LARGE_FILE_TIER.md#first-3-gib-disk-backed-stock-prototype).

The manual source-GC CLI now persists a bound of 1 to 64 delete attempts
per pass. Clean pauses retain the namespace fence. Race checks proved
that resume keeps the original bound, refuses an increase and keeps an
uncertain delete behind GET-only recovery. The actual offline CLI removed
five sources in passes of two, two and one. The larger live cleanup,
per-pass proof costs, and equivalent bounded purge remain open.

P1-05 formatting checkpoint (2026-11-22): the three previously
non-gofmt ChunkFUSE `testdata/*.go` helpers are formatted and the CI
formatting gate covers them alongside the module root. This does not
close P1-05 or imply a GitHub-hosted CI pass.

P1-05 CI checkpoint (2026-11-22): separate ChunkFUSE offline CI job
now covers formatting, race tests, vet, Linux owner build, and required
non-skipped diagnostic tests. All jobs pin Go 1.26.10 and use Node24
compatible checkout/setup-go v6, read-only workflow permissions and no
persisted checkout credentials. Local Linux ChunkFUSE focused race/vet
PASS; hosted CI, FUSE device, real provider, packaging and install/rollback
gates remain unaccepted.

P0-04 harness observation (2026-11-22): single-file stock acceptance now
uses bounded (3-second) retry only for a temporarily missing source manifest
at the completion callback and final review. Ambiguous/corrupt manifests
still fail closed, with no owner or provider behavior change. Focused offline
tests cover delayed publication, ambiguity and timeout. This does **not**
resolve the earlier failed provider actor or the full P0-04 release gate.

P0-04 test-harness safeguard (2026-11-22): Linux offline stock profiles now
support opt-in private failure artifact retention via
`SBERDISK_LARGE_STOCK_ARTIFACT_PARENT`, including multi-file cases. It prevents
future failed multi-hour tests from erasing `state/`, `queue/`, `journal/`
and owner diagnostics when the parent is hosted on durable storage.
A deliberate subprocess FAIL retained its artifact in both Linux and Windows
focused tests. This does not resolve the earlier 3 GiB review failure or
close P0-04; see `docs/ORDINARY_LARGE_FILE_TIER.md` for use and limitations.

P0-04 checkpoint (2026-11-21). Two unresolved immutable generations can
be retained while the next key is planned from acknowledged staging. A
real-scope copy passed the local CLI rotation with a size-bound SDK marker
from before the body hash. The earlier provider proof stopped at the test
guard before its session POST. Its state and charged reservation are retained.
The new immutable block passed on the real provider, with separate full
SHA-256 and ID checks. A cold nil-writer kernel mount verified 544 torrent
pieces and EROFS. Stock resumed and stopped at 83.7% on an upload-session
connection failure. A separate real GET found the pending object and final
path absent, with all local bytes and the ledger preserved. One bounded
pre-HTTP dial retry passed offline with one POST and live with one GET.
The next stock run reported 100% and issued its completion callback, then
stopped before publication on HTTP 502 during source upload-session creation.
Independent GET confirmed the exact pending object and final path were absent.
Cold kernel read-only verification retained all previously verified pieces
and passed 694 of 1024 pieces and EROFS with the same blocked job and markers.
The next stock resume reported seeding without invoking completion. A copy
of its stopped volume matched all 1366 original input files and its ledger.
The staged finalizer now verifies and streams large ordinary sources from
their durable local records and existing cloud blocks. Offline stock/kernel
256 MiB and the lost-response recovery test passed. A separate real mount
blocked the incomplete source before any new upload, with journal intact.
Direct staged stock publication at 112 MiB passed on the real provider.
The independent check verified the full final, ten source IDs and hashes,
and cold kernel read-only access. Healthy uninterrupted 256 MiB and
512 MiB provider runs remain open.
[Staged publication evidence](docs/ORDINARY_LARGE_FILE_TIER.md#real-staged-publication-at-112-mib).
The retained 256 MiB stock test with a full recheck wrote missing pieces
and stopped at 92.6% on its local webseed allowance. It kept 50 receipts,
the previous four uncertain markers and the 511705088/6 GB ledger in 244
operations. All owned helpers exited and the mount was absent.
[Recheck evidence](docs/ORDINARY_LARGE_FILE_TIER.md#fully-verify-existing-files-in-a-fresh-transmission-profile).
The saved profile reached 100% and queued publication. The test controller
stopped early because it checked the hook directory as a regular file.
The archived state keeps the original pending job, 58 receipts, four
uncertain markers and the 583008256/6 GB ledger in 278 operations.
The separate owner published and verified the retained 256 MiB final
from that job, preserving all 58 sources and four uncertain markers.
A fresh 256 MiB stock run stopped at the controller timeout with a
matching final upload receipt and unverified readback.
The retained final passed independent whole-file SHA-256 in 32 ranges
and cold kernel reads with EROFS. The fresh run's GET-only full stream
stopped on EOF with every non-budget file intact. A separate metered
range recovery passed on all 268435419 bytes, cleared the local stage
after SHA-256 verification and preserved the original SDK receipts.
Cold kernel reads and EROFS passed. The original continuous test
remains failed. Another fresh 256 MiB stock test stopped at 99.1% on a
multipart TLS handshake timeout, before the completion callback. A
separate GET audit matched the control source, found neither the pending
object nor final, and kept both pending markers and the cumulative ledger.
The upload handshake allowance is now 30 seconds. A new 4 KiB real
upload with a controlled 11-second handshake delay and independent
bounded readback passed. Continuous large-file acceptance remains open.
[Timeout evidence](docs/ORDINARY_LARGE_FILE_TIER.md#fresh-256-mib-multipart-tls-timeout).
The fresh 30-second build reported 100% in Transmission and then
stopped on an upload-session TLS timeout, with the callback still at
its local barrier and no final. The separate real GET-only audit
preserved the original intent and matched all local evidence.
The direct upload transport can redial once before HTTP after a TLS
handshake timeout. A 4 KiB real canary with a forced first-handshake
timeout passed with a verified second connection and exact readback.
[Session timeout evidence](docs/ORDINARY_LARGE_FILE_TIER.md#fresh-256-mib-upload-session-tls-timeout).
The next real 256 MiB run reached stock seeding and enqueued the job.
The worker blocked after three unsuccessful verification attempts
before any final intent. The host matched all staged data and receipts.
A separate real GET audit confirmed all 1024 pieces and the full SHA-256
along the original verification path. Continuous publication acceptance is open.
The reviewed continuation published its first final, verified all
268435419 bytes with exact signed ranges, and completed the queue with
the original 77 receipts and one new final receipt.
The independent review read the complete final and stopped on source
GET EOF. The block reader now repeats that GET at most once with a new
ledger reservation. The subsequent review retains the spent payload.
It matched the final and all 77 sources against original provider IDs
and full hashes. A separate cold-only mount passed three 32 KiB ranges
and EROFS with the same final and cumulative ledger.
[Verification stop evidence](docs/ORDINARY_LARGE_FILE_TIER.md#fresh-256-mib-verification-stop-after-callback).
The normal owner subsequently completed the original saved job through
two metadata admissions, with zero payload and the same SDK receipts.
Large-final verification now requests closed byte intervals and checks
each HTTP 206 response and EOF. Three exact signed ranges on the
retained 112 MiB final passed on SberDisk with original seed bytes
and unchanged identity.
[Range evidence](docs/ORDINARY_LARGE_FILE_TIER.md#exact-http-range-boundaries).
The 112 MiB exact-plan GC and purge confirmed all ten test chunks.
Available quota increased by exactly 20971520 bytes. Cold kernel
reads and EROFS passed on the final-only state.
[Cleanup evidence](docs/ORDINARY_LARGE_FILE_TIER.md#112-mib-final-after-exact-source-purge).
[Latest evidence](docs/ORDINARY_LARGE_FILE_TIER.md#fresh-256-mib-stock-timeout-with-a-confirmed-final-receipt).
[Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#local-rotation-of-an-unresolved-block-generation).

P0-04 second size tier (2026-11-19). Ordinary publication accepts an
explicit 256 MiB file cap and a 6 GB cumulative ledger. Stock Transmission,
production CLI and kernel FUSE verified a 268435419-byte file offline with
2 MiB blocks in 689.37s. Independent full final, 417 source objects, cold
ranges and EROFS passed. Peak sampled namespace state was 34131968 bytes.
The first real run stopped on HTTP 502 at 74.9% with a confirmed SDK
receipt and one Volume pending block. Separate GET-only recovery of that
2 MiB block passed, preserving the failed run and original ledger. The
second real run verified the complete torrent and retained 344 sources.
The queue blocked at its 30-minute pass boundary with zero final intents.
A separate continuation published the first final in 555.19s. Independent
GET verified all 268435419 final bytes and 344 original source IDs and SHA
values. Fresh cold RO ranges and EROFS passed. The queue now gives
verification and publication separate pass deadlines. The third stock run
reached 75.6% and stopped on an application EIO. Its staging
and 202 source receipts have been checked. A separate cold kernel read
verified 775 of 1024 torrent pieces and kept all original evidence except
for the cumulative GET ledger. The full healthy live run, larger tiers and
endurance remain open.
[Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#second-tier).

The offline 512 MiB stock/kernel case verified the full 536870875-byte
final, 649 sources and cold ranges in 1194.71s. Its estimated application
payload including review was 8527085495 bytes. The first live run stopped
at 20.4% on a session response EOF and retained the unconfirmed intent.
Live acceptance of the new tier is open. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#first-512-mib-provider-run).

P0-02 ordinary confirmed-receipt checkpoint (2026-11-19). A fresh real
SIGKILL run passed in 130.72s with the original receipt and reconstructed
residual `pending3`. GET-only recovery completed the job, verified the same
provider ID and 16507-byte final, cleared the marker and made zero new uploads.
The separate real pre-SDK first-byte cut passed in 131.87s. The original
final ID, revision and bytes matched before and after SIGKILL. The unresolved
job stays blocked with its original pending record and no upload replay.
[Evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md#first-byte-of-the-multipart-response).

Real ordinary session/mid-body checkpoint (2026-11-19). Both actual SIGKILL
cuts retained source bytes and durable unresolved state with zero final
replays. Exact session and partial-body transport evidence, full fresh
kernel reads and independent empty output listing passed. Recovery of a
provider-side unresolved operation and the ordinary pre-SDK applied reply
cut remain open. [Report](docs/ORDINARY_PUBLICATION_RECOVERY.md).

Real ordinary post-multipart crash checkpoint (2026-11-19). At the
post-success visibility GET, actual SIGKILL and independent read before
and after restart proved the same 16507-byte final and preserved pending
ownership. The nil-writer owner read sources, kept the job blocked and
issued no new upload. Session creation, mid-body and pre-SDK-response
loss need separate coverage. [Evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md).

P0-04 first size tier (2026-11-19). The first run used an explicit 128 MiB
per-file limit and a 2 GB cumulative ledger ceiling. Stock/actual CLI/kernel
offline publication of 117440549 bytes, full independent review and cold
RO ranges passed. Real provider PASS1193.26s. The GET plan verified the final
and 92 source IDs. Quota increased by 310378533 used bytes. Peak memory
154816512, sampled state 16883712, ledger 1358954607/2GB/671. Sources retained.
Larger size tiers, interruption and endurance remain open.
[Limits and validation](docs/ORDINARY_LARGE_FILE_TIER.md).

Latest P0-01/03 evidence (2026-11-19). The separately approved ordinary
stock test cleanup passed on the real provider in 235.03s. All four exact
sources were GC'd and purged, yielding 262144 bytes of quota. The three
original final IDs and hashes, plus cold final-only kernel RO reads, passed.
Separate completed recovery CLI repeats passed in 118.41s with evidence
unchanged apart from the cumulative ledger (4595323/20M/211).
Six actual ordinary-layout SIGKILL boundaries also passed on real API in
459.88s. Five jobs completed, one blocked before upload and no uncertain
POST was repeated. Real HTTP session/body/lost-reply recovery and larger
file tiers remain open.
[Evidence and remaining limits](docs/ORDINARY_PUBLICATION_RECOVERY.md).

Latest P0-01 integration (2026-11-19): new CLI namespaces default to namespace3/
files with original torrent paths and queue publication fences. Whole-list
collision preflight and owner-context GC/purge proof implemented. Full root619/
rclone57/chunkfuse356 race passes; all vet/CLI builds PASS. Final focused stock
full-lifecycle + retained preparation race24.455s PASS. Real actual-CLI stock
preparation PASS225.82s, three finals/four retained sources; independent normal
RO rclone listing/all184021 bytes PASS54.28s. Ledger1784660/20M/48 plus separate
external read reservation1M; main39498671/75M/1479 unchanged. No live delete/
purge; exact four-source continuation prepared, auto-review requires scoped
consent. New-layout real cleanup/fault/endurance and full production remain
open. [Contract/evidence/upgrade](docs/ORDINARY_PUBLICATION_NAMESPACE.md).

Earlier P0-01 foundation (2026-11-18): immutable Volume manifest2 ordinary
route, caller-bound SDK publication/full/range/recovery/pruning proof and
shared budget/network/cache wrappers implemented. Actual old CLI rejects
before final intent. Real two4096-byte/same-basename/different-folder finals
PASS49.78s; separate nil-writer source/final ID/SHA/Range/tree PASS23.45s,
original non-budget bytes preserved. New57378/1M/24 ledger, main39498671/75M/
1479 unchanged, pending0/no deletes. Root619/rclone57 race/vet pass;
final chunkfuse race339/51skips PASS620.343s, vet/currentCLI build pass.
[full validation/scope](docs/ORDINARY_PUBLICATION_VOLUME.md). Next namespace3
layout/producer fence, sealed original torrent routes, whole-list collision
preflight, completion/GC integration and fresh stock/FUSE/normal-reader proof.
This primitive does not complete P0-01 or the required default new layout.

Earlier P0-01 prerequisite (2026-11-18): caller-bound SDK pending3/receipt2
persists owner context before POST/success; exact local inspection rejects
foreign/legacy adoption and unknown outcomes retain quarantine. Fresh real
4-KiB ordinary SDK upload/read PASS30.78s; previous test failures and separate
GET-only reviews retained. Main volume/39498671/75M/1479 ledger unchanged.
Root601/rclone57 race/vet and final focused SDK race1.135s/vet pass. Test
terminal/budget-close race fixed, focused stock cold scenarios PASS40.819s;
final full chunkfuse race334/49skips PASS558.283s, vet/CLI build pass. Limits in
[protocol report](docs/SDK_UPLOAD_OWNER_CONTEXT.md). Next immutable Volume
route/manifest fencing, adapter ownership, namespace layout/producer fencing,
completion+GC routes and fresh real stock/ordinary output proof. P0-01 and
production remain open; do not implicitly migrate the consumed main scope.

Earlier P0-03 checkpoint (2026-11-18): fresh retired-aware actualCLI/stock full
lifecycle PASS553.35s, file1048559/16logical/17owned sources, all17GC+purge
confirmed, quota+1114112/net-1048559, nilwriter/cold13/EROFS. Elevenoldfinals/
4Trash/2refs preserved; host69queue/69SDK/26state byte-identical, pending0.
No intermediate recovery/replay; original failures retained. Exact25→75M
local rotation preserves spend/oldauthority; actualsources33/80, jobs8spent,
sixhistory. Latest39498671/75M/1479,noreset. Runtimeexited/mountabsent/JWT
discarded. Focusedrace91.394s/vet/helper pass; production unchanged sincefull332.
Next P0 code: ordinary physical publication per
[route/format/fencing contract](docs/ORDINARY_PUBLICATION_PLAN.md), then wider
multifile/size/fault/endurance gates. Full P0-01/03 and production remain open.
[Real scope and limits](docs/TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md).

Earlier P0-03 checkpoint (2026-11-18): exact local capacity rotation preserved
old authority/spend; real production-CLI retained completed-job owner GC/purge/
FD/nil-writer/cold12/EROFS PASS386.07s. Ten confirmed source GC+purges,
quota+655360, elevenfinals/4oldTrash/2refs retained, pending0. Host63queue/
39SDK/26nonselectedstate hashes match, oldprefix/fivehistory preserved, no
new source uploads. Samehelper/CLIterminal,mountabsent,runtimeexited/OOMfalse/
JWTdiscarded. Original stock actor remainsFAIL. Test originalSHA overlap guard
hardened; separate original protectedfinal/source GET audit PASS46.81s without
writer replay. Latest20226705/25M/1054,noreset; jobs7/sources16 caps spent.
Finalfocusedrace13.853s/vet/helper pass; production unchanged fromfull332
baseline. Next fresh bounded retired-aware larger/multifile lifecycle,
ordinary layout and broader fault/endurance; P0-03/production remain open.
[Evidence and limits](docs/TORRENT_COMPLETION_RETAINED_CLEANUP.md).

Earlier P0-03 checkpoint (2026-11-18): source-GC over-capacity now emits one
aggregate required/max warning per job/owner, without private paths/IDs.
Deterministic current+Retired/refusal/no-traffic/restart/privacy race checks
PASS77.869s+vet; full chunkfuse race332passes/47skips PASS711.023s, vet/build.
Real old-policy nil-writer diagnostic PASS28.06s; sixadmissions
and evidence preserved, no mutation. Latest11838209/25M/765. Exact local
nextplan keepsjobs7/25M, sources15→16, currentledger/history bound; PREPARED
ONLY, NOT APPLIED. Next separate retained-job owner cleanup, then fresh bounded
retired-aware healthy lifecycle. Production/full P0-03 remain open.
[Evidence and limits](docs/TORRENT_COMPLETION_CAPACITY_DIAGNOSTICS.md).

Earlier P0-03 checkpoint (2026-11-18): new524305-byte/nine-block real stock
production-CLI final completed, but nine current+one Retired source exceeded
exact nine-source cleanup cap. Safe refusal: no new admission/GC/purge attempt;
full actor FAIL523.20s after controlled own-client stop. Old61queue/29SDK/
24state bytes unchanged. Runtime expired/OOMfalse/JWTdiscarded, pre-exit
mountabsence unproven. Separate writer-free actualCLI GET ten-source/final
review PASS49.83s, evidenceexceptbudget identical. Latest11813633/25M/746,
no reset; policies7jobs/15sources have6admissions, current job needs10sources.
Next exact local capacity review + retained cleanup, then fresh bounded
retired-aware full lifecycle and clear capacity-refusal diagnostics. Focused
offline race69.805s/vet/helper pass; production unchanged. P0-03 remains open.
[Evidence and limits](docs/TORRENT_COMPLETION_MULTICHUNK_CAPACITY.md).

Earlier P0-03 checkpoint (2026-11-18): separate EOF-fixed real stock A/B
admitted-purge progress/full automatic final/GC/purge/nil-writer cold11/EROFS
PASS155.08s. Two new64-KiB sources confirmed GC+purge; eight old finals/4Trash/
2refs preserved. Independent host45 queue/21 SDK/20 state byte-identical;
old admissions/history preserved, policies6 spent, SDKpending0. Latest ledger
8,180,061/10M/654 operations without reset. Runtime exited/OOM=false/JWT
discarded. Only test gate changed after full SDK baseline; focused race55.277s,
vet/helper pass. Previous failures retained. Next bounded multi-job/size/fault/
endurance gates; P0-03 and production remain open.
[Evidence and limits](docs/TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md).

Earlier P0-03 checkpoint (2026-11-18): fresh-name actor failed before mutation
on observed metadata pre-response EOF; no upload/delete/purge or reservation.
SDK GET now retries one EOF sharing its bounded timeout retry, never POST or
returned bodies. Full root588/chunkfuse326/rclone57 named race tests pass;
chunkfuse626.614s, all vet/build pass. Synthetic pre-request EOF plus real
verified-TLS GET-only canary PASS6.28s; readonly volume/ledger unchanged.
Current ledger6,996,616/10M,494 operations; policies6 have four admissions/two
unused slots. Next new reviewed concurrent actor with patched SDK, preserving
consumed attempts/evidence. P0-03 and production remain open.
[Scope and evidence](docs/SDK_GET_EOF_RETRY.md).

Earlier P0-03 checkpoint (2026-11-18): real stock B download/fsync/cloud SHA/
origin/callback during A admitted purge with zero attempts PASS. Whole actor
FAILED133.73s after both new purge POSTs were confirmed; B terminal final/quota
proof stopped, original cause unknown (missing non-provider diagnostic).
Separate exact GET-only recovery PASS37.09s, then independent nil-writer
SDK/cold9/old6 finals/4Trash/2refs audit PASS56.56s; all evidence unchanged.
Host31 old queue/13 SDK/16 state hashes match. Latest ledger6,996,616/10,000,000,
483 attempts, no reset; four-job policies spent, all new sources purge-complete.
Safe classification/result-stage logging and synthetic post-confirmed EOF/
no-replay recovery regression pass; full chunkfuse race/vet/build324 named tests
PASS610.175s. Original failure stays retained; fresh healthy concurrent scope,
broader fairness/fault/endurance/production remain open.
[Evidence and limits](docs/TORRENT_COMPLETION_PURGE_STOCK_PROGRESS.md).

Earlier P0-03 checkpoint (2026-11-18): approved cumulative rotation applied
locally without resetting4,911,612 bytes/239 attempts. Real normal-TLS actual
production CLI uninterrupted future stock/final/GC/permanent-purge/quota/cold7
PASS140.29s. Exactly one new64-KiB source purged; available+65536 during purge,
net cycle-4096 for the new ordinary final. Six finals/two active refs/four old
Trash retained. Host23 old queue/9 SDK records byte-identical. Separate fresh
completed GC/purge GET-only CLI repeat PASS57.09s, all evidence unchanged.
Latest ledger5,829,555/6,000,000,334 attempts; policies spent at2 lifetime jobs,
no reset/replay. All runtimes terminal/exited/OOM=false/JWT discarded. User
authorizes necessary payload increases without repeated consent. Broader
purge/client fairness, real fault/endurance and production remain open.
[Evidence and limits](docs/TORRENT_COMPLETION_ROTATED_STOCK.md).

Earlier P0-03 checkpoint (2026-11-18): shared post-rotation stock future
production-mount/final/GC/purge/quota/completed-repeat/cold kernel scenario
PASS13.67s offline, race/vet/helper build pass. Original metadata, earlier
finals/source/foreign Trash preserved. Real normal-TLS actual-CLI GET-only
auth/root/quota preflight PASS23.84s with all original files and ledger
unchanged. User now authorizes necessary payload increases without repeated
consent; next apply exact bounded6M local rotation and run the prepared new
actual-CLI lifecycle. Real full cycle and production remain unaccepted.
[Evidence and limits](docs/TORRENT_COMPLETION_ROTATED_STOCK.md).

Earlier P0-03 checkpoint (2026-11-18): explicit local lifecycle policy rotation
preserves original cumulative admissions/spend/attempts and historical tx
authority. Format2 sealed history, strict capability2, exact plan/evidence CAS,
locks and local roll-forward pass full chunkfuse race/vet/build321 named tests
(572.889s), including actual CLI/six owned SIGKILL checks; root race/vet581
named tests passes. Actual local CLI plan on the retained volume with network
off/no credentials preserves all original file bytes; not applied. Real
resource expansion/new uninterrupted future
cycle remains gated by the existing traffic ceiling, not by another per-target
deletion approval. P0-03 remains IN_PROGRESS; production remains unaccepted.
[Contract/validation](docs/TORRENT_COMPLETION_POLICY_ROTATION.md).


Earlier P0-03 checkpoint (2026-11-18): separate bounded scoped owner purge
policy/ledger now follows completed dynamically owned GC, with durable lifetime
limits and no unknown POST replay. Full chunkfuse race/vet PASS292 named tests;
offline future stock/final/GC/purge/cold plus actual owned SIGKILL passed.
Real actual production CLI mounted purge/independent final-ID/SHA/absence/
+65536-byte quota/cold RO/completed nil-writer proof PASS106.14s. One purge
policy consumed; four old Trash IDs, five finals and two active refs retained.
Latest root26cb ledger4,911,612/5,000,000 (88,388 left), no reset. Next:
uninterrupted new real future lifecycle, policy rotation, broader fairness/
endurance/fault acceptance; P0-03 remains IN_PROGRESS, production unaccepted.
[Contract/evidence](docs/TORRENT_COMPLETION_OWNER_PURGE.md).


Earlier P0-03 checkpoint (2026-11-18): bounded version3 automatic soft-delete
now handles future completed jobs with durable upload provenance, fresh exact
ID/SHA/dependency proofs and persistent cumulative admission limits. Full
chunkfuse race/vet PASS265 named tests; real stock/final/one64-KiB GC/cold6
files PASS53.74s, independent nil-writer completed repeat PASS12.46s, whole
proof unchanged. One-job policy is spent; latest original root26cb ledger
4,743,676/5,000,000 (256,324 left), no reset. Next: automatic owned purge,
lifetime policy rotation and broader fairness/endurance; P0-03 remains
IN_PROGRESS and production is unaccepted. [Contract/evidence](docs/TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md).


Earlier P0-03 checkpoint (2026-11-18): new immutable source uploads persist
private ID/size/SHA origin before pending release; historical chunks remain
unowned. Full root/chunkfuse race+vet and real SDK/kernel/source-SHA/cold RO
canary PASS26.82s. Same root26cb ledger4,068,135/5,000,000, no reset.
This is the prerequisite for bounded dynamic cleanup, not its implementation;
next: consume these receipts with bounded persisted policy/admission and retain
all existing final/reference/quarantine proofs. Automatic purge and production
remain open. [Contract/evidence](docs/TORRENT_OWNED_SOURCE_PROVENANCE.md).


Аудит: 16.11.2026, исходная проверенная контрольная точка `0d644fb`
(после v125). v124 из задания — предыдущий этап; v125 уже подтвердил
штатную native FUSE замену и cold RO чтение обеих версий. Это номера
экспериментов, **не версии продукта**. Проект остаётся experimental pre-v1.
Действующих TODO/backlog-файлов в tracked source до этого аудита не найдено;
исторический IMPLEMENTATION_PLAN сохраняется и не становится новым backlog.

Приоритеты и ID из задания сохранены: **5 P0, 5 P1, 2 P2**.
Составные задачи не закрываются по одному успешному подэтапу.

18.11.2026 пользователь расширил цель: полный real-API RW и «удаляй всё,
что требуется по логике проверок». Необходимые удаления/purge собственных
disposable test objects выполняются по новым точным bounded планам без нового
вопроса о каждом наборе ID. Проверки ownership/refs/finals, сохранение uncertain
evidence, запрет unknown POST replay и прежние size/traffic caps сохраняются.

## Правила доказательств

- `IMPLEMENTED`: возможность существует в указанном исходнике.
- `OFFLINE_TESTED`: конкретный тест прошёл; mock не считается облаком.
- `LIVE_TESTED`: конкретный ограниченный сценарий прошёл на реальном API.
- `PRODUCTION_ACCEPTED`: выполнен весь DoD задачи и эксплуатационная приёмка.
  Сейчас ни одна из 12 составных задач этого уровня не достигла.
- `TODO`, `IN_PROGRESS`, `BLOCKED`, `DONE` — состояние работы, отдельное
  от уровня доказательств. `partial` в таблице не означает общий PASS.
- Старые отчёты — исторические доказательства строго своего сценария.
  Новые изменения требуют новых регрессий и соответствующей live-проверки.

## Что уже работает и чего не хватает

Доказаны: произвольные блочные записи/sparse/truncate, ограниченный stage,
повторное чтение, отдельные реальные FUSE/Transmission сценарии, SIGKILL
клиента с recheck/resume 8 МиБ, независимая публикация >33 МиБ, batch из
двух финалов, JWT renewal через существующий Windows SSO и mTLS watcher.
SDK и основной rclone RO backend работоспособны; opt-in native Update
с backup прошёл CLI и штатный FUSE путь. Это не означает общей RW готовности.

Малый непрерывный сценарий Transmission → final → GC → purge → cold
прошёл на реальном API через штатный CLI. Тест подтвердил возврат
65 536 байт за один исходный блок и сохранение финала размером 4 КиБ.
Непрерывный тест 512 МиБ на VPS подтвердил полный SHA-256 финала,
507 исходных объектов, холодное чтение и `EROFS`. Отдельное
продолжение подтвердило возврат 1 063 256 064 байт квоты после purge
тех же 507 источников. [512 МиБ](docs/VPS_KERNEL_PREFLIGHT.md#2026-11-28-fresh-native-512-mib-stock-and-independent-rclone-pass)
и [purge](docs/VPS_KERNEL_PREFLIGHT.md#2026-11-28-large-retained-reclamation-and-post-purge-final-proven).

Явные режимы ordinary layout допускают до 3 ГиБ на файл и до 64 ГБ
на cumulative ledger. Каждый реальный запуск получает собственные
лимиты и сохраняет историю расхода. Приёмка непрерывного полного
цикла 1 ГиБ, повторной смешанной нагрузки и производственная
приёмка очистки остаются открытыми.

Реализовано, но не принято полностью: GC/RecoverGC, streaming finalizer,
resource budgets, browser bootstrap/MFA fallback, selective trash purge,
systemd/CI/packaging. Новый automatic completion queue и seal открытых FD
прошли offline и малый live тест; шесть queue process-crash границ также
проверены на реальном API (5 complete, 1 safely blocked без replay).
На реальном VPS проверены два крупных торрента через один FUSE mount
с общим лимитом staging. Приёмка параллельной нагрузки одновременно
с автоматической очисткой остаётся открытой.

Для **P0-01–05** прошёл изолированный тест двух Transmission на
608 МиБ. Независимый аудит подтвердил исходные блоки, два финала,
квоту и оба холодных чтения. Приёмка 1 ГиБ ещё должна доказать
финал, очистку, квоту и холодное чтение в одной последовательности.
Предыдущий прогон 1 ГиБ остановился на проверке исходных блоков до
публикации. Полное чтение его исходного файла через холодный FUSE
прошло отдельно. Свежий сквозной прогон запущен.
[1 ГиБ](docs/LARGE_AUTOMATIC_LIFECYCLE.md#full-native-read-only-recovery-of-the-staged-1-gib-source)
и [608 МиБ](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance).

Малый healthy disjoint stock-client progress при admitted scoped
purge и полный automatic lifecycle уже прошли на реальном API.
Dynamic bounded GC/purge policies и явная ротация уже прошли healthy real цикл.
Новый [scoped GC protocol](docs/TORRENT_COMPLETION_SCOPED_GC.md) реализован
opt-in Version2: unrelated writes/callbacks после admission и recovery с новым
namespace проходят kernel/race/actual SIGKILL offline. Full baseline 227 PASS,
final scoped-only persisted guards PASS 45,847 с + vet/build. Fresh real stock/
FUSE/final/cold/GET-plan prep PASS 124,14 с, четыре источника сохранены,
ledger 1 784 660/5 000 000. Для этого root нет delete/purge approval.
Bounded real gate теперь прошёл: stock-client progress во время admitted GC,
четыре separately-approved source soft-deletes, new automatic final и fresh
nil-writer original-ID/SHA/owned-Trash/cold RO PASS109,03 с. Completed repeat
после изменения namespace PASS19,12 с, durable proof/host14 queue files unchanged;
ledger3 805 991/5 000 000 без reset. Все3 старых финала/new4КиБ final/new source
сохранены, четыре old sources в Trash. Purge не разрешён; P0-03 IN_PROGRESS.
[Acceptance helper](docs/TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md) уже
прошёл stock/kernel/race/cold offline; реальный GET-only auth/7 ID PASS 9,76 с.
Точный action review был отдельно одобрен пользователем и выполнен один раз;
разрешение на эти четыре soft-deletes израсходовано. Новые/generic lifecycle
policies, global SDK quarantine и automatic purge/quota остаются открытыми.
Первый шаг finer admission — [optimistic GET preflight](docs/TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md):
initial proof освобождает namespace lock; изменившийся whole-list snapshot
отбрасывается до GC intent, повтор откладывается с backoff 1 с..1 мин.
Сам admitted GC, recovery snapshots и producer fences остаются глобальными;
это не полная fairness или production-приёмка.
Full chunkfuse race/vet PASS 274,210 с: 209 named pass/34 gated skips,
kernel write/fsync/read и producer progress при paused proof проверены offline.
Real nil-writer retained-final optimistic GET PASS 17,54 с: 3 original ID/SHA,
evidence unchanged, ledger теперь 4 766 987/5 000 000, без новых mutations.
Первый helper FAIL на 5s ожидании сохранён; live wait исправлен отдельно.
[Первый consumer](docs/TORRENT_COMPLETION_OWNER_CLEANUP.md) реализован с exact-ID
политикой и event/policy/GC intents; offline SDK/kernel/race/vet прошли.
Первые real mounted-worker попытки FAILED до удаления и сохранены.
Последующее [explicit recovered startup](docs/TORRENT_COMPLETION_RECOVERED_STARTUP.md)
прошло на том же разрешённом scope: startup multi + mounted single GC,
четыре confirmed soft-deletes, independent original-final-ID/SHA/cold RO
и nil-writer completed repeat. Ledger 4 582 966/5 000 000 без reset; все четыре
источника теперь в корзине. Purge этого root не разрешён. Исходный failed
execute cause остаётся неизвестным, full production/lifecycle не принят.
[Durable events](docs/TORRENT_COMPLETION_CLEANUP_EVENTS.md) реализованы:
completion → private immutable event → archive, RW startup repair из history;
full chunkfuse race/vet и real current-CLI duplicate + metadata GET audit прошли.
Событие не является разрешением на удаление; первый consumer требует policy.
[Whole-list purge actions](docs/TORRENT_COMPLETION_PURGE_ACTIONS.md) уже
реализованы; отдельно разрешённый healthy four-ID permanent purge прошёл
за 68,25 с, available quota +262 144 bytes. Независимый final-ID/SHA/cold
kernel RO/EROFS audit PASS 25,21 с и completed GET-only CLI PASS 33,06 с,
receipt bytes unchanged. [Приёмка и пределы](docs/TORRENT_COMPLETION_REAL_PURGE.md).
Пять actual SIGKILL cuts прошли offline; real-provider purge crash,
расширенные размеры/ресурсы и production ещё открыты. Ledger сохранён
4 902 294/5 000 000; следующий полный scan требует отдельного расширения лимита.
[SDK purge recovery](docs/TORRENT_OWNED_PURGE_SDK_RECOVERY.md) уже реализован и
проверен offline, новый inspector дал GET-only observation четырёх real trash
IDs без изменения original evidence. Более широкая automatic cleanup
приёмка остаётся. Согласованный [четырёх-source GC](docs/TORRENT_COMPLETION_REAL_REVIEWED_GC.md)
прошёл на real single/multifile fixture: source refs=0, все три ordinary finals
и exact owned-trash IDs проверены, cold RO kernel audit PASS 31,09 с.
Сам soft-delete квоту не освободил; последующий purge потребовал нового
согласия и принят выше. Exact-ID
исполнитель с fresh review, durable intent/receipt, GET-only recovery и
untouched-only resume уже прошёл offline race/SDK/kernel/SIGKILL проверки:
[отчёт](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md).
Реальные удаления требуют отдельного scoped согласия; автоматический
GC/purge ещё не включён. Независимая работа без destructive approval —
интеграция готовых source-reader pins и durable events в bounded automatic GC.
Ожидающий fsync уже sealed FD теперь освобождает global mutation admission,
сохраняя Volume checks. Усиленный real two-client/final/cold PASS 422,75 с:
[отчёт](docs/TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md). Публикация
финала больше не держит этот lock; второй stock Transmission прошёл реальный
download/fsync/cloud read во время удержанного ответа первого финала,
затем оба automatic finals/cold remount PASS 446,24 с. Это конкретная
[проверка progress](docs/TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md), не общая
fairness/endurance приёмка. Namespace format v2 уже закрепляет
original queue identity и durable seals; omission/замена очереди закрыты
[новой приёмкой](docs/TORRENT_COMPLETION_BINDING_ACCEPTANCE.md).
Bounded history реализована и прошла offline/live GET-only
[проверку](docs/TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md). Шесть
границ process-crash прошли live. Потерянный ответ финала/штатная остановка
и отдельное GET-only cold recovery на том же fixture тоже подтверждены;
исходный writer-тест сохранил FAIL на HTTP 502. Исправлен преждевременный
GC при SDK quarantine, см. [отчёт](docs/TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md).
Диагностика blocked job и recovery runbook добавлены. Проверка
metainfo, queue и обработчик уже реализованы и прошли новый small live
single/multifile сценарий. P0-01 зависит от неё. По действующему разрешению
live-тесты используют отдельные одноразовые sandbox, включая нужные объёмы
трафика и очистку принадлежащих тесту объектов. Перед запуском фиксируются
лимит, точный набор объектов для очистки и доказательства их принадлежности.
Накопленные расходы сохраняются. Запросы с неопределённым исходом сохраняются
для сверки без повтора.

## Сводная таблица

| ID | Задача | Приоритет | Статус | Offline | Live | Blocker | Evidence |
|---|---|---|---|---|---|---|---|
| P0-01 | Полный Torrent Storage lifecycle | P0 | IN_PROGRESS | ordinary stock/kernel/FUSE lifecycle PASS; qBittorrent POSIX/kernel-FUSE loopback PASS; fresh real qBittorrent namespace3 multi-file writer and ordinary-rclone full SHA readback PASS; hosted CI 8/8 on 70401a9 | ordinary stock/final/GC/purge/cold; large readback | scaling, broader fault recovery and endurance; P0-03/05 | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-01) |
| P0-02 | Автоматическая проверка и финализация | P0 | IN_PROGRESS | binding/history/SIGKILL/shutdown/progress/sealed fsync PASS; full SDK/ChunkFS VPS suites PASS; read-only queue-bound kernel FUSE no-worker regression 5/5 race PASS on target VPS; hosted CI 8/8 on 70401a9 | single+multi; ordinary recovery with original receipt; two-client progress | unresolved provider outcomes and wider fault/resource acceptance | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-02) |
| P0-03 | GC, owned purge and quota | P0 | IN_PROGRESS | scoped GC/purge and recovery gates | exact 4 GiB source plan has 1,491/1,491 permanent purges confirmed; cold SHA/EROFS passed; beta 625-source purge returned exactly 1,310,720,000 quota bytes; 4,096-byte two-job shortfall reconciled to an owned concurrent 4-KiB canary; 82,113-byte endurance excess reconciled to two concurrent replacement objects; user accepted historical 8,537,580-byte variance as a documented limitation after later exact write-accounting evidence | broader cleanup/recovery/resource acceptance | [details](docs/TODO_TORRENT_PIPELINE.md#p0-03) |
| P0-04 | Files substantially larger than 100 MB | P0 | IN_PROGRESS | stock/CLI/FUSE 1 GiB, multifile 608 MiB, real 3 GiB; retained 4 GiB publication and independent post-purge full cold FUSE SHA/EROFS PASS | exact 1,491-source cleanup complete; all queue/namespace/final manifests unchanged; historical quota variance accepted under the user's updated criterion | retain original large-run failures; final integration classification awaits release review | [details](docs/TODO_TORRENT_PIPELINE.md#p0-04) |
| P0-05 | Ресурсы 2 CPU / 2 ГиБ / 40 ГБ | P0 | IN_PROGRESS | staging limits, kernel ENOSPC и два клиента на ext4; kernel FUSE compaction of 6144 fragmented 16 KiB records under -race PASS on target VPS with zero provider traffic | 608 MiB two-stock workload produced both finals and passed cold SHA/EROFS under 1 CPU / 2 GiB; account-scoped write/purge totals reconcile; 4,096-byte discrepancy reconciled to the owned canary | mixed-load fault/restart and resource acceptance remain open | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-05) |
| P1-01 | Crash and uncertain-outcome recovery | P1 | IN_PROGRESS | durable quarantine and selected SIGKILL cuts; hosted CI 8/8 on 70401a9 | HTTP/1 + HTTP/2 session response cuts, lost multipart response, partial multipart request body; real SberDisk stock Transmission + FUSE-owner simultaneous SIGKILL, cold RO recovery, resumed 8 MiB final SHA: PASS | wider restart/request-fault matrix | [details](docs/TODO_TORRENT_PIPELINE.md#p1-01) |
| P1-02 | Безопасная замена с backup | P1 | IN_PROGRESS | local guard, GET-only settlement and first publication after proven backup | CLI, healthy FUSE and two native rename SIGKILL cuts | earlier phases and remaining crash boundaries | [детали](docs/TODO_RELEASE.md#p1-02) |
| P1-03 | Авторизация и службы | P1 | IN_PROGRESS | attended Sber ID/MFA; forced and natural-threshold renewal; provider-verified hourly delivery; restricted forced command; path/restart recovery | actual reboot/token-arrival mount recovery; production RO rollout/restart; isolated same-PID read recovery after test-cgroup network loss | real attended recovery after `action_required` with manual one-shot delivery. NAT excluded from v1 | [детали](docs/TODO_RELEASE.md#p1-03) |
| P1-04 | Endurance и несколько торрентов | P1 | IN_PROGRESS | два клиента через общий ext4 staging; bounded owner-restart-under-load test implemented in `ef61549` and Linux cross-compiled/vetted | 11h11m10s real two-Transmission PASS; 637,534,196 final bytes, 1,178 exact source purges and quota release, both cold SHA/EROFS, peak 155,971,584 B, OOM=0 | execute the new native restart-under-load case; broader fault-injected mixed-workload recovery; retain prior failures | [детали](docs/TODO_TORRENT_PIPELINE.md#p1-04) |
| P1-05 | Воспроизводимый релиз | P1 | IN_PROGRESS | `43e020f` hosted 8/8 and internal RC verified | earlier production RO rollout and rollback watchdog rehearsal | final commit CI, reproducible archive and installation check, real attended recovery | [details](docs/TODO_RELEASE.md#p1-05) |
| P2-01 | Наблюдаемость | P2 | TODO | partial | limited counters | pipeline/GC statuses | [детали](docs/TODO_RELEASE.md#p2-01) |
| P2-02 | Руководство Ubuntu/Transmission | P2 | TODO | templates | no user install | accepted pipeline | [детали](docs/TODO_RELEASE.md#p2-02) |

## Принятые основы: не создавать заново

| Уже существующая основа | Код / тест | Доказательство и предел |
|---|---|---|
| SDK list/download/observed mutations, durable quarantine | [SDK](pkg/sberdisk), [receipt test](pkg/sberdisk/sandbox_receipt_crash_live_test.go) | [v115](docs/RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md); потерян успешный receipt, не mid-body recovery |
| WriteAt/sparse/truncate/dirty restart | [Volume](pkg/chunkfs/volume_io.go), [тесты](pkg/chunkfs/volume_test.go) | [v113](docs/RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md); quiescent dirty kill |
| Stock Transmission → реальный FUSE → recheck/resume | [тест](integrations/chunkfuse/backend_transmission_crash_live_test.go) | [v116](docs/RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md); 8 МиБ, без hard kill FUSE/GC |
| Bounded spool/parallel final и batch | [finalizer](pkg/chunkfs/finalize.go), [batch](integrations/chunkfuse/finalize_batch.go) | [v114](docs/RW_V114_REAL_LARGE_PARALLEL_FINAL.md), [v121](docs/RW_V121_BATCH_PUBLICATION.md); ручные size/SHA, sources retained |
| Shared budgets и 2 stock клиента offline | [namespace](integrations/chunkfuse/namespace.go), [test](integrations/chunkfuse/backend_two_torrents_sdk_integration_test.go) | [v110](docs/RW_V110_MOUNT_NETWORK_ADMISSION.md); mock не заменяет live endurance |
| Agent/401 renewal/watcher без remount | [auth](internal/auth), [watch](cmd/sberdisk/watch.go) | [v117](docs/RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md), [v119](docs/RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md), [v120](docs/RW_V120_SERVER_AUTHORITY_RENEWAL.md); не expired SSO/NAT |
| SDK retained-backup replacement / rclone Update | [SDK](pkg/sberdisk/sandbox_replace.go), [backend](integrations/rclone/backendrw/backendrw.go) | [v123](docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md), [v124](docs/RW_V124_RCLONE_UPDATE.md), [v125](docs/RW_V125_FUSE_UPDATE.md); неатомарно, recovery не принят |

## Независимые release gates

**A — Torrent Storage v1:** реальный single/multifile Transmission →
произвольные записи/чтение → restart/resume → автоматическая независимая
проверка completion → verified ordinary finals → безопасный owned GC →
cold remount без временных объектов в пользовательской директории.
Подтверждены >100 МБ, bounded SSD/RAM, аварии; квота реально освобождается
либо невозможность адресного purge явно ограничивает продукт, не скрывается.
Сейчас **не принят**: P0-01..05, P1-01/04.

**B — общая production readiness:** воспроизводимые host/plugin/CLI,
CI/test/race/vet/gofmt и RO регрессия; штатные bootstrap/renew/recovery,
разовая доставка JWT по ограниченному SSH, защищённые операции, актуальная эксплуатация,
длительная параллельная приёмка и release archive без secrets.
Сейчас **не принят**: P1-02..05, P2-01/02.

Общую v1.0 нельзя выпускать, пока A не принят. Выведение ограничения из
scope требует явного решения пользователя; backlog не переопределяет цель.

## Журнал актуализации

- 16.11.2026: создан полный backlog по текущему коду, а не по устаревшим
  отрицаниям старых отчётов. Новый P1 recovery draft сохранён локально в
  ignored dist и не включён в реализацию: сначала P0 по новому заданию.
  Никакие облачные удаления или увеличенные live-тесты в ходе аудита не выполнялись.
- 16.11.2026: backlog зафиксирован `4135275`; затем реализован P0-02
  automatic completion с durable seals и штатным Transmission hook.
  [Новый отчёт](docs/TORRENT_COMPLETION_ACCEPTANCE.md): offline SDK HTTPS/
  kernel/client race PASS 7,94 с; live single+multi PASS 65,38 с, independent
  finals/cold remount/open FD/EROFS, sources retained. Fresh full root
  race/vet, full chunkfuse race/vet (60,207 с), rclone backend/mockrw race/vet
  PASS. Первый root-run не прошёл из-за `.go` отложенного draft в dist;
  после nested-module isolation повторный run завершился 0.
  Финальный name preflight проверен focused race/vet после live.
  После review fsync перенесён под Volume lock с poison/closed/cancellation
  regression: full chunkfs race/vet 27,264 с и dependent full chunkfuse
  race/vet 64,571 с PASS; CLI пересобран. Финальный kernel FD fsync PASS
  8,04 с; изменённые sources gofmt чистые; hook sh -n PASS.
  `gofmt -l .` также выявил три существующих testdata probe файла вне
  изменённых sources; они учтены в P1-05 и не переформатированы молча.
  P0-02 остаётся IN_PROGRESS: process-crash queue gates ещё не закрыты;
  P0-03 live BLOCKED, >100 МБ/destructive approvals не запрашивались и не
  использовались. Следующий шаг — owned helper SIGKILL с тем же queue/ledger.
- 16.11.2026: [queue crash acceptance](docs/TORRENT_COMPLETION_CRASH_ACCEPTANCE.md)
  закрыла шесть конкретных SIGKILL границ: real SDK/FUSE matrix PASS
  505,02 с, 5 complete и 1 safely blocked. Все sources сохранены, новые
  процессы прочитали их и вернули EROFS на запись; uncertain final не
  пересылался. Квота +205 415 bytes занято, peak 28 499 968 bytes.
  Focused offline race PASS 16,622 с, full chunkfuse race/vet PASS 81,003 с
  до добавления selected-status; отдельный status race/vet и CLI на копии
  actual blocked queue PASS без сети/credentials (оригинальный том readonly).
  Production mutation logic не менялась; crash observers только test-only.
  Next: unknown-HTTP shutdown/quarantine; P0-02 IN_PROGRESS, P0-03 live
  BLOCKED до отдельно согласованного destructive scope. Лимиты не расширялись.
  Итоговая full chunkfuse race/vet после selected-status PASS 82,947 с,
  новый CLI участвовал в stock-client acceptance; gofmt изменённых Go чистый.
- 16.11.2026: `5e276f9` закрывает преждевременный GC при SDK quarantine.
  Kernel shutdown applied/absent и zero-delete regression PASS; все источники
  сохраняются до разрешения неизвестного SDK исхода. Два независимых live
  v128 не дошли до нужной границы: source preparation/verification failed,
  intents и cloud fixtures сохранены. Pending source второго прогона
  независимо прочитан только GET и SHA совпал (ordinary/unarmed gate).
  Добавлена безопасная диагностика generic verification failures, исправлен
  signed-URL verifier. Full chunkfuse race/vet PASS 76,051 с. P0-02 остаётся
  IN_PROGRESS; эти GET-аудиты не считаются live shutdown acceptance.
- 16.11.2026: третий v128 дошёл до удержанного ответа и штатной остановки,
  сохранил blocked seal/SDK marker, затем завершился FAIL на HTTP 502 первого
  cold source GET (381,38 с). Отдельный GET-only helper на ТОМ ЖЕ fixture
  PASS 21,79 с: FUSE 16 507 bytes/EROFS, production RecoverFinal → complete,
  SDK marker побайтно сохранён; adapter без SDK writer. Все 5 sources
  сохранены, Pruning=false. Reserved payload 98 550/5 000 000, peak RAM
  26 316 800 bytes; quota delta не заявляется. Runtime idle sleep завершился
  штатно exit 0/OOM=false после terminal helpers, tmpfs JWT удалён.
  Network-none RO-volume audit независимо подтвердил состояние. Focused
  kernel race PASS 4,461 с, полный chunkfuse race/vet PASS 92,907 с.
  Исходный writer-script не перезапускался; normal HTTP/2/session/mid-body
  и полный production DoD не приняты. Next: bounded retention/fairness P0-02;
  destructive/expanded live gates остаются отдельными.
- 16.11.2026: bounded history выносит полные complete receipts из 64 active
  slots, сохраняет все metainfo/seals и восстанавливает их до FUSE exposure.
  Лимиты: 1024 receipts / 8192 seal entries / 64 МиБ; full возвращает
  backpressure без удаления evidence. Binding v2 отвергается старыми
  queue-enabled owners; CLI обновляется вместе с mount. Actual own-process
  SIGKILL после fsync history link/до active unlink прошёл; initial focused
  history race 40,400 с, final full chunkfuse race/vet 99,363 с, crash race
  1,144 с. Real GET-only canary на отдельной v128 local copy PASS 17,02 с:
  cold FUSE 16 507 bytes/EROFS, 64 local registrations+overflow, original
  receipt и SDK marker побайтно сохранены, original source volume unchanged.
  Peak RAM 20 459 520 bytes; copy ledger +20 480 GET bytes. Cloud mutations 0,
  SDK writer отсутствует; JWT discarded после terminal owner/idle stop.
  [Отчёт](docs/TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md). P0-02 остаётся
  IN_PROGRESS: обязательная queue identity в namespace и mutation fairness
  не реализованы; большие workloads/retirement и full production не приняты.
- 16.11.2026: namespace format v2 хранит original queue path/128-bit ID и
  compact durable seals до первого final POST. Omission, missing/changed ID,
  lost historical proof и незавершённая attestation блокируют mount/mutations;
  ручной finalize/cleanup тоже не обходят guard. Queue-bound kernel RO
  восстанавливает seals без worker. Focused completion race PASS 52,304 с,
  full kernel FUSE/Transmission/crash race/vet PASS 136,787 с.
  Real independent legacy v128 copy PASS 30,61 с: RO/RW cold reads 16 507
  bytes/EROFS, omission/missing ID refused without recreation/source payload,
  metadata/job/SDK marker unchanged on valid remount. Copy ledger
  98 550→139 510 (10 GET blocks), canary cgroup peak 27 234 304 bytes.
  Actual old-owner positive legacy control exit 0; after migration old owner
  rejects format 2, new CLI without queue rejects, correct new RO CLI exit 0.
  Original volume RO audit unchanged; terminal owners/idle stop erased JWT.
  [Отчёт](docs/TORRENT_COMPLETION_BINDING_ACCEPTANCE.md). Next: mutation
  fairness P0-02; actual GC/purge/expanded tiers и full v1 остаются открыты.

- 17.11.2026: после durable seals remote final больше не удерживает global
  mutation lock; stage scan исключает только clean/pending-free sealed
  volumes. Red/green regression и cold invalid-seal refusal прошли. Real
  второй stock Transmission download/fsync/cloud read при удержанном ответе
  первого final, затем оба automatic finals/EROFS/cold remount PASS 446,24 с.
  Quota +213 000 bytes, SDK pending 0, sources retained; ledger
  557 072/5 000 000, independent GETs 147 464, peak 34 725 888 bytes.
  [Отчёт](docs/TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md). Full chunkfuse
  race/vet PASS 120,326 с; exact automatic stock tests теперь не silently
  skipped при отсутствии CLI path, previous history/binding coverage
  уточнён. Explicit offline v116 crash/resume PASS 29,219 с package.
  Next P0-02: sealed-FD fsync может вновь удерживать global admission;
  общего fairness/endurance PASS нет. Destructive/expanded gates прежние;
  5 P0 / 5 P1 / 2 P2, составных PRODUCTION_ACCEPTED по-прежнему 0.
- 17.11.2026: sealed-FD fsync теперь освобождает global mutation admission,
  но ждёт и проверяет собственный Volume. Red 2,517 с → green 1,540 с;
  corrected kernel two-client race PASS 8,295 с package. Первый усиленный
  harness завис в pre-exec/fuse_flush; stack evidence сохранено, только его
  own FUSE connection освобождён после SIGQUIT. Также очищен прежний stale
  mock. Оба контейнера terminal/removed; чужие службы и Docker не restart.
  Final full chunkfuse race/vet PASS 148,368 с, 110 pass/15 gated skips,
  включая explicit v116 client crash/resume. Новый bounded real PASS
  422,75 с: второй download/fsync/cloud read при pending sealed fsync,
  затем оба automatic finals/EROFS/cold bytes; quota +213 000, SDK pending 0,
  sources retained, peak 34 377 728 bytes. Runtime естественно exit 0/OOM=false;
  после удаления tmpfs JWT независимый network-none RO-volume audit подтвердил
  два complete jobs/seals и intact sources. [Отчёт](docs/TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md).
  Next independent P0-03: offline/read-only GC plan; реальный destructive gate
  и expanded live tiers отдельно, production acceptance 0/12.
- 17.11.2026: P0-03 получил production `plan-completion-gc`: original queue
  attestation, all live/tombstoned refs, fresh uncached ID/size/SHA proofs,
  stale-evidence/quarantine refusal и exclusive private plan; без SDK writer
  и без delete executor. Ранний review-open ограничивает manifests до 16 МиБ,
  не создаёт lost manifest и не выполняет source recovery. Root race/vet PASS
  (chunkfs 27,089 с; SDK 9,116 с); final chunkfuse race/vet PASS 155,900 с,
  131 pass/16 gated skips. Real CLI GET-only canary PASS 57,31 с на отдельной
  local copy: 2 plans, 2 sources/2 finals, unchanged raw evidence, ledger
  557 072→770 072. Current bounded CLI fresh review PASS 51,05 с на ТОМ ЖЕ
  audit ledger: 770 072→983 072/5 000 000; all fields except time unchanged.
  Original volume readonly/ledger unchanged; both idle runtimes stopped,
  JWT discarded, no cloud mutation/GC/purge. [Отчёт](docs/TORRENT_COMPLETION_GC_PLAN_ACCEPTANCE.md).
  P0-03 IN_PROGRESS, destructive live gate BLOCKED; next offline executor
  with fresh exact-ID receipts. Размеры live не расширялись, full v1 открыт.
- 17.11.2026: explicit unmounted GC executor добавлен: exact plan SHA/fresh
  review, exact provider ID/size, durable transaction/fence и owned receipt,
  GET-only recovery без writer и untouched-only resume. Root race/vet PASS
  (chunkfs 26,273 с; SDK 8,428 с), full chunkfuse 157,391 с / 141 pass /
  17 skips, затем final focused 7,488 с с actual CLI consent, SDK HTTPS и
  owned offline SIGKILL. Dependent rclone race/vet PASS. GCProtocol=1 требует
  совместного обновления mount/producer CLI; bounded receipts не удаляются.
  Первая live подготовка FAIL 46,70 с на quota GET до создания root; отдельный
  writer-free GET audit подтвердил profile/quota, root404, empty journal/no tree
  на readonly volume. Новая independent подготовка FAIL 206,45 с до guarded
  final-response boundary: sealed source/uncertain final retained. Отдельный
  readonly-volume GET audit FAIL 5,64 с на final HTTP404 с неизменным SDK marker;
  POST не повторялся, real delete/purge не выполнялись.
  [Отчёт](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md).
  P0-03 IN_PROGRESS, destructive live BLOCKED до конкретного согласия;
  automatic reader pins/worker, selective purge/quota и full v1 открыты.
- 17.11.2026: source snapshot pins исправили преждевременный GC старых
  поколений. Stream Close ждёт in-flight Read; Volume.Close держит owner lock
  до последнего reader. Behavioral red 0,305 с → green focused 1,540 с;
  full root race/vet PASS (chunkfs 24,318 с; SDK 8,573 с), dependent full
  chunkfuse 153,174 с / 143 pass / 20 gated skips. Real GET-only canary на
  отдельной копии failed fixture PASS 11,94 с: snapshot/owner-close/lock/SHA,
  32 771 bytes, copy ledger 163 843→229 379/5 000 000. Original том readonly,
  raw namespace/manifests/queue/journal unchanged; SDK writer отсутствует,
  mutations/GC 0. Runtime peak 19 668 992 bytes, terminal stop/OOM=false.
  [Отчёт](docs/TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md). Pin primitives
  IMPLEMENTED/OFFLINE_TESTED и source GET component LIVE_TESTED; automatic
  admission/events и destructive GC/quota всё ещё не приняты.
- 17.11.2026: новый normal-transport stock single/multifile preparation PASS
  131,69 с: independent final bytes/FD/fsync/EROFS/cold remount, 3 finals /
  184 021 bytes и 4 сохранённых 64-КиБ sources. GET-only profile/quota и
  upload405/HTTP2/TLS preflight до создания нового root. Два actual CLI
  private плана прошли, raw evidence unchanged, SDK pending=0; ledger
  1 338 495→1 784 660/5 000 000 без reset. Observed quota +446 165,
  full runtime peak 35 901 440 bytes; terminal stop/OOM=false/JWT discarded.
  Full chunkfuse race/vet 171,312 с / 144 pass / 22 gated skips, focused
  normal SDK/kernel race 9,413 с package. Worker использует существующий
  redacted provider formatter. [Отчёт](docs/TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md).
  Concrete 4-source soft-delete scope готов к отдельному согласованию;
  после первого job второй план должен быть обновлён без изменения точных
  approved target IDs/paths/sizes/SHA. Удалений/purge не было, старые uncertain
  scopes сохранены. P0-03 IN_PROGRESS / destructive live gate BLOCKED.
- 17.11.2026: пользователь отдельно одобрил exact four-source soft-delete;
  actual CLI завершил multi затем single GC: 4×64 КиБ, 2 complete tx,
  second fresh GET-only review 40,73 с сохранил approved identities, second
  execution 47,33 с. Writer-free owned-trash/final IDs/SHA и cold kernel
  final-only/EROFS PASS 31,09 с: 3 finals / 184 021 bytes, source refs=0.
  Первый cold helper hang сохранён через SIGQUIT и exact own RO mount
  force-detach; helper завершён до нового owner, ранний test logger не
  считается production bootstrap fix. Completed recovery CLI обоих tx
  PASS 56,89 с без writer/approval flags/новых delete. Ledger со всеми failed
  и successful audits 3 798 168/5 000 000 без reset; quota unchanged, purge
  не выполнялся и текущим согласием не разрешён. Все4 runtimes terminal/
  OOM=false/JWT discarded. [Отчёт](docs/TORRENT_COMPLETION_REAL_REVIEWED_GC.md).
  P0-01 и P0-03 IN_PROGRESS: automatic GC/layout, durable purge recovery/
  отдельное irreversible согласие, crash/bootstrap/large/endurance остаются.
- 17.11.2026: single-ID purge SDK получил immutable attempted/absent receipts,
  GET-only client inspection/recovery без writer и completed-idempotence.
  Recovery меняет только local completion/свой pending marker. Stale-preflight
  two-owner replay regression red 0,055 с → green focused 1,207 с; full root
  race/vet PASS (SDK 8,880 с; chunkfs 25,950 с), chunkfuse 190,076 с / 144 pass /
  23 gated skips, native rclone race/vet PASS. После user pause живой suite
  наблюдался до terminal, не перезапускался; vet проверен отдельным exit0.
  GET-only SDK observation: 4 owned trash IDs / 8 requests / verified TLS,
  original source volume readonly и все evidence/ledger unchanged. Исходный
  live test exit не доставлен, observation artifact сохранён; никакого
  permanent POST/recovery commit/payload download. Runtime peak 18 022 400,
  terminal stop/OOM=false/JWT discarded. [Отчёт](docs/TORRENT_OWNED_PURGE_SDK_RECOVERY.md).
  Следующий P0-03 блок: whole-list purge plan/executor с fresh final/dependency
  review и отдельным irreversible scope; automatic GC/layout/event delivery
  остаются. Весь P0-03 и production не закрыты.
- 17.11.2026: whole-list unmounted purge plan/execute/recover/resume реализованы
  с exact owned IDs, fresh final/dependency/persisted metadata review,
  private plan SHA, durable queue/SDK evidence и PurgeProtocol=1 fence.
  Full root/chunkfuse/rclone race/vet PASS; chunkfuse 237,263 с / 154 named
  pass / 23 skips. Focused HTTPS fault-state suite 30,753 с; дополнительный
  unsent-intent regression race 4,728 с и vet PASS без изменения production
  sources. Actual GET-only production planner exit0 / 34,09 с, четыре trash
  sources / три verified finals, ledger 3 982 189/5 000 000 без reset. Exact
  source set совпал с прежним soft-delete review. Runtime terminal/stopped,
  OOM=false, JWT discarded. Permanent POST/quota отдельно не разрешены и
  не проверены; purge process-crash/kernel и automatic cleanup открыты.
  [Отчёт и команды](docs/TORRENT_COMPLETION_PURGE_ACTIONS.md).
- 17.11.2026: после нового exact four-ID irreversible согласия actual production
  purge exit0 / 68,25 с; complete 4/4, pending 0, quota available +262 144 bytes /
  used -262 144. Independent writer-free original-final-ID/SHA/seed/cold kernel
  RO/EROFS всех 3 finals PASS 25,21 с (host 25,62 с), completed GET-only CLI
  PASS 33,06 с, tx bytes unchanged. Original ledger 4 902 294/5 000 000 без reset,
  все 3 runtimes terminal/stopped/OOM=false/JWT discarded. Пять actual SIGKILL
  cuts прошли OFFLINE verified loopback SDK HTTPS за 24,48 с; all-purge race
  65,095 с и vet PASS. Первые private-mode/body-drain harness failures сохранены;
  production code не менялся. Новый pending-purge kernel RO/fence PASS 4,28 с;
  final full chunkfuse race/vet PASS 289,602 с, 162 named pass / 25 gated skips.
  [Приёмка](docs/TORRENT_COMPLETION_REAL_PURGE.md). Automatic admission/events,
  ordinary final layout и full v1 открыты; новые destructive/expanded scopes
  требуют отдельных согласий. P0-01/P0-03 остаются IN_PROGRESS.
- 17.11.2026: добавлен local immutable completion→cleanup outbox до archive,
  startup replay из completed/history, local reconcile/status и bounds
  1088 records / 4 MiB / 16 KiB each. Событие не даёт mutation authority;
  consumer/admission остаются. Full chunkfuse race/vet PASS 295,663 с,
  172 named pass / 25 gated skips. Additional targeted race/vet PASS 7,674 с:
  actual metadata-only owned SIGKILL, byte cap, actual legacy CLI без новой
  identity. Real current immutable CLI дважды восстановил те же 2 события;
  verified-TLS metadata GET-only audit PASS 10,76 с (host 11,19 с), три final
  identities / четыре owned-purge IDs absent. No payload/cloud mutation,
  ledger unchanged 4 902 294/5 000 000. Helper terminal, runtime stopped,
  OOM=false / peak 25 518 080 / tmpfs JWT discarded. Events/private outputs
  не коммитились. [Протокол и пределы](docs/TORRENT_COMPLETION_CLEANUP_EVENTS.md).
- 17.11.2026: opt-in owner-side exact-ID soft-delete consumer подключён к
  completion loop внутри владельца namespace; fresh review, event/policy/GC
  admission и pending freeze сохраняют snapshot без replay. Manual completed/
  purged history adopted без новых POST. Full chunkfuse race/vet 256,001 с,
  183 named pass/26 skips; kernel open-FD/EROFS/cold 4,01 с. Новый real stock
  single/multi retained fixture PASS 134,88 с / host 135,05 с без удаления:
  четыре sources / три verified finals, ledger 1 784 660/5 000 000, exact
  private policy. Production decoder local no-SDK race PASS 1,032 с; первый
  harness с неверным ожидаемым SHA отказал 0,023 с и сохранён. Worker live
  deletion в новом scope требует отдельного согласия. Runtime preparation
  terminal/stopped/OOM=false/peak37 277 696/JWT discarded. Global admission
  удерживается во время review/GC; fairness/dynamic policy/purge automation
  и production открыты. [Отчёт](docs/TORRENT_COMPLETION_OWNER_CLEANUP.md).
- 17.11.2026: новое four-ID soft-delete согласие получено и остаётся в силе;
  actual mounted worker live FAILED до удаления (readiness 20,72 с, старый
  helper deadline 607,21 с, diagnostic execute stop 70,86 с). Никаких
  source delete attempts/owned receipts; prepared tx/intent сохранены.
  Independent nil-writer original source ID/size/SHA audit PASS 16,51 с;
  separate GET-only GC recovery PASS 15,33 с: recovered/attempts=0/fence retained,
  ledger 2 814 550/5 000 000 без reset. All runtimes terminal/stopped/OOM=false/
  JWT discarded; failures/snapshots private. Actual owned worker SIGKILL
  applied/unapplied + separate recovery/untouched resume/adoption OFFLINE
  race/vet PASS 8,163 с. Safe phase/object-step/EOF diagnostics preserve
  errors.Is/As и не выводят raw errors/secrets. Full chunkfuse race/vet
  259,953 с / 187 named pass / 30 skips. Исходный execute error root cause не
  доказан; worker live/production не приняты. Следующий шаг — контролируемое
  untouched-only продолжение retained recovered tx, не новый fixture/согласие
  или blind POST. [Evidence](docs/TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md).
- 17.11.2026: explicit completion-cleanup-resume-recovered продолжает одну
  same-policy GET-recovered tx до FUSE exposure, отказывает при unconfirmed/
  foreign/missing admission/quarantine и dispatch только untouched IDs.
  Focused race/vet 29,739 с (kernel 4,17 с), full chunkfuse race/vet 288,511 с /
  201 named pass / 31 skips. Actual CLI без policy/consent race 2,924 с отказал
  до SDK. На том же уже разрешённом scope actual startup multi + mounted single
  worker/FD/EROFS PASS 83,44 с / host 83,70 с: все 4 source soft-deletes confirmed,
  два complete GC tx, pending/fences=0. Independent writer-free original final
  ID/SHA/seeds/owned-Trash/cold kernel RO PASS 23,34 с / host 23,61 с; completed
  nil-writer consumer repeat PASS 16,67 с / host 16,94 с, durable proof bytes
  unchanged (также 12 queue files сравнил host). Original ledger 4 582 966/5 000 000,
  все 3 runtimes terminal/stopped/OOM=false/JWT discarded. Новый root теперь
  содержит 4 owned source ID в Trash; purge не разрешён. Предыдущие FAIL/root
  cause=other сохранены и не объяснены последующим PASS. Dynamic policy/finer
  admission/fairness/automatic purge/large/production остаются открытыми.
  [Приёмка и пределы](docs/TORRENT_COMPLETION_RECOVERED_STARTUP.md).


P0-03 follow-up, 2026-12-05 UTC: GET-only VPS recovery of the combined
1236-source purge transaction passed. Exact unresolved provider ID 1524174472
was confirmed still in Trash and marked `retained`; 585 prior confirmations
remain, 650 IDs remain unattempted. No purge POST or SDK journal write occurred.
Cumulative ledger is 28,097,838,943/32,000,000,000 bytes and 15,100 operations.
The next bounded resume must skip the retained ID and process only reviewed
remaining targets. Cold final readback and full v1/production acceptance remain
open. Evidence: `docs/SHARED_STAGING_TWO_STOCK_LIVE.md`, section
"GET-only inspection of the unresolved combined purge intent".
P0-04, 2026-12-06 UTC. Fresh 3 GiB cold FUSE read against the real API
failed at 915 MiB with `connection_reset` during `published_cache_lookup`
(metadata GET before the signed range). It made no mutations; the mount was
removed, the unit exited 1, peak memory was 66,109,440 bytes and OOM events
were zero. The cumulative ledger is now 91,152,292,562/96,000,000,000 bytes
and 40,620 operations, without reset. Production RO PID 2123201 was unchanged.
The actor is preserved and must not be replayed. `Client.Find` now opts into
the existing single bounded connection-reset retry used by immutable GET
lookups; focused regression and lookup tests pass locally. The fresh bounded
VPS read subsequently passed; see the result at the top of this file and in
`docs/VPS_KERNEL_PREFLIGHT.md`; private evidence is in ignored
`dist/fresh3gib-current-cold-long-1949bdcadd8d468b/`.
P0-02, 2026-12-08. The FUSE-required Ubuntu CI job now runs the ordinary
session-creation and TCP-acknowledged multipart-body SIGKILL recovery test under
`-race`. It requires explicit PASS and boundary markers for both stages, so a
skip or a cut at the wrong point fails CI. Fresh-process checks retain the
blocked owner evidence and prove no final upload replay or visible output.
This is loopback-only coverage; hosted execution and live-provider crash
acceptance remain open.
VPS cleanup follow-up (2026-12-11): удалён только завершённый временный checkout, освобождено около 20 MB. Диск: 70% занято, свободно 12,502,949,888 байт; доступно RAM около 2.5 GiB, swap 0, OOM 0. Production RO mount сохранился без рестартов. Shared caches, durable state, logs и receipts не затрагивались.
Validation follow-up (2026-12-11 23:12 UTC): after the final sentinel/label rename, local Go 1.27.4 Windows compiled the targeted `pkg/chunkfs` test but it failed in all subcases at the fixture's initial `Volume.Finalize` with `ErrInvalid`, before the recovery assertions. The Linux race logs saved above are from the immediately preceding symbol name (`StillPresentSource`); the final rename changed the error sentinel and diagnostic label consistently, but the current Linux version was not rerun. Treat current Windows test compatibility and post-rename Linux execution as open validation, not a PASS.
