# Release candidate audit — 2026-10-30

## 2026-12-10 — retained 4 GiB soft-delete complete; exact purge plan reviewed

The separate r6 run for `/_go_sberdisk_rwtest_v151large_427b23417cd641d0`
completed the original scoped source-GC transaction successfully. The exact
transaction SHA is
`c52f8d02382043173a0c65ee138942dc45b2f44722798cf9f18d40382f82d213`;
its durable phase is `complete`, with all **1,491 / 1,491** exact source IDs
confirmed soft-deleted (6,253,707,264 bytes). No uncertain POST was replayed.
The final remains `files/large-ordinary.bin`, provider ID `1535182494`, size
4,294,967,259, SHA-256
`8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`.

Independent post-GC quota preflight passed through the production SDK. Its
snapshot was 1,131,723,882,496 total, 114,058,586,251 used and
1,017,665,296,245 available bytes. Compared with the older pre-test snapshot,
used bytes were higher; that difference is not attributed to this run.
The fresh GET-only purge planner completed in 20m56.131s and generated a
review bound to the same scope/final and all 1,491 GC sources. Exact source
keys, provider IDs, sizes and SHA-256 values matched the completed GC
transaction; source bytes were 6,253,707,264. Plan SHA-256:
`6e7230a32fe193d13092081349ece742e178b839d4b18d5bee818a8f5d65d760`.
The reviewed plan is retained on the VPS at
`/var/lib/sberdav-v1-4g-live-427b23417cd641d0/large-ordinary/purge-plan-v1-review.json`.

The first purge invocation exited in 20 ms during CLI argument validation:
the manual action permits at most 64 source deletions per pass. It sent no
SberDisk request and created no purge transaction. Keep that per-pass ceiling;
the same sealed plan requires at most 24 passes. A new 256,000,000,000-byte
large-file ledger maximum is the code ceiling. The live ledger remains
103,141,604,969 / 128,000,000,000 bytes and 29,237 operations. The exact
increase target for this existing scope is 240,000,000,000 bytes; it must be
applied against the current ledger SHA without reset/refund before resuming the
same plan. The 64,000,000,000-byte ordinary tier, 500 MB default,
50,000-operation ceiling, request limits, identity/hash proofs and unknown
outcome stops remain unchanged.

Existing Linux transfer-budget tests, `TestOrdinaryLargeTransferLedgerIncreasePreservesSpend`
and the adapter fail-closed regression passed on the Ubuntu VPS; the test
binary was cross-compiled from the one-line limit change. A Windows run of the
whole package is unsupported here because the non-Linux file-lock
implementation returns `ErrInvalid`; it is not counted as a source test
failure. The first Linux test launch stopped before execution on shell
quoting, and the next before execution on the temporary binary's mode; the
corrected selections emitted `PASS`. The mounted production
`/mnt/sberdisk` remains `ro,nosuid,nodev`, PID 2123201 unchanged. VPS SSD after
the focused unit and removal of its temporary binary was 5,310,816,256 bytes
free (88% used); host RAM available was 2,552,168,448 bytes, swap 0. Unit
restarts and OOM events were zero. The 15,857,559-byte test binary was
removed after each of two runs; no copy remains and systemd journals preserve
the PASS output. `production_accepted=false`.

Next: apply the exact-hash ledger increase, resume the same purge plan with
maximum 64 deletes per pass, stop on any unknown POST and never replay it,
then prove all 1,491 purged IDs absent, all final bytes intact and quota
availability increased. Reconcile only confirmed-unneeded project temp files
after the purge; then address live endurance, attended auth/overlay, hosted CI,
deployment/recovery and final v1 acceptance.

## 2026-12-10 — retain r5 prepared GC after source metadata deadline

The authorized 4 GiB source cleanup for
`/_go_sberdisk_rwtest_v151large_427b23417cd641d0` created its exact prepared
transaction in the direct GC CLI after planning review, then stopped during
execution verification on a source metadata GET deadline (`stage=execute`,
`cause=deadline`, `object=source`, `read_phase=metadata`, HTTP 0). The durable
transaction remains `prepared`
with no per-source attempts; no source-delete or purge POST was dispatched.
The exact GC plan SHA remains
`c52f8d02382043173a0c65ee138942dc45b2f44722798cf9f18d40382f82d213` and its
active fence is retained. The plan covers 1,491 sources / 6,253,707,264 bytes
for a final of 4,294,967,259 bytes with SHA-256
`8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`.
Its cumulative ledger remains at 84,002,995,928 / 112,000,000,000 bytes and
23,191 operations; no reset or refund occurred. Preserve this failed attempt
and continue only from the same prepared transaction after an exact state,
fence, plan and ledger review.

The r5 command was the direct `execute-completion-gc` CLI, not the mounted
owner cleanup worker. Its transient systemd unit had a one-day runtime ceiling,
so increasing the mounted worker's large-pass timeout does not explain or fix
this direct CLI's metadata deadline. The exact underlying GET timeout cause
remains unknown. Large mounted owner GC/purge passes now use 12 hours; legacy
cleanup stays at 10 minutes. Per-effect deadlines, identity/hash proofs,
operation bounds, unknown-outcome stops and purge authorization are unchanged.
The existing bounded-policy regression and `go vet` both passed on the Ubuntu
VPS in Go 1.26.11 (`TestLargeOwnedCleanupPassRemainsBounded`, 0.056s; combined
unit runtime 3m36.7s, CPU 1m47.8s, peak memory 992 MiB, swap 0, no restart).
This validates the mounted-worker timeout policy only: the direct retained GC,
quota recovery and purge are still unproven.

VPS root filesystem had 5,476,199,936 bytes free before the focused Linux
validation and 5,317,242,880 bytes afterward (88% used). Growth came from the
Go module/build cache and temporary compiler workspace; the compiler workspace
was automatically removed. Available RAM afterward was 2,461,892,608 bytes,
swap 0. No user data, test evidence, recovery state or Docker data was deleted.
Production `/mnt/sberdisk` remains the original read-only rclone mount; no
restart or OOM was observed. `production_accepted=false`.

The exact ledger increase from 112 GB to 128 GB was applied locally by the
matching Linux CLI after checking the ledger SHA; `ReservedBytes=84,002,995,928`
and `AttemptedOps=23,191` stayed unchanged. The new ledger SHA is
`d79e12da656042dc657041b2be93ebbf947a313aa67e165bdcfa5df0b599615f`. The
matching owner binary SHA is
`e81cf47da44b0ccc1a486a4eaeb05d1b13f411d8ba50aa490ccbc51dd85137e7`.

Next: resume the same prepared GC with the current Linux owner, one-day service
ceiling and exact plan/fence/attempt/receipt/final checks. It is a new bounded
read/proof attempt; the durable transaction has zero source attempts, so no
uncertain delete is being replayed. Then
independently verify quota release, perform the separately authorized exact
purge, and proceed to endurance, authorization bootstrap and production
deployment gates. Hosted CI and v1 release acceptance remain open.

## 2026-12-09 — correct large-file cleanup and purge budget estimate

Re-reviewing the actual execution path found that the prior 112 GB increase
estimate omitted the fresh complete source/final review performed by
`execute-completion-gc` before transaction admission. The retained operation
also requires two execution proofs and then a separate purge plan plus two
final proofs. At the current ledger spend of about 70.7 GB, 112 GB may admit
GC but leave too little budget for purge. The large-file technical ceiling is
therefore raised to 128 GB; ordinary-file ceiling (64 GB), default (500 MB),
op-count bound and retry limits are unchanged. No ledger or cloud request is
changed by this source update. The active r5 owner retains its already-open
112 GB limit; apply a later exact-SHA increase only after it releases the
ledger lock. Do not retry its POSTs or alter its current plan. `production_accepted=false`.

## 2026-12-09 — VPS race check for immutable metadata timeout retries

Commit `8437fc2` passed
`TestImmutableMetadataLookupAllowsThreeBoundedTimeoutRetries` under `-race`
on the Ubuntu 24.04 VPS in pinned Go 1.26.11 Docker (`4.542s`, exit 0). The
loopback HTTP/2 fixture verified recovery after three consecutive stalled
metadata GET connections and bounded refusal after four. The container used
no network, read-only rootfs, 0.75 CPU and 1.5 GiB RAM. Sampled RSS was
348 MiB; Docker events show `die 0`, with no OOM event or restart. This adds
validation for the retry change only; it is not the full ChunkFUSE hosted CI
job and does not establish live cleanup success.

VPS SSD free space was 5,489,270,784 bytes before transfer, 5,478,232,064 at
the sampled low point and 5,498,527,744 after cleanup (87% used). Host
available RAM after the run was 2,572,746,752 bytes, swap 0. Removed the exact
completed test source extraction and tar (17,802,756 bytes); their local tar
was also removed. Test artifacts are absent. Production RO mount PID 2123201
remained active with zero restarts. The retained 4 GiB cleanup gate remains
open after metadata GET timeouts before transaction creation; see the prior
entry for its unchanged ledger and evidence.

## 2026-12-09 — raise only the large-file cumulative test ceiling

The retained 4 GiB GC plus purge cannot fit the old 96 GB ceiling after the
two failed read-only GC reviews: 31.668 GB remains, while the conservative
code-path estimate is about 25.392 GB for first GC execution, about 8.590 GB
for purge's two final proofs, plus a separate fresh purge review. The user had
already authorized payload as large as needed. The large-file technical
ceiling is therefore raised to 112 GB; ordinary tiers remain at 64 GB, the
500 MB default is unchanged, and the active ledger remains at 96 GB until an
exact-hash transfer-limit increase is separately applied. This provides
about 47.668 GB of headroom without resetting prior spend. No cloud action is
authorized or performed by changing this local ceiling. Verify the estimate
against the regenerated exact plans and retain bounded GET/operation limits
before starting cleanup. `production_accepted=false`.

## 2026-12-09 — bounded retry for immutable metadata GETs; 4 GiB cleanup remains open

The exact retained 4 GiB cleanup action for scope
`/_go_sberdisk_rwtest_v151large_427b23417cd641d0` failed safely twice before
creating a GC transaction. The latest run (`r4`, diagnostic binary from
`ad5b761`) stopped on a source metadata GET timeout after 29m15s. Its fixed
diagnostic was `cause=timeout`, `object=source`, `step=payload`,
`read_phase=metadata`, `http=0`. No soft-delete or purge request was sent. The
local status still has no GC/purge transaction files; the 1,492 owned upload
receipts and all source/final objects are retained. The durable ledger is
64,331,710,242 / 96,000,000,000 bytes and 19,514 operations, with no reset or
refund. The earlier r3 failure is preserved as a separate attempt.

Immutable metadata GETs now allow at most three retries after consecutive
pre-response timeouts (four requests total); ordinary GETs, EOF/reset retry
limits and all mutation paths are unchanged. The caller deadline remains the
outer bound. The deterministic HTTP/2 recovery/refusal test and the complete
`pkg/sberdisk` package passed locally (63.557s, non-race). The focused race
variant could not run on this Windows host because `gcc` is unavailable; the
VPS CI/race result for this change is still pending. This change does not
prove the retained GC or purge and does not authorize repeating an unknown
POST.

The r4 diagnostic unit exited 1 with no restart and a 24 MiB sampled memory
peak; no OOM was recorded. Test mount was absent. Production read-only mount
remained active at PID 2123201 with zero restarts. VPS SSD free space was
5,465,403,392 bytes before exact temp cleanup and 5,498,576,896 bytes after
(87% used); host RAM available was 2,586,050,560 bytes at the final sample,
swap 0. Removed only the completed r4 build/source/archive under `/tmp`
(30,858,709 bytes); its diagnostic journal and all recovery state remain.
The matching local source archive (9,277,440 bytes) was also removed; reusable
Go build cache remains in ignored `dist/`. `production_accepted=false`.

Next: run the existing repository CI selection for the changed GET retry, then
recalculate the remaining cleanup/purge payload against the unchanged 96 GB
technical ceiling before preparing any further live plan. Full provider-side
4 GiB retained cleanup, hosted CI, endurance and production deployment gates
remain open.

## 2026-12-09 — complete ChunkFUSE core CI selection on the VPS

The sealed source for `8022b535dcbaa4892ed93657ae8fae2afaccb8ec` passed the
private-content audit (952 files, 9,277,440 bytes, SHA-256
`b7108338bf0cae35716e2d73941fc548f31733d911cc0a9992e7b9cc44f46d91`). The
exact `chunkfuse-core` CI selection passed in pinned Go 1.26.11 Docker on the
Ubuntu 24.04 VPS and emitted `CHUNKFUSE_CORE_CI_PASS`. Full
`go test -race -count=1 -timeout=20m ./...` passed in
`integrations/chunkfuse` (858.688s); this includes the two corrupt-completion
cases corrected to match durable first-pass quarantine (`blocked`, one
attempt, no later retry). The CI repeats for queue/history, admission and
corruption, torrent hook, namespace binding and GC/purge unknown-outcome
recovery all passed with their required explicit markers. Large-stock guards,
`go vet`, formatting, owner binary build and `go mod verify` passed.

The preceding `b44eaa5` full-suite attempts are retained as failures: one hit
the old 10-minute Go test deadline, and the 20-minute attempt exposed the two
stale assertions fixed in `8022b53`. Its diagnostic JSON remains on the VPS;
the corrected suite did not suppress or skip either regression. This CI job
uses local fixtures only and contacted no SberDisk endpoint. Hosted GitHub CI
is still outstanding.

The CI Docker container was capped at 0.75 CPU and 1.5 GiB RAM. Its sampled
peak RSS was 743.4 MiB; OOM was false and restart count zero. VPS disk free
space moved from about 5.64 GB at launch to a low sample of 5.58 GB and
5.66 GB after teardown (87% used); host available RAM was 1.78 GB at the
start and 2.59 GB at teardown, with swap unused. Production RO PID 2123201
remained active with zero restarts. The container is gone. After the run, the
two reproducible CI source snapshots and tar archives plus their temporary
launchers were removed from `/tmp` (40,288,256 bytes freed); the unique
`b44eaa5` diagnostic was retained. Reusable Go/module caches, the active GC
binary and unrelated Docker state remain. `production_accepted=false`.

## 2026-12-09 — rclone module CI on the VPS

The sealed source for commit `6e647b76c2adc393282cc0b898c3d4550ac66290`
passed the private-content release audit (952 files, 9,277,440 bytes, SHA-256
`42e1b29c775b8120a567cfd9068fa7a1f4d8d8ddd8b1b7e9acd9e092e5b863c3`). Its
archive hash matched on the VPS. The `rclone-plugin` workflow selection passed
on the pinned Go 1.26.11 image: gofmt, backend/backendrw/mockrw race tests,
`cmd/...` race tests, the opt-in empty-directory regression, vet, sandbox and
host command builds/smoke test, load generator build, all three dynamic plugin
builds and isolation/registration checks, Windows read-only rclone cross-build,
and `go mod verify`. The first run completed the race/vet/build/provider steps
but exited 1 when the Windows cross-build needed uncached module metadata in a
read-only module-cache bind. Only that cross-build and module verification were
rerun with a writable Go module cache; they passed, downloading the missing
Windows-only dependencies. Docker events record the first container exit 1
after 336s and the second exit 0 after 209s. The separate
`rclone-plugin-fuse` job also passed on this VPS at code commit `93a001d` above.
Provider overview YAML diagnostics were emitted during registration, while all
explicit provider/isolation checks passed. No SberDisk credentials or API were
used. Hosted CI remains outstanding.

The VPS disk had 6,245,965,824 bytes free (85%) before this job series, dipped
to 5,736,046,592 bytes free (87%) at the sampled low point, and ended at
5,779,369,984 bytes free (87%). The reusable Go build cache grew to 1.3 GB and
the module cache to 805 MB; both are retained. Docker's 3.789 GB build cache
includes 2.711 GB of other/private application layers and was left untouched.
Host available RAM changed from 2,594,041,856 to 2,519,269,376 bytes; swap
remained zero. Sampled container RSS peaked at 238.3 MiB (1.5 GiB limit); the
Windows cross-build container had a 1 GiB cap. Both exited normally except for
the recorded cache-mount failure, with no OOM/restarts. Production RO
PID 2123201 remained active; production and Docker services had zero restarts,
and production cgroup OOM counters stayed zero. The test containers were
removed. Source snapshots and scripts are removed after recording this result;
no provider data or unrelated Docker state was touched. `production_accepted`
remains false.

## 2026-12-09 — rclone plugin and read-only FUSE runtime

The sealed source for code commit `93a001d078dc0ba0de7ca93a47dffc3573f5f3c9`
passed the release source-content audit (952 files, 9,277,440 bytes, SHA-256
`c6880098a583cffb2dee2d459d0dbcf6cda5bfd3ed0a693ca7d4d3702de09638`). The
same archive hash was verified on the Ubuntu 24.04 VPS. In an ephemeral
Docker container using the pinned Go 1.26.11 image, 0.5 CPU, 1,536 MiB RAM,
no swap and `/dev/fuse`, `scripts/ci_rclone_plugin_fuse.sh` passed with
`RCLONE_PLUGIN_LIST_COPY_FUSE_RO_PASS`: dynamic provider registration,
recursive listing, exact recursive copy and cold read-only FUSE reads passed;
the write probe returned `EROFS`. The fixture used its fixed dummy token and
loopback-only mock API; it made no SberDisk request. The first container
invocation exited 1 before the script started because login-shell startup
removed the Go PATH; the corrected non-login invocation completed in 29s
with exit 0. Both containers were destroyed. rclone emitted two `no overview
data found for "sberdisk"` diagnostics because the plugin backend has no
upstream overview YAML, but provider registration and every required script
assertion succeeded; this is a documentation metadata warning, not a missing
backend or failed data operation.

VPS disk was 85% used before the run (6,246,359,040 bytes free after the
source extraction) and 85% after it (6,246,023,168 bytes free, a 335,872-byte
decrease during container execution). Available RAM changed from 2,594,779,136
to 2,578,685,952 bytes; swap stayed 0. The Docker event reported exit 0;
production RO PID 2123201 stayed active, with zero restarts and zero service
OOM events. The test container was absent at teardown. Earlier in this
checkpoint, 85,184,512 bytes of completed repro source snapshots and
rebuildable binaries were removed after confirming no process used them;
unique mock logs, provider outputs and copied fixture files were retained.
Hosted GitHub CI, other v1 release gates and production acceptance remain
open (`production_accepted=false`).

## 2026-12-09 — current auth and SDK regression sweep

At HEAD `bd9046e`, `go test ./internal/auth ./pkg/sberdisk -count=1` passed
on Windows (`internal/auth` 2.745s, `pkg/sberdisk` 62.114s), followed by
`go vet ./internal/auth ./pkg/sberdisk`. This rechecks the auth and SberDisk
SDK suites after the recent CI-fixture changes; it is not Linux race or hosted
CI evidence. No VPS test or provider API call ran. SSH authentication and the
local GitHub/Docker credentials remain unavailable in this execution
environment, so VPS measurements cannot be refreshed and hosted workflows
cannot be triggered or inspected here. Production remains unaccepted.

## 2026-12-09 — rclone mock range handling

The failed `rclone-plugin-fuse` CI script was traced to its local-only mock
API: it rejected closed byte ranges (`bytes=start-end`) with HTTP 416, while
the plugin's ordinary range reads use that form. The mock now implements
single closed, open-ended, and suffix byte ranges, including `206` response
bodies and `Content-Range`; malformed or unsatisfiable ranges still return
416. Table-driven parser coverage passes with `go test
./testdata/mockapi`; `go vet ./testdata/mockapi` and `git diff --check` also
pass, including assertions for actual 206/416 response status, body and range
headers. A broad Windows `go test ./...` attempt could not validate the Linux
FUSE job: fetching rclone dependencies was interrupted by the host, and two
other packages require POSIX private-file permissions unavailable in this
Windows environment. The exact FUSE CI script has not yet been rerun. The current session
cannot reach the VPS: Windows OpenSSH reports public-key authentication
failure, the profile's `.ssh` directory is inaccessible, and no SSH agent is
available; Docker Desktop's named pipe is also absent. The VPS resource
baseline therefore could not be refreshed and no VPS test ran. This is a
mock-fixture correction only; no SberDisk API traffic or production mount
change. Hosted CI and v1 acceptance remain open (`production_accepted=false`).

## 2026-12-09 — HTTP/2 unknown-final kernel-FUSE runtime

Current source `3cabf8c` passed the offline
`TestCompletionShutdownDuringUnknownHTTP` kernel-FUSE runtime on the native
Ubuntu 24.04 VPS. All four required outcomes passed: HTTP/1.1 and HTTP/2,
each with the mock final applied or absent. The fixture retained uncertain
completion state, issued no retry, cold-read the mounted data and enforced
EROFS. It used only the loopback mock; no SberDisk API request or provider
mutation occurred. The Linux/amd64 test binary was cross-compiled on Windows
with Go 1.27.4 and `CGO_ENABLED=0` (SHA-256
`c863814213152b31a27a498f12804defed41bbf5d484f992b5ff1b37f922b737`) and ran
under a transient systemd limit of 50% CPU, 1 GiB RAM and 15 minutes; the four
subtests completed in 6.68 seconds with exit 0. This is runtime evidence, not
the pinned Go 1.26.11 `-race` hosted CI gate. The temporary test binary and
all four FUSE temp directories were removed. VPS disk ended at 83% used with
7,298,965,504 bytes free; RAM available was about 2.35 GB, swap 0. Production
RO PID 2123201 remained active with zero restarts and zero service OOM events.
`production_accepted=false`.

## 2026-12-09 — VPS storage and runtime checkpoint

Read-only inspection reached the VPS with the existing user SSH key. Before
cleanup the root filesystem was 83% used with 7,108,550,656 bytes free; after
removing one unreferenced `/tmp/go-build1100990185` Go work directory
(190,500,864 bytes on disk), it had 7,299,031,040 bytes free and remained 83%
used. The directory held only compiler/test build outputs; no process or open
reference used it. No logs, journals, recovery state, credentials, Docker
images, caches or test results were removed. Docker reports 3.789 GB build
cache, of which 2.711 GB is private; the largest old private layers belong to
other application builds, so they were left intact. No SberDAV writer/test
service was active. Production `sberdav-mount.service` remained active on PID
2123201 with zero restarts and zero cgroup OOM events. Available RAM was
2,341,732,352 bytes, swap 0. No new VPS test/build ran; `production_accepted=false`.

## 2026-12-09 — Windows regression sweep

On current candidate `b8a2870`, `go test ./cmd/... ./internal/... ./pkg/...`
passed the CLI, `internal/auth`, and `pkg/sberdisk` packages, but the complete
sweep is not a Windows pass: `pkg/chunkmerge` cannot run in this restricted
Windows environment because directory fsync returns `Access is denied` and
symlink fixtures require a privilege the runner lacks. Those filesystem gates
remain for Linux CI; no security assertion was weakened. `go vet
./cmd/... ./internal/... ./pkg/...` passed. No source or provider state was
changed. No VPS test ran, so current VPS SSD/RAM/OOM measurements are
unavailable; production readiness remains false and hosted Linux CI is pending.

## 2026-12-09 — repeated P0-02 recovery CI checkpoint

The source/workflow candidate `bba223b0952e472e6ae7e58c4441bbcea1e9b263`
passed the sealed-source private-content audit: 951 files, 9,267,200 bytes,
SHA-256 `ade2904729dae5a562c71071514b6e94f5a09db18d9b1428ab2cc9e9c9337148`.
The current Linux CI selection now requires repeated PASS markers for source-GET
cancel/deadline handling, graceful worker shutdown, queue corruption/rebinding/
overflow and unsafe/corrupt history refusal. These gates have not run on the
hosted runner. The HTTP/2 applied fixture now also requires the mock provider's
buffered final response to be 2xx before unmount cancels the stream. Its Linux
test binary compiled and ChunkFUSE vet passed at this candidate; the kernel-
FUSE runtime has not been exercised. This checkpoint makes no new SberDisk API
request and performs no deployment. `production_accepted=false`.

## 2026-12-09 — local P0-02 and CI checkpoint

The code/workflow candidate `d04663d1bbbe305f94bfc6e98b9fe15e40e46426` passed
the sealed-source private-content audit before this status-only update: 951
files, 9,256,960 bytes, SHA-256
`d40d68fee613fcfc56d24c6c0cedc2f1060cfb8fcddd14617b734850edf795e1`. The
mounted completion shutdown fixture now covers verified TLS HTTP/2 as well as
HTTP/1.1, with applied and absent outcomes; its Linux test binary compiled and
`go vet ./...` passed at the code commit. Linux CI now also repeats graceful
source-GET cancel/deadline classification and worker shutdown five times under
`-race`. These latest workflow gates have **not** run on a hosted runner, and
the new HTTP/2 FUSE runtime cases have not run locally. The previous Windows
`internal/auth` and `pkg/sberdisk` suites and vet passed before these workflow-
and test-only commits. The branch is nine commits ahead of `origin/main` after
this status update.

No VPS test or deployment ran for this checkpoint; current VPS disk/RAM/OOM
metrics are unavailable. Production RO was not touched. Reproducible offline
RC packaging from this exact HEAD is not verified, and
`production_accepted=false` remains in force.

## 2026-12-09 — live provider request-cut follow-up

The tested code candidate is `2dba1e1` (`Parameterize live request recovery
fixture`). Its 949-file source archive passed the private-content audit with
SHA-256 `1789659da3efcd9b942796e45af45a5eaa71c7ec368d44b1c2fd6fb955ac9c95`.
Two distinct fresh-scope real-SberDisk `-race` / kernel-FUSE runs passed:
SIGKILL on the session-creation response and SIGKILL after a multipart body
prefix was TCP-acknowledged. Both recovered blocked with the pending marker
preserved, no final object, no replay, cold source reads and EROFS. Per-scope
transfer ledgers remained below their 5 MB caps. No cleanup or purge ran.
Detailed evidence and limits are in
[the completion crash acceptance report](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md).

At post-run inspection the VPS disk was 85% used with 6,530,748,416 bytes
free; host available RAM was 2,541,137,920 bytes, swap was zero, and the
reusable Go build cache was 713,629,696 bytes (up 170,360,832 bytes during
this test series). The `--rm` test containers and their temporary FUSE package
layers were removed automatically; no retained state or historical evidence
was deleted. Production RO stayed active on PID 2123201 with zero restarts
and zero OOM events. `production_accepted=false` remains the release status.

Still-open release gates include hosted GitHub CI, P0-01 larger/fresh
workload acceptance, P0-02 remaining shutdown/concurrency/corruption/reboot
faults, P0-05 sustained mixed-load/resource/endurance acceptance, P1-02
provider rename guarantees and independent-client backup races, P1-03
attended SSO/MFA and private-overlay acceptance, and P1-05 external clone plus
install/upgrade/rollback acceptance. The internal RC is not a production
release.

P0-03 follow-up, 2026-12-09: the previously unresolved two-job cleanup was
reconciled and resumed. The v23 service completed with exit 0: 1,235 exact
reviewed sources were purged and one unknown target remained retained without
POST replay. Post-purge cold FUSE and normal rclone both matched the two final
SHA-256 values; provider quota increased by 2,589,978,624 bytes. The cumulative
ledger ended at 38,172,556,988/42,000,000,000 bytes and 19,829 operations.
See [the purge recovery and readback record](VPS_PURGE_RECOVERY_V21.md).
Broader purge fault recovery, mixed-load endurance, hosted CI and production
acceptance remain open.

## 2026-12-08 — current-head checkpoint

Current source head before this checkpoint update is `27b1d0d`, following
`fb8757d` (4 GiB cold-read evidence),
`5fd6b19` (bounded cold-read harness),
`c00067b` (interrupted-request release evidence), `e300b81` (interrupted-request CI),
`947c03e` (qBittorrent unit plan gates), `8d9a612` (Windows journal gate evidence), `11e9726` (Windows cleanup retry),
`6168226` (release evidence update), `c6986b3` (qBittorrent plan review),
`bf4d2f0` (release evidence update), `da8c19c` (qBittorrent live harness),
`8047b5d` (release evidence update), `c1ea851` (qBittorrent unique receipts),
`1d2490c` (qBittorrent completion/final/cold-read flow), `4d1b909`
(qBittorrent clean shutdown) and `716beb2` (patched Go toolchain pins). Its
949-file source archive passed the production private-content scanner; archive
SHA-256 `2692fdf831303d9e23394699a354676395bf1d73fb039218f9b32e98a8d5c2ab`.

P0-01 follow-up, 2026-12-08. A fresh ordinary-layout qBittorrent 4.6.3 /
libtorrent 2.0.10 kernel-FUSE writer passed under `-race` on the Ubuntu 24.04
VPS in 43.22s. The scope was
`/_go_sberdisk_rwtest_v153qbittorrent_a4dc1f85b96e3c72`, bound to namespace3
`files/` by plan SHA-256
`be0ff326cfeb13cba1b97d68402046e75895bd9228178c03bc82393b4f9e53a4`.
Both cold FUSE finals matched size/full SHA and rejected writes with EROFS.
The continuous production RO rclone mount independently read the ordinary
`files/Release/alpha/a.bin` and `files/Release/beta/b.bin` paths with the same
full SHA values. The durable ledger ended at 2037812/8388608 bytes and 29
operations; no GC, soft-delete, or purge ran. The test mount was absent after
teardown; production RO PID 2123201 remained active with zero restarts. This
closes the prior namespace2 harness gap for the two-file case, not the broad
P0-01 acceptance gate. Hosted CI and wider scaling/recovery/endurance remain
open.

P0-02, 2026-12-08. Current kernel-FUSE recovery selection
`TestCompletionShutdownDuringUnknownHTTP` passed on the Ubuntu 24.04 VPS in
4.66s under `-race`, with explicit PASS for both `applied` and `absent`
unknown-response outcomes. Both cold read-only mounts returned EROFS and
recovery made no upload replay. This was loopback-only and did not use the
SberDisk API or credentials. The systemd scope was limited to 50% CPU and
512 MiB RAM with swap disabled; invocation
`0d404aba920544f99cced81ec434415f`, race binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`. Teardown
left no test mount/cgroup; production RO PID 2123201 remained active with zero
restarts and zero service OOM events. VPS disk use rose by 24576 bytes, leaving
6942244864 bytes free; host available RAM changed from 2578817024 to 2583101440
bytes, with swap still disabled. No temp artifacts needed manual removal.
Hosted GitHub CI and provider-side crash acceptance remain pending.

P0-02, 2026-12-08. `TestOrdinaryCompletionInterruptedRequestKernel` passed on
the target VPS under `-race` in 7.54s. Its session-creation boundary and its
multipart-body boundary both emitted PASS; the latter read 32768 payload bytes
and observed 33630 TCP ACKed bytes before SIGKILL. Fresh recovery retained the
blocked state and made zero new final calls or replay. It ran loopback-only
under 50% CPU / 512 MiB / no-swap limits with no provider credentials/API.
Invocation `0748ef6f6910497fbef8b266ebce2d36`, binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`. Test
mounts were removed; production RO stayed active. Hosted CI and real-provider
request-cut acceptance remain open.

P1-01, 2026-12-08. The required stock Transmission/owner active-write SIGKILL
gate passed twice under `-race` on the VPS (65.51s and 65.11s per cycle).
Recovery issued zero replay POSTs; each stock client resumed and verified the
full 8 MiB final SHA-256
`9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262`.
Invocation `fd3a71af85324c9eba8157c4aff33c56`, same binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`. Its
unit used 50% CPU, 512 MiB and no swap; peak memory was 333.9 MiB. SSD use
increased 94208 bytes; 6942130176 bytes remained free. Available RAM changed
2574561280 -> 2545295360 bytes. The unit exited zero, production RO stayed at
PID 2123201 with zero restarts/OOM events, and test mounts/processes were gone.
Hosted CI and provider-side crash/recovery remain pending.

P1-05, 2026-12-08. The sealed source for commit
`585ad95cb4044d488614a2120da6ef522fe23775` passed the private-content audit
(949 files, tar SHA-256
`e797e8d40a19d04a4938c8ceba2d876afd4241b60ff3fe65349caabc1ea9cf71`). Two
offline Linux/amd64 builds from the pinned Go 1.26.11 Trixie image passed the
binary allowlist, ABI/plugin loading, dependency and checksum audits; their
six-binary checksums and two ZIPs matched byte-for-byte. The internal RC ZIP
is 59,384,703 bytes, SHA-256
`0739b15520aff77ed2fa426b44e24ca79e22267e6f590df955cfe072cb8e285a`, with
`production_accepted=false`. Build memory peaks were 889,036,800 and 390,238,208
bytes, with zero OOM events. A separate local package verification passed.
The ZIP and audit evidence are retained in ignored `dist/rc-build-585ad95/`.
This verifies reproducibility for that exact commit, not deployment or a public
release. Hosted CI and a fresh external clone/build remain pending.

P1-05, 2026-12-08. The sealed source archive for documentation checkpoint
`9e5cc03e4647a56d252508a3d182292e6e547ac1` passed the production
private-content audit: 949 files, 9,154,560 bytes, SHA-256
`b18ae17cbe47228ba3874d6bbaf39d63318039f799d44275be87971153128615`.
This verifies the sealed source content only; hosted CI and a fresh external
clone/build remain pending.

P0-01 follow-up, 2026-12-08. The opt-in real qBittorrent 4.6.3/libtorrent
2.0.10 writer passed on the target Ubuntu 24.04 VPS under `-race` (test
49.56s/package 50.589s), but the test mounted namespace2. Production-mount
inspection found only legacy `chunkfs/` and `final/` entries, so this is not
ordinary-layout acceptance. Exact scope root
`/_go_sberdisk_rwtest_v153qbittorrent_9ed13986f1604a47`, plan SHA-256
`d824b68e529ac07736339c8aedd86e38f0f29d14ad7ed1758a55f1699aa45a21`.
Both final provider IDs, cold legacy FUSE size/SHA reads, EROFS and clean
test teardown were verified. The 8 MiB ledger ended at 2037812 bytes/25 ops;
sources/finals were retained and no cleanup/purge ran. See
`docs/TODO_TORRENT_PIPELINE.md` for exact receipt evidence. The ordinary
mount returned ENOENT because the planned `files/` objects were absent. The
qBittorrent test harness is being changed to require namespace3; a fresh
ordinary-layout provider run and ordinary-rclone readback remain open.

P1-05, 2026-12-08. The sealed source archive at commit
`6077f451acba4711930bd7d1051798ae19610dd9` passed the production
private-content scanner: 949 files, 9,144,320 archive bytes, SHA-256
`d3581d54851d62509d38fffa515e7e550487667ed1a1303a29886b31b7a881a2`.
This verifies the source archive only; hosted CI and external clone/build
remain pending.

P1-05, 2026-12-08. Replaced the starter module paths with the configured
origin: `github.com/SensNyaha/sberdisk-DAV`, and matching
`/integrations/chunkfuse` and `/integrations/rclone` module paths. Read-only
`git ls-remote` confirmed that origin's `main` currently points to `e300b81`;
the new local commits have not been pushed. Root CI-scope vet, ChunkFUSE Linux
vet, rclone vet and `go mod verify` passed with the updated paths. The source
archive for `3d615cc` passed the private-content scanner: 949 files,
9,113,600 bytes, SHA-256
`3a89545657e538e34a2b1150c5e726c67e0280b5959f14f113225153d862dafb`.
Hosted CI and fresh external clone/build remain pending.

P1-05, 2026-12-08. The sealed source archive at commit
`6803daa212f0586002e1c95191c2a36a62186d1c` passed the private-content scanner:
949 files, 9,144,320 archive bytes, SHA-256
`9ff6c4ac1da016dee92eee01a4671f4f0b5939d8cc95be36b69adc5401440b35`.
This verifies the source archive only; hosted CI remains pending.

P0-04, 2026-12-08. The fresh live 4 GiB actor completed automatic publication
and independent GET-only final/source review, then hit Go's 8-hour test timeout
during the full cold FUSE SHA read. Three cold ranges passed; full cold SHA and
EROFS remain unproven. Its exact stale test mount was unmounted after verifying
the disposable path; production RO PID 2123201 remained mounted. The test
harness now uses a separate `cat` consumer, reports byte progress every 30
seconds, and stops the exact cold mount after a 90-minute deadline. Full byte
count and SHA checks remain mandatory. A separate opt-in GET-only audit now
resumes only this retained final, bound to the exact plan SHA, final ID/size/SHA,
and queue/namespace digests. It reopens (without resetting) the original ledger,
uses an SDK client that rejects mutations, and requires cold ranges, full SHA,
EROFS, unchanged queue/namespace, and bounded ledger growth. Read-only FUSE
queue access now uses review-only locking and fails closed if binding changes.
The approved tmpfs token was verified at mode 0600. The first live read-only
attempt used `cat`, reached 64,094,208 bytes in 4m (~16 MiB/min), and was
deliberately stopped before its 90m deadline. No write request was available to
the SDK client; the test mount is absent and production RO PID 2123201 remains.
Spend was retained: 46,001,356,689/96,000,000,000 bytes, 10,044 ops (increase
66,289,664/563). The consumer now uses 1 MiB `dd` reads. Full cold SHA/EROFS
remain open; no writer replay or ledger reset.

The v3 live read-only run with 1 MiB `dd` blocks reached 4,233,101,312 of
4,294,967,259 bytes before its 90-minute deadline; its full SHA and EROFS
checks remain unproven. Its retained ledger ended at 50,247,139,217/96 GB and
14,096 operations. The exact test mount and systemd scope were removed, while
production RO PID 2123201 remained mounted.

The GET-only v4b run passed in 4868.77s. It read all 4,294,967,259 bytes with
SHA-256 `8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`,
passed three cold ranges and EROFS, and retained exact plan/final identity plus
queue and namespace digests. The SDK rejected all mutations. The cumulative
ledger advanced without reset/refund from 50,247,139,217/96 GB and 14,096 ops
to 54,542,204,780 bytes and 18,195 ops. The exact scope and cgroup are absent,
the test mount is absent, and production RO PID 2123201 and `/mnt/sberdisk`
remain unchanged. Invocation `e1bbc5784cf9444183f85364d50a15dc`; test binary
SHA-256 `6f5e69c3ee492f49bce86a95777fa90931a34d49d9e289ae3e4f2a44c81b899f`.
The earlier v3 timeout remains retained; the writer actor was not replayed.

P0-02, 2026-12-08. Added ordinary upload-session and acknowledged multipart
request-body SIGKILL recovery to the FUSE-required Ubuntu CI job. It checks
both explicit boundary markers and both subtest PASS lines, then requires
fresh-process quarantine with no replay or visible output. The Linux/amd64
test binary compiled locally; the Windows host cannot run kernel FUSE/race, so
hosted CI runtime is pending. Commit `e300b81` source archive passed the
private-content scanner: 949 files, 9,103,360 bytes, SHA-256
`e8a8e1fa764c21c803119fda54b7c30500db38d60076386720e0be37144947fc`.

P0-02/P0-04, 2026-12-08. The FUSE-required Ubuntu job now repeats
`TestCompletionBindingKernelReadOnlyRestoresWithoutWorker` five times under
`-race`, requires five explicit PASS lines, and fails if kernel FUSE is missing.
This covers the new review-only completion-queue open path and confirms the
read-only mount does not run the worker or alter its durable job, queue digest,
or namespace digest. Linux/amd64 test-binary compilation and ChunkFUSE vet pass;
hosted Linux execution remains pending.

P1-05, 2026-12-08. The sealed source archive for `1c6abaf` passed the production
private-content scanner: 949 files, SHA-256
`2ba7aae848eb64629473a59d7bb8d8d61c3e4ecf7465ae3743048712979cb5b2`.
The new Ubuntu FUSE step has not run on hosted CI. Local Windows `bash -n` could
not execute because the available `bash.exe` stub is denied by Windows; no
success is claimed for that check.

| Gate | Current evidence | Acceptance still open |
| --- | --- | --- |
| P0-01 ordinary publication | Linux ChunkFUSE CI repeats namespace format/binding/collision guards. A fresh real-provider qBittorrent 4.6.3/libtorrent 2.0.10 namespace3 run published ordinary `files/` paths; cold FUSE and the continuous production RO rclone mount independently matched both full SHA values and EROFS. Exact live result is recorded in the 2026-12-08 follow-up above and `CHANGELOG.md`. | Hosted GitHub kernel/FUSE execution, wider scaling, fault recovery and endurance remain open. Consumed namespace2 and namespace3 scopes must not be replayed. |
| P0-02 upload/recovery | Candidate 6653e39 inherits the cc1ea2f upload-journal release-failure guard and durably blocks definitive completion verification errors (ErrCorrupt, ErrInvalid, ErrPending, missing namespace entry) on the first pass. The false-completion regression asserts one attempt/no final; fixed privacy-safe diagnostics distinguish integrity, missing-source, concurrent-change and admission-pressure failures. Failed writes of failed-pass, verified-seal and terminal complete state now return a sentinel that stops the worker; regressions preserve pending evidence and no final intent. A job record that becomes invalid after worker startup is retained on disk, skipped while its hash remains active, and reported once; other queued work continues. The offline publication-timeout matrix now reopens after ErrPending quarantine and proves a further worker poll issues no upload and spends no ledger budget. Linux CI repeats owner GC, worker snapshot freezing, GC resume and purge unknown-response no-replay regressions five times under -race; SDK owned purge writer-free recovery is also repeated five times. The FUSE-required Ubuntu job asserts both applied and absent unknown-final shutdown cases. It now also runs ordinary request-boundary recovery under -race, requiring session-creation SIGKILL and a multipart body prefix acknowledged by TCP before SIGKILL, followed by blocked-state recovery with no replay or visible output. Fragmented 16 KiB staging compaction is now also a required kernel-FUSE race test with a zero-provider-traffic assertion. The exact current queue-bound read-only kernel-FUSE selection passed five repetitions under -race on the target Ubuntu 24.04 VPS (1.681s), with explicit 5/5 PASS lines and unchanged job/queue/namespace. Hosted GitHub CI remains pending. | Hosted Linux race execution, cancellable shutdown, concurrent-client, corruption and reboot fault boundaries remain open; the session-creation and multipart-body boundaries now have separate real-provider passes. |
| P1-01 active-write crash recovery | The loopback stock Transmission/FUSE-owner crash gate is required in Ubuntu CI. A fresh real SberDisk scope passed simultaneous SIGKILL during active writing, cold RO recovery, resumed 8 MiB final SHA, eight reused blocks and 48 verified staged records; exact plan and ledger are in `CHANGELOG.md` (2026-12-09). | Hosted CI and wider restart/request-fault matrix remain open. |
| P0-04 upload preflight | `3288243` bounds Retry-After delta-seconds and HTTP-date parsing before duration conversion. Later-page timeout/503 restarts the entire listing; focused tests, full Windows SDK suite, SDK/auth vet and Linux/amd64 SDK test-binary cross-compile passed. | Hosted Linux CI remains open. Fresh retained GET-only v4b cold FUSE acceptance passed in 4868.77s: all 4,294,967,259 bytes, SHA-256 8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b, three cold ranges and EROFS; exact plan/final identity and queue/namespace digests matched, SDK mutations were blocked. Ledger advanced without reset/refund to 54,542,204,780/96,000,000,000 bytes and 18,195 ops. The prior v3 timeout and failed writer actors remain retained and were not replayed. |
| P1-02 replacement recovery | Windows-focused SDK CI repeats uncertain backup/publication rename and restart recovery cases five times; the three selected cases passed five local Windows repetitions. A Windows step repeats six offline phase-transition/recovery functions five times; all passed locally on Windows in 9.180s. Linux CI now repeats eight recovery cases five times under -race, including both restart guards that refuse to replay an uncertain rename; the expanded eight-case selection passed five local Windows repetitions under `-race`, in addition to the subprocess SIGKILL cut after durable candidate receipt. Linux test-binary compilation and vet passed for the existing crash cut. The focused Windows selection reproduced transient `t.TempDir` cleanup failures in three journal tests. They now use bounded 2-second cleanup retries while still requiring complete removal and failing on persistent errors. The persistent-handle case passed 100 repetitions; Windows recovery selections passed five repetitions and the complete SDK suite passed on the updated tree (72.172s); SDK/auth vet passed. The source archive scanner also passed for this tree. | Hosted Linux race execution of the new phase matrix and live-provider crash/recovery at remaining replacement boundaries. |
| P1-05 rclone module CI | The existing Ubuntu job race-tests/vets rclone packages and dynamically loads the host/plugin. A separate Ubuntu 24.04 job builds that pair from one module graph and exercises provider registration, recursive listing, copy, and a real read-only kernel FUSE mount against the TLS loopback mock; it verifies exact bytes and requires the write probe to fail with `EROFS`. The driver requires `/dev/fuse`, pins the API hostname to loopback, refuses conflicting hosts entries, disables proxies, and clears inherited plugin search paths for its negative control. The modules now use the configured `github.com/SensNyaha/sberdisk-DAV` origin and matching in-repository submodule paths. This is mock-backed acceptance, not live SberDisk access. | Hosted execution of all current CI jobs, offline RC reproducibility and deployment A/B acceptance remain open; current local module-path changes are not pushed.
| P1-03/P1-05 auth and CI | Windows CI includes focused repeated auth/journal cases plus complete SDK and auth package suites. Linux CI repeats five server-authoritative JWT rotation regressions under `-race` and also repeats remote-token cancellation guards five times. A newly covered boundary keeps `ErrCredentialDurabilityUncertain` visible when caller cancellation races a failed directory sync after atomic token replacement; its focused regression passed five local repetitions and `go vet ./internal/auth` passed. Hosted Linux execution remains pending. Linux CI explicitly repeats credential directory-fsync/import, auth polling deadlines and bounded network-admission tests under race, alongside full SDK/ChunkFUSE race suites; its formatting step checks every tracked Go file across modules. Linux credential replacement syncs the containing directory after atomic rename; `ErrCredentialDurabilityUncertain` survives remote-import error handling without leaking filesystem details. The full auth Linux test binary passed on the VPS with `PrivateNetwork`, 5% CPU and 256 MiB; focused directory-fsync/import tests also passed five repetitions. On `a1f07ea`, Windows package tests and vet passed; at the previous source candidate, `go test ./internal/auth ./pkg/sberdisk -count=1` passed locally (auth 2.712s, SDK 61.728s), and `go vet ./internal/auth ./pkg/sberdisk` passed. Root CI vet scopes and Linux-target ChunkFUSE vet passed. Re-run on the previous tree: the complete offline Python audit passed 379 tests in 35.830s with three native-Linux-only staging skips; release ZIP/source checks included five Windows-applicable passes and two Linux staging skips. Auth watcher systemd sandboxing now explicitly denies capabilities, ambient capabilities, device access and kernel/control-group interfaces, and restricts address families. Fresh interactive bootstrap/expiry acceptance and real outbound-only private-overlay/reboot checks remain open. Local Docker daemon is unavailable, and authorized passwordless VPS SSH does not provide hosted-CI results. |
| P0-05 resource admission | Candidate `a67407a` adds durable completion backoff for definite pre-dispatch `ErrNetworkBusy`; unknown or dispatched POST outcomes remain blocked. The admission regression now reopens the namespace/queue and requires the same durable `NotBefore`/attempt count before publication proceeds. The repeated Linux network-admission race gate now covers ten cases: mixed-operation global permits, streaming permits, aggregate rate, pre-dispatch cancellation, final/range pacing, bounded FIFO, cancellation cleanup and paced-turn fairness. The five selected V110 regressions and two newly added cancellation/fairness cases passed five local Windows repetitions; hosted Linux race remains pending. Hosted runtime race remains pending. Linux-target ChunkFUSE test-binary compilation, `go vet ./...`, formatting and diff checks passed; runtime test remains for hosted Linux CI. Queue and worker-backpressure Linux regressions previously passed five VPS repetitions under resource limits. | Hosted Linux race execution, sustained mixed-load/per-torrent progress, bounded disk/RSS, ENOSPC and endurance acceptance. |
| Release decision | No production-readiness claim follows from these local checks. Existing 2026-12-05 M0–M5 audit remains the last broad lifecycle/package evidence. | Full successor Linux/ChunkFUSE/rclone CI, remaining P0/P1 live lifecycle and recovery gates, operations acceptance and public release review. |

## 2026-12-05 — v1 acceptance checkpoint

| Milestone | Implemented and tested | Acceptance still open |
| --- | --- | --- |
| M0 Starter and regression | Sealed `d7b7b78` passed full Linux race, vet, format and build checks. The new read-only queue fixture also passed on the target VPS. The `10b2f35` manual GC progress change passed focused Linux and native VPS race checks. [Regression](OFFLINE_RC_BUILD.md#2026-12-05-linux-candidate-from-d7b7b78) · [Native fixtures](SHARED_STAGING_TWO_STOCK_LIVE.md#separate-get-only-review-of-the-beta-sources) | Full successor regression and hosted CI |
| M1 SDK and Torrent Storage | One uninterrupted VPS owner published a 1 GiB stock torrent, verified the final, confirmed GC and purge of 554 sources and cold-read the full SHA-256. A separate normal rclone read matched the same ID and SHA-256. The native 3 GiB stock run confirmed the provider final ID, full cold SHA-256 and EROFS. Its source cleanup confirmed all 925 soft-deletes and permanent deletions; independent quota audit passed. A fresh 3 GiB cold reader using the signed-422 retry passed full SHA-256 and EROFS with zero mutations. A separate strict-TLS ordinary rclone reader verified the 3 GiB final's ID/size/full SHA with no mutation; its wrapper failed to persist the terminal receipt, so the audit records the data result separately. The unrelated 1236-source two-job purge and audit units terminated failed; their cleanup state needs reconciliation. Later fresh-connection preference live acceptance, crash and endurance gates remain open. [VPS 1 GiB lifecycle](ORDINARY_LARGE_FILE_TIER.md#uninterrupted-native-1-gib-lifecycle-passed) · [VPS 3 GiB](ORDINARY_LARGE_FILE_TIER.md#signed-422-during-the-post-purge-3-gib-cold-read) · [rclone readback](ORDINARY_LARGE_FILE_TIER.md#2026-12-06--ordinary-rclone-read-of-the-purged-3-gib-final) | 3 GiB terminal rclone harness report, two-job purge reconciliation, crash and endurance gates |
| M2 Auth | Existing-session browser renewal, mTLS handoff and same-mount JWT update have recorded tests. Invalid JWT import preserves the credential file on Windows and Linux. [Auth evidence](RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md) · [Import checks](OFFLINE_RC_BUILD.md#2026-12-03-native-windows-checks-with-pinned-go) | Fresh interactive bootstrap and expiry/fallback plus the real outbound-only private overlay |
| M3 rclone | Native RO host and plugin passed real listing, copy and FUSE. Scoped RW uses the guarded test plugin and the separate ChunkFUSE owner. [Deployment proof](VPS_KERNEL_PREFLIGHT.md) | Production write and replacement recovery acceptance |
| M4 Operations | The production VPS RO mount is active. A private baseline, upgrade and rollback rehearsal passed full cold readback and EROFS in all three stages. The real 608 MiB two-client run passed both full cold reads and exact quota reconciliation at one CPU and 2 GiB with zero OOM events. [Upgrade proof](OFFLINE_RC_BUILD.md#native-read-only-upgrade-and-rollback-rehearsal) · [Terminal VPS audit](SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance) | Repeated mixed load with cleanup, actual production activation and reboot, hosted CI and live network topology |
| M5 Release | The `d7b7b78` Linux/amd64 candidate and `7df4d17` Windows/amd64 tools archives reproduced their SHA-256 and passed extraction checks. [Linux package](OFFLINE_RC_BUILD.md#2026-12-05-linux-candidate-from-d7b7b78) · [Windows package](OFFLINE_RC_BUILD.md#2026-12-04-windows-tools-from-7df4d17) | The remaining A/B gates and public release review |

The focused `completion-cleanup-status` check passed against the
original live 3 GiB queue and a locked read-only snapshot on the VPS.
It reports only durable local status. On 2026-12-05 at 06:27 UTC the
independent 3 GiB purge audit confirmed all 925 permanent deletions and
3879731200 bytes of returned quota. The first post-purge cold read stopped
at 08:32 UTC with signed GET HTTP 422 and no complete digest; its failed
report is retained. A fresh reader started at 10:06 UTC with the signed-422
retry candidate `7bf1b8f` and passed at 11:54 UTC: all 3221225435 bytes and
the expected SHA-256 matched, EROFS held, mutations were zero, the mount was
absent, and peak memory was 66764800 bytes with no memory events. Its
independent report and cumulative ledger are detailed in
[the 3 GiB readback record](ORDINARY_LARGE_FILE_TIER.md#signed-422-during-the-post-purge-3-gib-cold-read).
The newer bounded fresh-connection preference has offline race/vet coverage,
but this live read predates it. At 07:30 UTC the 608 MiB alpha soft-delete
execution and independent audit confirmed 626 sources, all 610 beta
sources preserved, zero new purges/uploads and zero OOM events. The
single dependent beta GET-only review passed at 07:51 UTC (610 sources,
no provider mutations, mount absent, zero OOM). At 09:59 UTC the reviewed
610-source beta soft-delete actor and its independent local auditor were
started with the exact current plan. The failed 3 GiB reader audit matched
all 3718 local files except cumulative ledger spend; a local-only limit
increase preserved all counters and raised the ceiling from 90 to 96 GB.
At 10:06 UTC a new read-only cold actor started with the signed-422 retry
candidate `7bf1b8f`. Root and rclone race/vet passed for that candidate;
ChunkFUSE full regression and the offline six-binary build also passed.
The independently verified, reproducible Linux RC ZIP for `7bf1b8f`
has SHA-256 `c2ff9545da07d9c465547538325736a2f4a4e20baaf0adf535d12b7c5e67c14d`.
Beta soft-delete and its independent audit completed at 10:59 UTC:
all 1236 two-job source deletions confirmed; both final identities
preserved, no new uploads or purge. At 11:19 UTC a fresh GET-only combined
purge-plan review was started and completed at 11:26 UTC. Both actual
GC receipts passed independent review again on the workstation. The
1236-source plan was admitted once for permanent purge at 11:31 UTC,
with a separate local terminal auditor. The 3 GiB read-only successor
reported 2684354560 bytes of prefix progress at 11:24 UTC and continued
reading slowly at 11:32 UTC. The new `a197d44` local readback-budget CLI
passed focused race/vet/build; full successor regression is active.
At 13:18 UTC the separate combined purge was still running under its exact
reviewed invocation: 424 attempts and 423 confirmed absent receipts. Its
independent audit is waiting for the owner. Do not retry the one unresolved
request. Ordinary rclone readback remains open.
[Status command](TORRENT_COMPLETION_PURGE_ACTIONS.md#inspect-cleanup-from-the-local-queue) ·
[Two-job evidence](SHARED_STAGING_TWO_STOCK_LIVE.md#separate-get-only-review-of-the-beta-sources).

## 2026-12-02 — earlier Linux candidates and VPS preparation

The internal `c4d43f8` Linux/amd64 candidate includes the bounded
signed body retry in torrent verification streams. Full race and
vet, the six-file build audit and the independent ZIP audit passed.
[Package evidence](OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-c4d43f8).

The internal `8fc8160` Linux/amd64 candidate passed full root,
rclone and ChunkFUSE race and vet, the six-file build audit and
the independent ZIP audit. Its ChunkFUSE owner matches the live
one-vCPU 1 GiB VPS test binary. [Package evidence](OFFLINE_RC_BUILD.md#2026-12-02-internal-candidate-from-8fc8160).

At this checkpoint the real 1 GiB provider lifecycle was active. The `593e422` 608 MiB
bundle passed the two-Transmission offline ext4 rehearsal,
including both full cold SHA-256 values. The `3103bac`
bundle was staged with the metered quota floor. VPS provider
acceptance for both sizes remains open.
[VPS 1 GiB checkpoint](LARGE_AUTOMATIC_LIFECYCLE.md#fresh-provider-lifecycle-with-signed-get-reset-recovery) ·
[Two-Transmission rehearsal](SHARED_STAGING_TWO_STOCK_LIVE.md#december-2-native-ext4-rehearsal-completed) ·
[Updated native bundle](SHARED_STAGING_TWO_STOCK_LIVE.md#december-2-quota-bounded-native-bundle).

## 2026-12-01 — mounted large GC deadline and VPS evidence

The fresh real 1 GiB stock actor published a full SHA-verified ordinary
file. Its GC pass stopped at the original deadline after 740 durable
confirmations. Independent listing GETs later found the exact uncertain
source in Trash. The original intent and 85 unattempted sources remain
in the frozen transaction. See [the retained VPS evidence](LARGE_AUTOMATIC_LIFECYCLE.md#terminal-result-of-the-prepared-source-provider-actor).

The updated owner gives the proof and deletion phases independent
deadlines. It stops before the next durable source intent as the
deletion window closes. Linux race, vet and CLI validation passed.
The native loopback test on one CPU and 2 GiB completed automatic
publication, GC, purge and cold FUSE readback with zero memory events.
[Deadline regression and resource evidence](LARGE_AUTOMATIC_LIFECYCLE.md#separate-deadlines-for-mounted-large-gc).

The separate approved four-source VPS purge matched the quota recovery
and verified cold reads of all three protected finals. The complete
fresh 1 GiB provider lifecycle and production release remain open.
[VPS acceptance records](VPS_KERNEL_PREFLIGHT.md).

## 2026-11-30 — budget admission before the first manual purge pass

In the loopback control, the previous code sent all five synthetic purge
POSTs with the budget one byte short, then stopped during the final proof.
The updated CLI refuses both the one-byte and one-operation shortages
before spending, creating a transaction or dispatching a POST. An exact
ledger completes all five sources, reads both protected finals and
observes the 20480-byte synthetic quota delta. The bounded exact case
confirms two sources and pauses. The initial test wrapper stopped after
the negative control because it expected the unsanitized error string.
The corrected wrapper matches the observed error and POST count.

The one-CPU Linux focused ChunkFUSE race suite passed in 215.813s with
the 106- and 172-source cases, pause/recovery and cold kernel checks. Vet
and owner build passed with no memory events. The native loopback-only
VPS invocation `6cc294ba0e6940bcb0ac68448c47ee0d` passed the budget
matrix, used one CPU and 1 GiB with no swap, and exited 0 with a
61108224-byte peak, zero memory events and no remaining cgroup. The
test executable SHA-256 was
`35bd890d4bfd3f398ae228bea6c8b905ce4a5abafffe755eea4a1c06239e3753`.

## 2026-11-30 — first-pass manual GC budget admission

The previous code admitted a new transaction one payload byte short,
spent 78966 bytes on two proofs, and stopped at the Volume's final read.
The updated manual path refuses a one-byte or one-operation shortage
before any spend or cleanup transaction. Exact ledgers complete the
unbounded five-source fixture and the bounded two-source pass with exact
durable receipts. The first offline control used a wrapper without the
CLI's accepted offline store identity. Its failed setup is retained.

The Linux focused ChunkFUSE race suite passed in 70.515s on one CPU and
2 GiB. Vet and owner build passed with zero memory events. The native
VPS invocation `412c797eab35481d95e190af0270c7b6` used one CPU and 1 GiB
without swap and passed range counting, batched and individual proofs,
and the manual first-pass matrix. It exited 0 with a 61095936-byte peak,
zero memory events and no remaining cgroup. The binary SHA-256 was
`8fae9ea261425e4656d2803bb7e99549ba52e1b29b1535e2d3bfb90c6ec2184f`.

The previous native range fixture inherited a journal directory mode
incompatible with the SDK's private-directory check. The corrected test
creates its own mode-0700 directory and passes under `UMask=0022`.
The earlier failure remains in its journal. The real cleanup continues
using its originally sealed binary and the production RO mount is active.

## 2026-11-30 — operation budget for large ranged final proofs

The retained 1 GiB final with 937 sources used 1071 ledger operations in
the successful native GET-only plan. The previous operation floor was
942. The new floor matches the observed 1071 using 937 source reads,
two source listings, 128 final ranges and four final identity operations.
The negative control reproduced 942 and the corrected Linux test passed.

A 128 MiB plus 37-byte read used exactly 19 internal ledger operations
with one operation per range and two identity pins. The Linux ChunkFS
race suite passed in 107.295s. Focused ChunkFUSE race passed in 59.009s
with the exact 101-source, 106- and 172-source execution and kernel cold
read cases. Vet and owner build passed under one CPU and 2 GiB without
memory events. The active VPS cleanup uses the earlier sealed owner.

## 2026-11-30 — exact operation admission for batched GC proof

The 101-source loopback SDK regression starts at the cumulative operation
ceiling minus 106. The previous preflight rejected it before spending
anything. The updated preflight proves the final and every source with
exactly 106 operations. With one fewer operation it still leaves both
counters unchanged and emits no plan. Both cases send zero mutation calls.

The one-CPU Linux focused ChunkFUSE race run passed in 74.536s, including
the legacy minimum-budget checks, 106- and 172-source cleanup and cold
kernel readback. Vet and owner build passed with zero memory events. The
real VPS planner continues using its original sealed binary.

Native VPS invocation `7035718b504940d1b182a3b4c7a58fcb` passed the new
batched and existing individual-proof cases in 25.49s and 0.43s. The
loopback-only unit used 1 CPU, 1 GiB with no swap, and held no provider
credential access. The race executable SHA-256 was
`1499523dc4da96685993090447b9d548c3f4c81f5c86b3a6b3722caa38cbbb02`.
The unit exited 0 with a 60846080-byte peak, zero memory events and no
remaining cgroup. The previous matrix launch failed before opening its
runner because the argument ended with a carriage return. It is retained.
The deployed RO owner kept PID 2123201 and zero restarts.

## 2026-11-30 — batched source content proof

The 101-source SDK fixture used 103 logical operations with the new content
proof, down from 303 with the same payload budget. It rejected an ID change
between the initial listing and the first download, and a second case where
the listing changed after all payload reads. Neither failure published a
partial proof. ChunkFS race passed in 107.946s and focused ChunkFUSE race
passed in 81.864s, with vet, owner build and zero OOM events.

Native VPS invocation `cf471632f72d4d038a4db4052b6dd2f0` independently
verified all three selected retained objects against their exact IDs, sizes
and full SHA-256. The read-only observer exited 0 after 16.85s with 39
metadata GETs and three payload GETs over verified TLS. Its separate
ledger reserved exactly 12582912 bytes over five logical operations. Its
test binary SHA-256 was
`e97cb951167d5a8a8b0cb8c7fda7c28203026748f436fd6c418fada6d36ca790`.
The original retained actor exited 1 during its old pre-admission review
with the final verified and no GC or purge transaction. The larger cleanup
and cold read remain to be accepted on a separate continuation.

## 2026-11-30 — large source ownership metadata batch on the VPS

For large owned cleanup, a volume with more than 100 sources can resolve
IDs and sizes in one complete parent listing. The detached preflight still
validates every upload receipt and later verifies the source content. The
SDK rejects duplicate or missing targets and inconsistent pagination. It
returns no signed download URLs from this lookup.

The one-CPU Linux regression charged 101 logical metadata operations on
the old implementation and one on the new implementation for the same
101-source fixture. Removing one receipt stopped the proof before payload
spend, admission or any delete. SDK, ChunkFS and focused ChunkFUSE race
checks passed, including the existing small-owner and kernel scenarios.

The separate live observer on the native VPS ran in invocation
`a2f8ebfe57ae4aadb3dc1cf25ee4bafe`. It matched all 937 source IDs and sizes
against the pinned source proof and owned receipts in 4.54s with ten GETs
to the exact active parent over verified TLS. It downloaded zero payload
and sent zero mutation requests. Its SDK test binary SHA-256 was
`124c91072e7249e3f66486cd29b9b25699e54f83543a39ccfe39aee6a02a2fbe`.
The observer exited 0. The separate 1 GiB actor continues its content
proof with the earlier sealed code, and production RO stayed active.

## 2026-11-30 — purge confirmation after one Trash scan

SDK snapshot `ea51b54` uses the GET-only recovery proof for the post-POST
poll. The healthy fixture made one successful Trash scan. The delayed
fixture made two scans, including one that still returned the ID. A source
restored during the scan left the pending and attempted receipts intact.
The SDK race suite passed 338 tests and subtests with 12 gated skips.
An unrelated multipart test fixture had raced server dispatch in 30 of 50
single-CPU repetitions. Commit `ea679cd` fixed its ordering and all 50
repetitions passed. The first failed run is retained.

The focused Linux FUSE race run passed, including 172 attempted and
confirmed purge targets, an applied lost response at the 145th target,
GET-only recovery, exact quota delta and cold read. Both vet checks and
the owner build passed. The 172-source test used the local TLS emulator.

On the VPS, invocation `aa8aa7ab138f48f5a7059806ed2f292d` passed all five
offline scenarios with one CPU, 2 GiB and no swap, including lost response,
old and cold kernel reads, and automatic large-policy lifecycle. The
native owner SHA-256 was
`42726755c3fbcb53898c32caf98edb5cda277aa752447e3d4590bf15a3e768e8`,
from the `3ac2bd4` archive with the three purge files overlaid. The native
service exited 0 with no mount or cgroup left, a 42627072-byte peak and no
memory events. The production RO mount stayed active with zero restarts.
The full offline regression for `ea51b54` passed and its six-binary ZIP
passed independent verification. See [the RC record](OFFLINE_RC_BUILD.md#2026-11-30-internal-candidate-from-ea51b54).

## 2026-11-30 — parallel source checks for large mounted cleanup

Code `6a1feb4` overlaps metadata and content checks before large owned GC
admission. It reuses the bounded source proof workers and leaves one shared
network slot for other operations when the configured limit permits it.
In the new race test, two metadata checks overlapped, a foreground request
used the third slot and one failed check canceled its blocked peer. The
test confirmed zero payload spend, admissions and delete attempts. It
passed ten times with the strengthened cancellation check. The focused
suite passed 92 tests and subtests, with four gated skips. Vet and owner
build passed.

The native VPS invocation `c7ab6587645543b796730f9db69f2090` passed all
11 required offline checks with one CPU, 2 GiB and no swap. The owner
SHA-256 was `fc7a4a53882ad4d644fa66af876b5d06934722a1bc66e82d103e80587c9f460d`
and the race helper SHA-256 was
`6b9a72a8321acf2093a2e0532ceca2f6f0e8786a77393361348caa50ba785a07`.
Both were built from the `ad3da86` source archive with the five exact Go
files changed in `6a1feb4` overlaid. The test could reach loopback only,
and credential paths were inaccessible. The service exited 0 with no
remaining cgroup or mount, peak memory 143638528 bytes and zero memory
events. Production RO kept its PID and zero restarts. The separate real
1 GiB actor continues with its earlier sealed code and policy.

## 2026-11-30 — staged-read update on the native VPS

Snapshot `ad3da86` passed nine offline kernel FUSE checks on the VPS with
one CPU, a 2 GiB limit and no swap. The test used the owner SHA-256
`c5deb9a1f45a5a551653a8526e165bc0404f49fcfecfb188827ff0713db081d7`
and race helper SHA-256
`b0034b793a778510b72c62decb1723e44792efd9ace72005f7f1e530dd360fda`.
The separate `sberdav-kernel-preflight-ad3da86.service` invocation
`98fcddcb01244dad943ecf6e1790a904` ran with loopback only and credential
paths inaccessible. It explicitly passed stock crash/resume, completion,
cleanup and recovery fences, staged read-only recovery, corrupt staging
and three ENOSPC boundaries. It exited 0 with peak memory 129642496 bytes,
all memory event counters zero and no remaining test mount or cgroup.
Production RO retained the same PID and zero restarts. The full Linux
regression and RC build for this source snapshot passed. The independently
verified ZIP contains the same owner binary that passed the native test.
See [the build and package record](OFFLINE_RC_BUILD.md#2026-11-30-internal-candidate-from-ad3da86).

## 2026-11-30 - current offline candidate built and verified

Snapshot `dac73fa` passed full root, rclone and kernel FUSE race and vet
in a network-disabled Linux container. All six amd64 artifacts passed
the current toolchain, dependency, hash and plugin registration audit.
The internal ZIP passed standalone verification with SHA-256
`10fb47c7c8623cd304396b6745c2c550d751da627ed9d5255956c6fda128992f`.
The exact RC owner also passed all six native offline kernel FUSE checks on
the VPS with one CPU and a 2 GiB limit in 54s, with zero memory events.
The separate VPS installation from the verified ZIP passed read-only
plugin registration as `sberdav`. A private FUSE mount through the real
provider passed full test-file SHA-256 and `EROFS`. The production service
retained the same PID and zero restarts.
The retained 1 GiB VPS run finished its Transmission download on the earlier
owner binary, proved every source, published the final and verified its full
provider readback. Cleanup, the independent terminal reads and production
release gates remain open.
See [the offline build record](OFFLINE_RC_BUILD.md#2026-11-30-internal-candidate-from-dac73fa).

## 2026-11-29 - retained 1 GiB continuation started on VPS

The recovered-copy continuation now has a dedicated one-use runner. Its plan
pins every state, queue, policy and stock input needed to authorize further
uploads and cleanup, preserves the 64 GB cumulative ledger, and requires the
reviewed copy at the original absolute paths. It forces Transmission verify,
then requires exact source receipt proof, full kernel bytes, final publication,
owned GC/purge, full SDK final SHA and cold FUSE/EROFS. A network-disabled
checkpoint preflight and synthetic recovered fixture pass under race; vet
passes. The exact native checkpoint preflight passed in 7.63s. The retained
VPS invocation started Transmission disk verification on the recovered copy,
carrying 17.13 GB of prior reservations. The live lifecycle is still open.
See [recovery evidence](VPS_PENDING_RECOVERY_759EC306_20261129.md).

## 2026-11-29 - exact pending recovery and read-only resume claim audit

The failed 759ec30623794cd3 actor remains frozen. Both 4 MiB source
GETs matched exact receipts and provider identity. Offline recovery
committed the verified pending generation only in an independent copy;
32 staging files pruned, 591 refs, original inventory unchanged.
New spend is carried solely by the copy ledger. The nil-writer audit
verified all 43,312 claimed Transmission blocks (709,623,808 bytes).
The sealed 38bc403 six-test kernel FUSE race preflight passed without OOM.
A separate real kernel FUSE read of three claimed ranges passed on the
recovered copy. Its ledger is 17133731803/64GB bytes and 6900 ops.
No stock restart or cloud mutation.
See [recovery evidence](VPS_PENDING_RECOVERY_759EC306_20261129.md).
## 2026-11-29 - current 1 GiB actor failed at 66.1%; bounded GET fix

The exact native actor on 3486f84 is terminal after signed download_body
timeout during a FUSE write, 7126.99s, no OOM or restart. The journal-bound
collector proved 590 original refs/receipts, 6144 staged record SHA checks
and terminal cgroup/mount absence. One Volume pending has a separate
matching SDK owned upload receipt; no SDK pending marker remains. No
final or cleanup transaction exists. The audit correctly refused PASS.
A two-minute child deadline now limits each immutable block download,
leaving the existing post-PUT GET retry its own opportunity under the
parent deadline and durable budget. The FUSE slow-write phase diagnostic
does not change mutation semantics. Focused TLS/race/vet and full ChunkFS
race (124.690s) passed; current-build live acceptance remains open.
See [exact terminal evidence](VPS_IMMUTABLE_BODY_TIMEOUT_20261129.md).
## 2026-11-29 — sequential publication windows validated; fresh 1 GiB failed

Bounded 1 MiB payload windows retain fresh provider/receipt checks per hit
inside the existing 16 MiB cache. Full root and FUSE race/vet/build passed
(FUSE1417.772s,270pass/100opt-in skip). Native revision-backed stock/final/
GC/purge/cold race passed265.79s with full33MiB SHA/EROFS and34coldGETs.
A separate actualAPI nil-writer kernel canary passed70.31s, checking16MiB
plus two32KiB ranges,111cachehits/16misses and unchanged non-budget evidence.
It made no mutations; productionRO retained its original PID. This is not
a full512MiB recheck or a same-condition throughput comparison. See
[cache evidence](PUBLISHED_SEQUENTIAL_READS.md).

The fresh original1GiB actor on1373ac6 failed at27.5%/2904.52s in upload
target lookup, before a mutating request. Exact underlying cause is unknown.
Its375source refs/receipts and3037stagedSHA records remain, pending/final/
GC/purge zero, ledger13572767707/64GB/5031 including unused observer prepay.
Root terminal/mount/resource evidence is preserved; never replay this actor.
Fresh uninterrupted1GiB, larger/fault/endurance and fullv1 remain unaccepted.

## 2026-11-28 — fresh VPS 512 MiB and independent rclone passed

The HTTP/2 regression passed native race in 0.92s on one vCPU; the new SDK
then passed a separate verified-TLS real metadata canary in 3.72s with no
file payload or mutation. A fresh independent 512 MiB stock trial on
`70a012b` passed in 4498.73s using 64 MiB staging, one vCPU / 2 GiB
and a new scope's durable 12 GB cap. Automatic final, independent full SHA
of the 536870875-byte final and all 507 sources, and cold RO/EROFS passed.
Native RO rclone separately matched the provider ID and full final SHA
in 61s. No old actor or ledger was reset. Peak memory was 206229504 bytes,
all memory events zero. The cumulative ledger after rclone was 7419821932 /
12 GB / 3669 operations. A separate retained-job owner subsequently confirmed
507 GC + 507 purge effects and exact 1063256064-byte quota return; old FD
and full cold FUSE SHA/EROFS passed. Its overall actor remains FAIL because
the subsequent observer called an unregistered rclone `cat` verb. A separate
GET-only `copyto` observer passed the same final ID/full SHA in 61.74s,
leaving all non-budget evidence exact. Latest ledger is 14393159199 / 20 GB /
15306 operations, with both external reservations preserved. Production RO
stayed unchanged. Fresh uninterrupted stock-to-GC/purge at 1 GiB, several GiB
and broader endurance/fault gates
remain open. This is not full v1 production acceptance. Exact evidence and
the transient-unit journal normalization limits are in
[VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-fresh-native-512-mib-stock-and-independent-rclone-pass).

## 2026-11-28 — bounded repair running; source lookup metadata canary passed

The separately prepared stock repair started once with all copied received
and checked claims cleared, fresh source generations and joined cumulative
spend. Forced disk verification completed, but stock stopped at 93.5% on
repeated FUSE write timeouts. The fixture failed in 1856.93s after the exact
owned stock process exited on TERM; mounts are absent. There is no final
or pending marker. All 1127 original files and 432 original receipts stayed
exact, and 660 staged records passed local SHA. Preserve this failed repair.
It is not fresh 512 MiB or v1 acceptance. The precise timeout phase remains
unproven; source read errors now retain safe metadata/header/body labels.
The next pressure source subsequently passed one nil-writer full 2 MiB GET
with fresh before/after ID/size in 7.77s. No writer was restarted; the same
ledger now holds 4640997376 / 12 GB / 2213 operations. This later success
does not establish the earlier timeout mechanism.
Normal immutable source reads now have a separately tested one-retry policy
for a classified signed timeout before headers, with a fresh Store payload
reservation. Full ChunkFS race/vet and owner build passed. This has not
turned the retained failed repair into live acceptance.
The subsequent RO received-block audit stopped at block 17384 / piece 1086
after 309.42s. All 1165 files except its cumulative GET ledger stayed exact;
ledger is now 4926210048 / 12 GB / 2349 operations. No final or pending marker
exists. A separate TLS/HTTP2 regression reproduced a stalled connection
being reused by both metadata GET attempts; idle GET pool retirement fixes
that case, with bounded retries and clean root race/vet passing. Its link
to the original provider timeout is still unestablished.

A separate GET-only canary on the retained source compared `FindFirst` with
the original `Find`: one page versus six, same original receipt ID/size,
seven verified-TLS requests and zero file payload/mutations. ChunkFS now
uses early presence lookup for immutable reads while preserving manifest
SHA checks and full-list mutation preflights. Full root race/vet, focused
SDK/FUSE integration and all six mandatory actual kernel FUSE/Transmission
race checks passed on `c24b602`. The offline cgroup peak was 653729792 bytes
with zero memory-limit or OOM events; both containers exited 0.
The current repair actor keeps its original sealed binary. See
[VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-immutable-source-metadata-presence-canary).

## 2026-11-28 — exact repair fork prepared locally on VPS

The new local operations check the exact manifest/ledger SHA, exclude
pending uploads and pinned streams, advance the generation counter, and
only increase carried spend. Original refs/records, scope and ceiling stay
bound; no Store request is made. Both operations are durable across reopen.

An independently inventoried copy of the 1127-file checkpoint was prepared
under a network-disabled private mount namespace. Its new sequence is 5316
(next source generation 5317); spend is 3856662528 bytes / 1839 operations
under the unchanged 12 GB cap. All 527 prior source refs matched original
SDK receipts, and both old actors stayed exact after unmount. The copy's
namespace/queue reopened without API access. This is prepared state, not a
repair or new live acceptance. The bad received data remains gated pending
a bounded complete review and explicit forced-verification repair run.

## 2026-11-28 — received-block audit isolates the earlier piece 745 failure

The corrected nil-writer cloud audit stopped at received block 11920,
piece 745, offset 195297280 in 380.18s. The original pinned resume claims
that block as received, yet its cloud-backed bytes differ from the original
torrent seed. Block 93 has no staged overlays, and its original manifest
reference stayed exact. This isolates the mismatch to the checkpoint before
the previous continuation. The original I/O mechanism is not established.
All 1127 original files remained exact apart from the cumulative GET ledger,
now 2503999488 bytes / 1194 operations. The mount exited and no writer ran.

Retained launches now force stock Transmission disk verification after a
successful preflight. The failed preflight remains a fence. Any separately
reviewed repair must account for both same-scope ledgers and the previous
copy's used source generations; simply starting another copy can repeat
already consumed keys. See [VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-received-block-cloud-audit-result).

## 2026-11-28 — correct partial-torrent pre-resume audit

The pinned original Transmission resume proves none of piece 57's sixteen
blocks was received. The earlier mismatch at that piece does not prove
corruption of downloaded data. Transmission's checked-piece bitmap and its
received-block bitmap have different meanings, as shown in the
[4.0.5 resume source](https://github.com/transmission/transmission/blob/4.0.5/libtransmission/resume.cc).

The pre-resume fixture gate now verifies received block claims, including
partial pieces, against the torrent-verified seed, and counts missing blocks
separately. The final full-file gate remains strict. Race tests passed on
the VPS through read-only kernel FUSE with sparse holes, tail bytes, EROFS
and a negative claimed-corruption check. Direct read-only inspection of the
unchanged original resume found 28175 received and 4593 missing blocks.
This does not prove the integrity of all received cloud bytes; their full
independent audit and the later piece 745 failure remain open.

## 2026-11-28 — real predecessor and exact-copy CLI recovery proof

A verified-TLS nil-writer GET matched the retained 512 MiB fixture's actual
predecessor ID 1512979424, size 2097152 and full source SHA in 4.31s. The
existing ledger advanced by one block to 1042284544 bytes / 497 operations.
Current CLI plan/apply passed on a disposable copy under private mounts
with networking disabled. Only its manifest changed; all 945 original
files, SDK marker and post-GET ledger matched the checkpoint afterward.
The unknown key stays recorded as unresolved and a new generation is
reserved. A consumed-plan repeat was refused. No cloud write, cleanup,
Transmission restart or resumed live torrent acceptance occurred. See
[VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-real-predecessor-get-and-copied-state-cli-rotation).

## 2026-11-28 — local recovery of an uncertain rewritten block

Pending-block rotation now accepts a private full predecessor block and
checks it against the manifest before overlaying staged records. Both
planning and apply require the exact pending SHA; they make no Store calls
and preserve the unknown key/SDK marker. The plan includes predecessor
key/SHA and proof-file path. New writes use a fresh immutable generation;
cleanup remains fenced by unresolved historical intents.

Three core race tests and private proof-file guards passed on the native
VPS under `PrivateNetwork=yes`, 1 vCPU and a 1 GiB limit. Full ChunkFS race
passed in 63.360s, vet and the Linux owner build passed. This extends the
local recovery tool; real predecessor download, copied-state application
and fresh live acceptance remain unproven. See
[VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-predecessor-proof-for-local-pending-rewrite-rotation).

## 2026-11-28 — fresh 512 MiB VPS actor remains unresolved

A separate fresh stock Transmission actor stopped at 56.9% with repeated
FUSE write errors after HTTP 500 from multipart upload. Later rejections
lost the HTTP cause and appeared as generic transport errors. A bounded
nil-writer GET for its exact pending 2 MiB key returned 404. The upload POST
application outcome remains unknown, so neither replay nor resume is safe. No final was
published and no cleanup ran. The cumulative ledger is 1040187392 of
12000000000 bytes / 496 operations, including one conservative 2 MiB GET
reservation. Manifest, tree, binding, job and pending marker stayed
unchanged. The VPS production mount remains read-only. See
[VPS kernel preflight](VPS_KERNEL_PREFLIGHT.md#2026-11-28-fresh-512-mib-actor-and-exact-pending-get).

The Volume now retains the first pending block error in process memory for
later write/fsync refusals. Native VPS kernel FUSE race proved three EIO
responses with the original sanitized HTTP 500 multipart cause, one upload
attempt and identical pending manifest. This improves diagnosis and does
not resolve the original live upload or establish 512 MiB live acceptance.

## 2026-11-28 — native VPS shared-staging endurance and retained resume

The sealed `e023ecb` native offline profile passed on the 1-vCPU / 4 GiB
VPS in 1908.99s: two Transmission jobs, 637534196 final bytes, 1280
source references, 32 MiB shared staging, six cold reads and `EROFS`.
The service exited 0, the loop/ext4 mount was released, and the existing
read-only rclone mount stayed active. Its 2 GiB cgroup peak reached the
configured maximum; `memory.events max=917`, while all OOM counters stayed
zero. This confirms fixture correctness and exposes memory pressure, not
production headroom. See [VPS kernel preflight](VPS_KERNEL_PREFLIGHT.md).

The failed native 512 MiB writer remains preserved at 85.9%. A continuation
reached 100% but the owner blocked publication on a torrent-piece mismatch
at piece 745. A full GET-only pre-resume audit of the untouched original
checkpoint found an earlier mismatch at piece 57, offset 14942208. The
original torrent piece SHA matches the deterministic seed, while source
block 7's manifest SHA does not. Original manifest, job and binding hashes
remain exact; only the cumulative ledger advanced to 2306867200 bytes and
1100 operations from GET reads. No final, upload retry, delete, GC or purge
occurred. Correction: the pinned original resume marks all sixteen blocks
of piece 57 as missing. That mismatch cannot establish corruption of
received data. The pre-resume gate now audits received blocks, including
partial pieces, while post-completion verification still requires the full
file. Preserve both actors; the later piece 745 failure remains unresolved.

## 2026-11-27 — Linux candidate `ffb6a2e` on the VPS

The offline builder produced six Linux amd64 binaries from
`ffb6a2e3d3798b793ed9f0c0de8f80a4e26e05b0` with Go 1.26.10 and
rclone v1.75.2. Root, rclone and ChunkFUSE race tests and vet passed,
along with 190 Python tests. The full ChunkFUSE run took 1173.849s.
The regression container exited 0 without an OOM kill. The Windows
amd64 cross-build produced the auth and
chunkmerge executables and the chunkmerge test executable.
The Linux artifact audit and archive
verification passed. The 57928918-byte ZIP has SHA-256
`26d0aeb52736c8a56dd5eb350a3a9d6d608957791e16be667dc8fc30d79e1d71`.

On Ubuntu 24.04, an unprivileged transient service with loopback-only
networking extracted and verified all six binaries from the ZIP.
The rclone host without plugins registered neither SberDisk backend.
Its read-only plugin registered only the read-only SberDisk backend,
and the separate experimental plugin registered the test RW backend.
The extracted ChunkFUSE CLI reported its GC and purge flags.
The first smoke attempts caught mistakes in the probe's ZIP member
name, private-path assertion and help-text assertion. The final
probe passed with the same archive. The installed read-only service
remained active. The VPS probe log SHA-256 is
`c9238b436e08067bc2bd201af77bacbf74a67674d8486ca4f392747ece9d3aba`.

The Linux staging command then installed the verified read-only pair
into a separate versioned directory on the VPS. Five package tests
passed under `umask 077`, including rejection of a wrong ZIP digest
and cleanup after an injected intermediate failure. A credential-free
unprivileged service loaded the staged plugin. The installed service
kept its original PID. A separate transient mount then read the same
70001-byte test final with the previous pair, the staged pair and
the previous pair again. All three runs matched SHA-256, returned
`EROFS` and exited after unmounting. The deployment has the same
binary hashes under both release paths. This rehearsed selecting and
restoring paths in the isolated service. See [staging and rollback](OFFLINE_RC_BUILD.md#stage-the-read-only-pair-on-linux).

The follow-up source candidate `a6576e8` packages the staging tool and
instructions in its Git source archive. All six binaries rebuilt with
the exact hashes above. The verified 57933031-byte Linux amd64 ZIP
has SHA-256
`b767e17453de7ca4a3a25421a61b1adbdc9c4d53dfc48a074f137ee62be45295`.
rclone still reports missing embedded overview text for the custom
providers. Dynamic loading checks passed.

| v1 milestone | Current evidence | Open acceptance |
| --- | --- | --- |
| M0 Go starter and regression | Root, rclone and ChunkFUSE race, vet and Linux build passed on this candidate | Hosted CI run |
| M1 SDK | File API, immutable block and ordinary final fixtures with real-provider checks | GiB-tier continuous publication and remaining fault/endurance checks |
| M2 auth | Manual VPS tmpfs credentials, existing-profile SSO rehearsal and mTLS handoff | Fresh attended bootstrap, expiry cycle and real outbound-only overlay |
| M3 rclone | Native read-only listing, direct copy and FUSE. Guarded RW test plugin and separate ChunkFUSE live publication | Ordinary production RW and rollback acceptance |
| M4 deployment | Verified RO staging and version switching in an isolated VPS service, Windows cross-build | Upgrade and reboot acceptance on the persistent service and hosted CI |
| M5 release | Audited internal ZIP and native loader smoke | Remaining A/B release gates and public licensing review |

### VPS startup when a credential becomes available

The companion `sberdav-mount.path` starts the native read-only service
when the private credential file is published in tmpfs. In the isolated
VPS rehearsal, the normal service condition skipped startup before the
file appeared, and an atomic import triggered the mount. Another import
kept the same PID and zero restarts. Removing the synthetic readiness
file and stopping the test service reproduced the missing-file state.
The next import started a new mount.

All three readbacks matched the SHA-256 of the 70001-byte test file
and returned `EROFS` on write-open. The readiness path used synthetic
input. The isolated rclone process read the existing verified-TLS
credential from its original read-only path. The installed service
retained its PID and the temporary units and mount were removed. The
first trial started rclone but its observer could not see the mount.
The repeat checked mountinfo in the service namespace and read as the
service user. A real VPS reboot and remote credential re-issuance
remain open.

The importer now rejects oversized, multiline or empty stdin before
replacing the credential. Focused SDK/auth and CLI race and vet passed,
and the Linux and Windows binaries built. The successful VPS rehearsal
log SHA-256 is
`56d44282a782b988e01d8db91258ee30075346fca6bd66ba334ce4d62fb89d5c`.
[Native credential startup instructions](OFFLINE_RC_BUILD.md#start-when-the-tmpfs-credential-arrives).

The audited internal Linux amd64 ZIP for `e47ba12` is 57935912 bytes
with SHA-256
`ab8a17bf87bc16f114a731620691c398401f75c74614b7f97d417667954fb028`.
Its auth CLI matches the native test binary, and the other five
binaries match the previous candidate. The source archive includes
the companion path unit.

### Native VPS remote watcher validation

The native watcher unit creates the same tmpfs directory used by the
mount and receives its mTLS credentials from systemd. Every poll checks
the agent's candidate with the provider before reporting `current` or
writing the file. An unchanged candidate rejected by the provider
reports `action_required` on HTTP 401. A provider outage reports
`retry` and preserves the current bytes.

On the VPS, the native unit used an isolated network namespace with a
test mTLS agent and HTTPS provider. It published the first verified
credential with mode `0600` inside the `0700` directory. The unchanged
credential kept the same inode after successful re-verification. An
unchanged 401 and a subsequent 503 preserved its bytes and inode.
A later accepted candidate replaced the file without restarting the
watcher. Stopping the watcher preserved the test credential until
fixture teardown. The production mount kept its PID and zero restarts.

The original code reproduced the false ready state in the Go regression.
The fixed auth, CLI and SDK race tests and vet passed. Linux and Windows
builds passed. This verifies the operator's native unit and credential
state transitions with synthetic data. A real private overlay,
attended bootstrap and server-driven JWT re-issuance remain open.
The VPS proof log SHA-256 is
`1f2c2cd7b10b4c5f1f8e215504c5be283005c5936436f9690dc74c3f34959421`.
[Native watcher setup](OFFLINE_RC_BUILD.md#restore-the-credential-from-the-trusted-agent).

The verified internal Linux amd64 ZIP for `ff4dbb7` is 57937384 bytes
with SHA-256
`6dcb13b30f36dd128ee27b2b3cf694b6f16c0e3ae80e5d7cbee2d413f6f19ffc`.
The packaged auth CLI matches the native-tested binary. The other
five binaries match the previous candidate. A separate native
`doctor` command returned HTTP 200 from SberDisk using the existing
credential through its original path.

## 2026-11-27 — native VPS read-only deployment

The installed `d4a45c9` Linux host and read-only rclone plugin ran under
systemd as the dedicated `sberdav` user on Ubuntu 24.04. With verified TLS,
the native filesystem and direct rclone listings matched all 94 root
entries. Four concurrent range reads matched, including reads up to EOF.
Write-open returned `EROFS`. The unprivileged test user could access
neither the mount nor its configuration or credentials. The plugin
rejected a missing token file, a world-readable file and a symlink.

The full 1073741787-byte test object matched the expected SHA-256 on a
direct ext4 copy in 102.14s and a full FUSE read in 103.94s. The
temporary copy was removed and the service remained active without a
restart. The current manual credential lives in a private tmpfs.

The separate [native kernel preflight](VPS_KERNEL_PREFLIGHT.md#2026-11-27--native-ubuntu-2404-vps-checkpoint)
passed the six offline ChunkFUSE race tests at one vCPU with a 2 GiB
service limit on the 4 GB VPS. A [live stock Transmission run](VPS_KERNEL_PREFLIGHT.md#2026-11-27-live-result)
then published three small finals with four retained sources. Cold FUSE
and independent rclone ID/SHA readback passed. A separate VPS run
confirmed all four soft-deletes and purges. The provider returned
262144 bytes of quota and the nil-writer recovery and three final-only
cold reads passed. The native [112 MiB live tier](VPS_KERNEL_PREFLIGHT.md#2026-11-27-live-112-mib-result)
passed publication, independent source and final proofs and installed
rclone readback. The [256 MiB live tier](VPS_KERNEL_PREFLIGHT.md#2026-11-27-live-256-mib-result)
passed native publication, full SDK verification, cold FUSE and
separate installed rclone ID/SHA readback. Higher native tiers,
endurance and credential renewal after reboot remain open.

## 2026-11-27 — verified offline Linux candidate `096b4e2`

Root and rclone race tests and vet passed in a network-disabled native
ext4 builder. The earlier ChunkFUSE race baseline passed in 1057.690s
and used identical ChunkFUSE and runtime package sources. Its wrapper
failed after those checks when it attempted to link Go plugins as
executables. The next root rerun found two permission fixtures that
inherited `umask 077` and accidentally created private test objects.
`096b4e2` sets the intended weak modes explicitly in the fixtures. Both
focused race tests and the full root rerun then passed under `umask 077`.

The repository builder produced the matched Linux host and plugins. The
artifact auditor, packager and archive verifier passed. The internal
Linux amd64 ZIP has SHA-256
`0394c0e407264c95408b326c41d6645220b242f372855eaa5c4bba2b37fffd99`.
The native regression and build log has SHA-256
`a8c4dcbeab9f35271941c630bc1c7d8c4886d3e7f1fcdf1ff27a416269cf9b5b`.
This bundle was audited offline. The later `d4a45c9` VPS read-only
deployment is recorded above.

## 2026-11-27 — independent readback and large-file acceptance

The separate sealed read-only rclone plugin copied a previously uploaded
3221225435-byte ordinary SberDisk object to native ext4 in 827.74s.
Metadata before and after matched the original provider ID and size.
A network-disabled observer confirmed the exact on-disk length and full
SHA-256 `68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
The verified-TLS actor used three cloud commands and zero provider
mutations. It exited without OOM and discarded its temporary credential.
The result SHA-256 is
`a8ddd9ee09b9e508694fa3432e791548c52ab7a346ac4a28f8f2653998bd768e`.

The retained stock 1 GiB output and all 598 sources passed an independent
SberDisk readback, with three cold kernel ranges and `EROFS`. A fresh
1 GiB stock run reached the sealed callback and stopped in publication
on a signed GET timeout. The current offline stock 3 GiB scenario passed
on ext4. Its estimated owner and review transfer is 35.27 GB before
retries, leaving 28.73 GB under the 64 GB live ceiling. The fresh stock
3 GiB verified-TLS run stopped at 24.6% after DNS failed during
immutable block verification. The VPS independently matched the pending
block's provider ID and all 4 MiB to the original upload receipt. The
original live run remains failed. The delayed GET retry for confirmed
blocks passed a separate TLS race test on the VPS.
[Large-file evidence](ORDINARY_LARGE_FILE_TIER.md#2026-11-27--3-gib-ext4-comparison-and-full-retained-1-gib-readback).

## 2026-11-26 — rclone whole and open-ended read integrity

When the object has a known size, the read-only backend verifies the
whole-file and seek-to-end stream lengths without changing the HTTP
request shape. Early EOF returns `io.ErrUnexpectedEOF`. A one-byte
probe detects a longer response when the caller reads to EOF. Extra
bytes never reach the caller. A signed-link refresh rejects a changed
known size before opening the refreshed link.

The old backend returned success on both simulated short whole-file
and seek responses and delivered oversized bodies. Linux race and vet
passed on ext4 with those regressions, exact and empty bodies, unknown
sizes, and the signed refresh test. The matched host and read-only
plugin built and loaded. The private baseline and final race log
SHA-256 values are
`466f4c7f7f0f1dabe260c76b245775009b5b3b4566466e5d6c5a2662df3f15d9`
and `9af2668a74fe42fca1e2fa54a96fa3313a11bbd671bdb76c150e855d5f2180a1`.

With the rebuilt plugin and verified TLS, `copyto` wrote an exact
70001-byte ordinary SberDisk final to ext4. The provider ID and size
matched before and after the transfer, and the full local SHA-256
matched the original receipt. The 30.44s test sent zero POSTs and
exited without OOM. Its temporary credential was discarded. The
nonconforming responses were exercised offline. The independent
3 GiB rclone copy continues on its earlier sealed plugin.

Private live action and result hashes are
`2c8270a879c56f067b3c910aa8fe2b937fae809b979482b98468dbec38b03ef2`
and `67df216f0fed3473de50861d2072001c4616e917d08f4f0a6471f1982e84df89`.

## 2026-11-26 — completed stock large-file checkpoints

On native ext4, the standard 3 GiB offline run passed with stock
Transmission, full final SHA-256, 3098 source hashes, three cold kernel
ranges and `EROFS`. No OOM occurred at 2 vCPU and 2 GiB. The published
traffic in the earlier configuration exceeded the 64 GB live ledger
ceiling. A fresh ext4 comparison with the current staging limit is
running before full live 3 GiB acceptance.

The retained stock 1 GiB continuation automatically published its
verified final on SberDisk and recorded native exit zero. The original
outer controller result remains unconfirmed after Docker exit 255, and
the from-empty live acceptance remains open. The independent GET-only
ext4 observer now checks the full final and all 598 exact source receipts.
[Large-file evidence](ORDINARY_LARGE_FILE_TIER.md#2026-11-26--3-gib-standard-ext4-pass-and-retained-1-gib-publication).

## 2026-11-26 — current acceptance checkpoint

The real 512 MiB cleanup completed soft deletion and permanent purge
of all 172 exact owned sources, returning 360710144 available bytes.
A separate verified-TLS CLI and cold kernel FUSE run matched the
complete original final, three cold ranges and `EROFS`. The independent
auditor matched the full chain and all 344 durable SDK records.

The separate two-stock 232 MiB scope completed both soft-delete
transactions covering 130 exact owned sources. A fresh verified-TLS
read recovered both full final hashes and all 130 Trash IDs, then
matched six cold FUSE ranges and `EROFS` on both finals. Selective
permanent purge returned exactly 272629760 bytes of quota. The
independent post-purge run proved all 130 objects absent and matched
both original full hashes, six cold FUSE ranges and `EROFS`. The
two-job auditor verified all 260 durable SDK records.
The sealed read-only rclone package listed both ordinary finals and
matched their full SHA-256 values through `copyto` onto ext4 and a
separate kernel mount. Both write-open attempts returned `EROFS`.
A network-disabled observer independently verified both ext4 copies.
[Two-stock evidence](SHARED_STAGING_TWO_STOCK_LIVE.md).

The sealed `6f55d4b` suite passed the complete Linux race, vet and
build checks on native ext4. The later 1 GiB live trial pinned to that
build stopped at 60.1% after Docker exit 255. Its local checkpoint
retains 199 exact upload receipts, 2036 verified staging records and
the original Transmission resume. A separate audit of an earlier 1 GiB
scope verified all 256 original blocks and all 4096 torrent pieces
on real SberDisk. The unverified multipart intent remains preserved.
For the separate offline 3 GiB interruption, an ext4 copy reproduced
the entire original file SHA-256 through cold kernel FUSE and returned
`EROFS`. Continuous 3 GiB publication on this profile remains open.
[Current evidence](INTERRUPTED_LIVE_CHECKPOINT_20261125.md).

## 2026-11-26 — rclone bounded-read integrity

When a bounded SberDisk response ends before the requested byte count,
the rclone backend returns `io.ErrUnexpectedEOF`. The new offline
regression reproduces the original false success with a two-byte body
for a three-byte signed range with no Content-Length. The rclone module
passed Linux race tests and vet. A matched host and RO plugin built on
ext4, and dynamic loading preserved provider isolation.

The rebuilt plugin used verified TLS to read six 32 KiB ranges from the
two post-purge finals through a fresh kernel `fuse.rclone` mount. All six
hashes matched the original seeds and both write opens returned `EROFS`.
The run took 26.84 seconds and performed zero mutations. Unmount, runtime
exit and temporary credential disposal passed without OOM. The external
reservation reached 568000000 bytes and 14 rclone commands. The original
ChunkFS ledger remained byte-identical. The live test covers valid
responses. The early-EOF reproduction is offline.

Private evidence is under `dist/rclone-range-eof-validation/` and
`dist/rclone-range-eof-live/`. The offline log SHA-256 is
`f2dbca1a2324512548f4bdce94646a6ca2f1d04ee9144a2eca3eb96660f77153`.
The live action and result SHA-256 values are
`cbaf1d24fa5493102b667eb3c6208e54a1f535adb45030470b8217979952615c` and
`525354c111ebed7598d6b07e758cf7267229d911d07b78b1109e2630e38a199f`.
The pinned rclone version still reports the missing embedded overview
metadata for the out-of-tree plugin.

## 2026-11-26 — verification deadline retains the queue attempt

On native ext4, an interrupted source GET reached its deadline while
another operation held the completion queue lock. Before the fix,
both the first failure and the third failure left the old attempt
count in the pending job. The verification pass now uses the same
bounded local failure commit as the publication pass. The first
failure records backoff and the third blocks the job for review.
The compare-and-save check protects newer job state. Both test
cases ended with zero seals, upload intents and finals.

The Linux race regression passed in 39.860 seconds, including stock
Transmission and kernel FUSE with a loopback TLS backend, staged
progress across deadlines and no replay after an unknown final.
ChunkFUSE vet and CLI build passed. The rebuilt CLI SHA-256 is
`8712c9a77f3ba909332402f33ee0ec6836025429162708308b544b4f339ac1c3`.
The original failing log SHA-256 is
`621fcc53ecdd41b34e4a4371669bdb0eeccc741e9a7e1b8d5dc24fd2fa6cecd4`.
The passing log SHA-256 is
`ace7388de3a9ac68d197df0249c2c580e5e4ab1f3ec86d605add3a7119bf90cf`.
The ongoing real 1 GiB continuation uses its earlier sealed binary.

## 2026-11-26 — stopped 1 GiB and Linux regression checkpoints

Docker reported exit 255 for the running real 1 GiB test and the
`8da0ac5` offline Linux regression within 4 ms of each other, with
`OOMKilled=false`. The cause is unconfirmed. Both native volumes
lack a terminal test exit marker. The full Linux run was restarted
from the same sealed archive on an independent network-disabled ext4
volume with SHA-256
`7501de69c844afb7829e6dc85eb3b55bd44fa101ce190b81c48c02a52889ab9c`.

The separate sealed run completed the Linux race, vet and build
matrix with native exit zero. ChunkFUSE reported 468 named passes
and 85 gated skips in 1329.662 seconds. Peak memory was 1728557056
bytes, with zero memory-limit and OOM events. Saved native log
SHA-256 is `8c0e1fb045f27941c90a47f3bff9b4139d2a2bd496a34aa482bd1b2d5599d784`.
The reviewed CLI SHA-256 is
`6de2a78c49bc64acdf6054b140c014ecff40d12257de76e808688ac0187db230`.

The stopped 1 GiB read-only native snapshot verified all 2036 staged
files, totaling 182255617 bytes, and 199 original SDK ownership
receipts for 161 current and 38 retired blocks. The manifest is at
version 1 with zero Volume or SDK pending, a registered job with
zero attempts, and no final intent. Stock resume is retained. The
cumulative ledger stopped at 4198498304 of 24000000000 bytes and
1001 operations.

A separate nil-writer FUSE mount on native ext4 checked all 4096
original torrent pieces against SberDisk and local staging.
It verified 2334 complete pieces totaling 611844096 bytes and
identified 461897691 bytes of incomplete pieces in 716.67 seconds.
The file rejected write-open with `EROFS`. The original resume,
queue, manifests, journal and staging were byte-identical, and the
mount detached. The cumulative ledger advanced to 4873781248 of
24000000000 bytes and 1162 operations. The native scan exit was zero
and its proof SHA-256 was
`aff9a3572644b87f0769d4b7c66646170bcbaf7e45c2ad648a91da98dba30ef6`.
Original uninterrupted publication and resumed publication remain open.

The retained Transmission continuation helper compiled on a separate
offline ext4 volume. Its test regenerated the original `.torrent`
byte-for-byte with the original loopback webseed and computed the
expected 1 GiB file SHA-256
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
The subsequent resume used a new ext4 clone with the original resume
and the retained 24 GB cumulative ledger.

### Real resumed 1 GiB stopped at 73.0%

The resumed stock process stopped after 2254.26 seconds. The first
owner failure was `stage=block_read cause=dns uncertain=true` during
write readback. Transmission then reported `EIO`. The native test
exit was 1, Docker exited without OOM, and the temporary credential
was discarded. The snapshot has 184 current and 84 retired references,
2048 SHA-verified staged records totaling 185565185 bytes, and one
pending Volume block with a confirmed SDK upload receipt. The audit
matched all 269 receipts, including the 199 original receipts
byte-for-byte. SDK pending is zero, and the completion job remains
registered with zero attempts and no final. The carried ledger
stopped at 6345981952 of 24000000000 bytes and 1513 operations.
The stopped native proof SHA-256 is
`c88ab5d426ffca6b5d0562d6aa3aff940111958e61250716fdc9d16a6813148a`.

On a separate native clone, a nil-writer CLI reconciled the exact block
after verified-TLS reads. Two independent metadata observations matched
the original provider ID and size. The kernel read returned all 4 MiB
with the expected SHA-256 and the write-open returned `EROFS`.
The mount detached and the runtime exited without OOM in 60.97 seconds.
The live harness retained a failure after unmount because it expected
at least two payload GETs. The mount cache reused the startup block.
The independent network-disabled audit proved a single 4 MiB reservation,
an exact manifest transition, 18 selected stage records pruned, and all
269 SDK receipts plus the queue and stock resume byte-identical.
The original donor remained byte-identical. The latest clone ledger
is 6350176256 of 24000000000 bytes and 1514 operations.
The independent audit SHA-256 is
`4cd6ab90488fa3b7d7f382d766dfe76a07dfe7c5ddb7f6766101f3a2a91c738c`.
The failed stock actor is retained.

### Cold piece proof and fresh Transmission full check

A separate nil-writer kernel mount on ext4 scanned the original
4096 torrent pieces against real SberDisk. It verified 2777 pieces
and 727973888 bytes, including all 2334 previously confirmed pieces
and 443 more. It identified 345767899 incomplete bytes. The mount
returned `EROFS`, detached, and exited without OOM. The temporary
credential was discarded. All original non-budget files stayed
byte-identical. The 184 metered 4 MiB reads took the carried ledger
to 7121928192 of 24000000000 bytes and 1698 operations. The test took
987.11 seconds and performed zero provider mutations.

The piece proof SHA-256 is
`1293d127032866c101ac5bc11cabc08d26df0edf6ab9f1d8bff3e7d6f6ce4064`.
The native cold result SHA-256 is
`3fc1b82bcf04e31408e01c6bf845440bfb2dba348fc59da2f8d46c875aa8f1bc`.

A network-disabled native ext4 run used the prepared fresh
Transmission settings with full verification. Its 16 MiB sparse
fixture initially held the correct first 4 MiB. The stock client
requested a missing range before any callback, transferred the
remaining 12 MiB from the bounded loopback seed, then completed.
The full SHA-256 matched after stock exit. Race passed in 4.198s,
including test setup. The private result SHA-256 is
`05cc9e6f5303c3b6cbf986db703e8388b871b52ff572b0f1bc1c0dbce9f870c9`.

A separate real 1 GiB stock actor started with a fresh full-verification
profile and the exact original metainfo. It retained the saved profile
for comparison and cloned the 269 SDK receipts and carried ledger from
the verified native snapshot. Its action SHA-256 is
`69a64538b045da27c493b3f4abf05008bfcb22d2dd3b3cc6a1e46cc3cd3b009d`.
The fixture bounds the loopback seed at 708313014 bytes. The new actor
admitted only the same owned test namespace and automatic finalization.
Publication and independent final readback remain open.

## 2026-11-25 — interrupted live actors: local checkpoint audit PASS

Both earlier continuation actors stopped at 08:03:41 UTC, exit 255,
OOMKilled=false, unknown cause. Neither was restarted. At this point the
512 MiB GC receipt matches pass 3 byte-for-byte, with 72 confirmed,
100 remaining, no additional durable intent, active fence retained,
and a carried 11225757578-byte / 5303-op ledger. Independent
paused-prefix audit and ten mutation regression tests passed.

The interrupted 1 GiB recheck last logged 384 pieces / 24 source
proofs; the copied ledger reached 12486442971 bytes / 2852 ops.
All 591 non-ledger regular files in state, queue and journal match
the read-only donor. Neither result proves current provider state
or terminal acceptance. Fresh exact GET-only provider review remains
required, with no uncertain POST replay. Details:
`docs/INTERRUPTED_LIVE_CHECKPOINT_20261125.md`.

## Milestone status as of 2026-11-25

The project is at an internal pre-v1 release candidate. The shipped
rclone provider exposes reads. ChunkFUSE is the guarded torrent write
path. A separate experimental rclone provider covers scoped mutations.

| Milestone | Implemented | Verified | Remaining for v1 |
| --- | --- | --- | --- |
| M0 Starter | Existing SDK, CLI and integrations retained and extended | Exact RC checkout passed sealed build, race and vet across SDK, rclone and ChunkFUSE | Full-tree recheck for subsequent product changes |
| M1 SDK | Streaming reads and guarded, journaled create, upload, rename and removal | Real uploads and full readback up to 512 MiB, 172 exact permanent purges, quota recovery and cold final-only reads | Fresh uninterrupted real 1 GiB publication, broader fault and endurance acceptance |
| M2 Auth | Manual import, browser bootstrap/renewal, atomic token swap and mTLS pull | Real headless renewal on an existing Windows SSO profile and same-mount updates after a synthetic rejection. [Auth evidence](RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md) | Attended fresh-profile and MFA fallback checks, outbound-only target VPS through private overlay |
| M3 rclone | Native Go RO plugin, matching host, separate scoped RW-test plugin | Exact packaged host and RO plugin passed real listing, ext4 copy and kernel FUSE. The scoped VFS update has separate evidence. [VFS update](RW_V125_FUSE_UPDATE.md) | Production write and replacement recovery acceptance |
| M4 Operations | Example configs, CLI, systemd templates, build CI and Docker preflight | Six mandatory kernel and stock Transmission scenarios under 2 vCPU and 2 GiB. [Kernel preflight](VPS_KERNEL_PREFLIGHT.md) | Hosted CI run, actual target-host install, service restart and live private-overlay acceptance |
| M5 RC | Internal Linux/amd64 ZIP with sealed source, build script and six binaries | Exact ZIP contents and hashes, byte-identical assembly, Linux extraction and loader smoke. [RC archive](OFFLINE_RC_BUILD.md#2026-11-25-internal-zip) | Target acceptance and public release review |

## 2026-11-25 — internal Linux RC ZIP assembled and loaded

The internal archive contains the sealed `a2cd5b0` Git source, its
build runner and six audited binaries. Standalone verification, a
byte-identical rebuild, Linux extraction, ChunkFUSE CLI invocation and actual
RO/RW-test plugin loading passed. All 151 Python tests passed. The
archive hash and reproduction command are in `docs/OFFLINE_RC_BUILD.md`.
The live provider and actual VPS gates remain open.

The sealed `52acefd` checkout subsequently passed the complete Linux
race, vet and build run in 1270.03s. ChunkFUSE reported 455 named passes
and 85 gated skips. The source archive SHA-256 is
`e685f275a31a5541b8676f481117b9ea48d1084a11ceea6268ba8f265b36ef22`.

## 2026-11-25 — exact packaged rclone RO against real SberDisk

The host and RO plugin extracted from the sealed `a2cd5b0` ZIP used the
original v135 disposable test finals with verified TLS. `lsf` returned
exactly three expected paths, including both same-basename files in their
own directories. `copyto` wrote 184021 bytes to a new ext4 Docker volume.
The kernel `fuse.rclone` read-only mount independently read all three
files and matched each original full SHA-256. Kernel write-open returned
`EROFS` for each. A separate network-disabled container rechecked the
native disk copy hashes after the original actor exited. The live run
passed in 77.16s with no provider mutations or OOM, and the ephemeral
credential was discarded. The independent rclone read reservation is
now 2000000 bytes over nine commands, including the previous run.

## 2026-11-25 — real cold FUSE with corrected cancellation accounting

The patched `163abf9` CLI mounted a new native copy of the completed
384 MiB test in read-only mode against real SberDisk. All six 32 KiB
ranges matched the saved hashes for both finals, and write-open returned
`EROFS`. The run reserved exactly 196608 payload bytes over six further
operations, taking the carried ledger to 12604216831 of 16000000000 bytes
over 4956 operations. The donor and all non-ledger files stayed
byte-identical. Unmount, helper termination and credential disposal
passed, with zero OOM. Host time was 61.09s.

The same sealed `163abf9` checkout passed the complete network-isolated
Linux race, vet and build run in 1233.22s. ChunkFUSE reported 455 named
passes and 85 gated skips. The test source archive SHA-256 is
`4d6330206735bec550fd6eda4b9bd56b4736a3d54cb87e22b6a96cda8cf20476`.
The CLI and stock harness were rebuilt from that archive before running
the ChunkFUSE, rclone and root Go modules.

The sealed `a81805e` checkout passed the same complete Linux gate in
1235.50s, with 455 named ChunkFUSE passes and 85 gated skips. The archive
SHA-256 is `a0efdce71aa931d68da9a00525a96ddd5776f23a29bbb671775a0db1191c930c`.
The subsequent ext4 truncate fix passed its separate kernel and recovery
gates.

## 2026-11-25 — live 1 GiB stopped during final multipart

Stock Transmission delivered all 1073741787 bytes and entered the
completion hook on the fresh 4 MiB profile. The completion queue sealed
the file, then blocked when final multipart reported
`uncertain=true stage=multipart cause=transport phase=request_write`.
The controller failed after 18332.16s. The final intent is unverified and
the owner-bound SDK pending3 record has no completed source SHA. An
offline check matched all 581 retained upload receipts to the 256
current and 325 retired blocks by scope, path digest, size and SHA-256.
It also matched the pending owner hash to the original sealed file.
The cumulative ledger ended at 12205424603 of 24000000000 bytes over
2657 operations. All helpers stopped, the mount was absent, peak memory
was 407351296 bytes with zero OOM events, and the temporary credential was
discarded. The original snapshot remains available for GET-only review.

In a separate verified-TLS review, the exact packaged read-only rclone
listed the destination directory twice. The final name was absent in
both listings. The check took 25.58s and transferred zero file bytes.
The pending marker, original receipts and ledger matched before and
after. This observation leaves the multipart outcome quarantined.

A separate `a81805e` nil-writer kernel FUSE mount used a native ext4 copy
of the failed actor. It read three exact 32 KiB ranges from the original
sources on SberDisk, including one across a 4 MiB boundary. All three
matched the fixture SHA-256 values and write-open returned `EROFS`. The
copy reserved 16777216 bytes over four further operations, carrying the
ledger forward to 12222201819 of 24000000000 bytes over 2661 operations.
The donor and every non-ledger file stayed byte-identical, including the
blocked job and SDK pending marker. Unmount, helper exit and temporary
credential disposal passed without OOM. Host time was 55.56s.

A separate full source audit stopped at torrent piece index 448 after
28 exact source proofs. Its log gives no specific provider cause. The
controller retained the failed result and kept every non-ledger file
byte-identical. The copied ledger reached 12352225243 bytes and 2752
operations, with zero provider mutations, no OOM, and the credential
discarded. A separate GET-only run on a new ext4 copy verified current
blocks 27–31 around the previous stop at piece 448. All five provider
IDs, sizes and full SHA-256 values matched the owned receipts and
manifest. All 80 original torrent pieces in the 20 MiB window matched.
The exact final path remained absent in both metadata checks and the
pending multipart marker, receipt set and other non-budget evidence
were byte-identical. This check used five data GETs and zero mutations
in 113.69 seconds. The cumulative ledger advanced to 12373196763 of
24000000000 bytes over 2769 operations. The runtime exited without OOM,
all helpers stopped and the temporary credential was discarded. The
earlier read stop remains recorded, and full source reconstruction for
this failed actor is still open. A separate nil-writer ext4 copy
attempted to read all 4096 pieces from the 256 current source blocks.
It started from the latest cumulative ledger with at most 512 data
attempts and zero mutation requests. Docker exited 255 at 08:03:41
UTC with only 384 pieces / 24 source proofs in the last retained
progress marker; see the local checkpoint audit above.

## 2026-11-25 — staged 1 GiB / 4 MiB publication on ext4

Sealed `6c11bcf` passed the race-enabled, network-isolated stock
Transmission and kernel FUSE workload in 2297.70s. The automatic final
contained 1073741787 bytes and matched independent full SHA-256 and cold
range reads. The test checked 454 exact retained sources and confirmed
that the 1998 staged records at the callback produced no additional
immutable source blocks. The final manifest used version 4. The owner
admitted 12578717624 application bytes and sampled local state peaked at
203923456 bytes. The test ran on a native ext4 volume with 2 vCPU and a
nominal 2 GiB cgroup. Observed memory peak was 2147663872 bytes, with
26934 memory-limit events and zero OOM events. This records the memory
pressure of the disk-backed offline store. The fresh provider gate for
this build is still open.

The subsequent complete `fd44fa5` Linux run stopped after 1253.56s on
the batch reservation fixture. The fixture expected the old 40 MiB
serial reservation for a 4 MiB source. The new 24 MiB reservation allows
two such clean finalizers within the 64 MiB limit. The failed log retains
458 named ChunkFUSE passes and 85 gated skips. The serial test now uses
8 MiB source blocks, which still require 40 MiB per finalizer.

The corrected sealed `c9494cb` Linux suite passed in 1146.66 seconds.
ChunkFUSE recorded 460 named passes and 85 gated skips. The root and
rclone race suites, all three `go vet` runs and the Linux CLI/helper
builds passed. The independent staged 1 GiB monitor pins these
artifacts and requires native ext4, whole-final SHA-256, exact retained
source receipts and cold read-only FUSE. Its local preflight passed.
The fresh provider 1 GiB run has not started.

## 2026-11-25 — live 512 MiB final and 172 source objects reverified

The sealed `a2cd5b0` CLI used a separate native-volume copy and
verified TLS to read the full 536870875-byte final and all 172 original
sources, totaling 360710144 source bytes. Every provider ID, size and
SHA-256 matched the original plan. The new plan differed only in its
creation time. Its SHA-256 is
`7f8efb8c37dcac23d85c7e1af872fc196be84d1ddb40096b1a9d44860d7528c5`.

The GET-only run passed in 678.78s. It reserved another 897581019 bytes
under the existing 24 GB ceiling, for 4716198066 bytes over 2316
operations. The donor ledger, original manifests and all 173 upload
receipts remained byte-identical. The helpers exited without OOM and
the temporary credential was discarded. The bounded 24/24/24/24/24/24/24/4
soft-delete continuation now passes local preflight with this ledger.
It is queued behind the active 1 GiB writer so the later quota proof
can use a separate observation window.

The offline receipt auditor now supports this 172-source tier with
`--large-512`, the original GC plan, and its independently pinned SHA-256.
It checks all eight GC and purge passes, the exact source identities,
the final-only manifest, the carried ledger, the quota increase and
three deterministic cold FUSE reads. All 156 Python tests passed. The
previous live 69- and 106-source snapshots also passed offline audit.
The separate 172-object purge requires the completed 512 MiB GC receipt
and current Trash review before it can run.

The 512 MiB soft-delete run began after the 1 GiB writer exited. Its first
pass confirmed the first 24 exact plan keys. An independent local check
matched the saved receipt, original plan, protected final and CLI log.
The pass receipt SHA-256 is
`3eb586539d99d4c77842e7a9bf1c5fc3354fd6907776db56eda55e9cd95506ac`.
The second pass confirmed 48 cumulative exact keys. The independent
receipt check matched both pass checkpoints to the same execution queue
seal and the original plan. The second pass receipt SHA-256 is
`4c5cce7fd9bc1d5abfa71536c9d5b5067ffd77ba31cbe8cecd6a8af4fa3635d6`.
The controller began the third pass with 124 planned objects remaining.

The original third pass stopped before recording any additional delete
intent. The action log gives a generic stop and leaves the exact cause
unresolved. The saved transaction is byte-identical to the second pass,
still `paused` at 48 confirmed objects. An independent local review
checked the 173 original upload receipts, 48 exact soft-delete markers,
124 remaining references, the protected final and the active fence.
The stopped ledger held 8801449977 of 24000000000 bytes over 4271
operations. The runtime exited without OOM and discarded the temporary
credential.

The separate verified-TLS GET-only review passed in 671.98 seconds. It
matched the original final ID and all 536870875 bytes, the exact IDs,
sizes and full SHA-256 for the remaining 124 active sources, and the 48
previously confirmed Trash IDs. It sent zero mutation requests. All
non-budget evidence and the donor ledger were byte-identical. The
review copy carried 9598367700 of 24000000000 reserved bytes over 4712
operations. The runtime exited without OOM and discarded its
temporary credential.

A separate continuation started from that review copy and the original
paused receipt. Its plan permits 124 new soft-delete POSTs in passes of
24, 24, 24, 24, 24 and 4. Each pass checks the cumulative receipt and
the sealed queue before starting. An uncertain request stops the run
with its evidence intact. Permanent deletion and quota verification
remain a separate action after the final and full Trash review.

The first continuation pass completed with 24 additional confirmed
soft deletions and a cumulative total of 72. An independent local check
matched all three prefix receipts, the original execution queue seal,
and the exact 24 newly authorized keys. The third receipt SHA-256 is
`abb054756f87d4b67e30a05bb6c6b3012e1e318d7c23048b7168adb846b2f1da`.
The fourth pass started with 100 objects remaining in the approved plan.

## 2026-11-24 — confirmed-purge batching verified on real SberDisk

The `98f4c2d` CLI rechecked all 106 completed purge IDs and read both
protected finals in full on a separate native Docker copy. The GET-only
run passed in 350.36s. The receipt, all non-ledger files and the
original volume stayed byte-identical. The copy reserved 402653200
additional bytes and finished at 12604020223 of 16000000000 bytes over
4950 attempts. Helpers exited, no OOM was recorded, and the temporary
credential was discarded. The full sealed Linux race, vet and build
passed in 1157.14s with 437 named ChunkFUSE passes and 85 gated skips.

The source-controlled 1 GiB profile started a fresh live run after the
232 MiB two-stock test and the ext4 offline preflight passed. It uses
4 MiB source blocks, 192 MiB per-file staging, 196 MiB aggregate
staging and a 24 GB cumulative ledger. The earlier failed 1 GiB actor
and its evidence remain intact. Live completion is pending.

## 2026-11-24 — internal offline RC binary build PASS

Archived a2cd5b0 source built six Linux/amd64 artifacts with Go
1.26.10, rclone module v1.75.2 and CGO. Same-environment repeated
builds matched all six hashes; actual dynamic plugin registration,
RO/RW isolation, exact build metadata and independent artifact audit
passed. Build cgroup peak 395096064 bytes, zero max/OOM events.
The first failed assertion and upstream missing-overview warnings
are retained, not hidden. SDK and rclone race/vet gates also passed.
See `docs/OFFLINE_RC_BUILD.md` for reproduction and exact SHA evidence.
No public redistribution, live provider or production acceptance.

## 2026-11-24 — offline VPS kernel preflight PASS

Sealed source 193032d completed six mandatory kernel/Transmission
tests on Linux Docker with 2 vCPU and 2 GiB, under Race Detector,
without skips. Go 1.26.10 CLI build and vet passed. Both pending
cleanup fences permit only a read-only FUSE mount; crash restart,
ordinary single/multifile completion and cold owner-purge finals
passed. Docker exited 0; cgroup peak 296480768 bytes and zero
memory max/OOM events. Negative CPU/environment guard tests passed.
Reproduction and pinned evidence: `docs/VPS_KERNEL_PREFLIGHT.md`.

This closes the defined offline kernel preflight, not real VPS
deployment or live SberDisk acceptance.

## 2026-11-24 — 608 MiB two-stock shared staging endurance (offline ext4)

The sealed fa45442 source passed `TestOrdinaryStockEnduranceSharedStagingOnExt4`
in 1912.05 s: 637534196 final bytes, 1241 retained source objects,
32 MiB shared staged-payload limit, 34508800 bytes peak physical
staging, 48 MiB physical guard. Both independent stock clients
overlapped, completed and published byte-exact ordinary finals.
The independent final/source proof, six cold range reads, EROFS and
loop/ext4 release succeeded; Docker exit 0, OOMKilled=false.

The observed cumulative memory peak was 2147741696 bytes under a
nominal 2 GiB cap. Late-phase samples show substantial offline-store
filesystem cache pressure but no observed OOM; this is not evidence
of sufficient production headroom. Details and pinned evidence:
`docs/SHARED_STAGING_ENDURANCE_OFFLINE.md`.

The defined offline endurance gate is accepted. Real-provider
1 GiB, real GC/purge and production VPS acceptance remain open.

## 2026-11-24 — two stock clients / one FUSE / 64 MiB staging PASS on real SberDisk

The live real-provider test `TestOrdinaryStockSharedStagingRealProvider`
finished **PASS** with two concurrent stock Transmission processes.
`alpha.bin` (117440529 bytes) and `beta.bin` (125829091 bytes)
completed through one shared FUSE mount. Both completion callbacks
were recorded and independently verified ordinary final objects
were published, 130 original chunk objects were accounted for.
The peak sampled physical stage state was **68403200 bytes**
under an 80 MiB observation guard with a separate **64 MiB
staged-payload cap**. Cumulative transfer was **2229469148**
out of 6 billion permitted bytes.
The independently observed quota growth **515899380 bytes**
matched the expected value exactly; six cold range reads,
`EROFS`, no OOM, unmount and ephemeral JWT cleanup all PASS.
The test itself exited 0 and its persisted result says
`passed=true`; Docker 137 was later disposable-container
teardown after the completed test, with `OOMKilled=false`.

See `docs/SHARED_STAGING_TWO_STOCK_LIVE.md` for cryptographic
file hashes and full evidence. This is a **232 MiB shared
concurrency acceptance**, not full endurance or permission
to clean up source IDs or bypass the final VPS test.

## 2026-11-24 — fail-closed cleanup preflight after final GET cancel

`runCleanupChecks` now checks the context again after all
read-only workers have returned. This closes a late-cancellation
window where an empty, single, or parallel proof might report
success even though the caller had canceled the operation
after its final GET. Both completion GC and permanent-purge
preflight call this helper. No cloud writer was used to verify
the fix. Unit tests exercise deterministic late cancellation
and preserve the original integrity error precedence.

## 2026-11-24 — original 512 MiB / 172-source plan static audit PASS

A new independent read-only Python auditor compared the exact
canonical plan (pinned SHA-256
`73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb`)
with the retained separate `review.json`, binding all
172 cloud source identities / 360710144 bytes, the protected
final of 536870875 bytes, and the eight 24-target maximum
passes. It requires original dry-run credentials-free review,
zero provider calls, no upload/purge approval, and a
non-applied ledger-change flag. The script verifies the retained
ledger metadata but does not independently read its original bytes. 10 new cases PASS and the entire
Python suite is 132/132 PASS.
**The original real-provider IDs are NOT re-observed by this
offline run; cleanup on the live 512 MiB scope is still open.**
See `docs/GC_512_SOURCE_PLAN_AUDIT.md`.

## 2026-11-24 — 172-source eight-pass GC / HTTP 502 cold-reopen regression

A new hermetic Go race test exercises the accepted 512 MiB
inventory's 172 original sources across eight bounded GC passes
of 24,24,24,24,24,24,24,4. Between passes it cold-opens the
same durable owner and confirms that the active GC fence remains
until all sources are gone. At 96 confirmations a provider
metadata HTTP 502 is injected **before** the next source POST:
the original receipt bytes and delete counter do not change.
A later recovery-free, explicitly resumed pass succeeds.
The final is then verified by complete byte comparison and SHA-256
with no remaining source references or duplicate DELETE attempts.
`go test -race -run TestGCExecution172SourcesEightBoundedOfflinePasses`
PASS, plus the full `TestGCExecution` race suite, vet and
122/122 Python script tests. The pre-existing 512 MiB real
plan is SHA-256
`73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb`
and binds 172 source objects / 360710144 bytes to one
536870875-byte final; it is a dry run and authorizes no
mutation. This is transaction correctness evidence, not
an online 172-source cleanup acceptance or an observation
of provider quota.

## 2026-11-24 — real 384 MiB purge, quota and final-only FUSE passed

The exact `3b33047` CLI used the rotated test copy and completed all
five bounded passes. SberDisk confirmed all 106 permanent deletes and
reported 222298112 more available bytes, the exact original source sum.
The local auditor matched each receipt to the original plan, final IDs,
execution queue seal and fixed 24-target cap. The terminal transaction
receipt SHA-256 is
`9821d36abb7de2f6f441c9c11552955050bb7ff5675fbfed9a7795245b6b709e`.
The independent GET-only repeat kept that receipt byte-identical and
verified both final hashes. A cold, writer-free kernel mount matched all
six 32 KiB ranges and returned `EROFS` for both final paths. The local
auditor verified the final snapshot and its ledger at 12201367023 of
16000000000 bytes over 4891 attempts. The runtime exited without OOM,
the mount was absent, original local evidence remained byte-identical,
and the temporary credential was discarded. This run passed in 2680.66s.

The next real test uses two stock Transmission clients on a new native
Docker volume with a shared 64 MiB staging cap and a 6 GB transfer
ceiling. Its sealed network-disabled trial passed in 322.02s.

## 2026-11-24 — 384 MiB soft-delete complete and both finals reverified

All 106 original 2 MiB source IDs were confirmed after five passes of
24, 24, 24, 24 and 10. The new continuation and final-only provider
review passed in 2166.36s. The independent review proved all 106 exact
IDs in Trash and checked both final hashes over 402653200 bytes in total.
The original upload receipts and donor snapshot were byte-identical.
The runtime exited without OOM and discarded its temporary credential.

The next plan binds those exact 222298112 source bytes to SHA-256
`f5dea191791111ff10575b674cc06b196fccb81d22ee5cb77be01c799b11a09e`.
The 12 GB ledger retained 9382598015 reserved bytes over 3913 attempts.
A network-disabled copy raised the ceiling to 16 GB and preserved both
counters and all non-ledger bytes. The original ledger stayed intact.
The permanent-delete and quota test is a separate run.

## 2026-11-24 — 384 MiB cleanup confirms 96 original IDs

The fourth live soft-delete pass confirmed another 24 original sources.
The saved transaction is paused with 96 confirmed attempts. Its plan and
execution queue seals match the third pass and all 72 prior confirmations
remain intact. The fourth receipt SHA-256 is
`7ea01f97181a2e8d2b3aa4b72c6d9a8a0b6d209ef17eb803e927fc3a7eb27f9f`.
The final pass has started and may attempt the last ten IDs. At that
checkpoint the ledger had reserved 8329827626/12000000000 bytes over
3614 attempts. The final-only and Trash review follows all five passes.

## 2026-11-24 — resumed 384 MiB GC confirms the third pass

Using a new native Docker copy of the reviewed volume, the continuation
confirmed 24 untouched IDs in pass three. The durable transaction is
paused with 72 confirmed IDs. Its original plan and execution queue
seals match and all 48 earlier confirmations are unchanged. The pass
receipt SHA-256 is
`38db96435a90b670a03d4ea5f727f79d87339d0eea9353ac13c2a5a78a623b98`.
Pass four is running, with up to 24 more source deletes. At the
post-launch check the copy had reserved 7612858560/12000000000 bytes
over 3375 attempts. Permanent purge is outside this run.

The sealed Linux `fb11689` race, vet and build passed in 1047.25s.
ChunkFUSE recorded 434 named passes and 83 gated skips.

## 2026-11-24 — interrupted 384 MiB cleanup reverified on real SberDisk

The pinned `fb11689` CLI read both protected finals and all 58
unattempted originals in full. The batched provider check confirmed
all 48 prior exact IDs in Trash. The run used verified TLS and issued
zero cloud POSTs. It preserved every non-ledger file and the original
volume byte-for-byte. The copy added 524288016 reserved bytes and
advanced to 6845300859/12000000000 bytes over 3062 operations.
The run passed in 420.51s, with clean runtime exit, no OOM and
temporary credential disposal. Cleanup is still blocked on the
original volume. Its separate continuation inherits this ledger and
can attempt only the 58 untouched IDs in 24/24/10 batches.
[Evidence](GC_INTERRUPTED_GET_ONLY_REVIEW.md#2026-11-24--real-provider-proof).

## 2026-11-23 — batched read-only exact-ID Trash inspection (offline)

The new interrupted-GC reviewer now uses a strict 64-source batch
to check all original SDK pre-delete ownership receipts and then
verify exact original IDs, sizes and basenames in one complete
consistently paginated provider Trash listing. Original active
parent listings are checked before and after the Trash scan,
rejecting an object restored during observation. Real-sized
offline fixtures (48 sources / two parents / two Trash pages)
require 6 read-only directory GETs. A provider 502, changed
pagination, missing ownership or exact-ID mismatch fails closed.
The older single-ID route is used only for providers that do
not implement batch support; **no supported failing batch is
silently downgraded**.

Full SDK/ChunkFS `go test -race` packages, both package
`go vet` checks, Go GC execution/plan/review race tests and
117 Python script tests all PASS.

No real-provider GC state or release acceptance is inferred
from these SDK/API regressions. 48/106 real confirmations remain
sealed, 58 live sources and two finals require fresh cloud proof.

## 2026-11-23 — independent interrupted GC provider review CLI (offline PASS)

`review-interrupted-completion-gc` is a new, separate GET-only
verification action that uses the original approved plan, durable
source ownership and the active GC fence. It reads the full SHA of all
finals and remaining sources, checks every confirmed exact original
source ID in provider Trash and preserves all original transaction/
manifest/fence bytes. It categorically rejects uncertain POST
intents and never issues deletion or purge requests.

An actual offline CLI invocation and forbidden-write-flag tests
passed with the Go race detector. All 11 new Go focused tests,
`TestGCExecution`, `TestCompletionGCPlan` and vet PASS.
Full executable instructions and required safety budget are in
`docs/GC_INTERRUPTED_GET_ONLY_REVIEW.md`.

**This does not finish the 384 MiB real-provider GC.** No temporary
authorized SberDisk credential was supplied to the actor in this
session; no live review was attempted. The original evidence retains
48 confirmations, 58 unconfirmed originals, the GC fence and
`Phase=blocked`. There is no observed current Trash/quota proof.

## 2026-11-23 — interrupted 384 MiB GC: complete local SDK/manifest cross-check PASS

The previously stopped 106-source, two-file provider cleanup has
48 recorded soft-deletions and an active GC fence. A stronger,
non-networked auditor checks all 108 original exact SDK uploads,
including two owner-bound final receipts, and all 48 exact
pre-delete ownership records. It also proves the two retained
version-4 manifests agree with the durable GC receipt chain:
first final fully pruned, second final still pruning with
58 unchanged source key/SHA references. There are zero SDK
pending uploads, no unexpected deletion receipts and no final
metadata drift. Seventeen new corrupt-evidence regressions bring
the complete Python unit suite to **117 PASS**.

This is **not** an independent remote Trash observation,
provider quota recovery or live 106-object completion. The
real transaction remains blocked; no POST may be replayed
from this audit.

## 2026-11-23 — HTTP 502 metadata GC-resume regression PASS

A new Linux race test injects an HTTP 502 during the GET-only
metadata preflight of a bounded GC continuation. Before the fault,
two passes had confirmed ten sources. The failed continuation
preserved identical durable receipts and a held GC fence, issued
no new source delete, and retained the protected finals. Once the
mock outage was removed, the last two sources completed without
replaying any earlier deletion. This is offline test evidence only,
not authorization to resume the blocked real 106-source provider GC.

## 2026-11-23 — real 106-source soft-delete interrupted safely after 48

The separate scoped 384 MiB provider garbage collection confirmed
24+24 of 106 exact original 2 MiB source deletions in two bounded
transactions. A third pass received HTTP 502 from a metadata GET,
and the actor stopped without a new locally recorded source attempt.
The canonical transaction remains `blocked` with all 48 confirmed
receipts and an active GC fence. It cannot be treated as complete.

A new independent offline auditor anchored to SHA-256
`3633b22b2f1421bf3dd58a01fab670bf18761eed9f4fc2715f1fd3a8ca7b2018`
verified the exact two protected finals, both receipts, the 106
source identity set, five 24/24/24/24/10 batch limits and failure log.
Result **PASS / BLOCKED_REVIEW_REQUIRED** (58 unconfirmed, no new
third-pass intent). Twelve hermetic positive/negative tests PASS.
This is a *local receipt integrity* proof, not current provider Trash,
permanent purge or released-quota confirmation. No retry was dispatched
by the auditor. Fresh provider GET-only validation is required before
any mutation can resume.

## 2026-11-23 — 4 MiB-block live GiB stopped during visibility confirmation

The fresh real 1 GiB trial stopped at 67.9% after an uncertain visibility
check following multipart response validation. The first diagnostic
reported `stage=visibility cause=metadata` with no HTTP response status.
The trial retained 244 owned source receipts, both pending markers and
the complete local state. A separate GET observation verified the exact
predecessor and pending 4 MiB generation. Read-only kernel FUSE recovered
that generation on a native Docker copy and checked two ranges and EROFS.
Uninterrupted 1 GiB acceptance remains open.

The independent 384 MiB scope passed a fresh GET-only check of both
finals and all 106 source IDs. Its five-pass soft-delete actor is running
from a clone with the measured read spend carried forward. Permanent
purge will require its own exact Trash and final proof.
[Evidence](ORDINARY_LARGE_FILE_TIER.md#4-mib-block-live-gib-visibility-failure).

## 2026-11-23 — two-final 106-source GC offline parity PASS

The new `TestGCExecution106SourcesTwoFinalsFiveBoundedOfflinePasses`
regression matches the accepted real 384 MiB provider tier's
**two final files and 34+72 original source-object distribution**.
It uses an isolated, non-networked `OfflineStore` and 4 KiB source
blocks rather than mutating the original remote provider objects.
Both finals were independently SHA-verified during five bounded
24+24+24+24+10 cleanup passes, across owner restarts, and after a
cold reopen. Each source was deleted exactly once; the GC fence,
durable receipts and completed idempotence held. Both the original
single-final 106-object test and this two-final case passed under
the Go race detector (new case 7.12s). Python script suite 88 PASS.
**This proves offline behavior only**: the original protected provider
finals and 106 remote sources have not been deleted or purged.

## 2026-11-23 — exact 106-object offline GC scaling and kernel fence PASS

A new Linux race-test exercises the same **106 source objects** as
the real v148 multifile cleanup inventory, in an independent
synthetic **one-final** fixture. Five bounded cleanup passes
confirmed [24,24,24,24,10] objects, with owner state closed and
reopened between passes, a persistent 24-object-per-pass bound,
a held GC fence until complete, no duplicate deletion dispatch,
and completed idempotence. Cold final-only readback matched
its original SHA-256 and retained no source references.
`TestGCExecution106SourcesFiveBoundedOfflinePasses`: PASS
(7.01s) under Linux Race Detector with disabled networking.
Separately, the kernel `/dev/fuse` test
`TestGCExecutionPendingFenceAllowsOnlyROKernelMount`: PASS
(0.27s), proving incomplete cleanup denies RW but permits
RO final access. Both are **offline**; original two real provider
finals and all 106 remote source objects remain untouched.

## 2026-11-23 — current GC plan/execution Linux race regression PASS

`go vet .` and two focused `go test -race -count=1` suites
(`TestGCExecution` and `TestCompletionGCPlan`) PASS in isolated
network-none Docker at 2 CPU / 1,350 MiB RAM. Durations were
12.874s and 4.862s. Coverage includes crash after removal
before receipt, exact owned-ID SDK HTTPS proof, lost-response
GET-only recovery without replay, per-pass bounds across reopen,
stale-plan and missing-consent refusal, multi-final safety and
concurrent verification. Gated live-provider cases were SKIP,
not passed. These tests support the existing GC implementation,
but the real 384 MiB two-file tier's 106-source soft-delete
and permanent purge have **not** been executed. The original
dry-run plan is unchanged and cannot itself authorize mutation.
The real 1 GiB upload remains a separate in-progress workload.

## 2026-11-23 — strict evidence monitor for in-flight real 1 GiB

`scripts/monitor_live_1gib_4mib.py` is the independent read-only
acceptance monitor for the actual
`fresh1gib-4mib-live-20261123-0aba11e510ad4e94` workload.
Unlike the generic progress observer, it binds the exact c2516a2
archive and test binary checksums, 4 MiB blocks, 192 MiB staging,
24 GB cumulative admission and 2 GiB cgroup ceilings. Even
100% reported by Transmission is **not** an accepted final:
the controller must exit successfully with automatic provider
publication, complete SHA, three cold FUSE read ranges, manifest
v4, verified source inventory, no pending SDK operations, empty
completion queue and valid resource/teardown evidence.
All checks are read-only, without live cloud requests.
Last intermediate progress: 26.9%, 34 owned receipts and no OOM.
This test is **IN_PROGRESS**; production P0-04 remains open.

## 2026-11-23 — sealed, non-actionable GC inventory for 384 MiB multifile

After independent v148 real-provider acceptance, an offline
planner bound all 106 original source IDs to their SDK upload
receipts and confirmed both final IDs remain protected.
The resulting **five** dry-run groups contain 24+24+24+24+10
exact 2 MiB source IDs, totaling 222,298,112 bytes, under
a 24-item per-pass cap. The planner cannot mutate cloud state
or authorize purge; the existing two finals and all 106
sources are unchanged. The plan is stored under the original
v148 test evidence with SHA-256
`5df095d36c0200a543f585407257c6377939e2320dac26ac6611fb8ef42decc0`.
Future GC execution must revalidate each live provider ID,
size and SHA, preserve final objects and record bounded
transactional cleanup/purge receipts and exact quota delta.
Full Python script suite 83 PASS.

## 2026-11-23 — guarded new 1 GiB real provider trial started

Following the accepted 384 MiB real multifile run and offline 1 GiB
4 MiB-block run, a new pinned c2516a2 stock Transmission/FUSE
actor was started with exact expected 1,073,741,787 final bytes.
This actor differs from the offline fixture **only** in reducing
per-file staging 256 → 192 MiB and aggregate staging to 196 MiB
for better 2 GiB cgroup headroom. It uses a fresh v147 sandbox
`/_go_sberdisk_rwtest_v147large_0aba11e510ad4e94`, new
one-use Docker volume and bounded 24 GB admission budget.
The previous uncertain 1 GiB cloud operation is not repeated.
Initial read-only status: 8.5% Transmission, 0 receipts,
0 pending SDK markers, no OOM; **no completed real 1 GiB proof**.
The original source and current binary are immutable during
the experiment. Once finished, accept only from full final SHA,
source checks and cold FUSE/clean-teardown evidence.

## 2026-11-23 — real 384 MiB two-file provider PASS; offline 1 GiB with 4 MiB blocks PASS

The uninterrupted stock Transmission → kernel FUSE → real SberDisk
**two-file** trial passed after **3872.5s** including setup/teardown.
Exact final objects were **167,772,123** and **234,881,077** bytes,
a total of **402,653,200** bytes. Both were automatically published
and independently full-SHA-checked by the sealed stock test.
All **106** owned 2 MiB source objects passed the same reviewer,
and six subsequent cold read-only FUSE ranges and EROFS passed.
The retained controller `result.json` reports `passed=true`,
`exit=0`, no OOM, no pending SDK markers, helper teardown, unmount,
discarded credentials and preserved snapshot. Peak memory:
**362,409,984 bytes** under the 2 GiB cap. The exact provider
used-quota increase was **624,951,312 bytes**, equaling
402,653,200 final bytes plus 222,298,112 source bytes.
The total transfer budget remained at **2,541,944,880 / 12 GB**
over 970 operations. Original 106 blocks were *not* deleted by
this test; their GC review is strictly dry-run.

A separate normal-TLS rclone reader verified the ordinary output tree,
both provider IDs and sizes, and three 32 KiB ranges per file. All
196608 bytes matched the independent virtual seeds and SHA-256 digests.
The reader completed in 117.89s, kept the original evidence and ledger
byte-identical, and exited with no OOM and discarded credentials.

Separately, stock Transmission with **4 MiB** source blocks
completed a **1,073,741,787-byte** *offline* Linux FUSE run.
The independent full SHA, 587 recorded source blocks, three
cold read-only ranges and automatic final all passed in
**2730.60s**. Docker exited 0 with `OOMKilled=false`.
The fixture records peak memory **2,147,729,408 bytes**,
**245,760 bytes above the nominal 2 GiB cgroup ceiling**;
it must NOT be described as having comfortable memory headroom.
Offline success does not close the uninterrupted *real provider*
1 GiB release gate.

Read-only acceptance tool:
`scripts/audit_completed_large_tiers.py` matches each real
final and source ID/SHA/size to the original scope and
domain-separated SDK upload receipt, while separately respecting
the GC plan's distinct path digest. It refuses a foreign scope,
cloud deletion permissions, changed ID/SHA, missing receipts,
modified final metadata, invalid quota or absent cold evidence.
**76 Python script tests PASS**, including five new audit tests.
Evidence:
`dist/fresh384-multifile-live-20261123-1d1a018923e34d00`
and `dist/ordinary-1gib-4mib-offline`.

## 2026-11-23 — owner verified both multifile finals, cold audit pending

During the v148 384 MiB real-provider trial the original owner logged
`CHUNKFS_COMPLETION_VERIFIED_FINALS files=2`. It removed the one
completion job, with 108 owned-upload receipts and zero SDK pending
markers. The stock harness remained running, so no independent final
SHA/cold-FUSE full acceptance is claimed. The read-only monitor was
corrected to recognize the drained queue as a valid **intermediate**
state, never a final PASS. Regression and entire Python script suite
71 PASS. Real provider quota remains bounded and original actor stays
unchanged.

## 2026-11-23 — fail-closed monitoring for running 384 MiB multifile stock

The pinned v148 two-file real SberDisk actor remains a separate
pending acceptance gate. The new observation-only monitor is invoked
as `python scripts/monitor_live_multifile_stock.py --action
dist/fresh384-multifile-live-20261123-1d1a018923e34d00/action.json`.
It checks original scope, binary commit, immutable two-file sizes
(402653200 logical bytes), the original 12 GB cumulative provider
budget, 2 GiB cgroup, durable receipts, SDK pending, completion queue
and callback. On an exited actor it verifies exact accepted final
metadata, six cold ranges, zero quarantine, receipt consistency,
unmount and credential disposal; a live callback is NOT a final pass.
Offline monitor regression suite 17 PASS, full Python script suite
70 PASS. No cloud mutation is authorized by this monitoring.

## 2026-11-23 — latest uninterrupted 1 GiB attempt and multifile trial

The fresh verified-TLS `98020da` 1 GiB stock/FUSE run stopped at 44.6%
on an uncertain provider write. The controller preserved 214 confirmed
source receipts, both pending markers and the original ledger. A separate
GET-only review verified that the exact pending 2 MiB object is present
with the original digest. Uninterrupted 1 GiB publication remains open.
A new independent 384 MiB two-file stock/FUSE provider trial is running.
[Evidence](ORDINARY_LARGE_FILE_TIER.md#latest-1-gib-uncertain-write-with-confirmed-readback).

## 2026-11-23 — continuous 512 MiB provider acceptance

The sealed `98020da` build passed uninterrupted stock Transmission,
kernel FUSE and real SberDisk for 536870875 bytes in 4192.95s. The
automatic final and all 172 source IDs passed independent digest checks,
followed by three cold read-only FUSE reads, EROFS and clean shutdown.
The project remains pre-v1. The uninterrupted 1 GiB tier, concurrent
live endurance and deployment gates remain open.
[Detailed result](ORDINARY_LARGE_FILE_TIER.md#2026-11-23--uninterrupted-512-mib-transmission-on-real-sberdisk).

A separate cold FUSE run against that final served read requests of 512
bytes from one verified 32 KiB window. The 32 KiB read took 34.03s in
the observed run, compared with 107.80s in the earlier fallback run.
The local state, range SHA-256, EROFS and teardown checks passed.
[Read proof](ORDINARY_LARGE_FILE_TIER.md#shared-32-kib-windows-for-small-reads-of-an-ordinary-final).

Normal read-only rclone also verified the provider ID and size of this
final using the dynamic SberDisk plugin from `9ba0faa`. It read 32 KiB
at the beginning, middle and end of the file in 52.58s, including
metadata and teardown. Exact HTTP 206 intervals and all three
SHA-256 checks passed. [rclone proof](ORDINARY_LARGE_FILE_TIER.md#exact-rclone-ranges-on-the-512-mib-final).

## 2026-11-22 — 256 MiB real permanent source purge accepted using split proofs

Real provider permanent purge for the accepted 256 MiB-minus-37-byte
Transmission final is **complete**: 69 exact owned source IDs removed
in 24+24+21 bounded passes, with 144,703,488 bytes of SberDisk quota
returned. Read-only recovery confirmed the terminal receipt.

The original controller still reports `passed=false` due to a cold
FUSE read timeout caused by GNU `dd`'s 512-byte default requests,
which amplify signed GETs under direct I/O. Independent direct SDK
ranges passed, and a second read-only FUSE mount with 32 KiB dd
block size subsequently passed three SHA-checked ranges, `EROFS`,
unmount, no OOM and manifest preservation. The new strict audit
combines the independently retained proofs without editing the
original failed report: `combined_acceptance_passed=true`.
This accepts **the 256 MiB source cleanup**; it does not close the
small-read performance issue, uninterrupted 512 MiB/1 GiB provider
tiers, or other pre-v1.0 release gates.

## 2026-11-22 — 256 MiB real GC soft-delete and trash review accepted

A previously accepted 256 MiB-minus-37-byte stock Transmission final
now has all 69 exact source blocks soft-deleted in three bounded
passes (24, 24, 21). The verified final is retained. Independent
provider trash inspection confirms all 69 sources and an immutable
dry-run purge plan for 144,703,488 bytes. The old volume remains
untouched; the transaction and controller both completed without OOM.
A local read-only GC receipt auditor and 44 Python tests passed.
At that earlier checkpoint, permanent purge and quota/cold-FUSE
recovery remained open. They are now accepted through the independent
composite proof documented at the top of this report.

## 2026-11-22 — continuous 256 MiB provider acceptance

The sealed `b551737` build passed a fresh uninterrupted 256 MiB stock
Transmission run through kernel FUSE and real SberDisk in 1746.09s.
Automatic publication, independent full final SHA-256 and 69 source
proofs, cold read-only FUSE and clean teardown all passed. The prior
failed scopes remain retained. Continuous 512 MiB was accepted later.
[Detailed 256 MiB evidence](ORDINARY_LARGE_FILE_TIER.md#2026-11-22--uninterrupted-256-mib-stock-transmission-on-real-sberdisk).

## 2026-11-22 — real source purge in two limited passes

After the verified soft-delete exercise, two owned 64 KiB trash objects
were purged in separate passes. The persisted first pass paused after one
confirmed attempt and the second pass completed with 131072 bytes of
available quota returned. GET-only recovery preserved the terminal
transaction. The two active sources were retained, and a cold FUSE read
matched all three final digests and enforced EROFS. The test passed in
183.30s, including a clean unmount and runtime exit. Large-source cleanup
and target-host endurance are open.
[Detailed result](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md#real-permanent-purge-across-limited-passes).

## 2026-11-22 — rclone backend compatibility and Go plugin ABI after SDK fix

After `ba2ca21` changed upload session connection reuse, an isolated
`go1.26.10 linux/amd64` environment passed
`go test -race -count=1 ./backend ./backendrw ./mockrw` and
`go vet ./backend ./backendrw ./mockrw` in
`integrations/rclone`, with `GOPROXY=off` and no provider access.
A new rclone host and loadable read-only SberDisk `.so` were then
built with the **same Go 1.26.10 toolchain**. With
`RCLONE_PLUGIN_PATH` pointing to the built plugin, `rclone config
providers` completed with exit 0 and reported `"Name": "sberdisk"`.
With an empty plugin directory, the same host did **not** report
`sberdisk`. Strict plugin isolation/ABI check PASS.

rclone emits a non-fatal diagnostic
`no overview data found for "sberdisk"` while still producing
the provider listing and returning exit 0. The first local smoke
script failed due to incorrectly escaped `grep` arguments; a
second strict script checked positive and negative provider listing
and exited 0. These results do not replace live provider reads
or verify the complete Torrent Storage release. Evidence retained
privately under `dist/rclone-sdk-ba2ca21-plugin-abi/` and
`dist/rclone-sdk-ba2ca21-race-20261122.txt`.

## 2026-11-22 — first 1 GiB live failure diagnosis and second run status

The new uninterrupted-from-empty real-provider 1 GiB stock run built
from `fb68e46` failed at 27.0% when a reused upload HTTP connection
lost the non-idempotent session POST response headers. The original
source-block journal and one uncertain pending marker were retained.
Read-only review found no currently visible file at that pending
path, but does **not** prove the server-side reservation is cleared.
No retry, cleanup, or cloud mutation was authorized by the review.

The SDK mitigation committed as `ba2ca21` evicts idle upload
connections before each new session POST. A fresh 1 GiB run using
that build stopped at 50.8% on EOF during a session TLS handshake.
It preserved 269 confirmed source receipts, one pending SDK marker,
the staging data and the ledger. The mount was absent and the runtime
exited without OOM. The direct upload dialer now redials once on this
handshake failure within its existing deadline, before any HTTP request
is sent. Verified TLS and the no-replay quarantine remain in force.
SDK and ChunkFS race tests and vet passed. A healthy uninterrupted
real 1 GiB run remains open.
[Incident details](ORDINARY_LARGE_FILE_TIER.md#2026-11-22--fresh-1-gib-live-interruption-and-non-replayed-upload-session-mitigation).

An isolated 4 KiB live canary verified the TLS redial. The subsequent
fresh 1 GiB stock run stopped at 29.1% on a connection deadline with its
pending receipts retained. The sealed build passed root, rclone and
ChunkFUSE race and vet, with 411 FUSE passes and 80 gated skips.

## 2026-11-22 — experimental 3 GiB offline stock FUSE pass

A sealed, network-isolated 3 GiB-minus-37-byte stock Transmission
prototype completed with test status PASS, automatic finalization,
whole-final SHA and independent source review, and cold kernel FUSE
reads. Its final manifest was verified with no staging or pending
operation. The 2253 retained source objects remained untouched.
The recorded Docker cgroup peak reached approximately the 2 GiB limit
without an OOM kill, and the test used explicit experimental overrides
(3 GiB publication ceiling, 6144 staging records, 768 MiB staging).
Consequently this is a **large offline prototype acceptance**, not
approval of the unmodified production implementation or real SberDisk
3 GiB writes.
[Detailed offline result](ORDINARY_LARGE_FILE_TIER.md#2026-11-22--3-gib-stock-transmission--chunkfuse-offline-full-acceptance).

A separate experimental direct SberDisk upload published 3221225435
bytes. After a shorter verifier stopped, an independent full signed-range
GET matched the original owner receipt and SHA-256 over 384 intervals in
1868.95s. One interrupted interval was retried and charged. The full
stock Transmission to FUSE to SberDisk path at this size remains open.
[Direct stream evidence](ORDINARY_LARGE_FILE_TIER.md#experimental-3-gib-provider-stream-and-exact-signed-ranges).

## 2026-11-22 — recovered 1 GiB final independently verified (not uninterrupted acceptance)

The retained 1 GiB Transmission source was published by a separately
reviewed continuation; its final is verified, queue complete and the
862 original source receipts are unchanged, with one final receipt added.
The historical publication controller still reports FAIL on a mountpoint
observation, while separate unmount evidence and the local posthoc audit
passed. A new nil-writer real-provider process read all 1,073,741,787 bytes
with exact signed ranges, pinned identity and full matching SHA-256.
A separate cold read-only kernel mount passed three 32 KiB ranges, EROFS,
owner exit and unmount. No cleanup of those large sources occurred.

This is accepted **recovered-final full GET plus cold FUSE** evidence, not
a fresh uninterrupted 1 GiB torrent from an empty scope. P0-04 and all
production release gates remain open.
[Detailed evidence](ORDINARY_LARGE_FILE_TIER.md#2026-11-22--independently-verified-recovered-1-gib-ordinary-final-on-real-sberdisk).

## 2026-11-21 — pre-v1 release status

The main rclone backend serves read-only traffic. The Transmission write
path uses the experimental ChunkFUSE owner. Bounded single-file and
multi-file cases have passed on real SberDisk. At the 112 MiB tier, stock
Transmission and the mounted owner published the ordinary file. A
separate reviewed cleanup purged all ten owned sources, returned
20971520 bytes of quota, and preserved the independently verified final
and cold read-only access. [Publication and cleanup evidence](ORDINARY_LARGE_FILE_TIER.md#112-mib-final-after-exact-source-purge).

Real 256 MiB final verification and cold reads have passed after
recovery. A subsequent continuous run stopped at 99.1% on an upload
TLS handshake timeout. The preserved scope passed a GET-only audit.
The longer handshake window passed a real 4 KiB canary with an
11-second delay. The next stock test reported 100%, then stopped on
another TLS timeout before the job could be enqueued. Its preserved
scope also passed a GET-only audit. SberDisk passed an exact 8 MiB
signed GET.
One direct pre-HTTP TLS redial passed both a controlled first-handshake
timeout on real SberDisk and the HTTP/2 no-replay regression.
The next continuous stock run reached seeding and enqueued its job.
Verification blocked after three attempts before the final intent.
The saved staged bytes and receipts matched the fixture. A real
GET-only copy verified all 1024 pieces and their full file SHA-256.
The reviewed continuation published and verified that 256 MiB final
with exact signed intervals and completed its queue.
An independent review matched the full final and all 77 source objects,
and a separate cold kernel mount passed three ranges and EROFS.
Continuous 256 and 512 MiB acceptance on SberDisk remains open.
The fresh 512 MiB test reached 67.1% and stopped after a session response
header EOF. Its independent read-only audit verified the acknowledged
staging and a committed source and observed the pending name and final
route absent. The original request remains unresolved.
A separately reviewed replacement generation committed one source block
under a fresh key. An independent GET confirmed its exact ID and SHA-256.
The recovered stock profile reported 100% with gaps in the source.
ChunkFUSE's piece verification refused publication before a final intent.
A fresh Transmission profile with full local verification repaired the
same torrent on a separate copy. ChunkFUSE published the first 512 MiB
final and verified its SHA-256 on SberDisk. The independent review
matched the provider ID, receipt and full SHA-256. A separate cold
kernel mount verified three ranges and EROFS.
[512 MiB evidence](ORDINARY_LARGE_FILE_TIER.md#full-transmission-recheck-publishes-the-retained-512-mib-final).

Stock Transmission and kernel FUSE passed offline at both sizes,
at 1 GiB for one file and at 384 MiB for two files in one torrent.
The multi-file case verified both original paths and whole-file
SHA-256 digests, 113 retained sources and cold reads with EROFS.
[Disk-backed profiles](ORDINARY_LARGE_FILE_TIER.md#disk-backed-384-mib-multifile-stock-profile).
The first live 1 GiB test stopped on a DNS failure while verifying
the first uploaded source block. A real GET-only review matched the
original receipt and block SHA-256. A separately owned read-only mount
reconciled that block, and a fresh mount verified its end-of-file bytes
and EROFS. A bounded retry for a transient DNS error passed a controlled
real signed-GET canary. The second live 1 GiB run reached its stock
callback and verified the source, then stopped on a signed GET timeout
before publication. The completed input and all source receipts remain.
Continuous 1 GiB acceptance remains open.
[1 GiB evidence](ORDINARY_LARGE_FILE_TIER.md#sealed-live-1-gib-source-and-signed-get-timeout).

An isolated 3 GiB disk-backed prototype passed whole-final and source
SHA-256, cold FUSE reads and EROFS. The existing dry-run review ceiling
refused its 5225 source references. An experimental read-only build
reviewed all sources at the larger cap. Multi-GiB provider acceptance
and production cleanup at that scale remain open.
[3 GiB evidence](ORDINARY_LARGE_FILE_TIER.md#first-3-gib-disk-backed-stock-prototype).

Production v1 still requires sustained multi-torrent traffic, wider
interruption recovery coverage, authorization renewal and a
reproducible release on the target host. [Release gates](../TODO.md#независимые-release-gates).

## 2026-11-19 — large-file and recovery checkpoints

2026-11-19. The real 256 MiB stock attempt reached verified input and
blocked before the final intent. A separate continuation published the
sealed 268435419-byte entry. Independent GET verified the complete final
and all 344 retained sources, and a fresh read-only kernel mount passed
cold range reads and EROFS. The mutually independent verification and
publication passes now pass the full offline race suite and 256 MiB
stock case. An uninterrupted 256 MiB real run, larger file tiers and
endurance remain open. [Evidence](ORDINARY_LARGE_FILE_TIER.md#independent-live-review-after-retained-publication).

2026-11-19. The first large ordinary tier passed with a 117440549-byte stock
Transmission file on the real provider. Independent full SHA and 92 source
IDs were verified, with matching cold RO ranges. Peak memory was about 148
MiB and sampled state was about 16 MiB. Larger files, multi-file and sustained
load at this scale remain open. [Detailed evidence](ORDINARY_LARGE_FILE_TIER.md).

2026-11-19. The ordinary layout passed bounded real Transmission publication,
normal RO rclone read and a separately approved mounted GC/purge on the same
scope. Four exact source IDs were purged and provider quota increased by
262144 bytes. All three original finals passed independent ID/SHA and cold
final-only RO readback. A fresh nil-writer repeat of the four completed
recovery actions preserved all non-budget evidence. Large file tiers,
endurance, auth bootstrap and the full v1 release gates are still open.
Six actual ordinary-layout SIGKILL cuts passed. Five jobs recovered and one
stayed blocked before upload. Real HTTP mid-transfer recovery remains open.
[Current test scope and results](ORDINARY_PUBLICATION_RECOVERY.md).

2026-11-18 subsequent [approved real scoped stock progress](TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md)
PASS109.03s: actual stock/FUSE/fsync/read/callback after tx admission and before
source POST, then exact4 confirmed old source deletions/new automatic final,
fresh nil-writer original final-ID/SHA/new-final/owned-Trash/cold RO. All4 final
files and new referenced source remain. Fresh completed worker PASS19.12s,
durable proof unchanged/host14 queue files match. Ledger3,805,991/5,000,000;
runtimes stopped/OOM=false/JWT discarded. Soft-delete consent consumed; NO
purge consent here. Dynamic policy/global quarantine/automatic purge/quota/
large/failure matrix and both full release gates remain open.

2026-11-17 subsequent [opt-in scoped GC](TORRENT_COMPLETION_SCOPED_GC.md):
tx/policy v2, monotonic GCProtocol2, durable selected ownership/seals, disjoint
writes/producers after admission and GET recovery with newer unrelated state.
Full baseline race/vet 312.099s / 227 named pass / 34 skips; final scoped-only
physical guards race/kernel/SIGKILL 45.847s + vet/build. Fresh real stock/SDK/
FUSE/finals/cold/GET-plan preparation PASS 124.14s, sources retained, no deletion
approval/execution; ledger1,784,660/5,000,000, runtime terminal/stopped/JWT discarded.
This is not live scoped concurrency/failure acceptance. Default/global SDK
quarantine, dynamic policy/purge automation and both full release gates stay open.

2026-11-17 subsequent [optimistic cleanup preflight](TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md)
releases initial GET admission only; stale snapshots defer before intent with
bounded per-job backoff. Full chunkfuse race/vet PASS 274.210s, 209 named pass/
34 skips, kernel write/fsync/read and producer progress covered offline. Real
nil-writer retained-final GET review PASS 17.54s with three original final-ID/
SHA and unchanged evidence; initial 5s helper-barrier FAIL retained/corrected.
Ledger now 4,766,987/5,000,000, runtimes stopped/OOM=false/JWT discarded.
Admitted GC still holds global admission; full fairness/lifecycle/production
gates remain open. No additional delete, purge or API mutation contract.

2026-11-17 subsequent [explicit recovered startup](TORRENT_COMPLETION_RECOVERED_STARTUP.md)
passed full chunkfuse race/vet 288.511s / 201 named pass / 31 skips. Same approved
root completed startup multifile + mounted single consumer in 83.44s: exact four
sources soft-deleted, pending/fences=0. Independent nil-writer final-ID/SHA/
owned-Trash/cold kernel RO PASS 23.34s; completed consumer repeat PASS 16.67s,
proof bytes unchanged. Original ledger 4,582,966/5,000,000, all runtimes stopped/
OOM=false/JWT discarded. No purge authorization for this root. Earlier failed
execute cause remains unknown; finer admission/dynamic/fairness/purge and both
full release gates remain open. This is bounded recovery continuation proof.

2026-11-17 subsequent [owner worker live failure/crash proof](TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md):
the new exact four-ID scope was approved, but live attempts failed before any
delete attempt. Zero-attempt tx is now GET-only recovered/fenced, all sources
retained; independent source ID/SHA audit passed. Ledger2,814,550/5,000,000,
all runtimes stopped/OOM=false/JWT discarded. Offline actual worker SIGKILL,
separate GET recovery/untouched resume and safe diagnostics pass full chunkfuse
race/vet 259.953s, 187 named pass/30 skips. No real mounted-worker acceptance or
root-cause claim; original approval persists and must not be requested again.

2026-11-17 subsequent [owner-side exact-ID GC consumer](TORRENT_COMPLETION_OWNER_CLEANUP.md)
is implemented/offline-tested with exact private policy, fresh review, durable
admission and unknown-outcome mutation freeze/no replay. Full chunkfuse
race/vet 256.001s, 183 named passes/26 skips; kernel open-FD/EROFS/cold proof 4.01s.
New real write-only stock fixture PASS 134.88s, no deletion, four sources/three
finals retained, ledger 1,784,660/5,000,000. Actual worker destructive scope
still needs separate consent; global-lock latency, dynamic policy, purge
automation and full release gates remain open.

2026-11-17 subsequent [cleanup review outbox](TORRENT_COMPLETION_CLEANUP_EVENTS.md)
now durably connects completion/history to future cleanup review, with bounded
immutable events, startup replay and local-only reconcile/status. Full
chunkfuse race/vet 295.663s, additional metadata-only owned-SIGKILL/limits/legacy
CLI race 7.674s passed. Real actual-CLI duplicate + provider metadata GET audit
PASS 10.76s, no payload/mutation, ledger unchanged 4,902,294/5,000,000. Automatic
cleanup consumer/admission and both full release gates remain open.

2026-11-17 subsequent [approved real selective purge](TORRENT_COMPLETION_REAL_PURGE.md)
completed four owned IDs/262,144 bytes in 68.25s, with measured quota recovery
of the same size, completion receipts/pending=0. Independent writer-free
original-final-ID/SHA/cold kernel RO/EROFS PASS 25.21s; completed production
GET-only repeat PASS 33.06s with byte-identical tx. Ledger 4,902,294/5,000,000
without reset, all 3 runtimes stopped/OOM=false/JWT discarded. Five actual
owned SIGKILL cuts passed OFFLINE on verified loopback SDK HTTPS (24.48s),
not real provider. Automatic cleanup/layout, real purge crash, large/soak
and both full release gates remain open. Historical negative claims below
record the earlier checkpoints.

2026-11-17 subsequent [whole-list purge actions](TORRENT_COMPLETION_PURGE_ACTIONS.md)
are implemented/offline-tested with private exact-plan SHA, fresh final and
persisted dependency review, durable queue/SDK intents, GET-only recovery and
untouched-only resume. Full root/chunkfuse/rclone race/vet passed; chunkfuse
237.263s, 154 named passes/23 skips. Actual production planner exited 0 in
34.09s: four owned trash IDs/262,144 bytes and three verified finals/184,021
bytes, ledger 3,982,189/5,000,000. No real permanent POST/quota acceptance;
separate irreversible consent, purge process-crash/kernel proof and automatic
cleanup remain open. Earlier planning-only statements below are historical.

2026-11-17 subsequent [owned purge SDK recovery](TORRENT_OWNED_PURGE_SDK_RECOVERY.md)
is implemented/offline-tested with exclusive attempted/completed records,
writer-free GET reconciliation and no replay across stale preflight. Root,
full chunkfuse race (190.076s, 144 pass/23 skips), native rclone race and vet
passed. Four real owned trash IDs were observed using 8 GETs on readonly
evidence; interrupted live command exit was not delivered. No real permanent
POST or quota reclamation; whole-list purge CLI and scoped consent remain.

2026-11-17 subsequent [user-approved real GC](TORRENT_COMPLETION_REAL_REVIEWED_GC.md):
four exact sources soft-deleted; two complete transactions, refreshed second
plan preserved approved identities. Writer-free owned-trash/final-ID/SHA and
kernel final-only cold/EROFS PASS 31.09s; both completed recovery CLIs 56.89s.
Ledger 3,798,168/5,000,000 without reset. No quota reclaimed/permanent purge.
First read-only cold helper hung in bootstrap and was retained/terminated
with own-mount cleanup; early test logging is not a production startup fix.
Automatic GC/layout, purge/quota, failure matrix and full v1 remain open.

2026-11-17 subsequent normal-path [GC preparation](TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md)
PASS 131.69s on a fresh real scope: stock single/multifile, three ordinary
finals/cold reads, four retained sources and actual CLI private plans under
the unchanged 5-MB policy. Full chunkfuse race/vet 171.312s, 144 pass/22 skips.
Separate exact-source soft-delete consent, selective purge/quota and full
automatic/production acceptance remain open. Earlier failures stay retained.

2026-11-17 subsequent source-reader fix: [external stream pins](TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md)
prevent source GC and defer owner-lock release until stream Close. Red/green
and full root/chunkfuse race/vet passed (chunkfuse 153.174s, 143 pass/20 skips).
Actual writer-free retained-source snapshot/owner-close/lock/SHA canary PASS
11.94s with original volume readonly and unchanged. Automatic cleanup and
real destructive/production acceptance remain open.

2026-11-17 subsequent checkpoint: [reviewed unmounted GC execution](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md)
is implemented and offline-tested, including expected-ID SDK deletion,
durable transaction/fence, GET-only recovery, untouched-only resume and
actual owned-child SIGKILL. Root/chunkfuse/rclone race/vet passed; final
focused executor suite 7.488s. Separate real destructive acceptance,
automatic reader pins/worker, purge/quota and both full release gates remain
open. The earlier paragraph below records the planning-only checkpoint.

2026-11-17: [completed-torrent GC planning](TORRENT_COMPLETION_GC_PLAN_ACCEPTANCE.md)
now has a production observation-only CLI, uncached ID/size/SHA proof,
all live/tombstoned reference checks and bounded early metadata admission.
Actual CLI GET-only canary PASS 57.31s; current bounded CLI PASS 51.05s on
the same independent audit copy without ledger reset. Source evidence and
both previous/fresh private plans are retained. Final chunkfuse race/vet
155.900s, 131 passed/16 gated skips; full root race/vet passed. No deletion
executor, automatic GC, selective purge or quota reclamation is accepted.

Current source audit: [v1.0 backlog](../TODO.md), 2026-11-16. Automatic
registered-metainfo completion passed real stock Transmission single/multi,
independent ordinary-final bytes and cold remount in 65.38s. Sources remain;
general HTTP/session failure recovery, GC/purge, >100-MB/endurance gates remain unaccepted.
Six controlled [queue/FUSE SIGKILL cuts](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md)
passed on the real provider: five completed, one safely blocked, no uncertain
POST replay. This does not prove multipart/session-creation crash recovery.
The new [unknown-response shutdown tests](TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md)
passed kernel/mock and exposed/fixed source GC admission across SDK quarantine.
Two live preparations failed before that boundary. A third proved the held
response/normal shutdown, then exited on cold-source HTTP 502. A separate
same-fixture GET-only FUSE/queue recovery passed (21.79s) with no SDK writer:
all source bytes/EROFS, complete queue, unchanged SDK quarantine and five
retained source refs. The full writer harness was not rerun. Quarantined
verification errors emit only fixed safe categories. Complete chunkfuse
race/vet passed after the writer-free recovery extraction (92.907s).
Bounded [full completion history](TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md)
now frees active slots without deleting metainfo/seals. Owned-process local
link/fsync SIGKILL recovery and real archived-seal cold FUSE on an independent
v128 evidence copy passed; 64 local registrations fit, cloud mutations=0.
Final chunkfuse race/vet 99.363s. Queue binding v2 rejects older queue-enabled
owners. Subsequent [namespace format-v2 guard](TORRENT_COMPLETION_BINDING_ACCEPTANCE.md)
now enforces original queue identity/seals and refuses omission/replacement.
Full kernel race/vet PASS 136.787s; real independent-copy RO/RW remount,
missing-ID and old/new actual CLI controls passed (canary 30.61s). Kernel
RO can restore seals without a worker; original evidence remains unchanged.
The new [bounded progress acceptance](TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md)
passed real stock client B download/fsync/independent cloud read while A's
final HTTP response was held, then both automatic finals and cold remount
(446.24s). Source seals remain durable; final publication no longer holds
global mutation admission or blocks the stage scan. Subsequent
[sealed-FD fsync acceptance](TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md)
also releases admission while retaining Volume checks. Strengthened real
pending-fsync/two-client/final/cold PASS 422.75s; full offline race/vet
148.368s, 110 pass/15 gated skips including explicitly enabled client crash
recovery. General fairness/endurance remains open.
Current full chunkfuse race/vet PASS 120.326s; the exact automatic stock CLI
test now runs without a silent missing-CLI skip. Prior history/binding suite
claims are clarified in the report. Explicit offline v116 crash/resume PASS
29.219s package duration. Do not strip guards, reset identity or discard
history to regain capacity; full v1 remains unaccepted.
See [new acceptance](TORRENT_COMPLETION_ACCEPTANCE.md). v125 also proves
healthy native FUSE Update. Superseded negative statements in this dated
history are not current blockers; neither release gate A nor B is complete.

Current checkpoint, 2026-11-16: [v124 experimental native rclone Update](RW_V124_RCLONE_UPDATE.md).
Opt-in plugin copyto replaced an existing file; fresh ordinary RO-backend
readback verified both versions. The original writer harness exited 1 on
mixed stderr/listing data; GET-only follow-up passed without write replay.
General production RW and actual replacement crash recovery
remain unaccepted. The paragraphs/table below retain earlier dated observations.
The preceding v123 SDK test retained both byte-verified 64/128-KiB versions.
Experimental CLI Update is now covered by v124; ordinary production RW,
actual mid-rename crash/recovery remain unaccepted.
Production CLI created two concurrent >33-MiB ordinary finals, independently
verified by full SHA-256 and Range. Shared reservation peak 48 MiB / 64 MiB;
actual container memory peak 239,046,656 bytes. All 68 source blocks retained.
This does not establish multi-GB or ordinary rclone RW acceptance.
Actual provider 401 for a synthetic distant-expiry agent candidate caused
one background SSO renewal and automatic same-mount recovery. No actual
account-wide revocation was performed. The v119 missing-candidate scenario
also passed.
Native Windows background SSO renewal and production Linux periodic mTLS
pull recovered real reading on the same kernel RO mount without manual
renewal/second pull. This used loss of a separate test candidate; fresh
bootstrap, SSO expiry cycles, installed scheduling and actual Internet
NAT/overlay remain open. Ordinary rclone remains RO; SDK/chunkfuse RW is experimental.
The table below is the historical 2026-10-30 audit, not the current API inventory.

This artifact is **pre-v1**, **read-only**, not full production v1.

| Milestone | Implemented | Tested | Blocked |
|---|---|---|---|
| M0 starter audit | Read existing docs/code, preserved SDK and CLI | Go 1.26.10 test, vet, race and Linux/Windows CLI builds pass | None for starter |
| M1 SDK | ListAll, Find, QuoteRaw, Download stream, Range fail-closed, HTTP errors/retries, 401 refresh hook | Go mocked tests pass | Mutation HTTP bodies unknown; no production live test |
| M2 auth | Manual import, AuthManager 5-day threshold, atomic token file, mTLS auth-agent, browser-login/browser-renew via dedicated Chrome profile | Unit tests, mTLS mock and Windows/Linux builds pass; helper -CheckOnly works | Actual Sber ID browser login and headless automatic refresh not live-tested; real private-overlay connectivity still pending |
| M3 rclone | Native read-only fs.Fs/fs.Object Go backend and dynamic Go .so plugin | Live listing/FUSE and 96/96 read operations under 2 vCPU / 2 GiB: ~212.5 MiB, 0 errors, 0 OOM; ranged, random, full-file, parallel and memory-pressure probes | RW SberDisk backend, true multi-hour endurance and outage handling not verified |
| M4 deployment | mTLS auth-agent/pull; browser SSO helper; CI; immutable Go plugin updates; systemd mount/health templates | Windows helper check-only, live Ubuntu FUSE recovery and health probe passed | GitHub CI, systemd on real VPS and VPN/mTLS topology not live-tested |
| M5 packaging | ZIP source and compiled Linux/Windows binaries | Release archive file validation and secret-pattern checks | Not tagged v1, no publishing |

## Binary checks

- `sberdisk-linux-amd64` built with Go 1.26.10.
- `sberdisk-windows-amd64.exe` cross-built (not executed on Windows).
- `rclone-sberdisk-linux-amd64` compiled with rclone v1.75.2 and Go 1.26.10.
- Custom rclone emits a nonfatal metadata warning: `no overview data found for "sberdisk"`.

## Write-safety policy

Unverified writes (`POST /files/create`, rename/delete, upload session,
move) are not attempted or represented as functional. No destructive live
operations occurred in this development pass.

## Authorization policy

Renewed JWT from normal user authentication can be stored on the trusted PC.
The mTLS agent can deliver **only** the SberDisk Authorization JWT to VPS;
it cannot renew Sber ID by itself. The browser-based renewal logic remains
an explicit acceptance blocker; user MFA is never bypassed.

## Service verification policy

A user-supplied JWT was imported securely into the clean Docker Ubuntu
container. Live SberDisk API listings and read-only FUSE streaming/random
reads were verified on 2026-10-30. JWT was never committed. Browser SSO
renewal, production persistence, write operations and full-file transfer
validation remain release blockers. See docs/LIVE_ACCEPTANCE.md.
This remains a pre-v1 engineering candidate, not stable v1.

## Ubuntu 24.04 dynamic-plugin integration (same day)

A real Ubuntu 24.04.5 container (`go-sberdisk-ubuntu`) was launched on
Docker Desktop / WSL2 with `/dev/fuse`, `SYS_ADMIN`, FUSE3 and GCC.
The rclone host was compiled WITHOUT the SberDisk backend, while
`librcloneplugin_backend_sberdisk.so` was compiled separately on Ubuntu.

Registration test:
- No `RCLONE_PLUGIN_PATH`: `sberdisk` provider absent.
- With `RCLONE_PLUGIN_PATH`: provider registered; no plugin-load errors.

Integration test using only a local, TLS-verified mock API:
- rclone `lsf -R`: PASS.
- rclone `copy`: PASS, exact fixture bytes verified.
- rclone `mount --read-only`: PASS; `findmnt` reports `fuse.rclone`.
- Read root/nested files through mounted filesystem: PASS.
- Attempt to write: denied with `EROFS` (read-only filesystem).

**Not a live SberDisk mount.** DNS override
`apigw.sberdisk.ru -> 127.0.0.1` is confined to the mock container.
No user JWT or Sber ID SSO state was provided or accessed. Production
tests require a separate clean container and a fresh user-authorized JWT.
The mock mount remains active inside `go-sberdisk-ubuntu` for inspection.

## RW lab milestone — 2026-10-31

The observed POST method/routes/success statuses for five SberDisk
mutations have been recorded, but **request and response payload
contracts are still missing**. The SDK remains fail-closed; no
production write HTTP requests have been performed.

An isolated and independently built `sberdisk_mockrw` Go plugin
passed actual rclone FUSE write/create/rename/overwrite/delete tests
on a network-disconnected Docker Ubuntu container with 2 vCPU/2 GiB.
The acceptance includes an 8 MiB data integrity check after FUSE remount.
The real native plugin continues in read-only mode in a separate container.
See `docs/RW_DOCKER_ACCEPTANCE.md`.

DO NOT call this real SberDisk read-write acceptance or production v1;
VPS migration remains blocked by the user-requested Docker real RW gate.

### 2026-10-31 — second HAR, SDK mutation contracts

A user-supplied HAR confirmed request and response payloads for
rename/move/copy/delete, including `fileIds:string[]` and
`operationId` receipts. These four builders and a guarded loopback
HTTP test executor now have race-tested fixtures; production SberDisk
remains read-only, no live POST performed. Create/upload schemas are
still unverified and therefore VPS release remains blocked.

## 2026-10-31 — Real cloud RW Docker gate (partial)

The observed browser protocol for create-folder, upload sessions,
multipart binary transfer, and downloads was recovered. Verified
separate origins: apigw.sberdisk.ru, upload.sberdisk.ru,
download.sberdisk.ru. An explicit `SandboxWriter` now provides
create-only uploads and scoped delete; it cannot mutate personal paths.

Live Ubuntu Docker with 2 vCPU/2 GiB RAM/zero swap:
- API create/upload/download SHA-256/delete 16 KiB: PASS.
- Experimental rclone Go plugin `sberdisk_rw_test` FUSE
  create/write/delete, externally verified readback: PASS.
- Parallel 2×4 MiB writes, independent cloud downloads,
  byte-verified, cleanup: PASS.
- 32 MiB streaming file, independent cloud readback,
  byte-verified, cleanup: PASS.
- cgroup OOM and memory-max events: 0.
- Production read-only `sberdisk` plugin v6: unchanged.

Remaining blockers: overwrites, failure/retry recovery, TLS chain
flakiness, chunked/resumable uploads, endurance test. NO VPS transfer.
See `docs/REAL_RW_DOCKER_ACCEPTANCE.md`.

**Experimental RW plugin v3:** separately built and remounted at
`/mnt/sberdisk-rw-test`; verified real cloud FUSE write, independent
rclone download and cleanup. Includes a dedicated 10-minute
upload response-header timeout for slow streaming uploads.
Production read-only v6 remains unchanged.

### Large-object RW follow-up — 31 October 2026

The real Docker FUSE 447.55 MiB failure was conclusively traced to
`upload session correlation mismatch: filePath`: the provider returns
an auto-renamed basename (same parent, 4 more characters). Merely
increasing cache size to 2 GiB does not resolve this collision.
Direct copyto of a NEW 4 MiB file through experimental rclone passed
upload/readback/compare/delete. Direct 447.55 MiB transfer remained
incomplete due very slow and unstable outbound network (~345 to ~29
KiB/s) and was intentionally terminated. Production RO unchanged;
VPS NOT approved. See `docs/RW_447MB_DIAGNOSTICS_20261031.md`.

### 2026-10-31 — metered mobile network: 64 MiB RW FUSE PASS

The operator set a hard limit of 100 MB per test file while using
mobile Internet. A single controlled 64 MiB (67,108,864 byte)
synthetic file was uploaded through separate sandbox RW FUSE v7,
confirmed by a fresh cloud listing, independently downloaded via
another rclone process, byte-compared, and deleted with its test
directory. `REAL_FUSE_64M_MOBILE_SINGLE_TRIAL_PASS`;
285-second cycle, OOM=0. Experimental RW mount stopped and
production v6 RO health verified. The previously failed 447.55
MiB cloud upload is NOT reclassified as successful. See
`docs/MOBILE_NETWORK_RW_LIMIT_20261031.md`.

### 31.10.2026: strict-name cloud sandbox upload verified

Strict `autoRename=false` uploaded 16 KiB successfully to a
dedicated SberDisk test directory via SDK, then independently
downloaded with SHA-256 match and deleted. Experimental rclone
FUSE v8 also passed new-file 1 MiB write, separate cloud read,
bytewise verification, and cleanup. An enforced 100,000,000-byte
sandbox size cap guards even programmatic SDK writes.
`409` upload-session conflict and server-side auto-rename both
abort without multipart upload/retry. Production v6 remains RO.
Large 447.55 MiB reliability and overwrite semantics remain
UNVERIFIED. See `docs/STRICT_NAME_RW_V8_ACCEPTANCE_20261031.md`.

### 2026-10-31 — offline upload failure hardening

One-instance `SandboxWriter` now refuses concurrent uploads to the
same destination. Fault tests cover pre-cancel, cancellation during
multipart POST, a post-body HTTP 503, truncated data, existing file
overwrites, and release of in-process reservation after errors.
No automatic file POST retry is attempted. All tests use localhost
mock HTTP and do not consume mobile traffic. This does not add
distributed locking, verified resume, server session cancellation
or overwrite support. Experimental plugin is **not production ready**.
See `docs/RW_UPLOAD_FAILURE_SAFETY_20261031.md`.

### 2026-10-31: experimental v10 upload outcome quarantine (offline)

After a lost response or HTTP 5xx while creating a session, or
any failure after a session is accepted, `SandboxWriter` marks
the path as **uncertain** and refuses another Upload call for
that exact path in the same SDK instance. Read-only
`InspectUncertainUpload` reports listing-derived absent,
matching size (content unverified) and mismatched metadata.
It cannot resolve a server-side upload session and does not
clear the quarantine. Mock fault-injection and 10-run Go race
stress passed. No cloud transfers, no changes to production
mount, and no VPS deployment. The quarantine is not durable,
not shared between processes, and not a distributed lock.

### 2026-10-31 — experimental v11 crash-persistent upload quarantine

Real cloud uploads using the legacy journal-free SDK constructor are
now disabled; callers must opt into `NewSandboxWriterWithJournal`.
A durable, pre-session O_EXCL reservation journal now persists uncertain
upload pathnames across process restart and refuses repeat POST by a
new writer sharing the same journal directory. SHA-256 marker names
do not store cloud paths or tokens. Persistent `journal_dir` is
required to initialize `sberdisk_rw_test`, with a private Linux 0700
directory. Read-only reconciliation never releases pending markers;
uncertain files and containing folders cannot be deleted through the
sandbox writer. Strict 100 MB test limit, no overwrites, autoRename=false
and production read-only mount remain unchanged. Offline mock tests
only; provider session expiry/status and true crash recovery acceptance
are still outstanding. See `docs/RW_DURABLE_UPLOAD_JOURNAL_V11.md`.

### 2026-10-31 — experimental v12 read-only recovery diagnostics

Journal v2 records expected size, creation UTC time and the complete
source stream's SHA-256, when available; no user path or session token.
The new read-only verification API uses cloud metadata and bounded
independent download to confirm exact SHA-256, but never changes a
pending marker or retries POST. Legacy v11 records remain quarantined.
The `sberdisk-rwinspect` CLI lists entries offline and optionally runs
an explicit GET check with a 4 MiB default download cap. Local Go
race-tested mock acceptance only, no live cloud checks for v12,
no changes to production RO mount or VPS. Further blocker:
provider-side session expiry/abort behavior and real FUSE restart
not yet verified. See `docs/RW_RECOVERY_READONLY_V12.md`.

### 2026-10-31 — v13: real-process crash under local mock

Go tests now kill an OS child process with SIGKILL during an upload
session creation request. The durable path journal blocks repeat
requests from a newly created writer, even if the object is absent.
Independent recovery SHA-256 checks also compare post-read object
identity and revision metadata. Verified by local race/mock tests.

A separately compiled experimental Go plugin and matching rclone
host passed read-only cloud `lsf` against the sandbox namespace.
The environment blocked the new RW FUSE mount command; thus
live v13 upload, remount, failure injection and cleanup remain
**NOT TESTED**. The staged v13 journal is only container-local,
not a host bind-mounted persistent production journal. Production
`/mnt/sberdisk` stays read-only, VPS untouched.

### 2026-10-31 — v14 journal and VFS cache storage guard

The experimental RW backend now rejects known ephemeral journal
filesystems (overlayfs, tmpfs, ramfs) before any cloud access.
`sberdisk-rwpreflight` verifies both journal and VFS cache
directories offline and lists pending marker counts. Linux
race-tested cases cover storage filesystem magic, permissions,
symlinks, overlap, missing dirs and backend rejection.
An existing Docker named volume passed local preflight.
This checks storage type only; it does not prove host crash
durability or provider-side exactly-once semantics.

Real v13/v14 FUSE remount and upload/session lifetime tests remain
unverified. Production `/mnt/sberdisk` continues as RO; VPS
untouched. See `docs/RW_V14_PERSISTENT_STORAGE_GATE.md`.

### 2026-10-31 — experimental v15 offline Docker recreation

Actual deletion and recreation of separate Docker test containers
with two shared Docker named volumes passed. The first container
wrote an fsynced journal marker and a 1 MiB inert cache fixture;
the second independently verified bytes and SHA-256, and a fresh
SDK writer rejected a duplicate upload before network access.
A third no-network container ran preflight and observed one
persistent pending marker. These dedicated small test volumes are
intentionally retained. Go race and vet regression tests passed.

This is **NOT** rclone's actual VFS pending-write recovery, a live
SberDisk upload test or proof of host power-loss durability. RW FUSE
remount remains blocked/unverified; no provider-side session
expiry contract or safe overwrite. Production RO mount unchanged,
VPS untouched. See `docs/RW_V15_CONTAINER_RECREATION_ACCEPTANCE.md`.

### 2026-10-31 — v16 native VFS writeback restart PASS (offline)

The actual rclone v1.75.2 `vfs` implementation persisted a dirty
1 MiB write in its disk data+metadata cache; after process termination
without VFS.Shutdown and deletion of the first container, a second
isolated container restarted the VFS and replayed the queued write
to the offline mock backend. Independent SHA-256 comparison matched.
Two fresh Docker named volumes were used; containers had no network
or real credentials. This is a stronger acceptance test than v15's
inert cache placeholder but is NOT a FUSE kernel or SberDisk API
write/recovery integration. The read-only cloud mount and VPS stay
untouched. See `docs/RW_V16_NATIVE_VFS_CACHE_RECOVERY.md`.

### 2026-10-31 — v17 VFS + SDK integrated quarantine PASS offline

The actual rclone v1.75.2 VFS cached-write replay now runs through
the actual experimental `backendrw.Fs.Put` and SberDisk SDK
`SandboxWriter.Upload` in isolated Docker containers. A local
127.0.0.1 HTTP fixture returned HTTP 503 or dropped its response
after one session creation POST. Following container deletion and
recreation, VFS attempted at least three queued writes and the
durable SDK journal blocked them all before any HTTP GET/POST.
The mock-only API endpoint injection is compiled only under an
explicit offline build tag. Actual cloud session lifetime,
server idempotency, FUSE remount and overwrite remain unverified.
See `docs/RW_V17_VFS_SDK_QUARANTINE_INTEGRATION.md`.

### 2026-10-31 — v18 actual Linux FUSE offline failure acceptance

Two **real** Linux `fuse.rclone rw` mounts in separate, deliberately
crashed/recreated Docker containers passed for both HTTP 503 and
TCP lost-response faults. The test exercised the normal FUSE file
write path, rclone VFS, experimental backend `Put`, and
SDK `SandboxWriter` quarantine. With `--vfs-write-back=5s`,
persistent 1 MiB VFS bytes matched SHA-256 after container
replacement and no second session POST was sent. In contrast,
`--vfs-write-back=0s` entered `failed to reload item`
and did not meet replay criteria; it must not be used.

Test endpoints were loopback-only and build-tag gated; all
containers had no network and no JWT. Provider session expiry
and safe overwrite remain unresolved. Production `/mnt/sberdisk`
stays read-only; VPS untouched. Detailed v18 acceptance and
limitations are in `docs/RW_V18_ACTUAL_LINUX_FUSE_QUARANTINE.md`.

### 2026-10-31 — v19 read-only pending upload evidence PASS

SDK candidate-based reconciliation supplements the existing
read-only journal inspection. It can calculate a bounded SHA-256
from real retained rclone VFS cache data and compare the contents
and metadata of the corresponding remote object through GET only.
It never clears a pending marker, retries a POST, or treats
`candidate_origin_unproven` as final upload confirmation.

The isolated offline acceptance used the retained actual 1 MiB
Linux FUSE cache and journal from v18 via Docker read-only volume
mounts, and verified four mock remote scenarios with zero POST.
The operator CLI validates cache paths and enforces a 4 MiB default
readback budget. Session cancellation/expiry and safe overwrite
remain unverified for real SberDisk; production stays read-only.
See `docs/RW_V19_CANDIDATE_RECONCILIATION.md`.

### 2026-10-31 — v20 critical conflict handling correction

A 409 reply to `POST /upload/multisessions` can represent a
previously reserved filename. SDK no longer considers it a
definitive refusal and never releases the journal marker on that
basis. 14 offline status-matrix cases, cross-instance journal
restart rejection, and non-expiration of aged markers passed.
No provider session cancellation/expiry contract is asserted.
See `docs/RW_V20_UNKNOWN_SESSION_CONFLICT_FAIL_CLOSED.md`.

### 2026-10-31 — v21 local quarantine monitoring PASS

SDK and CLI now expose safe, aggregate-only quarantine inventory
for operator alerting and Prometheus scraping, with neither
tokens nor network access. The read-only audit of the retained
v22 Linux FUSE 409 test journal found one pending 1 MiB upload,
missing source digest and an active review alert. No quarantine
marker was removed or retried. Review-age is not provider expiry.
See `docs/RW_V21_QUARANTINE_HEALTH_METRICS.md`.

### 2026-10-31 — v22 Linux kernel FUSE 409 recovery PASS

Two isolated Linux `fuse.rclone rw` containers confirmed that
HTTP 409 at session creation leaves the durable SDK marker
intact. After killing and recreating the first mount container,
the new VFS instance replayed the pending 1 MiB write but
the SDK blocked every additional attempt before HTTP.
No duplicate upload session was created, and the actual VFS
cache SHA-256 matched. No cloud or VPS access occurred.
See `docs/RW_V22_REAL_FUSE_HTTP409_REPLAY.md`.

### 2026-11-01 — v24 protocol evidence audit

Eight browser-HAR-redacted API method/path contracts are
reproducibly accounted for. Six upload-session lifecycle claims
remain UNVERIFIED, including status/cancel/expiry/409 semantics.
The Sber Business Fintech Files status API is a different
service and not reusable as SberDisk evidence. v24 is local-only.

### 2026-11-01 — v25 experimental RW startup protection

Experimental RW mount initialization now requires and inspects
private persistent journal AND VFS cache directories, verifies
their separation and checks declared cache path matches the
actual rclone `--cache-dir`. This cannot prove host-level durability
and never enables writes on the production RO backend.

### 2026-11-01 — v26 RO WebDAV gateway staged

A dedicated Go+rclone read-only WebDAV binary and locked-down
Compose template are staged, not deployed. Offline Docker
acceptance confirmed authentication plus file and directory
reads while PUT/DELETE were rejected. No SberDisk credentials,
VPS changes or cloud mutation. Details in
`docs/RW_V26_READONLY_WEBDAV_GATEWAY.md`.

### 2026-11-01 — v27 staged RO cloud metadata healthcheck

The read-only deployment template now includes `sberdisk-rocheck`:
explicit opt-in, strict TLS, two GET-only metadata calls and
privacy-preserving boolean JSON. It is used by the staged
Compose healthcheck every 5 minutes. Offline validation passed,
but no live cloud GET or VPS deployment was performed.
See `docs/RW_V27_READONLY_LIVE_HEALTHCHECK.md`.

### 2026-11-01 — v28–v29 rootless production WebDAV image PASS

Actual staged WebDAV Docker image builds, runs UID/GID 65532,
starts fail-closed without secrets and uses loopback-only port
and read-only bind mounts. Production image WebDAV over local
mock/files passed Basic authentication, GET/PROPFIND, denied
writes under --network none and read-only rootfs.
See `docs/RW_V28_ROOTLESS_PRODUCTION_IMAGE.md` and
`docs/RW_V29_PRODUCTION_IMAGE_WEBDAV_ACCEPTANCE.md`.

### 2026-11-01 — v30 public-only MSX manifest prototype

Confirmed JSON Start/Content schema and implemented a strict
public-only manifest generator; SberDisk signed URLs/private
metadata forbidden. This DOES NOT provide private playback
from SberDisk. See `docs/RW_V30_MSX_PUBLIC_DEMO_MANIFESTS.md`.

### 2026-11-01 — v31–v33 media read and healthcheck verification

Healthcheck requests are restricted to minimal profile/root
GET and sanitize errors. Real production image passed HTTP
byte-range 206 and HEAD 200 on local test files. SDK mock
tests verify no mutation and no auth-bearing redirect follow.
No cloud writes/reads, VPS deployment or production mount
changes occurred in these stages. See v31–v33 docs.

### 2026-11-01 — v35 local-only deployment security gate PASS

The Compose and entrypoint for the staged RO WebDAV image
passed offline checks for loopback binding, rootless UID,
read-only mounts, explicit authentication, resource limits,
strict TLS and exclusion of experimental RW. Eleven unsafe
configuration mutations are rejected before deployment.
No production VPS or cloud mutation performed.

### 2026-11-01 — v34 image rebuild PASS

Rebuilt production RO WebDAV image with an explicitly fresh
compile nonce. Public Go module dependency layer was CACHED;
Go compilation ran under `--network=none` and no module proxy.
v28/v29 rootless runtime/authenticated WebDAV checks passed.

### 2026-11-01 — v35 secure startup configuration PASS

An additional Go binary validates exact `[sberdisk]` backend
options, strict TLS, a private nonempty token and bcrypt-only
htpasswd before the WebDAV listener starts. The real image
was built, exercised as UID/GID 65532 in `--network none`
against new synthetic Docker volumes, and rejected insecure
TLS configuration before binding. Live account JWT/VPS untouched.

### 2026-11-01 — v36 portable RO image export (offline)

A non-destructive image export script validates the rootless
Linux amd64 read-only gateway image, then serializes it
to a local, ignored dist tar plus SHA-256 and JSON manifest.
The export does not deploy or change VPS, credentials or
cloud objects. See `docs/RW_V36_PREBUILT_ROOTLESS_IMAGE_EXPORT.md`.

### 2026-11-01 — v37 prebuilt-only Compose audit PASS

A separate prebuilt Compose definition pins the verified
rootless RO image, disables registry pulls and omits build.
It matches the original hardened service resource, secret and
port policy exactly. Ten mutation tests pass; no deployment
or live cloud read/write has been run.

### 2026-11-01 — v38 independent OCI integrity checks PASS

Full exported RO gateway image tar (41,607,168 bytes) has
13 internal OCI blobs; independent Python stdlib verifier
confirmed outer SHA-256, every blob hash, exact image tag,
config digest and non-root Linux amd64 platform. Deliberately
corrupt internal content is rejected. No live SberDisk/VPS use.

### 2026-11-01 — v39 production-image local streaming: PASS

A rootless, immutable, network-isolated copy of the current WebDAV
production image correctly streamed an 8 MiB random test fixture,
including SHA256 full GET, exact HTTP 206 ranges, eight concurrent
seek requests, rejected EOF range, and denied six write methods.
No provider requests or token use. See
`docs/RW_V39_ACTUAL_IMAGE_VIDEO_STREAMING.md`.

### 2026-11-01 — v40 existing production RO mount: PASS

Three bounded root directory listings succeeded on the existing
`go-sberdisk-live` FUSE container. Mount stayed `fuse.rclone ro`,
and cgroup OOM kills remained zero. This may have used cached
metadata, so it is not proof of a fresh remote API session.
No uploads, deletions, unmount or VPS deployment. See
`docs/RW_V40_BOUNDED_LIVE_FUSE_RO_SMOKE.md`.

### 2026-11-01 — v41 automated pre-VPS release gate: PASS

All local acceptance stages passed: image identity pinned
to v36 export, original redacted provider contract, v35/v37
Compose safety and negative mutation tests, full OCI integrity,
actual rootless WebDAV HTTP video streaming, and optional
existing live RO mount. No provider write or VPS deployment.
Cloud session validity, HTTPS reverse proxy and actual Media
Station X device compatibility remain pending manual checks.
See `docs/RW_V41_PRE_VPS_AUTOMATED_ACCEPTANCE.md`.

### 2026-11-01 — v42 artificial file-size limit removed

The experimental SDK no longer imposes a 100 MB hard cap.
128 MiB was successfully transferred in a single streaming
multipart POST to a local-only mock HTTP provider, with
server-side SHA-256 and exact Content-Length checks; an 8 GiB
pending upload size survives the journal and retains duplicate
upload protection. Earlier historical 100 MB restrictions
are superseded by `docs/RW_V42_UNCAPPED_STREAMING_UPLOAD.md`.
No verified SberDisk server-side large-file acceptance or
upload-session resumability; production remains RO.

### 2026-11-01 — v43 mutation SDK + rclone plugin offline: PASS; cloud: NOT RUN

The sandbox-only experimental backend now implements observed
server-side rename, copy and move, guarded by durable quarantine
on both affected paths. Mock Go race tests and real Go .so plugin
registration pass. Only safe unique paths can be modified.
Real SberDisk upload/rename/copy/move/delete through this new
plugin was **NOT** executed: isolated credential transfer was
blocked by the tool security boundary. The empty disposable
test container and volumes were removed. No production mount
changed. See `docs/RW_V43_FILE_MUTATIONS_EXPERIMENTAL.md`.

### 2026-11-02 — v44 Windows token bind 0600 remedy: OFFLINE PASS

v43 provider test failed before any cloud request because
Docker Desktop mapped the read-only Windows token file with
Linux permissions rejected by the SDK. The original
evidence volumes were independently checked: zero files.
An isolated tmpfs 0600 credential staging path is now used.
A no-network synthetic test passed. A successful live
provider RW acceptance remains unverified.
See `docs/RW_V44_WINDOWS_TOKEN_TMPFS_FIX.md`.

### 2026-11-02 — v45 CLI command/empty-sandbox restart: OFFLINE PASS

The actual rclone host was missing mkdir/moveto/rmdir.
Built a corrected binary and verified all seven required
acceptance commands are registered. The operator a2 cloud
run did pass SDK upload, SHA256 and cleanup before
the unknown-command error. The empty old evidence volumes
were independently checked. A separate explicit
`-ResumeExistingSandbox` option now skips the already
successful SDK write and refuses nonempty cloud roots.
Full live plugin RW acceptance remains pending; see
`docs/RW_V45_RCLONE_HOST_RESUME_FIX.md`.

### 2026-11-02 — v46: rclone mkdir/rmdir semantics fixed (offline PASS)

Operator's a3 cloud test resumed the sandbox but `mkdir`
performed no mutation because the RW backend omitted the
`CanHaveEmptyDirectories` feature flag and incorrectly ignored
`Mkdir(ctx,"")` despite its nested Fs root. Subsequent file
lookup got HTTP 422. Both a3 journal/cache volumes contain
zero files. Fixed empty-dir and rmdir semantics; confirmed
against mock HTTP and tagged Go race tests. Cloud plugin
create/rename/copy/move/delete still awaiting a new guarded
operator test. See `docs/RW_V46_MKDIR_RMDIR_REAL_SEMANTICS.md`.

### 2026-11-02 — v47 real cloud a4 upload+rename PASS; copy uncertain

The native rclone experimental plugin successfully created both
test folders, uploaded a 256 KiB file, independently verified
SHA256, and renamed the file with another successful readback.
The next server-copy test stopped on HTTP/2 response-header
timeout for a READ-ONLY listing of the target directory.
Server copy has **no PASS**; subsequent move/delete were
not executed. a4 journal and cache volumes were empty when
inspected; separate RO FUSE listing showed no destination
copy, but may be cached. Metadata GET now has one bounded
timeout retry, with URL privacy preserved and no write
retries. Full details: `docs/RW_V47_READONLY_TIMEOUT_AND_A4_ACCEPTANCE.md`.

### 2026-11-02 — v48 full isolated real-cloud rclone plugin RW PASS

The a5 run printed `V43_LIVE_RCLONE_PLUGIN_RW_CYCLE_PASS`
and `V43_MANUAL_ISOLATED_LIVE_PROVIDER_PLUGIN_RW_PASS`.
Actual cloud mkdir, 256 KiB upload, byte-verified readback,
rename, copy, move and delete all succeeded. Separate SDK
smoke also completed its own upload/SHA-256/delete.
The a5 journal and cache are empty, the sandbox root is empty
according to the production read-only mount, and production
FUSE remains `ro`. This confirms isolated small-file RW;
larger uploads, direct FUSE RW, resumability and general POSIX
semantics are not yet verified.
Report: `docs/RW_V48_LIVE_RCLONE_RW_FULL_PASS.md`.

### 2026-11-02 — v49/v50: offline kernel FUSE and chunk merger PASS

Actual local Linux FUSE `cp/mv/rm` to the offline Go plugin
passed with independent byte comparisons. A first streaming
chunk-merge implementation is now available with planner,
SberDisk SDK adapter, single 128 KiB streaming buffer,
independent SHA-256 verification, atomic restart manifest and
sandbox-only opt-in CLI. 128 MiB and two-pass simulations passed.
Synthetic interrupted upload retained all source parts and
refused to declare an ambiguous result successful.

Neither real-cloud RW FUSE nor >100 MB real SberDisk upload
was executed in v50, and production FUSE remains RO.
See `docs/RW_V49_V50_FUSE_AND_CHUNKMERGE.md`.

### 2026-11-02 — v51 streaming chunk compactor crash safety (offline PASS)

The compactor now creates an exclusive 0600 intent marker
and fsyncs it before any cloud write. An uncertain result
blocks all duplicate attempts until reconciliation. Verified
manifest commits can recover local-only via
`-mode recover-committed`. Added metadata-only transfer
cost estimates, stale group and symlink defenses, and
an actual SDK-to-loopback-HTTP multipart merge of 3×4 MiB,
with 1 output SHA256 readback. Process restart, simulated
network failure and uploader-early-return tests pass
under Go race. No real cloud writes or production changes
occurred. See `docs/RW_V51_CHUNKMERGE_RECOVERY_HTTP.md`.
