# Two simultaneous stock Transmission clients, shared staging — real SberDisk acceptance

## 2026-12-14 — exact cleanup and quota for the December 13 scope

The separate scope `/_go_sberdisk_rwtest_shareden_c2f4920fbe5c4a31`
published alpha (335,544,337 bytes) and beta (301,989,859 bytes). Its original
`sberdav-shared-endurance-gcpurge-b82508e-r3.service` remains **FAILED**:
at 8,554.82 seconds the independent alpha source review reached its metadata
GET deadline. Neither the successful later cleanup nor a separate reader
changes that original outcome. No writer actor was replayed.

The separately sealed combined purge plan SHA-256 is
`8aedb475e47bcf51a9ea59c789b5642694a30bb3cfea83f7b2694f74ebb16cc9`.
Its 20 bounded passes completed with exactly 1,221 confirmed sources,
zero retained targets, and 2,560,622,592 source bytes. The loop unit is
inactive/success with zero restarts; its memory peak was 35,831,808 bytes
and memory events were zero. An independent offline verifier matched the
exact plan, every confirmed target, and all 2,442 SDK attempted/absent
receipts; no pending SDK intent remained. Both protected final manifests
matched their original review digests and had no source references, staging,
or pending operations. Namespace review digest also matched. Review digests
use Go's JSON encoder including its trailing newline; raw file hashes are
preserved separately for the before/after cold audit.

Saved quota observations reconcile exactly:

| Observation | Used bytes | Available bytes |
| --- | ---: | ---: |
| Original scope baseline | 109,736,500,843 | 1,021,987,381,653 |
| Before combined purge | 112,934,657,631 | 1,018,789,224,865 |
| After combined purge | 110,374,035,039 | 1,021,349,847,457 |

Creation increased used quota by 3,198,156,788 bytes, exactly sources plus
finals. Purge released 2,560,622,592 bytes. Remaining used quota above the
baseline is exactly 637,534,196 final bytes. This scope reconciles; it does
not explain the other 4 GiB fixture's 8,537,580-byte discrepancy.

Before post-purge cold reads, the original ledger was
47,389,375,908 / 96,000,000,000 bytes and 23,254 operations. It was never
reset or refunded. A first read-only startup refused the 96 GB ledger in
the small-file admission tier before any API traffic, with all evidence and
counters unchanged. That failed invocation is retained. The distinct v2
reader uses the supported large-file admission tier with the same ledger;
its actual reads remain limited to the exact two finals. Invocation
`b13a1a553b6d45edb8c7cf502a0c9aac` is running with a 40-minute reader
deadline, a 45-minute systemd limit, 75% of one CPU, 384 MiB RAM, no swap,
and private test mounts. It requires both full SHA-256 values, EROFS and
unchanged state/queue/journal inventory, excluding only the monotonic ledger.
The separate post-purge cold audit **passed** at 14:56:03 UTC after about
1,145 seconds. Alpha and beta matched both original full SHA-256 values;
each write-open returned EROFS. The independent before/after inventory
matched all 4,903 protected files byte-for-byte, including namespace,
manifests, queue and SDK journal. Ledger advanced by exactly 637,534,196
bytes / 1,824 operations to 48,026,910,104 / 96,000,000,000 bytes and
25,078 operations, without reset/refund. No provider mutation was allowed.
The unit is inactive/success with zero restarts; the test mount and cgroup
are absent. Observed peak was 54,210,560 bytes; terminal journal reports
51.6 MiB, zero swap, and all observed memory events were zero.
Original r3 remains FAILED; this independent recovery/cleanup/read proof
does not convert it into an uninterrupted endurance PASS.

At 14:42:44 UTC SSD was 72% used with 11,851,714,560 bytes free; this was
only 2.63 MB below the 14:31 preflight. Production remained `sber: fuse.rclone`
read-only. Final independent teardown retained production PID 2123201 and
zero restarts. At 14:56:32 UTC SSD remained 72% used with 11,794,616,320
bytes free and 2,294,697,984 available RAM. The intervening inactive release
staging accounts for most net disk growth. Five exact completed audit helper
duplicates were then removed from `/var/tmp`, reclaiming 24,576 bytes;
final free space was 11,794,632,704 bytes. Logs, recovery state, original
owner binary, receipt evidence and credential were retained. Evidence and
one-use audit scripts are retained in ignored
`dist/postpurge-shared-c2f4920f-20261214/` and the original VPS scope.

## Native ext4 endurance profile from 2026-12-01

2026-12-14 fixture correction: the explicit `GC_PURGE=1` variant now admits
64 GB and a 12-hour overall context; retention-only remains 24 GB / 8 hours.
The completed prior scope required about 48 GB for the existing independent
proofs, repeated bounded cleanup passes and cold reads, so its original
24 GB admission could not cover the full path without manual rotation.
This changes only the opt-in test's overall resource envelope. Final/source
sizes and identities, SHA/EROFS/quota assertions, individual GET deadlines,
64-target pass bounds, 50,000-operation ceiling and no-unknown-POST-replay
rules are unchanged. It does not explain or fix the prior metadata timeout.
Existing live guard/file-tier/quota unit selections passed under race in
1.020s with pinned Go 1.26.11; vet and Linux test-binary compile passed.
The first local validation attempt could not execute the test from noexec
tmpfs; a distinct container with executable private tmpfs passed. No OOM
occurred. Logs/state are retained under ignored `dist/endurance-budget64*`.
Fresh full real-provider acceptance is still required; no new PASS is claimed.

`TestOrdinaryStockEnduranceSharedStagingRealProvider` adds a 608 MiB
profile for the target VPS. Two independent Transmission clients share
one FUSE owner, a 32 MiB staged-payload ceiling and a 48 MiB sampled
allocation limit. The deterministic finals are 335544337 and 301989859
bytes. A single persistent ledger bounds source and final transfers
and proof reads to 24 GB through the write owner and the read-only CLI
processes.

The profile requires explicit live-write consent, a fresh root
`/_go_sberdisk_rwtest_shareden_<16 hex digits>`, and private native
paths set by `SBERDISK_LIVE_TWO_STOCK_ENDURANCE_PARENT` and
`SBERDISK_LIVE_TWO_STOCK_ENDURANCE_TOKEN`. State must be on ext4 and
the credential file must be outside it on tmpfs. The file contents
are verified against the deterministic seeds. Both independent plans
prove exact source and final content. Each live source must also
match its original provider ID, size and digest in the upload journal.

The writer-free cold FUSE owner reads both whole files for SHA-256,
checks six independent ranges and requires `EROFS` for both write
opens. Final quota must equal the sum of the two retained finals and
every retained source. The fixture retains its two finals and all
sources. The run is scoped to creation and observation.

The network-disabled ext4 fixture exercises the same shared staging
and full cold reads. The live endurance check is a separate VPS gate.

The opt-in `SBERDISK_LIVE_TWO_STOCK_ENDURANCE_GC_PURGE=1` continuation keeps
this same 608 MiB workload, then reviews and cleans only its two exact jobs.
It requires the existing write opt-in plus explicit cleanup, chunk-delete and
trash-purge approvals. Account-wide quota snapshots are retained as evidence;
the pass criterion is the cleanup transaction's exact before/after release
for the reviewed source IDs, along with final-only plans and a second cold
full-SHA/EROFS read. This avoids attributing another concurrent account test's
bytes to the endurance actor. The continuation compiles locally but has not
yet run against SberDisk.

The 88 MiB race fixture passed in 210.43s in the one-CPU, 2 GiB
container. Both clients advanced together, both final SHA-256 values
matched through a cold kernel mount, and both write opens returned
`EROFS`. The two independent reviews verified 216 sources. Peak
sampled staging allocation was 6664192 bytes with a 6291456-byte
payload limit. The private ext4 mount and loop device were released.
Vet and CLI build passed. The native live test skipped without opt-in
and refused an opt-in invocation with missing native paths before
network access.

The private native bundle built reproducibly from `97250eb` without
network or credentials. Its preflight, owner and test binaries are
sealed in `dist/native-live-shared-608-97250eb-8994723c3d4a4f7a/`.
The terminal verifier accepted both historical real 232 MiB plans
against all 132 retained ownership receipts. Ten negative controls
rejected wrong scope or quota, missing cold or overlap proof, bad
receipt identity and a pending marker. No real 608 MiB action was
sealed or dispatched. The
[December 2 bundle](#december-2-bundle-staged-for-the-next-native-run)
includes the later upload visibility and signed GET recovery fixes.

### Complete local 608 MiB ext4 race result

The sealed fixture passed in 1945.76s on one CPU and 2 GiB with swap
disabled and external network unavailable. Both clients held at least
16 confirmed blocks concurrently. The final plans matched 610 source
references for each file. The writer-free cold kernel mount read all
637534196 final bytes, matched both known SHA-256 values and returned
`EROFS` for both write opens. Peak sampled staging allocation was
34488320 bytes under the 50331648-byte guard. The ext4 mount and
loop slot were released and the same container exited 0.

There were 22868 cumulative `memory.events max` events and zero OOM
events. The cgroup peak was 2147729408 bytes. Those counters cover the
same container's short and long tests. This run establishes the staging
and data integrity checks. Memory headroom and live quota retention on
the VPS remain open.

| Retained input or output | SHA-256 |
| --- | --- |
| Source snapshot | `4743de0913e43aba4bfe09dcd373c150c57d9eb51f1f4a8513fa3f023abdfc66` |
| 608 MiB race log | `77dbc75b9eb22d40e60734c7085d13f03a95e251674df66b40c78f58faec9875` |

### Updated native bundle with cgroup sampling

The immutable `73037ea` source includes the bounded visibility retry
and writer-free pending inspection. Its opt-in 608 MiB bundle is
prepared for fresh scope `/_go_sberdisk_rwtest_shareden_41d2adb180264bbd`
under `dist/native-live-shared-608-73037ea-41d2adb180264bbd/`.
The isolated build verified the three executable hashes. The local
controller check accepted the 132 original historical receipt
bindings and refused all ten altered evidence cases.

The new controller samples cgroup anonymous, file, kernel and shared
memory once per second and retains the breakdown for the highest
observed `memory.current` sample. The separate kernel
`memory.peak` and cumulative events remain in the terminal report.
The local controller check verified the field mapping.

The artifact review is for local preparation. The actual launch seal
requires a fresh GET-only scope and quota proof after the provider
account is available for an independent quota measurement.

| Retained input or output | SHA-256 |
| --- | --- |
| Source archive | `77a1b62dc8688a9bdb29660e2a632a2b0ac908912c66b558a474e0bc4f3709f0` |
| Prepared artifact review | `a8d28e1ea71ba460627ead875511a61a4994981653d2cdb387f23f33e8d72d85` |

### Current native artifacts staged on the VPS

The `a60ffbb` bundle includes the multipart acknowledgment, the
repeated-provider-ID absence check and the private pending-marker
check. Its preflight requires listing-proven absence. An HTTP 404 from
the listing endpoint is a failure. The action serializes both VPS paths
as POSIX paths when generated on Windows. The local check rejected
Windows-shaped paths and retained the historical receipt controls.

The one-CPU VPS confirmed ext4, a character `/dev/fuse` device and
credential metadata mode 0600 on tmpfs. The five staged root-owned
files passed individual SHA-256 checks and the Linux controller's
prepared-action check. The runtime directory remains absent. Fresh
provider admission and the one-use action will follow the running
1 GiB actor's terminal result so each can measure account quota.

A separate transient native service ran the staged test binary
under the `sberdav` UID/GID with one CPU, 2 GiB and zero swap.
The service used loopback-only networking, private mounts and tmp,
an ext4 state directory and a read-only credential directory.
A private tmpfs at `/mnt` hid the production mount from the unit.
The probe checked credential metadata and file access without
reading its contents. Stock Transmission and local kernel FUSE
completed the three-final/four-source fixture in 11.90s, including
cold readback and `EROFS`. The service exited 0 with a cgroup peak
of 15024128 bytes and zero OOM events. No probe mount or live
608 MiB runtime remained. Production RO stayed at PID 2123201
with zero restarts.

| Staged or retained evidence | SHA-256 |
| --- | --- |
| Source archive | `e4c9f23b8cdecd2c9a2cbe8a390df3a2578a5a633d3723381360c4e02af17b5b` |
| Preflight executable | `5d800fac129b95f1cc7bb4c5958aeac1c3d3804555d57dd87759ce615ddf19f7` |
| Owner executable | `67661aecc2cbcd89ea642a8e6f100f70fbea5d8c25f947e6b53e2700b6dce5d2` |
| Test executable | `816d1d406e840455cf7ccb4a3c06375da9e02b30fddcf586ce1b2ab592d3e8a2` |
| Controller | `c019c2e1c589f41938299c27e8f2bd8d064e54cabd1990a3facbff081fa9c1c5` |
| Prepared artifact review | `609c505937d2c2cba7852fcd638b407d4083a979c0f73049b550cb98ccbb4f21` |
| Native service probe script | `230673275406efdc98982e2b70a635e4b8c5c2986e9e23f18561ed4eae65845a` |
| Native offline probe log | `fef3c24fc5f57f9a751298295cc04dadd43b3338f64f702936b7fc0e9d45a086` |

### Terminal audit for the prepared live scope

The planned service name is
`sberdav-shared-endurance-41d2adb180264bbd.service`. After the same
invocation exits, `scripts/audit_native_shared_staging.py` takes the
native state directory, the reviewed action SHA-256 and the recorded
invocation ID. It checks systemd and the mount and cgroup paths,
then binds the controller report to the exact terminal journal
record. It reuses the pinned staged controller's evidence functions
to verify the two final SHA values, cold reads and `EROFS`, staging
overlap, quota, ledger and original SDK receipts. Memory pressure
counts are retained and the audit requires zero OOM events.

The verifier is staged under
`/var/lib/sberdav-shared-audit-41d2adb180264bbd/`. VPS verification
matched the six script checksums and the sealed Linux controller.
The prepared-only action was rejected as live evidence and the
native runtime directory was absent. Four local tests checked
report mismatches, memory peak and OOM evidence, and refusal to load
an unreviewed controller. The shared terminal verifier's 15 tests
passed.

### Real native launch on December 1

The earlier 1 GiB invocation had stopped after the stock transfer
and during source verification. Its cgroup was absent and the
failed terminal evidence was sealed before starting the separate
608 MiB quota measurement. [Earlier terminal evidence](VPS_PREPUBLICATION_REVIEW_20261201.md).

Verified-TLS GET preflight confirmed the fresh scope and at least
2550136784 available bytes. At 09:53:06 UTC, the sealed `a60ffbb`
action started as invocation `97a338f28f424215801a33731316b459`,
initial PID 3221147, with one CPU, 2 GiB and swap disabled.
The action caps cumulative transfers at 24 GB and 50000 logical
operations. It admits creation and observation in the new scope.

The actual controller consumed its action once and initialized the
test state. The first observation found four source ownership
receipts, zero pending SDK markers, and 14680064 reserved bytes in
seven operations. The production RO service retained PID 2123201
with zero restarts. Terminal acceptance remains pending.

| Input | SHA-256 |
| --- | --- |
| Fresh GET preflight | `f873ff28f37dd33348855b1f8ccab3ca7f595bccbf2cf0786e3f41936d9a3a63` |
| One-use action | `ab7f329759d32f3acb3be6766c09d721b639215bd0d8766f43104effac6180e1` |

### Failed terminal disposition

The original invocation stopped at 09:58:35 UTC after 329.20s.
Transmission logged 7.8 and 10.7 percent. The kernel owner reported
`operation=write cause=uncertain read_phase=download_body` with
`stage=signed_download cause=deadline`. No final was published.
The cgroup and test mount were absent. Peak memory was 120016896
bytes and all memory events were zero. Production RO stayed active
at PID 2123201 with zero restarts.

The independent local audit bound the failed controller to the
same systemd invocation and inventoried 480 entries. It verified
383 staged records totaling 33488896 bytes and all 39 original
upload receipts. One Volume intent has a matching confirmed SDK
receipt. The audit reconstructed its exact 2097152 bytes and SHA
from 524288 bytes of staged coverage plus zeros because the block
had no predecessor. Both manifests and that intent are retained.
The SDK has zero pending markers and there are no GC or purge
transactions. The frozen ledger is 165675008 of 24000000000 bytes
in 79 operations.

The audit used local files and systemd. The terminal review copies
are under `dist/native-live-shared-608-a60ffbb-41d2adb180264bbd/terminal/`.
The original action remains consumed and the observed failure is
the terminal result for this scope.

| Terminal evidence | SHA-256 |
| --- | --- |
| Controller | `096beb86a0b5e0d2af080ddcfae750a28f622cb782068520f7d15808c8a82843` |
| Journal | `a49e50dacb21f65a70aff8f461b2a3ab9d65c97926f55add5b61c3f31fb98e53` |
| Inventory | `50478000d87a1d8f1ed057ccfd1cfe4fa054eafc4a8373f7e8ab88a2ab44e88b` |
| Review | `7fd29eb5c38589d8f02a33bfbeb6ee79f0a59fde3ffb767b1111f8e78f3f6505` |

### Exact GET-only proof of the retained confirmed block

A separate native observer used the original SDK receipt for the
pending Volume block 10. Normal verified TLS confirmed the original
provider ID 1520244651 and all 2097152 bytes. The SHA-256 matched
`15090a6daef0772e4e8cbb53c3b08af57dabb5f4cb391f1828270fbf714edfa3`.
Fresh parent listings before and after the single payload GET matched
the identity and available revision. The observer saw two listing
pages in total.

The observer reserved 2097153 bytes and 13 operations before
network access. Combined accounting is 167772161 bytes and 92
operations out of the original 24 GB ceiling. The original ledger
and all 480 terminal entries remained byte-identical. The observer
left no cgroup. The separate active 608 MiB test uses its own scope
and ledger.

The result proves that the stored object matches the confirmed
receipt and retained staging. The original invocation remains a
failed checkpoint. A later mount or state continuation must use
separate reviewed evidence.

| Observation evidence | SHA-256 |
| --- | --- |
| Observer prepayment | `6a4ded80753870f2edc6ddabbf9f8804a40e5d5957873cb503d481487bbd86a9` |
| Observer result | `d3780cea4d255f9dd6cf77263689767de009a54f25f2ddbcafafdc1cabc82f26` |

### Read-only mount of a separate copy

The first copy's local carry helper used a publication file limit
above the offline store's supported limit. It refused before
starting FUSE. The second copy carried the observer's reservation
using `TransferBudget.CarryForwardSpend`, preserving 167772161
reserved bytes and 92 operations. Its source, stage, queue and
journal otherwise matched the terminal inventory. The owner
refused at namespace selection because the supplied copied queue
path differed from the absolute path sealed in the namespace.
This check occurs before provider client construction.

Automatic approval rejected the proposed third launch with a private
queue bind and `ReadWritePaths` for the original absolute queue path
because it could permit writes to the original evidence. The unit
and runtime directory remained absent. All three attempts leave the
original checkpoint and the independent GET-only result intact.
This scenario still lacks a native FUSE recovery proof.

#### Isolated copy with the original absolute queue path

A root-only export captured the state, queue and SDK journal. The
480-entry VPS inventory matched before and after the export. A local
Docker container with external networking disabled unpacked the copy
at the original absolute path inside its own filesystem. The first
local attempt used the offline-store backend and returned
`invalid namespace` because the stored namespace binds the SberDisk
backend. The copied namespace and queue were kept in their original
format for the next attempt.

The `51f0940` FUSE owner then opened a fresh copy using the read-only
SDK and a local TLS fixture. The fixture presented the exact provider
ID and reconstructed bytes already verified by the independent VPS
observer. The race test matched all 443 copied entries before startup.
The owner settled pending block 10 in the copy, the kernel returned all
2097152 bytes with the original SHA-256, and write-open returned
`EROFS`. The queue and SDK journal stayed byte-identical.

The fixture received two GET requests, one carrying the payload.
The copy's ledger gained exactly 2097152 bytes and one operation
over its original 165675008 bytes and 79 operations. The container
used one CPU, 2 GiB and zero swap. The race test passed in 1.700s,
the owner exited, the mount was absent and all memory event counters
were zero. External provider requests and access to VPS state from
the container were zero. The real GET-only proof and the native
recovery gate retain their separate dispositions.

| Private validation artifact | SHA-256 |
| --- | --- |
| Export archive | `8bc274f42e6bfac567146c1841868276cbf0cec9c5445cd9b6fc38b8bcab5890` |
| Probe source | `fb88164ec0148492cd6165c11f044edde0d68fee35c9727f865a2acca5459d19` |
| Race result | `4a21244be7d895b415744466fc5fb7164c9950268fa4e3754124f88f882a20b1` |

### Retiring idle GET connections after a signed deadline

The local TLS HTTP/2 control reproduced a body stall on one connection,
then a second stall on another stream over that connection. A signed
immutable-block deadline now closes the failed response and retires
idle read connections before the existing retry. The read-only
transport forwards idle retirement. Active bodies and the separate
upload transport keep their connections.

The HTTP/2 fixtures require a different connection after the injected
stall. Confirmed-PUT verification and read-only review both recovered
in the existing attempt budget. Persistent timeout, ledger refusal
and changed identity still fail closed. Confirmed-PUT cases retain
one session, one multipart request and the original ownership receipt.
The normal immutable-read test still returns its first body timeout.
The real provider log establishes the deadline phase. It does not
identify the connection used for each attempt.

Both focused HTTP/2 matrices passed five race repetitions in 35.703s.
Full SDK and ChunkFS race passed in 59.483s and 147.180s. Full rclone
race, vet and the CLI build passed. Focused FUSE race passed in 22.083s,
including stock, signed source failure and GC interrupted-source proof.
All cgroup memory events were zero.

#### Retrying while another HTTP/2 stream remains active

A verified TLS fixture held an unrelated signed download open on the
same HTTP/2 connection as the stalled block. Idle retirement left
that connection in use. The previous owner sent its next GET over the
same connection and hit a second body deadline in all three race
repetitions.

A signed timeout now sends the existing bounded retry through a
separate download transport with connection reuse disabled. The retry
still resolves current identity and reserves traffic before download.
The SDK retains the same pinned host, credential, TLS and redirect
checks. The unrelated stream remains on its original connection and
returns its full payload.

The two focused matrices passed five race repetitions in 40.203s.
The read-only concurrent case used two accounted block reads, kept the
original stream readable, and sent zero mutations. In the confirmed-PUT
matrix each case retained one session and one multipart request.
Persistent stalls and budget refusal continue to preserve pending
state. The sealed 608 MiB VPS invocation uses the earlier idle
retirement build.

Full root and rclone race and vet passed on a tracked-only source
snapshot. The SDK and ChunkFS race suites took 66.778s and 163.933s.
The focused FUSE race passed in 26.745s with one and two stock
Transmission clients, signed publication source failure, and GC
source interruption. ChunkFUSE vet and the owner build passed.
The one-CPU, 2 GiB container used no swap and recorded 1260744704
peak bytes with zero memory events. The initial wider command included
private `dist` fixture packages and stopped on package setup errors.
The repeat excluded that tree.

| Private validation log | SHA-256 |
| --- | --- |
| Negative race control | `b46649997b49c0c4499ca0c65e34c8d66ae74493bb8698c50668143a7b10fb88` |
| Five fixed race repetitions | `75983f9708581a202891cbdb63370192b89c51782481da8a9a692ba51beafa2c` |
| Tracked-only root race | `6a64eedf136c3a582f2415931d491b8c7c738d42102e32916e4322f52595b89b` |
| Focused FUSE race | `41087e35da096922801a7d02df903128dcebd64fdf4115d795b0b20eca90eda6` |

### Fresh provider run after the HTTP/2 change

The `51f0940` build and its pinned auditor passed the Windows
prepared-action check, historical ownership controls, and separate
Linux SHA and format verification on the VPS. Verified-TLS GETs
then proved scope `/_go_sberdisk_rwtest_shareden_85d8968fc2cf4fb1`
absent and quota sufficient. The previous terminal review matched
its retained digest.

The new one-use invocation `92defa683da9473281735ed43bdeeaac`
started at 10:19:58 UTC as PID 3226570 with one CPU, 2 GiB and
swap disabled. Its independent ledger cap is 24 GB and 50000
logical operations. The action admits test-object creation and
observation. Both stock clients started and the owner recorded
two source receipts, zero pending SDK markers, and 6291456 bytes
across three operations. Production RO stayed active with the
same PID and zero restarts. Terminal acceptance is pending.

#### Terminal visibility failure after acknowledged multipart

The `51f0940` invocation ended at 11:51:33 UTC after 5495.18s.
Transmission recorded 62.0 and 70.3 percent. The owner logged
`uncertain=true stage=visibility cause=not_visible`. The durable
SDK marker records a complete successful multipart acknowledgment.
It has no corresponding ownership receipt. The observation establishes
the post-acknowledgment lookup failure. The later provider disposition
has not yet been observed.

The independent collector verified the exact failed systemd invocation,
mount and cgroup absence, 869 unique original receipts against every
current and retired reference, and all 383 staged record SHA-256 values
covering 33438416 bytes. The SDK and Volume markers agree on block 76,
2097152 bytes and the declared SHA-256. Only 262144 bytes of that block
are staged, so local full reconstruction requires its original
predecessor. There are no finals, GC transactions or purge transactions.

The frozen ledger is 4953473024 of 24000000000 bytes over 2362
operations. Peak memory was 138240000 bytes and every memory event
counter was zero. Both inventory reads matched all 1311 entries.
The collection used only local files and systemd. The verifier
distinguished namespace IDs from Volume IDs, matched the SDK's
ID-suffixed receipt names and compared parsed journal records.
Leave the consumed actor and the uncertain upload frozen. Production
RO remained active at PID 2123201 with zero restarts.

| Retained evidence | SHA-256 |
| --- | --- |
| Action | `5fbd42ea70f4261636a259606e6a48e9d19519771974719d98bfe9879ff964b8` |
| Controller | `a3ecdac76be0d1359b618126e27e8ecdb6c72be68a9a897e490909a85b96bb21` |
| Owner log | `c099a0e5fc231e8ec1ea2bf1fbdcfbd857cbfd1c90eb45ccb54d52f165a6af0a` |
| Journal | `a53e63410ba78285c4e85cd9b0c12108a2475b61665fbd4c7e5b10abb062bbcd` |
| Inventory | `e91237fe9082f54d600001b6e683758792193b9e42559d260ac67e63799d319d` |
| Review | `3834c021a5a97ed239de0efe6b2200d1a2038fcfb68901e5d3f141abf6ac32c0` |

#### Late provider visibility confirmed by GET

A separate read-only observer found provider ID 1520458401 under
the exact acknowledged path. It downloaded all 2097152 bytes and
matched the pending SHA-256. It also read the original predecessor
under its receipt-bound ID 1520371425 and SHA-256. Overlaying the
three retained records independently reconstructed the same pending
SHA-256 `cdf1f8402b7a6fbe969dce551caec9879d4062bca26534f64821c3e974244984`.
Two complete five-page listings bracketed both reads and matched the
same provider identities and revisions. The check establishes eventual
visibility, with no measurement of the first instant it was visible.

The first observer unit stopped before exec with status 226 because
its namespace setup attempted to traverse the production FUSE mount.
An isolated negative-network check passed with a private read-only
`/mnt` tmpfs instead. The second exact action exited 0 with two
payload GETs, zero mutations, and both pending markers retained.
All 1311 checkpoint entries matched before and after each attempt.
The transient cgroups were absent and production RO stayed active
at PID 2123201 with zero restarts.

Both observer reservations remain accounted for. The original ledger
stays at 4953473024 bytes and 2362 operations. Including both external
reservations gives 4961861636 bytes and 2426 operations within the
original 24 GB ceiling. The failed owner and both observer actions
remain consumed. The durable acknowledgment and later exact payload
provide evidence for reviewing the upload visibility window.

| Retained observer evidence | SHA-256 |
| --- | --- |
| First reservation, pre-exec failure | `59cb6313fc344b465fad30c5d3bad6aea2c0d0eefcb56998922973b357d5f97a` |
| Second reservation | `9fab11b8789efdc2a946904248ade90493c287698e7095b971a5f2cf1c6a2fa6` |
| Exact GET result | `e1486a36b7a047371e1864f1348e42a83d0e5e6cadc1eaf6a07b44d055b98fe9` |

#### Longer bounded waits for acknowledged upload visibility

The original SDK exhausted 12 lookups in 4.8s of fixture time
and returned `visibility/not_visible` when the exact name appeared
later. The acknowledged upload now increases the pause following
each complete missing-path observation. The maximum pause is 8s.
The same 12 lookups can span up to 52.8s of pauses plus the GET
durations, subject to the caller's context. Transport and pagination
failures retain the short polling cadence and existing admission
rules. Folder and other mutation lookups still use 400ms between
polls. No wait is added after the last exhausted lookup.

The delayed fixture proved the precise original path, provider ID
and SHA-bound receipt after one session and one multipart request.
The virtual clock checks exhaust all 12 observations on persistent
absence and stop at the caller's deadline without another GET.
Unknown outcomes still retain their durable marker.

Three focused Linux race repetitions passed in 37.630s. Full root
and rclone race and vet passed. The SDK and ChunkFS race suites
took 75.237s and 156.563s. The focused stock, two-client, exact GC
and publication SIGKILL suite passed in 33.225s. ChunkFUSE vet and
the owner build passed. Peak memory in the network-isolated
one-CPU, 2 GiB regression was 1320443904 bytes with zero events.

The separate one-vCPU VPS check used only loopback, 512 MiB and
no swap. It passed the delayed upload and all focused boundary
cases, with 25247744 peak bytes and zero events. The test binary
could not access the provider credential or production mount.
The original local native build command failed to pass its shell
quoting. Building from a separate shell file succeeded. This
change still needs the fresh real-provider actor.

| Private validation log | SHA-256 |
| --- | --- |
| Negative race control | `cdd090b0990e7c7cb27292c3ca4057f97c5d41cb7c9e2179d0a46517a5cec09c` |
| Three fixed repetitions | `b910aa3d62b54b00412941c08823fff4cef0a8bedaa45326638c04484399d642` |
| Full root race | `30c6b935009263e1d33267db03faa0db9b4e65fad41a1faf1fac21f1acfa43eb` |
| Focused FUSE race | `938faca374765756f0f84f4d97c714b90472cebf01c61838dbc308e14bfef4f9` |
| VPS loopback native run | `35d94bd9f7775b0071f202d9489039e328c7b092f2a598e1b94e81847fd34532` |

#### Stock Transmission with one delayed source listing

The TLS emulator kept one acknowledged source absent from complete
listings for seven seconds. With the earlier polling schedule, stock
stopped before publication with `visibility/not_visible` in 11.48s.
The same fixture on the fixed source observed six missing listings,
then retained the original exact source receipt. It recorded zero
replayed session or multipart requests.

The unchanged stock/FUSE path then published three finals from two
registered jobs, purged four owned sources and checked cold readback
and EROFS. The delayed case passed under race in 28.37s on the original
fixed baseline and 27.27s on `45fc9ba`. The current-source healthy
control and delayed case together passed in 45.777s. The isolated
one-CPU, 2 GiB container used 761815040 peak bytes with zero memory
events and no remaining test mount.

| Private validation log | SHA-256 |
| --- | --- |
| Old kernel control | `4aa7dc3902be8d0ef8e71d420cb38356a9c89812a2b566fd1ebcda159c483e71` |
| Fixed kernel control | `c676c18a7048509bb9bea675971fd2854da3424043d48b70986f6ee3bf63b957` |
| Current-source kernel race | `9466b76a60600ce2723aa2027431d9a89145bf41e8d09dad29e14e4fb302e6e5` |

The same invocation subsequently passed the earlier failed
run's transfer positions. The two clients reached 9.7 and 11.9
percent. There were 67 confirmed upload receipts and one SDK
pending marker at that observation. The cumulative ledger had
283115520 bytes and 135 operations. Peak memory was 119398400
bytes. These are active-transfer measurements.

| Input | SHA-256 |
| --- | --- |
| Source archive | `1bb122d02025dde876732673e10877333b25dc8e2cd4b01928b27a42aeb1b4f5` |
| Prepared artifact review | `d437c5f20bc7f051ef3aea2d615dc932e2ad1d2f07f412b516c31ddeb8936e40` |
| Owner | `26d75b5214d458fa9af49e9eda25181dfc99ea13a048c6d936cc69edc43ca81b` |
| Test binary | `06a35c5c082182af4250ac11fb247084b5ba4f3e535a09a2e3248da91691a0f4` |
| Controller | `8a02fa10bf7d3b929e058e525860ea675a9898913bf013a9fee4784312874e69` |
| Fresh GET preflight | `bab7d41e098c6201c1afd9cfbd8de603594ce7af1cf56d58e6a3f60ee01cb5d2` |
| One-use action | `5fbd42ea70f4261636a259606e6a48e9d19519771974719d98bfe9879ff964b8` |

### December 2 bundle staged for the next native run

The `593e422` source was built in a network-disabled Linux
container under one CPU, 2 GiB and zero swap. The prepared profile
retains the two deterministic finals totalling 637534196 bytes,
the original 32 MiB stage and 48 MiB sampled allocation limits,
and 24 GB and 50000 logical operations for the new scope. The
controller permits creation and observation inside that scope.

The local preflight and controller checks matched both historical
plans and all 132 original ownership receipts. Ten changed inputs
were refused. The terminal proof suites passed 27 tests. On the VPS,
all five prepared artifacts and six auditor files matched their
SHA-256 values. The test account can execute the three binaries
and cannot write the binaries or tools directory. The VPS auditor
recognized the pinned controller and refused the prepared-only
review as live evidence.

The new scope is `/_go_sberdisk_rwtest_shareden_50a009a0aabf4709`.
The 1 GiB invocation `1da9430801b64ef4a5a6c68850f4212f`
was active at staging. A fresh quota and scope preflight belongs
after its terminal result so the two tests have separate account
quota windows. At staging, the new service and state directory
were absent and no live action or provider preflight had been
created.

A separate network-disabled Docker run started the full 608 MiB
offline-store workload on a disposable native ext4 volume with the
same owner and test binaries. The binary skipped the live test
without opt-in and refused an opt-in with missing native paths
before starting the offline workload. One private FUSE mount
and both stock client processes were observed.

| Prepared input | SHA-256 |
| --- | --- |
| Source archive | `ee8c8274e9c9454ce8ffdcd2b313d5178d91ec437d3f342bd2f245b3024dbdd9` |
| Artifact review | `a455f0967e4a37e43853bd12b740eebecfc4579a442127fa7e77ad2b7acff4b8` |
| Owner | `e118aefcba891e3289cdc24d1618f53fa36b7f2be3b6a27f8a9430c275d91cc4` |
| Test binary | `ce013f956e31275ded01a6e61b983bfe594b40b42158b493450df582f96277fa` |
| Preflight executable | `f6a5e5cca35ea3035d67da8debf2da3bd2efb2e06307ccc92ae9bba264376061` |
| Controller | `ce8c68d49c4d2388dc95ec7f947a3cd885611534aac599cb80db93f515843e4b` |
| Terminal auditor | `e44e8ae6f287e8033b226e64c23f87a33a5011a91e99b13c83e27d8510f8408b` |

### December 2 native ext4 rehearsal completed

The same-binary 608 MiB local run passed in 1925.27s. Both
Transmission clients advanced concurrently. The overlap snapshot
held 16 and 35 committed blocks. Independent CLI proof matched
614 alpha and 640 beta source objects. Both cold kernel reads
matched the original SHA-256 values across 637534196 final bytes
and both write opens returned `EROFS`. The reassessment of the saved
plans matched the canonical manifest digests and all 1254 source
keys, sizes and SHA-256 values.

The one-CPU container exited 0 with no FUSE mount remaining and
zero OOM events. Sampled staging peaked at 34480128 bytes within
the 50331648-byte guard. The cgroup reported 2147909632
peak bytes and 23677 memory-limit events, including the offline
store's file cache. The retained finals and source copies totalled
3267362804 bytes. Apply fresh account quota evidence to the real
provider run. Its original 2550136784-byte admission floor is
below this offline retention measurement.

| Private result | SHA-256 |
| --- | --- |
| Terminal test log | `4c2229df22cc5f4f691349c63d739b02454273fefb7966e7667518d11e505711` |
| Alpha plan | `b86b6c0eee1b1af939a4b54372e83a023b9d1b81f98492b111ee208ffd943976` |
| Beta plan | `4477258b8bf394d4d16999380196373d79bb0fb8596cc25d9d6c32f13c1dfa75` |
| Independent manifest and plan audit | `b3318b493e5d4423fcd9c9bda2725fe92f2eacdaafba815acc3ff3d78506023f` |

### December 2 quota-bounded native bundle

The 608 MiB run retains every uploaded source generation as well
as both finals. Its previous free-quota floor was below the
rehearsal's 3267362804 retained bytes. The endurance profile now
checks the existing 24 GB metered payload ceiling against free quota
before the first sandbox write. The ledger reserves every source
and final upload before dispatch. The separate preflight and its
action verifier use the same floor.

The `3103bac` bundle also carries the signed verification-stream
timeout retry, independent TLS after a final range reset and retry
of a short final range. The Linux opt-in gates, focused FUSE race
(18.307s) and ChunkFUSE vet passed. The local bundle controls
accepted exactly 24000000000 available bytes and refused one byte
less. The terminal proof suites passed 27 tests. On the VPS the
five artifacts and six audit files matched their hashes and the
auditor refused the prepared-only review as live evidence.

The prepared scope is `/_go_sberdisk_rwtest_shareden_b381e67783a84f3c`.
The 1 GiB predecessor invocation was still active at staging.
Fresh provider admission follows its terminal quota window. The
new service and state directory were absent. This build's full
local regression was started separately.

| Prepared input | SHA-256 |
| --- | --- |
| Source archive | `2a558833469c978e2296f905339f5b707a351e01f4ad378dc10b9ed1bd758f84` |
| Artifact review | `d444ed06c62897bd7a4b23efe1c28862d4c0992925bc9893e80e6ba2d5dded35` |
| Owner | `fc3450074e199e94105917941b210412db259b6d8aa06c839402a62d220a53cf` |
| Test binary | `a38a8076627789cf744af13b6d4adb4c70923f6144fd8c2704b2380791e476f9` |
| Preflight executable | `b5a2a003caab0f0a90a7f9edccca5778880e283053181ef5b8aa9c98d883f4c5` |
| Controller | `05732056993724feb326a59e583ac6a3bead76b44c00a63766290bef39972d3a` |
| Terminal auditor | `59981ddf442454e00c4e6ba4623af8847af5e058375065e9b68fe5255dc3dbe9` |

### Verify the predecessor before taking a new quota baseline

The local quota-window check binds the preceding 1 GiB action SHA-256
and exact systemd invocation to its successful terminal controller
report. It checks the sealed runtime inputs, terminal cgroup and
mount state, and the known native provider-writer services before
and after reviewing the report. A failed predecessor needs a
separate disposition of its provider effects before the next
account quota baseline.

```sh
python3 -B scripts/check_native_quota_window.py "$predecessor_parent" \
  --action-sha "$predecessor_action_sha" --invocation "$predecessor_invocation"
```

The result `local_quota_window_clear=true` records a snapshot of
the managed writers on this VPS. Take the fresh verified-TLS GET
preflight and scope proof after this result.

The five local tests passed. They covered an exact terminal
invocation, a running predecessor, a writer appearing during the
check, a failed or rebound report and a changed terminal state.
The 23 terminal-journal proof tests also passed. On the VPS the
checker in `/var/lib/sberdav-quota-window-b381e67783a84f3c/`
refused the active invocation `1da9430801b64ef4a5a6c68850f4212f`.
The separate service scan found the managed writer too.

The staged `run-quota-preflight.sh` in the same private VPS directory
checks the pinned binaries and invokes the quota-window check before
creating an attempt directory. A successful handoff permits only
the verified-TLS read preflight in a separate systemd unit with a
512 MiB memory limit and a read-only credential binding. The native
negative control ran the full launcher and refused the active writer.
The refusal left no attempt directory or new service.

| Private result | SHA-256 |
| --- | --- |
| Staged quota-window checker | `c2dda86b5148f9a9b563a26b23ab4b3fb86379dfadae5d597cd719d81734ce0f` |
| Native active-writer refusal | `d82bebd65e208ec23be33c9a54ec43702cf2869ab3cd7c05a57e44d130e99f64` |
| Staged read-only preflight launcher | `8fd1aa49831c8a3e8b007811aefdc14560dc95d4e159f8fbe0c1433e5d4e2b06` |
| Native launcher refusal | `12f56ea92232d4cfdf2133953cbb934c760dbc812732c232e2252589f99b8a2a` |

### Bind one preflight attempt to the 608 MiB action

The staged `run-bound-quota-preflight.sh` uses the same quota-window
and verified-TLS checks. A successful attempt produces `receipt.json`
with its directory name and the SHA-256 of both the predecessor
handoff and the provider preflight. Use the receipt hash emitted by
the native launcher with `scripts/seal_native_shared_action.py`. The
sealer also requires the prepared review hash and exact predecessor
unit, invocation and action hash. It creates a new action file.

Stage the original provider preflight, handoff and receipt alongside
the sealed action as `preflight.json`, `quota-handoff.json` and
`quota-admission.json`. Use the bound auditor staged in
`/var/lib/sberdav-quota-window-b381e67783a84f3c/bound-admission-v1/`
to check those inputs and the terminal shared-staging result.

The 303-test Python suite completed with two skips. The admission
tests accepted a matching attempt and refused mixed reports, another
predecessor, a failed preflight and insufficient quota. On the VPS the
staged launcher refused the active 1 GiB writer before creating an
attempt, and the staged sealer refused to create an action without
that attempt. A successful real provider preflight is pending.

After the 1 GiB predecessor terminated with an uncertain multipart
outcome, the launcher refused its terminal failure with
`predecessor needs a separate quota disposition`. No new preflight
attempt or writing service started. The predecessor's separate
point-in-time GET observation is recorded in the
[terminal report](LARGE_AUTOMATIC_LIFECYCLE.md#terminal-multipart-timeout-after-full-source-proof).

### Fresh 608 MiB runtime after the quota review

The explicit failed-predecessor handoff verifies the terminal
invocation, original ledger, retained source proof and sealed
provider review. The live preflight must agree with the reviewed
available quota and cover the 24 GB ceiling plus the 1073741787
unresolved bytes. The original authority, journals and pending
upload remain retained. The local Python suite ran 307 tests with
two skips, including refusals for a changed quote, incomplete
observations and an insufficient reserve.

Preflight attempt `PZLSM2Mr` matched both quota readings, confirmed
the new scope absent and sealed the one-use action below. At
12:54:01 UTC, invocation `d725bf65bffa4adcb1946f961dfb02de` was
active as PID 3525101 with the private kernel FUSE mount and both
stock Transmission clients. They had reached 5.6% and 6.5%.
The transfer ledger had reserved 20971520 of 24000000000 bytes
in 10 logical operations. The 1 CPU, 2 GiB and zero-swap service
had peaked at 90583040 bytes, with zero memory events. The production
read-only mount stayed active at PID 2123201 with zero restarts.
Finals and the end-to-end resource and quota result are pending.

The scope is `/_go_sberdisk_rwtest_shareden_b381e67783a84f3c`.
The sealed profile retains both finals and their source generations.
The terminal verifier is staged under
`/var/lib/sberdav-quota-window-b381e67783a84f3c/bound-admission-v2/`.

| Private result | SHA-256 |
| --- | --- |
| Terminal quota read for the failed predecessor | `502346520f178b88fbf78f95061e600bc67881d5179257d9ce94e45796ef7de9` |
| Handoff | `20af0202e2c9cb7d03595dd64c8f5377b0ccc035a6e5db2259160abd3d377ff3` |
| Verified-TLS preflight | `3b85c37c201b5bc23f695f2125fcdb1d49ded23c66d8d6a417a290607672c0f8` |
| Admission receipt | `1e5328129b548598397c27476d70d7f177e9a420cd2ade13611576a1324f375a` |
| One-use action | `67bd1f1bf18a8cea6ce2ad22a995fb9dc11bb4cf6cd57bc46a958dbe5b95be4a` |
| Staged admission tool manifest | `b522350fb3b0d04d5dc8668ec8183068f3d5a5cbd5f47fec337c8b03b704bc97` |

| Staged input | SHA-256 |
| --- | --- |
| Bound preflight launcher | `67527dd1592ec1b4e262e7cd43fad29fe2392ced7994191712af9485a2e5c7ff` |
| Admission tool manifest | `8c698676cc34f4a28ecfccf3b54582303e631b879e26c0fdc1d5f850a8702f9e` |

#### Terminal result of the December 2 two-client run

The `3103bac` invocation stopped after 1742.83s at 13:22:27 UTC.
Transmission recorded 23.6% and 37.7%. The owner reported
`visibility/not_visible` during a block upload. The SDK's retained
version-4 marker records a successful multipart acknowledgment.
It matches the Volume intent for block 88, 2097152 bytes and the
same expected SHA-256.

A local audit matched all 182 current and 141 retired references
to their 323 original SDK receipts. It checked the SHA-256 of all
320 staged records covering 33456128 bytes. Both volumes had no
final intent. All 657 state, queue and journal files matched before
and after the audit, with zero provider calls. The original ledger
retains 1652555776 of 24000000000 bytes across 788 operations.

The test mount and cgroup were absent. The service peaked at
124956672 bytes with all memory events at zero. Production RO
continued at PID 2123201 with zero restarts. The failed
invocation and its one-use action are consumed. The durable
acknowledgment supports a separate exact GET observation.

| Private result | SHA-256 |
| --- | --- |
| Controller | `6fffc28e76b9da04b94a2364500b85ff7c169433ea48847096c85c1ce3c793ed` |
| Owner log | `eb971c0c8e9c006a8824bc53a33bb2e93a800f64b51d18d32b067fb67604f29d` |
| Local audit | `7649eb7dfb22248c8614d5af20fc675d98061ddbd965e18455d64837d2bbdf07` |

#### Exact GET after the December 2 visibility failure

The separate unprivileged observer reconstructed the original
2097152-byte block from a zero base and the three SHA-verified
staged extents. A network-isolated run with the credential hidden
proved the reconstruction before the live observation.

The verified-TLS GET-only run found provider ID 1523034709 under
the exact path. It read all 2097152 bytes and matched SHA-256
`401279bd12ca878fbde9761bf09914c571cf371c989e62de0f8e0d6e46e6d185`.
Four listing pages bracketed the single payload GET and confirmed
stable ID, size and timestamps. The first instant of visibility
was outside the observation.

The observer exited 0 with no remaining cgroup. The original 657
files, both pending markers and the original ledger were byte
identical. The external prepaid reservation stays recorded as
2097153 bytes and 32 operations. Cumulative admission is
1654652929 of 24000000000 bytes across 820 operations. The
production RO mount remained at PID 2123201 with zero restarts.
The original two-client run remains failed. The observer action
has been consumed.

| Private result | SHA-256 |
| --- | --- |
| Observer action | `d3ed5d5238d92d70aec2d2d48f437bf9a239963ecff2e59152bc70dc69e2b926` |
| GET result | `b9f4de115a6de8d75ccf0af67493261ade38026b8270b2fda2a10e46f6f09721` |

#### Retained quota after the December 2 two-client failure

A separate verified-TLS GET observer matched all 324 retained
object IDs and their exact sizes against the original 323 SDK
receipts and the later-visible acknowledged chunk. Seven listing
pages covered the owned scope, both chunk directories and the
empty final namespace. The two quota observations matched
1038437799492 available bytes, exactly 679477248 below the
original preflight. The earlier unresolved 1 GiB final still
requires 1073741787 bytes of headroom in a later admission.

The observer used no payload downloads or mutations. It exited 0
with its cgroup absent. The original 657 local files matched
before and after. The separate reservations now leave cumulative
admission at 1654652929 bytes and 852 operations, with the
original actor ledger unchanged. Production RO stayed active
at PID 2123201 with zero restarts. The observer action is consumed.

| Private result | SHA-256 |
| --- | --- |
| Exact object review | `a5c68bf5c6680ccaa1b5949204329f0337f7fc22f5345bf7fe3469775fbcfff5` |
| Observer action | `eeaeb5d05018268cbeb792fb4bc1279a375d6ec7f9ae56b63cc3c40fcea5ef53` |
| GET result | `4e10acedf59aed9ec2a71cac3b284d871d340300f5c767d99435ad0bad723983` |

#### Spread acknowledged upload observations over a longer window

The acknowledged upload path now caps the pause between complete
missing-path observations at 24 seconds. Twelve observations span
up to 121.6 seconds of pauses plus the GET durations. The first
seven observation times and all caller deadlines keep their
existing behavior. Other mutations
and transient or inconsistent listings retain their short cadence.
The successful multipart acknowledgment remains durable before
lookup, and GET exhaustion keeps the pending marker.

With the earlier schedule, the simulated object appearing at 90s
remained absent at the final GET at 52.8s. The same test on the
new schedule found it on observation 11 at 97.6s. The virtual-clock
tests also verified a 70s caller cancellation and the twelve-GET
limit at persistent absence. This controls the client lookup
window. The provider's actual first visibility time remains
unmeasured.

Three focused Linux race repetitions passed in 1.033s. The full
SDK race suite passed in 62.102s and vet passed. The two ChunkFUSE
kernel scenarios passed in 253.598s, with stock Transmission,
exact publication, cleanup and cold readback. The delayed
loopback scenario recorded six absent observations and zero
replayed mutations. ChunkFUSE vet and the owner build passed.
The one-CPU container exited 0 with a 708968448-byte peak, zero
memory events and no remaining test mounts. The Windows focused
recheck passed in 13.068s after the first runner reported a
temporary-directory cleanup error. Both outputs are retained.
A fresh real-provider run remains open.

#### Fresh 608 MiB runtime with the longer visibility window

The `3eff407` build incorporates the wider acknowledged-upload
window and the streamed publication request gate. The new
verified-TLS preflight confirmed the fresh scope
`/_go_sberdisk_rwtest_shareden_acc073ccaf5c4702` and matched
1038437799492 available bytes from the retained quota review.
The 24 GB live cap and the earlier unresolved 1073741787-byte
final both fit. The separate preflight reserved 32 metadata
operations and zero payload bytes. The live ledger has its own
24 GB and 50000-operation limits. The new scope retains its
finals and sources.

Invocation `0ceef7848c734edcbbdcaaf2551c5cdd` started as PID
3538755. Its private FUSE mount and both stock clients were
active at 14:03:33 UTC. The one-CPU, 2 GiB and zero-swap service
had peaked at 74784768 bytes with all events at zero. The first
ledger sample recorded 2097152 bytes in one logical operation.
Production RO remained at PID 2123201 with zero restarts.
Terminal evidence remains pending.

At 14:38:38 UTC, the same invocation reached 33.5% and 39.5%.
Both clients passed the progress points of the previous failure.
The private FUSE mount remained active. Its ledger had
2168455168 of 24000000000 bytes over 1034 operations. Peak
memory was 132382720 bytes with all events at zero. Production
RO still had the same PID and zero restarts.

The prepared bundle passed 11 refusal controls and its historical
plan parser matched all 132 original receipts. The terminal
auditor now binds the same preflight and prior quota report to
the new pinned controller. Its 11 focused tests passed. The
auditor is staged in
`/var/lib/sberdav-shared-audit-acc073ccaf5c4702/`.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `d935e32d30a7cb995e31d202bf307f110bc5bd52627a9d1946409bd301c041ed` |
| Native owner | `15e585727e85da429898c0198085aeadf11c7d65764b60e4e5da726e5b68f6d3` |
| Native test | `1c30d7dce859cd7938b1d36cfe249258b5f47cea795fdbadfec86f3fb7356b13` |
| Controller | `7916da03f089ace7ee63ced6e3eadfe63800e84fa3070d8074ba4138a5dba8af` |
| Prepared review | `d131ad5c838bf52a12a8746a1cedd5efe79e43178a64f34c7ea55878e3f8fc33` |
| Fresh preflight | `43eb8a160107bc1d89c0676d81de1e6071c207a44fea8ca418880d0115c03239` |
| One-use live action | `256452dfdf604821751888b5148e74d72c85307d659dbf251b2b4bae9bcaaf98` |
| Terminal auditor manifest | `1acd445ae0d1ba58e414b712682f928d7b13593506a1e14a90476d530e99bf31` |

## 2026-11-24 live 232 MiB checkpoint

Date: **2026-11-24**. Dedicated real provider sandbox:
`/_go_sberdisk_rwtest_v149shared_536a872ebd7747dd`.
Repository fixture `TestOrdinaryStockSharedStagingRealProvider`, using
the separately pinned immutable build identified in the run action
and **verified TLS**. No purge and no cloud cleanup were authorized.

## Evidence files (private test outputs; not committed)

Under `dist/two-stock-shared-live-20261124-536a872ebd7747dd/`:

| File | SHA-256 |
| --- | --- |
| `action.json` | `eb84944af3ed557630aef4e02026ee7152b2358fe1f30a9967c6754f6942926f` |
| `result.json` | `b1925cf694d03dc38e522e50f756eea0d6e0a9a9ca60ffc82e1c02cb28509e8d` |
| `stock.log` | `3408502b376c9ad97d3f0d7ed8c7a6a621a18a04288e99fe6e90eb75428f886e` |
| `alpha.bin.plan.json` | `fad5ecadb0308829150fc2c16cfac746e58d54b4e288721699eaecf20380d835` |
| `beta.bin.plan.json` | `54b5700876864c75a3879c60f8b05410e821483e9245ab3fcc6de9604a7bdcf9` |

On Windows, verify with `Get-FileHash -Algorithm SHA256 <path>`.
The `stock.log` contains:

```text
SHARED_STAGING_BOTH_STOCKS_ADVANCED blocks=[8 11] peak_physical_bytes=68403200
SHARED_STAGING_REAL_QUOTA_USED_DELTA bytes=515899380
SHARED_STAGING_NATIVE_FINALS_PASS bytes=243269620 sources=130 staged_payload_limit=67108864 peak_physical_bytes=68403200 initial_free_bytes=0
--- PASS: TestOrdinaryStockSharedStagingRealProvider (3344.76s)
PASS
```

The separate `result.json` records `passed=true`, `exit=0`,
`helpers_terminal=true`, `mount_absent=true`, `oom=false`,
`jwt_discarded=true`, `snapshot_copied=true`,
`exact_finals=true`, `cold_ranges=6`, `erofs=true`, and
`quota_used_delta_exact=true`.

## Scope and performance

- **Two independent stock Transmission clients** downloaded
  concurrently through **one** native FUSE owner and the same global
  staging budget. Both completion callbacks ran, both protected
  ordinary finals were published and confirmed.
- Final sizes: `alpha.bin = 117440529` and
  `beta.bin = 125829091` bytes. Total **243269620 bytes**.
- Exact cloud finals, recovered independently from the original
  immutable local GC-plan files:
  - `alpha.bin`: provider ID **1504428240**, 117440529 bytes,
    SHA-256 `90dd2b43668fc533f259da0290da4385a28af9c0a26865ae74e7acb77c8d6d64`.
    **58** original chunks / **121634816** bytes.
  - `beta.bin`: provider ID **1504434043**, 125829091 bytes,
    SHA-256 `664b872fcd63307535c7b2641ba71131384f57bd0a10724638fec53971b3be33`.
    **72** original chunks / **150994944** bytes.
- Original chunk objects: **130**, totaling **272629760** bytes,
  with exact source references in both GC-review manifests.
  No source cleanup was performed.
  Sum of final and original source bytes equals the exact observed
  occupied-quota delta:
  `243269620 + 272629760 = 515899380`.
- Block size: **2097152** bytes; configured total active staging
  payload: **67108864** bytes (64 MiB). Peak sampled physical
  state was **68403200** bytes (~65.2 MiB), which includes
  metadata/other local physical overhead. This is within the
  test's **80 MiB** sampled-physical cap; the 64 MiB threshold
  applies to the staged payload, not all physical state bytes.
- Observed occupied-quota delta **515899380 bytes**, equal to the
  precomputed expected delta. Network transfer ledger ended
  `ReservedBytes=2229469148` of `MaximumBytes=6000000000`,
  `AttemptedOps=995`. This is cumulative attempted payload,
  not the observed quota delta.
- After both clients finished, independently verified plans
  bound the two final SHA-256 values and sources. A writer-free
  cold kernel FUSE mount matched **six independent 32 KiB
  ranges** across the two protected finals; open-for-write
  correctly returned `EROFS`.
- Physical container memory peak: **232964096** bytes under a
  **2 GiB** cgroup limit; run duration **3353.91 s**.
  No OOM was observed. The owner and helper processes reached
  terminal state and the FUSE mount was unmounted.

The launcher later forcibly stopped the completed disposable
test container (Docker reported exit **137** with
`OOMKilled=false`). This is **not the test's result**:
the independent persisted test output reports `exit=0`,
`passed=true` and the test log explicitly says `PASS`.
Do not infer acceptance from the Docker exit code alone.

## Remaining before v1

This establishes concurrent stock-client use with bounded shared
staging for the tested 232 MiB aggregate. Target VPS acceptance
and live endurance remain open. The independent 512 MiB cleanup
and quota proof is in [the 2026-11-25 checkpoint](INTERRUPTED_LIVE_CHECKPOINT_20261125.md).

On 2026-11-25 the two original plan hashes, both verified ext4
manifests, all 132 SDK ownership receipts and the original
2229469148-byte / 995-operation ledger matched. The offline
review grouped 58 alpha sources in passes of 24, 24 and 10, and
72 beta sources in passes of 24, 24 and 24. Both finals are
protected. The private inventory has SHA-256
`ffbaacd3491a5cba3078b487f4bc418d230b0038b90689152802464cc3b9cfc0`.
It records the original provider proofs and requires a fresh
full-file GET and exact source verification before any cleanup.

## 2026-11-25 — independent real-provider preflight PASS

The sealed `6f55d4b` CLI reopened a separate native ext4 copy
with a nil writer and verified TLS. Both complete final hashes
and all 130 source IDs, sizes and hashes matched the original
plans in 456.88 seconds. Both planner exit markers were zero.
All non-budget evidence matched the original byte-for-byte.
The cumulative ledger reached 2749562832 of 6000000000 bytes
and 1393 operations, adding 520093684 bytes and 398 operations.
The container exited without OOM and discarded the temporary
credential. The preflight issued zero provider mutations.

| Fresh ext4 artifact | SHA-256 |
| --- | --- |
| `alpha.bin.json` | `2e1f12828e15a2129c7781ff56f62f9632ebc8401d86a98a22306a37481bc301` |
| `beta.bin.json` | `e976727db8bb3085436b02f9f4ce55a5bca9861820c8d7d8688fe4d3c21009cb` |
| Transfer ledger | `780011a3b10cdf3a681bbd112e7672f62046b06cf5d84259ec04e7acaf094450` |

The new source proof supports a bounded cleanup continuation.

## 2026-11-25 — first bounded soft-delete pass PASS

The CLI confirmed exactly 24 alpha sources (50331648 bytes) in
402.11 seconds and stopped with the durable transaction paused.
The original alpha final is verified, 34 alpha references remain
active, and the beta manifest and all 132 upload receipts are
byte-identical. The SDK journal contains 24 owned Trash receipts
and zero pending markers. The run did not permanently purge
objects. Docker exited without OOM and discarded the credential.
The cumulative ledger is 3345154051 of 6000000000 bytes and 1796
operations. The exact first-pass action SHA-256 is
`2af58cc6fd80f55e30a827ec740aa38eab1ec3d8bc3c92a76b519487d7b6f232`.
The paused transaction SHA-256 is
`82033af130159dea8fd9c037b4f8ad2583c580ec4d852f28db75c30a9ae56bd0`.

A separate 121.12-second nil-writer GET-only run on native ext4
verified the original alpha final in full, all 34 remaining alpha
objects and the 24 exact original Trash IDs. The receipt, fence,
manifests and SDK journal stayed byte-identical. The ledger advanced
to 3533897748 of 6000000000 bytes and 1902 operations without a
reset. The ledger SHA-256 is
`193954d5bf33243f29e2bd7906c36c765f76fe3fb7deff75a136210d26a8871a`.
The review issued zero provider mutations and exited without OOM.

## 2026-11-25 — alpha soft-delete completed on SberDisk

The next two bounded passes confirmed 24 and 10 more original alpha
objects in 282.55 seconds. Both native exit markers were zero. The
transaction recorded 58 confirmations with phase `complete`, the
exclusive fence was released, and the alpha manifest has a verified
final with zero source references. All 132 original upload receipts
and the beta manifest were byte-identical. The SDK retained 58 owned
Trash receipts with zero pending markers. The container exited
without OOM and discarded its credential.

The cumulative ledger reached 3861053494 of 6000000000 bytes and
2108 operations. The resumed action SHA-256 is
`792989584623eb57b5e7e331e0d2301bab7d7f849fb96045ee61e05257d7e3a3`.
The completed transaction SHA-256 is
`62b980b8c515191f9c75c281f164eb9013910830360466e72de512f2125aeb46`.
The 72 beta source objects, both finals, and all Trash objects remain.

The separate nil-writer review reproduced the full alpha SHA and
all 58 exact Trash IDs. Its alpha plan file SHA-256 is
`fd85ef031bd1d8f1c4bd7146c0c84cdbf12bd88be5d34aa46a25f9b22672f710`.
The subsequent beta review stopped with `unexpected_eof` during
the final payload proof, the finest stage available in the log.
Alpha's native exit was zero and beta's
was one. No provider mutation was sent. The stopped native ledger
retains 4104323114 of 6000000000 bytes and 2115 operations, including
the incomplete read. Its SHA-256 is
`102e21856931495d18503d5ca0d2daf2a54ff52ce2457a9043f1e7bbd5dac07c`.

A new ext4 clone used `5d4b9d3` for the beta GET-only review.
It reproduced the whole beta SHA and all 72 original active
source IDs, sizes and hashes in 212.58 seconds. The native plan
and preserved alpha review share the same namespace, queue and
manifest digests. The carried ledger reached 4381147149 of
6000000000 bytes and 2334 operations. This successful live pass
reserved exactly 276824035 bytes, one final and 72 sources.
The live container exited without OOM and discarded its credential.
Fresh beta plan SHA-256 is
`255827559c433300a32fac469e7e97e2be3907dbea5a8b54ead65ec69d546628`.

The injected short-body cases checked a full second hash, a second
truncation, close identity failure, budget refusal and SHA mismatch.
After correcting the synthetic store root, the focused Linux race
suite passed in 4.857 seconds with vet and CLI build. The wider
GC planner, executor and purge race suite passed on the same ext4
source in 233.513 seconds.

## 2026-11-25 — both soft-delete transactions completed

The three beta passes confirmed 24, 48 and 72 cumulative sources in
817.50 seconds. The independent receipt auditor matched each exact
sorted prefix and all three native exit markers were zero. Both
manifests retain a verified final with zero source references. The
alpha transaction and its 58 original Trash receipts stayed exact.
The SDK holds 130 Trash receipts, 132 original upload receipts and
zero pending markers. The fence was released and the runtime exited
without OOM, discarding its temporary credential.

The cumulative ledger is 5463277436 of 6000000000 bytes and 3139
operations. The beta transaction SHA-256 is
`f0f50e2650a962ad0c794be2f9ec7db9a70c5f06b88d333e370ac122444604f6`.
The first independent combined provider and cold FUSE review uses
`8da0ac5`, whose cleanup diagnostics distinguish final stream open,
read and close failures. Its focused Linux race, vet and CLI build
passed before the live review.

## 2026-11-25 — combined exact Trash and cold FUSE review PASS

The separate nil-writer `8da0ac5` CLI verified the two complete
original final SHA-256 values, all 130 exact provider Trash IDs and
272629760 bytes of source ownership in 150.02 seconds. Both verified
finals total 243269620 bytes. The cold kernel mount matched three
32 KiB ranges against the original seed for each file. Both write
opens returned `EROFS`, and unmount succeeded. The two completed
receipts, manifests, SDK journal and all non-budget files were
byte-identical. The container exited without OOM and discarded
the temporary credential. Provider mutations were zero.

The native dry-run purge plan SHA-256 is
`f92c2db53f187d8a7aeef627ddb65097e15b40fb61f5b28eddaaf46cc49d821e`.
The carried ledger reached 5706743664 of 6000000000 bytes and 3155
operations. Permanent purge and exact account quota release are
the remaining gates for this scope.

## 2026-11-25 — separate purge preparation

The budget helper rejected an incorrect prior SHA on an offline
ext4 clone and left the ledger byte-identical. The exact application
on a new network-disabled clone changed the ceiling from 6 GB to
12 GB and retained 5706743664 reserved bytes and 3155 operations.
The donor, provider proof, manifests and both original receipts stayed
byte-identical. The rotated ledger SHA-256 is
`17412bdd92c04a457f184034c3d57eb0942a092651038bc31ae809b9a10496f6`.

The private scope SHA-256
`1b40c84f34b708e97ae1ed41112860b969c164dbc511f569b435d25541d7ecbe`
binds six passes of 24, 24, 24, 24, 24 and 10 exact original
Trash objects, both protected finals, and a target quota delta of
272629760 bytes. Take the quota baseline once the concurrent 1 GiB
writer finishes, so the account-level delta can be attributed to
this cleanup.

## 2026-11-26 — all 130 permanent purges and quota return PASS

The independent test writer had stopped before the quota baseline.
The bound six-pass exact-ID transaction confirmed 24, 48, 72, 96,
120 and 130 original sources in 1521.55 seconds. SberDisk reported
272629760 additional available bytes and exactly the same drop in
used bytes. The account quota ceiling was unchanged.

All six native exit markers were zero. The separate completed
GET-only invocation returned zero and left the terminal receipt
byte-identical. The offline SDK audit matched 260 exact attempted
and absent records. Both original GC receipts and the read-only
donor stayed exact. The runtime exited without OOM and discarded
its ephemeral credential.

The terminal purge receipt SHA-256 is
`82f16ea8e3e77052edc2b6e7e289a0a8c48aa72f52b36f705e054a5c049398c3`.
The cumulative ledger reached 7652900624 of 12000000000 bytes and
3494 operations. Its SHA-256 is
`5ab055ce4e91abf89a8a5faf9e84fefdb9236298f6b113088c1c67f5d33e42c8`.

The independent post-purge ext4 run took 171.09 seconds. The
nil-writer CLI proved all 130 exact objects absent and matched
both original full final hashes. A cold kernel mount verified
six 32 KiB ranges against both seeded files and returned
`EROFS` for both write-open attempts. The receipt and all
non-budget evidence stayed byte-identical. The mount detached,
the runtime exited without OOM and the credential was discarded.
The read-only run performed zero provider mutations.

The cumulative ledger reached 7896366852 of 12000000000 bytes
and 3509 operations. The separate two-job auditor independently
matched both contexts, every exact pass prefix, account quota,
the 260 SDK records and the six original cold ranges. This closes
the 130-source cleanup and quota gate for the two-stock scope.

## 2026-11-26 — full post-purge read through packaged rclone PASS

The sealed `a2cd5b0` Linux rclone host loaded only the read-only SberDisk
plugin. With verified TLS, `lsf` listed exactly `alpha.bin` and `beta.bin`
in the ordinary `files/` tree. Two `copyto` commands wrote 243269620 bytes
to native ext4. A separate `fuse.rclone` read-only mount with VFS disk
caching disabled independently read both complete files. Both paths
matched the original per-file sizes and full SHA-256 values. Kernel
write-open returned `EROFS` for both.

The live actor took 209.83 seconds, detached the mount, exited without
OOM and discarded its ephemeral credential. A network-disabled observer
then reopened the ext4 volume read-only and reproduced both complete
file hashes. The rclone mount emitted the known nonfatal
`no overview data found for "sberdisk"` diagnostic.

The four provider-facing commands performed zero mutations. The separate
rclone reservation increased from 2000000 bytes and nine commands to
552000000 bytes and thirteen commands. This is the predeclared external
reservation. The original ChunkFS ledger remained byte-identical at
7896366852 of 12000000000 bytes and 3509 operations.

Private evidence under `dist/rc-rclone-postpurge-live/`:

| File | SHA-256 |
| --- | --- |
| `action.json` | `271ce90388ac652c577b6c992173bcec066a3476b60a5b26dc8fdb66b84a9e1e` |
| `result.json` | `9b576db74ad2311c7b9bff2364edf7acfe7212e10fdd0840198e6022f0bb4a5d` |
| `independent-native-check.json` | `ee3ca45f0b3854c0195021d06dc4c830e32e97cecd627aff0c3f221eb5423099` |
| `mount.log` | `3e41411b55966799a6513f1c6d861d87a87471c3ee865323bef10955e4e1bd06` |
### Terminal result of the extended-visibility 608 MiB run

The `3eff407` invocation `0ceef7848c734edcbbdcaaf2551c5cdd`
failed after 4424.6s. The two stock clients last reported 53.5%
and 63.7%. The first recorded FUSE write failure was a TCP reset
during the metadata GET that verifies an already confirmed block.
The controller exited with the test mount and cgroup absent.
Peak memory was 134074368 bytes, with all memory events zero.
The production read-only owner kept PID 2123201 and zero restarts.

The independent local audit sealed 1170 original files. The two
registered jobs had zero finalization attempts. There were 747
current or retired references and one Volume intent with its exact
SDK upload receipt. All 748 receipt IDs and hashes matched their
references, with zero SDK pending markers. The 384 staged records
matched all 33521664 bytes and recorded hashes. The original ledger
stopped at 4213178368 of 24000000000 bytes and 2009 operations.

A separate read-only observer matched all 748 provider IDs and
2 MiB sizes, found no finals and obtained two stable quota readings.
Available quota fell by exactly 1568669696 bytes from 1038437799492
to 1036869129796. The observer used 12 verified TLS connections,
zero payload bytes and zero mutations. Its separate 32-operation
reservation brings the cumulative total to 2041 operations. The
original actor remains failed and its Volume intent stays in place.

| Private result | SHA-256 |
| --- | --- |
| Original inventory | `66ffac3dbd3a042c65eecae2ae4b45ac0f26e7eeb4158da202801fd105786a0b` |
| Local terminal audit | `f428bac80fd314cca001846f0f01b2c37de3d44da90df4315604124be123e7f2` |
| Provider quota observation | `eba0dd7ab0fa25500e262c757a9a095021e7e4d1e9901c5f57bb3bf0644599d6` |

#### Retry a reset during the metadata GET

The SDK now shares its single pre-response GET retry among TCP resets,
timeouts and EOF. It retires idle read connections on reset. An actual
TLS loopback reset after the exact receipt was durable reproduced the
pending Volume intent on the old SDK. The fixed path committed the
identical block with one upload and one logical verification GET.
Two resets preserved the intent and staged bytes after two metadata
requests and one upload. Four race repetitions of the SDK and ChunkFS
matrices passed in 10.489s and 10.611s. The SDK and ChunkFS vet passed.
Fresh 608 MiB two-client acceptance with this build remains open.

The full SDK regression of `a3e3bb2` exposed an extra retry in
upload preflight. The low-level reset retry stacked with the
writer's whole-list retry. Two controls reached the session POST
where the writer's existing rule required it to stop. The fix
places reset recovery only on `FindFirst`, the presence lookup used
by immutable block readers. Full `Find` and upload acknowledgment
polls keep their original retry paths. Three SDK race repetitions
passed the shared retry and preflight controls in 23.980s.
The three ChunkFS TLS reset repetitions passed in 8.438s.

### Verify the full quota window for the next two-client test

The quota handoff can now take its expected available balance
from the independently audited final snapshot of a successful
1 GiB predecessor. The handoff binds both terminal evidence
seals and carries the reserve for an older unresolved final.
A failed predecessor still needs a separate read-only disposition.
When both generations have unresolved finals, the handoff carries
both reservations.

The next 608 MiB plan binds its exact preflight, handoff and
32-operation metadata reservation. Before creating the sandbox,
the fixture seals the observed quota and compares available bytes
to the admission. After both cold reads it saves another snapshot
and checks that the account capacity stayed constant and used
bytes increased by the exact size of the two finals and all
retained source generations. The terminal review independently
verifies both snapshot hashes and their arithmetic.

The Python suite ran 320 tests with two skips. The controls
rejected a different quota snapshot, a changed capacity, another
retained-byte delta and an altered reservation. Four race runs
of the initial and final quota unit controls passed in 1.137s.
The current 1 GiB invocation keeps its sealed `a3e3bb2` artifacts.

#### Prepare the next native 608 MiB bundle

The `3b86181` fixture and owner built offline on one CPU and
2 GiB with all memory events zero. The separate 88 MiB race test
passed in 210.06s using two stock Transmission clients, a kernel
FUSE mount and a private ext4 image. Both clients advanced
before either finished. The two finals totaled 92274676 bytes
across 219 retained sources. The cold mount matched both full
SHA-256 digests and enforced EROFS. Sampled staging allocation
peaked at 6672384 bytes under the 8388608-byte test ceiling.
The runner exited 0 after releasing the mount and loop device.
ChunkFUSE vet passed.

The VPS has the prepared-only bundle for
`/_go_sberdisk_rwtest_shareden_4b49bf12157e48f9`. Its binaries,
controller, launchers and quota verifier matched their hashes.
The native unit controls passed with a private network namespace
and credentials hidden. The mock admission using the exact
prepared plan accepted its sealed attempt and rejected a changed
provider report. On the VPS the preflight launcher refused the
active 1 GiB invocation `d0ff815c41914e0aab30031d7a2d803e`.
The new attempt directory, action, runtime state and service
were absent. Production read-only kept PID 2123201 and zero
restarts.

| Private result | SHA-256 |
| --- | --- |
| ext4 race log | `65e173eeba7f665b14fdbbab4518d3effe047cf960b66a32f2342e2962ff153a` |
| Candidate source archive | `1bdc4b4c067ed56161f3bda956256c2f6c023cefebeff7f0a737ead6799e2abd` |
| Prepared review | `e16f4e36cbe8de359cd46d9660bd94b92ddfc024ed2e3fd3bfc8faa0663eac06` |
| Controller | `edbc13e340eaf5dcde7f9ca3b80c0e301fbab808eca058cb47bb25fe0a1ed403` |
| Preflight launcher | `128393218918e621d0c57784f40902a78140d44ced4323e6dd197d0b8e184746` |
| Live launcher | `ebb6d4a0b7e31edc2f3240be2050c86fbf8b4f335cb71fd708dce59d539a84ff` |
| Quota verifier manifest | `9982516f2e216ecdedfce1bddd699d97a6789c33024bd666a067d2814c042148` |
| Native active-writer refusal | `1e0547b1efa747863ae65b2fdd783f79f91e4d11d492929aa42ac4e6fb1e2e75` |

#### Launch after a predecessor stopped before publication

The quota verifier accepts a separate, sealed source-only disposition
after a terminal actor stopped with its callback held. It verifies
the original inventory, manifest, registered job, callback markers,
receipts, provider IDs and sizes, and the zero-payload reservation.
Both quota snapshots must agree, with the full delta accounted for by
the original sources. It carries the older 1073741787-byte unresolved
reserve without charging any additional final for this stopped actor.
Tests reject a changed manifest, provider inventory, balance, callback
observation, mutation count or reservation.

The VPS kept the original prepared scripts and binaries. A separate
verifier bundle checked the 1 GiB failure's GET-only report. The fresh
preflight confirmed authorization, scope absence and exactly
1034549679684 available bytes. It recorded one admission receipt.
The local launch review then accepted the sealed action.

The existing `3b86181` owner and two stock Transmission clients
started in `sberdav-shared-endurance-4b49bf12157e48f9.service` with
invocation `98f878e2a6614a668ce33aff46007a8d` and initial PID
3715773. The fixture saved the admitted quota before its first write.
Both clients advanced, with an initial check at 5.6% and 6.4%. The
cgroup had one CPU, 2 GiB and zero swap. Its measured peak was
87441408 bytes and all memory events were zero. The production RO
owner retained PID 2123201 and zero restarts. Terminal acceptance
still requires the full finals, cold checks, quota delta and audit.

Both clients reached the held callbacks and the fixture released
both for publication. It had observed 16 committed blocks per client
during overlap, with 34476032 sampled physical staging bytes.
At 05:30 UTC one queue job was verified and one pending. The
ledger stood at 8789164049 bytes and 3918 operations, with a
175329280-byte RAM peak and zero memory events.

| Private result | SHA-256 |
| --- | --- |
| Predecessor provider report | `7147fb1c0ab25459b7d46b5c15f41a64884586526eea00253d5aaff7103ad1c5` |
| New verifier manifest | `4fc4e6730958cae375e3802f8163b8ed114264a3d6d08e8120951f099944bc37` |
| Fresh quota handoff | `e319af2ae446c510cb2feb20c35d1c5c1825771bc9a8d56405e77e7cb8b849b0` |
| Fresh provider preflight | `be930553ea8d18ff36674505bc0f35f28f6e97131fe0db8b2a6397aee425aec2` |
| Admission receipt | `e021b0238d469d45bb0abca99e349628d1112c47fba38f91d71de7e4f07b81bb` |
| Sealed live action | `e838cdab88e7e33907a30ddcc9e11a32fc05ce0fb3202764bd9d6859e43350f4` |

#### Native 608 MiB two-client publication and cold-read acceptance

The `3b86181` run passed in 10206.09s and ended at 06:04:25 UTC
on 2026-12-03. Both stock Transmission clients published ordinary
files. Separate GET verification matched each final's provider ID
and full SHA-256, all 1236 original source IDs and hashes, and all
1238 ownership receipts. A fresh read-only kernel mount matched
both full SHA-256 digests and returned EROFS for writes.

| File | Bytes | Provider ID | Source objects | SHA-256 |
| --- | ---: | ---: | ---: | --- |
| `alpha.bin` | 335544337 | 1524178834 | 626 | `188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11` |
| `beta.bin` | 301989859 | 1524183797 | 610 | `3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f` |

The two clients committed 16 blocks each during overlap. The run
used a 32 MiB staging payload limit and peaked at 34476032 sampled
allocated staging bytes under the 48 MiB guard. Peak RAM was
175329280 bytes on one CPU and 2 GiB with zero swap and zero memory
events. No test mount or cgroup remained. Production RO stayed
active at PID 2123201 with zero restarts.

Available quota moved from 1034549679684 to 1031320065616 bytes.
The exact used increase of 3229614068 bytes equals 637534196 final
bytes plus 2592079872 retained source bytes. The cumulative ledger
closed at 14155972560 of 24000000000 bytes and 6326 operations.
The test retained both finals and every source with zero pending
operations. It performed no GC or purge.

The independent root audit bound the controller to the original
invocation and verified one start, one successful terminal record,
the exact quota delta and the resource evidence. All earlier
failed attempts retain their original status. The complete
automatic 1 GiB lifecycle and repeated mixed-load endurance with
cleanup remain separate acceptance gates.

| Private result | SHA-256 |
| --- | --- |
| Terminal audit | `1b8c8551bd947993ccb911631d94f5642453288230d70726b10b6fb61bac5430` |
| Controller result | `1912974f7d3521eb58f5239d6df1b6398d526f2cac5c7cb6ca8be32791b568ea` |
| Runtime log | `b3a52a90a756d3a3df338e20c144e282885dfac4613346f29d961e3b3d550e1b` |
| Before quota | `058e51023b0a440f5cba31c28bc0f3f1b30b0c05e41f959f6f9e5e699c8e722f` |
| After quota | `bd6456f4d432931d9d36849974a92a4a9484a4b35c9c010f7f42c97f1efb880e` |

#### Exact retained cleanup candidates for both native jobs

On 2026-12-04 the original service was inactive, with no test mount or
cgroup. A local VPS audit held the original namespace and queue locks
and checked both archived job seals, both manifests and all 1238 original
SDK upload receipts against the two pinned historical plans. The 626
`alpha.bin` and 610 `beta.bin` sources have disjoint IDs and keys. Their
combined size is 2592079872 bytes. The two protected final IDs, sizes
and SHA-256 values match the original terminal proof. The transfer ledger
still records 14155972560 bytes of 24000000000 and 6326 attempted operations.
The audit made zero provider requests. It changed no actor files and the
production read-only service still had PID 2123201 and zero restarts.

The local review SHA-256 is
`bb75c952025668bef44545ded529ee5c6e0816cceeef47bda74b24f2a15aecfc`.
The draft SHA-256 is
`a18b66e1ee5bb8abc242d09e93be1dff32c708aa1bbd091c55b4015c47bf5080`.
It pins the two source sets and both protected finals, and proposes
an accounting ceiling of 32 GB while retaining all existing spend.
The VPS ledger remains at 24 GB. Before execution, each GC plan needs
fresh provider proof matched to that job's original candidates, and the
combined purge needs fresh Trash and final proof. Wait for the separate
3 GiB cleanup quota observation to close before taking a quota baseline
for this scope. No cleanup was launched from the draft.

A separate provider review of `alpha.bin` and its 626 chunks started at
11:21:11 UTC on 2026-12-04. Invocation
`2033e81126144e7e91f556d2a95deaa1` runs the checksum-pinned `5be78aa`
CLI in its GET-only planner role, with no writer and no FUSE device.
It uses a quarter vCPU, 256 MiB, zero swap and a 2 MiB/s application
rate limit. The current scope still uses its existing 24 GB ledger.
The runner recorded the original state, queue and SDK receipt hashes
before and after planning, excluding the cumulative ledger from the
byte-comparison. It ended at 11:58:27 UTC. The independent audit matched
all 626 source IDs, keys, sizes and digests, the protected final ID and
full SHA-256, and the original two-volume namespace and queue seals.
All non-ledger evidence matched. The test mount and cgroup were absent,
the memory peak was 18554880 bytes with zero memory events, and the
production read-only service still had PID 2123201 and zero restarts.
The existing ledger reached 15917580257 bytes of 24000000000 over
7053 operations. The run did not mutate cloud data.

| Private result | SHA-256 |
| --- | --- |
| Fresh `alpha` GC review | `101c5d78fbd5d1cbe0b1f44823fbd4132bdea2571ad6942d218646c315cd1edb` |
| Independent terminal audit | `8191b5773a1afeda96507779ed94d1a4973ea6612f457ecebed4a337b19fed21` |
| Terminal ledger | `83590a71a6dd136064ab1f21064bece0b1718cb158ce43eaf4449692111306e4` |

After the provider review terminated, the `9176b9d` CLI applied the
reviewed 24 GB to 32 GB increase to this original stopped namespace.
It preserved exactly 15917580257 reserved bytes and 7053 operations.
Invocation `676cf00af671449887aaa62b1900b48f` exited zero in 126 ms
with private networking, credentials inaccessible and a 256 MiB limit.
The before/after state, queue and SDK receipt inventory outside the
ledger matched. The new ledger SHA-256 is
`efb7bab62ea7128c5c9ec40a8dc27f7ca9adfc90430d14d5c8eff256afa95ecc`.
This operation made no cloud requests. The reviewed source GC is pending.

#### Separate GET-only review of the beta sources

The original alpha review anchors 1252 non-ledger file hashes. The
separate beta review keeps the same 32 GB test ledger, with 15917580257
bytes previously reserved and 7053 operations. The exact plan protects
final ID 1524183797 and independently reviews 610 sources totaling
1279262720 bytes. This review has no SDK writer, no FUSE device and no
quota-changing action.

The first beta invocation `3313aa5e8baf44ab9520e4daec11be89` stopped
before the first metered request. The CLI opened the existing queue lock
with read-write access on a read-only mount. A network-disabled native
control reproduced `EROFS` and acquired the same exclusive flock with a
read-only descriptor. The original beta attempt retains its failure,
unchanged ledger and matching before/after evidence.

A separate invocation `d8d8472c6b654bb3901c495f291301a8` allows the
existing lock file to open read-write while keeping the queue records
and SDK journal read-only. It uses 15 percent of one vCPU, 256 MiB with
zero swap, and one admitted request at 1 MiB/s. The live ledger has
advanced, and an isolated terminal auditor is waiting to compare the
fresh plan with the original sealed beta file. Quota-changing 608 MiB
cleanup still waits for the 3 GiB purge quota proof.

The successor CLI uses the existing queue lock read-only in the normal
GC planner, interrupted GC dry review and purge planner. It still takes
the exclusive flock and refuses queue or namespace changes during these
reviews. A Linux bind-remount fixture reproduced the original `EROFS`
with `e5f8d61`. The successor produced a five-source plan with identical
queue, state and journal bytes on the same read-only filesystem. The
focused planner, interrupted review and purge race run passed in
39.059 seconds, followed by vet and a CLI build. It peaked at 746192896
bytes with zero cgroup memory events. The live beta review still runs
the previously sealed binary with its narrower file-level exception.

The exact `d7b7b78` race executable passed both GET-only planner
fixtures on the VPS in invocation `fc16326203c64db4acaa846e41048bb8`.
The actual read-only bind mount passed in 0.20 seconds. The isolated
service exited zero in 1.586 seconds at a quarter vCPU and 256 MiB
with zero swap, and peak memory was 26140672 bytes without memory
events. No test bind mount or cgroup remained. The unit hid the live
namespace, production credentials and FUSE device and had only
loopback networking.

The beta invocation completed at 19:30:52 UTC. Its independent terminal
audit matched all 610 source IDs, keys, sizes and SHA-256 values, the
protected final's full SHA-256, and the 1252 original non-ledger files.
The cumulative ledger reached 17505124292 of 32000000000 bytes in 7708
operations. Peak memory was 17100800 bytes with zero memory events. The
runtime and cgroup ended, no mount was created, and no provider data
changed. The production read-only service retained its PID and restart
count. Both jobs now have independent provider reviews. The gate on the
separate 3 GiB quota observation still applies before cleanup.

A local readiness draft matched the two terminal plans to 1236 distinct
owned keys and provider IDs, 2592079872 source bytes, and the original
two final bindings. Its SHA-256 is
`e2d0f53f06d1afcdb4a3c60ef1437b7543b1f0c36d68c1ff0e00cef15e4724f0`.
An earlier job's cleanup changes the shared queue and manifest
fingerprints. Re-plan the next job against that current queue and
match its fresh sources to this draft before any subsequent effect.

An isolated native preflight for the first job matched all 1252 original
non-ledger hashes and the exact `alpha` plan for 626 sources. It accepted
the manual CLI options up to the credential gate, without making provider
requests. The first sandbox hid the credential directory with inaccessible
permissions, and the fixture's existence check returned `EACCES`. The
separate retry used an empty read-only tmpfs for that directory and passed
as invocation `e5d27bebc3d44af493850ddbd12cbb68`. It produced evidence
SHA-256 `5a36c8bb28718f13b0114fbb0af32a3e05351d4c170c11809417c5932c63486e`.
The 626-source stage awaits the independent 3 GiB quota observation.

Manual execution of plans over 100 sources now logs aggregate planning,
verification and execution phases, and bounded confirmation counts after
the corresponding durable receipts. The 172-source eight-pass fixture
reproduced the missing messages in the previous CLI. With the change,
it matched the first confirmation in each pass, multiples of 32 and the
last confirmation. The HTTP 502 preflight emitted only verification and
preserved the durable 96-source checkpoint. A repeat on the completed
transaction emitted no new progress and made no deletes. The six-scenario
offline race run passed in 21.436 seconds, with vet and CLI build, under
one vCPU and 1 GiB with peak 756080640 bytes and zero memory events.

The same progress code passed native race invocation
`77b46ef240f24403bfe911d88bf45c29` with a quarter vCPU, 256 MiB and no
swap. The 172-source fixture finished in 29.18 seconds, followed by the
exact budget and unknown-outcome recovery cases. Peak memory was
40390656 bytes with zero memory events. The cgroup was absent at
completion. The native run hid the original provider directories and
credentials and used only loopback networking.

The prepared alpha execution checks the exact permanent-purge quota
audit for the separate 3 GiB scope before creating a service. Its native
negative control refused the absent audit with no launch marker or actor.
An offline terminal fixture with all 626 receipts accepted the expected
state and rejected both an edited source receipt and an edited beta file.

A separate dispatcher `cbaf8a697221488e925020cba518ca04` is waiting for
the exact 3 GiB quota-audit invocation. It admits the single alpha
soft-delete run for the 626 reviewed sources only after the terminal
quota proof passes. The root-local observer
`cace018899a2471eb6de2587a4cdcd33` verifies the same alpha owner exits,
matches all 626 Trash receipts and compares every unaffected path
against the original inventory. Its checked exceptions are the alpha
manifest, the GC protocol field, the cumulative ledger and the new
transaction and receipts.

After that observer succeeds, dispatcher
`d5acd29e329c47f2b127a28693e017a0` admits a fresh beta GET-only plan
with the checked `d7b7b78` binary. The planner will see the current
queue and SDK journal through read-only mounts. Its final and 610
source IDs, bytes and SHA-256 values must match the independent beta
review. An offline control accepts the change to the shared queue and
the alpha manifest and rejects altered beta IDs, SHA-256, manifest or
namespace. Each dependent service exits before dispatch if its exact
predecessor fails. The beta follow-up is a review with no mutation
authority.

| Private result | SHA-256 |
| --- | --- |
| Fresh beta GC review | `4770b1b0501c49826ed09b9d3dce946bc9f107d991009828ac2ce281af141554` |
| Independent beta terminal audit | `92eeac1943830a6e39804bf9fe82eed6b830e785a94f5d7367d90967f227587b` |
| Beta terminal ledger | `3ea3a0ff9d287c7f65f4795dee3100224bd12a450aeaee14cc19964df7b533e8` |

#### Offline TLS cleanup at the same two-job scale

An opt-in Linux SDK race test exercised the two-job distribution with
626 and 610 synthetic 4 KiB sources, two ordinary finals and one
combined permanent-purge transaction. The emulator applied operation 627
and returned HTTP 503. The transaction held its fence with that operation
pending. Reopening without a writer recovered the exact intent by GET
without an extra POST. Writer resume confirmed the remaining sources.
Both cold final reads matched, the unrelated Trash entry was preserved,
and the emulator returned exactly 5062656 bytes of quota.

The test passed in 1138.09s. Including the adjacent 172-source recovery
and two-final SDK tests, the race run passed in 1216.981s. Vet passed
under one vCPU and 2 GiB with peak 848953344 bytes and zero memory
events. The fixture ledger finished at 86064252 bytes and 11303
attempted operations. No actual provider calls were made. Run this
profile with `SBERDISK_TWO_JOB_CLEANUP_SCALE=1` and
`-run '^TestCompletionTwoJob1236SourceSDKRecovery$'` in the ChunkFUSE
module. The real two-job cleanup still requires its own live acceptance.


#### 2026-12-05 — alpha soft-delete terminal and dependent beta review

The independent 3 GiB purge audit `67016c8cdbd545448790be192c0a5484`
confirmed 925 permanent deletions (632 earlier + 293 new) and returned
3879731200 bytes of quota. Its SHA-256 is
`d89bf38927474dea42d20091f67758b48ee1fa901d9e6d5fc9e69469fe89aaba`.
The post-purge cold read is active, not yet accepted.

Alpha execution `91efad0c1a5c491c8193a93bb32f01f3` terminated at
07:30 UTC with 626 confirmed soft-deletes, 1312817152 source bytes,
zero uploads/purges, mount absent, peak 34463744 bytes and zero OOM events.
Its terminal ledger is 21137391607/32000000000 bytes, 10349 operations.
The independent observer confirmed 610 beta sources preserved and the
protected alpha final ID, size and digest. Controller and observer reports
were copied byte-for-byte to private local evidence and the binding verified.

| Report | SHA-256 |
| --- | --- |
| Controller terminal | `454d3d144e4f6703544df2397c5f7367bfe7e318633b8827ca08148e18d5b223` |
| Independent alpha audit | `bef26027432b270f2e065b85a2a7e6ff589bbdb5292ed9bb5649006741d291d0` |

The existing dispatcher admitted the dependent GET-only beta review once,
invocation `7da39325e3584283a1cc43bcde2bd143`. At 07:32 UTC it was active
with zero restarts. No new mutation was initiated by the reviewer. Beta
cleanup and permanent purge of the two-job sources remain open.


#### 2026-12-05 — fresh beta plan and exact soft-delete admission

The dependent GET-only actor `7da39325e3584283a1cc43bcde2bd143`
passed at 07:51 UTC. Its 610 sources, 1279262720 source bytes, final
301989859 bytes, beta manifest and all source identities matched the
original independent beta review. The non-ledger inventory was unchanged;
ledger 22720741338/32000000000 bytes, 11002 operations; memory peak
27574272 bytes, zero memory events, no mount and no provider mutations.
The new plan SHA-256 is `e2965326ccdd7fa20480d9f284de01adf9f36ed0949d2f822c90e65b7deb83f3`.
The terminal report SHA-256 is `90aac0989fa5975d1b3471fcfe7a7dd639e3aaea7a2252a81e6ed6babf438525`.
Both were copied to private local evidence and matched by hash.

The new exact beta controller checks the alpha terminal report, original
beta plan, fresh beta plan and current ledger/inventory under locks. It
rejects overlapping source IDs/keys and requires a distinct protected
final. Its minimum cumulative payload floor is 26185236355 bytes.
The network-isolated, token-absent preflight invocation
`0b167d543b7440fabcbb7a07b4d6803a` passed without changing original state.
Preflight report SHA-256: `397ea3f954130264193bd5283edfce5e5fed7a4eadd15081e07464b4468a1acc`.
The one-use service `sberdav-two-stock-beta-exact-gc-4b49bf12157e48f9`
started at 09:59 UTC, invocation `a1ea868752c14b38b461865f387e4cd0`.
It uses the original reviewed owner and exactly 610 soft-deletes, no
new uploads or purge. The independent root-local audit invocation
`505b35d4ce224f8cb6b9f7829aea4b1a` has no network or credentials and is
bound to the exact beta service. Both were active at 10:06 UTC with no
restarts; no terminal acceptance or subsequent purge is claimed yet.


#### Independent combined first-purge review (offline)

`scripts/audit_combined_purge_review.py` accepts exactly two sealed manual
completed GC receipts, their individual plan digests and a separately
pinned fresh combined purge plan. It reconstructs the Go receipt-array
SHA-256 in sorted receipt filename order, requires no prior purge history,
compares the exact source union and both protected finals, requires a
single common final-only snapshot and validates quota arithmetic. The
verifier sends no provider requests and returns no mutation authority.
It is deliberately limited to the first combined purge of two jobs.

Nine regression tests on 626 + 610 synthetic sources passed. The original
Alpha terminal receipt copied from the VPS matched its prior SHA-256
`b1d98d82786bffe1dbccb1f75429f9fab518ad941d52f4d40d9d099606c8ae4c`
and canonical Go JSON. Compatibility with the two actual reviewed plans
was checked with an explicitly synthetic Beta completed receipt and
synthetic combined plan in a temporary directory: 1236 sources,
2592079872 source bytes, 637534196 final bytes. This is not a terminal Beta
receipt, current Trash observation or authorization for permanent deletion.
The real combined plan must still be obtained and independently audited
after Beta terminates successfully.


#### 2026-12-05 terminal Beta and fresh combined plan admission

At 10:59 UTC Beta completed exactly 610 soft-deletes and the independent
audit returned PASS, bringing both jobs to 1236 confirmed objects
(2592079872 source bytes). Both final identities were preserved, no
uploads/purge, no mount and no OOM. Terminal ledger 26185236355/32000000000
bytes, 13564 operations. Controller report SHA-256
`ab17463d51692d7836bca15e7ffb1bcf13e8399b835406b3d20769edeec98eb4`;
independent report SHA-256
`1fb19b0f80f83d5d14786f7ac586db00bfe6c6379d7e5451f427fb5a2ffaf58c`;
Beta GC receipt SHA-256
`7104bbee0983159759a25b46433a139815330709f3d9f6b794f11326c62ddc7c`.
All three were copied to private local evidence and matched by hash;
the actual Beta receipt also passed canonical Go JSON comparison.

A fresh combined GET-only review with the verified `7bf1b8f` owner
passed network-isolated preflight invocation
`938bac325e8a4df4ad5597586bf48c9c`; offline report SHA-256
`27689f4f8a8d4da38934c8842d82d071b0b7410b6a2fed59cecee43628cc9080`.
At 11:19 UTC the separate native service
`sberdav-two-stock-combined-review-4b49bf12157e48f9` began invocation
`4e206e2413e147be82fcb21a3c23b58d`. It validates both terminal receipts
and the current ledger/inventory, creates a new GET-only plan, and
runs the offline combined reviewer before reporting success. No
permanent delete approval was passed; terminal plan remains open.

The combined review finished at 11:26 UTC (PASS), both protected finals
and exact 1236-source union. Review terminal SHA-256
`0e09110b0f6eba0c37e1f1f21d00565cce047b44804d469bc608bd6606441486`;
plan SHA-256 `3ec3dda5e5ed0f5a2f49542a2594a0c9c3d0ab2bd94196240f041f89b5c943c6`.
The copied real plan and both original GC receipts passed the independent
workstation audit. Ledger 26822770551/32000000000 bytes, 13670 operations;
no provider mutations, zero OOM and no mount. Observed available account
quota 1039637370559 bytes; the actual execution will re-observe quota.

The distinct exact manual purge service passed no-network/no-token
preflight invocation `3cdce43e855440858338d0a7c35a4d57`, ready report SHA
`cfe059a8c146ff5ad1f036f35063558d3609fbcf3552174b999ad608d0bb356d`.
At 11:31 UTC the one-use service
`sberdav-two-stock-combined-purge-4b49bf12157e48f9` invocation
`919acb9aca514afba6e23ae847c040af` began. It admits exactly the reviewed
1236 historical sources and no other IDs; no new uploads or soft-delete.
The original evidence is retained; no automatic replay of uncertain POST.
The independent network-free audit invocation
`a8bf3168e39c4f498e5cb3b935294945` is active. It requires the complete
transaction, 2472 exact SDK receipts, unchanged protected manifests and
unrelated evidence, and exact quota return 2592079872 bytes. At 11:32 UTC
both were active; no terminal acceptance is claimed. Production RO
PID 2123201 and zero restarts remained unchanged.

### GET-only inspection of the unresolved combined purge intent

On 2026-12-05, the combined purge unit was terminal (`failed`, MainPID 0)
and the production read-only mount remained active as PID 2123201 with zero
restarts. The original purge transaction was still byte-identical to its
reviewed SHA-256 `6fa76ebd209f9f1bc32a0faf204a91683352141b72588db9d4f0aa69b412612b`.
Its cumulative ledger retained the 32 GB ceiling and 27,460,304,747 reserved
bytes.

A newly built Linux CLI (`45da5db5b68e9a1dc3f7b7e21003f73598131f18f3ec035aec45c1729fd651aa`)
ran as `sberdav` in a bounded systemd unit. `trash purge-recover` made one
GET-only attempt for provider ID `1524174472`, 2,097,152 bytes. It returned
`outcome_not_proved`; no purge request was sent. The ledger advanced one
zero-byte operation, from 14,990 to 14,991, with reserved bytes unchanged.

The separate `trash purge-inspect` GET-only CLI then reported:
`expected_absent=false`, `in_trash=true`, `active=false`, `path_reused=false`,
`attempted=false`, `completed=false`, `pending=false`. This confirms the
exact ID is still in Trash, while its SDK journal has no purge-attempt marker.
The ChunkFUSE queue still owns the unresolved intent. The source protocol
durably writes an attempt receipt before its purge POST. A new local recovery
path records this exact state as `retained` only after a fresh owner-scoped
GET proves the original ID is still in Trash and there is no SDK attempt or
pending receipt. It never interprets that observation as permission to resend
the POST. Resume must continue other reviewed IDs while permanently skipping
this retained ID in the same transaction; future observations still require
it to remain exactly in Trash. This path is covered by local race and actual
SIGKILL fixture tests and has now passed a bounded GET-only VPS successor.
At the checkpoint before recovery, the ledger was
27,460,304,747/32,000,000,000 bytes and 14,992 operations. A v8 Linux
successor (`owner` SHA-256
`ae7f75edef06ebb07d95e2a0e43f014fc1e817d3ca5dc3ec4d12f66c965c6a5e`)
ran `recover-completion-purge` as `sberdav` in a bounded systemd unit. Two
wrapper-only launches before v8 failed before starting the owner (one cgroup
path bug and one Python text-buffering error); both left the transaction,
ledger, and SDK journal unchanged. They made no API calls.

The v8 GET-only recovery passed. It freshly confirmed provider ID
`1524174472` (2,097,152 bytes) is still in Trash, with no attempt or pending
receipt, and committed the owner transaction as `recovered`: 585 confirmed,
one retained, 650 untouched. It sent zero provider mutations and changed
zero SDK journal files. The reviewed ledger envelope was respected: +637,534,196
bytes and +108 operations, resulting in 28,097,838,943/32,000,000,000 bytes
and 15,100 operations. The exact unresolved ID is permanently skipped by
this transaction; the unknown purge POST was never replayed.

The v8 unit peaked at 47,144,960 bytes; all memory events were zero. The test
mount is absent, the unit is terminal, and production `fuse.rclone` remains
read-only at PID 2123201 with zero restarts. The separate ledger guard stopped
normally below its +1 GiB/+5000-operation envelope. The after-transaction SHA-256
is `bb366e3ccbf9ead6567f8a44ac65c03a37cc6e9dd9af86fb1c52fb345e5dac36`; the
terminal report SHA-256 is `545bed82d3017a8879ba264edd3abe716e49cba56a927a7e45ae9065a6c6fe64`.
The 650 IDs untouched immediately after the v8 recovery were later handled
by bounded resume passes. Final v23 plus its independent offline audit accounts
for 1,235 confirmed sources and the single retained source; no unattempted IDs
remain. See [the v23 terminal record](VPS_PURGE_RECOVERY_V21.md). Cold final
readback and overall production acceptance remain open.

CLI unit tests and `go vet ./cmd/sberdisk` passed on Windows; Docker
`go test -race ./cmd/sberdisk` passed with networking disabled. The Linux VPS
binary hash above matched the workstation build. `purge-inspect` is strictly
GET-only and prints only identity-bound status booleans and ledger counters.
The original purge owner hash matches the sealed `7bf1b8f` Linux candidate,
whose source also writes the attempt receipt before POST. The targeted Docker
race for the former blocked-intent regression is covered by the updated
retained-intent test. The new
`TestCompletionPurgeUnsentIntentInTrashIsRetainedAndResumeSkipsIt` case adds
the exact still-in-Trash branch: GET-only recovery writes `retained`, then a
fresh resumed worker purges only the other fixture IDs; post count and final
state prove the retained object was never retried. The purge race subset
passed in 217.983s; the full current ChunkFUSE race suite passed in 793.382s,
and `go vet ./...` plus the current CLI build passed in network-disabled
Docker. Earlier validation first timed out at the default 600s, then exposed
one stale progress-log assertion; the assertion was corrected before the
current full pass. The bounded VPS successor has applied this recovery as recorded above; its follow-on purge remains open.

## 2026-12-13 — reconcile the 608 MiB account-quota assertion

The original two-stock actor ran from 2026-12-08 22:11:38 through 2026-12-09
00:57:24 and ended with a raw quota-assertion failure. Its two finals and all
1,249 planned source objects passed independent cold full-SHA/EROFS checks.
A strict GET-only listing of the exact actor scope later found 1,251 files and
four folders totaling 3,256,877,044 bytes. Provider paths, IDs and sizes
matched both plans exactly; all 1,251 ownership receipts matched IDs, sizes
and SHA-256, with zero missing/extra objects and no pending receipt. The
cumulative transfer ledger preserved its 14,269,218,768 reserved payload
bytes and advanced only from 6,380 to 6,448 operations (17 metadata pages,
four possible GET attempts reserved per page). Full inventory and
reconciliation are in ignored `dist/vps-cleanup-20261213/`.

The account-wide quota window also contained a separate owned replacement
crash test. Its fresh scope retained a 65,712-byte candidate (ID 1536923188)
and a 16,401-byte backup (ID 1536923084), exactly 82,113 bytes total. Both
were created after the endurance before-snapshot; their exact purge attempts
and provider-absence confirmations were recorded at 03:52 UTC, after the
endurance after-snapshot at 00:57 UTC. Subtracting these independently owned
bytes from the account delta reconciles exactly to the endurance plans:
3,256,959,157 − 82,113 = 3,256,877,044 bytes. The raw original test remains
recorded as failed because it did not exclude concurrent account activity;
do not replay it. There was no quota sample after the replacement purge, so
the release of those 82,113 bytes remains unverified. A later exact-ID purge
of the separate owned 4-KiB canary returned exactly 4,096 quota bytes,
strongly reconciling the two-job purge shortfall. The 4-GiB 8,537,580-byte
discrepancy remains unexplained.
