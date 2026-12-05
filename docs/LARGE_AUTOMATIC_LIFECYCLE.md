# Large stock torrent lifecycle on one RW owner

This gated fixture closes a gap between the retained-source large-file
tests and the small automatic cleanup tests. One RW owner runs from stock
Transmission registration/download through ordinary publication, source GC
and selective permanent purge. A cold RO owner is started only after the
first owner exits successfully. It never repairs or replaces a failed writer.

The existing retained-job VPS consumer remains a separate acceptance: it
starts a new owner after stock has already completed. Do not describe that
as uninterrupted stock-to-cleanup operation on the original mount.

| Profile | Logical bytes | Cloud block | Per-file stage | Max owned sources | Source-byte cap | Payload cap |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Streaming smoke | 33554469 | 2 MiB | 8 MiB | 128 | 256 MiB | 4 GB |
| Explicit local large | 117440549 | 2 MiB | 16 MiB | 256 | 512 MiB | 8 GB |
| Explicit local 1 GiB | 1073741787 | 4 MiB | 192 MiB | 1024 | 4 GiB | 64 GB |
| Explicit real large | 1073741787 | 4 MiB | 192 MiB | 1024 | 4 GiB | 64 GB |

Caps are bounds, not expected spend or permission to use a live account.
All profiles use one lifetime job and explicit large GC v4 / purge v2
policies. Existing CLI approvals, strict TLS, scope/owner fences, cumulative
accounting and no-replay rules remain. The live profile requires a fresh
`/_go_sberdisk_rwtest_v151lifecycle_<16 lowercase hex digits>` root. A used
base directory must never be removed to replay the actor.

The fixture initializes the empty local namespace/queue binding without
mounting or creating data files. This avoids an orphaned queue identity and
does not count as another RW owner. Separate existing tests cover CLI default
namespace initialization. The real data lifecycle uses the explicitly supplied
current production CLI; the offline SDK/FUSE owner uses that CLI's shared
mount entry point. Local producer registration/enqueue use the current CLI.

Before mounting, the fixture conservatively reserves twice the maximum source
bytes plus one whole ordinary final, and `4 * MaxSources + 3` operations in
the original transfer ledger. These reservations cover independent observers
which cannot acquire a second copy of the live owner's exclusive budget lock.
Unused allowance is never refunded. The rest of the owner's IO uses the same
ledger normally. Final checks require the exact scope/ceiling and at least
the original reservation/spend/operation prefix.

The webseed generates deterministic ranges and metainfo without a full seed
file. Stock's normal completion callback is held before enqueue. During that
hold a separate nil-writer adapter performs full GET/SHA and before/after
provider identity proofs for every original current/retired source. Original
SDK ownership receipts must agree. A full kernel read also proves ACKed data,
including staging, against the independent virtual seed. The immutable source
snapshot is checked again before the original callback is released.

After release, one unchanged RW owner must publish and automatically consume
that completed job. Both GC and purge must select exactly the independently
observed source set. Every effect must be confirmed; unknown outcomes fail
and preserve evidence. An old FD must still read the original bytes. Quota
must return exactly the source bytes, and the whole new scope must retain
only the ordinary final's quota usage. No source refs, records or pending
uploads may remain.

A normal SDK download after purge verifies the same ordinary provider ID,
full size and SHA without a namespace/journal dependency. The cold nil-writer
kernel mount then verifies the entire file and EROFS. Local allocated state
must stay below twice the stage ceiling, and both owners must exit after
their own unmount. No full local torrent or seed file is used.

The default profile is deliberately above the 32 MiB streaming boundary.
Small-file publication can first flush staging into new immutable sources;
it cannot reuse this prepublication source-set assertion. The separate
ordinary small-file lifecycle tests continue to cover that path.

Run offline in the existing Linux FUSE/stock test image with networking
disabled. Select `TestLargeOrdinaryAutomaticLifecycleSDKKernel` for race.
Set `SBERDISK_LARGE_LIFECYCLE_112=1` and select
`TestLargeOrdinaryAutomaticLifecycle112MiBSDKKernel` for the larger local
TLS profile. Set `SBERDISK_LARGE_LIFECYCLE_1G_OFFLINE=1` and select
`TestLargeOrdinaryAutomaticLifecycle1GiBSDKKernel` for the fixture with
the same 1 GiB file, staging, source and transfer limits as the live test.
The TLS emulator spools payloads to disk and reports quota for the maximum
source set plus the final. The 1 GiB fixture emits provider revisions to
exercise the revision-backed cold FUSE reads. Run the large profiles
separately from the race smoke and allow space for up to 5 GiB of emulator
objects plus local test state.

The real test remains opt-in: `SBERDISK_LARGE_LIFECYCLE_1G=1`, separate live
write/cleanup/owned-purge approvals, `SBERDISK_COMPLETION_CLI` pointing at the
sealed current owner, and `SBERDISK_LARGE_LIFECYCLE_{ROOT,PARENT,TOKEN}`.
The token must be the original private tmpfs file outside the state parent.
Do not invoke it without a concrete bounded action plan and a fresh scope.

The final streaming smoke passed race in 242.77s (package 243.826s), with
13 original owned sources, 13 confirmed GC and 13 purge effects. An earlier
run passed in 249.82s with 15 sources; stock write scheduling can change the
count. Both prove the exact observed set rather than a fixed expected count.

The explicit 112 MiB profile passed in 832.50s, with 101 original sources /
211812352 source bytes and 101 confirmed effects of each kind. Exact quota,
normal SDK full final SHA, old FD and cold full kernel SHA/EROFS passed.
Its final cumulative ledger is 3621814642 / 8 GB / 3516 operations, including
the conservative observer prepayment without refund. Both runs passed vet
and used the 2 GiB Linux Docker profile with external networking disabled.
The ordinary small-file lifecycle regression also passed separately.

Two early fixture failures are retained privately: creating a queue identity
without its namespace binding correctly refused startup; a small-file trial
incorrectly assumed publication could not add staging-flush sources. The
empty local bootstrap and streaming profile fix those assumptions. A later
112 MiB diagnostic failed strict JSON decoding before stock startup because
its ledger struct was incomplete; the diagnostic now reads every field.
These failed fixtures are not acceptance results.

The same immutable `1373ac6` test binary then passed native VPS race in
256.16s on one vCPU / 2 GiB, with 13 sources and every memory event zero.
The sampled cgroup peak was 777957376 bytes, including the in-memory cloud
emulator. Credentials and external networking were inaccessible. Invocation:
`c5bb98dd01c34613b317fa7d5f50cb48`.

A fresh real 1 GiB actor started once at 19:48:45 UTC on 2026-11-28,
invocation `a805268248954b70a3b7a4d85aa73213`. It failed in 2904.52s at
27.5% on upload target metadata lookup before a mutating request. The exact
underlying cause is unproven. Original source refs/receipts, staged SHA,
cumulative prepayment and failure are retained; no final/GC/purge occurred.
Its scope, exact bounds, sealed hashes and no-replay handle are
in [VPS launch evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-28-fresh-one-owner-1-gib-lifecycle-started).
Local results and the failed live actor do not establish native large-file,
fault/endurance or full v1 acceptance.

## 2026-11-29 — disk-backed loopback race profile

The opt-in offline large-lifecycle TLS emulator now streams uploaded payloads
to private test-directory files and serves them with normal full/Range HTTP
semantics. It retains exact file sizes for listing and quota, moves the disk
payload into its simulated Trash on soft-delete, and removes it only after a
confirmed selective purge. Other V96 tests keep the original in-memory mock.
No production API, mount or cleanup code changed.

The earlier 112 MiB Docker race attempt reached independent source proof but
hit its 2 GiB cgroup OOM before publication. With the disk-backed emulator,
the same 117440549-byte one-owner stock/final/GC/purge/cold race scenario
passed in 953.65s under one CPU / 2 GiB, private network and no credentials.
It proved 95 original sources, 95 soft-deletes and purges, exact quota,
normal SDK final full SHA, cold full FUSE SHA and EROFS. The last cgroup
sample, after purge and before cold read, showed a 640262144-byte peak and
zero memory-limit/OOM events; the container later exited 0 with
`OOMKilled=false`. The final cold-read memory peak was not sampled. Separate race
regressions passed the original V96 RAM mock in 2.24s and the 33554469-byte
disk-backed lifecycle in 236.05s; the latter purged all 15 sources.
Linux owner/race-test builds and `go vet ./...` passed on the clean offline
snapshot. Private logs are in ignored `dist/emulator-disk-spool-wip/`.

This removes test-emulator RAM from the measured cgroup. It is a stronger
offline resource gate, not real-provider 1 GiB or production endurance
acceptance. The fresh real one-owner actor used its earlier sealed binary
and is not changed or replayed by this test-only update.

## 2026-11-29 — fresh real 1 GiB actor retained at 63.3%

The new independent VPS actor on sealed `32ebe06`, unit invocation
`d42342670abd4e25a6a6e041141558d1`, failed in 5577.29s during stock
write at 63.3%. It never reached the callback, final, GC or purge. The
original owner log reported an uncertain `multipart_source` failure after
reading all 4194304 source bytes, followed by FUSE write EIO. It did not
record the provider HTTP status or the exact transport/local cause. The
single SDK pending marker carries the full source SHA and exactly matches
the Volume pending block 148, path digest and 4 MiB size. Do not retry this
key or restart this actor based on a later metadata observation.

The terminal collector verified all 6144 staged records (100646913 bytes)
and inventoried 6737 owned local files. It found 549 source refs and 549
upload receipts, one SDK/Volume pending, and no final or cleanup transaction.
The ledger is 15653142491 / 64000000000 bytes and 5527 operations, including
the original conservative observer prepayment, with no refund or reset.
The unit is terminal with no restart, mount/cgroup absent, memory peak
246296576 bytes and all cgroup memory events zero. The separate production
read-only service retained PID 2123201 and zero restarts. Private original
evidence remains on the VPS; terminal review SHA-256 is
`c4147294dc5e613a7199c5c3950926dcadf3d9cf1a9142a89f58d42fc54b1a92`,
inventory SHA-256 is
`ab3671d52169185ebc6ae167662de3951d8e97394d14ddd8f5e50f874a336f08`.

The SDK now preserves an observed non-200 HTTP status if the multipart
producer also fails while writing the trailing field. Previously the stream
error hid the status. A deterministic early-503/full-source-SHA test proves
both errors and the same no-replay marker. Full SDK race passed in 32.804s,
with root vet and CLI build clean on the pinned offline image. The old
actor's HTTP status remains unknown; real 1 GiB and v1 acceptance remain open.

The exact pending-key GET-only continuation then passed on the terminal
actor without a writer, POST, marker release or cloud cleanup. A first
private auditor stopped at a mistyped manifest SHA, and a second stopped at
the local `noStore` budget constructor; both stopped before ledger change or
network. An offline copy of the original ledger proved the corrected
8 MiB/512-operation reservation, then the third, separately named plan
(`6c3df647d0aed3feced00dc4638098966746158be974b3f5024bcc0822573d82`)
passed. Normal verified-TLS SDK GET found provider ID `1515414708` at the
exact pending path, full 4194304 bytes/SHA
`39e2589bb2d9ba095bbee27555c6dbe8ceb5af32c9ef2e5e3dbd346c042b02b6`,
and the same ID/size/revision on the fresh post-close lookup. The original
pending marker and manifest SHA stayed exact. The cumulative ledger advanced
only by the conservative reservation to 15661531099 / 64000000000 bytes and
6039 operations, without refund. The unit remains failed, with 549 source
receipts/refs and no final/GC/purge; production RO PID/restart count is
unchanged. Private result SHA-256 is
`2e2ab4f3af55658a6d55f453fe5487c85ae9da1c9a4287f76ee55e81077632f5`.
The object exists now, but this observation does not settle why the original
multipart request failed. Any recovery needs a separately reviewed state
copy and must never repeat that POST.

## 2026-11-29 — predecessor proof and offline copied-state rotation

The pending block 148 has a committed predecessor; 48 retained staged records
cover only part of its 4 MiB. A separate bounded GET-only VPS unit read that
predecessor once, verified its original SDK upload receipt, provider ID
`1515353760`, full 4194304-byte SHA-256
`f43fe2f4b0afcec9ea9c436feb549f7f4bccfec9d221c3c40c3ba81a4e222bc7`,
and stable identity after close. The exact bytes were fsynced to a private
mode-0600 proof file. The action plan SHA-256 was
`16eaddb9075bedc6b7a6424d2476a4b8e25c511a32957328143a8ccc5a30a949`.
It made no POST or deletion, and carried the original ledger forward to
15669919707 / 64000000000 bytes and 6551 operations without refund. The
ledger file SHA is `40d278668dafc9ef04d5555b6bd63c2da3b81cf4cd2e7c11a4b6e4d5243e79b3`.

An independent private copy of the 108 MiB terminal actor matched every
original file before rotation. The sealed production CLI ran in a separate
mount namespace with that copy bound at the original absolute path, with
network and credentials inaccessible. It planned the exact local rotation,
SHA-256 `1ca4cc55131ed00a70dd41a5c22ed05599c85c065e3b6c79a6183b68e22f8492`,
then applied that one plan to the copy. The predecessor bytes and staged
records reconstructed the pending SHA. The copied manifest now has sequence
41534 and no active Volume pending; generation 41534 is retained as one
superseded intent with the original SDK marker SHA. The next generation is
41535. After application, a recursive byte comparison found only the copied
manifest and new plan file different; copied manifest raw SHA is
`57ad6fda344122417a7f0ae03166736540a248953287e02a82de623b63386c3e`.
The original manifest SHA stayed `461da438...`; its marker, ledger, failed
unit and production read-only mount remained unchanged. Both local rotation
units exited 0, without cloud access or a writer. Private plans and result
are retained under ignored `dist/large-one-owner-32ebe06/`.

This proves only that the copy can reserve an unused source generation while
preserving the uncertain upload evidence. It has not resumed Transmission or
published the 1 GiB file. The superseded intent and SDK marker still prohibit
automatic GC/purge. A later same-scope network continuation must carry this
ledger and avoid parallel state branches; the original failed actor must stay
retained. Fresh uninterrupted real 1 GiB lifecycle acceptance remains open.

## 2026-11-29 — independent current-build 1 GiB VPS actor started

A second fresh one-owner real-provider scope
`/_go_sberdisk_rwtest_v151lifecycle_759ec30623794cd3` was absent in an
independent GET-only preflight. Normal TLS profile and quota GET passed;
available bytes were 1055632348666, above the 5368709083-byte minimum.
The successful preflight JSON SHA-256 is
`2a555a1488d62f54eb772868ca38e36a03c215ad670af45001d6dca5e6728021`.
An earlier metadata-only preflight passed, while its first quota extension
stopped locally at the adapter constructor before quota/network; both
artifacts remain private. No preflight created a cloud object.

The current `3486f84` CLI and test binary were built offline, with SHA-256
`27b4afd2e982830511ae7751a2afa60a961816e881cd62aa7891da2217fc8da7`
and `901503370afd8898d9e2ccd76948fecf6498d367c2cd55a19d6becf548c7eb09`.
The one-use action SHA-256 is
`dcd217de9306fe37dbf35a2d68b0ae0639e02a0a0c5532819007352f25868afb`.
It bounds one 1073741787-byte stock file, one retained final, up to 1024
owned 4-MiB source objects and matching soft-delete/selective-purge effects,
64 GB cumulative payload, one CPU, 2 GiB RAM, no swap and a 44100-second
systemd runtime. The token stays in private tmpfs; no credential was copied
to the test parent. The prior consumed actor was not restarted.

Unit `sberdav-one-owner-live1g-759ec30623794cd3.service`, invocation
`c98bd4fafdc44d8184647fd4a2d53a02`, started once. Its first read-only
poll found MainPID 2629138, NRestarts 0, live stock test and the expected
9663676379-byte / 4099-operation conservative observer prepayment. The
production read-only mount was still active at its original PID 2123201,
NRestarts 0. The actor is **running** at this checkpoint, not an acceptance
result; observe the same invocation until it is terminal. Private action,
runner and binaries are retained under ignored `dist/vps-fresh1g-759ec30623794cd3/`.

The terminal collector for this invocation now verifies every manifest
current/retired source against its exact local SDK receipt path digest, ID,
size and SHA, in addition to hashing retained staged records. The same
receipt logic passed a read-only, network-free control on all 549 references
of the earlier failed `a784c560ecb94f2d` actor. Its manifest remained at
raw SHA `461da438146e98d5efcc1deb40f919820fedec69446effb26b7f96547e30388f`,
ledger at 15669919707 bytes / 6551 operations, one SDK pending and no
GC/purge. This strengthens local provenance evidence for the 549 confirmed
sources but does not establish a receipt for the separate uncertain pending
object. The new actor was still running at 32.1% when checked; the collector
has not run on it yet.

## 2026-11-30 prepared fresh 1 GiB validation

The next fresh VPS candidate uses source `4143a91` and the same
1073741787-byte deterministic seed. The sealed prepared inputs contain
the native CLI, the exact stock lifecycle test and a separate GET-only
preflight. The runtime profile is one CPU, 2 GiB RAM without swap,
one final and at most 1024 owned 4 MiB chunks, with a cumulative
64 GB payload cap. The production read-only mount stayed active.

The preliminary preflight ran as the service user with the token bound
read-only from tmpfs. Invocation `e0120618a4a3435087efc5ad67a2aeb0`
exited 0. It verified the API profile, the proposed scope's absence and
sufficient quota. The proof SHA-256 is
`0a033157807aaf30028226373712c001f5575f7c6875ffe90dc8d7a5151012dc`.
The actual run consumes its own current GET-only preflight after the
independent quota observer on the earlier 937-source purge finishes.
There is no new live action or cloud object at this checkpoint.

The offline action sealer pins the binaries and the prior purge's exact
terminal proof. A synthetic complete proof passed. The controls refused
an incomplete purge, a different invocation, a quota delta one byte short
and a colliding scope. The runtime and checks are in the ignored directory
`dist/fresh-one-owner-1g-4143a91-prepared/`.

## 2026-11-30 complete one-vCPU offline 1 GiB lifecycle

The sealed `cf69d96` runtime exited 0 after 8797.31s. One stock
Transmission writer published the 1073741787-byte file, verified the
original 788 sources and their 3305111552 bytes, and confirmed every
soft delete and selective purge. The test verified exact quota return,
the retained old descriptor, ordinary SDK full SHA-256 and the full cold
kernel SHA-256 with EROFS. The cold phase used 1025 payload GETs. Both
mounts closed with no remaining FUSE entries.

The network-disabled container had one vCPU, 2 GiB and no swap. Its
cgroup peak reached 2147803136 bytes. It recorded 80771 memory-limit
events and zero OOM events. After publication, samples showed around
95 MB of anonymous memory and 1.92 GB of provider-emulator file cache.
The final ledger was 39074299497 of 64000000000 bytes over 27251 attempts,
including the original observer prepayment. Major checkpoints were
publication at 16:28:31 UTC, soft-delete completion at 17:12:59 UTC,
purge completion at 17:44:37 UTC and cold read completion at 17:50:53 UTC.
The fresh provider lifecycle remains a separate gate.

### Fresh provider lifecycle with the connection-reset retry

Once the earlier quota audit passed, a separate GET-only preflight
rechecked the fresh root's absence and available quota. Its SHA-256 is
`4220bacb01798ee2deb876f15e37de0a4d4dbd0f9328f8bd49051a5191be4d16`.
The sealed `d098fc4` one-use action SHA-256 is
`b5807fd43bcb8887d6320bd35c3eba18e0772f795bf243ce6ba52453eaf828eb`.
It retains one final and allows up to 1024 owned source objects and
matching cleanup effects, with a 64 GB cumulative transfer limit,
one CPU, 2 GiB and no swap. The original credential is bound read-only
from tmpfs.

Invocation `4ed18a88f2644c82adec965b5511ade3` started the original
owner and stock client. The first ledger checkpoint recorded the
9663676379-byte, 4099-operation observer prepayment. A separate
terminal collector is active in invocation
`4ea82dae59c14481986fe36ac95e4907`. It will verify teardown and local
evidence with the credential directory masked. The full provider lifecycle
and final SHA-256 remain pending.

#### Terminal result and multipart diagnostics

The actor exited 1 after 4638.94s. Stock Transmission stopped at 60.8%
after write EIO. ChunkFUSE logged an uncertain upload with 4194304 source
bytes read and `stage=other cause=other`. The SDK pending v2 record contains
the full source SHA-256. Its path digest and source SHA-256 match the Volume
pending entry for block 56. This establishes local read progress. The
provider outcome remains unresolved, and the original actor stays frozen.

The separate terminal collector confirmed 6647 inventory entries,
210 current and 247 retired refs with 457 matching original owner receipts,
6144 staged records totalling 100646913 bytes, and no final or GC/purge
transactions. The ledger stopped at 14541651931 of 64000000000 bytes over
5262 operations. Peak memory was 244506624 bytes with zero memory events.
The mount and cgroup were absent. The production read-only service retained
PID 2123201 and zero restarts. Terminal review SHA-256 is
`78b0e4a2e13b31898a81bc3b98039a1cd0abe59696edc127bd41e2ebfc808a42`.

ChunkFUSE now logs the SDK's fixed multipart producer stages for writing
headers, persisting the source checksum and writing the trailer. The old
diagnostic emitted `other` for all three cases in the negative control. The
updated diagnostics preserve EIO, upload quarantine, the source byte count
and redaction of private values. Focused Linux FUSE and SDK race passed in
1.046s and 1.111s. ChunkFUSE vet and owner build passed with zero memory
events. The new logs cannot recover the stage of the original VPS failure.

#### Independent GET-only review of the uncertain upload

The separate VPS invocation `01542696d9334c0080a251af4ce42672` observed
the pending path as provider ID 1519176672 and its predecessor as
ID 1519058170. Two complete parent scans confirmed stable IDs, lengths
and revision fields. Two 4194304-byte reads matched both original SHA-256
values. Applying the 64 recorded stage overlays to the exact predecessor
also reproduced the pending source SHA-256. The unit exited 0 in 7.938s
with ten listing pages and two body reads.

The independent local audit rechecked all 6647 original inventory entries
and the separate one-use journal. Audit SHA-256 is
`d7749a7ae7760425b1b9f6d0e6d099054565f4ee9a0f9293ada5ddd869fa611c`.
The observer's copied ledger reserved 16777216 bytes and 128 operations,
ending at 14558429147 of 64000000000 bytes over 5390 operations. The
original Volume intent and SDK pending marker stay quarantined. The GET
proof identifies the stored bytes. The SDK owner receipt and a reviewed
local recovery required for stock resume are still pending.

#### Read-only FUSE startup recovery on the exact copied checkpoint

The packaged `475c9e8` owner opened a separate copy of the failed actor's
state at its original paths in a private mount namespace. Invocation
`b974a7fed50644968818a503df7ee012` performed the standard GET-only Volume
startup reconciliation. All 4194304 bytes of block 56 matched the original
SHA-256 through kernel FUSE, and a write open returned EROFS. The owner
exited 0 and unmounted in 8.31s. Memory peaked at 33923072 bytes with zero
memory events, under half a vCPU and 512 MiB without swap.

Only the copy's manifest and cumulative ledger advanced. The committed
block replaced its predecessor, which moved to Retired, and exactly 64
verified staging records were pruned from the copy. The SDK pending marker
and the 6548 other copied files were byte-identical. The audit rehashed all
6647 original entries, and proved teardown and cgroup absence. Its SHA-256
is `55da1f97273605da5d21d11a00f341149d63779714fbbd38e26f256d942a9aa9`.
The copy carried the independent observer's spend forward and added one
4194304-byte GET, reaching 14562623451 of 64000000000 bytes over 5391
operations. This proves kernel access to the recovered bytes. Stock resume,
the SDK owner receipt and cleanup for this failed generation remain open.

#### Prepare the source checksum before block upload

ChunkFUSE already has each immutable block in memory before upload. Its
SDK path now puts the full source SHA-256 in the original durable
pathname claim before session dispatch, with pending format 4. The
multipart producer checks the same digest while consuming the buffer and
continues into the trailer without a journal write between them. The
format records the intended bytes from the start. Read counts in the
transport diagnostic report what the producer actually consumed.

Existing streamed upload callers, including ordinary final publication,
keep their checksum update and journal formats. Successful block uploads
still produce version-1 owner receipts after provider acknowledgement
and metadata confirmation. A lost session response leaves the original
format-4 marker, creates no owner receipt, and refuses replay after
restart. The existing rotation CLI can review either block marker
format against the same exact staged reconstruction.

Full root and rclone Linux race, both vet checks, focused FUSE recovery
and diagnostics race (32.419s), FUSE vet and owner build passed in a
2 GiB network-disabled container with zero memory events. The SDK test
verified the digest at session dispatch and found the same marker inode
after the multipart trailer, then checked both successful receipt and
lost-session quarantine. The real provider behavior with this build
requires a separate lifecycle run.

The explicit stock/kernel race profile passed with 33554469 final bytes
in 224.50s. It verified all 15 source receipts, 15 soft deletes and 15
selective purges, then read the whole final and verified EROFS through a
fresh mount. The cold phase used 35 payload GETs, including its deliberate
exact-range retry. Peak memory was 361451520 bytes and all memory events
were zero on one CPU and 2 GiB. The first test wrapper failed locally
because it omitted the path to the prebuilt CLI, and that result remains
in the test evidence. The Windows/amd64 CLI and SDK test binary built from
the sealed `058fa3b` source, and the two prepared-source cases passed on
Windows in 0.05s.

The new one-owner provider actor uses `058fa3b`, invocation
`b055a2d657874be5adc37594140bb58f` and independent terminal observer
`a230cea6895b4595b337fd26472dfd89`. A fresh GET-only preflight verified
authorization, scope absence and quota. The action SHA-256 is
`a3b0c49e3a60cd6e79d416e08f03189902adac67a00423cc35f33594b18d383c`.
It caps the provider trial at one file of 1073741787 bytes, 1024 exact
owned 4 MiB objects, 64 GB cumulative, one CPU, and 2 GiB without swap.
The observer prepayment remains 9663676379 bytes and 4099 operations.

The independent local marker observer, invocation
`edc2da80d0324ce3a472fd9f42ec636e`, saw a complete prepared version-4
marker transition to the identical source SHA-256 in a durable version-1
owner receipt and the committed Volume reference. That SDK pending marker
was released. The observer made zero provider calls, and its report
SHA-256 is `d5d7ae1feec67b78e7dab274841fed7fe17af7bf1eefac185b929f6f3f2a4c70`.
The earlier observer failed locally on an incorrect regex length for
the Volume ID. The same stock process remained active and had 13 owned
receipts at the 11.6% check. Full stock, publication, cleanup and cold
read acceptance remains pending for this invocation.

#### Require a complete listing before treating a path as missing

`Find` and `FindFirst` synthesize their missing-path error only after a
valid listing is exhausted. An HTTP 404 from `GET /files` can interrupt
any page. SDK mutations, ordinary publication admission and legacy
chunk cleanup now use the synthetic result for absence. A listing
failure before an upload session follows the existing no-dispatch
path, with durable marker release and preserved cumulative spend.
An HTTP 404 during mutation confirmation remains an error.

The old SDK attempted a session POST after an HTTP 404 on either the
first or second page. It also reported a soft delete as successful
when the fixture retained the original active ID and its follow-up
listing returned HTTP 404. The old ChunkFS adapter admitted an
ordinary publication on the same listing error. These three controls
are retained. The corrected checks distinguish the API failure from
an empty valid listing and preserve prior local ownership evidence.

Full SDK race passed in 34.069s and full ChunkFS race in 117.815s.
The rclone race suite, all three modules' scoped vet checks and the
ChunkFUSE owner build passed. The focused FUSE run took 21.446s
including the stock final-through-purge smoke. In the TLS failure
fixture, the block and final attempts issued no session or multipart
POST, preserved the staged or committed source, then succeeded on an
explicit retry after a valid listing. The isolated Linux container
exited 0 with 1019383808 peak bytes and zero memory events.

Windows/amd64 and VPS loopback tests also passed. VPS invocation
`42995addffa248058fc2be0fc6fbd257` exited 0 in 1.284s with half a
CPU, 512 MiB and no swap. It recorded 20717568 peak bytes and zero
memory events, with the credential path and external network masked.

#### Stream path lookups and reject inconsistent pagination

`Find` now scans one decoded page at a time and retains only its first
exact basename match. It still validates all pages before returning.
`FindFirst` shares the paginator and still stops once it observes a
match. With no match, a changing last-page number, changing total or
incomplete positive total returns the existing pagination error.
Older responses without a total remain supported. These checks detect
inconsistent metadata and counts. They do not give the mutable provider
listing snapshot isolation.

The old SDK attempted a session POST after the provider reduced the
last-page number mid-scan. The new SDK made two complete read-only
attempts, refused dispatch and durably released the unstarted marker.
Other fixtures exercise a changing or incomplete total and confirm
the early-presence and full `Find` contracts.

A one-CPU paired benchmark scanned 937 synthetic entries with signed
URL-shaped metadata. Both builds made exactly ten GETs per lookup.
Across three runs the baseline allocated 2147135–2147137 bytes per
lookup and the new implementation 1831722–1831724 bytes. Benchmark
elapsed time did not improve in this run.

Full SDK race passed in 40.651s. Rclone race, focused ChunkFUSE race
in 41.046s, all scoped vet checks, owner build and Windows focused
tests passed. The one-CPU Linux container exited 0 with 883777536
peak bytes and zero memory events.

A separately reviewed one-use GET-only VPS test used the original
pinned manifest and receipt from the retained 512 MiB scope. It observed
the original source in one early GET, verified the same ID and size
with six GETs, then proved a fresh unused basename absent with another
six GETs. All 13 responses used verified TLS. No file body, writer or
mutation was used. The pinned manifest and journal digest matched before
and after. Invocation `7188d14116934c1aa8e643d74698abf5` exited 0 in
7.404s with half a CPU, 512 MiB and no swap. It recorded 31633408 peak
bytes and zero memory events. The one-use action SHA-256 is
`f2d69466676ac42effe2269bace40aeb7d5e03ea713b6dd2a9ec23eaa44e5454`.

#### One delayed GET retry before dispatching an upload session

The target lookup retains the original durable pathname claim and
starts each attempt at page one. The existing 200 ms retry stays
available for the first non-HTTP lookup failure. When both failed
lookups report a recognized transient network error, one last lookup
waits two seconds and uses the same operation context. Eligible failures
are connection reset, EOF, timeout or temporary DNS failure. A malformed
listing, HTTP error, TLS verification failure or permanent DNS failure
does not qualify for the extra delayed lookup. Dispatch still requires
an exact successful absence check.

The bounded retry now also accepts connection-aborted/refused, host/network
unreachable and closed-socket errors from the SDK's fixed transport
classifier. It still permits only the same initial retry and one delayed
fresh-connection retry; these errors do not authorize a session POST unless
a complete subsequent listing proves the exact name absent. End-to-end tests
cover connection refusal and network-unreachable recovery, alongside refusal
for HTTP, cancellation and unclassified failures. The provider-side cause of
the earlier live preflight failure remains unknown; this change does not
claim to explain or reproduce it.

The old-code control stopped after two connection resets and issued
zero POSTs. The new SDK can start its first session after a valid third
lookup. If that first POST has an unknown outcome, the original marker
remains and a repeated call refuses dispatch. Persistent GET failure and
cancellation leave no session and release the claim durably. Diagnostics
report a fixed connection-reset category without the URL or cause text.

The exact underlying cause of the earlier real upload-preflight
transport failure remains unknown. The existing VPS actors keep their
original builds.

Full SDK race passed in 44.925s, and full rclone race and vet passed.
The nominal FUSE regression passed
in 19.827s. The separate stock/kernel verified-TLS fixture truncated
two metadata bodies while the first block's prepared marker was
present. Stock finished normally. All four source and three final
uploads used exactly seven session and seven multipart POSTs.
Cleanup and cold EROFS passed. The fault run took 16.911s with vet
and owner build passing separately. The one-CPU container exited 0
with 906674176 peak bytes and zero memory events.

Windows/amd64 focused tests passed. Native VPS invocation
`9bd0adc4a6154558b6e3df9ddce8c26a` exited 0 in 6.282s with half a
CPU, 512 MiB and no swap. It used loopback fixtures, inaccessible
credentials and no external networking. Cgroup peak was 18509824
bytes and all memory events were zero.

The extended classifier and preflight retry cases passed Linux race and
vet, then passed natively on VPS from the current SDK test binary in
10.987s. That unprivileged unit used a private network, 20% CPU, 768 MiB
and no swap; no credentials or provider API were available. Test binary
SHA-256: `dc02946623a43d6f11152a606ab2082aa7e6d53bc5c81be08b8a729daf4e1bd3`.
The binary was removed after the run. These controlled errors exercise the
retry boundary but do not identify the cause of the earlier real failure.

A separate regression injects a connection reset on page two after page one
has returned a nonmatching item. The retry requests page one again, completes
page two, finds the target and dispatches no session POST. Host, Linux race
and native VPS runs passed. The VPS unit used `PrivateNetwork`, user
`sberdav`, 20% CPU, 768 MiB and no swap; it completed in 1.480s without
credentials or provider API access. Test binary SHA-256:
`ec4ede90c8be855b64555933cc3bd936aef53e2f611d6e643fe7f8a40eef1ff8`.
The binary was removed after the run.

### Terminal result of the prepared-source provider actor

The original `058fa3b` stock and owner published a verified 1073741787-byte
final under provider ID 1519477982 with SHA-256
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
The 1 GiB stock, original source audit and publication passed their
individual gates. At 01:49:49 UTC on December 1, the mounted GC worker
reached its two-hour pass deadline and the overall actor exited 1 in
19680.02s. The failure occurred two hours after publication verification.

The original 826-source GC transaction confirmed 740 soft deletes and
retained one uncertain intent for ID 1519415424, including its pre-delete
receipt. The other 85 source objects have no recorded delete attempt.
The manifest retains 86 source references, no staged records, and the
original verified final. SDK pending uploads were zero and purge never
started. Preserve the uncertain operation for read-only observation and
never replay its DELETE.

The independent collector matched 1622 filesystem entries, including
827 upload receipts and all 86 retained source references. It confirmed
mount and cgroup absence. The original ledger retained 35571892002 of
64000000000 bytes over 11010 operations, with 274690048 peak bytes and
zero memory events. Production remained active at PID 2123201 with
zero restarts.

| Retained evidence | SHA-256 |
| --- | --- |
| Terminal review | `70e2bbe2c80c03c1fe6b860ff0e96ac649afca48cad65e9ea3c42b8c4b1d8c8e` |
| Original terminal inventory | `89fb8745934c6bbd45a9202e9d583cfadb4eeb6ca222fad143e5c08c2a7d9616` |
| Original GC transaction | `f7e46245dc92523c7bcfca91e8e0c3b93dc0dfa6a3e0168e182efd5936181fc6` |
| Prepared copy-only recovery action | `5dc02bbaf795748ca6fbacec0c22a31afd7dde4724199ffc5e85169bda83564c` |

The recovery preparation rehashed the original 1622 entries and recovered
the exact embedded GC plan from the transaction. Automatic approval review
rejected dispatch of the recovery command with the live credential and
unknown DELETE intent. The original actor and its evidence remain frozen.
The prepared recovery has no provider execution or disposition proof.

A separate verified-TLS observer confirmed that the exact original
1519415424 is in Trash with its original name and 4194304-byte size.
Complete parent listings bracketed the Trash proof and confirmed active
absence. The same observer matched the protected final ID and size.
Its transport allowed only the scoped listing GETs, with no writer,
file download or local GC reconciliation. Invocation
`3a9b1abcec3c46f589a1745a7c26555e` passed in 6.01s using 13 GETs.
The separate 96-GET reservation must be carried forward before any
continuation. Peak memory was 31346688 bytes with zero memory events.

The post-run inventory again matched all 1622 original entries and the
original ledger. Local state still contains 740 confirmed attempts,
one intent now observed in Trash, and 85 unattempted sources. The
prepared CLI recovery has no dispatch marker. Neither runner is reusable.

| Observer evidence | SHA-256 |
| --- | --- |
| One-use action | `8654af1a3a06768109e25d1e09624e03d9145e7ee27037282359c6d9992d67b8` |
| Terminal log | `8822598e4eac49dcb8f390952d96776ad591c4f574346edfd6d15c25beb7e59b` |

### Separate deadlines for mounted large GC

The mounted version 4 GC policy gives admission and the independent final
and source proofs a two-hour window. The serial phase starts its own
two-hour window after those proofs. It includes the Volume's final reread
and each exact-ID DELETE, confirmation and durable local commit.
Owner cancellation and any earlier caller deadline apply to both phases.
The startup recovery caller still imposes its own two-hour overall limit.
The final local cleanup receipt has a separate five-second bound under
the same owner context.

With five minutes left on the effective serial deadline, the worker stops
before persisting the next source key or DELETE intent. Earlier confirmed
effects stay durable. The stopped transaction stays behind its existing
fence and uses the existing GET-only recovery and explicit resume flow.
The fixed diagnostic is `cause=delete_window`. Provider errors after
source admission continue to preserve any uncertain intent. Legacy GC
and manual pass limits keep their existing deadlines and authority.

The isolated regression verified a fresh delete deadline after proof,
zero delete dispatch and no source intent at the cutoff, GET-only recovery
and subsequent cleanup of the untouched sources. ChunkFS race passed in
125.880s and focused ChunkFUSE race in 105.815s. Both vet checks and the
CLI build passed with a one-CPU, 2 GiB and zero-swap container and zero
memory events. After bounding the local receipt separately, the exact
final code passed the deadline regression, automatic GC/purge and
recovered startup tests under race, along with vet and CLI build.
Real-provider 1 GiB acceptance remains open.

On 2026-12-03, mounted large GC gained `CHUNKFS_GC_PROGRESS`. It records
`phase=verification` after the transaction's local admission and before
its final and source proofs. `phase=executing` follows the durable
execution transition. The Volume still verifies the final before its
first source intent. Both events carry only aggregate source counts and
byte totals. Confirmed deletions are recorded in the existing receipts.
The focused Linux race suite passed in 10.150s, including budget
refusals, the independent delete deadline, exact final identity, and
lost-response recovery. Vet and the CLI build passed in the same
offline one-CPU, 2 GiB test with all memory events at zero. The active
native 1 GiB test uses its original sealed binary.

The native VPS race run of `394b2e6`, invocation
`ab46bd9c339d436988eae5a221328c92`, passed the deadline regression
and stock Transmission through automatic GC, purge and cold FUSE.
The verified-TLS loopback provider confirmed 15 source deletes and
purges. The mount read all 33554469 final bytes with full SHA and
`EROFS`. It used 34 cold payload GETs. The kernel fixture passed in
237.19s on one CPU and 2 GiB with swap disabled and credentials masked.
The cgroup reported 338644992 peak bytes, zero memory events, and the
test verified mount absence before its successful exit. The earlier
candidate passed the same isolated profile in 237.37s with 13 sources.
An independent host check confirmed both test cgroups were gone and
the production read-only service still had its original PID, invocation
and zero restarts.

The follow-up gives the per-source cutoff its own optional GC store
interface. The existing backing-store admission check runs once per
source as before. Full ChunkFS race passed in 127.077s. The focused
ChunkFUSE race matrix passed in 12.156s, including cutoff, recovered
startup and lost-response no-replay. Both vet checks and the CLI build
passed, with zero container memory events.

| Native evidence | SHA-256 |
| --- | --- |
| Race test binary | `044de8ceafe3e4c1d6ad3671241eeeb59842ff7f1fec93f7203ce32545a9deff` |
| Owner binary | `328660d3927985974ca8560c68e040866f4901757edeb10cdb2a6752809f5aaa` |
| Terminal log | `4c5c02d2111b017581bc6168704c4544f15a57d5aaaf6b49d5efa628f53701c3` |
| Cgroup metrics | `5030c07b5a1d98d78aea6fd49b51c9117d5aa000944e8407fc34bd6987a38c09` |

## 2026-12-01 fresh real 1 GiB actor with separate GC deadlines

The sealed `b043366` native build started a fresh one-owner stock
lifecycle at 04:45:20 UTC. The proposed scope was absent in the live
GET-only preflight and the provider reported sufficient available
quota. The test received the existing tmpfs credential through a
read-only bind and ran as the private service user on one CPU and
2 GiB without swap. The working read-only mount kept its original PID
2123201 and zero restarts.

The one-use scope is `/_go_sberdisk_rwtest_v151lifecycle_0af4c89ff90340b1`.
The action admits one 1073741787-byte retained final and at most
1024 owned 4 MiB sources. The transfer ledger starts with the
9663676379-byte and 4099-operation independent observation reservation
under its 64 GB and 50000-operation limits. GC and selective purge
are scoped to exact owned sources. The previous actors and their
ledgers remain separate.

The original systemd invocation
`7ea317f583c54618be9c8a2b0ea72dfc` started as PID 3157800 and
consumed the action. The verified startup sample recorded stock
progress of 17.0 percent, no source receipts yet, and 258478080
peak memory bytes. Acceptance requires its terminal final SHA,
owned GC and purge receipts, net quota, and cold FUSE SHA and EROFS.

| Fresh evidence | SHA-256 |
| --- | --- |
| Source archive | `bafa9f76da8d0eb3e19a9e94fa2a3b196bfe9274f53b14a4695c107372da0c1f` |
| Read-only preflight proof | `0a2f3f9f5f31e2c1a88f62d5a26f4c32fc6332c41be16bddeebcaf9482237b80` |
| One-use action | `5a5f2d2ebaef798ea7a7a39b102f15572de4e2aa08a1e78aa5309a0f6d0ce154` |
| Test binary | `30445997233432348a2fcdbaa3fe5121acb08af526390d0c63ff018871d02110` |
| Owner binary | `4bfaf7ba235d0cf8f52cd7a0a7abba5ecdafd3d445484b2b3840ff19f9691303` |

### Terminal visibility failure and independent GET disposition

At 05:16:10 UTC the fresh `b043366` actor stopped during stock
transfer at 42.6 percent. The provider diagnostic was
`stage=visibility cause=pagination uncertain=true http=0`.
The failure follows acknowledgment of the multipart response.
The exact rejected page or listing condition was unavailable.
The controller exited 1 in 1850.17s. No final, GC or purge started.

The offline host audit verified 6330 original entries, 160 matching
source ownership receipts and 6125 staged records totaling 201310209
bytes. The registered job has zero attempts. Volume and SDK version 4
each retain the same pending block 123. No predecessor exists.
The audit reconstructed all 4194304 pending bytes from 34 exact staged
records covering 2621440 bytes and zeros in the other positions.
The computed digest matched the prehashed SDK marker and manifest.
The original mount and cgroup were absent, peak memory was 333565952
bytes and all memory events were zero. Production remained active
at PID 2123201 with zero restarts.

The separate GET-only observer ran with the original state read-only
and no SDK writer. It scanned four metadata pages across two complete
listings and streamed exactly 4194304 bytes from provider ID 1519853312.
The full SHA-256 and the identity observed before and after the
download matched the pending claim. The invocation
`b4192c827a2a488a8bdbc076ca267d5b` exited 0, and a separate host
check rehashed all 6330 original entries. The unknown upload was
observed in cloud storage. Both local markers and the original
11010047963-byte, 4420-operation cumulative ledger remain frozen.
The observer carries a separate 4194305-byte and 65-operation
reservation for any later approved continuation.

| Terminal evidence | SHA-256 |
| --- | --- |
| Controller | `75798f8bbefb6bb322b646593dde48adc3eb6ba609f749439d62dfea78a277af` |
| Host terminal review | `0ae752ef88140061427c438f542880a6babbdcf4eaa96286bd117146322a01b0` |
| Original inventory | `ad535d2fefee01c30885703b181b789eb15fe6dcf7a8bcd3363571e1e8fce2c7` |
| Original ledger | `9be7d01a7260284c036dd5a9ad22c2c8aa8e8c1d044cf1b8b9523f847acff1fa` |
| Observer action | `e893e1a78df56c05b7ceb98118969716d82aeb26259652d87de4c1a01c385129` |
| Exact GET disposition | `fc3b987dd00a3b4308dc4cef19eaa6b6f8d461c2f9ee91c46b477dd8d6d4652d` |

### Bounded retries for post-acknowledgment list observations

After an acknowledged multipart result, a pagination error now
consumes one existing visibility poll and restarts the independent
GET lookup at page one. Each scan keeps its original consistency
checks. A successful lookup still needs the exact name, path,
provider ID and size for durable ownership. Persistent pagination
failure keeps both the classification and pending claim. The limit
remains 12 observations and the upload session and multipart POST
each dispatch once. The general lookup, upload preflight and other
mutation visibility rules use their existing behavior.

The focused SDK test returned inconsistent totals across two pages
and then exposed the exact object on a fresh page one. It verified
one session, one multipart request and the original ownership receipt.
The persistent case used exactly 12 scans, retained the pending SHA
and refused an attempted second upload. SDK and ChunkFS race passed
in 66.282s and 143.225s. Focused stock FUSE, writer-free GC recovery,
automatic purge and cold verification passed in 31.039s. Vet and CLI
build passed with zero memory events in the isolated container.
Fresh live acceptance of the changed upload path remains open.

### Fresh provider run of the bounded visibility retry

The sealed `71e7113` build started a new real 1 GiB lifecycle at
05:33:28 UTC on one CPU and 2 GiB with swap disabled. The verified-TLS
GET-only preflight confirmed the fresh scope
`/_go_sberdisk_rwtest_v151lifecycle_ae84e5e9bb0f4946` was absent
and available quota exceeded the plan. Invocation
`78e76d36ca3a4388a57388408adaeb56` ran as PID 3166867 and initialized
the 9663676379-byte and 4099-operation observer reservation in its
64 GB ledger. Both previous test runtimes were terminal.
Production RO remained active at PID 2123201 with zero restarts.

| Fresh evidence | SHA-256 |
| --- | --- |
| Source archive | `5871366b688d7146bbd28b75eac8e5f17839199563467fee368c563b85713432` |
| GET-only preflight | `cebede1c1d09e4dd6c85595eafb08f7e0cc3a844526129cb9cc811256c20e5c6` |
| One-use action | `2359d0440f609468c67504f316e742f1b69d65f5be9ea2996f6eb85cf7d6b8d3` |
| Test binary | `a3b4450b6a9d422c8085d487a8d14472d06272e025841e16321be367ae3cdb8a` |
| Owner binary | `98848c5e971630ad73ee5c3795861a5da1da004228c14fa40d0ec3d2f3f778e5` |

The same invocation passed the prior actor's 42.6 percent failure
point and reached 55.1 percent of Transmission's transfer. The host
observed 249 original source receipts, zero pending upload markers
and a 342687744-byte memory peak. The ledger recorded 11966349275
of 64000000000 bytes in 4648 operations. Production RO still used
PID 2123201 and zero restarts. Terminal final, source cleanup and
cold-read proof are pending.

The terminal collector now verifies the sealed controller in the
tools directory used by native systemd. The older state-directory
layout remains readable when the tools copy is absent. A mismatch in
the tools copy stops collection even when a matching older copy
exists. On the VPS the active PID's controller path, preflight and
both binaries matched the sealed action. The collector's terminal
gate refused the active invocation and created zero evidence files.
The corrected collector is staged in the separate private audit
directory for this invocation.

### Persisting the multipart response boundary

The upload journal now records a complete successful multipart
response in the same pending marker before the first visibility
lookup. One atomic rename and directory sync carry the prepared
source digest and acknowledgment together. A truncated response
or an additional JSON value leaves the old pending marker. All
existing pending formats remain readable. The separate exact-ID
ownership receipt still governs release and cleanup.

The frozen `b043366` actor remains in its original format. Its
read-only SHA proof and service diagnostic are the retained evidence
for that earlier boundary.

The SDK race matrix covers a complete response, a body interrupted
after valid JSON and additional JSON. It checked the exact source SHA,
pending disposition and single session and multipart counts. In the
kernel fault matrix, the first multipart response byte kept the flag
unset and the first visibility GET observed it set. Both owned
SIGKILL cuts preserved the original marker on cold recovery and
refused a new upload. The confirmed-marker case still settled only
with the separate original ownership receipt.

Full SDK and ChunkFS race passed in 64.387s and 135.427s. Full rclone
race, both vet runs and the CLI build passed. Focused FUSE race passed
in 43.647s, including earlier request cuts, unknown-HTTP shutdown and
ordinary automatic cleanup. Both containers ended with zero memory
events. Live validation of the new journal field remains open.

### Rejecting repeated provider IDs when proving absence

Two listing pages can report the same total and repeat a positive provider ID
when the listing shifts during a scan. The SDK now rejects that scan
as invalid pagination if the requested basename was absent.
The rule also applies when the provider omits the total. An exact
presence match still uses the existing lookup rules.

The upload preflight regression reproduces two pages with a consistent
total of two and the same provider ID. Before the fix the SDK sent an
upload-session POST. With the fix the two bounded GET scans return a
definite non-dispatch result and release the pending claim. The test
observes four GETs, zero POSTs and no source read.

Full Linux root and rclone race and vet passed. The two focused FUSE
tests passed in 17.651s, covering the ordinary stock automatic
lifecycle and a failed lookup before session creation. ChunkFUSE vet
and CLI build passed with zero cgroup memory events. The running VPS
actor uses its earlier sealed binary.

### One additional observation after a transport failure

A transient metadata transport failure after a complete multipart
response can use one additional observation from page one. The SDK
uses the existing upload preflight transport classifier and the same
12-observation visibility budget. HTTP 403, new write operations and
other mutation types retain their existing handling.

Two regression cases truncate the first `/files` response after a
durable multipart acknowledgment. A successful second GET confirms
the exact provider ID and writes the original SHA ownership receipt.
Persistent truncation leaves the same declared SHA and acknowledgment
in the pending marker and returns `visibility/unexpected_eof`. Both
cases reach one session and one multipart POST. A repeat upload after
the persistent failure is refused.

Full Linux SDK race took 53.798s. Rclone race and both vet runs passed.
The focused kernel race took 21.814s, covering the multipart-response
SIGKILL and cold recovery boundaries and the stock automatic lifecycle.
ChunkFUSE vet and CLI build passed with zero cgroup memory events.
This change was tested offline.

### Fresh connection for the final upload preflight

An active HTTP/2 stream can keep a shared connection in use while its
file listings return truncated response bodies. A controlled verified
TLS fixture reproduced this before the upload session. The old SDK
made three metadata GETs on that connection and started zero sessions.

When two complete preflight scans fail with recognized transient errors,
the existing delayed scan now starts at page one on the separate fresh
read client. It keeps the same TLS settings and retry limit. The fixture
observed two GETs on the original connection and one fresh GET. It then
reached the first session POST, retained the original pending marker
after HTTP 503, and refused a repeated upload. The original active
stream stayed open throughout the proof.

All focused upload-preflight tests passed twice under Linux race in
18.188s. The first corrected-transport run is retained because its TLS
fixture address violated the test-only HTTP upload endpoint contract.
The final fixture gives the synthetic session its own loopback endpoint.
The same focused tests passed on the target VPS with loopback networking,
credentials inaccessible, a quarter CPU and a 256 MiB memory limit.
Its cgroup peaked at 3682304 bytes with zero memory events. The active
provider run continues using its sealed earlier owner binary.

The full SDK and ChunkFS race suites passed in 72.950s and 161.692s.
Rclone race, vet in all three modules and the owner CLI build passed.
The two focused FUSE checks covered source preservation before session
dispatch and the stock automatic lifecycle. The Linux regression
container recorded zero memory events.

| Private result | SHA-256 |
| --- | --- |
| Focused Linux race log | `0b18d23d9a7cd521b913f125a6dd9d2e697fc8ad045e5fd630417314bf8d7567` |
| Initial fixture refusal | `06b781dd921b4b8255d245fadd6539e0f1db53b8a8e676c70d91546388c1e154` |
| VPS SDK test binary | `20b43c4e470b5a2012a85f1bf895cf20198ab9c77be0832362837622c5ff8717` |
| VPS loopback log | `ad26d41636c0806d478da634e42fe7ab6dfacfaa5d25f578a77ddec35dccc433` |

### Prepared one-owner bundle with the HTTP/2 recovery

The `51f0940` source includes the reviewed body timeout retry and
the idle GET connection retirement. Its new one-owner bundle uses
scope `/_go_sberdisk_rwtest_v151lifecycle_b9957f0158eb49fd` and the
same 1073741787-byte file, 4 MiB blocks, 192 MiB stage, one-CPU
and 2 GiB ceilings. The 64 GB ledger and original observer
prepayment geometry are unchanged for this profile.

The network-disabled native build passed vet and pinned the
preflight, owner, test and controller. The local sealer accepted
the expected fixture shape and refused five changed preflight
cases. The prepared review retained the preflight-pending and
dispatch-disabled flags. The VPS matched seven staged file hashes,
including the terminal collector and journal verifier. The scope
preflight, action, runtime directory and service are still absent.
The live 608 MiB invocation holds the independent quota window.

The separate `2047005` offline 1 GiB run completed stock transfer
and entered the held callback source proof. At that checkpoint
memory accounting was dominated by roughly 1.95 GB of local emulator
file cache with 96505856 anonymous bytes. Memory-limit events were
present and OOM counters were zero. Full terminal proof is pending.

| Prepared 1 GiB input | SHA-256 |
| --- | --- |
| Source archive | `1bb122d02025dde876732673e10877333b25dc8e2cd4b01928b27a42aeb1b4f5` |
| Artifact review | `d99545571ef21a80ed9cd4431288c4b1a397c5c122f19bc4e8389d4015ef9b54` |
| Owner | `26d75b5214d458fa9af49e9eda25181dfc99ea13a048c6d936cc69edc43ca81b` |
| Test binary | `06a35c5c082182af4250ac11fb247084b5ba4f3e535a09a2e3248da91691a0f4` |
| Preflight executable | `1a4ebb446fe3fb0b88f9d755b5c302f4a0af890e4f374da72c14a840ef8fb069` |
| Controller | `e30ac8ebf8efade8b3ea56e51d4ca3edca3ab4a0385934334705a62a8d417a13` |

### Current one-owner bundle with independent signed retry

The `d240b85` native bundle includes the independent TLS connection
for an admitted signed GET retry. It is staged on the VPS for fresh
scope `/_go_sberdisk_rwtest_v151lifecycle_f9db64987ea24028`.
The original file geometry and actor limits carry forward. The
1073741787-byte fixture uses 4 MiB blocks, 192 MiB staged payload,
one vCPU and 2 GiB with swap disabled. Its ceiling is 64 GB and
50000 logical operations, including the original observer reservation.

The network-disabled build exited 0 with zero memory events. The
sealer accepted the exact prepared shape and refused five altered
preflights. The terminal collector and journal verifier passed 45
local tests. The VPS matched all seven staged file hashes, verified
root ownership and confirmed that the service account can execute
the binaries and cannot modify them. The review remains prepared-only
with no fresh preflight, live action, actor directory or service.
The 608 MiB invocation held the quota window until its terminal
visibility failure. An independent GET-only pass confirmed the exact
acknowledged bytes after termination. The original checkpoint and
pending markers remain frozen. See the [provider result](SHARED_STAGING_TWO_STOCK_LIVE.md#late-provider-visibility-confirmed-by-get).

The separate `2047005` local 1 GiB actor verified the final and
confirmed all 545 soft deletes at 11:33:52 UTC. Its ledger at that
checkpoint was 29427236642 bytes and 9154 operations. The local
actor used the loopback TLS emulator.

An independent local snapshot matched all 545 GC confirmations to
the exact same unique IDs, keys, sizes and SHA-256 values in the
prepared purge transaction. The 2285895680 source bytes and the
full identity of the protected final matched both plans. At collection,
purge had no confirmed attempts and the ledger had reserved
30912020221 bytes over 9354 operations. Both transaction copies and
the observation are under `dist/large-lifecycle-1g-offline-2047005/exact-purge-plan-observation/`.

The same actor completed purge at 12:03:04 UTC, confirming all
545 source effects and 2285895680 bytes of returned fixture quota.
The uninterrupted write owner preserved its already open descriptor.
Independent ordinary SDK and cold FUSE reads checked all 1073741787
bytes against the original SHA-256, with `EROFS` on write-open.
The cold mount used 1025 payload GETs. The final ledger was
33714110094 of 64000000000 bytes over 15778 operations.

The kernel and stock test passed in 7565.95s on one vCPU with 2 GiB
and no swap. The container exited 0 with no FUSE mount left. It
recorded 2147909632 peak bytes, 47662 memory-limit events and zero
OOM events. These counters include the disk-backed provider emulator.
The terminal log SHA-256 is
`5b5ff3a0d6e7a52ad3fa801ed5a0ace325926e72ca5be998239e4abdfb7dbb2b`.

### Fresh provider lifecycle with the wider visibility window

The `4fee90a` source includes the independent signed GET connection,
the final range recovery and the longer bounded observation after a
durable multipart acknowledgment. It passed full root/rclone race
and vet, focused kernel regression and the one-vCPU VPS loopback
race check. See [upload visibility validation](SHARED_STAGING_TWO_STOCK_LIVE.md#longer-bounded-waits-for-acknowledged-upload-visibility).

The sealed native build verified all seven staged artifacts.
The sealer refused five changed preflights. The actual verified-TLS
GET preflight confirmed the fresh scope
`/_go_sberdisk_rwtest_v151lifecycle_da7d84aea2f44208` absent,
the profile reachable and 1043160585796 bytes available. It reported
zero cloud mutations.

The one-use native invocation `4a481d5314f14edfb02f6071d19e6c56`
started at 12:29:50 UTC as PID 3252190. At its first sample the
controller had consumed the action, the private RW FUSE mount
was present and stock Transmission recorded 2.7 percent. Its
ledger had recorded the 9663676379-byte and 4099-operation observer
prepayment. All memory events were zero and peak memory was
77066240 bytes. The stable production RO PID 2123201 had zero
restarts.

The action uses one CPU, 2 GiB and no swap. Its 1073741787-byte
fixture has 4 MiB blocks, a 192 MiB staged-payload ceiling and
a 64 GB / 50000-operation cumulative ledger. It admits at most
one job and 1024 owned sources, with at most 1024 soft deletes
and 1024 selective purges. It binds cleanup to independently
verified exact source identities and protects the final. The
original 608 MiB checkpoint and all previous actions are preserved.

| Input | SHA-256 |
| --- | --- |
| Source archive | `0cce09995e7075c3212a1b50162600da4825775559c9e8dbc58539905144bb33` |
| Artifact review | `3672d098cc36c440858460d7c633d2d9c256cd1bcb9ed35bfa34f6aa61a74835` |
| Owner | `c6ba26af508bd9330a23886d41744d5ac08ab3a0b4fdde14e9ea81c2d0ef441c` |
| Test binary | `01152626595006b4306e76abea9e009449c38bcb6e16684154486266b8a01725` |
| Preflight executable | `a9bc0fb08066b8853a0653c75df3bb2758df691036277d14551ad276175f0027` |
| Controller | `749471566c563c4f9a35676b1f8f1bef70a94a6364b4c3635a207b4c2fc6a650` |
| GET-only preflight | `473b4dee40ae869bd1ab3ad7899897da473a18beeadb3922598f1e8e208f74ff` |
| One-use action | `989f3cf244dfbc089a87a7cf013e0a30ef0cfd9cd5a351a7ab4dbdb92c270e00` |

The invocation terminated at 81.4 percent on a signed GET connection
reset. The original state is preserved. See [the terminal incident and
read-only recovery evidence](VPS_SIGNED_RESET_RECOVERY_20261201.md).

| Prepared 1 GiB input | SHA-256 |
| --- | --- |
| Source archive | `b514aef8a276d7b4c3dae270f626fb2a2b57dc374f0c7261075086420b53a3c8` |
| Artifact review | `98f713395c1c862b282c5aa235aa43788e3a1c44109ab0a8f5aca29767db3141` |
| Owner | `8477fc81ab4abd94be49ba8462b3ab0f5a5e6f30575fd5906e2a8415fd279347` |
| Test binary | `48e5b5486b9436f763638848bb29665a7b1256af12d15975fcec7f68a6f6729c` |
| Preflight executable | `2373196fe9376aac71b56212d0ed8ccabfa2e78fd86fb8f57e56a4e0c67d47e3` |
| Controller | `795ed534a27843ad4ab82f7c5b57f4e839bc9a06b5bc14a197681914a028daee` |

### Fresh provider lifecycle with signed GET reset recovery

The `8fc8160` source includes recovery for typed signed GET resets on
a fresh TLS connection, the bounded verification body-timeout retry
and invalidation of stale Transmission resume claims. The prior
failed actor and its independent piece-audit copy remain preserved.

An offline build under one CPU and 2 GiB exited successfully with zero
memory events. The sealer refused five changed preflights. The VPS
matched all nine staged input hashes, including the verified-TLS GET
preflight and one-use action. The preflight confirmed the test scope
`/_go_sberdisk_rwtest_v151lifecycle_e45ab2855e3a4ab4` absent,
the profile reachable, sufficient quota and zero mutations.

Native invocation `1da9430801b64ef4a5a6c68850f4212f` started on
2026-12-02 at 07:06:13 UTC as PID 3437863. The first observation
confirmed the consumed action marker, private RW FUSE mount and
stock Transmission process. The ledger reserved 9663676379 bytes
over 4099 operations for the independent observer. Peak memory was
49766400 bytes with zero memory events. The production read-only
unit was active at PID 2123201 with zero restarts.

The test uses one CPU, 2 GiB and zero swap. The 1073741787-byte
fixture uses 4 MiB blocks, a 192 MiB staged-payload limit and a
64 GB cumulative budget for up to 50000 logical operations.
The cleanup policy admits one job and up to 1024 owned sources
totalling at most 4 GiB. Cleanup binds to the confirmed source
identities and preserves the verified final. The terminal publication,
quota, cleanup and cold readback results are pending.

On 2026-12-02 around 08:29 UTC the same invocation reached 81.5% in
stock Transmission, past the 81.4% transfer failure of the previous
actor. The ledger recorded 13862174683 of 64000000000 bytes and
5100 operations. Peak cgroup memory was 354058240 bytes, with all
memory event counters zero. The test was still active and the
production read-only unit still reported PID 2123201 and zero
restarts. This is a transfer checkpoint. Publication, ownership
checks, cleanup and independent cold readback are still pending.

At 09:03:55 UTC the same VPS invocation was active with Transmission at
100.0% and the completion callback held for independent source GETs.
The local manifest contained 232 current and 316 retired blocks,
5974 staged records, and no pending write or final. The SDK journal
contained 548 upload receipts with zero pending markers. The ledger
recorded 15590227931 of 64000000000 bytes and 5512 operations, including
the original observer reservation. Cgroup memory peaked at 360669184
bytes with all memory events zero. The production read-only unit
reported zero restarts. The independent proof file had yet to be
written and publication and cleanup remained pending.

| Input | SHA-256 |
| --- | --- |
| Source archive | `c48dce1ad655a433eeffacda59e335497c91664c9f8c4b4756ee4dad3b63ae7f` |
| Artifact review | `8141351d28832d16b0247b7aaf1e568455b183625e9268ed0c70de997f427198` |
| Owner | `e118aefcba891e3289cdc24d1618f53fa36b7f2be3b6a27f8a9430c275d91cc4` |
| Test binary | `743dd0de02c591f518552014c9a51c9601b6abc37b6626f63590c06961657054` |
| Preflight executable | `059b2ac42553d0309a55f60cd9d120af76536b0f2ce35c3c617f06551b4569b3` |
| Controller | `b1927a8c18819f41fa7f660558efdc7e7bfd8377c8a241e020fdab17b2194431` |
| GET-only preflight | `d2d5244b01510093dd94e5129870bc55b523e7d3c330dc61a4a601e6db48b6cb` |
| One-use action | `0324de192928ba0264c66c297c14d97cb7ca3bd89cd4a5ab4e0d990074864c10` |

### Terminal multipart timeout after full source proof

The `8fc8160` invocation `1da9430801b64ef4a5a6c68850f4212f`
completed independent provider ID, size and whole SHA-256 checks for
548 source objects (2298478592 bytes). The same owner read all
1073741787 original bytes through the kernel mount and matched the
seed digest. Publication then failed with an uncertain multipart
timeout in `request_write` on a fresh connection, with no HTTP
status. The producer had read 903151616 of 1073741787 bytes.
This counter records local reads. Provider receipt is unproven.

The test failed after 10256.23s. The unverified final intent and
one SDK pending3 marker remain, without a completed source digest
or final receipt. No GC or purge transaction started. The terminal
collector matched 548 source receipt identities and all 5974 staged
record digests (200032219 bytes) in a 6571-entry inventory. The
ledger ended at 20484980662 of 64000000000 bytes and 6426 operations.
The cgroup and mount were absent, peak memory was 378048512 bytes,
all memory events were zero and production RO stayed at PID 2123201
with zero restarts.

An independent service used a read-only SDK and verified TLS with a
read-only credential binding. Its two logical metadata GETs found
the original publication directory and a complete empty listing.
The service downloaded zero payload and sent zero mutations. The
original action, controller result, source proof, transfer ledger,
manifest and pending marker matched the terminal inventory before
and after. This is a point-in-time absence observation. The upload
outcome stays uncertain and its action remains consumed.

| Private result | SHA-256 |
| --- | --- |
| Controller | `e3a0ce2803716d627524504149e18e1e9a518c7baf53da7f3b0d8344c13d88bf` |
| Prepublication proof | `c7d4ef4e7005244ae79aa1ed63e906a1946b8be774409f389dee41208ea050a2` |
| Terminal review | `80ca5112cc3c6d1f883b9e8832766806b67b2df1b7b0b633e85f369f18c5daaa` |
| Terminal inventory | `055132c44cff59af1b3322cf868cd7d3b7d9b88fb35e0265ef3f0917a0a06ab7` |
| Terminal journal | `74b098a9bb78932258e37e17fdd32e0033b1523f5db9e815590b241cb5b6389d` |
| Independent provider listing | `371525a2fcf95871841ee9fd3f4105070323d09650234d7a68b404697a238c59` |

The separate quota observer matched the IDs and sizes of all 548
original objects in a complete six-page provider listing. The same
final directory was empty in two complete listings. Both quota
reads reported 1039117276740 available bytes. The decrease from
the original 1041415755332 available bytes was exactly 2298478592,
the size of the retained sources. The service made 12 logical
metadata GETs and recorded zero payload and mutations. The
original ledger and pending marker still match the terminal
inventory. The result SHA-256 is
`502346520f178b88fbf78f95061e600bc67881d5179257d9ce94e45796ef7de9`.
The original multipart remains unresolved.

### Cancel the source after a multipart transport failure

The retained pending marker was last written at 09:34:55 UTC.
The transport reported the write timeout at 09:57:09 UTC. The
timing and request phase leave the network cause unclassified.

ChunkFS now supplies cancellation for its dedicated prefetched
source. When the SDK receives a multipart transport failure, it
closes the pipe and cancels that source before joining the producer.
The finalizer can release its network and memory resources when
the context-aware reads observe cancellation. The upload retains
its unknown outcome and durable intent.

The offline negative control left the source blocked after a
simulated transport timeout until the test canceled it explicitly.
With the change, the same writer returned with the parent context
live. The pending3 record kept its exact expected owner and no
source digest. Trying the same path again reached no session or
multipart request.

Full SDK and ChunkFS race passed in 73.430s and 159.826s,
respectively, with 750 named passes including subtests. The
Linux kernel stock fixture verified its 33554469-byte final,
17 source purges, cold full SHA-256 and `EROFS` in 233.21s.
Vet passed. The one-CPU, 2 GiB network-disabled container exited 0
with peak memory 1556484096 bytes, zero memory events and no
remaining FUSE mount.

| Private result | SHA-256 |
| --- | --- |
| Previous blocked source join | `43e9ce36266a39fe53b131524294fa92681efb3ee182469a3842083c4d29aaaa` |
| SDK and ChunkFS race | `d8acf8b26779119a0fc6ebbc1794dcc0cbb07e910508e44f594cf6e60d7980ba` |
| Kernel stock FUSE race | `7911eb9c8747cb116b1a00861a1d87d95595343421686df41bce9351b0b2b7d2` |

### Sample the source at the transport failure boundary

The next build logs the negotiated TLS ALPN using fixed labels.
When the transport reports a multipart error, the writer samples
whether the producer is inside its source read before the writer
cancels it. The source byte counters still measure local reads.
Together the fields distinguish an observed source wait from a
failure after the producer supplied the full input. They leave the
provider receipt and the cause of the earlier timeout unresolved.

The focused fixtures use verified HTTP/2 for response-header timeout
and reproduce a transport error while a source read is held. A
separate lost-response fixture consumes the whole multipart request
before closing the connection and proves the sampled read is idle.
Unknown ALPN values map to a fixed label. The fixtures retain the
original pending decisions and their retry fences.

Three focused race runs passed in 4.672s. Full SDK race passed
394 named tests and subtests in 62.029s. The ten focused ChunkFUSE
checks passed in 1.078s. SDK and ChunkFUSE vet passed. The one-CPU,
2 GiB network-disabled container exited 0 with a 729636864-byte
peak and zero memory events.

| Private result | SHA-256 |
| --- | --- |
| Focused TLS and source race | `f9cef3a9c014098a4f5b44417cf7ff3d9296362a28f75b714525c000985bc5e9` |
| Full SDK race | `013f29fee7faa55021df1bf531863f02779fa73ae3c95986680b3999fa907ac1` |
| ChunkFUSE diagnostic race | `7b1e49df4d1987b8583ce132b936ef5392edb4b1999274aecb47473903bcf19d` |

### Leave a source GET slot during streamed publication

Above 32 MiB, an upload holds a network permit while the bounded
prefetcher can still need that same network gate for source GETs.
With one request permit, the old Linux control ran out of ready
bytes and timed out after writing a final intent.

When the source and final store share a gate, streaming finals with
remote blocks now reserve one of at most `network-max-requests - 1`
places before cloud preflight or a durable intent. At a limit of one,
this case returns a budget error before any network call. At a limit
of two, two ordinary finals can both complete through the same gate.
A cancelled admission leaves the other reservation and the journal
intact. A single request still suffices for a spooled final.

The Linux negative control reproduced the original uncertain intent
in 7.89s. Three focused race repetitions passed in 56.405s, followed
by the full ChunkFS race in 162.120s and vet. The first positive
runner's spooled fixture needed an explicit Sync after partial-block
truncate before it could bind a publication. The corrected fixture
passed all three repetitions.

The separate kernel and TLS-loopback lifecycle passed in 233.21s
with stock Transmission, a SHA-verified 33554469-byte final,
19 confirmed source purges and cold readback. ChunkFUSE vet and the
owner build passed. Peak memory in the network-isolated one-CPU,
2 GiB runner was 1125425152 bytes with zero memory events.

On the VPS, all three cases passed from `e4354da` in 19.20s
of test time. Invocation `61520437f8e74be8b5e7845e06313473`
ran as the unprivileged service account with one CPU, 1 GiB and
zero swap, an isolated network and the credential hidden. Peak
memory was 165814272 bytes with all events at zero. The test
exited 0 and its cgroup was absent. The native test binary SHA-256
was `8f5a3658e671f3d670bb4ba457fa98859d345b38b64238d6d27d58d4ec3156e2`.
The terminal log SHA-256 was
`60415e12a26b6bdc3d9e94838f84f7f21dfa1123b3a4deef994a2a1189a12946`.

These controls cover local request admission. The distinct 608 MiB
VPS failure happened during source upload visibility.
[VPS readback](SHARED_STAGING_TWO_STOCK_LIVE.md#exact-get-after-the-december-2-visibility-failure).

### Reuse upload buffers and reserve the listed source block size

The multipart prefetcher now reuses packet buffers within each
reader. Its allocation cap is the queued window plus one packet
being filled and one being consumed. The producer allocates lazily
and reuses a packet only after its consumer has copied all bytes.
The source warm-up, bounded requests and durable upload ordering
are unchanged.

The old control needed 50 different buffers to produce 12845173
bytes. Three repetitions of the new race test delivered the same
bytes, including the final partial packet, with at most six buffers
for a four-packet window. A standalone 128 MiB benchmark measured
134228925 to 134231573 allocated bytes per operation before the
change and 8919957 to 8922442 after it. Full ChunkFS race passed
in 159.395s and the stock/kernel TLS-loopback lifecycle passed
in 221.70s, including its 33554469-byte final, 15 source purges
and cold readback. Vet and CLI build passed.

The source GET also reserves the listed block size once, within
the existing per-block ceiling. It accepts the original exact
length, reads at most one extra byte and preserves transport and
short-body distinctions. The 4 MiB signed-TLS loopback benchmark
measured 10136304 to 10144844 allocated bytes per GET before and
4343712 to 4350469 after. The initial reserve is made once the
response opens, so an interrupted response can use a full block
buffer. The existing network and finalizer limits bound concurrency.

Three focused race repetitions passed the exact, clean-short,
oversized and interrupted GET cases in 28.205s. The full ChunkFS
race passed in 168.096s and vet passed. The two isolated one-CPU,
2 GiB runners peaked at 1042259968 and 1061261312 bytes.
Both exited 0 with every memory event at zero. The measurements
show allocation traffic in the test fixtures. The earlier real
1 GiB timeout remains unresolved.

### Combined 112 MiB kernel check of both allocation changes

The sealed `6eaadf8` SDK and ChunkFS stock test passed in 882.17s
on one CPU and 2 GiB. It confirmed the 117440549-byte ordinary
final, full cold kernel readback with EROFS and 100 owned source
soft-deletes and selective purges. The final ledger had
3611328882 reserved bytes and 3500 operations. The container
exited 0 with no test mounts, an 825606144-byte memory peak and
zero memory events. The fixture used verified TLS loopback.
Terminal log SHA-256 is
`7d16173f065919c1458da7b9a1559adc4282344b15d8f43d3b6750403a04a4a0`.

### Next prepared native 1 GiB bundle

The VPS has the sealed `161c5a3` bundle for
`/_go_sberdisk_rwtest_v151lifecycle_a8969cb83ad34bdc`.
It includes the allocation changes, the pre-create GET error
disposition, bounded acknowledgment re-observation and the
multipart transport diagnostics. The one-CPU, 2 GiB offline
build exited 0 with no memory events.

The plan keeps the original 1073741787-byte stock fixture,
4 MiB blocks, 192 MiB staged-payload ceiling and 64 GB transfer
cap. The review requires 6442450870 available bytes, including
1073741787 bytes of headroom for the earlier unresolved final.
The sealer rejected five changed preflights. The VPS matched
all staged hashes. Its unprivileged user can execute the binaries
and cannot write them or the tools directory. The binary lists
the exact opt-in test. The bundle remains prepared-only.
The fresh GET preflight, live action, runtime directory and
unit are absent. The active 608 MiB invocation still owns the
quota window.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `217f5008904c7f767579a4f5915a9ab3ac0387a1bd83c5ab31399a332e41ac59` |
| Prepared review | `f5a50471b9581c245f669b02b0ca741278830514a09a409ac0b51aac38fd231e` |
| Native owner | `5a11099191a6b58ed1761f4c1e239fe90440988e37e41a74b79973fb407c6175` |
| Native test | `603a15bb12db5584ae3874a972cd3f03aaf67b525d6cf6de37a3e20ebc5d7fe7` |
| Preflight executable | `41422d312c3ff53c8ce2cead42b9c8be7c34d2ae3a4a22afad8337cb112a0f48` |
| Controller | `4780421993b7d8eb62db9ef03bf9cc248bed30f9f086deabe3e7fcd65cebca10` |
| Terminal auditor manifest | `33ab9f7b04f9edaa45bec6f41df74fe84b9fd06c483d06d9674072cb9644f7e8` |

#### Close the shared writer's quota window before preflight

The fresh 1 GiB preflight launcher uses the native two-client
terminal auditor on the exact preceding action and invocation.
After a successful terminal audit it subtracts the verified
retained quota delta from the sealed preflight balance. The
new provider GET has to match that expected balance and still
have the required headroom. It checks for managed writers before
and after the terminal audit and rechecks the handoff after the
provider probe. A failed predecessor needs its own quota review.

The targeted handoff and two-client auditor suites passed 21
tests. On the VPS, the staged launcher refused the still-active
invocation `0ceef7848c734edcbbdcaaf2551c5cdd` before an attempt
directory, provider GET, preflight unit or new live state. The
original invocation and production RO PID stayed the same.
The launcher has SHA-256
`eb411cdfeeee04b826de85157ee7a2ba286ec60fef354125c46cf5bb7b5d4c4f`.
Its gate manifest has SHA-256
`7dc5b2f2313163beb3caa84de8e745206234c5a541e69d49e035cc1af6525201`.

#### Bind one preflight receipt to the launch and first quota snapshot

The 608 MiB runtime stopped during post-upload verification. Its
separate retained-object review accounts for the complete quota
delta. The admission gate can use a sealed failed-run review when
the original unit is terminal, its private files still match their
inventory, the exact retained provider IDs account for the quota
change and no managed writer holds the quota window.
[Predecessor evidence](SHARED_STAGING_TWO_STOCK_LIVE.md#terminal-result-of-the-extended-visibility-608-mib-run).

The next 1 GiB action binds the exact receipt from one successful
preflight to the predecessor action and invocation. The fixture
saves its initial quota observation and requires the admitted
balance before it creates the scope. The collector and terminal
audit check the same receipt and quota snapshot. Historical
actions remain readable.

The `161c5a3` full regression exposed a test race between the
initial prepared GC receipt and the worker's subsequent owner
policy binding. The fixture now accepts the unbound prepared
snapshot only while it has zero attempts. Every later phase
still requires the exact owner policy and original source set.
The corrected TLS loopback stock/kernel run passed in 225.60s.
It proved the full 33554469-byte final, all 14 cleanup pairs,
full cold readback and EROFS. Vet and the owner build passed
under one CPU and 2 GiB with a 949227520-byte peak and zero
memory events. Its log SHA-256 is
`70bdf3790a5a0aa06345eb85fd9dc6e02fa6d77c82b46693adf3b0903231c7b3`.

#### Native 1 GiB run with the admitted balance

The VPS ran the quota control without network access and checked
the sealed `a3e3bb2` Linux binaries. The separate GET-only
preflight confirmed authorization, scope absence and exactly
1036869129796 available bytes. The plan bound that receipt and
the terminal 608 MiB audit. The original bundle for `161c5a3`
remains prepared-only.

The new actor started on 2026-12-02 at 19:03 UTC, in unit
`sberdav-one-owner-live1g-a8969cb83ad34bdc.service` with invocation
`d0ff815c41914e0aab30031d7a2d803e` and initial PID 3590491.
The newly created scope is
`/_go_sberdisk_rwtest_v151lifecycle_a8969cb83ad34bdc`.
The original action reserves 9663676379 bytes and 4099 operations
for independent verification, with a cumulative 64 GB limit.
The fixture saved the admitted quota before the first write.
The VPS reported one CPU, 2 GiB and zero swap for the actor.
The private kernel mount and stock client were active at the
first progress check. The production read-only PID was 2123201
with zero restarts. Terminal acceptance remains pending.

| Private result | SHA-256 |
| --- | --- |
| 608 MiB retained quota review | `c87f617c94ad3140888af6840d74d91b0e8f1fe3aa70def4f15dc58f20e7c1f5` |
| Fresh quota receipt | `fe0612985cf944db49cf40c42ad8a5c8c34df287448aff49e9a555c5360e1394` |
| Sealed live action | `09545ab79e7dd635dcb5a12bf6dfe5ebdf7b0005423703237197ddd99f488aaa` |
| Native owner | `3a625cad1c26948654cdcdde54b1a737aca867ea76448234da701c4d262bf305` |
| Native test | `ac3b41ab06a1fa5b0e1f7a504783143cacdbf8a5470cf4cbde4692bdc5ba3ee3` |
| Launcher | `d8bb89ef952747e60e9a0ee6329bfc647b708cc5362fdca9c1ac37dd61b8518a` |

#### Terminal signed body deadline before publication

The `a8969cb83ad34bdc` run failed after 8962.49s. Stock Transmission
completed the 1073741787-byte download and entered the held callback.
The independent source verification and receipt checks returned before
the fixture started the full kernel read. That read returned `EIO`.
The original owner logged `signed_download`, `cause=deadline` and
`read_phase=download_body`. The callback stayed held. The original
harness writes its combined prepublication report only after the
kernel read, so this run has no combined report.

The terminal collector sealed 6655 entries and verified the original
invocation and all 553 source receipts against the 241 current and 312
retired references. The 6049 stage records matched their recorded SHA-256
and 200277979 bytes. The local state has zero Volume and SDK upload
intents, no final and no GC or purge transaction. The original ledger
stopped at 16387145691 of 64000000000 bytes and 5702 operations.
The test mount and cgroup were absent. Peak RAM was 379523072 bytes
with zero memory events. The production read-only owner retained
PID 2123201 and zero restarts.

The writer is terminal and its original action is consumed. A separate
GET-only observer matched every retained provider ID and size across
553 objects. Both root observations showed the source directory and
no final directory. The two quota samples were equal. Available
quota fell by exactly 2319450112 bytes from the original 1036869129796
to 1034549679684, matching the retained sources. The action reserved
16 metadata operations and 32 connection attempts. It used 11
logical metadata GETs on one verified TLS connection with zero file
payload and zero mutations. The terminal input inventory remained
byte-identical through the observation. The 608 MiB successor used this
source-only disposition, confirmed the balance again and started in its
own scope. [Successor admission](SHARED_STAGING_TWO_STOCK_LIVE.md#launch-after-a-predecessor-stopped-before-publication).

| Private result | SHA-256 |
| --- | --- |
| Controller result | `07444aee7598f363cc354a291445d40520c1386382a57e4e5194374a401bbb8f` |
| Test log | `bb77c40f4249347c5174ea22f9042de71e52e268b343ec8d7ae95853dca42df4` |
| Terminal review | `bfe655fbb5e9f041c39a9ad39f09147f52f6f20bd9fcbce9e1e93b57a86b8cb4` |
| Terminal inventory | `ae7291ad7559195568355d7b4508c45220c55e1c4a71212e199e4a54681190ee` |
| Invocation journal | `000f4ea2da76e6980886a4247d26f6383cd9dd2961adc10b863aef6d1f338c9c` |
| Sealed metadata-only plan | `4ec50f98fd8b351789b97b385a57c356889a23e237ba713085b04df40496407d` |
| Provider metadata and quota report | `7147fb1c0ab25459b7d46b5c15f41a64884586526eea00253d5aaff7103ad1c5` |

#### Retry a signed body timeout in ordinary FUSE reads

Ordinary Volume range reads now share the bounded signed body-timeout
retry that staged verification and rewrites already use. The retry
opens a fresh signed TLS connection under the original context.
Each GET reserves its own payload and the range is returned only after
the whole immutable block matches its manifest size and SHA-256.
The verification-specific pending and final guards remain in place.

The old source with the new regression returned a real kernel FUSE
`EIO` on a classified body timeout injected below the cold cache.
The same kernel test passed three times with the fix, charged exactly
two 4096-byte GETs and preserved the original manifest byte-for-byte.
The unit matrix also matched the two-attempt ceiling and exhausted
ledger, with no bytes returned on failure. Full ChunkFS race passed
in 159.384s, and the focused FUSE fault and publication cases passed
under race in 7.142s. Both vet checks and the owner build passed.
The 1 CPU, 2 GiB test peaked at 1054785536 bytes with zero memory
events and no remaining FUSE mount. The original VPS run retains
its failed result.

| Private regression output | SHA-256 |
| --- | --- |
| Old kernel behavior | `5c492d3aa196e221ce459f68145621325c4315ab62911b1efee6f1119b495b55` |
| Fixed kernel race | `8f93d4c394c1d9809e840155622e50db63f4ed4dd04d401292ca477943a06950` |

#### Stage the independent cold source read on the VPS

The clean build from `0fe299e` reproduced the corrected owner
byte-for-byte. The VPS verified all 6655 entries of the original
terminal inventory twice and copied the state, queue and SDK journal.
The 6613 non-budget files matched the original. The clone carries the
original 16387145691 payload bytes and 5702 operations. Its ceiling
adds at most 520 block GET reservations totaling 2181038080 bytes.
The original ledger retains its 64 GB ceiling and original hash.

A non-root systemd probe used a private mount namespace to expose
the clone at the original absolute paths needed by the queue binding.
It matched the clone inode and every evidence hash with only loopback
available, the credential path hidden and zero cloud requests. The
runtime namespace and cgroup exited. The live launcher refused while
invocation `98f878e2a6614a668ce33aff46007a8d` held the writer window,
before creating an attempt or launching a service. Production read-only
kept PID 2123201 and zero restarts.

The first launcher had malformed shell line continuations in its
dispatch command. The corrected launcher assembles the arguments
explicitly and keeps the original action seal. An isolated command
test checked every systemd argument, the exact spend receipt, refusal
with an active writer and refusal after one dispatch. The VPS repeated
the active-writer refusal with the corrected launcher and confirmed
that the read attempt remained absent.

The prepared read-only actor will hash all 1073741787 logical bytes
through kernel FUSE, check EROFS and match the original non-budget
evidence after teardown. Full provider cold-read acceptance is pending.
Private files are in `dist/vps-cold-read-a8969cb83ad34bdc/` and
`/var/lib/sberdav-cold-source-a8969cb83ad34bdc/`.

| Private result | SHA-256 |
| --- | --- |
| Read-only owner | `b799acca0791f04b93369a645f65d4edb35aa7c87cfe082b71bef934ed8c1307` |
| Cold read action | `e9d5fcc1cff3b22dfa7e482531a703f3378c4b4352760d2b77e6014926ce7b10` |
| Offline namespace probe | `d010222eda792122847b69223b0515616279a1da7ea65c474a29426a37ab6738` |
| Original launcher | `e48b4f581ce06ef2fe9a5fcb26e1fe661a3e4076d3ed28b69e7038ab18555b86` |
| Corrected live launcher | `b783fc6cd3d05d41629dc68d14515745c5662d65f05ceefa140f7ea3a4673895` |
| Launcher argument test | `f1520930dec45dfcf4915d071b7bff7cc3bd38f15c8e2b3e8291f33154e1ef07` |
| Independent cold result auditor | `1e4f6f0681bf33ac80bb4f0936ef044025b07d6c059885b9c4ccc54fdaeaa8a3` |

#### Full native read-only recovery of the staged 1 GiB source

After the two-client audit closed the quota window, the corrected
`0fe299e` owner cold-mounted the cloned state. The live reader
completed in 537.458s and matched the full SHA-256 of all 1073741787
logical bytes. Open-for-write returned EROFS. The 241 paid block
GETs added exactly 1010827264 reserved bytes to the clone ledger.
It closed at 17397972955 of 18568183771 bytes and 5943 operations.

The independent root audit bound the result to dispatcher invocation
`98a16968468f4be3ba1700c4de4c2913` and verified all 6613 clone
non-budget files against the sealed evidence. The original 6655-entry
inventory and 16387145691-byte ledger were unchanged. The reader
exited 0, the mount and cgroups were absent, and the peak RAM was
90984448 bytes with all memory events zero. Production RO stayed
at PID 2123201 and zero restarts. This accepts the retained staged
source read. The original run still failed before final publication.

| Private result | SHA-256 |
| --- | --- |
| File bytes | `94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432` |
| Reader result | `a087d14fae8e02b597a3d835842c3a885353f408d60f65778f6f9af505d2ecde` |
| Dispatcher journal | `e675e6b1e744eeac3c76234eade0da4e45d86f74b7b51fde9c00ccfc2239ff7a` |
| Terminal audit | `fdb0782e7d70cb84f294cc1d9faad48d4100b0b070e3ade6935a61564519b894` |

#### Retain the source proof before the prepublication kernel read

The lifecycle fixture now persists the original SHA-256, provider ID
and size for every checked source after matching its SDK receipt and
rechecking the held manifest. It records that checkpoint before the
first byte of the separate full kernel read. The kernel read must
still verify the full logical size and SHA-256 before the callback is
released. A kernel error records the number of bytes read.

The loopback control enables a provider HTTP 403 only after the
independent source verification. It requires kernel EIO, the original
source proof on disk, an unchanged manifest and a still-registered
job with zero finalization attempts. With the old checkpoint order
the same control reached kernel EIO and found the proof file missing.

The corrected fault case retained 15 source proofs covering 31457280
bytes and counted one denied GET. It passed under race in 58.52s.
The same build completed the ordinary stock, publication, GC, purge and
cold FUSE control in 229.69s. Vet and the kernel mount absence check
passed. The one-CPU, 2 GiB runner exited 0 with peak memory 733315072
bytes and zero memory events.

| Private regression output | SHA-256 |
| --- | --- |
| Old checkpoint order | `b5ead31dbde831c6d67353af99df69defa7bb3b35da2b0a1916b52dfbe97a54d` |
| Corrected fault and normal lifecycle | `1811bcefe57cae49d403b5f2b39a760e9f0c7302ff75dd646fbc43dd215811da` |

The clean `eac3ece` source produced the next 1 GiB test executable
and reproduced the verified `0fe299e` runtime owner byte-for-byte.
The executable registered the real 1 GiB scenario and the source
proof fault control. ChunkFUSE vet passed under Go 1.26.10 on one CPU
and 2 GiB with zero memory events. The next live test still needs
the current 608 MiB terminal accounting and its own fresh admission.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `ff77d03f8e3784198e8626410d6b941533412f0a34e889e705de1d8d363ede83` |
| 1 GiB test executable | `2cfca19e27e19959d08e18fa45b5686115fe0d4c93f6b7a802e5039b48ce84a7` |
| Matching owner | `b799acca0791f04b93369a645f65d4edb35aa7c87cfe082b71bef934ed8c1307` |

The VPS staged that build for the fresh scope
`/_go_sberdisk_rwtest_v151lifecycle_3f63d65fae3c4533`. Its
launchers bind preflight to the terminal audit of the exact 608 MiB
invocation `98f878e2a6614a668ce33aff46007a8d`. The synthetic sealer
accepted the matching quota and refused a one-byte drift. The VPS
verified the owner, test, preflight, controller and verifier hashes.
Its preflight refused with the predecessor still active, before
creating an attempt, action, runtime directory or service. The 64 GB
ledger ceiling, one CPU, 2 GiB and original unresolved reserve remain
in the prepared review.

| Private result | SHA-256 |
| --- | --- |
| Prepared archive | `ff6f4c1a690eff8f370ac05cd81d3460986fce8db9da09efaf9105ea1103ceec` |
| Prepared review | `3e81e53cc168c80244ca40f511ac8f14c4fa56663779529b34c9b7e3c34f2b92` |
| Preflight executable | `1979d1953f8e78ff651c18786ab90e2cca131421331239a713da93b36d020a39` |
| Quota verifier manifest | `4717f81c549e102b52a4b1403bb788924be82660e6d8bb8578a444c40e990d9e` |

#### Start the fresh native 1 GiB lifecycle

The one-use GET preflight confirmed authorization, a fresh scope and
1031320065616 available bytes, matching the independently audited
[608 MiB terminal balance](SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance).
The sealed action passed launch review with the older unresolved
1073741787-byte reservation carried forward.

The native `eac3ece` test started in
`sberdav-one-owner-live1g-3f63d65fae3c4533.service` with
invocation `19042cd328b54f9fa80f5c4d3ea21987` and initial PID
3754531. At the first check the owner had started with 9663676379
bytes and 4099 operations reserved for independent verification.
The cgroup allows one CPU, 2 GiB and zero swap. The 64 GB ledger
and 1024-source ceiling apply to this fresh scope. The test will
verify the full final and each owned source before selective
cleanup, then independently check the net quota and full cold
read. Terminal acceptance is pending.

| Private result | SHA-256 |
| --- | --- |
| Preflight | `fa1f2d242069275cf005b41e5559123b167eb2bec448b8f8216a32ee3e3fa91a` |
| Quota handoff | `9e00f36c47afa2037364062515483b59ec5c9356f6a41962f1f18f1b20f75d9c` |
| Preflight receipt | `977424e8b1a9f5daf52ba79d72420aa29d4897b748928b1aae304d773c7f7be6` |
| Sealed live action | `c0c974c5ceb0d755a376e2b1136e4ac6978e3a6205f3fe1489098d5b3d957bb4` |

The exact terminal collector refused the active invocation at 15.4%
stock progress and created none of the terminal evidence files.
The separate watcher `sberdav-terminal-watch-3f63d65fae3c4533.service`
then verified the sealed collector and auditor and waited on the same
invocation. The watcher runs with loopback only, no credential
access, 20% CPU, 384 MiB and zero swap. After teardown it collects
the bound journal and inventory. A successful controller then triggers
the independent terminal audit.

At 06:24:28 UTC on 2026-12-03, stock reached 20.5% and the ledger
showed 9789505499 bytes and 4129 operations, including the original
prepayment. The watcher was active under invocation
`52be64caab5b492894e31ac8a2ee0e10`. Production RO kept PID 2123201
and zero restarts. Watcher SHA-256
`1729af53c9c136c06bbbe25432c95b46ce7d6d67abc8fd06166d2adefc1634be`.

#### Prepare an independent normal rclone read of the final

The terminal auditor now reports the final's provider ID and full
SHA-256 from the verified GC and upload receipts. It includes the
exact terminal review and inventory seals. A separate observer can
use those values after the original actor's successful terminal
audit.

The verified `0fe299e` Linux package supplied only the rclone host
and its matching read-only plugin. Both Docker and the native VPS
loaded the plugin and exercised `lsf` and `copyto` on a 3145763-byte
local fixture with network access and credentials absent. The full
SHA-256 matched, and a smaller hard limit refused the copy. The
host emitted its existing missing-overview message for `sberdisk`.
The first local Docker setup was denied on a Windows directory with
restrictive permissions. The same bytes passed from a directory
with inherited permissions and a read-only bind.

On the VPS the non-root preflight completed in 1.707s under
invocation `4196cafde20b41ff96d6747222643666`. The separate
simulated command control verified one copy between two exact-ID
listings, refusal on a changed action seal, and refusal to replay
an admitted action. It ran under invocation
`343557eeddf445f4b59a936c677ebe4a` with no network or credentials.

The planner refused the active original invocation and left no
action, terminal-acceptance file or attempt directory. After a
successful original audit, it can reserve at most 1073741788
payload bytes and three read-only commands in a new receipt that
inherits the exact original cumulative spend. The original actor
files and budget remain the sealed terminal evidence. A live
readback still requires a successful terminal audit and an
exact provider ID for this run.

The exact native launcher is `launch-readback.sh` in the prepared
readback directory. Its SHA-256 is
`f7b28462dfa4cfd30cfee3ca4f7fd63b92856d666610911b014ea0b8380169cb`.
It rechecks the predecessor, managed writers, action seal and read-only
package before it can create the private attempt directory. Its
`--review-only` check refused the active original actor before creating
that directory, a plan or a reader service. The staged package and
account access matched, with 20868403200 free bytes for readback scratch.

The separate systemd control used the `sberdav` account, strict
filesystem protection, a private scratch directory and the reader's
minimal subprocess environment. It verified a local copy with only
loopback and the credential directory inaccessible. Invocation
`5d6554daeba7491f9012f302f5d28228` exited successfully, with the scratch
directory and cgroup removed. Live rclone readback is still pending.

The independent terminal audit rechecks the original actor's sealed
inventory, the reader's exact transfer reservation and its full-file
SHA-256 result. It matches that result to the successful systemd
invocation and checks for remaining mounts or scratch files. The
auditor is staged in the prepared readback directory at
`terminal-audit-4809448adf42905a/audit_native_rclone_readback.py`.

```sh
python3 -B audit_native_rclone_readback.py \
    --actor ACTOR --tools READBACK_TOOLS \
    --action-sha256 READBACK_ACTION_SHA256 --invocation READER_INVOCATION
```

The local Python suite ran 336 tests with two skips. The isolated VPS
package passed 26 targeted tests. A separate local service emitted a
test result into the real systemd journal. The auditor matched its
unique result and successful terminal records under invocation
`6f7f32fd1168404cb60a8f9c52b42860`. Both VPS controls hid the credential
directory and had no external network. Audit package SHA-256
`4809448adf42905a24557cd41347cb53b015003d4add4c27ab75517dcde434d8`.

At 06:50:01 UTC, the original Transmission run had reached 45.4%.
The manifest had 174 current and five retired sources, matching
179 upload receipt files by count, with neither pending marker.
Peak memory was 342638592 bytes and all memory events were zero.

At 06:56:32 UTC Transmission reached 50.5%. A local check matched
216 exact upload receipts by provider ID, size and SHA-256 against
one stable manifest, including 28 retired sources. The manifest
had 6131 staged records and no pending write or final. The ledger
showed 11593056219 bytes and 4559 attempts. This checkpoint used
no additional API requests. The current actor and watcher kept
their original invocations.

| Private result | SHA-256 |
| --- | --- |
| VPS read-only package | `3c8040c3874a3d5bd27600fa0d7c0ebe5f30740e314ea4f3bfdcd30c9a162286` |
| Readback runner | `b4bffe999652add4190f45250166e5d8de0bd15bb9e900cfd2aeb7d29555d810` |
| Action planner | `b51f3260287b1d49e90e1755f5de2559c42800dd37faa87846538a91e69966a1` |

#### Transmission complete and prepublication verification started

On 2026-12-03 at 08:09:21 UTC the same VPS actor had reached
100% and held the completion callback for independent source
GETs. The next local snapshot matched 551 original receipts
by exact provider ID, size and SHA-256. The manifest had 239
current and 312 retired sources, 6044 staged records, and no
pending upload or final. Its reviewed source payload totals
2311061504 bytes.

The ledger stood at 15594422235 of 64000000000 bytes and
5513 operations, including the original observer reservation.
Peak memory was 363970560 bytes and all memory events were
zero. The watcher and production read-only service kept their
original invocations. Independent source downloads, full kernel
verification and publication are subsequent gates.

The observed held manifest SHA-256 is
`c3480e898aa57ec7a9d8693a0bb0d7ea32f644745474f4f9b9b402e55a52a11b`.

#### Independent source reads passed and full kernel verification began

At 08:22:11 UTC the original actor had verified all 551 source
objects and written the source proof. The full kernel read of
the 1073741787-byte file had reached its first 4 MiB. The
callback was still held and the manifest remained unchanged.

A separate local audit checked the exact proof and manifest
hashes, all 551 provider IDs, sizes, digests and original SDK
receipts, and the 6044 staged record descriptors. It made zero
provider requests. The proof covers 2311061504 source bytes.
The copied proof SHA-256 is
`b3df46670be87b5637d4bbb4b33ff87293cefac220b8d52e592712df501f9312`.
The original callback releases only after the full kernel SHA-256
check succeeds.

#### Full kernel verification passed before publication

By 08:31:06 UTC, the original actor had verified all 1073741787
bytes through kernel FUSE against the seed SHA-256
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
It logged `independent_sources_and_kernel_verified` and released
the completion callback. The job was pending with zero attempts
at the next check. The original source proof and all 551 source
references remained, with no pending SDK upload or final.

The ledger at verification was 16596860891 of 64000000000 bytes
and 5752 operations. Cgroup peak memory was 378994688 bytes
with all memory events zero. The test and terminal watcher
remained active under the original invocations. Final publication,
cleanup and cold final readback are still pending.

#### The mounted worker recorded the first upload intent

At 08:38:31 UTC the queue had sealed the verified 1073741787-byte
entry and its expected SHA-256. There were zero previous attempts.
The queue record SHA-256 was
`4e6a9f422e4038667a0dfe9a60b8b5db769c7bc1cd39348eb60e30dc09e5e1`.

At 08:42:10 UTC the manifest contained the exact final intent and
the SDK held one version-3 pending upload. A separate local check
matched the pending size, scoped path digest and publication owner.
The multipart response was still unconfirmed. All 551 source receipts
remained present and no GC or purge transaction existed. The ledger
showed 19830669238 of 64000000000 bytes and 6270 operations.
The original provider actor was still active and production RO kept
PID 2123201 and zero restarts.

#### SberDisk returned the owned final upload receipt

The same native owner advanced its largest outgoing TCP stream
from 366087653 acknowledged bytes at 08:43:47 UTC to 1001476325
at 08:48:07 UTC. The SDK pending marker had cleared by 08:49:20.
The exact version-2 receipt at 08:50:08 matched provider ID
1524437596, 1073741787 bytes, the original SHA-256 and publication
owner context. Receipt SHA-256
`9bc0025562fb9d6d881fa28317fedc8d968374301ddb9c2256704a1c30dc80f3`.

The mount was reading the uploaded file for full verification.
The manifest still showed the unverified final intent and all
551 source receipts. GC and purge transactions were absent.
The ledger reached 21030240182 bytes and 6515 operations.
Production RO remained active at PID 2123201 with zero restarts.

#### The uploaded 1 GiB file passed the mounted verification

At 08:53:25 UTC the original owner manifest showed the final as verified
and no pending Volume operation. The owner marks this state durable
after reading the published object and matching its expected size and
SHA-256. The ledger reached 21776826257 of 64000000000 bytes and
6608 operations. Peak cgroup memory was 404131840 bytes, with all
memory events at zero. The test and terminal watcher were still active
and both cleanup transactions were absent at that point. The cold
readback and quota reconciliation are separate acceptance checks.

#### The mounted owner prepared the exact 551-source cleanup

At 09:12:54 UTC the same VPS invocation had a durable `prepared` GC
transaction and an active GC fence. Its plan SHA-256 is
`127f13595518b82490d7eb3b2cf21bbcc96c3c08cb362f16584efb2066f18a35`.
An independent local check recomputed the plan seal and matched all
551 provider IDs, keys, sizes and SHA-256 values to the saved
prepublication proof. The plan totals 2311061504 source bytes.
The protected final matches provider ID 1524437596 and the original
1073741787-byte manifest and publication receipt.

A read-only copy of the prepared transaction was retained with the
prepublication proof. The repository auditor reproduced the plan seal
and exact source set offline. The snapshot SHA-256 is
`d35932fd23cbf01dd08675e942e6a757b562d1ac525fb76fd3ee67f1ea561c5b`.

All 552 upload receipts matched and the SDK had no pending markers.
The GC attempt map was empty, with zero Trash receipts and no purge
transaction. The ledger had reached 25446842220 of 64000000000 bytes
and 7327 operations. Peak memory remained 404131840 bytes with all
memory events at zero. Production RO was active at PID 2123201 with
zero restarts.

#### The 551-source cleanup entered execution

At 09:44:19 UTC the original actor had completed its post-admission
object proof and saved `executing` for the same plan SHA-256. The test
logged 28739370823 reserved bytes and 8026 operations at this transition.
The SHA-256 of the durable plan and all 551 selected objects still
matched the independent prepublication proof.

The Volume performs its own final read before the first source intent.
The GC attempt map was still empty and no Trash receipt or purge
transaction existed. The active transfer ledger reached 28756148039
bytes and 8028 operations. Peak cgroup memory remained 404131840 bytes,
all memory events were zero and production RO had zero restarts.

#### The first owned source deletions were confirmed

At 09:49:35 UTC the original executing transaction held seven confirmed
source deletions totaling 29360128 bytes. For each confirmed source a local
audit matched the exact SDK Trash receipt to its original provider ID,
path digest and block size. The stable plan SHA-256 and owned policy
binding matched, and all 552 upload receipts still matched the original
source and final proofs. One more deletion intent was present at the sample.

The active ledger reached 29813112610 of 64000000000 bytes and 8171
operations. The final remained verified, the purge transaction had not
started and no quota return was claimed. Production RO stayed active at
PID 2123201 with zero restarts.

At 09:59:42 UTC the same transaction had 111 confirmed source deletions
totaling 465567744 bytes. All 111 corresponding Trash receipts matched
the original source identities. The ledger had the same payload reserve
and 8379 operations. The source set, final and policy bindings still
matched, and the original actor remained active before purge.

At 10:12:40 UTC the confirmed set reached 278 objects and 1166016512
bytes. The same receipt comparison passed for all confirmed sources.
The signed ownership and final bindings matched. The unchanged payload
reserve covered 8713 operations. The purge transaction was absent.

#### All 551 sources were confirmed in Trash

The original owner recorded `gc_complete` by 10:24:52 UTC. An
independent local audit matched all 551 confirmed attempts and SDK
Trash receipts to the sealed source plan, totaling 2311061504 bytes.
The verified final remained present with no source references, staged
records, pending Volume mutation or GC key. The mounted cleanup
completion receipt matched its plan and owner policy.

The copied complete transaction SHA-256 is
`13cb50695fa63075e96a28cdc9c54d3437923feb5e74e4ba7f2cfb3746e279a4`.
The offline comparison found that only the phase and attempt map
differed from the saved prepared transaction. Both snapshots match
the same original source proof and plan SHA-256.

The cumulative ledger was 29813112610 of 64000000000 bytes and
9259 operations at GC completion. At 10:26:03 UTC it reached
30173822754 bytes and 9302 operations. The owner remained active,
still with no purge transaction or quota return recorded. Production
RO remained active at PID 2123201 with zero restarts.

#### The bound purge started after an account capacity increase

The prepared purge plan SHA-256 is
`8543904baf2cccf11405a23ca43f5ce95e390ed7077d016c983eac63a98678c3`.
The original owner's policy, complete GC plan, 551 exact source IDs and
protected final all matched. The copied prepared transaction SHA-256 is
`03cf92b637aaa35b34d3da469cf5bfdf429cfb587c734866e1a82d9646ba5822`.

The two quota snapshots before purge dispatch agree. Their used bytes
grew by exactly 3384803291 since startup, the sum of the final and the
confirmed sources. The provider reported a separate increase of
16106127360 bytes in total capacity. The original controller requires
constant total capacity from startup through the terminal check.

At 10:37:02 UTC the original actor had eight confirmed permanent
deletions, covering 33554432 bytes. Both attempted and absent SDK
receipts for those eight matched the original IDs and sizes. The one
sampled pending marker matched a distinct purge purpose in the exact
source set. The final remained verified and no quota return had yet
been observed. The ledger reached 31960596184 bytes and 9558 operations.

#### Record capacity changes outside the exact purge window

The later lifecycle test records the signed capacity delta from its
initial to terminal snapshot. It requires stable total capacity across
the purge itself, an exact source-size decrease in used bytes, the
same increase in available bytes, and exact agreement between the
post-purge and terminal snapshots. Across the whole run, the net used
bytes must equal the final size. An older result without an explicit
capacity delta still requires equal initial and terminal capacity.
The original active VPS binary retains its startup-to-terminal
capacity check.

The isolated stock/SDK/kernel test reproduced a 15 GiB capacity increase
before publication, then verified 33554469 final bytes, 15 source
deletions and purges, exact quota return, full cold SHA-256 and EROFS.
It passed in 219.59s. The focused Linux race suite took 220.670s and vet
passed, with 671256576 peak bytes and zero memory events. The controls
reject a capacity change during purge, unrelated used-byte drift and a
different terminal snapshot. The Python suite ran 337 tests with two
skips. Its audit rejects a capacity difference absent from the result.

#### Separate disposition if the sealed actor fails its capacity check

The read-only auditor `scripts/audit_native_lifecycle_quota_drift.py`
requires the exact terminal invocation, sealed inventory, matching
failure message and preceding cold-read checkpoint. It independently
checks the final-only manifest, both owned cleanup policies, all GC and
purge receipts and the before/after quota counters. The reported
capacity delta must match the reviewed change, while the paired purge
snapshots must prove a return of exactly the source bytes. Its output
preserves the original actor's failed status and authorizes no replay.

The isolated VPS package passed 33 tests, including a simulated
terminal failure with the capacity check as its cause and refusals
for a missing cold checkpoint or a different capacity delta. The full
local Python suite ran 338 tests with two skips. The audit package
SHA-256 is `001616a8d46188b4ea269129bf15a7d43ffc2235d03b22f1715a9ed2217a0895`.
The original real actor was still running when this auditor was staged.

#### The original owner stopped with one unresolved purge

The original test failed after 19835.25s. It had confirmed 551 moves to
Trash and 492 permanent deletions. The purge transaction had one more
intent for provider ID 1524253818 and 58 untouched sources. The matching
SDK attempted receipt and exact pending marker were retained. No absence
receipt existed for that ID. The owner logged a generic cleanup error
before the cold read or terminal quota check, so the capacity-check
disposition is inapplicable to this outcome.

The final remained verified under provider ID 1524437596. There were
zero source references or staged records, and both cleanup plans still
matched the independent source proof. The final ledger was 31960596184
of 64000000000 bytes and 10526 operations. The exact controller and
collector showed the original mount and cgroup absent, peak memory
404131840 bytes and all memory events at zero. Production RO stayed
active at PID 2123201 with zero restarts.

| Private original proof | SHA-256 |
| --- | --- |
| Terminal review | `f5cc8537989c24da5aea667e62dfb17040fe81a62a75408158d6e5240387518f` |
| Terminal inventory | `61b84f8045df5d6981510c4cc587f0c67a2b4591b371e30fd51452723ee2366c` |
| Terminal journal | `2a2b277e13b20f8ee7463e8af04c51c1bfdd1eb683c3dbdc829758d2a18469cd` |

#### GET-only recovery of the exact purge on an isolated copy

The recovery uses the sealed original CLI and exact plan
`8543904baf2cccf11405a23ca43f5ce95e390ed7077d016c983eac63a98678c3`.
A private mount namespace binds copies of state, queue and journal at
their original absolute paths. The loopback control confirmed the
binds and writable copies by inode. Recovery uses its nil-writer role
and carries forward the complete original transfer ledger.

The first invocation `71b832ef2c0f46aa854ac701e79c19a1` exited 1 before
spending any metered operation. Its plan had mode 0640, which the
private reader refuses. A separate copy fixed the plan ownership and
mode to `sberdav` and 0600. The preserved first run and its zero-spend
checkpoint remain evidence.

The second GET-only scope is
`/var/lib/sberdav-1g-purge-recovery-3f63d65fae3c4533-r2`, invocation
`4eca7f25a41848abb1673d0dce85a5e7`. Its sealed review SHA-256 is
`06689f149dc5fb61cbd12815c7fc694579121966cd6156798429dba21ea23e71`.
It exited 1 by 13:11:01 UTC with `stage=execute cause=other`.
The clone metered 1073741787 additional payload bytes and 143 operations
and ended with the same 492 confirmations, one intent and one pending
SDK marker. Its terminal ledger was 33034337971/64000000000 bytes and
10669 operations. The original owner, journal and failed verdict were
preserved.

The separate SDK inspection instrument reads the original transaction and
SDK journal under a read-only systemd filesystem. Each run carries the
latest metered ledger in a separate writable directory. Its first three
invocations admitted one operation apiece and hit a local credential
check before receiving any HTTP status or observing the item. The fourth
exposed the credential failure before reserving an operation. A service
metadata probe confirmed that systemd hands the non-root user a readable,
private `LoadCredential` file with mode 0440. The corrected instrument
accepts that mode only at its systemd-provided credential path. None of
these local refusals establish the original provider outcome.

The corrected read-only invocation `46f6f26eb4d247738e5685b44a9b513d`
exited 0. For ID `1524253818`, size 4194304, it observed exact Trash
presence, no active original ID, the attempt receipt and SDK pending
marker, and no completion receipt. It spent one metered operation and
zero payload bytes. The latest cumulative ledger is
33034337971/64000000000 bytes and 10673 operations, with all earlier
reservations retained. The original intent and transaction hashes matched
before and after. The test service and cgroup stopped, and production
read-only PID 2123201 remained active with zero restarts.

The original action remains failed. The observed Trash ID stays
quarantined. The other 58 IDs have no purge attempts and the existing
transaction fence remains closed. This observation establishes the
provider state at inspection time, with incomplete purge and quota proof.

#### Full rclone read of the retained 1 GiB publication

The independent read-only rclone invocation
`882e1402b0484708bbe2a0c90d64c16e` copied all 1073741787 bytes of
the published object. The two listings matched provider ID 1524437596,
and SHA-256 matched
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
The separate action seal was
`6f3033f51e8989cb5df08be3eaf49934bb5962791c28f11b6524cdf27b80768c`.
The reader used the normal read-only SberDisk backend and verified TLS.
It started with a durable reservation and left its cumulative ledger
at 34108079759/64000000000 bytes and 10676 operations. Scratch data
was removed. The independent audit matched the original 2151-file
inventory, the reader journal, terminal invocation and result SHA-256
`c9afc9c9359f3864e76bf3e53ffe334290392242a4e146e25150b0570e9d7881`.
The original automatic purge remains failed with the earlier intent
retained and the final independently readable.

#### Preserve diagnostic categories around permanent deletion

The SDK retains a sanitized response-body failure and separates it from
the confirmation wait and its visibility limit. The mounted owner records
the execution stage, and strict removal pagination failures expose the
existing pagination sentinel. Error classification changes no mutation
admission, proof requirement or retry rule.

The new response-body regression injects private error text and a
truncated body after the one exact POST. It checks the fixed category,
the original pending and attempt records, absence through SDK GET,
and refusal to replay. The existing list failures now also check that
inconsistent pagination remains typed and cannot confirm the ID.
Focused SDK and ChunkFUSE Linux race tests passed in 2.123s and 46.221s,
respectively, in a network-disabled container with one CPU and 2 GiB.
Both vet checks and the FUSE owner build passed.

### Retry a signed body timeout during torrent verification

The mounted completion worker opens the clean or staged verification
stream before sealing and publishing a torrent. Those streams previously
used the narrower read policy for a signed body timeout. The updated
streams opt into the existing one-retry verification policy. A classified
body timeout admits a fresh signed TLS connection and a separate durable
GET reservation under the original context. The recovered block still
requires its original length and SHA-256 before any bytes are returned.

The comparison used a sealed `2e28257` source and a classified body-timeout
fixture. The ordinary stream control passed on both versions. On the old
version all six verification controls stopped after one GET. The fixed
version recovered the exact clean and staged blocks with and without
read-ahead, stopped after two failures in the persistent case, and
refused a retry beyond the ledger. The test matched the admitted GET
counts, charged bytes and stable source revision in every case.

The new matrix passed in 1.61s within the full ChunkFS race run
(356 passes including subtests, 133.024s). Focused kernel FUSE,
stock lifecycle and signed reset checks passed in 33.141s.
ChunkFS and ChunkFUSE vet and the owner build passed. The network-disabled
one-CPU, 2 GiB container exited 0 with 1145704448 peak bytes, zero
memory events and no remaining FUSE mount. The current native 1 GiB
action still uses its own sealed `8fc8160` binary.

| Private regression output | SHA-256 |
| --- | --- |
| Old behavior | `d6bc65bedcff40060a55da254cbcd9d664601635aa81ad3456118de3855bbfea` |
| Fixed ChunkFS race | `2b6b7f56c4a5b2b568490d955a110caccc23fba97d77b566b1188c30465a7265` |
| Focused FUSE race | `dacaebbce19255c1640e6ae4c3c026d0fb652916e7925005022fe7dc7dff1a04` |
| Built owner | `8aaa00afa02cb1bd6df5fbc6059bb5f863cc7e779844fd407c2302f5038f4545` |

### Terminal mount evidence when the directory is absent

The collector checks the exact test mount path and its descendants
against the kernel mount table. This works for a stopped test that
never created the mount directory. It also checks the terminal unit,
cgroup absence, sealed inputs and journal before collecting evidence.
The inventory and independent acceptance audit remain required.

On the VPS the old mountpoint command returned 1 for the as-yet
absent shared-staging mount path. The collector's new check confirmed
absence from the kernel table, refused the existing production
read-only mount and refused collection for the active 1 GiB unit.
The 204-test local audit suite passed, including child mounts,
escaped path components and malformed mount table evidence.

The checked collector is staged separately in
`/var/lib/sberdav-terminal-mount-proof-06d44e132176/`.
Its SHA-256 is
`06d44e1321769e852a9adb6448cf61d4704747ef9f54817f3f707a15593074b5`.

### Persist whole-lifecycle quota observations

The one-owner fixture writes `quota-before.json` before creating the
provider test root. This leaves an observed account baseline if a
later upload or cleanup fails. After the cold readback it records
`quota-after.json` and checks the capacity, the exact final-byte
increase, and equality with the observed purge result.

The independent auditor checks both files against the purge receipt
and bound controller result. A reported quota window requires both
observations, and a complete older report without these files still
verifies its original evidence. The active VPS invocation uses the
original `8fc8160` fixture.

The network-disabled Linux kernel test with stock Transmission passed
in 217.12s under race. It verified all 33554469 final bytes, confirmed
GC and purge of 16 source objects, matched the quota observations and
cold-read the final with EROFS enforcement. Vet passed. The one-CPU,
2 GiB container exited 0 with no FUSE mount left, peak memory
672739328 bytes and zero memory events. The Python tool suite ran 298
tests with two skips. The audit controls rejected a shifted baseline,
a changed capacity, a missing snapshot and an unbound snapshot.

Focused kernel log SHA-256:
`b0d30130d7a584481bcf80fdcd28bdab43b3a55a0034d5f93abfd38a1f31c2bd`.

### Real-provider retry after injected connection refusal

On 2026-12-05, commit `df4ffab` added an opt-in fault to the Linux live
owner canary. Immediately before the first upload target preflight, its
guard returned one synthetic `ECONNREFUSED`; the next `/files` lookup used
the real provider with normal certificate verification. The fresh scope was
`/_go_sberdisk_rwtest_v133owner_6b2a1fb6e3d94c7a`. The owner upload reached
four bounded POSTs (root, parent, session, multipart), uploaded 4096 bytes,
and wrote one owner receipt. Guard evidence recorded 14 total attempts,
three preflight GETs (the complete listing spans multiple pages), verified
TLS and no rejected routes.

The first live binary then stopped at its assertion requiring exactly two
preflight GETs. It had already completed the upload and receipt; this writer
was not rerun. The guard was corrected to require at least the refusal and
the real retry. A separate GET-only client then confirmed provider ID
`1529965128`, 4096 bytes, full SHA-256
`c79513a4b6b8d0813796f557d2336f00938b501152aba9cc40e9a2f0c9fde121`,
the matching owner receipt, foreign-owner refusal, and zero mutations. That
review used two GETs and verified TLS. Production RO mount stayed active at
PID 2123201 with zero restarts.

The VPS has 1 CPU and 4 GiB; both runs were separately bounded to one CPU,
256 MiB, no swap, and at most five minutes (review: three minutes). The
Linux SDK full race and vet passed after the harness correction. Since the
writer run had a post-upload assertion failure, this is positive real-API
evidence for the retry and successful upload plus an independent content
audit, but the live writer test itself is not recorded as a clean PASS. The
exact state, guard JSON, receipt and review JSON are retained privately in
`dist/p0-02-live-retry-6b2a1fb6e3d94c7a/`; do not replay this consumed scope.
