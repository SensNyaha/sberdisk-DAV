# Release candidate audit — updated 2026-12-19

## 2026-12-19 — account-RW throughput and VPS state

The production /mnt/sberdisk mount is the matched sberdisk_rw account plugin
and findmnt reports fuse.rclone rw. Before the throughput retest it used
--bwlimit 2M. A dedicated real-API qBittorrent run with a loopback-only Range
webseed saturated that setting at about 2 MiB/s on the provider upload. A
second isolated run at 8M held at 8.00 MiB/s for almost the full upload and
completed on the first attempt. In both runs qBittorrent wrote a 2.28 GB
single-file torrent through the full VFS cache; this removed external peer
availability from the measurement.

A separate cacheless rclone GET after stopping the writer mount matched the
complete object size and SHA-256 against the retained source seed. The exact
test object was soft-deleted once. An ambiguous response was reconciled with
GET-only evidence before one exact-ID selective purge; a final GET confirmed
absence from both the active tree and Trash. The source seed and private
evidence were retained, and local duplicate test copies were removed after
full SHA checks.

The production rclone limit has now been raised from 2M to the tested 8M. The
old systemd drop-in is retained in a root-only rollback copy; the only
configuration difference is the bandwidth flag. No process had an open file
under /mnt/sberdisk and no running container bind-mounted it before the
restart. The service restarted successfully, remained fuse.rclone rw, and
the service-user API listing passed. The same account plugin emits three
non-fatal missing-overview messages while the listing succeeds.

This explains the configured production upload ceiling: the previous
2 MiB/s flag limited remote writes. It does not explain the separate
historical qBittorrent observation of 100-200 KiB/s; that run used external
peers, so its torrent acquisition speed was not a disk-write measurement. The
8 MiB/s test proves the path can sustain at least that configured rate for one
large file, not the provider's maximum or mixed-workload endurance.

The separate ChunkFUSE path still has its own 2 MiB/s application limit and is
not the same mount. Its earlier 32 MiB write/fsync and cold-read results remain
as recorded below; the ledger reservation difference is still unreconciled.

The account-RW single-file happy path is live-tested, but broader account-RW
acceptance and v1 publication are still open: multi-file and directory
operations, live replacement behavior, interrupted account-RW upload recovery
with a cold restart, disk pressure and mixed-workload endurance remain to be
closed. The internal RC manifest remains production_accepted=false. Private-
network JWT delivery behind NAT is untested, optional and explicitly excluded
from v1 by operator decision; it is not a release gate.

The full pkg/sberdisk test suite passed in 64.284 s and go vet passed. Race
instrumentation was not available in the current Windows session because CGO
is disabled and neither Docker Engine nor WSL is accessible. Exact-head hosted
CI has not been run for this local commit.

## Live two-client recovery on the VPS

The test added in `2a567c3` ran once on the real API with the audited
`43e020f` ChunkFUSE binary identified below. The isolated rehearsal passed
in 32.07 s. The real run passed in 241.57 s. Two stock Transmission clients
used separate profiles and a controlled loopback seed. A new empty sandbox,
mount, state, completion queue and SDK journal were isolated from production.
The sealed plan SHA-256 was
`268de0678777b8aa5a3e19d52b66379d04ffa925af84c207f50ce112e29431c6`.
Limits included 1,000,000,000 payload bytes, 50,000 operations, 256 MiB local
disk stop, 2 GiB free disk floor, 1,536 MiB RAM, 85% of one CPU and 45 min
inside a 48 min service deadline. The unit reported 86.8M peak and zero swap.

At the 4 MiB seed barrier the clients had 2 and 4 committed 512 KiB blocks.
The test paused the clients, drained writes, checked for pending operations
and killed only the test mount owner with SIGKILL. It reused the original
state, queue, journal and profiles, verified pieces and resumed both clients.
This tests interruption of two incomplete downloads at a clean write boundary.
It does not inject a lost response during an in-flight provider mutation.

| 8,388,608 bytes each | Download including restart | Publication | Separate RO copy | SHA-256 |
|---|---:|---:|---:|---|
| alpha.bin | 141.891 s | 39.442 s | 1.866 s | `9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262` |
| beta.bin | 135.733 s | 27.351 s | 1.917 s | `ba65600e887d946e4ac67fd21fa2f47805225a17178c600b2667bc551b3547c0` |

Download uses a common start through the client's completion hook. Publication
runs from hook release to observation of the verified complete queue entry.
The two jobs overlap. The independent copy times include starting rclone. None of
these figures measure peak throughput.

Dry-run review verified 23 and 20 source objects. Both cold full reads
matched and writes failed with EROFS. There were 45 unique upload receipts
including two finals, zero pending entries and no uncertain POST to replay.
The read-only service account's recursive `lsf` matched exactly those two
finals before and after independent `copyto` downloads to new paths. Both
sizes and digests matched. Prepaid reads advanced the same cumulative ledger
from 147,324,928 bytes / 285 operations to 164,102,146 / 291. All other test
files were hash-identical across independent readback. The unit exited
successfully, no test mount remained and production stayed read-only at PID
22454 with zero restarts. All objects are retained. Never rerun this actor.

### Attended recovery and first mount read, 2026-12-17

The December 13 timeout remains a failed attempt. In a separate empty
ACL-protected Windows profile the real SberDisk login button was reached.
Headless renewal returned `action_required` after 16 s with no candidate.
Interactive login in that same profile passed provider verification. A TLS
profile check returned 200 and a listing confirmed both private test files.
The new JWT went once via stdin to the existing host-pinned SSH forced
command, which verifies the credential before import. The tmpfs file changed
generation and remained 0600 under the service account. Its `doctor` returned
HTTP 200. The same read-only production mount, PID 22454, restarts 0, served
its first full beta.bin read as `sberdav` with the size and SHA-256 above.
One additional prepaid read brought the original ledger to 172,490,755
bytes / 294 operations. Other test files remained hash-identical.

The temporary profile and local candidate were removed. The working Windows
profile, credential file and manual task were preserved. This exercised a
fresh profile requiring sign-in, a one-shot transfer and an existing mount.
The operator task was not invoked. No claim is made about natural expiry
of the working SSO, a specific MFA method, or an outage of the old token.
See the [Windows and Linux runbook](RUNBOOK.md#разовая-доставка-с-доверенного-пк-windows).

### Remaining acceptance

Verify hosted checks, package and installation against the chosen commit.
Keep the running release selected. For any separately authorized switch,
pin the incumbent release, config, units and sentinel digests again, then
rehearse a rollback bound to that incumbent. Earlier watchdog targets are
historical. See [rollback](BUILD_AND_OPERATE.md#план-отката-при-следующем-обновлении).
Tagging requires a separate operator decision.

## WebUI 43e020f

[GitHub Actions 50092741485](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/50092741485)
passed all eight jobs for `43e020fd070f43f6e2a3604179d8392ace0ebaa4`.
The isolated VPS canary ZIP matched local RC SHA-256
`833ee339958a078f3365ba696914a310021fd05156106965108271e3c3de2bb7`.
Its ChunkFUSE binary matched
`198e20ed9e991e3b93fe46c4835cd2308eb356ef186d50436e05a9195ff99573`.

The operator added a single-file torrent through qBittorrent-nox 4.6.3
WebUI on a separate writable ChunkFUSE mount. The reported independent
read-only rclone download matched 6,289,434 bytes and SHA-256
`9d4137151ab7610f2ce2f061e39ee576dc077103f996eb1bc66b208f69e1996c`.
The retained queue history shows one complete job. Both the job and volume
manifest contain that digest, the SDK journal has zero pending uploads and
a fresh read-only `lsf` returned the same size. Production remained read-only.
About 67 seconds included preparation and verification. This run gives no
peak speed, separate transfer timings, multifile or crash recovery result.

## Current checkpoint — 2026-12-17

### Local two-client crash follow-up (after 9229b9f)

The new scenario was executed on kernel FUSE, real ext4 and stock Transmission
4.0.5 in a local Linux container with external networking disabled. The
original owner was killed with acknowledged blocks from both clients. The
baseline failed to remount when its immutable PUT intent survived but the
local emulator had not linked the object yet. A second run showed that a fresh
Transmission profile can call its completion hook during forced verification
of a sparse file; the independent piece verifier correctly refused to publish.

Recovery now distinguishes only the concrete local filesystem emulator from
remote stores: exact local absence and reconstruction of the staged block
must both be proven. It does not write anything during recovery and advances
the generation for a future normal flush. Missing roots, dangling links,
wrong content and unknown remote outcomes remain fail-closed. Restarted stock
clients keep their original on-disk profiles and force verification.

The two-client kernel test is now explicit in CI and requires a named PASS,
not a skip. Local focused race coverage passed five repeats. Both corrected
kernel runs passed (126.82 s and 132.63 s). In each run the two restored files
(67,108,852 bytes total) passed independent source/final review, cold SHA-256
and EROFS. The existing single-client crash test also passed (62.91 s),
including writer-free recovery with zero repeated provider-emulator POSTs.
The local logs are in ignored dist/owner-restart-offline-fix-20261217/.
No live SberDisk, live restart-under-load, hosted CI on this change, VPS
rollout, NAT overlay or attended action_required acceptance is claimed.


### Exact local candidate continuation — `ef6154914dd2d59076cf4a53927432d0e5d49a83`

Added a bounded stock-Transmission/FUSE owner restart-under-load acceptance
case. It waits until both clients have committed at least two 1-MiB source
blocks while sharing an 8-MiB staging budget, SIGKILLs the owner, detaches the
dead mount, restarts the owner over the same queue/state/journal, and starts
fresh stock clients with `--verify` before final publication, GC/purge, cold
SHA and `EROFS` checks. The real-provider variant is opt-in and bound to a new
owned scope with explicit cleanup flags. The test has **not** run natively;
its runtime acceptance remains open.

The exact `ef61549` Linux/amd64 internal RC source package was independently
assembled twice and verified. Both ZIPs are byte-identical, 59,481,658 bytes,
SHA-256 `69a9114af2d011db246b0108eaa02c6e37a9f18d3af59cce3ed7572a91ae07f8`;
the 9,369,600-byte source tar SHA-256 is
`981e2d357d99251ea11735f64254fdfd99be8b797fee694da1d6fc2969e5633f`.
Because this commit changes only `_test.go` files, the six package binaries
were reused from the separately audited, identical A/B builds; the
production Go sources and builder are unchanged. The manifest says
`production_accepted=false`. Linux test-package cross-compilation and `go vet`
passed with Go 1.27.4, but no Linux test executable was run here.

This continuation could not observe the VPS: the current Windows session has
no SSH agent/key. Docker Desktop's service is stopped and both engine pipes
are absent. Therefore the latest VPS state below is the last verified
2026-12-17 checkpoint, not a fresh observation. Exact-head hosted CI is also
still pending for `ef61549`. At that historical checkpoint, remaining acceptance included native restart-under-load and future live action_required recovery. The private outbound-only overlay/NAT item is now explicitly optional and excluded from v1 by operator decision. No v1.0 publication is authorized by the internal package manifest.

Exact hosted CI and a controlled production read-only rollout now pass for
the final reviewed candidate. GitHub run
[49886530235](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49886530235)
passed all 8 jobs on source commit
`70401a99baaab48bb10abdc9c8ef63c1f11d1d14`. The hosted internal RC artifact
is 59,474,988 bytes with GitHub outer digest
`sha256:ee82196fedef093bd82a984fea80a9c12a30c05ba22388e4b3b63dac8d80bbe0`.
Its download endpoint requires GitHub authentication; the offline package job
itself completed its exact-source build, A/B assembly and verifier.

The 960-file sealed source archive was reproduced A/B with SHA-256
`689b0ea6dcf11d9544c328adff70df204699888e250bc68a92c5ad58b6476962`.
There are no Go, module, or offline builder changes since the independently
audited build at `9798357`; two retained binary roots passed the binary audit
and matched the candidate's six expected hashes. Repackaging those audited
binaries with the exact current source and builder produced byte-identical
local A/B ZIPs, both verified, SHA-256
`29af07f19d7ba9a64681a4d9f0da71cc47ff8d81a51400a020fc1868c49f7b1f`.
This was not a fresh local binary compile: Docker Desktop's engine pipe was
unavailable. The exact-source hosted offline RC build passed. Its manifest
remains `production_accepted=false`, as required for an internal candidate.

Fresh exact-head offline compile on the VPS, 2026-12-17: commit
`bcd873e03ca5d51ddbbcd3032cad74c742b7a446`, source archive SHA-256
`8c56cfa20b2f63b4887d83e47cc4baa2a90a5e32c5690e37fc8b366ef2ebc2ee`.
Two independent Docker builds used separate empty `GOCACHE` directories,
`--network=none`, 1 CPU and a 2-GiB memory/swap ceiling. Both completed
`OFFLINE_RC_BUILD_PASS`, dynamic plugin isolation checks and `sha256sum -c`.
All six binary/plugin hashes match the verified RC manifest. Peak memory was
957,018,112 bytes (A) and 833,003,520 bytes (B); both OOM counters were zero.
The first launch attempt is retained as a setup failure: its caller passed a
nonexistent `GOCACHE` directory, so the script exited before compilation. The
two corrected builds produced the evidence in ignored
`dist/rc-current-bcd873e-20261217/fresh-vps/`. Production remained on the
same read-only mount PID `22454`, with no service restart or API operation.
After both builds the VPS had 72% disk use and 11,966,922,752 bytes free.

On 2026-12-16 20:09 UTC, the reviewed candidate was switched onto
`/mnt/sberdisk` with a 180-second one-shot rollback watchdog. API listing as
`sberdav`, full size/SHA-256 of both retained alpha/beta sentinels, and EROFS
passed. The candidate service was restarted once (PID `22341` to `22454`);
API listing, both sentinel checks and EROFS passed again. The watchdog was
disarmed only after the checks; it did not invoke rollback. No provider writes,
whole-host reboot, or changes to the three other Docker containers occurred.

Post-rollout verification: `sberdav-mount.service` active, PID `22454`,
`NRestarts=0`; `sberdav-mount.path` enabled and active; production is
`fuse.rclone ro`; rollback marker absent and timer inactive. The token remains
`0600 sberdav:sberdav`. Root disk is 69% used with 13,280,448,512 bytes free;
available RAM is about 3.2 GiB, swap is disabled, and no OOM was observed.
The three existing containers remain running, two healthy.

Read-only Windows auth-worker observation at 2026-12-16 21:20 UTC: the
Task Scheduler entry `SberDAV JWT renewal and VPS delivery` is `Running`.
Its enum-only status log's latest entry is 21:05:38 UTC,
`renewal=ok-or-not-due delivery=provider-verified`. Two earlier scheduled
attempts at 05:04 and 06:04 UTC reported `delivery=failed reason=transport`;
provider-verified deliveries resumed at 15:56 and continued hourly through
21:05. This confirms recurring delivery while the existing SSO/JWT remains
valid, not token expiry rotation. The read did not access the JWT or make a
provider request. A future real `action_required` recovery remains pending
attended user availability.

The prior acceptance evidence enumerated in the user's release objective was
reused without repeating expensive cloud workloads: 11-hour endurance PASS,
real Transmission and qBittorrent, the 4-GiB lifecycle and 1,491 exact purges,
crash recovery, and reproducible package checks. No Go/module inputs changed
after those runs. The historical 8,537,580-byte quota variance is accepted
under the user's explicit later criterion; no support answer is required.

### Endurance evidence recheck — 2026-12-17

The retained primary evidence for `TestOrdinaryStockEnduranceSharedStagingRealProvider`
was re-read from `dist/endurance-052ec61-next/live-snapshot-20261214/`.
Invocation `e3b23ad67e5248ef93a06c5d9088605a` ran for 40,269.87 seconds
(11h11m10s), exited 0 with no service restart, and processed two real
Transmission finals totaling 637,534,196 bytes. The exact 1,178-object GC and
purge plans completed; all 1,178 owned chunks were confirmed purged, and the
provider quota moved by exactly 2,470,445,056 bytes. Cold post-purge reads
matched alpha (335,544,337 bytes,
`188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11`) and beta
(301,989,859 bytes,
`3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f`); both
returned `EROFS` on writes. Measured peak memory was 155,971,584 bytes, OOM
counter 0, and the production RO mount had no restart. The actor's installed
ChunkFUSE binary SHA-256 `82b2c6e8457d5d6e0af59e08704bb28b50db99b727bbd4e4f9c0be507d3e9c47`
matches the current RC package; the relevant runtime package and test source
files are unchanged between actor source `052ec614` and the hosted-green
`70401a9` candidate. The separate current-candidate package is docs-only from
that hosted-green source.

Evidence integrity: terminal checkpoint SHA-256
`3ef58cbd55213011c83ca54beffe189bde0b0cd884b21614bd406d923d7dd5be`, audit
SHA-256 `0cd02bb2333f542e68e9f58b85c455fee53b72727225d5cde957ee16911d498b`,
and terminal journal SHA-256
`2228d821c4b4d326db3adb9179d488fec81f22ad2f8ccc9b865b40a376c22c5f`.
The final transfer-ledger snapshot was unavailable, so its terminal value
cannot be independently stated. Prior failed actors remain preserved. This
closes the uninterrupted mixed-endurance run only; it does not prove a restart
or injected provider fault during that run.

### Isolated read recovery after network loss — 2026-12-16 21:18 UTC

Before testing, the actual `sberdav` service-user API listing returned 146
entries; the staged token was `0600 sberdav:sberdav`; production host/plugin
hashes matched the internal RC. A single shadow `rclone` FUSE mount ran in a
private mount namespace and read-only mode. PID `37016` read alpha at 49,003
bytes with SHA-256
`4fe0cf823008eddbb02bc591c29aa9e97202691f7d77eb55aafa2cede1127444`.
`IPAddressDeny=any` then blocked only that test unit's egress. A cold beta read
timed out at 30 seconds; the unit journal records the DNS request to
`apigw.sberdisk.ru` failing with `operation not permitted`, followed by the
FUSE I/O error. After setting `IPAddressAllow=any` on the same cgroup, the same
mount PID read beta (65,017 bytes) with SHA-256
`9647f155d5c8a03bc1e30cb2f415671a3677dfb691fcd61adbfc0b23570f96dd`.
Production `/mnt/sberdisk` remained PID `22454`, `fuse.rclone ro`, restarts 0.
The test mount, unit and cgroup are absent; all six transient test units were
reset to inactive. OOM counters remain zero. No provider mutation occurred.

This proves read recovery after a controlled egress interruption in an
isolated shadow unit; it does not claim an external carrier outage or a NAT
overlay test. Private evidence and retained unit journal are in ignored
`dist/auth-connection-recovery-20261216/`.

**v1.0 is not published yet.** The restricted SSH token-delivery path is verified. The private-overlay/NAT path remains untested and is now explicitly optional and excluded from v1; it is not a release gate. The separate future-action_required attended recovery scenario remains an open proof gap. Other release gates remain open, including the account-RW cases listed at the top of this file and exact-head hosted CI for the current source. The internal RC manifest remains false. The historical rollout review and receipt are in
ignored `dist/rc-current-70401a9-20261216/`.

## Superseded checkpoint — 2026-12-16

Latest boot-path acceptance, 19:09 UTC: commit `d3b8598` adds
`PathExists=/run/sberdav-credentials/token.json` alongside `PathChanged` and a
static guard. The targeted unit test passed (4 tests, 1 platform skip). An
isolated live shadow mount with an already-present 0600 token immediately
listed 146 entries and rejected writes with `EROFS`.

A second VPS reboot then tested the missing-token boot order. Boot ID changed
to `e1bfe1f4-c4fb-4323-9dc2-0f4e9d0f2586`; the enabled temporary path watcher
started before the tmpfs token existed and waited. At 19:05 UTC the existing
hourly Task Scheduler worker recorded
`renewal=ok-or-not-due delivery=provider-verified`; the token arrived as
`0600 sberdav:sberdav`. The watcher automatically started the isolated shadow
FUSE service (candidate binaries from `/opt/sberdav/releases/bcafe…`), without
manual service activation. The `sberdav` user listed all 146 entries and a
write attempt returned `EROFS`. The service log also emitted the already
documented rclone plugin-registration diagnostic
`ERROR internal error: no overview data found for "sberdisk"`; it is not a
provider request or copy error. The mount became readable and passed the RO
check. Keep the diagnostic visible; see
[the prior analysis](ORDINARY_PUBLICATION_PLAN.md#ordinary-publication-implementation-contract-for-the-next-p0-block).

The incumbent `/mnt/sberdisk` service was then started and independently
listed 146 entries with `EROFS`. All temporary probe unit files and the shadow
mount were removed. Production remains on the original `d4a45c9` rclone unit,
PID 9739, `NRestarts=0`, `fuse.rclone ro`; no selector, config, cloud data or
Docker resource changed. Post-test VPS: 69% disk used (13,280,866,304 bytes
free), 3,449,548,800 bytes RAM available, no swap, `oom_kill=0`; the three
existing containers are up and healthy. The final candidate still needs exact
hosted CI and the reviewed production switch/rollback. Its package manifest
remains `production_accepted=false`.

Rollout preparation follow-up: the previously documented watchdog now has an
executable helper, one-shot 180-second timer and systemd service in
`deploy/systemd/sberdav-v1-rollback.*`. It refuses an unarmed run, symlinked
marker/targets, or backup files whose owner, mode or SHA-256 differs; on
rollback it disables candidate path activation, restores the exact unit and
config backups, waits for the old RO mount, and verifies a service-user API
listing before clearing the marker. Its mocked target-Linux exercise passed
restore, no-marker no-op and backup-mismatch fail-closed cases; `bash -n`, the
targeted Python guards and `systemd-analyze verify` passed. The helper/timer
have not been installed or armed, and production has not been switched.

Two retained disposable sentinels were rebound to live data through the
incumbent RO mount: `/_go_sberdisk_rwtest_v146stagefair_0430c95c78cd4b14/files/Release/alpha/same.bin`
(ID `1531031915`, 49,003 bytes, SHA-256
`4fe0cf823008eddbb02bc591c29aa9e97202691f7d77eb55aafa2cede1127444`) and the
corresponding `beta/same.bin` (ID `1531031909`, 65,017 bytes, SHA-256
`9647f155d5c8a03bc1e30cb2f415671a3677dfb691fcd61adbfc0b23570f96dd`). Both
current mounted reads matched the recorded size and full SHA. They are
candidate post-switch checks; the watchdog retains a 180-second deadline.

Latest auth-worker recovery, 15:56 UTC: a read-only check found the existing
interactive Task Scheduler worker had stopped after result `0xC000013A`; its
cause is not established. Before restarting it, all nine required local paths
were present, token/key ACLs had no broad read grants, the installed runner
SHA-256 matched the repository copy, the pinned VPS host key was present, and
the current credential passed verified-TLS `GET /profile` (HTTP 200). The
restricted SSH forced command also rejected a no-payload `true` probe with
`SBERDAV_TOKEN_PUSH_REJECTED`; no token was sent by that probe. The existing
task was restarted at 15:56 UTC and immediately recorded
`renewal=ok-or-not-due delivery=provider-verified`; Task Scheduler reports it
running. This restores periodic delivery while the existing JWT remains
accepted. It does not prove JWT expiry rotation, reconnect/restart/reboot
recovery, or explain the prior task termination.

Follow-up resilience fix: the installed Task Scheduler definition now has a
bounded three-restart policy at two-minute intervals for unexpected nonzero
worker exits. The runner records and exits successfully on the expected
`manual-login-required` state, so it does not consume those retries or launch
another unattended login attempt. The updated runner hash matches the
repository source; Task Scheduler reports `RestartCount=3`, `RestartInterval=PT2M`,
and `Running`. Its first post-update cycle again recorded
`renewal=ok-or-not-due delivery=provider-verified`. The static auth guard and
PowerShell parse passed. A controlled stop and a forced termination of the
manually started auth worker did not auto-restart it; both runs were restored
manually, and the latter again delivered a provider-verified token. The forced
termination's Task Scheduler result was `0xFFFFFFFF`. A separate temporary
time-triggered task exiting with code 17 did run again after its one-minute
retry interval; that task was removed. Thus Scheduler's retry policy works for
a failed time-triggered action, while automatic recovery of this interactive
auth task after an external termination remains unproven.

At 17:06 UTC, the renewal task gained a second, hourly time trigger in addition
to the interactive logon trigger. `MultipleInstances=IgnoreNew` leaves the
healthy one-hour loop as the only worker; if the worker is externally
terminated, the next hourly trigger starts it again. A temporary task using the
same repetition behavior was forcibly terminated after its first launch and
started a second instance on the next one-minute test trigger; the test task
and files were removed. The actual auth task was then re-registered from the
repository runner with two triggers, the runner SHA-256 matched
`62db20299b4f29490bb5dfb901f7cd6ec0575923de64d93094f6b35872a7776c`, and a
fresh run delivered a provider-verified token. Original task XML and runner
copies were retained with private ACLs. This validates the scheduler recovery
mechanism and installed definition; JWT-expiry refresh, VPS service recovery,
and whole-VPS reboot still need their separate acceptance tests.

GitHub CI run [49848789042](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49848789042)
passed all 8 jobs on exact package source commit
`dd99645d28877c1a979f170133ba2b1d482f8b76`. Its hosted artifact is 59,465,307
bytes with digest `sha256:21ca4a7d890dcd3d4c5160aab3bff370dc5e79483b06a73f803cb724b30a0581`.
The local A/B RC ZIPs for that source are byte-identical; SHA-256
`99bf48334d5d391db7b7463fa38bf2952f1049d10330e325b770044d6d477cce`.
The local candidate now includes a tested hourly scheduler recovery trigger
and documentation updates; its exact hosted CI run remains pending.

Quota acceptance update, 2026-12-16: the user withdrew the requirement to obtain
provider accounting details, provided a later isolated write scope showed exact
quota accounting. In the December 13 two-file scope, `UsedBytes` increased by
exactly 3,198,156,788 bytes, equal to 2,560,622,592 source bytes plus
637,534,196 final bytes; the subsequent selective purge returned exactly the
source total. See [the retained before/purge/after quota observations](SHARED_STAGING_TWO_STOCK_LIVE.md#2026-12-14--exact-cleanup-and-quota-for-the-december-13-scope).
This does not reconstruct the historical 8,537,580-byte variance in the separate
4-GiB account-wide window. Per the user's acceptance criterion, that historical
variance is now documented but is no longer a release blocker. The prepared
support question remains unsent and is not required for acceptance.

Latest hosted documentation checkpoint `dfecd69a21c5b910b939ec4bf66ef45e3bea64b9` passed all 8 jobs in run `49676620294`; its 59,460,245-byte RC artifact has SHA-256 `f193d5ce5f1219397d010c08789413824dc45cabbe90bd474504e83b9a059c05`.

Local follow-up hardens `deploy/ssh/renew-and-push-vps.ps1`: if renewal reports `manual-login-required`, the worker records `delivery=not-attempted`, preserves the existing VPS token, and exits nonzero before another hourly attempt. PowerShell parsing passed; the pinned, networkless Docker static-guard passed 5/5. At the time of this initial checkpoint the repository change had not yet been installed over the private Task Scheduler copy; the later controlled installation/restart is recorded below.

Read-only follow-up before the controlled update confirmed the installed private task copy did not contain that manual-login guard or the repository's enum-only SSH failure diagnostics. Its delivery failed at 01:43:25 UTC, then the scheduled worker recovered at 02:43:27 UTC and delivered successfully again at 03:43:29 UTC, both with `delivery=provider-verified`. The failed interval's cause remains unknown. This confirms next-interval scheduled delivery recovery only; it does not prove JWT expiry refresh, mount reconnect/restart, or whole-host reboot recovery. The task was left untouched at this checkpoint and was updated later below.

At 04:03:52 UTC, after a fresh path/ACL/host-key preflight and verified-TLS `GET /profile`, commit `9798357`'s repository runner was installed and hash-checked. The former private script was retained as a hash-verified backup. Only the Windows delivery task was stopped/restarted; its first run recorded `renewal=ok-or-not-due delivery=provider-verified` without MFA. The task remains running. This validates the updated runner's live delivery path, not JWT expiry refresh or VPS mount restart/reconnect.

Hosted CI run [49633823278](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49633823278) passed all 8/8 jobs on `6a3eff18f13a338e391a7a476a0276022af0d856`; GitHub lists the hosted RC artifact digest `sha256:f7b7530dab0d6ae2897aa949a57199f58eef5fc5c81a405f672c2b0999f153b6`. The exact local Docker A/B package remains independently verified for `bcafe382aaec994fbee7c21eb092ebb5b14df156`: ZIP SHA-256 `d08fda6703922a19d60567c6b5772e42d2a098b304d1d008dfb76e50ea0c6d87`, source archive SHA-256 `fcedcd685dfdc4b9746d51c713e83080b59a964bf8de4d84cfbda892121fecb2`, identical A/B binaries and ZIP, zero OOM events. `git diff bcafe38..6a3eff1` contains only `TODO.md`, this file and `docs/TODO_RELEASE.md`; no Go or test source changed. The hosted artifact itself was verified by GitHub's artifact digest; its inner ZIP was not downloaded locally because the configured Git credential helper had no noninteractive credential.

Follow-up documentation commit `d7c4790b200a927990655d28527786d4c8fcf121` triggered hosted run [49647066601](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49647066601). The qBittorrent/FUSE job failed at apt install with exit 100 before running the test. GitHub's public API provides no detail beyond that exit code; downloading job logs requires repository-admin access. The same exact pinned package set installed successfully in a clean local Ubuntu 24.04 Docker container. The workflow now sets `Acquire::Retries=3` for apt update/install without changing package versions. Hosted run [49648562269](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49648562269) on `b10ab9854576b51114410f3bc92c6ee50f60adca` passed all 8/8 jobs, including the qBittorrent/FUSE and long ChunkFUSE core gates. The final docs checkpoint `bb2eb81e7458ab2b1cd1d1e45b4a4b14d384f7b3` also passed all eight jobs in run [49651325994](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49651325994); its 59,459,490-byte RC artifact digest is `sha256:d521cd8e6f3a9063bbb6d8cba9fc1f415e8ca0a31f2fdafd69aa464c24c39961`. The artifact itself was not downloaded locally because the configured credential helper has no noninteractive GitHub credential.

The verified package's read-only rclone/plugin pair and `sberdisk-auth`/ChunkFUSE binaries are staged under `/opt/sberdav/releases/bcafe382aaec994fbee7c21eb092ebb5b14df156`; all five executable/plugin hashes were checked against the package manifest and `release.json` hashes to `0b275beeb4a7267fb46af3630b31a9d90719eea3269a8665f65b25fe197e19ba`. The hosted-green commit differs only by docs. `/opt/sberdav/current` now selects this release for the auth forced command; the old selector is preserved as `/var/lib/sberdav-maintenance/current-selector-pre-auth-delivery-20261215`. Only the forced importer is an active consumer of this selector on the VPS; candidate mount units remain inactive. Production `sberdav-mount.service` still invokes the pinned `d4a45c9` rclone binary directly.

The dedicated SSH key `SHA256:qV8dqV9OHz2br0uLdF5vGmdFwf2si7KhpQ2EKaZg9bI` is authorized with OpenSSH `restrict` and fixed command `/usr/local/libexec/sberdav-token-push`; the previous `authorized_keys` is preserved at `/var/lib/sberdav-maintenance/authorized_keys-pre-auth-delivery-20261215` and hashes to its exact baseline. The helper SHA-256 is `a653a1a416aafba3de22261ee9fbe31c0a60ea686c08297e45c1d8666c3fd00a`. A headless invocation and the Task Scheduler both recorded `renewal=ok-or-not-due delivery=provider-verified`. Four consecutive hourly intervals completed at 2026-12-15 21:41:15, 22:41:16, 23:41:18 and 2026-12-16 00:41:21 UTC with provider-verified delivery. This proves periodic transfer while the token is valid, but not automatic refresh at token expiry. The local and VPS Authorization values matched by in-memory digest comparison; no token or digest was printed. The VPS tmpfs token is `0600 sberdav:sberdav`.

The candidate was tested as an isolated service user: a read-only API listing returned 146 entries; a FUSE shadow mount listed 146 entries and returned `EROFS` on creation. A controlled restart changed the shadow PID `3197627 → 3198165`, after which listing and EROFS passed again. An additional no-token path-watcher simulation started a temporary read-only shadow mount when a 0600 token appeared, then passed listing/EROFS; this is a boot-path simulation, not an actual VPS reboot. All shadow mounts, `/run` units, temporary credential copies and transfer files were removed.

The production mount remains `/mnt/sberdisk`, `fuse.rclone ro`; after the 2026-12-16 reboot and one manual start it is PID `3228`, `NRestarts=0`. Its unit hash remains `92d547933ca663fdd652170f58ce2f6bc8d7bc95fc170a2a0aad6c64bf8e6197` and config hash `283bcccc89d8df9f9c94a3f48a1ad675f6bc65afd52c4829b0430b026b138532`. Exact root-only copies of both files now exist under `/var/lib/sberdav-maintenance/` and match those hashes. The old production executable/plugin hashes are recorded in the rollout review. The reboot and incumbent service restart did not switch production to the candidate. Post-reboot resource sample: SSD 68% used with 13,286,535,168 bytes free; RAM available 3,435,403,312 bytes; swap 0; OOM kills 0. No temporary mount remains. The artifact manifest remains `production_accepted=false` pending the remaining acceptance gates.

The exact switch/recovery order is prepared in ignored `dist/production-rollout-review-6a3eff1.json`, SHA-256 `9b1b3b0675503778a47ea94e7309b8b59f87058bd5e2f5484601f3a728be6c04`. It includes a one-shot 180-second rollback watchdog, hash-verified old unit/config restoration, candidate service-user listing, a pre-bound existing-file full-SHA check and EROFS verification. This is a historical plan for an older candidate and still contains the superseded quota-response gate; do not execute it. A new review must bind the current candidate and sentinel. Remaining gates: validate recovery from a future `action_required`; validate connection-loss recovery; prove automatic mount start after token delivery on reboot using the candidate path unit; complete mixed-workload endurance/fault recovery; then prepare and execute the exact reviewed rollout and obtain final acceptance. The shadow service restart, forced worker termination/hourly recovery and provider-verified auth-task delivery have passed. The old production mount is still the tested rollback target. The historical quota variance is accepted as a documented limitation under the user's updated criterion; it no longer blocks rollout.

Actual VPS reboot acceptance attempt, 2026-12-16 17:18 UTC: the host rebooted
successfully (boot ID `8683880d-57f5-471a-b87c-ba855429bd41`; boot time
17:18:52 UTC). The single post-boot credential delivery completed: the runtime
token was present as `0600 sberdav:sberdav`. As expected for tmpfs, the
production unit's first boot start was skipped at 17:19 because the token had
not arrived yet (`ConditionPathExists` unmet). Afterward the incumbent
read-only mount was started once manually and returned active as PID 3228,
`NRestarts=0`; `findmnt` showed `fuse.rclone` with `ro`, and a fresh direct
`rclone lsf` under `sberdav` exited 0. OOM kills remained zero, 68% of root
storage was used, and all three existing Docker containers were running. No
cloud writes or changes to those containers occurred. This proves host reboot,
credential redelivery and manual restoration of the incumbent RO mount, but
also exposes a boot-order gap: the currently installed legacy unit has no
active token path watcher, so it does not start automatically when delivery
finishes after the boot-time condition check. The candidate path unit has only
been exercised in an isolated systemd simulation; automatic post-boot mount
recovery remains open for rollout acceptance. The protected local task log
also records `renewal=ok-or-not-due delivery=provider-verified` at 17:21:43
UTC. No token or token hash was printed.

Forced live JWT refresh, 2026-12-16 17:55 UTC: with the actual interactive
Windows principal and dedicated SSO profile, a temporary one-shot task invoked
`sberdisk-auth auth browser-renew --force`. It recorded
`renewal=force-refreshed token-changed=yes` at 17:55:29 UTC; the protected
local token file modification time advanced. The CLI writes only after the new
JWT passes SberDisk `/profile` verification. The task and helper were removed;
no token, token hash or CLI output was retained. An earlier wrapper attempt
returned exit 1 without a status marker and left the token file unchanged; it
is retained as a failed harness attempt. This proves the forced renewal path,
not the manager's natural five-day expiry threshold: the old token was still
approximately 29 days from its unverified expiry hint.

Natural threshold live-path check, 2026-12-16 18:22 UTC: a protected temporary
credential file contained only a synthetic JWT with an unverified expiry hint
two days ahead; the real local token was neither copied nor modified. Running
`browser-renew` without `--force` entered the configured five-day refresh path,
obtained a fresh token through the dedicated SSO profile, passed `/profile`,
and changed only that temporary file. The enum status was
`renewal=natural-threshold-refreshed temp-token-changed=yes real-token-unchanged=yes`.
The temporary file, helper and task were removed. This validates the natural
threshold logic with the real renewal/API flow; no actual user token needed to
approach expiry.

Actual auth-worker termination/recovery, 2026-12-16: the Task Scheduler engine
for the exact renewal task was forcibly terminated once. Task Scheduler
recorded `0xFFFFFFFF`; the two-minute `RestartOnFailure` did not relaunch the
worker. The installed hourly recovery trigger started it at 18:05 UTC
(22:05:29 Europe/Samara); the redacted status log recorded
`renewal=ok-or-not-due delivery=provider-verified`. The VPS token remained
`0600 sberdav:sberdav`; production `/mnt/sberdisk` stayed on the same PID 3228,
`NRestarts=0`, `fuse.rclone ro`; a fresh direct API listing as `sberdav` exited
0. This proves actual-worker recovery and redelivery via the hourly trigger,
with up to one-hour recovery latency. Recovery from a future
`action_required`, connection-loss recovery and automatic candidate path-unit
mount activation after boot remain open.

Exact-source local RC package, 2026-12-16: commit
`b198ec19623c48c17fac34d73eae3573c7c1d132`, 957-file sealed source archive
SHA-256 `3e7354249960abd246b9a099bccfa8c4671b909a3337f24145397894c45c2f8e`.
Candidate A/B ZIPs are byte-identical and both pass the package verifier;
ZIP SHA-256 `b8a90c8bcd91eeeb56d0b71615b4a9bf861bac0122944d038b4fe6bcb36376c`.
The six Linux binaries were reused from the independently A/B-verified
`604cdf9` package because no Go, module, or offline build-script input changed
since binary build `9798357`. This was a source-bound package reassembly, not a
fresh binary compile: the Docker Engine pipe was absent and the restricted
execution profile could not start `com.docker.service`. The package manifest
remains `production_accepted=false`. Exact-source hosted CI remains pending
push authorization.

## Superseded checkpoint — 2026-12-15

Final-acceptance preflight (15.12.2026) completed before any reconnect/restart
test. The local auth CLI, current token file, dedicated Chrome profile, SSH
delivery key, pinned host key and OpenSSH executables are present; the token
content was not printed. The active VPS mount is still the original read-only
`sberdav-mount.service`, PID 2123201, with no restart or configuration change.
The dedicated SSH key fingerprint (`SHA256:qV8dqV9OHz2br0uLdF5vGmdFwf2si7KhpQ2EKaZg9bI`)
is absent from root's `authorized_keys`; the only listed key is unrestricted,
`sshd -T` reports `forcecommand=none`, and `/usr/local/libexec/sberdav-token-push`
is missing. Thus the hourly delivery path still cannot authenticate and there
is no active forced-command importer to receive a token.

The production mount unit runs as `sberdav` with the expected read-only rclone
binary and plugin. Its config points `token_file` to
`/run/sberdav-credentials/token.json`, which is `0600 root:root`; the service
user cannot read it. A read-only root listing from `sberdav`, using the exact
mount binary, plugin path and config, failed locally with `cannot read token`
before reaching SberDisk. The active mount process itself was not probed or
restarted. This is a credential staging/access failure in the current unit;
repair the installed credential path and forced-command delivery before a
reconnect/restart test.

A follow-up isolated the network/API question without changing the configured
token or mount: a temporary tmpfs copy was owned by `sberdav` with mode `0600`,
then the exact production rclone binary/plugin/config performed one read-only
root listing as `sberdav`; it passed and output names were discarded. The
temporary copy was removed on exit. This confirms API reachability with
correctly staged credentials, while the current configured path remains
unreadable. The candidate SSH importer now calls the already-installed
root-owned token-owner helper before importing, fixing the same root-owned-file
case; static regression validation passes. The deployed mount unit still uses
the older direct rclone command rather than the checked-in credential-staging
launcher; the production rollback baseline and exact old binary/plugin pair are
preserved. No production service or unit was changed.

Final executable preflight found that `/opt/sberdav/current` selects release
`052ec614da6f80b5c1c7860a6dacfbc532ad43d2`; its `sberdisk-auth` SHA-256 is
`2ae5dac218acd18762350bd995b39a0e77f95f31168d1e698465118c342813e1`. Its
`token` command rejects `--verify`, so it is incompatible with the verified
forced importer even though the provider API succeeds with the correctly
staged token. No import was attempted. The importer/key change must wait until
the compatible, verified RC CLI is staged in an isolated version directory;
the existing `/opt/sberdav/current` selector and production mount were not
changed.

The corrected local Docker A/B RC build passed for exact commit `5d72ad2`
(957 source files): two builds matched byte-for-byte, all six binary/plugin
hashes matched the hosted `13bf25a` artifact, package verification passed, and
the RC ZIP SHA-256 is
`902c3c6af87a4670779e5444d9991d23b14c21aba42bdcd5eedc67aaf83d4843`.
Peak measured memory was 770,248,704 and 588,271,616 bytes, with zero OOM
events. This confirms the `core.autocrlf=false` archive fix locally. Hosted CI
has not yet run on `5d72ad2`; the verified artifact still says
`production_accepted=false`.

After fixing the SSH importer ownership handoff, the exact source at
`45a890154b0929f086b21d252d9b261a9c0561d2` passed another Docker A/B package
run. Both Linux/amd64 builds matched byte-for-byte; the exact package verified
and has SHA-256
`562d37b21c23b00219dee2cc5daa7117eb6c4dd374a935aefb5021b5b49a2c94`.
Source archive SHA-256 is
`d42249820cb9013ef74cf22326776a8c424ae356d7060324dbbfbf9a66092616`;
all six binary/plugin hashes match the hosted `13bf25a` artifact. Peak memory
was 576,278,528 / 564,707,328 bytes, with all memory events zero. The sealed
artifact manifest still says `production_accepted=false`; hosted CI for this
commit has not run.

The exact documentation checkpoint `a037b7163b116a1c98aaa9efeffbe7be07c4c86a`
also passed the full local Docker A/B workflow and independent package verify.
Its package SHA-256 is
`426f9b748bd81c95c1a53d40ab0e74eef3c5c800ebfce8f22352039cb4f6d4d4`.
Both builds matched; peak memory was 586,915,840 / 569,618,432 bytes and OOM
counters were zero. Hosted CI for this exact source and its package is pending.

Hosted run `49626951231` subsequently tested commit `a037b71`: seven of eight
jobs passed, including Windows journal, all SDK/FUSE jobs except the core
selection, qBittorrent, both rclone jobs and RC packaging. The sole failure was
`chunkfuse-core`, `TestV118KernelReadOnlyMountBlocksMutations`: read/EROFS and
manifest assertions completed, but teardown's ordinary unmount did not stop
the server within 10 seconds; `TempDir` then reported the mount was still
read-only. The failure is in kernel-test teardown, not an observed product
data mutation. The test now logs normal-unmount errors and attempts lazy detach
if the mount remains. This change awaits fresh hosted CI; no provider/VPS test
was started from this failure.

Current source commit `bcafe382aaec994fbee7c21eb092ebb5b14df156` passes the
corrected local Docker A/B RC workflow and independent package verification.
The ZIP SHA-256 is
`d08fda6703922a19d60567c6b5772e42d2a098b304d1d008dfb76e50ea0c6d87`;
source archive SHA-256 is
`fcedcd685dfdc4b9746d51c713e83080b59a964bf8de4d84cfbda892121fecb2`.
Both builds matched, the six binary/plugin hashes match the green hosted
`13bf25a` run, and memory peaks were 587,182,080 / 558,096,384 bytes with all
OOM counters zero. A `linux/amd64` compile-only build of the ChunkFUSE package
also passed. The kernel test itself awaits a fresh hosted run; the package
manifest still says `production_accepted=false`.

The newer documentation checkpoint `ca5d48a092141f03dcc9d30af1e48fe0f2233c22`
also passed the full Docker A/B workflow and package verification. Its RC ZIP
SHA-256 is
`ad70673e7b3c3948f8f5b1d36f32ce009a11aa0b8cf31497bf6dd816a8471b08`; both
builds matched byte-for-byte, all six binary/plugin hashes matched the prior
hosted RC, memory peaks were 584,323,072 / 568,066,048 bytes, and OOM counters
were zero. Hosted CI for this exact commit is pending. The docs-only checkpoint
does not change product binaries; the manifest retains
`production_accepted=false`.

The user's attended Sber ID/MFA login and one forced headless renewal have
already succeeded on the dedicated Chrome profile; the resulting JWT passed
verified-TLS `GET /profile`. The staged `bbc853e` read-only candidate also
passed a one-byte read and kernel `EROFS` on the existing isolated test final.
That credential handoff and shadow smoke did not change production: the
original read-only mount remains PID 2123201 with zero restarts.

The auth CLI now supports `token import --verify`: it checks the supplied JWT
with the provider before saving and skips an identical credential file. A
one-shot SSH delivery through a temporary `restrict` forced-command key passed:
the fixed shadow importer verified `/profile` over normal TLS and stored the
token on tmpfs as `sberdav:sberdav 0600`. The existing-SSH host key was pinned;
no token was put in an argument, output, or persistent VPS storage. A separate
Windows run-loop invocation recorded `renewal=ok-or-not-due` and
`delivery=provider-verified`. The candidate FUSE shadow service read the target
final, returned `EROFS` on a write probe, restarted once successfully, then
passed the same read and `EROFS` checks again with zero restarts. Its known
nonfatal rclone missing-overview diagnostic remains. The temporary authorized
key, token, helper, candidate binary and service state were removed; the
original `authorized_keys` SHA-256 was restored exactly. The Windows Task
Scheduler path was exercised separately and is not installed now. A controlled
task run reached the forced command but failed because the test helper was
missing at its pinned path. The next run reached the helper but `sberdav`
could not traverse the root-only test-binary directory. After correcting that
directory, direct provider verification timed out at 45 seconds; the task was
not rerun. The task and loop process were stopped. Therefore the prior one-shot
delivery/FUSE smoke remains valid evidence, while scheduled delivery remains
unproven. Local Go tests, `go vet`, Windows/Linux CLI builds, PowerShell parsing
and service-script guards passed.

15.12 follow-up after the user's fresh Sber ID login: the stored dedicated
Windows profile, JWT, SSH key and renewal script were present. Installing the
project's logon/hourly Task Scheduler entry succeeded. Its first run reported
`renewal=ok-or-not-due` but `delivery=failed`; a read-only SSH probe confirmed
that `sshd` rejected the dedicated delivery key (`Permission denied`). The
loop was stopped and the scheduled task removed, so no blind hourly retries
remain active. No token was printed. The earlier one-shot delivery and shadow
FUSE read/`EROFS` evidence remain valid; unattended scheduled delivery is still
open and requires the restricted key to be provisioned on the VPS.

Production was not switched: its read-only mount remains PID 2123201 with zero
restarts. The existing mTLS watcher/overlay remains unavailable on this VPS;
reconnect, expiry, unattended task operation and reboot recovery are still
unaccepted.

A single read-only quota recheck on the original 4-GiB ledger returned
`used=111,749,848,852` and `available=1,019,974,033,644` bytes. The sample is
82,113 bytes above the separate 11-hour endurance post-purge snapshot, matching
the previously identified concurrent replacement-object delta. It does not
resolve the historical 8,537,580-byte difference between the exact 1,491-source
purge sum and account-wide quota reduction. The original ledger advanced by
one operation and zero payload bytes; no cloud mutation occurred. The final
technical conclusion and anonymized support draft are in ignored
`dist/quota-observer-4g/`. The user decided to keep release blocked pending a
SberDisk support answer; the draft has not been sent and acceptance criteria
were not relaxed.

The current source candidate `13bf25a30894ce867c69d826d052c334700704b1` is
on `origin/main`. Hosted Actions run `49609690744` completed successfully with
all 8 jobs, including `offline-rc-package`. GitHub lists artifact
`16912283013` (`sberdav-internal-rc-13bf25a30894ce867c69d826d052c334700704b1`)
at 59,445,293 bytes with 14-day retention. The downloaded outer artifact is
retained under ignored `dist/ci-offline-rc-github-49609690744.zip`, SHA-256
`032c73eee71687efcfc1dffdea1e1d84fe4d193467183681552969684199d5f2`. Its
three-entry inventory and both `SHA256SUMS` records passed. The packaged RC
ZIP is 59,443,428 bytes, SHA-256
`ac2e335c229deda573140697d9b5853c9cc0d6ef4c9630d957cf5f02200edc63`; the
independent `scripts/package_offline_rc.py verify` passed for exact source
commit `13bf25a`, 957 files, linux/amd64, six binary/plugin hashes, source
privacy scan and `production_accepted=false`. The CI packaging job passed on
that exact commit; its script performs two builds and byte-compares them.
This verifies reproducible packaging, not production acceptance. The earlier
run on `01eee7d` had no retained artifact and is superseded by this run.

A separate local Docker A/B build of the exact `13bf25a` source produced the
same six binary/plugin hashes, but its package ZIP differed because Windows
Git's global `core.autocrlf=true` changed 109 files in the embedded `source.tar`.
File metadata matched; the content differences were line-ending conversions.
A read-only `git archive` probe with `core.autocrlf=false` reproduced the
hosted `source.tar` SHA-256 exactly
(`1693931037a6b489e7fb805e7941f853b4c1e49d30912d6130e853d11eb57286`). The
packaging script now pins that Git setting. The corrected local Docker A/B
build on `5d72ad2` passed and package verification succeeded; its ZIP SHA-256
is `902c3c6af87a4670779e5444d9991d23b14c21aba42bdcd5eedc67aaf83d4843`.
Do not distribute the diagnostic Windows ZIP. Fresh hosted CI for the fix is
still required; the hosted Linux artifact above remains independently verified
for its exact source commit.

Unattended auth/reconnect/reboot acceptance and production rollback remain
open. At this checkpoint, the user had chosen to keep the 8,537,580-byte quota
discrepancy as a release blocker pending a provider answer; that decision was
superseded on 2026-12-16 by the documented exact-write-accounting criterion at
the top of this file. The support draft remains unsent and is no longer needed.
After the shadow auth test, VPS production remained unchanged: about 12.1 GiB
disk free, 2.37 GiB RAM available and no swap; temporary test files and mounts
were removed.

The current source `01eee7d3c2a8eed8d699f158bd32edcaf85193a7` was sealed and
passed the source-content audit (957 files; archive SHA-256
`1caf6c982768f1ce7a8749aef85aa1a1b1f26bf8b44fe340aff0ffe1e915ee01`). This
is retained under ignored `dist/rc-current-01eee7d3c2a8eed8d699f158bd32edcaf85193a7/`.
It does not build the six release binaries or ZIP. The documented offline build
could not start because Docker Desktop's daemon/service is stopped and the
current Windows execution context cannot open that service. No candidate
package was produced for this HEAD.

## Current checkpoint — 2026-12-14

The v1 acceptance contract requires JWT replacement without unmounting. A
source review found the staged native mount unit used a `LoadCredential`
snapshot and restarted FUSE after each token replacement. The candidate unit
now reads the protected tmpfs file directly through the backend's existing
per-request credential reload. Its privileged pre-start helper accepts only a
regular root/`sberdav` `0600` bootstrap token; the path unit starts an absent
mount and does not restart an active one. The obsolete refresh unit was removed
from the candidate source. Windows static unit checks passed. A native Ubuntu
synthetic-only systemd probe showed path-triggered first start, a root-owned
token handoff and a second atomic token replacement read under the same PID
with `NRestarts=0`. The first probe failed before service start because `/run`
is `noexec`; the corrected `/bin/sh` fixture passed. All temporary units and
fixtures were removed; the real token remained `root:root 0600`, production
RO PID 2123201 and the live endurance actor stayed unchanged. Evidence is in
ignored `dist/auth-same-mount-vps-20261214/`. Actual renewed JWT, FUSE reads,
private overlay and reboot acceptance remain open. The older restart-unit
checkpoint below is historical and is superseded by this source candidate.
The focused rclone `TokenFile` test passed on Windows using the same source
instance across atomic replacement. Native `systemd-analyze verify` returned
exit 0 for the exact candidate mount and path files (SHA-256
`ed1f43ebfaee14c02e9138d63f4161c582a766359df53b9d360784610d3e0be5`
and `d31da8867112ec671dd810db12b47b3a18f8e75636c661ef78f4236a5f44c105`).
Those temporary copies were removed, reclaiming 12,288 SSD bytes by `df`.
The first local Go attempt was blocked by sandbox write denial to the user
module cache; the same focused test passed with approved access to that cache.

Current SDK follow-up: a loopback reproducer confirmed metadata retry can
reuse a stalled HTTP/2 connection if another response body keeps it busy.
Both ordinary and read-only old-client cases failed with two requests on
one connection. The admitted timeout/reset retry now clones the standard
transport into a separate pool, preserving TLS/proxy/redirect/timeouts and
the read-only wrapper, with keep-alive disabled for the retry. Existing
attempt counts, caller deadlines, payload reservations and mutation paths
are unchanged. Custom transports retain their previous behavior. The fixed
case used two connections, returned metadata, and finished the held response
without losing bytes. This is a confirmed SDK defect; the older VPS source
deadline log does not prove that particular incident had this cause.

Focused race passed in 9.562s; full SDK race (including the real read-only
constructor regression) passed in 64.681s. ChunkFS race passed in 76.979s;
format, SDK/ChunkFS/FUSE vet and Linux owner build passed, with no OOM.
Negative control, isolated sources, raw logs/state and candidate binary are
retained in ignored `dist/metadata-busy-h2-20261214/`. This SDK candidate
subsequently passed hosted run `49324523862` for exact commit `052ec61`.
Its paired six-artifact RC passed local verification (59,429,192-byte ZIP,
SHA-256 `e408fa02cf19354bc9385afc4a44de932d28bfa98b79b64daae28bc0eaa17fb6`)
and the RO pair is staged inactive in `/opt/sberdav/releases/052ec614da6f80b5c1c7860a6dacfbc532ad43d2`.
No production selector/unit was changed. A bounded GET-only canary using the
packaged owner passed six independent seed ranges and EROFS in 18.204s;
all 4,903 protected files remained unchanged. Ledger advanced by 196,608 bytes
and six operations to 48,664,640,924 / 96,000,000,000 bytes and 25,132 ops,
without reset/refund. This is healthy-provider range proof, not another full
file SHA or a forced live HTTP/2 stall. The first canary correctly refused
a different mountpoint before ledger spend; its failure is retained, and the
distinct v2 used the queue's original immutable mountpoint. Raw evidence:
ignored `dist/metadata-busy-h2-20261214/live-v2-evidence/`.

The independent 608 MiB actor remained pinned to `6eec3bb` (scope
`cfcb458624daf41c`), with 64 GB / 50,000-op and 12h/13h/14h bounds. It
**FAILED after 1,937.58s**, not on the increased budget: the source SDK
reported `stage=visibility cause=not_visible uncertain=true`; FUSE rejected
writes with EIO. Do not equate this with the separately confirmed HTTP/2
defect. No actor was restarted, no unknown POST replayed, and no active
binary was replaced. Original ledger is retained at 1,816,133,632 bytes and
866 operations. Independent teardown found actor/guard cgroups and test
mount absent, with production RO PID 2123201 and zero restarts.

The frozen state has 350 current/retired references, 351 SDK owned receipts,
381 staged records and two Volume pending blocks; no final exists. One
pending block has a receipt, while the other corresponds to the sole SDK
pending v4 record. That record preserves its pre-dispatch 2,097,152-byte
SHA-256 and `multipartAcknowledged=true`; this is not yet a confirmed owned
receipt. All original evidence is retained. The 33,752,137-byte frozen
snapshot has SHA-256
`ba43ec7e6ecfa85f2c22862b7d8a4975f5dc056a859a517806a5c553538de22b`,
saved locally under ignored `dist/endurance-budget64-v2-20261214/` and on VPS.
Next is an exact GET-only pending-upload inspection with the existing SDK
verifier; neither metadata alone nor this snapshot authorizes quarantine
clearing or retrying the POST. Full mixed endurance remains open.

**v1 is not ready for production.** The 4 GiB stock publication, cleanup of all
1,491 source chunks, independent cold full-SHA read, and EROFS check passed.
The source plan sums to 6,253,707,264 bytes; provider `UsedBytes` fell by
6,245,169,684 bytes, a shortfall of 8,537,580. All 1,491 reviewed source
proofs have unique `(SHA-256,size)` pairs, so content duplication within that
set does not account for the difference. Its historical cause remains
unproven; under the user's later acceptance criterion, a separate isolated
scope's exact write/quota match means this is no longer a release blocker.

The December 13 local CI run exposed stale recovery assertions after the
GET-only cleanup change began safely settling an uncertain source deletion as
`retained` instead of returning `ErrPending`. The corresponding tests now
assert the exact retained source, partial transaction phase, durable cleanup
fence, unchanged final bytes and single original POST; purge-mode expectations
remain unchanged. The cache concurrency fixture now admits its existing
32-reader test load without changing the production request bound. These are
test corrections only. Seven targeted recovery tests passed under `-race` in
42.050 seconds; the complete ChunkFUSE suite passed under `-race` in 821.135
seconds and `go vet ./...` passed. Hosted execution subsequently passed as
recorded below.

Hosted run `49161244664` on the prior `origin/main` (`06f4b63`) passed seven
of eight jobs. The `chunkfuse-stock-crash` job's session and acknowledged-body
SIGKILL recovery tests passed; its final log assertion failed because Go
indents nested subtest `PASS` lines. The exact preserved hosted log was checked
against the corrected POSIX grep locally. This commit updates that matcher to
accept leading whitespace. Hosted run
[49212665711](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49212665711)
subsequently completed successfully on the exact commit
`723f380c454100f9e71413312ebe5e54ac075a16`. All eight jobs succeeded:
SDK, Windows journal, ChunkFUSE core, stock crash recovery, qBittorrent FUSE,
rclone plugin, rclone plugin FUSE, and reproducible offline RC package.
The public jobs API was independently checked on 2026-12-14; its response
is retained under ignored `dist/postpurge-shared-c2f4920f-20261214/`.
This closes hosted execution for that source commit; production acceptance
and real-provider gates remain separate.

A local deployment ZIP for that same commit passed the existing independent
artifact checks: 59,408,589 bytes, SHA-256
`e905e78aaa9ea27b7ff0324a9ee088dd1211a8f9cba192814dd64397bf05a24e`.
Its six binary/plugin hashes equal the previously audited `4edb11c` build.
The exact-source RO pair is staged inactive on the VPS; production service
and mount were not switched. Removed upload duplicates reclaimed 59,461,632
bytes; SSD remained 72% used with 11,795,542,016 bytes available. See
[the deployment artifact record](OFFLINE_RC_BUILD.md#2026-12-14-deployment-artifact-from-hosted-green-723f380).

Read-only rollback preflight found the actual production pair at
`/opt/sberdav/releases/d4a45c9`, not behind `/opt/sberdav/current` (which
is not a symlink). Original rclone SHA-256 is
`575e9b8f47592f6ab821d2ccd75efc2ce20820cee5ba57bee8690c108e348793`;
original RO plugin SHA-256 is
`2437c174ca439376569cada6ab655ecbdffa80de5ee3f9cf5e104b160dab9ff0`.
Unit/config hashes and credential mode, without credential content, are
retained in ignored `dist/postpurge-shared-c2f4920f-20261214/rollback-baseline.json`.
Changing only a release symlink would not update the existing production
unit. Its actual old pair and secure credential-loading path subsequently
passed a scoped fresh-start proof as recorded below. Production remains
unchanged; staged/fresh-start evidence alone does not establish actual
production activation/rollback acceptance.

At 15:11 UTC the original `d4a45c9` rclone/plugin pair ran as `sberdav` in
an isolated read-only systemd mount of the disposable scope's `files/` tree.
Both old artifact hashes were pinned, and `/proc` mapping confirmed the
actual old plugin loaded. Systemd loaded the existing root-owned token;
`ExecStartPre` staged a `0600 sberdav` copy in its private runtime. The two
expected names/sizes, one-byte reads of alpha/beta, EROFS, unmount and runtime
cleanup passed. This is a startup/rollback-prerequisite proof, **not** a new
full-SHA proof, actual production switch, or unattended-auth acceptance.

Controller invocation `4712decff9d44cb5b530bfca31614dd7` and worker both
ended inactive/success with no restarts. Worker peak was 15,687,680 bytes,
memory events were zero; controller journal reported a 53.2 MiB peak and no
swap. Independent local verification matched all 4,903 protected files and
the unchanged production PID/unit/config/old-binary hashes. Original ledger
reservations advanced, without reset/refund, by 637,534,212 bytes and 48
operations to 48,664,444,316 / 96,000,000,000 bytes and 25,126 operations.
Those are conservative external-reader prepayments, **not measured HTTP
traffic**: the verifier requested two bytes, with 64 KiB VFS chunks and no
disk cache. Sixteen exact local reservations and unused spend are retained.
The provider received no mutation request. The old custom host emitted its
known nonfatal missing-overview diagnostic; the FUSE/read/EROFS/exit checks
all passed independently of that message.

Four completed helper duplicates were removed after evidence retention,
reclaiming 28,672 bytes. SSD remained 72% used with 11,792,855,040 bytes free;
RAM available was 2,278,621,184 bytes, swap off. Both test cgroups, the
temporary unit file and credential runtime are absent. Production is still
RO at PID 2123201 and zero restarts. Exact action, raw journals, reservations,
before/after inventories and terminal results remain in ignored
`dist/rollback-d4-20261214/evidence/` and the original VPS scope.

Separate post-purge acceptance of the December 13 shared scope completed:
both finals (637,534,196 bytes total) passed full cold FUSE SHA-256 and EROFS.
All 1,221 sources have confirmed permanent purge receipts; measured quota
release is exactly 2,560,622,592 bytes. The entire scope reconciles to the
original account-quota baseline, leaving exactly the finals' size after purge.
Independent before/after comparison matched all 4,903 protected files.
The cumulative ledger is 48,026,910,104 / 96,000,000,000 bytes and 25,078
operations, without reset. Audit invocation
`b13a1a553b6d45edb8c7cf502a0c9aac` ended inactive/success, test mount/cgroup
absent, no restarts and observed peak 54,210,560 bytes with memory events zero.
Production remained RO at PID 2123201. Five completed helper duplicates
reclaimed 24,576 bytes; latest SSD free space was 11,794,632,704 bytes (72%).
The original stock actor remains failed at its source-review deadline;
uninterrupted mixed endurance and wider fault acceptance remain open. See
[the exact scope record](SHARED_STAGING_TWO_STOCK_LIVE.md#2026-12-14--exact-cleanup-and-quota-for-the-december-13-scope).

The separate retained shared-endurance beta cleanup has completed all
625/625 source GC and purge operations. Its 1,310,720,000-byte source sum
matches the measured quota release; the protected final remains intact.
The detailed terminal evidence is recorded below. This supersedes the older
beta-planner-running checkpoint, whose recorded time was inconsistent with
the terminal timeline; it is not evidence of a currently active planner.

The historical candidate `4edb11c1a6f0c86b14b61bb983f0708c2c298bb2`, which
includes the credential-staging restart fix, now also passes the local
reproducible RC package gate. Its sealed source has 953 files / 9,175,040 bytes;
two six-binary Linux/amd64 builds and two 59,395,095-byte ZIPs matched exactly
(SHA-256
`fce5da4d322399317dbbe74902b5c582c0addf41788ac4a4f67ec1e3e1f5b774`). Both
builds recorded zero OOM events. Its successor `723f380` has the hosted CI
and inactive staging evidence above. Production rollout and rollback remain
open; the package manifest remains `production_accepted=false`.

After local hash verification, the exact completed 771,239,404-byte remote
build tree and its unused builder image were removed. VPS `df` free space
increased by 790,732,800 bytes to 12,082,262,016 (71% used). The shared
3.797-GB Docker build cache was retained; no broad prune ran. The production
read-only mount remains on PID 2123201 with zero restarts.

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

A separate two-job purge transaction is terminal `complete`: 1,235 source
purges are confirmed, one earlier uncertain target remains protected in Trash,
and all 1,236 entries are accounted for. The observed `UsedBytes` decrease was
2,589,978,624 bytes versus 2,589,982,720 bytes implied by confirmed source
sizes, a 4,096-byte shortfall. All planned sources are 2 MiB, so per-object
4 KiB rounding does not explain it. The controller wrapper reported a false
failure because it did not accept the owner's correct terminal phase; the
independent offline audit verified all 20 receipts for its final 10 targets.
The transaction was not replayed. The 82,113-byte two-stock discrepancy was
later reconciled to a concurrent owned replacement scope. A separate owned
4-KiB SberDisk canary was created at 15:18:23 UTC on 2026-12-05, between this
transaction's 11:19:43 `quota-before` and 22:33 `quota-after` samples. Its
independent verified-TLS GET review confirmed provider ID `1529965128`,
`/_go_sberdisk_rwtest_v133owner_6b2a1fb6e3d94c7a/files/owner-bound.bin`, size
4,096, and SHA-256
`c79513a4b6b8d0813796f557d2336f00938b501152aba9cc40e9a2f0c9fde121`.

A fresh verified-TLS review on 2026-12-13 found the same active ID, size and
SHA. Its owner receipt was unchanged, pending count was zero, and no cleanup
had previously been attempted. The exact canary was then soft-deleted once
and selectively purged once under a one-ID SDK guard. A final GET review
confirmed absence from the active namespace and Trash, with owner, attempt
and completion receipts preserved. Across 43 GETs and those two POSTs,
`UsedBytes` fell from 109,736,504,939 to 109,736,500,843 (exactly 4,096 bytes);
total quota and Trash bytes were unchanged. This measured release strongly
reconciles the historical shortfall to the concurrent canary. The historical
`quota-after` sample did not include an object inventory, so presence at that
exact instant is not directly recorded; the discrepancy is reconciled by the
matching in-window creation and exact later quota release. The separate 4-GiB
cause remains unresolved. Full evidence is under ignored
`dist/p0-02-current-review-20261213/` and in the VPS owner journal.

After this action, two completed VPS-only operational test binaries were
removed after their SHA-256 values matched retained local copies and no
processes referenced them. `df` free space increased from 12,019,642,368 to
12,050,255,872 bytes (30,613,504 bytes); logs, plans, SDK receipts, cumulative
ledgers, and recovery evidence were retained. VPS is 71% used with
12,050,255,872 bytes free; available RAM is 2,565,636,096 bytes, swap is off,
`oom_kill=0`, and production read-only mount PID 2123201 has zero restarts.

The 608-MiB two-stock actor produced both finals and passed the independent
full-SHA cold FUSE/EROFS audit, but its final account-quota assertion failed:
observed usage exceeded the two finals plus 1,249 planned source objects by
82,113 bytes. A later strict GET-only inventory enumerated exactly 1,251 files
and four folders in the endurance scope. Its 1,249 chunk objects and two
finals matched the plans by path, ID and size; the 1,251 ownership receipts
matched IDs, sizes and SHA-256, with no pending receipts. There were no extra
or missing provider objects. The 17-page inventory and reconciliation are
preserved under ignored `dist/vps-cleanup-20261213/`; the cumulative ledger's
payload bytes stayed at 14,269,218,768 and its operation count advanced from
6,380 to 6,448 for bounded GET reservations.

The quota window was account-wide. An independent owned replacement-crash
test created two files after the endurance `quota-before` sample: a 65,712-byte
candidate and a 16,401-byte backup, totaling exactly 82,113 bytes. Their
recorded purge attempts and provider-absence confirmations occurred at
03:52 UTC, after the endurance `quota-after` sample at 00:57 UTC. Thus
3,256,959,157 observed account bytes minus those concurrent 82,113 bytes equals
the planned 3,256,877,044 bytes exactly. This reconciles the quota arithmetic;
the original test's raw exit remains `FAIL` because its assertion did not
exclude other account activity. Do not replay it. No quota snapshot was taken
after the later replacement purge, so its quota release remains unverified.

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
handoff to VPS tmpfs passed. A second read-only `GET /profile` on 2026-12-13
using the current VPS token returned HTTP 200; the probe used a SHA-verified
CLI from `/var/tmp` because `/run` is mounted `noexec`, and its temporary file
was removed. The token remains `0600 root:root`, so the `sberdav` mount user
cannot read the source path. The current mount process continues running from
its earlier credential state. A transient, non-network systemd probe passed:
systemd loaded a private credential copy from the root-owned file, and
`sberdav` could read that copy; the original stayed `0600 root:root`. The local
mount template uses `LoadCredential` and stages it into a dedicated mode-0700
runtime directory as a mode-0600 `sberdav`-owned file; this preserves the
backend's strict token permission check while keeping the source token
root-owned. A real read-only rclone listing through a transient systemd service
returned three entries from the owned test scope. The previous failure was a
local ACL/mode mismatch, not rejected authorization. Focused auth-unit tests
passed (2 pass, 1 POSIX-only skip). A temporary systemd unit then mounted only
the owned test root `/_go_sberdisk_rwtest_shareden_d3a410c402874785`: the FUSE
view exposed three files totaling 639,631,348 bytes, opening the first byte of
each succeeded, and a create attempt returned `EROFS` (errno 30). The mount
reported `ro`; no provider mutation occurred. The temporary service was stopped
and FUSE unmounted. Its SIGTERM exit 143 was initially classified as a unit
failure; the candidate production unit now declares 143/SIGTERM successful, and
a transient systemd signal check passed. The production unit is still not
installed; the VPS production mount remains on its older direct-rclone form,
and the auth watcher is not installed. Headless renewal still returns
`action_required`; unattended refresh, reconnect, expiry, reboot recovery and
credential rotation remain open.

A source review found a credential-rotation defect in the candidate units:
`PathChanged=` activated the long-running mount service, but a start activation
does not restart an already active unit, so systemd would keep its old
`LoadCredential` snapshot. The path unit now activates a dedicated oneshot that
restarts the mount, causing systemd to load the atomically replaced token. On
2026-12-13 an isolated transient systemd 255 test in `/run` proved atomic
replacement changed the dummy service PID exactly once; all test units and
tmpfs files were removed. Production mount PID 2123201 remained active,
read-only, and at zero restarts. The local unit contract check was updated;
candidate deployment and actual renewed-token FUSE reads remain open.

For this read-only probe, the temporary candidate rclone and plugin were
SHA-verified (`486091bc…ae424`, `e4ad8b92…a5354`) and removed afterward; the
one-shot token copy and temporary service unit were also removed. VPS SSD free
space was 11,834,109,952 bytes before cleanup and 11,890,204,672 afterward
(72% used); removing the two candidate binaries reclaimed 56,049,664 bytes by
`df`. RAM available after the probe was 2,347,155,456 bytes, swap was zero,
`oom_kill=0`, and production mount PID 2123201 had zero restarts. No test actor
or transient unit remains.

A read-only VPS runtime audit on 2026-12-13 found that the enabled unit still
runs the old direct command `/opt/sberdav/releases/d4a45c9/bin/rclone`; the
repository launcher/helper has not been installed. The current production
mount stays read-only at PID 2123201 with zero restarts. No service, token
ownership, network, or mount changes were made. No Tailscale or WireGuard
interface is configured, and effective sshd policy is `AllowTcpForwarding
no`. A `systemd-analyze verify` of the candidate parsed its credential
directives but could not resolve the not-yet-installed launcher path, so
deployment-level unit verification remains open.

After removal of the exact completed RO-stage files, VPS free space rose from
11,715,727,360 to 11,890,724,864 bytes (72% used). Later auth and launcher
checks used only short-lived `/run` and `/var/tmp` files; the latest sample is
11,890,593,792 bytes free, 2,450,997,248 bytes RAM available, swap 0. The
production read-only mount remains PID 2123201 with zero restarts. No test
actor or transient systemd probe remains. The 9,372-byte unit-test bundle and
the two 13,556,493-byte CLI copies were removed; logs and recovery evidence
remain local under ignored `dist/`.

The previous sealed source archive and reproducible internal package are for
`1eb669e280d26d8bf77287f964d9e530308f8bb6` (952 files, archive SHA-256
`82a9b5b78c640c7c53b220ca2801b287554de4dab05ab2c4b62a68a70631b8d9`). Two
independent pinned Go 1.26.11 builds and two ZIP assemblies matched; the ZIP is
59,390,312 bytes with SHA-256
`07efa51f8f11c9c6a24047d015d1218b35138bc85391d42be41df6a035d3b83d`. The
artifact manifest has `production_accepted=false`. The retained-GC purge-planner
regression passed `-race` on VPS in 3.041s. At the time of hosted run
`49073157222`, local `main` and `origin/main` were both at `df7776c`; that run
failed the repeated
read-only replacement-inspector selection. The fixture supplied a `t.TempDir()`
whose mode did not satisfy the journal's `0700` requirement. A local fix now
sets that mode explicitly; the selection passed five times with Linux `-race`
and five times on Windows, with ten explicit PASS lines on each platform.
The fix is committed locally; hosted rerun is pending, and this commit is not
yet pushed. The artifact manifest remains
`production_accepted=false`.

On 2026-12-13, current committed HEAD `53a8e47c08858a25cba87cb71a9221b1d5a78a4d`
passed the existing local offline RC package workflow. The sealed source
archive contains 952 files and has SHA-256
`c37d33830b7442761aad126604d71e178a5b00acebc2f43591c2e1ba98ba3b95`.
Two pinned Go 1.26.11/linux-amd64 builds produced identical SHA-256 values for
all six binaries/plugins; their cgroup peaks were 698,273,792 and 566,304,768
bytes, with every OOM counter zero. Two independently assembled and verified
59,394,951-byte ZIPs matched byte-for-byte, SHA-256
`115f9817538c10642056e8fec95d0c29b20f3039fcbf2eb12560bd2e7fcebb22`.
The result is retained in ignored `dist/offline-rc.D4jEW6/`. This closes the
local A/B packaging subgate only: the manifest still says
`production_accepted=false`; hosted CI for the current HEAD, publication,
deployment and rollback remain open.

Before the local `LoadCredential` handoff change, commit `429702ab1ddc3b92c6de3f23600e6c8de000307f` was independently built twice from a sealed 952-file archive (SHA-256 `7a6a2a0d192a2e514ba8a37e86b866c549379642040fa5ea3fc1d64c7876d34e`). Both six-binary inventories and both 59,392,225-byte packages matched; package SHA-256 was `394cb3733c4fea4a136a4dc9a8ac250b04b2fbbe0dc8732a025d5f9ea65307a6`. An isolated RO stage smoke passed selector, manifest, provider list and plugin hash checks. The package was not installed into the production selector or mount, and its manifest remained `production_accepted=false`. Results are retained under ignored `dist/rc-current-429702a/`; the newer credential handoff change has not yet been included in a sealed build.

An earlier internal Linux/amd64 RC for HEAD `62cf1e5` was built twice from the
same sealed source archive on the 1 CPU VPS using a pinned Go 1.26.11 image,
no network and a 1.5 GiB container memory limit. Both builds passed artifact,
ABI, plugin-isolation, dependency and OOM-counter audits. The six binary
SHA-256 values matched exactly; measured cgroup peaks were 882,171,904 and
410,173,440 bytes, with all OOM counters zero. Both independently packaged
ZIPs matched byte-for-byte (`070cc6ce92822260888f87b8e80982612001ec062f5cfe90b74928c6d800503c`).
That package was internal and `production_accepted=false`.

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

After the 2026-12-13 bounded CI fixture reproduction and cleanup, the VPS had
11,891,044,352 bytes free (72% used) and 2,563,588,096 bytes available RAM;
swap remained disabled. The race container exited 0 with `OOM=false`; the
production read-only mount stayed active at PID 2123201 with zero restarts.
Only the exact completed diagnostic containers and `/var/tmp` source bundles
were removed, freeing 109,449,216 bytes by `df`; logs were copied to ignored
`dist/ci-diagnose-df7776/`. Its local Windows Go build cache (115,768,045
bytes) was also removed after the five-repeat check; the test logs and sealed
source archive remain.

## 2026-12-13 — Beta source GC completed; initial purge review attempts

For the owned test scope `/_go_sberdisk_rwtest_shareden_d3a410c402874785`,
the reviewed GC plan (SHA-256
`fea50720344eac0e747f9891c29c290779a29175a150db4d25cb6d5f8d74fc53`)
completed: all 625/625 exact source IDs, totaling 1,310,720,000 bytes, have
confirmed soft-delete receipts. Independent local validation matched every
transaction target to the reviewed plan. The final `files/beta.bin` remains ID
`1540756599`, 301,989,859 bytes, SHA-256
`3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f`; its
manifest has zero source references and `GCDone=true`. GC transaction
SHA-256 is `625a38a5c19c07181698641995fcc4fed506a2d2bb9540f6a43941fbcdf69fda`;
manifest SHA-256 is
`168f2ab82f1999a8dc0b3362a775c8e2e3049cd03e5316193b40f6240bbd99ba`.

For current HEAD `b0f15743c966c8e96bd631875e72cdd9a93eac9f`, the sealed source
archive audit passed (952 files, 9,144,320 bytes; SHA-256
`14aa4b34552a7a2bed8d4bfd92b4a2c5b97bf18547b1b70f3ff223cababa54da`). A
Linux/amd64 RC build with pinned Go image
`sha256:ff4c919f3ee4aa8f1711320d9a3a0fcd3e4966811c74b7d7b041073bc173da05`
passed artifact/checksum, ELF/ABI and plugin-isolation audits in a no-network,
25%-CPU, 1.5-GiB container. Peak memory was 882,028,544 bytes; OOM events were
zero. Two independent package assemblies matched at SHA-256
`90a869f4c8b6f8b8ff9493619ae6d265d7adf01759bc66a61ee6dd1c73cba899`
(59,386,301 bytes). This is an internal RC only; hosted CI and production
acceptance are still open. After all outputs and logs were copied and checked
locally, the exact completed remote build tree was removed, freeing
544,047,104 bytes by `df`.

Two fresh `plan-completion-purge` attempts initially reported HTTP 0 /
transport before producing a plan. Subsequent read-only inspection proved
these were local `ErrPending` refusals: the whole-list planner selected the
terminal retained alpha transaction, whose final correctly remains
`GCDone=false`, and rejected the unrelated beta plan. No provider request was
sent by either attempt. The original ledger at that checkpoint was
52,349,305,007 / 64,000,000,000 bytes and 21,525 operations. Evidence remains
under ignored `dist/beta-gc-r3/`.

## 2026-12-13 — Retained history no longer blocks independent purge review

The planner now excludes terminal `retained` GC transactions from purge
candidate selection. Their exact remaining source references remain protected
and ineligible for purge. A focused regression constructs an uncertain alpha
source-delete outcome, settles it as retained, verifies its live reference,
then plans a separate completed beta job with zero provider POSTs. It passed
under `-race` on the Ubuntu VPS in 3.041s; the separate CLI built offline from
the pinned Go image (SHA-256
`1fb4811082507a6dcf0d60016792eda9e97b9f2cd481c2d3d4e998e01b9435e5`).

A fresh GET-only plan passed for exactly 625 beta sources / 1,310,720,000
bytes, preserving final ID `1540756599`, 301,989,859 bytes and SHA-256
`3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f`. Plan
SHA-256 is
`6317e45079f512562626088f679b98885fbdaf0fad122956bbf040e95bf9583a`; local
comparison matched every source ID/path/size/SHA to the completed GC plan.
The bounded selective purge completed in ten passes, at most 64 single-ID
operations per pass. All 625/625 attempts are `confirmed`; there are no
unknown or retained outcomes. The transaction is `complete`, and the final
quota snapshot observed UsedBytes decrease and AvailableBytes increase by
exactly 1,310,720,000 bytes, matching the reviewed source sum. Local
cross-checks matched the transaction keys to all 625 reviewed plan keys and
preserved the beta final manifest (301,989,859 bytes, SHA-256
`3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f`, zero
source references, `GCDone=true`). The cumulative ledger remains intact at
55,973,183,315 / 64,000,000,000 bytes and 23,387 operations. This closes quota
accounting for this isolated beta cleanup; it does not explain the separate
8,537,580-byte discrepancy in the 4-GiB run.

Purge transaction SHA-256 is
`601d9a31ad8f409c453edddb3300784d7abef819544e43cc37466145bc9b7402`; final
manifest SHA-256 is
`168f2ab82f1999a8dc0b3362a775c8e2e3049cd03e5316193b40f6240bbd99ba`.
No payload or ledger reset/refund was used.

During the action, SSD was 72% used with 11.9 GB free, scoped RAM peak was
21.3 MB, and OOM count was zero. Production `/mnt/sberdisk` remains read-only
at PID 2123201 with zero restarts. The live test and its evidence remain in
place until quota and object review is complete.

An earlier read-only VPS audit found 12,125,765,632 bytes free (71% SSD used),
2,572,304,384 bytes available RAM, no swap and `oom_kill=0`. The test mount and
GC fence are absent. Production `/mnt/sberdisk` remains read-only at PID
2123201 with zero restarts. Four completed diagnostic scripts (3,415 bytes
total) were removed after exact hash comparison with local copies. The
pre-planner sample had 81,920 more free bytes than the sample before script
cleanup; the post-cleanup sample then had 49,152 fewer free bytes than that
pre-cleanup sample. No net space reclamation is claimed. No durable test
evidence or recovery state was removed.

Latest snapshot after the 2026-12-13 canary cleanup is 12,050,255,872 bytes
free (71% SSD used), with 2,565,636,096 bytes RAM available, swap off and
`oom_kill=0`. Production `/mnt/sberdisk` remains read-only at PID 2123201 with
zero restarts. Two completed operational test binaries were removed after
exact local/remote SHA-256 and size checks, reclaiming 30,613,504 bytes by
`df`; plans, reports, receipts, quota ledgers and recovery state remain.

A read-only journal and receipt audit then confirmed the previously unrecorded
live V116 dual-SIGKILL PASS; its complete non-secret receipts and service log
were copied to ignored `dist/vps-v116-dualcrash-live-20261208/`. No live test
was repeated. The unused 2026-12-13 preparation bundle for a duplicate run had
no service, process, mount or provider scope; its exact 67,206,141-byte
`/var/tmp` tree was removed. `df` free space increased by 69,603,328 bytes to
12,093,546,496 bytes (71% used). Latest available RAM is 2,559,397,888 bytes,
swap remains off, and production `/mnt/sberdisk` remains the same read-only
PID 2123201 with zero restarts.

## Remaining release gates

On 2026-12-14 a single GET-only inspection of the failed fresh endurance
scope's acknowledged beta upload returned `content_sha256_verified` for the
exact 2,097,152-byte pending marker (source and download SHA-256 both
`225dfc69d37a4edb35c5ac1561df9315820c4af0aba237c14d2b13aef3e75221`).
The marker remained byte-identical (SHA-256 `f8efd2df3aea78c4959f2161f2beb106ce0c4032921235e4b6396df15f2f88d3`).
The read-only SDK client issued no mutation; the original cumulative ledger
conservatively reserved 2,097,153 bytes and three operations, now
1,818,230,785/64,000,000,000 bytes and 869 operations. The original actor
remains failed and its journal quarantined. This observation does not yet
recover an owned receipt or prove the full endurance run. Exact provider ID,
exclusive owner proof and the existing acknowledged-recovery contract must
be reviewed before any local receipt recovery. Private service/result logs
are retained under `dist/endurance-budget64-v2-20261214/pending-inspection/`.

That exact continuation subsequently completed. A separate metadata GET
identified provider ID `1548259013` at 2,097,152 bytes. The SDK's existing
`RecoverAcknowledgedSandboxUpload`, with a mutation-blocked client, repeated
the full SHA and ID proof, wrote exactly one owner receipt, and released only
that pending marker. `Volume.Recover` then read the same object and committed
block 35 at the original key/SHA. The other volume's manifest SHA stayed
`92362bdc29b407c85162cb0c7f18f289f95ed35348a22dc00c5439723fee568a`.
The before-image tar remains sealed at SHA-256
`ba43ec7e6ecfa85f2c22862b7d8a4975f5dc056a859a517806a5c553538de22b`;
the failed actor and its remaining alpha pending evidence are preserved.
Three GET-only continuation services finished successfully with no restart or
cloud mutation. Ledger spend advanced conservatively to
1,822,425,093/64,000,000,000 bytes and 878 operations; no reset/refund.
Three completed temporary helper binaries were deleted after exact SHA
checks, reclaiming 30,343,168 bytes by `df`. Production read-only PID 2123201
and zero restarts were unchanged. This recovers one pending source only; the
fresh full endurance acceptance remains open.

The other original pending source already had its own SDK receipt (provider
ID `1548263746`). A separate bounded GET-only `Volume.Recover` committed
block 109 at the original key/SHA
`459e6f9144f789352744a5932bc2a4e00e50154e70aaeda3e83ca5012d2a4eb3`.
Independent copied manifests now show `Pending=null` in both volumes and
the exact committed block refs; the receipt and failed actor's sealed
before-image remain. The preserved ledger is now
1,824,522,246/64,000,000,000 bytes and 881 operations. The four temporary
continuation binaries were removed after matching SHA and inactive units;
SSD free is 11,641,278,464 bytes (72% used), 1,490,944 more than before
these continuations despite their temporary uploads. RAM available is
2,265,460,736 bytes, swap off, no observed OOM or restart; production RO
PID 2123201 is unchanged. The failed original actor must never be replayed;
its recovered manifests and cumulative ledger remain sealed for independent
review. A fresh full-scope acceptance is required for the release gate.

A fresh full-scope acceptance was then launched separately on commit
`052ec614da6f80b5c1c7860a6dacfbc532ad43d2` in
`/_go_sberdisk_rwtest_shareden_fcd202cf99def205`, with action SHA-256
`ec61740db0495f211f25876cacdeb20b6795fd24aaf83613471e42ccb710daef`.
The original failed scope and its ledger remain untouched. The bounded actor
unit `sberdav-shared-endurance64-fcd202cf99def205.service` has invocation
`e3b23ad67e5248ef93a06c5d9088605a`; its SSD/RAM guard has invocation
`7ddb2bb72f5c416fae323c36aa35fbd9`. Both were active with zero restarts
at the initial checkpoint. The 12-hour scenario retains the 64-GB cumulative
payload ceiling, 50,000-op cap, 90% CPU, 2-GiB RAM, zero swap and dedicated
SSD stop guard. This run has no acceptance result yet. The initial local
build command targeted the root Go module and failed before execution; the
correct nested-module offline build passed using pinned Go 1.26.11.
An independent trusted-PC `browser-renew --force` returned `action_required`
after finding/clicking the login button; fresh interactive Sber ID/MFA remains
necessary. No token was transmitted during that attempt. An inactive rollout
plan with exact old/new hashes is preserved in ignored
`dist/endurance-052ec61-next/production-rollout-review.json`; production
activation has not occurred.

While that actor ran, the candidate read-only mount helper was installed
inactive at `/usr/local/libexec/sberdav-mount-ro` with exact SHA-256
`d39a47b6ffe9654cf7d0f2825a58caeef0c067ab4fccf4a2b1d706032af260da`.
`systemd-analyze verify` passed for the candidate mount service, credential
path and refresh service. Their temporary VPS copies were removed after
hash verification; the candidate units were not installed or activated.
The inactive `/opt/sberdav/current` selector was then created and its target
and exact rclone/plugin SHA verified against the staged `052ec61` pair. The
old unit still refers directly to `d4a45c9` and continued at PID 2123201
with zero restarts. The original production unit SHA remained
`92d547933ca663fdd652170f58ce2f6bc8d7bc95fc170a2a0aad6c64bf8e6197`
and the RO mount retained PID 2123201/zero restarts. The live endurance
actor and SSD guard were still active, no restart, no OOM (cgroup peak
110,858,240 bytes). Latest SSD free was 11,571,093,504 bytes (73% used),
RAM available 2,212,392,960 bytes. This is only static rollout preparation.
The matching `052ec61` auth binary (SHA-256
`2ae5dac218acd18762350bd995b39a0e77f95f31168d1e698465118c342813e1`)
was staged inactive in that release; its verified temporary upload was
removed. This did not renew or transmit credentials.
The remaining packaged runtime files (`sberdisk-chunkfuse`, `chunkmerge` and
the experimental RW plugin) were subsequently staged under the same inactive
release after matching package SHA-256; their temporary upload copies were
removed. The production plugin path still points to the original d4 RO pair.

A source/VPS ACL review then found the candidate mTLS watcher would start as
`sberdav` against the real `root:root 0600` tmpfs token, so its first local
comparison would fail. The candidate unit now calls a restricted privileged
pre-start helper to hand an existing regular 0600 token to `sberdav`, refusing
symlinks and foreign ownership; the watcher itself stays unprivileged and
uses the staged `052ec61` auth binary. Linux static unit/shell checks passed,
and a separate synthetic root-owned token on VPS became readable to
`sberdav`; symlink refusal passed. The first synthetic probe failed before
execution because its temporary script lacked the executable bit; it was
removed and the corrected probe passed. The real token remains root-owned
0600, the watcher and private overlay are still inactive, and production RO
PID 2123201 was unchanged. This corrects the startup contract only; actual
remote renewal, credential rotation and reboot recovery are still open.
An isolated native systemd oneshot then used `User=sberdav`,
`NoNewPrivileges=yes`, `ProtectSystem=strict`, `PrivateNetwork=yes` and the
same privileged `ExecStartPre=+` directive. It converted only a synthetic
root-owned 0600 token, and the unprivileged `ExecStart` read check passed;
unit result was success, exit 0, zero restarts. The real token stayed
root:root 0600. The synthetic runtime directory/unit were removed and
systemd reloaded; original production PID and active endurance actor did not
change. Evidence is retained in ignored `dist/auth-owner-vps-20261214/`.

- Historical note: the 8,537,580-byte 4-GiB quota difference remains
  unexplained, but is no longer an open release gate under the user's updated
  acceptance criterion. The separate
  4,096-byte two-job purge difference is reconciled to a concurrent owned
  4-KiB canary whose exact purge returned 4,096 quota bytes. The 82,113-byte
  endurance delta is reconciled to two concurrent replacement objects; their
  later quota release still lacks a post-purge snapshot.
- Complete mixed-workload endurance and the remaining crash/recovery matrix.
  The actual-provider Transmission/FUSE-owner dual-SIGKILL, fresh read-only
  recovery, resume, final SHA and EROFS subcase passed; its scope and sealed
  receipts are recorded in
  [the crash report](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md#2026-12-08--live-transmission-and-fuse-owner-dual-sigkill).
  The existing two-client endurance profile now has a separately gated
  continuation that reviews the exact two published jobs, runs bounded GC and
  selective purge, measures quota release, and repeats cold full-SHA/EROFS
  checks. The December 13 scope published both finals but its actor failed
  during source review. Separate cleanup confirmed all 1,221 source purges
  and exactly 2,560,622,592 quota bytes released; its whole-scope quota also
  reconciles. Separate post-purge full-SHA/EROFS and all 4,903 immutable-file
  checks passed. The original source-review deadline failure is preserved;
  uninterrupted endurance acceptance remains open. See [the scope record](SHARED_STAGING_TWO_STOCK_LIVE.md#2026-12-14--exact-cleanup-and-quota-for-the-december-13-scope).
- Validate unattended auth renewal, reconnect, expiry, reboot and rotation.
- Hosted CI accepted source commit `052ec61`: run `49324523862` passed all
  eight jobs. The auth watcher unit/helper change above needs its own hosted
  result after publication.
- Complete production rollout, rollback and final v1 acceptance.
