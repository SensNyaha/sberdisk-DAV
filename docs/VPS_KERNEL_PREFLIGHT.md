# Offline kernel preflight for Docker and VPS

## 2026-12-07 — fragmented staging and upload preflight

The current Linux `pkg/chunkfs` binary passed seven targeted staging tests on
the VPS, including 3,072 sparse 16 KiB records while retaining 144 MiB of
stage-byte headroom, record-pressure compaction, tiny-fragment ceilings,
old-reader reopen, and durable-manifest preservation on compaction failure.
SHA-256: `5da96fe869e13e594c818ddd64e98aa7433a2b157364509bb5d6718b35445aaa`.

The current SDK binary passed the upload-lookup classifier and all
`SandboxUploadPreflight` regressions three times on VPS. Coverage includes
full pagination restart after page/body failures, changed/repeated page
metadata, cancellation, bounded transient retries, and a fresh HTTP/2
connection while an earlier stream remains active. The run used
`PrivateNetwork`, 1 CPU, 512 MiB, no swap, and no credentials/provider API.
SHA-256: `e586cb4b5fc5d0b325b8f295d6154957eb5b07a2669607bb6b0195f4ec9fd5bf`.
These are offline regressions only. The underlying cause of the earlier real
provider upload-preflight transport failure remains unknown; these checks do
not establish live recovery for that failure.

## 2026-12-07 — bounded FUSE teardown and full ChunkFUSE suite

The test mount teardown now runs `fusermount3 -u` and mount termination under
one shared 20-second deadline. This closes the unbounded unmount path that
stalled the preceding full run after both stock test jobs had published.
The stock Transmission/SDK/kernel-FUSE case passed three isolated VPS runs.

The next full run exposed one flaky test fixture: its `*.upload-owned` glob
could hide an unrelated receipt, allowing a review GET to spend budget before
the intended missing-origin refusal. The test now removes the exact receipt
for a source in its GC plan. The corrected test passed 10 consecutive VPS
runs. Final full ChunkFUSE suite passed in 18m18s: 314 PASS, 111 explicit
opt-in SKIP, 0 FAIL. It ran with `PrivateNetwork`, 1 CPU, 2 GiB memory cap,
no swap, and no credentials/API access. Sampled cgroup memory peaked at
382,922,752 bytes; OOM counters stayed zero. Production read-only mount PID
2123201 remained unchanged. Test binary SHA-256
`0042edf10a735f6aae346986ed4d3f61427c37ae8aac59a64f56be8143664b23`; full
log SHA-256 `26a8c2c46d614338d70cd6947b3f95af19ca307c94071f7735f6d9ecdecfc219`
is retained under ignored `dist/vps-current-head-chunkfuse-final.log`.

## 2026-12-07 — journal concurrency regression and VPS package run

Commit `bbbadfd` serializes upload-journal marker inspection with in-process
updates and adds bounded Windows rename retries that retain the old marker
on persistent sharing failures. Linux `pkg/sberdisk` and `pkg/chunkfs` test
binaries passed on the VPS under `PrivateNetwork=yes`, 1 CPU, 2 GiB and no
swap; the credential path was inaccessible. Their SHA-256 values were
`e586cb4b5fc5d0b325b8f295d6154957eb5b07a2669607bb6b0195f4ec9fd5bf` and
`5da96fe869e13e594c818ddd64e98aa7433a2b157364509bb5d6718b35445aaa`.

The first full ChunkFUSE invocation stopped after discovering its test CLI
helper had not been included. A separate complete invocation with the current
helper ran 18m09s under the same network and CPU isolation, peaked at
361.3 MiB, used no swap, and recorded zero OOM events. It reported 313 tests
passed, 111 explicit opt-in skips, and one failure in
`TestMountedCompletionPassLimit`: the expected duration for inputs exceeding
the 4 GiB publication ceiling was 12 hours, while the implementation correctly
saturated the sum at 4 GiB and returned 16 hours. The test expectation now
uses explicit `time.Duration` values and expects 16 hours. Its rebuilt Linux
test binary passed that focused test on the VPS in 35 ms (binary SHA-256
`1c4b66fffb8b588f146fa06d782e23f279dfdb82fc48100cc1aea1efa6342a43`).

Follow-up full-suite rerun on the fixed binary did not finish: it stalled in
`TestCompletionStockTransmissionSDKKernelFUSE` after both stock test jobs
reported successful final publication. A Go SIGQUIT dump showed the main
test goroutine waiting for that subtest; the active FUSE goroutine stack was
unavailable. The diagnostic runner was stopped after the test made no progress
for several minutes, at 366.3 MiB peak and zero OOM events. This same stock
test passed in the previous full run (9.20s), and a separate focused run after
the stall passed in 9.45s. The hang is retained as an unresolved intermittent
full-suite issue. The focused pass-limit test remains green; full ChunkFUSE
acceptance is open.

The full-run log is retained in ignored
`dist/vps-current-head-bbbadfd-chunkfuse-full.log` (SHA-256
`a3a29888fc1774236a6e01168dd51e9ee6ee0e187a4e5b5fc54888327e188cb6`). The
post-fix hang log and Go dump are retained under ignored
`dist/vps-current-head-bbbadfd-chunkfuse-rerun-hang.log` (SHA-256
`af1cd9a240c051b56a4645fc8bee17c582bf3f6af45f95500387e7c02caa7f3f`). The
isolated `TestCompletionStockTransmissionSDKKernelFUSE` pass log is retained
under ignored `dist/vps-current-head-bbbadfd-completion-client-focused.log`
(SHA-256 `592b6c1df7aa8601211ea94fbed3a8fae72f28f78ea9fca3e2a32431d8f1f2cb`).
production read-only service remained active at PID 2123201. No SberDisk
credentials or provider API were available to these runs.

## 2026-12-06 — failed 3 GiB cold read and bounded metadata retry

A fresh read-only cold FUSE run against the existing 3 GiB ordinary final
stopped at 915 MiB with `connection_reset` in `published_cache_lookup`, the
metadata GET performed before its signed range read. There were no writes or
cleanup requests. The unit exited 1, removed its mount, peaked at 66109440
bytes, and reported zero OOM events. Production read-only PID 2123201 remained
unchanged. The consumed invocation is preserved and must not be replayed.

The namespace ledger advanced to 91152292562/96000000000 bytes and 40620
operations, with no reset. Its transfer-budget counters show the request
failed after 984612864 application bytes had been admitted in this run; the
read cache remained at its configured 16 MiB. This isolates a metadata
connection-reset path, rather than a memory-pressure failure.

`Client.Find` now opts its GET-only immutable metadata lookup into the
existing one-time connection-reset retry. A focused regression injects one
`ECONNRESET`, then returns the normal exact listing response. The regression
and neighboring Find tests pass locally. A new separately bounded read-only
VPS run is required to validate the correction against the real API; do not
restart the failed invocation. Local private plan, runner and terminal
evidence are under ignored
`dist/fresh3gib-current-cold-long-1949bdcadd8d468b/`. Terminal report SHA-256
`152cd53460cf858b6d31119ff5ca6aad921eeb34d283dc652a64f292523d110e`; owner
log SHA-256 `d55beda7c202a7a924843be5157756cf2ba4505460086bef287c9de2f61f66c1`.

## 2026-12-06 — fresh 3 GiB cold read after metadata retry fix

A fresh invocation using the committed `Client.Find` reset-retry change
completed the same 3 GiB final-only cold FUSE read against the real API.
It read 3221225435 bytes and matched the full SHA-256
`68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
The read-only FUSE mount returned `EROFS` for a write open and was removed.
The owner exited, no provider mutations were sent, and the owner state/queue/
journal inventory stayed byte-identical apart from the transfer ledger.

The cumulative ledger advanced without reset from 91152292562/96000000000
bytes and 40620 operations to 94390295213/96000000000 bytes and 49851
operations. The run reserved 3238002651 bytes, including 16777216 bytes
beyond the final content. Its 1 CPU/2 GiB/no-swap unit peaked at 67768320
bytes with all OOM counters at zero. Production rclone remained PID 2123201;
its `/mnt/sberdisk` mount was still read-only. The test mount was absent after
exit. This validates the complete large cold read on the candidate build; it
does not prove that a live connection reset occurred during this pass.

The one-use plan is ignored at
`dist/fresh3gib-find-reset-live-r6-20261206/action.json`, SHA-256
`e5dc67c87825ff417ceb042aee0bbee328ff5f627af28bbd99e09fee8c3ce21c`.
The owner binary SHA-256 is
`aa2a87e73019adeb800ec0a05b05481525aadd781b30873c1e3634815bdeba82`.
Terminal report SHA-256 is
`675f2f3d603b98416a7daf749f81f9a1d3230c5737c5418a59efbbdb7a41bfd6`;
owner log SHA-256 is
`d4bdcf114bd4f20c5fa829cb08cf6df0a578cd43141fc41a8bf1d1edfd41a85b`.
The evidence bundle is retained under ignored `dist/`; the earlier failed
invocation remains preserved separately and was not restarted.

## 2026-12-06 — complete Linux SDK suite after retry-budget coordination

The first full `pkg/sberdisk` Linux run exposed a retry-budget interaction:
immutable `Find` retried one reset inside a page GET while the upload
preflight also retried the complete listing. This exceeded the preflight's
bounded attempt count and could dispatch the session request after the
fixture's expected refusal point. The failed run and its failure evidence
were retained.

The fix lets `Find` honor an explicit no-inner-retry context. The upload
preflight uses that mode and retains ownership of its one complete-listing
retry; ordinary immutable readers still get one reset retry. Four focused
tests passed locally, covering immutable reset recovery and the complete-list
preflight reset cases. `go vet ./pkg/sberdisk` passed.

A newly built full SDK test binary then passed on the VPS in a
`PrivateNetwork=yes` unit, with no credential or SberDisk API access. Unit
`sberdisk-linux-sdk-pkg-r2-20261206.service` exited 0 after 61.5 seconds under
1 CPU, 512 MiB RAM and no swap. Binary SHA-256:
`45ee5485302aadd40575ed44368b65a903dda8f0e9cca8612651c675a7e81464`.
The separate metadata reset regression also passed on the VPS. This confirms
the complete SDK package on Linux after the fix; it is not the full-repository
race/vet/release acceptance.

## Mounted automatic ordinary GC/purge (2026-12-06)

Fresh scope `/_go_sberdisk_rwtest_v135ordinary_4ffa7501abb24628` passed
`TestOrdinaryStockRealAutomaticLifecycle` against the real API. Both stock
Transmission jobs published three ordinary finals. The mounted owner
automatically soft-deleted and permanently purged exactly four source chunks
(262144 bytes): two for each job. The test policy and assertion both cap the
fixture at four source objects. No uncertain request was replayed.

Independent normal SDK listing found only the three expected output files;
nil-writer reads and a cold read-only FUSE mount matched their complete bytes.
The cold mount rejected writes with `EROFS`, all four source objects were
confirmed absent, the same owner exited successfully, and the mount was
removed. Quota net delta was 184021 bytes. The transfer ledger ended at
3273880/20000000 bytes and 150 operations, with no reset. The unit ran 149.756
seconds under 1 CPU/2 GiB/no swap, peaked at 19542016 bytes, and reported zero
OOM events. Production read-only rclone remained PID 2123201.

The exact run plan is `dist/vps-auto-cleanup-4ffa7501abb24628/review.json`
(SHA-256 `5ce01aeb091af227b9121292f40fcd6349860b78db37dafe2b80e2dcc1617975`).
The private evidence archive is in the same ignored directory, SHA-256
`37de260d17af2369fb1bc0d7dfa093bf4bdeee6c4af753a0fe28ca7c07bf96a2`.
Test binary SHA-256 is `301b5d8aa4b86a72540df634044e6c4c3f268493f125d598aa164e1cf4a71fbb`;
owner CLI SHA-256 is `731d8555597dfb7a5dfe1ebf8f98e0cc02a1eceed5dc2ebf06a4089e248746e`.
This closes the small ordinary fixture's mounted owner-policy cleanup gate;
larger workloads, fault recovery and endurance remain open.

After cleanup, deployed rclone 1.75.2-DEV with the installed RO plugin copied
the same three files from this scope to a separate local directory. All three
sizes and SHA-256 values matched the original local seeds, totaling 184021
bytes. Before the reader ran, seven no-cloud reservation actions added
372145 bytes and 21 operations to the same ledger. The cumulative ledger is
now 3646025/20000000 bytes and 171 operations, without reset. The rclone unit
exited 0 in 1.930s with a 1.1 MiB peak and no swap; the production mount stayed
at PID 2123201 and the test mount was absent. rclone emitted the diagnostic
`ERROR internal error: no overview data found for sberdisk` while completing
the copy successfully. This comes from rclone v1.75.2 backend registration
when no embedded overview metadata exists for the out-of-tree `sberdisk`
backend ([registry source](https://github.com/rclone/rclone/blob/v1.75.2/fs/registry.go#L405-L409));
it is not a SberDisk API error. Keep it visible. The exact plan,
readback output, result and local copies are under ignored
dist/vps-auto-cleanup-4ffa7501abb24628/; plan SHA-256
f615077034ad2c58a29080a665a197f119b2c36857c098315643ee3c82fe43e9.
The result JSON SHA-256 is
6baf4adcb41a7495807b3ef787321552b9528b3ece7c31116a5406c3c5ceb20d.

## Live ordinary staging fairness checkpoint (2026-12-06)

Fresh scope `/_go_sberdisk_rwtest_v146stagefair_0430c95c78cd4b14` passed
`TestOrdinaryStockRealProgressBetweenStagingTurns` against the real API on
the 1-vCPU/4-GiB VPS. The unit itself was capped at 1 CPU, 2 GiB RAM, and no
swap; it completed in 94 seconds with 23.4 MiB peak memory and no OOM. The
production read-only mount remained on PID 2123201.

The stock Transmission fixture wrote/fsynced/read the second file while 24
records for the first file remained staged. One first-file block had become
provider-confirmed by then. Both torrents completed and published three
ordinary files totaling 507249 bytes. Independent nil-writer/cold reads
verified all three finals and retained sources; writes returned EROFS. The
final IDs/SHA-256 were: `files/solo.bin` 1531031804 / `6bbe3ebe195bd060b8c51cd00a4fbfe6161f42e7a644fe40c09bcd0a03193998`,
`files/Release/alpha/same.bin` 1531031915 / `4fe0cf823008eddbb02bc591c29aa9e97202691f7d77eb55aafa2cede1127444`,
and `files/Release/beta/same.bin` 1531031909 / `9647f155d5c8a03bc1e30cb2f415671a3677dfb691fcd61adbfc0b23570f96dd`.

All nine source objects (589824 bytes) were retained. No delete or purge POST
was issued; both cleanup plans are dry-run and explicitly not mutation
authorized. The cumulative transfer ledger is 4388292/20000000 reserved
bytes and 78 attempted operations; it was not reset. The preflight confirmed
profile authorization and 1042227349183 available quota with zero mutations.
The runtime unit exited successfully, the production mount stayed at the
same PID, and the JWT remained in its original tmpfs path. Private evidence
and exact review live under ignored `dist/vps-ordinary-stagefair-0430c95c78cd4b14/`.

Two launcher-only starts failed before any test/API code ran (unsupported
verbose flag, then shell line endings); a third test process stopped before
API setup because its private scratch path lacked a writable systemd
allowance. Those processes issued no SberDisk request. The successful run
used a fresh unit with only the exact private state parent in `ReadWritePaths`.

## Exact source cleanup and final-only readback in the same scope (2026-12-06)

The completed scope above was continued with two exact GET-reviewed GC plans.
The first plan soft-deleted 7/7 sources (458752 bytes). Its queue binding
update made the old second plan stale; that plan stopped with `ErrBusy` before
creating a transaction or issuing deletes. A fresh GET-only plan proved the
same two remaining source IDs, keys, path digests and SHA-256 values, plus the
same final IDs and owner receipts. It then soft-deleted 2/2 sources
(131072 bytes). Both exact GC transactions reached `complete`.

A separate fresh purge plan covered exactly those nine trash identities and
the three original finals. Exact-ID purge reached `complete`, confirmed all
9/9 sources, retained zero, and increased provider available quota by exactly
589824 bytes. Purge plan SHA-256: `67d22a18f57487104269070fc6d5070069d7b2c9236958dc8c828d53a8d7b9b1`.
The original finals remained:

| Path | Provider ID | Bytes | SHA-256 |
| --- | ---: | ---: | --- |
| `files/solo.bin` | 1531031804 | 393229 | `6bbe3ebe195bd060b8c51cd00a4fbfe6161f42e7a644fe40c09bcd0a03193998` |
| `files/Release/alpha/same.bin` | 1531031915 | 49003 | `4fe0cf823008eddbb02bc591c29aa9e97202691f7d77eb55aafa2cede1127444` |
| `files/Release/beta/same.bin` | 1531031909 | 65017 | `9647f155d5c8a03bc1e30cb2f415671a3677dfb691fcd61adbfc0b23570f96dd` |

A new cold RO kernel FUSE mount read all three final files and matched their
full SHA-256 and local seed bytes. A write attempt returned `EROFS`; the mount
was cleanly removed. A separate normal rclone 1.75.2-DEV process loaded the
deployed `plugins-ro` backend and copied exactly the three objects beneath
`scope/files` (507249 bytes) to a local audit directory. All three SHA-256
values matched. rclone emitted `ERROR internal error: no overview data found
for "sberdisk"` during backend registration, but the copy completed with exit
status 0 and all three files present. The pinned registry logs when embedded
overview metadata is missing for an out-of-tree backend
([source](https://github.com/rclone/rclone/blob/v1.75.2/fs/registry.go#L405-L409));
the diagnostic remains visible and is not classified as a clean log.

After the final readback the cumulative namespace ledger was
11213176/20000000 reserved bytes and 441 attempted operations, with no reset.
The GC, purge and cold-read units all exited successfully; the production RO
mount stayed at PID 2123201 and no test mount remained. The owner-policy
mounted worker attempt stopped before mounting because this namespace had no
prior `cleanup-owned-policy.json`; it issued no API requests. The successful
cleanup used separately reviewed exact GC plans and a separate exact purge
plan. The full private review (including each source ID, key, path digest,
SHA-256 and all final proofs) is ignored under
`dist/vps-ordinary-stagefair-0430c95c78cd4b14/gc-purge-review.json`, SHA-256
`dfba12b7032fa116c69a7d48a164dc6dadc46021c1e80c203c56152d2248865d`. Final
receipt/ledger/readback archive SHA-256:
`3db96b697f7295683d838c4532fd3158ce5347e45c32fdbf8ffb1daf0eddc518`.

This preflight tests Linux kernel FUSE and stock Transmission against a
loopback SberDisk emulator. Docker uses 2 vCPU and 2 GiB RAM. A transient
systemd service on the VPS can use an explicit 1 or 2 vCPU profile with
2 GiB RAM. Both modes require a network namespace with only loopback.

## Run on Linux Docker

Prerequisites: Docker Engine with cgroup v2, /dev/fuse, an available
local test image built from `integrations/chunkfuse/testdata/v103.Dockerfile`
and previously populated Go module/build caches. Do not pass live
environment settings or mount credential/state directories. The image
contains Go and stock Transmission tools; no cloud credentials.

From the repository root, select an exact reviewed commit:

```sh
commit="$(git rev-parse HEAD)"
out="$(pwd)/dist/kernel-preflight-$commit"
mkdir -p "$(dirname "$out")"
mkdir "$out"
git archive --format=tar -o "$out/source.tar" "$commit"
sha256sum "$out/source.tar" > "$out/source.sha256"
docker run --name "sberdisk-preflight-$commit" \
  --network none --cpus 2 --memory 2g \
  --cap-add SYS_ADMIN --device /dev/fuse \
  --security-opt apparmor=unconfined \
  -v "$out:/artifacts" \
  --mount type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod \
  --mount type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build \
  go-sberdisk-v103-torrent:test sh -c '
    mkdir /src && tar -xf /artifacts/source.tar -C /src &&
    cd /src/integrations/chunkfuse &&
    sh testdata/vps_kernel_preflight.sh'
```

Use the disposable test image only; the elevated capability is necessary for
the isolated FUSE fixture, not a recommended production-container policy.
If mandatory dependencies or cached modules are absent, the preflight fails
rather than using external networking. Use a fresh output directory and
container name for a new attempt; retain prior failures.

## Run on a native Linux VPS

Prepare a Linux amd64 bundle from the same Git snapshot using the cached
builder above. Replace the command after the image name with the following.

```sh
sh -ec '
  mkdir /src && tar -xf /artifacts/source.tar -C /src
  cd /src/integrations/chunkfuse
  export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local CGO_ENABLED=1
  go version > /artifacts/go-version.txt
  go vet . > /artifacts/vet.log 2>&1
  go build -trimpath -o /artifacts/owner .
  go test -race -trimpath -c -o /artifacts/chunkfuse.test .
  cp testdata/vps_kernel_preflight.sh /artifacts/
  cd /artifacts
  go version -m owner > owner-build-info.txt
  go version -m chunkfuse.test > test-build-info.txt
  sha256sum owner chunkfuse.test vps_kernel_preflight.sh > SHA256SUMS
'
```

Transfer the two executables, the runner and `SHA256SUMS` over SSH to a
fresh root-owned directory with mode `0700` on the VPS data filesystem.
Verify the transferred hashes there. On Ubuntu 24.04 the runtime tools
come from the `transmission-cli` and `fuse3` packages. The VPS uses the
prebuilt executables directly.

Run the unit as root for the isolated FUSE fixtures. In the example,
`$bundle` is the fresh absolute directory and the preflight has one vCPU.
Choose a fresh unit name for another run. Adapt the hidden paths to the
deployed credential, configuration, executable and mount paths.

```sh
cd "$bundle"
sha256sum -c SHA256SUMS
chmod 0700 owner chunkfuse.test vps_kernel_preflight.sh
systemd-run --wait --collect --pipe --unit=sberdav-kernel-preflight \
  -p PrivateNetwork=yes -p PrivateMounts=yes -p PrivateTmp=yes \
  -p ProtectHome=yes -p CPUQuota=100% -p MemoryMax=2G -p MemorySwapMax=0 \
  -p RuntimeMaxSec=15min -p TemporaryFileSystem=/mnt:ro \
  -p 'InaccessiblePaths=/run/sberdav-credentials /etc/sberdav /opt/sberdav' \
  /bin/sh "$bundle/vps_kernel_preflight.sh" --native "$bundle" 1
```

For the two-vCPU profile use `CPUQuota=200%` and pass `2` as the last
argument. The runner reads the effective settings from the unit's cgroup
and writes evidence to `$bundle/kernel-preflight`. Test files live under
that directory on the data filesystem.

## Required evidence

The runner checks cgroup v2 limits, loopback-only networking and absence of
SberDisk environment configuration. The Docker run builds the Linux CLI and
runs vet. The native run verifies the prebuilt bundle. Both test:

- stock Transmission SIGKILL/restart and cold SHA;
- GC and permanent-purge pending fences permitting only read-only kernel mounts;
- cold completion binding without a completion worker;
- stock single/multifile ordinary completion through SDK TLS emulator;
- owned purge worker and cold finals.

Each mandatory test must explicitly report PASS (a skipped mandatory test is
not acceptance). The last record must be `OFFLINE_VPS_KERNEL_PREFLIGHT_PASS`.
Check exit code 0 from Docker or the transient unit, six lines in
`kernel-preflight/required.tsv`, and the recorded cgroup memory events.
For Docker, also confirm `OOMKilled=false`.
The runner checks OOM event counters, records the peak, and deliberately
does not turn cache pressure into a claim of unlimited headroom.

The remaining real SberDisk 1 GiB, real cleanup and actual VPS/credentials/
systemd acceptance are independent gates. The experimental writable
ChunkFUSE path is not equivalent to production RW rclone/WebDAV support.

## 2026-11-24 verified reference run

Immutable source `193032d`, archive SHA-256
`8b4d942aa7a9ed7c447508025e60b256a5be9875e46885ca2bbdd0a8d5b542fc`.
The new runner was copied separately into the evidence directory and its
SHA-256 matched the tracked script:
`ea6b2303c8e8580d36c2876a2037d66c7796f01a99b9ba127eeb1dda8f9c8698`.

The network-isolated Docker run used Go 1.26.10 linux/amd64,
2 vCPU and 2 GiB. All six required top-level tests passed under
Race Detector; inspection of the logs found no skipped tests.
The runner also built and vetted the CLI.

| Required test | Time, seconds |
| --- | ---: |
| Stock Transmission SIGKILL and resume | 28.44 |
| GC pending fence kernel RO | 0.32 |
| Purge pending fence kernel RO | 3.32 |
| Cold completion binding without worker | 0.25 |
| Stock single and multifile automatic completion | 10.12 |
| Owner purge worker, kernel mount and cold finals | 4.54 |

Both single-file and multifile automatic completion emitted explicit
open-FD read and write-EROFS success markers. The restarted Transmission
reused ten pieces and verified its complete 8388608-byte file.
The entire container ran about 64 seconds and exited 0, OOMKilled=false.

Cgroup peak: 296480768 bytes. Final low/high/max/oom/oom_kill/
oom_group_kill counters all zero. The separate negative tests refused
an unexpected SBERDISK environment setting and a one-CPU limit.

Artifacts retained under `dist/193032d-vps-kernel-regression/`:

| Artifact | SHA-256 |
| --- | --- |
| kernel-preflight/owner | bd2f3d2701fb7bd89e5cce504212fc48c9ee7f18f3b911fe2ad94bff229c6875 |
| kernel-preflight/required.tsv | 93ba48e78df9b1a096dc136e88fc9c7886dd3a8a80cfef1bf89dfe1abf5faba8 |
| kernel-preflight/memory-peak.txt | 81e8518edc98772cfc33313b7b889a6e2beff75fefc2a542840e056a4e971b48 |
| kernel-preflight/memory-after.txt | 28fe05a1d7b8467a03fb54454f7b6a130fab752864d0454f5f6c4a4b6ce307f2 |
| kernel-preflight/status.txt | efa70f345ecdcc193d9dc4ee203df4d665c3354612b5c0134cb1fd7e1637ea26 |

This reference run is on the development machine's Linux Docker kernel,
not the target VPS. It does not replace the larger endurance run,
real-provider tests, production service deployment or live quota evidence.

## 2026-11-27 — native Ubuntu 24.04 VPS checkpoint

The VPS has one vCPU and 4 GB of RAM. Linux reports 4102388 KiB in
`MemTotal`. The six required race tests passed under a transient systemd
unit capped at one vCPU and 2 GiB, with swap disabled and work files on ext4.
They exercised the native kernel with stock Transmission 4.0.5 and the
loopback fixture. The cgroup peak was 138522624 bytes, with zero memory
limit and OOM events. The same runner passed all six tests under the
existing two-vCPU Docker profile. The Docker peak of 614912000 bytes
includes compilation.

On the VPS, a two-vCPU request against a one-vCPU quota and a run with the
host network were both rejected before any test started. The test unit
could not see the mounted account, its config or its token. The existing
read-only service stayed active at the same PID with zero restarts.

The bundle was built using Go 1.26.10 from `cddf370`; the updated runner
was copied separately and verified against the workspace file. Linux
ChunkFUSE vet and CLI build passed.

| Evidence | SHA-256 |
| --- | --- |
| Source archive | `97ed278b1fe84826b9aff4b7fc75da92169888ee2aa74e3a2317694530902a1e` |
| Owner CLI | `5bcc7af2070138a353eaa25f738dc82083e03d61ab0f8079d5aabc907aaad533` |
| Race suite | `769654a880e414cabc7023e7d50997e251cac2977494f6e6754542797341f58f` |
| Runner | `0e9bfe29758d47ad400bb7600659ea8f6df335ddfe553aa244dcd1db847b1bc0` |
| VPS `required.tsv` | `93ba48e78df9b1a096dc136e88fc9c7886dd3a8a80cfef1bf89dfe1abf5faba8` |
| VPS `memory-after.txt` | `28fe05a1d7b8467a03fb54454f7b6a130fab752864d0454f5f6c4a4b6ce307f2` |

The VPS live read-only rclone checkpoint is recorded separately in the
[release audit](RELEASE_STATUS.md). The live publication result follows.

## 2026-12-06 — focused fragmented-staging regressions on the native VPS

The committed `b350c64` test change marks the fragmented-staging fixtures as
Linux-only. The volume uses the Linux exclusive-lock implementation; the
Windows fallback intentionally refuses to open it. This prevents those Linux
fixtures from being reported as Windows product failures while keeping them
active on the target platform.

A `linux/amd64`, `CGO_ENABLED=0` test binary built from that commit had SHA-256
`82e821b00ac78e10dba79b8f94faaaebbe7293b36025da0ee0136a713285b4b8`. On the
VPS, three fragmented-stage tests and the `TestStage` regression family passed
in two transient systemd units. Each unit used `PrivateNetwork`, a private
mount namespace, hidden `/mnt` and credential/config paths, one CPU, a 2 GiB
memory cap and no swap. Both returned exit status zero; the highest reported
unit memory peak was 1.1 MiB. The production read-only mount remained active
at PID 2123201 with zero restarts.

These were focused non-race tests against local temporary files. They made no
SberDisk API calls and do not replace the full ChunkFS race suite or sustained
provider workload acceptance. The matching test binary was removed from the
VPS after the run.

The same commit's complete `pkg/chunkfs` and `pkg/sberdisk` Go test binaries
were then run in separate units with the same network, credential, mount,
CPU, memory and swap isolation. They returned PASS in 2m17s and 1m00s. Their
SHA-256 values were `82e821b00ac78e10dba79b8f94faaaebbe7293b36025da0ee0136a713285b4b8`
and `a0fa0a3946f1648e52c13f11878440c5979d688e6982d4136a636981e572acf6`.
They were built with Go 1.27.4 for `linux/amd64` and `CGO_ENABLED=0`; therefore
these runs do not claim race-detector coverage. The SDK suite printed its
expected loopback TLS negative-control diagnostics and still returned PASS.
Both binaries were removed. The production read-only service remained active
at PID 2123201 with zero restarts.

## 2026-12-06 — ordinary-layout stock kernel tests on the native VPS

The Linux `integrations/chunkfuse` test binary and matching production owner
were built from `b350c64` with Go 1.27.4, `linux/amd64` and
`CGO_ENABLED=0`. Their SHA-256 values were
`d994f5d6201a12dc617ab2c3bb2f3fd1cc4da95f2c7a8ff07aa4c1666e231f54` and
`a46cd081ef400c7ee86a69d12a50470a53ac6164fadfbc4e65273e16eb37f596`.
The matching owner was explicitly supplied to the test harness because Go is
not installed on the VPS.

Three separate transient systemd units ran under `PrivateNetwork`, private
mount namespace and `/tmp`, hidden `/mnt` and credential/config paths, one CPU,
2 GiB memory, no swap and a 20-minute deadline. All passed:

- `TestOrdinaryStockSDKKernelAutomaticLifecycle` — 11.284 s;
- `TestOrdinaryStockSDKKernelLateChunkVisibility` — 23.918 s;
- `TestOrdinaryStockSDKKernelSignedChunkReset` — 11.347 s.

Each exercised stock Transmission, ordinary single-file and multifile
publication, emulator-owned source cleanup, cold RO reads and EROFS. The
fault cases verified delayed source visibility and a reset signed GET without
replaying mutations. This is kernel/FUSE and loopback-emulator evidence, not
real SberDisk API acceptance. The binaries were removed after the runs. The
production read-only service remained active at PID 2123201 with zero
restarts. The runs used non-race binaries and do not claim race-detector
coverage.

## Native live publication fixture

The Linux integration suite includes
`TestOrdinaryStockRealRetainedPreparation`. It runs the production
ChunkFUSE CLI with stock Transmission, publishes one single-file torrent
and one multifile torrent, and independently checks all three finals,
the retained source receipts and a cold read-only FUSE mount.

Build a matched owner and test executable from one reviewed source tree
with `go build -trimpath` and `go test -trimpath -c`. The live test
requires `SBERDISK_COMPLETION_CLI` to name that owner and a fresh
`SBERDISK_ORDINARY_STOCK_ROOT` named
`/_go_sberdisk_rwtest_v135ordinary_<16 lowercase hex digits>`.
Set `SBERDISK_LIVE_ORDINARY_STOCK_PREPARE=1` and
`SBERDISK_APPROVE_LIVE_WRITES=1` to run this specific test. Leave cleanup
and purge opt-ins unset. The fixture caps cumulative application payload
at 20,000,000 bytes and retains its receipts and ledger under
`ordinary-stock/`.

For a native service, set `SBERDISK_ORDINARY_STOCK_PARENT` to a fresh
private directory on the VPS data disk and
`SBERDISK_ORDINARY_STOCK_TOKEN` to the existing private file on tmpfs
outside that directory. Run as the mount service user under a separate
transient unit and mount namespace. Limit CPU, memory and runtime, hide
the deployed mount and its rclone configuration, and expose the
credential directory read-only inside the test unit. This fixture
requires outbound access to the verified SberDisk HTTPS endpoints.
Retain the test directory and its checks if the fixture stops early.

### 2026-11-27 live result

The production owner built from `d16843d` and the native test fixture
passed on the one-vCPU VPS in 60.71s. The separate `sberdav` service
had a 2 GiB cgroup memory limit. Its ext4 state and SDK journals were
private. The test read the existing tmpfs credential through a
read-only view and used verified TLS. The transient service peaked at
20688896 bytes with no memory-limit or OOM events.

Stock Transmission completed two jobs and published three ordinary
files totalling 184021 bytes. The test verified the original open file
descriptor, the two dry-run source plans, complete final bytes through
a nil-writer SDK, and a cold kernel FUSE mount with `EROFS`. All four
65536-byte source objects and their receipts remain present. SDK
pending uploads and cleanup transactions were zero. The carried
test ledger ended at 1784660 of 20000000 bytes and 48 operations.

A separate read-only rclone process matched the exact ordinary tree,
all three provider IDs, sizes and full SHA-256 values against the
original seeds and plans, then removed its temporary ext4 copies.
The read reserved another 184021 bytes separately. The ledger and
native report stayed byte-identical. The transient writer and cold
owner exited, the test mount was absent, and the deployed read-only
service kept the same PID with zero restarts.

The fixture change also passed the retained and full-lifecycle race
tests in the loopback Docker setup. The retained loopback test ran
under the same unprivileged VPS account in 10.11s. The live publication
run retained its sources for the later GC and quota checks below.

| Evidence | SHA-256 |
| --- | --- |
| Owner CLI | `bbce0921efa934997ab0976a31ad86edb376f07a811ae5d7c17343f9f3b8a3a3` |
| Native test executable | `6a4489dbd9c624cb0163c2a244952041b2d33841a0728236baff75114bd3195b` |
| Native terminal log | `817dc6e1bfc25e09440f408404c33a0bfd5f482fdb84c81dc35eba5fef23242d` |
| Native retained-source report | `b5abe7fae83ec4f783410c8ac464a29b60e4fc25733314642561f8a3066dd04a` |

### 2026-11-27 live source reclamation

Two bounded GC passes on the same VPS soft-deleted the four original
65536-byte source objects. Each pass confirmed exactly two POSTs in its
durable receipt. The second plan was refreshed after the first commit
and matched the original provider IDs, keys, sizes, SHA-256 values and
selected manifests before execution. A separate GET-only whole-list
review matched all four original IDs in Trash, zero retained source
references and all three original final IDs and digests.

An independent final-only cold mount read all 184021 bytes and returned
`EROFS` on all three write opens. The same owner exited successfully and
the mount was absent. The cold service used 13361152 bytes at peak with
zero OOM events. The same ledger reached 3474145 of 20000000 bytes in
127 operations.

The private Trash review has SHA-256
`fef995b2d8d8b168db9dff99af28ef6b37f3b2676f8724c0b6edce7d8d9b75bf`.
Automatic review initially declined permanent purge and requested
consent for this scope. After explicit approval, the same VPS owner
confirmed four address-specific purge POSTs. Provider used quota fell
and available quota rose by exactly 262144 bytes. A separate nil-writer
recovery verified the absence of the four original IDs and rechecked
all final identities and content. The plan has been consumed.

One more cold final-only FUSE mount matched every byte and all three
`EROFS` guards. The state, queue and SDK records matched their
pre-mount digest with the transfer ledger excluded. The cumulative
ledger reached 4210229 of 20000000 bytes and 170 operations. The same
owner exited and unmounted, with a service peak of 13406208 bytes and
zero OOM events. This closes the small fixture's VPS cleanup and quota
check. The large-file and sustained-load checks remain open.

## Native shared-staging endurance profile

`vps_kernel_preflight.sh --native-endurance BUNDLE 1` runs the 608 MiB
two-Transmission fixture as a separate loopback-only profile. Use a
fresh private bundle on ext4 containing the checksum-pinned `owner`,
`chunkfuse.test` and runner. The transient service needs `/dev/fuse`,
`PrivateNetwork=yes`, `CPUQuota=100%`, `MemoryMax=2G`,
`MemorySwapMax=0` and a runtime limit above 80 minutes. The existing
six-case `--native` profile retains its own output directory.

The two stock clients share a 32 MiB staged-payload ceiling and a 48 MiB
sampled allocation guard. The fixture requires overlap, independent
verification of both complete finals and their sources, six cold ranges
and `EROFS`. All test data belongs to the local offline store. The
runner records cgroup memory peak and events in `shared-staging-endurance/`.
A failing test retains its private workspace for inspection.

Use `scripts/audit_completed_large_tiers.py --native-endurance ACTION TERMINAL`
with the saved plan and complete controller transcript to verify the
two fixture hashes, overlap, staging limits and cgroup OOM evidence.

The full local ChunkFUSE race run pinned to `e023ecb` passed in 1191.504s
with 253 top-level passes and 88 gated skips, followed by vet and CLI
build. It used a network-isolated Docker container with real `/dev/fuse`,
2 vCPU and 2 GiB. The retained race log has SHA-256
`f249038f0d96cd7fb0d7c5e8ddcdace76f38e1ed5fe1e5ad9ff903ff69d009e`.

## Native large-file fixture

The same prebuilt owner and Linux test executable can run
`TestLargeOrdinaryStockKernelOffline` in a loopback-only transient
service. Point `SBERDISK_LARGE_STOCK_ARTIFACT_PARENT` at a private ext4
directory to place the test files on the data disk. The fixture uses
stock Transmission and a generated webseed, publishes a 117440549-byte
file, verifies the full final and its source objects, then checks three
cold kernel ranges and `EROFS`.

`TestLargeOrdinaryStockRealProvider` runs this tier against SberDisk.
It uses `SBERDISK_LIVE_LARGE_ORDINARY_STOCK=1`,
`SBERDISK_APPROVE_LIVE_WRITES=1` and
`SBERDISK_LIVE_TEST_ROOT=/_go_sberdisk_rwtest_v137large_<16 lowercase hex digits>`.
For a native run, pass both `SBERDISK_LARGE_STOCK_PARENT` and
`SBERDISK_LARGE_STOCK_TOKEN` with the same private-directory and tmpfs
rules as the small fixture. The fresh `large-ordinary/` child holds the
original receipts and the 2 GB cumulative ledger. The test records the
peak for its own cgroup v2 service and retains all sources.

The native 112 MiB loopback test passed under race in 152.71s with
53 source proofs, the full final SHA-256 and three cold ranges. The
same one-vCPU, 2 GiB unit also passed the small full-lifecycle race
test. It peaked at 405499904 bytes with zero memory-limit and OOM
events. The large case's sampled namespace allocation peaked at
16904192 bytes on ext4.

### 2026-11-27 live 112 MiB result

The native live fixture passed in 402.05s on the same one-vCPU VPS
with a 2 GiB service limit. Stock Transmission, the production owner
and the real SberDisk backend completed 117440549 bytes. The
independent final and source review matched all 53 source objects
and the full final SHA-256. Three cold FUSE ranges and `EROFS`
passed. The test mount was absent at exit and the existing
`sberdav-mount.service` kept the same PID.

The service peaked at 173314048 bytes, with zero memory-limit and OOM
events. The sampled namespace allocation peaked at 16908288 bytes.
Used quota grew by 228589605 bytes, the sum of the final and its
53 retained 2 MiB source objects. The ledger reached 1019314287 of
2000000000 reserved bytes in 434 operations. SDK pending uploads
were zero.

A separate copy through the installed rclone plugin matched the
same provider ID, size and SHA-256
`22283f48d8bb71fd4b8abe38e53ac0a0fb916c81248a908631dc60889994a4e0`.
The observer reserved 117440549 bytes separately, removed its temporary
copy and left the native ledger byte-identical. The native runner and
observer log hashes are
`9419bb22ac6d5b758b63bb81d2b1276d0d5351c51b9efbadb1883908a26b13e1`
and `d44c0b23113cf121d67724e441071fcbe34cfbdc10f2a85e3bcfa1e678b3bd59`.

### 2026-11-27 live 256 MiB result

The native 256 MiB run passed in 2213.50s from a fresh SberDisk scope
on the same one-vCPU VPS with a 2 GiB service limit. Transmission
and the production ChunkFUSE owner published 268435419 bytes.
The independent SDK review matched the full SHA-256 and all 253
source objects. Three cold kernel FUSE reads and `EROFS` passed.
The test service exited zero and the temporary mount was absent.
The installed read-only mount reported its original PID and zero
restarts.

The service peaked at 194596864 bytes, with zero memory-limit and
OOM events. Sampled namespace allocation peaked at 34156544 bytes.
Observed used quota rose by 799014875 bytes, equal to the final
and the 253 retained 2 MiB source objects. The cumulative ledger
reached 3456204689 of 6000000000 bytes in 1846 operations.
The final SHA-256 is
`7e4872f51f25cc8c0e7827e621453da477a281386fd56a80073c8dccc79d5775`.

The saved plan and terminal logs can be checked locally with
`scripts/audit_completed_large_tiers.py --native-live ACTION TERMINAL`.
It checks the supported profile, completion and cleanup markers,
full-checksum result, memory, quota and payload consistency. The
output includes the hashes of both files for comparison with the
retained evidence. It makes no requests to the provider.

| Evidence | SHA-256 |
| --- | --- |
| 256 MiB action | `c954a87b58d33720d72bd990f1440f198c7b794af4b01e6f3727b533d5235113` |
| 256 MiB terminal | `eb20b7e8007d86b395c1d141c1941643662d5d76dd2606902daa4940ccb21e9b` |
| 256 MiB rclone readback | `d86a896a8f205554c642289cc8c99becf03ae17c8a136f5f1c4f7c60bb83db41` |

The installed rclone host and plugin separately checked the final's
provider ID and copied and hashed all 268435419 bytes. The hash
matched the SDK proof. The observer reserved the full file size
separately, left the owner's ledger byte-identical and discarded its
temporary ext4 copy. The installed mount remained active at its
original PID with zero restarts.

### 2026-11-28 stopped native 512 MiB run

The separate fresh 512 MiB actor on `ffb6a2e` stopped at 85.9%.
Transmission repeatedly received FUSE write EIO after timeouts. While
the owner was active, one 2 MiB Volume intent and one SDK pending
marker without source SHA were visible. After verifying the test's
cgroup, exact Transmission PID, mount argument and metainfo path, the
controller sent SIGTERM to that one client. The test exited 1 in
3502.61s, unmounted and recorded zero OOM events. The installed `ro`
mount stayed at its original PID and zero restarts.

The final checkpoint contains neither pending marker. An offline audit
matched all 432 ownership receipts against 214 current and 218 retired
objects and hashed all 676 staged records, covering 67106097 bytes.
It verified the saved Transmission resume and torrent artifacts. The
registered job has no seal or final. The final ledger remains 2290089984
of 12000000000 bytes in 1092 operations. The service memory peak was
216072192 bytes. The original actor remains failed. A separate retained
continuation can use the exact saved state and original spend.

| Evidence | SHA-256 |
| --- | --- |
| Terminal transcript | `2748618e54a74c71178c9d963c8eb6544f5517f4ba2f2c5bfc6c4d8fdcacf6ef` |
| Controlled stock stop | `90f9f3fd6fd5e0da9f4037a3147c33544920741569d21c0c4b2a7f0382de419c` |
| Stopped state audit | `dc4c3f01f3a8094e2472ecf1d7acaa526aee6e66399e648e054f5dadbe2e1da7` |
| Inventory of 1127 retained files | `71e88cc3fa38fbe14e8b798f0f180ddab7a7cd5fef628b58c69a8f3a68c457da` |

A separate private ext4 working copy matched all 1127 files and
68814549 bytes before the continuation. The first continuation advanced
the copy to 100% but blocked publication on torrent piece 745; no final
or pending SDK marker was created. A separate GET-only pre-resume audit
of the untouched original checkpoint then stopped at piece 57, offset
14942208. The torrent piece SHA matches the deterministic seed; manifest
block 7 SHA-256 differs from the expected seed block. The original
saved Transmission resume later showed all sixteen blocks of piece 57
missing; that partial-file mismatch does not prove corruption of received
data. The later post-completion piece 745 mismatch remains unresolved. The
original manifest, job and binding still match their checkpoint hashes. The only
durable change was the cumulative read ledger, now 2306867200 of 12 GB
and 1100 operations. Both actors remain preserved and must not be resumed.
No upload, retry, cleanup, GC or purge occurred. The copy proof hash is
`10393ed348f4241fabb48aa1abd2817933e4ef3e0af9b93fe37155af2f69e1a8`.

The older owner log identifies a write timeout. Its stage remains
unproved. Commit `29d3509` now emits `upload_preflight` when the SDK
explicitly reports that it never dispatched an upload POST. A race
regression checks the FUSE error, redaction and precedence of quarantine.

### 2026-11-27 — native VPS 608 MiB offline two-stock endurance

The sealed `e023ecb` profile passed
`TestOrdinaryStockEnduranceSharedStagingOnNativeExt4` in 1908.99s on
the one-vCPU / 4 GiB VPS, under a 2 GiB service cap with swap disabled.
Two stock Transmission clients published 637534196 bytes through a
shared 32 MiB staging ceiling. The test verified 1280 source references,
the exact SHA of both final files, six cold kernel ranges, `EROFS`, and
released the loop and ext4 mount. systemd exited 0 with no restart or
OOM; the read-only rclone mount remained active.

The cgroup peak reached 2147483648 bytes and `memory.events max` reached
917 while `oom`, `oom_kill`, and `oom_group_kill` remained zero. The
correctness fixture passed, but hitting the memory cap is a resource
pressure signal and does not establish production memory headroom.
Final SHA-256 values were `188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11`
and `3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f`.

The native 512 MiB live actor remains failed at 85.9%. The separate
continuation reached 100% but was blocked at a torrent piece mismatch;
its carried ledger ended at 3642753024 of 12 GB and 1737 operations.
The untouched original checkpoint was then audited read-only and exposed
the earlier piece 57 mismatch. Do not replay either consumed actor. The
plans and logs are retained under `dist/retained-stock-f3e7bfb/`.

### 2026-11-28 fresh 512 MiB actor and exact pending GET

The fresh actor on committed `3cf63aa` used a distinct root and one-use
state. It stopped at 56.9% after repeated FUSE write EIO. The first owner
failure was `http=500 uncertain=true stage=multipart cause=http`;
later rejected requests logged only `http=0 uncertain=true stage=provider
cause=transport` because they received a bare pending error. Do not
restart or repeat its upload. The root is
`/_go_sberdisk_rwtest_v145large_ee9a0999fa1747f1` and the retained state is
`/var/lib/sberdav-v1-large-fresh512-ee9a0999fa1747f1/large-ordinary/`.
The job remains registered with zero attempts, no final, 158 committed
blocks and one pending 2 MiB block at index 60. Its SDK marker is version 2,
size 2097152, and SHA-256
`bcdb28e132582ed94ca166c89557293a1fc53b14a0eb8dc98756bd6073467580`.

A separately built nil-writer audit used the existing cumulative ledger and
made one exact-key metadata lookup. The provider returned 404; no
payload was downloaded and no mutation was made. This proves there is no
completed object at that key, but it does not identify whether the earlier
multipart POST applied despite its HTTP 500 response. Preserve the uncertainty and marker;
never retry the POST or resume Transmission. The read reservation advanced
the ledger from 1038090240 bytes / 495 operations to 1040187392 bytes / 496
operations (the ledger conservatively reserves a full 2 MiB even on 404).
Manifest SHA
`6fa5f8e87e3c294aab7d9c66a8f0f94e8ff2e5a590a4afd80869b6c6f990b324`,
tree, binding, job and pending marker remained byte-identical. The test
mount is absent, the service remains failed, and `/mnt/sberdisk` remains
read-only. The failed service exited 1 with a 211095552-byte memory peak and
no OOM event. The audit took 1.30s. Evidence and pinned plan are in ignored
`dist/vps512fresh-ee9a0999fa1747f1/`.

The first audit binary stopped before network access because it expected SDK
marker version 3; the actual durable marker is v2. That preflight consumed no
ledger or provider request. The corrected one-use audit had its exact binary
SHA checked before transfer and execution. No live retry of the 404 was made.

### 2026-11-28 original failure retained across kernel write rejections

Reading the beginning of the retained owner log established HTTP 500 from
multipart upload as the original failure. The subsequent bare `ErrPending`
results hid that cause in later log lines. The Volume now retains the first
block failure in memory for rejected write/fsync calls and clears it after
successful GET recovery. It never serializes the error or infers it after
restart. The quarantine and no-replay contract remain enforced.

`TestKernelFUSEPendingWritesPreserveOriginalHTTPFailure` passed with race
on the native 1-vCPU VPS in 0.03s. Three real kernel writes returned EIO,
all reported sanitized `http=500 stage=multipart`, the fake Store received
exactly one Put, and the pending manifest stayed identical. No provider
requests or credentials were used. The private mount service exited 0 in
1.083s with swap disabled. Binary SHA-256:
`4116059cc2115c5f357fa538d7829b294b4a1ffe980b4c000e98d75dd41f8ec4`.
Full ChunkFS race passed in 52.921s; the focused diagnostic race and both
package/module vet checks passed. Initial offline fixtures failed before
mount on an unsupported mock type and then on a test-only unsynchronized
log buffer; both were corrected before the successful native run. The
original live actor stays failed with the same pending marker and ledger.

### 2026-11-28 predecessor proof for local pending rewrite rotation

The exact saved manifest SHA still matches
`6fa5f8e87e3c294aab7d9c66a8f0f94e8ff2e5a590a4afd80869b6c6f990b324`.
Pending block 60 has a committed predecessor and twelve staged records
whose union has gaps. The existing local-only staging proof cannot rotate
that rewrite. The new explicit `-pending-block-predecessor` proof checks a
private full block against that predecessor's manifest SHA, overlays every
record in original order, and requires the pending intent SHA. Plan/apply
bind predecessor key/SHA and proof path. No Store call or cumulative ledger
change is allowed during proof or rotation. The old SDK marker and unknown
intent stay retained and cleanup remains blocked.

Native VPS race passed with networking disabled, 1 vCPU, 1 GiB RAM and no
swap: three core rotation tests (0.12s / 0.06s / 0.05s) and the proof-file
guard (0.00s). Both systemd services exited 0. The rewrite test covers
overlapping writes over predecessor gaps, two independently unknown but
applied uploads, corrupt/missing/stale predecessor refusal, two local
rotations with exact spend/attempt preservation, distinct new keys, full
bytes after restart and retention of the old predecessor and unknown keys.
The CLI guard rejects symlinks, public permissions and wrong file sizes.
Initial transient units exited 203 before executing tests because
`PrivateTmp=yes` hid the binaries under `/var/tmp`; corrected units kept
`PrivateNetwork=yes` and passed.

| Race binary | SHA-256 |
| --- | --- |
| ChunkFS | `3d0ab49eca94e0621b6f4906d1407230b57968e61f5df358c93880e352e66433` |
| ChunkFUSE | `a922f05ba9c1a93fced926e8abab6241f46ad4fd0080db664e9dae83c70a9dc4` |

Full ChunkFS race passed in 63.360s; focused core/CLI race, vet and the
Linux owner build passed. These are offline acceptance results. No actual
predecessor download, rotation of the original state, cloud mutation or
resumption of the failed VPS actor occurred in this block.

### 2026-11-28 real predecessor GET and copied-state CLI rotation

The separate nil-writer `TestFresh512ExactPredecessorGETOnlyProof` passed
in 4.31s with verified TLS. The exact predecessor key from block 60's
manifest matched original SDK receipt ID 1512979424 and size 2097152 before
and after the full read. Its SHA-256 was
`5249394f612471bb8a19bbe62c3779b724161c9ee8c4548e9822ed80f5b7c615`.
Manifest, tree, binding, job, pending marker and original receipt hashes
stayed exact. One conservative block reservation advanced the existing
ledger from 1040187392 / 496 operations to 1042284544 / 497 operations of
12 GB. The observer created no writer and made no mutation request.
The private predecessor proof was synced before later use.

An independent local review copied state, queue and SDK journal and verified
all 945 files. A private mount namespace temporarily exposed only the copy
at the original absolute paths to preserve queue/namespace binding. With
`PrivateNetwork=yes`, production CLI `b83cf30` planned and applied the local
rotation using the exact downloaded predecessor. Plan SHA-256:
`b4cb7abe6651b4337b80cef32f65bda3f0cc6df5c09158f9dd20f10776720db5`.
It reconstructed the exact pending SHA from twelve staged records with
gaps, kept the old marker/intent unresolved and reserved generation 2943.
Only the copied manifest changed, to raw SHA
`65ca79cd8468b7edd5a42d1bdc9787984df98ec0944e85b8863047560c0a3988`.
Its predecessor, records, current/retired references, queue, SDK journal
and cumulative ledger remained exact. Consumed-plan apply was refused.
After unmount all 945 original files matched the pre-copy inventory. The
unit exited 0 in 2.777s. No upload, cleanup, FUSE client mount, writer or
Transmission restart occurred.

The first review stopped after planning, before apply, because the script
compared a raw file SHA with the plan's canonical JSON digest. The pinned
raw file hash is `6fa5f8e87e3c294aab7d9c66a8f0f94e8ff2e5a590a4afd80869b6c6f990b324`;
its Go JSON encoding with newline hashes to
`cbba54bd56e5586db007decd42e1db972386239a216ec7277f1461dcdfc5c8f9`.
A separate new copy with the corrected check passed. The first review is
retained; no GET was repeated. Private plans/results are in ignored
`dist/vps512fresh-ee9a0999fa1747f1/`. Live continuation and uninterrupted
512 MiB acceptance remain open.

### 2026-11-28 correction: missing blocks are not corrupt received data

The exact original resume still hashes to
`8704deead47a2bc9be31ec6a1c2fe3ed40b59bf5b18920a9c757f3282fb3fa95`.
Independent local decoding and the new Go parser both found 28175 received
16-KiB blocks and 4593 missing blocks. All sixteen blocks in piece 57 are
missing, even though the checked-piece mask says it was checked. Therefore
the earlier piece 57 mismatch cannot establish corruption of received data.
Its observation is retained; the earlier corruption conclusion is withdrawn.
The separate post-completion piece 745 failure remains unresolved.

The parser follows the installed Transmission 4.0.5
[resume schema](https://github.com/transmission/transmission/blob/4.0.5/libtransmission/resume.cc),
[bitfield ordering and short-mask behavior](https://github.com/transmission/transmission/blob/4.0.5/libtransmission/bitfield.h),
and [16-KiB block size](https://github.com/transmission/transmission/blob/4.0.5/libtransmission/block-info.h).
It requires bounded canonical bencoding and a received-block field, accepts
`all`, `none`, empty and trimmed false-tail masks, and rejects duplicate,
oversized, malformed and out-of-range claims. The pre-resume fixture gate
verifies every received block against the original seed, independently
checks all seed piece hashes against the original torrent, and counts
missing blocks without demanding completed-file bytes. The post-completion
full-file verification remains strict. Audit reservations still carry
forward without reset; the audit creates no SDK writer.

With networking disabled, native one-vCPU VPS race passed the partial kernel
FUSE audit in 0.08s and the negative claimed-corruption audit in 0.02s.
The kernel file contains sparse missing ranges and a partial final block;
only two claimed blocks are verified, all seven missing blocks are counted,
and writes return EROFS. The private mount unit exited 0 in 1.175s. A separate
read-only pinned-resume test passed at 0.00s and its unit exited 0 in 1.061s.
The existing production mount stayed read-only. No provider request, ledger
reservation or writer resume occurred during these checks. Binary SHA:
`c0cf26ee8d32b4427f2a7bc306e1202ffa77a75f189a117f9ca9b44e310054ce`.
Focused parser/helper race, vet of both modules and Linux owner build passed.

### 2026-11-28 received-block cloud audit result

The one-use nil-writer `sberdav-received-cloud-audit-54e6076` completed with
exit 1 in 380.18s. The corrected gate first stopped at received block 11920,
piece 745, offset 195297280. Unlike piece 57, this block is claimed received
in the exact saved Transmission resume. Source block 93 has no staged
records; its committed reference is generation 4311 with SHA-256
`1ff7c3bcda2db9b2156412f4c65d756e58abeb985c4e4805caa8ce50d986097f`.
The original manifest SHA is still
`46b10976a11930df8419cd0f612b667ff9171fbb249b9ffedf1953c568e9668f`.
Thus the received-claim mismatch at the same piece that later blocked
publication predates the continuation. This does not identify the original
I/O mechanism or prove the integrity of the unread remainder.

The audit reserved 94 exact block GETs / 197132288 bytes, carrying the
original ledger from 2306867200 / 1100 operations to 2503999488 / 1194
operations under the unchanged 12 GB ceiling. Cache statistics were 1336
hits, 94 misses and a 16 MiB capacity; network peak concurrency was one.
The unit is terminal with no OOM, a 236048384-byte peak and no swap. The
private FUSE mount exited. No POST, writer, Transmission process, GC or
purge was admitted. An independent read-only postcheck normalized only the
ledger's old inventory entry and reproduced the exact original inventory
SHA `71e88cc3fa38fbe14e8b798f0f180ddab7a7cd5fef628b58c69a8f3a68c457da`:
all 1127 checkpoint files except the ledger remain exact.

The prior copy in the same cloud scope retains a separate forked ledger of
3642753024 bytes / 1737 operations, sharing the initial prefix 2290089984
bytes / 1092 operations. The known joined spend is therefore 3856662528
bytes / 1839 operations. This is an accounting observation; neither old
ledger was changed. Future same-scope work must carry that joined spend,
not select the smaller branch. The copy's last sequence is 5315 versus
4569 in the original; replaying the original source generation range risks
already consumed names. Both actors remain retained; repair needs a new
bounded copy plan under the existing user authorization. No repair ran here.

Private evidence: `dist/retained-stock-f3e7bfb/received-block-terminal-54e6076.log`
SHA `d71bf6ef8faac2926f2bf978a91288a238bcbaaf379aa061aadb5a24e57de067`;
`post-received-audit-result.json` SHA
`ee9155c18ed95d713216deabcb44dd3436e7df92a14b226eb435a429586c1ff2`.

### 2026-11-28 stock disk verification control

Retained stock launches now explicitly request `transmission-cli --verify`.
The existing independent preflight remains mandatory and still rejects a
known mismatch; this flag does not bypass it. After a separately reviewed
repair plan, the stock client must hash actual disk data rather than trust
resume claims after an I/O error. The installed CLI's behavior matches the
[4.0.5 source](https://github.com/transmission/transmission/blob/4.0.5/cli/cli.cc).

An offline native VPS control used a real four-piece stock torrent with two
pieces marked received, all marked checked, and an unchanged saved mtime.
One received piece was corrupted on disk. Without the flag Transmission
reached its completion callback with the bad bytes still present (3.86s).
With the flag it repaired the bytes from the bounded loopback webseed and
the full 65536-byte file matched before callback release (3.02s). Both
callbacks were held before queue enqueue. The combined race test passed in
6.88s under a network-isolated one-vCPU / 1 GiB unit, which exited 0 in
7.951s. No SberDisk requests, credentials, writer or real-scope mutations
were involved. Focused retained helpers passed race in 1.036s; vet and the
Linux owner build passed. Binary SHA-256:
`3675a175ab1c63025f7861f4698d9ad0a59c31c280442720da5098a8480fdbca`.

This demonstrates the stale-resume hazard and the stock recheck behavior.
It does not repair or resume either retained real actor. A bounded repair
still needs an exact copy, joined spend and unused generations; healthy
fresh 512 MiB live acceptance and the original I/O cause remain open.

### 2026-11-28 exact repair fork preparation

`Volume.AdvanceGenerationFloor` rechecks the current and persisted canonical
manifest SHA under exclusive ownership and refuses pending/final state or
live streams. It changes only the sequence, retaining the exact content,
records and source refs. `TransferBudget.CarryForwardSpend` rechecks the
exact old ledger file and in-memory state under the ledger lock. Both spend
dimensions can only increase within the existing scope, byte ceiling and
technical operation cap. It cannot establish an external accounting proof;
the caller must bind the joined totals to its reviewed branch evidence.
Neither method calls the Store. Cancelled/stale/refund/replay attempts are
refused, and the changes survive reopen. The unknown-PUT guard remains
strict; generation advancement cannot clear uncertainty.

A new exact copy at `/var/lib/sberdav-v1-stock512-repair-aa6bd4c53b2b401e`
was prepared in a private mount namespace with networking disabled. Before
editing it, the review matched all 1127 source checkpoint files, both exact
manifest hashes and all 527 prior source refs to their SDK receipt path
digests, full SHA and size. No SDK pending marker exists in either actor.
The prior manifest's sequence is 5315 and highest referenced generation is
5311. A conservative floor of 5316 also excludes a possible Seq+1 name;
the next source key is generation 5317. Only the new copy's manifest and
ledger changed. Its scope and VolumeID stayed exact. Joined totals are
3856662528 bytes / 1839 operations, with the same 12 GB ceiling.

The actual Go preparation helper passed in 0.65s and the original
namespace/queue reopened locally in 0.64s with no API request. After
unmount, independent inventories proved both old actors unchanged. The
unit exited 0 in 6.650s. Two native core race tests passed in 0.19s / 0.01s;
focused root race, full ChunkFS race, both vet checks and Linux build passed.
Extra unknown-PUT and altered-ledger guards passed focused race in 1.156s.

| Evidence | SHA-256 |
| --- | --- |
| Preparation test binary | `7a8524262633e4c0a25b87c71618f20bc3f606aa40ddb57192aa230842b51185` |
| Copied manifest | `cf86cb0be0dcef7c65c52f36a7f7b03c7fec58d1ad6ce60d513908b98543c4c0` |
| Copied ledger | `39411863a20248a66729a7d4a24aedafe663c356f1733f92232f5c420574897e` |
| Retained-copy plan | `ab3fc4661abe7a4ae817f2f29606a7c0ce7aefda5adaff4b6bd9e5c91a8996c6` |

Private action/result/script are retained under
`dist/retained-stock-f3e7bfb/fork-*`. The plan admits no repair writer by
itself. The cloned checkpoint still contains the known received-data
mismatch; complete bounded repair review and a separate stock forced-verify
run remain open. No real cloud upload, deletion, purge or actor restart
occurred in this preparation.

### 2026-11-28 bounded stock full-verification repair started

After preparation, the new copy's original resume was archived verbatim in
`repair-verify-review/original.resume`. Only its `progress.blocks` and
`progress.pieces` fields were changed to `none`: all cached claims are now
explicitly untrusted. Destination, metainfo, mtimes, file bytes, manifest
and joined ledger remained intact. The old resume SHA is
`8704deead47a2bc9be31ec6a1c2fe3ed40b59bf5b18920a9c757f3282fb3fa95`;
the copy's invalidated-claims resume SHA is
`d338679f8d34902c875f0fd2ab98b78cf71c260ff3d590e9cef435e205f6cf87`.
The initial preparation plan is preserved. The new exact start plan SHA is
`4598c31a5f3d9cad3139401f04f800f093ee73996ceb0f804eb1b538c0f5055a`.

Service `sberdav-repair-stock-aa6bd4c53b2b401e` started once at 08:56:50 UTC.
It uses a private mount namespace and non-root `sberdav` actor, 1 vCPU,
2 GiB RAM, no swap and a 20040s runtime ceiling. The shared ledger starts
at 3856662528 bytes / 1839 operations under the unchanged 12 GB / 50000
operation cap. Local webseed payload is capped at 150 MiB. Only unused
source generations from 5317 onward may be created. No GC, delete, purge
or replay of an unknown POST is enabled; both old actors are retained.

The initial nil-writer gate correctly reported zero verified data bytes
because it had zero received claims. This is not a source-integrity PASS.
Stock then started with `forced_disk_verify=true`; its actual log reached
`Verifying local files (7.03%, 6.88% valid)` at the observed live checkpoint.
The existing `/mnt/sberdisk` mount stayed read-only. The test will only
accept repair after complete stock download/callback, strict full final
SHA and an independent real-provider final/source GET review plus cold RO.
No repair result is yet claimed. Its private action is
`dist/retained-stock-f3e7bfb/repair-verify-live-action.json`.

### 2026-11-28 immutable-source metadata presence canary

Source reads previously used `Find`, fetching every page of the source
folder even when the exact basename appeared on page one. `FindFirst`
uses fresh GETs and the existing strict presence pagination checks, stops
on an exact match and exhausts all pages for absence. ChunkFS uses it only
for immutable source lookup. Content SHA verification, original `Find`,
publication binding and mutation/cleanup preflights retain their contracts.

The separate unit `sberdav-find-first-42df3c51` exited 0 after a 3.20s
GET-only test. It pinned the prior manifest SHA and original SDK receipt,
then matched the source ID, size and name through both methods. Early
presence used one request; full-parent `Find` used six. All seven requests
were exact-parent `/files` GETs with verified TLS. No file payload was read,
no SDK writer was constructed, and the active repair ledger was untouched.
This is a metadata identity/count proof, not a new content SHA audit.
Its one-use private action is `dist/find-first-canary-42df3c51/action.json`;
test binary SHA is
`626a9e3b15d4554cd8743b9262cf52f8765732ef3107bab640f5561ec12f3554`.

Full SDK race passed in 39.109s and ChunkFS race in 58.971s. Focused
SDK/FUSE integration passed in 10.668s (the actual kernel test was gated
without `/dev/fuse` in that container); both package vets and FUSE vet passed.
The live repair keeps its original sealed build and is not restarted for
this optimization. At the observed checkpoint it was downloading at 90.7%,
with publication and independent final/source GET/cold RO acceptance pending.

The committed `c24b602` archive then passed all six mandatory kernel
FUSE/stock Transmission race checks through the offline preflight runner.
Go was 1.26.10; the container used two vCPUs / 2 GiB and no external network
or credentials. Cgroup peak was 653729792 bytes and all memory event
counters were zero. The separate full root-module race suite and vet also
passed. Both containers exited 0 with `OOMKilled=false`. Exact source tar
SHA is `5998d4310f718a7ac089d9f8ae2da184050e98ea805aeafa9609ff83045df22f`;
private logs are retained under `dist/kernel-preflight-c24b602/`.

### 2026-11-28 stock repair stopped on FUSE write timeouts

The repair completed stock forced disk verification and downloaded to 93.5%,
then logged repeated `operation=write cause=timeout` from 09:22:14 UTC.
Transmission paused after application EIO and remained in shutdown while
repeating a failed save each minute. A guarded termination checked the exact
PID, executable, cgroup, work path and process start time. The same stock
process exited after TERM without forced kill; the fixture failed in 1856.93s.
Service exit was 1 with no restart and a 178810880-byte cgroup memory peak.
Do not replay this consumed repair, upload or callback.

A local read-only audit proved all three test mountpoints absent and the
production `/mnt/sberdisk` still RO. All 1127 original checkpoint files match
their normalized inventory, all 432 original receipts are byte-identical,
and the prior actor's manifest/ledger stay exact. The repair has 224 current
and 262 retired sources, with 486 matching receipts (54 new sources, all
using generations from 5317). Its 660 staged records / 66991409 payload
bytes all match their local SHA. Job state is registered / attempts 0;
there is no final, Volume pending or SDK pending marker. The ledger at
termination is 4638900224 / 12 GB / 2212 operations, without reset.

The exact timeout location was not logged by that sealed build. A separate
metadata-only observer subsequently matched the old source ID/size through
both lookup methods in 3.33s, seven verified-TLS GETs and zero file payload.
This only establishes that the folder metadata responded at that later
time. New source-read diagnostics preserve fixed metadata/header/body
phase labels without private paths, signed URLs or error text; retry
eligibility, errno and reservations stay unchanged. A separately bounded
one-source GET observer is needed before choosing the next repair action.
Full ChunkFS race passed in 55.386s; focused TLS phase/retry race passed in
13.247s, FUSE diagnostic/privacy race in 1.076s, and FUSE vet passed.
Private terminal/audit/action evidence remains under
`dist/retained-stock-f3e7bfb/repair-failure-*` and
`dist/retained-stock-f3e7bfb/metadata-after-failure-action.json`.

The separately sealed `47c6424` nil-writer observer then read the next
pressure-flush predecessor (block 165, provider ID 1512080472) in 7.77s.
Fresh before/after ID and size plus all 2097152 bytes matched its original
receipt SHA `ce73aa0439dd89e82e517c7336b9169a67bc98a76bf1a5633a0b2a634e1ab53d`.
The checkpoint manifest stayed exact. No Volume, mount, Transmission, SDK
writer or completion worker ran. The one conservative GET reservation moved
the same ledger to 4640997376 / 12 GB / 2213 operations. Service exited 0.
This establishes present availability/integrity of that exact predecessor,
not the historical timeout phase or a repaired torrent. Its one-use plan
and terminal/result are `dist/retained-stock-f3e7bfb/pressure-getonly-*`.

The same sealed binary passed the actual native kernel corrupt-stage/EIO
diagnostic test in 0.03s under non-root `sberdav`, with `PrivateNetwork=yes`
and the credential directory inaccessible. No provider request was possible.

### 2026-11-28 bounded retry of signed source timeouts before headers

Normal immutable reads now admit one retry of a classified signed download
timeout in the `download_headers` phase. It shares the existing one-retry
allowance with EOF, transient DNS and signed 502, uses a live caller context,
and re-enters the budgeted Store. An exhausted ledger prevents the next GET.
Generic/unsigned, metadata or body timeouts in standard reads are not made
eligible by this change. Existing broader final/confirmed-upload read retry
semantics are preserved. No POST retry or new mutation permission is added.

TLS loopback proves one stalled connection can recover, two failures stop,
and denied admission sends no second download. Pre-upload rewrite tests
prove SHA-exact publication on recovery and unchanged acknowledged staging,
source key and zero new PUTs on failure. Focused race passed in 5.748s,
full ChunkFS race in 58.207s, vet and owner build passed. The old real
repair remains failed; its historical timeout phase is still unestablished.

The same signed-header retry scenarios also passed as race tests on the
one-vCPU VPS under a 512 MiB cap, non-root `sberdav`, `PrivateNetwork=yes`
and inaccessible credentials. This included TLS interruption, bounded
rewrite attempts, denied admission and negative phase/cancellation cases.
Unit `sberdav-source-retry-102ed35` exited 0. No provider call was possible.

### 2026-11-28 read-only received-block audit of the stopped repair

Unit `sberdav-repair-received-b6cba01f` started once at 09:52:11 UTC using
the sealed `102ed35` auditor. It bind-mounts the consumed repair at its
original absolute paths inside a private namespace, then runs a non-root
nil-writer kernel RO audit of pinned received-block claims. Original torrent,
job, binding, manifest and resume are SHA-bound; all 1165 checkpoint files
were inventoried first. It starts from 4640997376 / 12 GB / 2213 operations
and retains all GET spend in that same ledger. CPU is 1, memory cap 2 GiB,
swap disabled, runtime cap 1980s and audit deadline 30m. No Transmission,
upload, cleanup, purge or unknown POST replay is enabled. Result is pending.
Plan SHA is `7e83fdd39fefd0c4c793609cab88621d1a5bdb6480de10d5fc22a4e52dd44fee`;
binary SHA is `8f115375bfa195d8b03f78d1cc10bd523c3d148695e9749ce63568e69aa26a36`.
Private action, plan and runner are retained under
`dist/retained-stock-f3e7bfb/repair-received-audit-*`.

For future large stock acceptance, the controller now checks the bounded
tail of its owned stock log for the actual save/EIO diagnostic. It fails
and uses the existing owned-child teardown instead of waiting for a paused
client to exit. Log contents are not emitted. Focused race passed in 1.064s
and FUSE vet passed; the consumed real stock repair is not restarted.

The healthy 112 MiB offline stock/kernel test on `d623c81` then passed in
190.15s: 117440549 exact final bytes, 55 source proofs, automatic ordinary
publication, cold RO ranges and EROFS. Cgroup peak was 258957312 bytes,
all memory event counters were zero, and the container exited 0 with no OOM.
Private log/result are retained under `dist/healthy-large-stock-d623c81/`.

The received-block audit itself failed after 309.42s at claimed block 17384,
piece 1086, offset 284819456. The associated source is logical block 135,
generation 4178, with no overlapping staged record at that range. This
establishes a bad received claim after the client's write errors, not which
layer caused the original timeout or whether that client ever durably saved
the claimed bytes. No final was admitted. A post-audit inventory matched all
1165 files except the GET ledger. It advanced by exactly 136 reads /
285212672 reserved bytes to 4926210048 / 12 GB / 2349 operations. No Volume
pending, SDK pending or final exists; test mounts are absent and production
mount stays RO. Both failed actors and this consumed repair remain retained.
Do not resume them from cached claims. Private terminal and independent
postcheck are `dist/retained-stock-f3e7bfb/repair-received-audit-*`.

### 2026-11-28 idle HTTP/2 metadata connection timeout regression

A local verified-TLS HTTP/2 server reproduced a live connection that stopped
returning response headers. The SDK's existing retry sent both GETs on that
same connection and failed in 0.42s (two requests / one connection). On a
transport timeout with a still-live caller context, the SDK now closes idle
GET connections before retry/return. An active body is not interrupted and
the separate upload transport is unchanged. The operation still has at most
one transport retry and retains its original overall deadline.

Fixed race tests passed in 1.955s: a fresh second connection recovers, while
two stalled connections give exactly two GETs and fail. Clean root race/vet
passed with valid cached package results. A first broad workspace invocation
mistakenly included ignored Go experiments under `dist`; it failed setup,
then a clean archived source snapshot excluded runtime evidence and passed.
Private clean logs and sealed native SDK binary are under
`dist/http2-pool-check-d623c81/`. The control is retained in
`dist/retained-stock-f3e7bfb/metadata-http2-timeout-control.log`. This proves
the SDK connection-reuse defect; it does not prove that HTTP/2 caused the
historical VPS write timeouts. Fresh real large-file acceptance remains open.

The HTTP/2 pool regression also passed as a native race test in 0.92s on
the one-vCPU VPS, with external network disabled and credentials inaccessible.
A separate real-provider metadata-only canary on the new SDK passed in 3.72s:
same owned ID/size, seven verified-TLS GETs and zero file payload/mutations.

### 2026-11-28 fresh 512 MiB stock run with GET pool retirement started

Sealed `70a012bb83fb7ee30f68cf495aa04d33dd008efe` owner/test binaries started
once at 10:12:09 UTC in unit
`sberdav-v1-stock512-947f2c1b38934d4f-live` (invocation
`0d7f81f8f6464b45ae172813cb5ffc71`). This is a new independent scope,
`/_go_sberdisk_rwtest_v145large_947f2c1b38934d4f`, with an empty new state
parent. No consumed actor or old ledger is reset, restarted or adopted.
The failed repair's 4926210048 / 12 GB / 2349 ledger remains retained.

File size is 536870875, blocks 2 MiB, per-file staging 64 MiB and shared
staging 66 MiB. The new scope has a durable cumulative 12 GB / 50000-operation
ceiling. CPU quota is one vCPU, memory cap 2 GiB, swap disabled and runtime
cap 20040s. The actor is non-root `sberdav`; credentials remain in the
existing tmpfs file, mounted read-only, and old production rclone paths are
inaccessible inside the private mount namespace. Host `/mnt/sberdisk` stays
RO. No delete, GC or purge is enabled. The controller now fails promptly on
application EIO. Normal TLS and strict final/source SHA/cold RO gates remain.

| Artifact | SHA-256 |
| --- | --- |
| Owner | `77e97140360f94410f92b9cfe96453c929dd39695ebc3b6203d09e8d753d49c8` |
| Test | `8e6c23123afabd4ab5b9db48d03ca418552bad24e5c706c1d08abfd6fbc15e3c` |
| Runner | `c2696a35c897f28f0c552068183693e6ce604065eac059df80765095ade618d4` |
| Private action | `c41bb8ee6865cdd6facc193d63441683c0da2d0630e623f23b20cb55932a2b08` |

Private action/binaries/runner are under `dist/vps-stock512-pool-70a012b/`;
VPS tools are `/var/lib/sberdav-stock512-pool-tools-947f2c1b38934d4f` and
state parent is `/var/lib/sberdav-v1-stock512-947f2c1b38934d4f-live`.
The first observed checkpoint is active with no restart or terminal result.
Fresh 512 MiB acceptance, independent normal rclone readback, higher tiers
and v1 production readiness remain open.

### 2026-11-28 fresh native 512 MiB stock and independent rclone PASS

The same one-use `70a012b` actor above **passed in 4498.73s**. No repair,
restart or second writer was used. Stock Transmission completed, the owner
published the ordinary final automatically, and the independent reviewer
proved all 536870875 final bytes and all 507 current/retired source objects
by provider ID, size and full SHA. Cold nil-writer kernel reads covered
three 32 KiB ranges and rejected writes with EROFS. The final SHA is
`f2b824e690fb8a51825232f70344c92663ae0bd1bbe330894dcdf0d33789a6a3`.

Peak cgroup memory was 206229504 bytes; every sampled memory.events value
was zero. Allocated local state peaked at 68259840 bytes with a 64 MiB
per-file stage limit. Quota used grew by 1600126939 bytes: exactly the final
plus 1063256064 source bytes. At fixture completion the cumulative ledger
was 6882951057 / 12000000000 bytes / 3668 logical operations. All helpers
exited and the test mount/cgroup disappeared. Production RO rclone retained
PID 2123201 with zero restarts.

The transient systemd unit was garbage-collected after completion. Its
empty current InvocationID and default exit fields alone are not proof.
The separate root collector verified the pinned invocation in the raw
journal, one start and successful deactivation, the controller footer,
508 exact matching SDK receipts, manifest/reference equality, no pending
markers and all terminal process/mount conditions. It saved a private
519-file inventory before any observer accounting. The existing native
auditor passed after a narrowly checked normalization: the journal split
the controller's `SERVICE_CGROUP_PEAK_BYTES=` label and numeric value into
two adjacent records; the normalizer joined only that pair and attached
the separately proven terminal/production observations. Raw journal bytes
remain alongside the normalized evidence; no source auditor was weakened.

| Private evidence | SHA-256 |
| --- | --- |
| Root terminal review | `08122510f93ad13b1d099bb0cdf5297886d9c5f144f3027275e44e167c236ead` |
| Canonical inventory | `44f5344045d4c79fdc5a66c3eb7dcd23eafbd9ded0f0ae941ad19349e13658d4` |
| Raw journal copy | `9a5a0bc09685bacbd99ff1302ab8ab8c7e45dd5699ad05d926add72a1bc391f6` |
| Normalized terminal | `bad24c08df0542604a66c687d5a2dc7c0611ed0387428940a394532ee5f853ce` |

A newly built matching Go 1.26.10 / rclone 1.75.2 host and RO plugin passed
backend race/vet, dynamic loading and host verbs offline. This pair then
read the same native final independently in 61s under a separate nonroot
one-vCPU / 1 GiB unit (invocation `cd26ec8f930d4f4694ba91ba65957851`).
Fresh ID/size before and after, all bytes and full SHA matched. The read
reserved 536870875 bytes and one logical operation in the original ledger
before fetching, never refunded; latest spend is 7419821932 / 12 GB / 3669.
All other state, queue and SDK evidence stayed byte-identical. There were
zero cloud mutations. The temporary read file was removed and the unit
exited successfully. Production release paths were not replaced.

| Independent reader artifact | SHA-256 |
| --- | --- |
| rclone host | `575e9b8f47592f6ab821d2ccd75efc2ce20820cee5ba57bee8690c108e348793` |
| RO plugin | `4a81e4dfb7618d69bca4d29c0c01e265d2aaf8d9ff50437ae71d01c292183225` |

All 507 sources are still retained. Their 1063256064 bytes exceed the
legacy dynamic cleanup policy's 1000000000-byte ceiling. Large automatic
GC/purge requires a separately versioned policy and live proof; this stock
and rclone success does not establish source reclamation or full v1.
Fresh uninterrupted 1 GiB, several GiB and broader fault/endurance gates
remain open. Prior failed actors remain failed and must not be replayed.

### 2026-11-28 explicit large owned cleanup formats validated

The retained source set exceeds the legacy dynamic policy's 1 GB limit.
New explicit GC version 4 / purge version 2 modes admit concrete cumulative
limits up to 16 GiB while preserving the legacy ceiling, job/reference
limits, ownership/final proofs, transfer accounting and no-replay fences.
Normal and GET-recovered startup jobs use a bounded two-hour window for
these large modes; legacy windows remain ten minutes. Existing ledgers
cannot be silently replaced. See the [GC format](TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md#explicit-large-source-policy-2026-11-28)
and [purge format](TORRENT_COMPLETION_OWNER_PURGE.md#explicit-large-source-policy-2026-11-28).

Policy boundaries, local TLS automatic lifecycle, preservation of foreign
Trash, nil-writer repeat and refusal to adopt a legacy ledger passed race.
The native one-vCPU / 2 GiB focused unit passed in 6.690s, invocation
`b5a17ff7086041d58125683a9225a0fd`, with PrivateNetwork and credentials
inaccessible. The old `70a012b` parser refused both new formats under race
in 1.061s. The final full Docker ChunkFUSE race passed in 1488.683s:
269 top-level passes and 97 opt-in skips, with actual FUSE/stock tests;
vet and owner build passed. All 494 Go/module files match the build snapshot.
An earlier full run was stopped to include the startup-window correction;
the resulting unused import was caught at compile time and removed before
the final passing run. No live action was run from those intermediate builds.

| Artifact | SHA-256 |
| --- | --- |
| New owner | `c9b1f62f156d95ec5be9bd442da460a61d3a3259de11d64312f90a2ef81d3cd0` |
| Native race binary | `4d6fb5649afdc71d9ea1da6f4779ecda72633eb996eefeac300ccc168e04b5f1` |
| Final full race log | `c5268b2ec961d49ffc82fb7dfae922c56751e3c4ccee260a0d1785dae1fada91` |
| Go/module input inventory | `0a0e8d8dab065de60f111db9aec21f7429b40548ec12ea77b884f623b351ed68` |

A local-only private-network preflight verified all 519 original evidence
files and the concrete 507-source scope with zero cloud requests. A separate
GET-only CLI root/quota preflight then passed in 2.153s with ordinary TLS,
read-only credentials/state and no SDK writer. Its first controller command
was rejected before API access because the preflight role forbids the queue
flag; the corrected role omitted it. Both results are retained. The original
ledger remains 7419821932 / 12 GB / 3669, without reset. Real large automatic
GC/purge, exact quota return and post-reclamation cold/rclone proof remain
the next independent one-use gate; these offline results do not claim it.

### 2026-11-28 large automatic retained-source reclamation started

Sealed owner `576c3f7` started a separate retained-job consumer once at
15:02:41 UTC, unit `sberdav-large-owned-947f2c1b38934d4f.service`, invocation
`cace7de544d6463e9f74994e3277c00b`, initial controller PID 2374423.
The original stock actor stays completed and is not restarted. This gate
tests automatic consumption of its already completed job on a new mount;
it is not an uninterrupted stock-to-cleanup run on the original mount.

The exact private plan binds 507 original IDs/paths/sizes/SHA, totaling
1063256064 bytes, and protects the original 536870875-byte ordinary final.
At most 507 first soft-delete and 507 first selective permanent-purge POSTs
are allowed. Unknown outcomes stop the owner without replay. No uploads,
Transmission restart or ledger reset are part of this actor. The actual
policies have one lifetime job, 507 objects and exactly 1063256064 bytes;
they do not grant the full technical 16 GiB ceiling. The local-only
IncreaseLimit changed 12→20 GB with exactly 7419821932 reserved bytes and
3669 attempts retained. Existing source upload receipts remain immutable.

The nonroot unit has one vCPU, 2 GiB RAM, no swap, private mounts/tmp,
ProtectSystem=strict, production paths hidden and only its original state
and separate tools directory writable. Credentials remain solely in the
original read-only tmpfs file. Each large worker pass is bounded to two
hours, controller to 15000s and unit to 15540s. A fresh local FUSE probe
under this exact filesystem profile passed write/fsync/read/unmount in
211ms with networking and credentials inaccessible. Its original probe
had already completed IO/unmount but used an incorrect final assertion:
InaccessiblePaths hides access, not directory existence. That failure is
retained; a fresh local directory/unit used an access check and passed.

The final private-network preflight (invocation
`5235f20928e0414e9c57897624bb9e35`) verified all 519 original evidence files,
all executable/config hashes and the bounded scope, with zero cloud calls.
Actual service startup then mounted successfully and began metadata/origin
proof. Initial live observation had all 507 refs and 508 original upload
receipts, no SDK/Volume pending and no GC/purge txs. Memory events were zero;
production RO retained PID 2123201 with zero restarts. Active `Result=success`
is not a terminal test result. Exact quota return, cold nil-writer full
FUSE SHA/EROFS, old FD and a separate ordinary rclone full SHA remain pending.
The latter read reserves all 536870875 bytes plus one operation before IO,
without refund, and streams through a bounded buffer without a full local copy.

| Private sealed action | SHA-256 |
| --- | --- |
| Exact scope review | `b494d82d09ccff40ddc87576e54e1f4cc6f6c21232367407b89778499c412664` |
| Launch action | `1de43bcb2b7d42237bdb33ab033811d1efff03de5d526e72b905ad1d49a00771` |
| Controller | `f705ae006f74b5fe55b25c0ee985b86cb7c6ad2bd58cef5f27dc113296894abe` |
| Runner | `b007d74dcc7e99a7a58e3734c053303b54084457043b3046b8b5093fd6e981bd` |

Private artifacts are under `dist/large-owned-cleanup-v4/` and
`/var/lib/sberdav-large-owned-tools-947f2c1b38934d4f`. The consumed marker
forbids replay. Do not change sealed runtime files or regenerate this plan
while observing the actor. Prior preflight versions, failed local probes
and the source inventory are retained separately. Full v1 stays open.

### 2026-11-28 large retained reclamation and post-purge final proven

The same sealed retained-job owner completed soft-delete at 16:46:41 UTC
and purge at 17:51:01. Each of the 507 exact source IDs has one confirmed
effect of each kind; there are no unknown attempts. Provider quota returned
exactly 1063256064 bytes. The held FD still matched, source refs/records/
pending are zero, the ordinary final remains verified/GCDone, and all 508
original upload receipt bytes remain exact. There were no uploads or stock
restarts. Both RW and cold RO owners exited 0 after their own unmount.

Cold kernel FUSE verified every one of the final's 536870875 bytes against
the original SHA and enforced EROFS. This serial cold read took about
82 minutes; it is a correctness result, not production read throughput
acceptance. The controller finished in 15059.60s, memory peak 66347008 bytes,
every memory event zero. Independent root review pinned the original
invocation, terminal exit, absent cgroup/mount and unchanged production RO
PID 2123201 / zero restarts.

**The overall original actor remains FAIL.** After cold success its ordinary
reader invoked `cat`, but the sealed minimal rclone host does not register
that verb. The error occurred before a file download. The original
controller, result, stderr and 536870875-byte observer reservation remain
unchanged; do not rerun its consumed action. The planned streaming reader
was not successful and must not be described as a passing result.

A fresh separate GET-only observer used the host's already tested `copyto`.
Unit `sberdav-large-owned-postpurge-rclone-v3-947f2c1b38934d4f.service`,
invocation `241bc84af4b645c1a13e27672b242629`, passed in 61.74s. Before/after
ordinary metadata proved the same provider ID, size and full SHA:

| Final proof | Value |
| --- | --- |
| Provider ID | `1513647636` |
| Bytes | `536870875` |
| SHA-256 | `f2b824e690fb8a51825232f70344c92663ae0bd1bbe330894dcdf0d33789a6a3` |
| Latest ledger | `14393159199 / 20000000000`, `15306` operations |

This observer conservatively reserved another full final and one operation
before IO, with no refund. It made no mutations and used one temporary
512 MiB readback file outside owner state, removed after hashing. All 2046
state/queue/journal files except the ledger stayed byte-identical. A second
root review verified terminal journal, absent cgroup/mount/scratch and
unchanged production RO. The initial reader service failed before execution
with 226/NAMESPACE when hiding the live production mount directly; its
corrected launcher uses the previously validated read-only `/mnt` tmpfs.
A Windows-CRLF launcher also stopped before program execution. Neither
started the reader or changed the ledger; those failures are preserved.

| Private terminal artifact | SHA-256 |
| --- | --- |
| Original actor root review | `3f7d1e41e0e354940a6cb1ca8e884bbe0446c25b76f7295b10ac70aac6f1d6a4` |
| Original actor raw journal | `694711a2d8f7418c085628034cfc7941c3239427deb8cdc31a6eb2ba40270d46` |
| Fresh reader action | `6c17384afe8eeadefd6ff0a6723f86ecc69f5cdf09997c33bcf63704654df45e` |
| Fresh reader root review | `8188807165bc029a77f559148c9c3f62a41e14f78e9fa0ff4ad870f5571a342c` |
| Fresh reader raw journal | `54269bbe713ab0cee4f6e081668fe0e21c6eb71461df57000357bdf1fe9b6c98` |

This proves bounded large retained-source reclamation plus final durability.
It does not convert the original actor to PASS, prove uninterrupted stock
through cleanup on its original owner, or close larger/fault/endurance/v1
gates. New one-owner fixtures and their separate local results are described
in [large automatic lifecycle](LARGE_AUTOMATIC_LIFECYCLE.md).

### 2026-11-28 fresh one-owner 1 GiB lifecycle started

The new one-owner fixture on `1373ac6` passed local 33 MiB race in 242.77s,
explicit local TLS 112 MiB in 832.50s, and vet. Its sealed native race binary
passed the 33 MiB stock/final/GC/purge/cold case in 256.16s on one vCPU /
2 GiB, with every memory event zero and sampled cgroup peak 777957376 bytes.
Native invocation `c5bb98dd01c34613b317fa7d5f50cb48` exited 0 and its cgroup
is absent. External networking and real credentials were inaccessible.

The production owner is byte-identical to the full-race-tested `576c3f7`
owner. Only test infrastructure and evidence documentation changed after
that production baseline. A separate, network-disabled word-oriented seed
hasher matched the already proven real 512 MiB control SHA before computing
the expected 1 GiB SHA; no full seed file was created.

| Sealed input | Value |
| --- | --- |
| Owner SHA-256 | `c9b1f62f156d95ec5be9bd442da460a61d3a3259de11d64312f90a2ef81d3cd0` |
| Native fixture SHA-256 | `94f43150b524cb230f62ad436b15e97e2b06cadb11351f72689e7a637bfd0466` |
| Native race binary SHA-256 | `ab85fcaaa2074632ab7b40188aa5001233893c1962aa24b52f4bae3c80c39671` |
| Live action SHA-256 | `7d68a293cf89e43774ca61abb827950691645fc2d10398f6cca7dea08ad33610` |
| Expected final SHA-256 | `94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432` |

The fresh actor started once at **19:48:45 UTC**, unit
`sberdav-one-owner-live1g-b98a4623c0668c95.service`, invocation
`a805268248954b70a3b7a4d85aa73213`, initial controller PID 2424194.
Scope `/_go_sberdisk_rwtest_v151lifecycle_b98a4623c0668c95` and private state
parent `/var/lib/sberdav-v1-lifecycle1g-b98a4623c0668c95-live` are new.
The old retained consumers, stock actors and every original ledger remain
untouched. Normal TLS authority preflight passed and the first RW mount
started. The initial observation showed 4.6% stock progress, two upload
receipts, no SDK pending, no final/GC/purge, peak 117714944 bytes and every
memory event zero. An in-flight Volume pending marker is not an uncertain
terminal POST outcome; it is observed without intervention or replay.

This is one uninterrupted RW owner from stock registration to automatic
ordinary publication, owned GC and selective purge. The only subsequent
owner is the cold nil-writer reader after the first owner exits. The
1073741787-byte file uses 4 MiB cloud blocks, 192 MiB per-file staging,
196 MiB aggregate staging, and no full local seed or torrent payload file.
One lifetime job allows at most 1024 owned sources / 4294967296 source bytes,
1024 first soft-delete and 1024 first selective purge POSTs. The exact source
ID/path/size/full SHA set is independently observed before the callback and
must match both later transaction plans. The final must remain intact.
Unknown effects stop the actor and preserve evidence without POST replay.

The new scope's cumulative payload ceiling is 64 GB / 50000 operations.
Before mounting it prepaid 9663676379 bytes / 4099 operations to cover at
most two independent source-body attempts and one ordinary full final SDK
read. This is conservative reservation, not actual traffic; it is never
refunded. Owner/kernel/cold IO adds normal reservations to the same ledger.
No existing ledger is reset or silently increased.

The nonroot unit has 1 CPU / 2 GiB, no swap, a 44100s hard runtime limit,
private mounts/tmp, ProtectSystem=strict, hidden production paths and only
its new state parent writable. The token is the original read-only tmpfs
file. Production RO retained PID 2123201 with no restart. The source/runner/
action and live handle are saved privately under `dist/large-one-owner-1373ac6/`.
Use only the read-only `observe.py` under that new state parent while it runs;
do not restart it, alter its sealed assets, rerun root creation or replay a
POST because an observation expires. Final quota, source reclamation,
full normal SDK/cold kernel SHA, resources and terminal proofs remain pending.

### 2026-11-28 fresh one-owner 1 GiB failed during upload target lookup

The original actor stopped at **27.5% / 2904.52s**, without reaching its
callback or publishing a final. Its owner reported at 20:37:04 UTC:
`http=0 uncertain=false stage=upload_preflight cause=transport`, followed
by application write EIO. The SDK's failed target lookup had not dispatched
a mutating POST and released its provisional journal marker. The precise
underlying error was not retained: `transport` is the fallback category,
not proof of DNS, TLS, timeout or any particular network mechanism.
Do not restart this consumed actor or infer healthy 1 GiB acceptance.

Independent root local audit pinned the same invocation, one startup and
terminal exit 1. All helpers and the cgroup are gone, and its mount is absent.
The job remains registered; no final, GC or purge transaction exists.
All **375 current/retired source refs** match the original 375 SDK receipt
IDs, sizes and SHA, totaling 1572864000 source bytes. This local receipt
audit is not a new independent provider full-GET audit. All **3037 staged
records / 49741825 bytes** match their durable record SHA. SDK and Volume
pending are both zero. The 3424-file checkpoint is inventoried and retained.

The ledger remains **13572767707 / 64000000000 / 5031**. It includes the
original conservative 9663676379 bytes / 4099 observer-operation prepayment,
although those observers never ran. Owner IO added 3909091328 bytes / 932
operations. No unused allowance or failed attempt was refunded or reset.
Peak cgroup memory was 174264320 bytes, with every memory event zero.
Production RO retained PID 2123201 and zero restarts. Separate isolated
offline native SDK/kernel tests also ran during the download; they had no
real credentials or external network access.

| Private terminal evidence | SHA-256 |
| --- | --- |
| Root failed-actor review | `ebbe31c9f45ab5dfe04ac05270839a7815e695e7c7a43ff164b518dc87097df2` |
| 3424-file inventory | `07f5f7fb06e6cde32312aeac458e92303e055a147645a69a6a1066a4681e420c` |
| Original raw unit journal | `58dc1d3d71c79a324987e29eabfb9d0a3c7601762486d02f37720dd28cde2ecc` |

The first local collector used an incorrect job glob; it wrote no review
outputs or original state. Its corrected separate version reads the actual
`*.job` schema and passed. Both collector versions and original logs are
preserved privately. No new API call, upload, delete or purge was used for
this terminal audit.

The live manifest also exposed early fragmented-record pressure: 3072
records held 50315265 bytes despite a 192 MiB stage ceiling. Almost every
record was 16 KiB. The old profile computed its record ceiling using
64 KiB per record; this could flush incomplete blocks before the byte budget
was full. A separate offline control reproduced an unnecessary 4 MiB PUT
with 144 MiB staging headroom. The production admission now uses 16 KiB per
record, retaining the 6144-record and byte ceilings. Durable ACK/reopen,
old-reader compatibility and the tiny-record hard ceiling passed focused
race tests in 29.829s; full clean root race passed, as did vet/build. This
fix does not change the consumed actor or establish the cause of its failed
upload lookup. Metadata lookup resilience and diagnostics need separate
review; mutation retries remain forbidden for unknown outcomes.

The committed `379d15d` snapshot's race test binary
`472cc4988720a754f358f28ad3a472428f7216df899d73ee84c47165a2823e13`
passed all three fragmented-stage cases on the native VPS in 24.043s.
Unit `sberdav-stage-headroom-379d15d.service` ran as `sberdav` with one
CPU, 1 GiB memory ceiling, no swap, private network and inaccessible
credentials. It exited 0, became inactive, and recorded zero restarts.
The production read-only FUSE mount remained mounted at `/mnt/sberdisk`,
PID 2123201, zero restarts. No real API call or mutation was used.

Commit `5d9e023` also bounds an upload target metadata recheck to one
additional complete GET-only lookup under the same durable name claim.
Malformed or truncated pages cannot become a false absence; a second
failure exits before POST. Explicit HTTP failures do not get this extra
lookup, and unknown POST outcomes remain quarantined. Full root and rclone
race/vet/build and a stock Transmission/FUSE/SDK smoke test passed. Native
VPS SDK race binary
`1ac4ea991a6d6ec1853dfe0eadab0aef7c028457717ffd4de9bcf0f55a62f645`
passed the lookup/journal cases in 2.129s under one CPU, 1 GiB, private
network and inaccessible credentials. Unit
`sberdav-lookup-preflight-5d9e023.service` exited 0 and is inactive;
production RO remained PID 2123201 with zero restarts. This tests the
preflight behavior, not a new real 1 GiB upload. The original failed actor
and its ledger remain unchanged.

### 2026-12-06 fixed transport-family diagnostics for upload preflight

The 2026-11-30 unknown upload-preflight transport event showed only
`cause=transport`. The SDK now classifies the underlying Go error layer into
a fixed family (`network`, `syscall`, `http2`, `tls`, `http`, or `other`) and
ChunkFUSE adds that label to an undispatched preflight failure when it is
useful. It never logs error text, package paths, hostnames, file paths, URLs,
or credentials. The existing transport-kind classification, GET retry
limits, and rule against mutation replay are unchanged. This improves the
next failure report; it does not identify the cause of the retained 1-GiB
actor, which remains consumed and must not be restarted.

The SDK transport-family and preflight retry cases passed Linux race tests
offline in the cached Docker toolchain (SDK 14.265s). ChunkFUSE provider
diagnostic race tests passed in 1.110s. The same focused test selections
passed on the VPS under `PrivateNetwork=yes`, without token bind or API
access: SDK test binary SHA-256
`c54042659939a5c2a71ccd13352b1e8a9518cecadcc615dea6db1c2905b7c339`,
ChunkFUSE test binary SHA-256
`803ba2c0ee68cd0267f1c7f3ca7347739020a61623acb00c7869f412ffe261ea`.
Both systemd units exited 0 under one CPU and 512 MiB memory; reported swap
peak was zero. Production RO remained active at PID 2123201 with zero
restarts.

### 2026-11-29 revision-backed real read-only kernel canary passed

After full root/FUSE race/vet/build and native isolated SDK/kernel checks,
owner `648a03f` passed a new real read-only canary in **70.31s** on one
vCPU / 2 GiB. Unit `sberdav-published-window-real-prefix-648a03f.service`,
invocation `277adb602872451e9019b8f958cb9d00`, used only the original tmpfs
credential read-only and the already proven final ID1513647636. It did not
resume any consumed writer or make a cloud mutation.

The first16MiB and two32KiB ranges at268435437 and536838107 matched the
independent original seed, and write-open failed withEROFS. Actual cache
statistics were111hits/16misses/16entries/16777216bytes, with fresh provider
identity/revision/original receipt checks on every hit. Admitted payload
16973824bytes covered16842752 logical bytes. Peak memory38006784bytes,
all memory events0. Both real TLS and current authorization worked.

The original512MiB scope ledger advanced16973824bytes/162operations to
14410133023/20000000000/15468, without refund or reset. Independent root
review pinned the successful terminal invocation, owner exit0 and absent
helper/cgroup/mount. All2046 state/queue/journal files except the ledger
stayed byte-identical. ProductionRO retainedPID2123201 with zero restarts.

| Private proof | SHA-256 |
| --- | --- |
| Reviewed action | `fee73f9321530ca26c4f3afce23437e9b93997bd2288346891e0be96cda15c0c` |
| Root terminal review | `24fe29b8bc10ee0480595b9b85f986de72df796508a2a62c7e6a4f080a49686a` |
| Raw terminal journal | `52168f6038d5d31bf3f2f177fa5012f2cb3b3502934c1ac0f2ff418dbddcbf04` |

This proves actual-API cache activation and the three bounded byte ranges.
It is not a full512MiB recheck or a controlled before/after speedup result.
The original1GiB failure above remains unchanged and its cause unproven.
All actors are terminal/consumed; fresh1GiB, larger/fault/endurance and full
v1 stay open. Implementation and local/native coverage are documented in
[sequential publication reads](PUBLISHED_SEQUENTIAL_READS.md).

### 2026-11-29 fresh 1 GiB owner after staging and lookup fixes

The clean `32ebe06` snapshot includes the 16 KiB fragmented-stage
headroom, strict full-list validation, one bounded GET-only upload target
recheck and revision-checked sequential final reads. Its owner binary is
`277ee3b8e89cb9758df1a836b7f5435dd95379c3141db70219de94e398288108`.
Root and rclone race/vet/build plus a stock/FUSE/SDK smoke test passed.

The fresh native 33 MiB stock/final/GC/purge/cold race fixture passed in
263.96s (invocation `45cc05e6e2dd42d79adeaf53ccb6ce33`), peak
784613376 bytes and zero cgroup memory events. The production-shaped
non-race 112 MiB fixture passed in 838.67s (invocation
`5dae6337c39d433687b0bb845a5e7309`): 110 owned sources were verified,
soft-deleted and purged; full cold final SHA/EROFS passed. Its peak was
867794944 bytes with zero memory events. Both native units and cgroups
terminated, with no credentials or external network access.

The separate Docker 112 MiB race attempt hit its 2 GiB cgroup OOM limit
after independent source verification. One test thread remained in a FUSE
kernel wait; lazy unmount and `docker stop` did not receive an exit event.
That offline container is retained, not counted as a pass or as a cloud
operation. Its log and cgroup evidence are under the ignored private
`dist/large-one-owner-32ebe06/`. The native non-race proof does not erase
this race-instrumented resource failure.

GET-only VPS checks then confirmed normal TLS authorization, absence of
the new cloud scope, and at least 5368709083 available provider bytes using
the production quota parser. The independent word-oriented seed hasher
reproduced the 512 MiB control and expected 1 GiB SHA
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.

The new one-use actor started under unit
`sberdav-one-owner-live1g-a784c560ecb94f2d.service`, invocation
`d42342670abd4e25a6a6e041141558d1`, at 05:44 UTC. Its separate scope
is `/_go_sberdisk_rwtest_v151lifecycle_a784c560ecb94f2d`; the retained
failed `b98a4623c0668c95` actor and ledger are untouched. The reviewed
action SHA is
`afa12215df60a2ebbeb0fd27fc7df08cbd0a49140a89fa3d82c7a32fb0114e29`.
It permits one 1073741787-byte stock file, at most 1024 owned source
objects / 4 GiB source bytes, 1024 first soft-delete and 1024 first
selective purge POSTs, a 64 GB / 50000-operation cumulative ledger,
and a 1-CPU / 2-GiB / no-swap unit. The final is retained; unknown POST
effects are never replayed. The original 9663676379-byte / 4099-operation
observer prepayment is durable and not refunded.

The first read-only local observation found the same active invocation,
4.3% stock progress, 3121 staged records, zero source receipts or pending
SDK uploads, no final/GC/purge, memory peak 104595456 bytes and zero memory
events. Production RO remained PID 2123201 with zero restarts. This is an
active run, not 1 GiB acceptance. Observe the same unit and preserve its
evidence; never restart the consumed scope after a timeout or failure.

A later read-only checkpoint of the same invocation reached **28.4%**, past
the prior independent actor's 27.5% stop. It held 177 source receipts,
177 manifest references, 6056 staged records, no SDK upload pending and
no final/GC/purge. The durable ledger was 11228151771 / 64000000000 bytes
and 4472 operations, without reset. Cgroup peak was 228241408 bytes,
all memory events zero; production RO remained PID 2123201 / zero restarts.
Passing the previous percentage does not identify the earlier transport
failure or prove the remaining lifecycle. The same unit remains active.

## 2026-12-04 — ChunkFUSE range admission on the VPS

The `6bb7f9f` kernel race test passed eight consecutive iterations on the
VPS. At full shared staging, FUSE accepted the last byte in a 100000000-byte
file. It rejected a write crossing both a block boundary and the file
ceiling without committing its prefix. Both manifests and the zero-spend
ledger also survived a write starting at the ceiling and an invalid
truncate. The older Docker control had committed one prefix byte and
spent 16384 payload bytes in four operations.

The unit `sberdav-range-admission-offline-6bb7f9f.service`, invocation
`489238e544974dc9aac44b6fd0928ddb`, ran as `sberdav` under a 25% CPU quota
and a 512 MiB limit without swap. Its private network contained only
loopback. The credential, production mount and live test state were
inaccessible. It exited 0 in 2.237s with no remaining test mounts or
cgroup, a sampled cgroup peak of 25227264 bytes, and zero memory events.
The read-only service still reported PID 2123201 and zero restarts.

| Native evidence | SHA-256 |
| --- | --- |
| Race binary | `4c5a7e8f7fea9d4c4f3841ce9b04dff49543ab97890f2d3fa6c45fa0f40c605e` |
| Terminal log | `0342913bfe58dded4ee1264965a1520eca2d6fae4429cc41e24b75749c9c81eb` |

## 2026-12-04 — cancelled staging admission on the VPS

The `1f21c9e` race binary passed eight iterations of the held-upload
scenario and eight of the kernel FUSE file ceiling check. The first file's
fsync held the staging gate. The second file's write, truncate and fsync
each returned its context error before the held upload was released. The
second file's acknowledged bytes were unchanged. Once the first fsync
completed, a new write acquired admission. The kernel check repeated the
valid last byte and invalid write cases without transfer spend.

The `sberdav-cancel-io-offline-1f21c9e.service` invocation
`725c6e1dc67c4bc6aa2cb2e61bdf7820` ran as `sberdav` with 25% of one CPU
and 512 MiB without swap. It used private loopback and could not access
the credential directory, production mount or active test state. The
service exited 0 in 2.800s. Its sampled cgroup peak was 27598848 bytes,
all memory events were zero, and no test mounts or cgroup remained.
The read-only service still reported PID 2123201 and zero restarts.

| Native evidence | SHA-256 |
| --- | --- |
| Race binary | `d995a6f05cd936092804268ba4d1b412cd877260cf6c6ef2300ae21ef1c8fc65` |
| Terminal log | `c59af190c43091a36dc764df0cc8491e09a1d74d6af205e806960a53dddba351` |

## 2026-12-04 — quarantined staging pressure on the VPS

The `dd22653` kernel race test passed eight iterations on the native VPS.
Each simulated an applied immutable PUT with a lost response. The first
failed request retained the pending marker and acknowledged data. A later
write used the flushable staging on a different file and spent exactly one
healthy PUT and verification GET. A request exceeding the flushable space
and write or truncate on the quarantined file spent nothing. The original
manifest stayed byte-identical and the original PUT was attempted once.

Unit `sberdav-pressure-offline-dd22653.service`, invocation
`63d3e863b4c24b4e89cf9d460248a2e4`, ran as `sberdav` with 25% of one CPU
and 512 MiB without swap. Its private network contained only loopback.
The production mount, credentials and active test state were inaccessible.
The unit exited 0 in 2.382s with sampled peak 28561408 bytes, zero memory
events and no remaining test mounts or cgroup. The read-only service still
had PID 2123201 and zero restarts.

| Native evidence | SHA-256 |
| --- | --- |
| Race binary | `44bc6a9759edd92d0708c9b7517a57562e2a727e6719e3525323da52725d0d4e` |
| Terminal log | `3794d0591a4e601d93226305044e953b6e49f1bbf7640b4b0584c5290a44e14e` |
