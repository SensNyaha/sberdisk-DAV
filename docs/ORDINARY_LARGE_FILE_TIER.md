# Ordinary large-file tiers

## 2026-12-08 — fresh 4 GiB publication passed; cold full FUSE read timed out

A fresh `TestLargeOrdinaryStock4GiBFourMiBRealProvider` actor ran from source
commit `a59a5a7`, which contains the immutable-metadata timeout retry. The
exact run plan is retained privately under ignored `dist/` with SHA-256
`aab93b015a43420c05439e153bf830e92ea566485826de682fecc86bf769d162`. Test
binary SHA-256 is `d26de1416767ef30edc611e81fbc03bb43ede00835d8f154e49d45c20cdb2a16`;
the matching current ChunkFUSE CLI SHA-256 is
`0a77f79689c7415e093126edc9bd49a3cec66f79d6367f5e2c74d26edabe2928`.
The new disposable root passed the real-TLS GET-only absence/quota preflight;
available quota was 1,031,589,902,969 bytes against a 17,179,869,036-byte
minimum. The actor was bounded to 4,294,967,259 final bytes, 4 MiB blocks,
768 MiB stage, 96 GB cumulative transfer ledger, four concurrent network
requests, 8 MiB/s application rate, one CPU, 2 GiB RAM and a 9-hour systemd
wall limit. It performs no GC, deletion or purge. The recorded unit is
`sberdav-v1-4g-live-a59a5a7-427b23417cd641d0.service`; initial status was
`active/running`, PID 905015, zero restarts. Automatic final publication and
the independent GET-only final/source review completed. The fresh cold
read-only FUSE mount passed the three range checks, then the test process
blocked in the full-file SHA read until Go's 8-hour test timeout at
2026-12-08 06:30:51 UTC. The final full FUSE SHA and subsequent `EROFS`
assertion are therefore unproven; this actor is not acceptance. At exit the
durable ledger was 45,935,067,025/96,000,000,000 reserved bytes and 9,481
operations; the owner's transfer budget recorded 34,598,813,622 attempted
payload bytes in 6,718 attempts. Systemd recorded 54m50s CPU, a
1,044,930,560-byte memory peak, and zero swap. No `result.json` or quota-after
record was produced. The exact stale test mount was subsequently unmounted;
no test process or test mount remains. Production read-only rclone PID 2123201
and `/mnt/sberdisk` remained mounted. No GC, deletion or purge was run, and the
actor was not replayed. The failed scope and all evidence remain retained.

The harness now streams the cold full SHA through a bounded `cat` consumer,
logs byte progress every 30 seconds, and applies a 90-minute deadline. On
deadline it kills the consumer and unmounts the exact cold test mount before
returning a failure. The full byte-count and SHA checks remain mandatory; this
changes timeout observability and cleanup only. Linux runtime verification of
this harness fix remains open.

## 2026-12-07 — live 4 GiB attempt stopped on metadata timeout

The fresh real-provider `TestLargeOrdinaryStock4GiBFourMiBRealProvider` actor
stopped after 14,349.60s at 89.5% of the stock download. A FUSE write failed
while assembling a pressured block: `cause=timeout read_phase=metadata`.
Earlier slow uploads/verifications had returned successfully. The failure is
retained; the actor was not restarted. Its registered job has no final and no
entries. The volume has 769 current and 489 retired source blocks plus 6,119
staged records. All 1,258 source uploads have durable owned receipts, with no
SDK pending-upload markers and no volume pending intent. The cumulative ledger
is 12,629,049,344 of 96,000,000,000 bytes in 3,011 operations; none is refunded
or reset. The service exited 1 after closing the test mount. Peak memory was
951.6 MiB, swap was zero, and production rclone PID 2123201 remained mounted
read-only and unchanged. No final was published and no cleanup was run. A later
read-only systemd audit identified its unit as
`sberdav-v1-4g-6a9cc38de1e1475d.service`: it exited at 2026-12-07 22:11:39 UTC
with status 1, zero restarts, and a 961 MiB systemd memory peak. This terminal
record confirms the same failed actor; it does not authorize replay or cleanup.

In response, immutable metadata lookups now allow one extra GET only after
two consecutive pre-response timeouts; the ordinary one-retry limit and
existing EOF/reset behavior are unchanged. The full `pkg/sberdisk` and
`pkg/chunkfs` unit suites passed on the Linux VPS with the updated SDK. A fresh
4 GiB live attempt and exact cleanup of this failed scope remain open.

## 2026-12-06 — opt-in 4 GiB stock/FUSE acceptance on the VPS

The 4 GiB tier is explicit; the default CLI file limit and transfer budget
remain 100 MB and 500 MB. The native Linux test binary
`23a42c7e5df006f2389b8f3c3c4405e70a1ac59ecfd9f28c590b85c06b0bf988` ran
`TestLargeOrdinaryStock4GiBFourMiBKernelOffline` on the production VPS with
stock Transmission, the current CLI and kernel FUSE. The 4,294,967,259-byte
seed completed automatic publication; the independent full-final SHA check,
cold full read, three cold ranges and `EROFS` assertion all passed. The
systemd unit exited 0 after 2h56m33s, consuming 42m26.583s CPU. Peak memory
was 1.7 GiB, swap peak was zero, and no test FUSE mount remained. The owner
ran offline with private networking and no SberDisk token access; this does
not establish live-provider acceptance. The successful harness removed its
private test artifacts. Its stdout pipe was lost when the SSH connection
reset, so the exact fixture SHA and test-reported sampled-memory value were
not retained; systemd's successful exit is the available completion proof.

A separate native Linux `pkg/chunkfs` run passed in 2m18.282s on one CPU,
with a 237.8 MiB peak and zero swap. The focused 4 GiB boundary/ledger tests
also passed. `go vet ./pkg/chunkfs ./pkg/sberdisk` passed locally. The
Windows-hosted Go unit run is not valid Linux evidence: several tests depend
on Linux file-lock and directory-fsync behavior and fail under Windows.
Live 4 GiB SberDisk acceptance and owned-source cleanup remain open.

## 2026-12-02 — full cold 3 GiB kernel read

The `a81f52e` offline ext4 run passed in 5129.71s with stock
Transmission and the production CLI through kernel FUSE. It
published and independently verified a 3221225435-byte final
and all 934 current and retired source objects. A fresh cold
read-only mount verified the full final SHA-256
`68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`,
three short ranges and `EROFS`. The owner reported 6140 staged
records at the hook and a peak sampled state of 816873472 bytes.

The one-CPU container exited 0 with its mounts removed. Its
2 GiB, zero-swap cgroup recorded 220782 memory-limit events
and zero OOM events. Measured memory peak was 2147741696 bytes.
The earlier exited-137 local attempt remains retained. This
successful run used offline storage and no provider calls.

The independent audit counted 23286775736 application payload
bytes from the owner. Its minimum review projection adds the
complete independent final, all 934 source blocks, the complete
cold read and the three cold ranges. The combined projection is
33646804846 bytes before retries, leaving 30353195154 of the
experimental 64 GB cap for additional I/O. Live SberDisk
acceptance at 3 GiB remains open.

| Private result | SHA-256 |
| --- | --- |
| Action | `e25a3c3e5c4b4454a80c5b3063764ce44387baab75f976a272c6434a901046f8` |
| Log | `517718d2b2cf9bef68114a7d42c91a236f4946b4935785ba1eb83d56f3683bbf` |
| Container terminal record | `9143cac870d75bd4d95656d90c0b5bb3913ef801852ab328dc2243f1bb685fe9` |
| Independent audit | `f720528bb2dc0e59304ea22c314a89c038268be91641afa623ddeb0275f58311` |

## 2026-11-27 — real 256 MiB publication on the native VPS

Stock Transmission completed a fresh 268435419-byte publication on
Ubuntu 24.04 in 2213.50s. The VPS SDK review checked the complete final
SHA-256, all 253 source objects, three cold FUSE ranges and `EROFS`.
At one vCPU and a 2 GiB service cap, peak memory was 194596864 bytes
with zero OOM events. Peak sampled state was 34156544 bytes, and
the ledger ended at 3456204689 of 6000000000 bytes in 1846 operations.
All source objects were retained. A separate native rclone read
verified the same provider ID and full SHA-256 with the ledger
unchanged.
[Native VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-27-live-256-mib-result).

## 2026-11-27 — real 112 MiB publication on the native VPS

Stock Transmission on the Ubuntu 24.04 VPS published the 117440549-byte
file from an empty scope in 402.05s. The independent SDK plan verified
the entire final and all 53 records of owned source objects. Cold FUSE
checked three ranges and `EROFS`. The installed rclone plugin separately
matched the final ID and SHA-256. The owner used 1019314287 reserved
bytes in 434 operations, the service peaked at 173314048 bytes with
zero OOM events, and the namespace retained all source objects.
[Native VPS evidence](VPS_KERNEL_PREFLIGHT.md#2026-11-27-live-112-mib-result).

## 2026-11-27 — delayed DNS retry for a confirmed immutable block

After a successful immutable PUT, two independently classified transient
DNS failures during readback now allow one more GET of the exact key after
a two-second pause. Each admitted GET reserves the full block again.
The existing deadline bounds the whole operation. Ordinary reads,
publication reads, startup recovery, permanent DNS failures, other
readback failures and unknown PUT outcomes keep their existing retry
rules. Failed readback preserves the pending intent and staged bytes.

The TLS fixture reproduced the failure in the original code. The updated
test passed on the VPS under a one-vCPU, 2 GiB transient systemd unit in
9.84s. It verified one session and one upload, success after two temporary
DNS failures, the three-GET ceiling, refusal when either retry exceeded
the ledger, and preservation of the pending intent on failure. The unit
had only loopback and no working account configuration. Peak memory was
38256640 bytes with no memory-limit or OOM events. The VPS read-only
service remained active with no restarts.

Linux ChunkFS and SDK race passed in 55.761s and 33.411s. Vet and the
mounted CLI build passed. Three kernel integration tests passed in
198.154s, covering read-only startup reconciliation, automatic single-
and multifile Transmission publication, and an independent full SHA,
52 source proofs and cold FUSE reads for a 117440549-byte final.
The native VPS race log SHA-256 is
`510e2e2259b07d55b4316838918a4681b9431991d403a82ec60b259f925b20d8`.

## 2026-11-27 — stopped fresh stock runs, local audit

The separate from-empty 3 GiB run stopped at 24.6% in 1862.31s. The
initial owner diagnostic was a DNS failure during immutable block
verification. Subsequent FUSE writes returned I/O errors while the block
intent remained pending. The inner test exited 1. The outer runtime
exited 137 with `OOMKilled=false`; the saved controller records do not
prove mount-path absence before exit.

A network-disabled observer with the original ext4 volumes mounted
read-only matched all 72 source receipts and all 6144 staged records
(543145985 bytes) against the manifest. The staged payload matched the
deterministic seed apart from the original one-byte preallocation.
The staged bytes reconstructed the pending block exactly and matched its
SDK receipt by path digest, size and source SHA-256. The SDK has no
pending marker. The registered job holds no seal or final. The ledger
remains 616562688 of 64000000000 bytes in 147 operations.

A separate live GET-only VPS observer matched the pending block's
provider ID and size before and after `copyto`, then verified all
4194304 bytes against the original receipt SHA-256. The temporary copy
was removed. The original actor remains stopped and its journals were
opened read-only. The first observation attempt stopped before the
payload because the packaged rclone host does not include `lsjson`.
The second used two `lsf` metadata checks and one `copyto`, without
provider mutations. Both external payload reservations are retained,
for 624951296 cumulative reserved bytes including the original ledger.
The successful result SHA-256 is
`360bde2947638178c26a98aa955ecaf4cae559b424e89d57b65d01684c268d53`.

A later fresh 1 GiB run on the sealed publication-timeout build ended
with outer exit 255 at a last recorded 57.6%, without an inner terminal
report. The observer verified 147 current and four retired source
receipts plus all 2244 staged records (201261057 bytes). The pending
block has a predecessor and no matching SDK
receipt, with one SDK pending marker. The job remains registered without
a seal or final. The ledger remains 1291845632 of 24000000000 bytes in
308 operations. The recorded evidence leaves the upload outcome open.

## 2026-11-27 — 3 GiB ext4 comparison and full retained 1 GiB readback

The stock 3 GiB comparison on `84306fa` passed in 5377.95s on native
ext4 with 2 vCPU and 2 GiB. Transmission completed the callback and the
FUSE owner published 3221225435 bytes. The independent review matched
the full final SHA-256 and all 1194 source proofs. A cold read-only
kernel mount passed three ranges and `EROFS`. The cgroup recorded 214678
memory-limit events, with zero OOM. Peak sampled state was 591298560 bytes.

| Standard 3 GiB offline profile | Earlier `b3d8c0f` | Current `84306fa` |
| --- | ---: | ---: |
| Source objects | 3098 | 1194 |
| Owner application payload, bytes | 67847061432 | 27036483512 |
| Minimum independent readback, bytes | 16215277531 | 8229322715 |
| Projected payload before retries, bytes | 84062338963 | 35265806227 |

The current estimate leaves 28734193773 bytes under the 64 GB live
ledger. The separately sealed test used the same binaries, a new
SberDisk scope, 4 MiB blocks, a 768 MiB per-file staging ceiling,
50000 cumulative operations and verified TLS. The live run stopped as
recorded above. Its action SHA-256 is
`6bff32b0788cce0764b169ac6fc8dfcfba17994d7af0501f73610b93aaf9af4e`.

The separate retained 1 GiB GET-only observer passed in 3834.16s.
It matched the same provider ID, all 1073741787 final bytes, all 598
source IDs, sizes and SHA-256 values, and the 269 original source
receipts. Three cold read-only kernel ranges and `EROFS` passed. The
carried ledger ended at 23484006289 of 30000000000 bytes and 6295
operations. There were zero provider mutations. The mount was removed,
the runtime exited without OOM, and the temporary credential was discarded.

The separate from-empty 1 GiB trial reached the stock callback and
sealed the expected entry. It stopped in the publication pass after
9770.42s. The owner reported a signed download timeout. The blocked job
has one sealed entry and zero failed verification attempts. The manifest
retains 229 current blocks, 185 retired blocks and 1995 staged records,
with no final intent or pending block. The journal carries 414 owned
upload receipts and no pending marker. The ledger retains 5746196480
of 24000000000 bytes and 1372 operations. The stock and FUSE helpers
stopped, the mount was removed, and the temporary credential was
discarded. From-empty 1 GiB acceptance remains open.

An offline read-only ext4 observer verified all 414 receipt path digests,
provider IDs, sizes and source hashes against the manifest. It also
verified each of the 1995 staged records against its stored SHA-256 and
the original deterministic seed, covering 197328875 staged bytes. The
saved queue, journal, manifest and ledger matched byte for byte. The
local result SHA-256 is
`46b9038cedcd77d51b5373899d3f3be75d556ab39ab82f3dddaf9bc2229de30f`.
The separate nil-writer FUSE readback used the frozen source read-only
and carried the cumulative ledger into its own ext4 clone, with one
network slot and a 1920991232-byte proof allowance. Its outer runtime
exited 137 with `OOMKilled=false`; the inner result is unverified.
The action SHA-256 is
`c60cf12c45f82229263d973f06c74abd0e708172d30f4bedf7e9d337a4ac51e6`.

The offline comparison log, retained observer result and stopped 1 GiB
diagnostics SHA-256 values are
`fcc624b6ce3420d112195179484d7d0deea18850e56db3336653db9e356e1ece`,
`e388ca4fd4bfa6d1e9d76c57ca1e08ca45b57f82e68e327505bb45a0a62591c2`
and `759ff99a32b732eaacdf3c23d19d9fedcd8cb226e87a4268e884ee8656107485`.

Finalizers now emit a fixed phase label for a failure during the full
source digest or during upload-body preparation. Each volume emits its
phase before the batch aggregates errors, so parallel failures retain
their own phase. Injected failures in each phase preserved the cause and
produced zero upload attempts and zero final intents. An unknown upload
outcome stayed outside this diagnostic. ChunkFS race passed in 48.285s,
and focused ChunkFUSE race, including the 112 MiB stock kernel scenario,
passed in 149.846s. Vet and the owner build passed. The Linux log SHA-256
is `c72295f6eb675a651d8c91dae44abb9dd20ace24ed51cdaefd69620288567720`.

The mounted ordinary completion worker can now schedule a fresh pass
after a signed source GET timeout during digest or body preparation.
The batch must start without a final record, and every finalizer in its
first group must fail in that phase before an intent. The original seal
and ledger carry forward. Verification and publication share the existing
three-failure ceiling, with durable 2s and 4s backoffs. A queue commit
failure stops the worker. A partial publication, uncertain upload, or
transfer budget failure still blocks the job for review.

Focused Linux ext4 race tests passed in 22.935s, with vet and the owner
build. The tests proved restart through the backoff, one successful upload,
zero uploads after exhaustion, and two GET payload reservations plus the
target metadata operation per failed pass. An uncertain upload retained its
single intent, and a partially published multi-file batch retained the
verified sibling bytes. The focused log SHA-256 is
`2db347472c707036e47d28a9ba36c2f3004c98f4b26d1b5c8df9a888a335c58a`.

## 2026-11-26 — live FUSE staging at the 2 GiB disk reserve

The guarded SberDisk mount reopened the retained staging fixture on an
isolated disk-backed ext4 image of 2 GiB plus 96 MiB. The image used a
16 MiB ext4 journal. A disposable 26140672-byte allocation reduced
filesystem free space from 2172575744 to 2146435072 bytes.
The kernel returned `ENOSPC` with zero acknowledged bytes on the
next FUSE write. The manifest and cumulative ledger remained byte
identical, and the earlier 8192 staged bytes remained readable.

Releasing the allocation restored the original free-space count. The
same open descriptor wrote and read back the exact new 4096 bytes.
The writer recorded zero payload operations. A cold nil-writer mount
matched the original staging, the new record and a clean source range.
Write-open returned `EROFS`. The cold read performed one 64 KiB GET
over verified TLS. The ledger advanced from 327680 bytes and five
operations to 393216 bytes and six operations under the same 524288-byte
ceiling. The prior clone and the SDK journal and queue stayed unchanged.

Both FUSE processes exited normally and the ext4 mount and exact loop
device were released. Docker exited without OOM and discarded the
temporary credential. The test took 48.08s and sent zero provider POSTs.
The first setup stopped on stacked tmpfs/ext4 mount reporting. The next
image's default ext4 journal left less than 2 GiB free before the
pressure test, so its witness stopped before a write. Both attempts
are retained, and neither added any provider payload attempt.

The private action and result SHA-256 values are
`e939c4ab60859470cecbd264582d9f4d1a48bcae641cb5833b0065d2559e23b9`
and `6a5f4f4a697afcba841220d1772219b09f427ce016f8e9139c7a775e228d51ad`.

## 2026-11-26 — fixed-size reads of durable staging records

Staging reads allocate the declared record length plus one probe byte.
An exact record ends at the probe. Short, oversized or wrong-SHA records
still fail before their bytes can reach the caller. Both reopen and
range assembly use the same check.

On native ext4 with 4 MiB blocks and 128 KiB reads, three samples per
case measured about 433638 bytes and 28 allocations per read before the
change and 270903 bytes and 10 allocations after it. Both the fully
staged range over a remote block and the sparse staged range showed the
same reduction. ChunkFS race passed in 47.053s, and the focused Linux
stock Transmission, crash/restart and kernel FUSE suite passed in
37.899s. Exact, short and oversized staging checks passed in 1.074s
with race. Vet and CLI build passed. The private native log SHA-256 is
`6b98565d4d3ca7cee60247a5017163bdcb4d521b7ae8b300308418c9ad2f127a`.

The new CLI passed a 30.42s verified-TLS SberDisk read on a fresh ext4
clone of the retained staging fixture. The exact 8192 staged bytes
used zero payload GETs. The mixed 8200-byte range matched using one
64 KiB GET. `EROFS`, clean unmount and temporary credential disposal
passed without OOM. The 524288-byte ledger carried forward from
262144/4 to 327680/5. All non-ledger evidence matched byte-for-byte
and the cloud test sent zero POSTs. Its private action and result hashes
are `75f9727d88a094196e908071574ddf0aa3019019fcee4aad6df07e5a98b5f4d9`
and `400694dc85870c8600f17941d005a23cee3e414dafa830427ddfea0bd3494998`.

## 2026-11-26 — minimum transfer budget for an independent GC review

The metered `plan-completion-gc` command captures the completed job and
its complete source set, then checks the remaining ledger before
starting provider proof. The minimum is the total final and source
payload, plus three ledger operations per object for the payload and two
identity checks. Ranged reads and retries reserve their actual costs as
before. The checks apply to both standard and extended reports.

On native ext4 the old command reserved 35387 bytes in 16 operations
before reporting a one-byte shortage. It reserved all 39483 bytes before
reporting a one-operation shortage. The revised command refused both
cases with byte-identical ledgers and no partial report. The exact-fit
fixture proved all five sources and the final. The focused Linux race
suite passed 29 tests in 61.467s, including GC execution, stock
Transmission and kernel FUSE. Vet and CLI build passed. The private
baseline and passing log hashes are
`107a2e008e02bc3f50a53c7fd38614b67c9828f92aaa1240fe5bc96aac279a66`
and `c2022bf4db0ceaf7b11909deb6ba0b22837992d48ab0a4987b890236804fc583`.

The new CLI admitted two observation-only reports on an ext4 clone of
the previously purged, verified SberDisk namespace. Verified TLS reads
matched all 184021 bytes of the three original finals, including their
exact IDs and SHA-256. Source references were zero. The carried 20 MB
ledger moved from 4779344 bytes and 224 operations to 4963365 bytes and
233 operations. The non-budget inventory and the original clone stayed
byte-identical. The 56.30s run sent no POST, exited without OOM and
discarded its temporary credential. The real run covers budget admission.
The exact shortage cases were tested offline. Private action and result
SHA-256 values are
`7e6edc2b70adb5916a5efea38803c77a4d0cb4f1121d715d937addf3420db99b`
and `c4d52b3c09d1cca1539a7f5d99597e14d2eb4c60b95064873858d10f93519bb1`.

## 2026-11-26 — 3 GiB standard ext4 pass and retained 1 GiB publication

The stock 3 GiB offline scenario passed on native ext4 in 11832.53s.
The standard CLI from `b3d8c0f` published 3221225435 bytes. Its
independent review verified the full final SHA-256 and all 3098 current
and retired source hashes, totaling 12993953792 source bytes. The cold
kernel check matched three 32 KiB ranges and returned `EROFS`. The test
and container exited zero on the 2 vCPU and 2 GiB profile. Namespace
allocation peaked at 207826944 sampled bytes. Cgroup memory peaked at
2147737600 bytes with 319791 limit events and zero OOM events. The
container used an isolated local backend with networking disabled.

The publication owner admitted 67847061432 application-payload bytes
before the independent audit, which exceeds the current 64 GB live
ceiling. The offline evidence auditor adds the final, all source bytes
and three cold reads, giving a no-retry projection of 84062338963 bytes.
Its projection excludes provider-dependent retries and stays separate
from live acceptance. Run it with the recorded native directory:

```sh
python scripts/audit_completed_large_tiers.py --standard-three-gib dist/ordinary3gib-standard-native-c167a7c04e1d
```

A fresh ext4 comparison on `84306fa` runs the same workload
with the larger staging record allowance to measure payload, source
count and resources. The fresh comparison is still in progress. Full
real-provider 3 GiB acceptance remains open.

The retained live 1 GiB scenario completed its stock full recheck,
download and automatic publication. Its native test passed in 18478.69s
with a durable exit code zero, after the owner unmounted and exited.
Stock used 588775387 bytes from the bounded local webseed. The completed
job and version 4 manifest agreed on the full 1073741787-byte final SHA
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
The offline ext4 observer matched all 269 original receipt files and
the original Transmission resume. The final inventory contained 229
current sources, 369 retired sources, one final receipt and zero pending
SDK operations. The ledger retained 19889389494 reserved bytes in 4363
operations under the 24 GB ceiling.

The outer controller result file is absent. Docker recorded the
container's later exit code 255 with `OOMKilled=false`, about 2h45m
after the logged owner exit. The native test proof and outer controller
outcome are both retained. Full from-empty live 1 GiB acceptance remains
open.

A separate GET-only observer started on a native ext4 clone. It checks
the final receipt's provider ID, the full final SHA-256 and the ID, size
and SHA-256 of all 598 exact source receipts, followed by three cold
kernel ranges and `EROFS`. A network-disabled clone step increased the
budget to 30 GB while preserving all 19889389494 reserved bytes and
4363 operations. The minimum review costs 3582033883 bytes, with
9311453036 bytes bounded across the modeled read retries. The stopped
source volume stays at 24 GB. The review has no cloud mutation authority.

The private offline 3 GiB native audit SHA-256 is
`aa0850ede45b8a627ff48286dbc355652628c87b12f18c479692d6490f6458f7`.
The live 1 GiB native audit and its independent observer action hashes are
`4db7699dd6ae35d1f6f2b0d23e53072b6bc7f71473f44e792eacc4c82d53cdc6`
and `bb89800741f7e0c2a708688eafffe18eaf8b40a99926eb45160e638dcbd08f52`.
The fresh 3 GiB comparison action SHA-256 is
`8a1844c989712427b796996af791ef93af6a0486d982a75b2868afb59d0fd6cb`.

A separate from-empty 1 GiB verified-TLS stock run is active with the
`84306fa` CLI and 192 MiB staging, under 2 vCPU, 2 GiB RAM and the
24 GB ledger. The production FUSE mount is confirmed on ext4. Its
controller records the test exit, mount state and resource evidence on
the same native volume. Only uploads in the fresh owned scope are
enabled. The private action SHA-256 is
`3841b29d0cbfb0c19ed8111d4ea419a68046f36ebbf8ffc428e2f95cda09e35e`.

## 2026-11-26 — staging record limit follows the byte budget

The standard 3 GiB ext4 scenario reached 2048 staged records
with 181532881 staged bytes under a 768 MiB byte cap. The retained live
1 GiB scenario also reached 2048 records before its 192 MiB cap. Both
actors used earlier sealed builds. The concurrent reads and writes of
the live Transmission client produced additional durable upload receipts
during recheck, so its transfer ledger includes write traffic.

The per-file record limit is now the configured stage bytes divided by
64 KiB, with a floor of 2048 and a ceiling of 6144. An explicit logical
file limit above 1 GiB still uses 6144 records. This gives the live
192 MiB staging profile 3072 records and the offline 768 MiB profile
6144. Per-file and shared byte limits still apply, as does the physical
disk reserve on live mounts.

The regression on ext4 forced an early block upload on the old build for
both configurations. The revised build staged the 2049th record locally,
reopened the durable records, and matched the staged tail. The separate
3 GiB sparse-size test preserved its exact logical ceiling. ChunkFS race
passed in 72.589s. The focused Linux stock and kernel FUSE race suite
passed in 45.467s, including SIGKILL recovery, single/multifile completion
and the owner cleanup lifecycle. Vet and CLI build passed. The private
baseline and passing log SHA-256 values are
`a648a39df0315ce5dcdbd9a040fdf8f18c15e837cedcdf42bf0502dcfc71e717`
and `f34547fc6944c654ff07a39eb27e715c5182e773c8c5be0b203c49583f4d9b7a`.

The new CLI then acknowledged 2049 writes on kernel FUSE and native
ext4 in an independent verified-TLS SberDisk scope. The overlapping
writes stayed in one logical block. The manifest contained 2049 durable
records and zero remote references, and the exact staged bytes read
back with zero metered operations. An explicit `fsync` uploaded one
64 KiB block and verified it with a GET. The provider ID, full block
SHA-256 and original SDK receipt matched. A cold nil-writer mount read
the exact 8192 logical bytes and returned `EROFS` on write-open.

The test passed in 92.92s, with no pending SDK operation, zero deletions,
and a final ledger of 196608 bytes out of 196608 in three operations.
Both mounts and their helpers stopped before the container was stopped.
Docker reported no OOM and discarded the temporary credential.
The private action and result SHA-256 values are
`c4f90c1e381aa462523296ce585f242f34282297462655e9bfd37ec3777dd7c3`
and `c0c8864932d1656315fcdc62da419abe6fef270feb75e4191d4050af60f432ce`.

## 2026-11-26 — range-sized staging assembly

ChunkFS assembles only the requested span for staged or sparse reads.
When a read needs the old cloud block, it still verifies that block in
full and copies only the requested span before overlaying staged writes.
Every staging record in the block still gets its size and SHA-256 check,
including records outside the requested span. The read returns bytes
only after those checks pass.

On native ext4 with a 4 MiB block and a 128 KiB read, three samples per
case measured about 4,497,100 allocated bytes per operation before the
change and 433,638 after it. The reduction was about 90% for both the
fully staged range over an existing block and the staged range in a
sparse block. These figures measure Go allocations per read.

ChunkFS race passed in 44.594s. The focused Linux race suite passed in
166.158s, including stock Transmission, full SHA-256 of a 117440549-byte
publication, 56 source proofs, cold kernel reads and `EROFS`. The
explicitly enabled stock SIGKILL/restart test passed separately in
31.318s and reproduced the full 8388608-byte file. Vet and CLI build
passed. The private native log SHA-256 is
`e8226ccecf44eb6355319f1a3eadb3007e58182fb113a97d4cceb2c2409eb099`.

An independent cold read with the new CLI used an ext4 clone of the
retained single-block SberDisk fixture and verified TLS. The staged
8192-byte read matched with zero payload GETs. The mixed 8200-byte read
matched staging and the cloud bytes on both sides, using one 64 KiB GET.
The cumulative ledger rose from 196608/3 attempts to 262144/4 attempts
under the same 524288-byte ceiling. `EROFS`, unmount, owner exit and
credential disposal passed in 33.72s without OOM. The original evidence
and all non-ledger files on the clone stayed byte-identical. There were
zero cloud mutations. Private action and result SHA-256 values are
`c49a982919db9f3ee9638e38ee9e4a9d71aff1d6892065dadca2c6d7e802d9af`
and `ad837cbabf7dd7307107024a46dd9ed3575ca5564add40bbf7972cdbeddb8958`.
The original 1 GiB and 3 GiB scenarios ran on their earlier sealed builds.

## 2026-11-26 — reads fully covered by staging

A file read now uses acknowledged staging when the journal covers
the entire requested byte range. A gap elsewhere in the same block
does not require fetching its old cloud copy. A gap in the requested
range still requires the immutable base. Journal records keep their
size and SHA-256 checks, and overlapping records apply in write order.
Whole-block assembly for flushes and finalization keeps its checks.

The ext4 regression reproduced an unnecessary GET on the old build.
The revised build returned the covered range with zero base GETs,
required a GET for a one-byte gap, and detected a corrupted record
in the same block. ChunkFS race passed in 42.573s. The focused Linux
kernel/FUSE and stock suite passed in 14.009s with one gated skip.
Vet and CLI build passed. The private old and new log hashes are
`f6feaefb036688f9a1431c8363cb6718083f954143361e13fde9931adce013bf`
and `90d5aa9fb40d3ab65b263a50ea8938cf7781eac5c36a13c08df370ad7de27a25`.

The separate verified-TLS SberDisk run prepared one owned 64 KiB
block and two overlapping staging records on native ext4. A fresh
nil-writer kernel mount read the exact 8192 staged bytes with zero
payload GETs. A separate 4096-byte range required one metered 64 KiB
GET and matched the original base bytes. Write-open returned
`EROFS`, the manifest stayed byte-identical, and the provider ID
and size matched before and after. Unmount and credential disposal
passed without OOM. The live kernel test took 62.19s.

The transfer ledger reached 196608 of 524288 bytes and three
operations. The offline native audit matched the sole SDK upload
receipt with the original provider ID, size and SHA-256. SDK pending
was zero. The protected test object and local evidence are retained.
Private live action and result SHA-256 values are
`393389b01075aeab1ee47eb1d6646debd87bc7d6289ccaaa7ccb07d6218e6184`
and `3d3425b91827783a3c4fde024b7c899f927e3a8d1278dade3e6588220d1fcf93`.

## 2026-11-26 — explicit 3 GiB admission and real range reads

The ordinary live CLI and publication adapter accept an explicit per-file
limit up to 3221225472 bytes. Above 1 GiB, use a block size of at least
2097152 bytes. The cumulative transfer ceiling can be explicitly set up
to 64000000000 bytes, including accounted reads and failed attempts.
New runs default to 100000000 bytes per file and a 500000000-byte ledger.
A retained ledger reopens at its recorded maximum and carries its spend
and attempts. The existing SHA-pinned rotation is required for increases.

An explicit file limit above 1 GiB permits up to 6144 dirty records.
Large staging byte budgets can also raise the record limit to that cap.
The per-file and shared staging byte limits also apply. The ext4 test
reopened a sparse 3 GiB volume with the exact staged tail and refused a
byte beyond its configured limit. For ordinary mounted jobs, verification
and publication now each receive an independent deadline from the checked
torrent metainfo. The allowance is 30 minutes per started 128 MiB,
bounded at 12 hours across all files. Queue admission and legacy passes
keep 30 minutes. The caller can still cancel either pass.

A sparse 3 GiB regression on native ext4 observed the deadline received
by an immutable source GET. An injected GET failure stopped the test
after observing the context and retained the unsealed pending job.
The previous build gave that GET 30 minutes. The revised build gave it
12 hours. The focused Linux race suite passed in 70.325s with stock
Transmission, kernel FUSE, staging progress, retry fencing and history
restoration. Vet and CLI build passed. Private old and new log hashes
are `a6552712af86b3a9584fc7ab081ab39ce271026f28d43add799fc69f7ac4b876`
and `8439f14463ce29e5010200105ac31e7f87c6ea6ce39bdef77d781f4583e9b192`.

Linux race passed for ChunkFS (75.201s), the SDK (42.582s), and focused
ChunkFUSE scenarios (22.469s), including Transmission and kernel FUSE.
Vet and CLI build passed. The private log SHA-256 is
`90d5aec376eec3d1b4123fc31e1bc9c9c60d1db98e75fb42900cc7b89bec0d14`.

The standard adapter on an independent ext4 clone read three 32 KiB
ranges from the retained real 3221225435-byte publication in 25.17s
over verified TLS. SHA-256 matched the original seed at the start,
across 2 GiB, and at the end. Its original provider receipt stayed
byte-identical. The carried 8 GB ledger reached 7616954257 reserved bytes
and 537 operations, adding 98304 bytes over three range attempts.
There were zero provider mutations. The runtime exited without OOM and
discarded its temporary credential. The first local preflight required
the historical container, which had been removed. The successful actor
used the retained volume with zero active users and verified the native
receipt and ledger before making requests.

Private result SHA-256:
`7215278018fe82ee48385ac7f8ed1510a2e2cf921e08c6f982a2d61e13f084a6`.
The complete live 3 GiB Transmission publication, cleanup and resource
acceptance remain open.

### Reproducible 3 GiB stock scenario

The checked-in stock suite has a 3221225435-byte case with 4 MiB
blocks and a 768 MiB per-file staging cap. It uses the standard CLI,
verifies the full final SHA-256 and all retained source hashes, and
reads three ranges on a cold kernel mount with an `EROFS` check.
Its extended GC report permits inspection of up to 8192 source
references and carries observation-only authority.

The 3 GiB profile now additionally streams the entire final through
the fresh read-only kernel mount with a 1 MiB application buffer.
It checks the exact length and original SHA-256, then verifies
`EROFS`. The offline auditor requires the full-read record for
actions that select this check and adds all 3221225435 cold bytes
to the three range reads and the independent final and source
proofs. Applying that extra read to the earlier 35265806227-byte
projection yields 38487031662 bytes before retries. The live
ledger still meters actual operations.

The shorter 117440549-byte stock fixture passed this check in
159.26s under Linux race, including 55 source proofs, the entire
cold SHA-256 and `EROFS`. The one-CPU, 2 GiB test container
exited 0 with peak memory 878206976 bytes, zero memory events
and no remaining FUSE mount. Vet and all 13 large-tier audit
tests passed, including refusal of a mismatching cold digest.
The focused log SHA-256 is
`3896ddc699bfdb267244b6b4355d89ee2eaee480ced41181c327badd9166c686`.

The full offline repetition started from `2051376` on 2026-12-02.
The isolated ext4 actor `sberdav-ordinary3g-coldfull-37468e63896b463f`
passed its preflight and entered the stock test with one CPU,
2 GiB and no swap or external network. The expected seed SHA-256
is `68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
The action SHA-256 is
`6ccf3a67ac03684fcacfa0dcaf9c4a095ad1bb69dc8876ad04e643778ae860cd`.
Transmission reached its callback before Docker recorded exit 137 at
09:55:05 UTC with `OOMKilled=false`. The timer and physical cause of
termination are unproven. An independent read-only attachment confirmed
the retained volume had one manifest and no fixture result. The first
attempt supplies no full cold hash.

A separate actor from `a81f52e` started on a new ext4 volume with
the same 1 CPU, 2 GiB and network-disabled profile. Its name is
`sberdav-ordinary3g-coldfull-6f08a3e7834746fc` and action SHA-256 is
`e25a3c3e5c4b4454a80c5b3063764ce44387baab75f976a272c6434a901046f8`.
The original exited actor and volume are retained.

On 2026-12-02 around 13:14 UTC, the new actor reached the stock
completion callback and remained active. Its cgroup showed no OOM.
The sampled 2144124928 current bytes included 1947041792 file-cache
bytes and 111702016 anonymous bytes. Publication, independent
proof and full cold readback were still pending.

Set `SBERDISK_OFFLINE_3_GIB_4_MIB_STOCK=1` and run
`TestLargeOrdinaryStock3GiBFourMiBKernelOffline` on native ext4.
The 768 MiB staging budget permits 6144 records on the current build.
The separate `TestLargeOrdinaryStock3GiBFourMiBRealProvider` requires
`SBERDISK_LIVE_3_GIB_4_MIB_STOCK=1`, the existing live write opt-in,
a fresh `_go_sberdisk_rwtest_v150large_` scope and the reviewed
available balance in `SBERDISK_LARGE_STOCK_EXPECT_AVAILABLE_BYTES`.
It carries the 64 GB transfer budget and the explicit 3 GiB file cap.

The test saves `quota-before.json` before creating the provider root
and checks its available bytes against the admission. After the full
cold read and EROFS check it saves `quota-after.json`. The two
snapshots must have the same total capacity. Used bytes must grow
by exactly the confirmed final and retained source bytes. The test
retains the recorded observations if the final delta differs.

The result records hashes of both snapshots and the extended read-only
source plan. An independent quota audit takes the reviewed action hash
and the result hash from terminal evidence:

```sh
python3 scripts/audit_completed_large_tiers.py --native-three-gib-quota \
    ACTION ACTION_SHA256 RESULT_SHA256 ARTIFACTS
```

Keep the sealed `preflight.json` beside the action. The artifact
directory holds `result.json`, `quota-before.json`, `quota-after.json`
and `retained-plan.json`. The auditor checks the initial balance,
both exact snapshot hashes, constant capacity and the retained size
by unique source ID. Native acceptance also requires terminal service,
mount, cgroup and resource evidence.

The audit tests exercise the exact 934-source quota calculation and
reject a changed snapshot, drift from admission, changed capacity,
unexplained usage or a duplicate source ID. The Python suite ran
331 tests with two skips. The Linux quota controls and ChunkFUSE vet
passed after recording the evidence hashes. The container exited 0
with zero memory events. The focused race log SHA-256 is
`8925322931801ae24f041c64bfa2afb94e8ffaaa1e0850e0a1460ac38f844099`.

On 2026-12-03 the live entry point refused both missing and invalid
admission in an isolated Linux test with credentials absent. The
quota controls passed under race, including a changed baseline,
capacity or retained-byte delta. The 112 MiB stock/kernel regression
passed in 169.65s with 53 source proofs and read-only cold checks.
Vet and mount teardown passed. The one-CPU, 2 GiB and zero-swap
container exited 0 with a 710344704-byte peak and zero memory events.

| Private regression output | SHA-256 |
| --- | --- |
| Race run | `34239f8ea94cd65afb5b5275490b6905b8390200f1dd4201aeee7f2be66fcbe5` |
| Missing admission | `1384e913c1ccefac6b4930a7aabe4fa9d44454d411aa21d32107a253e2f5516f` |
| Invalid admission | `b05cab056af35bba6ab53ba30c2510de97dc8f721b4635b7b852ab10b20ca5f7` |

The earlier focused race run on ext4 passed in 12.832s with the stock
Transmission and kernel FUSE regression, the size-aware deadline,
and refusal of cleanup execution from an extended report.
Both 3 GiB entry points compiled and skipped without their opt-ins.
Vet passed. The private log SHA-256 is
`39fce03a2e2112108c67c6bc589d4aec53e03aa94858ccf54ece5109110fd436`.

### Native 3 GiB package prepared on the VPS

The clean `4d12f00` tree built the stock test, FUSE owner and
GET-only preflight at one CPU and 2 GiB with swap disabled. The
owner reproduced the verified Linux release binary. The build
and vet passed with 752803840 peak bytes and zero memory events.

The native package selects the fresh scope
`/_go_sberdisk_rwtest_v150large_11733d3cda9ec129`. It sets 4 MiB
blocks, a 768 MiB per-file staging limit, a 64 GB transfer ceiling
and a minimum available quota of 13958643527 bytes. The minimum
carries the older 1073741787-byte unresolved reservation. The
preflight uses the exact terminal quota proof of 1 GiB invocation
`19042cd328b54f9fa80f5c4d3ea21987` and reserves up to 32 GET
connections for fresh scope and quota checks.

The VPS matched all staged file hashes. Its non-root loopback
control found the Transmission and FUSE dependencies, listed both
3 GiB test profiles and confirmed that the real entry point
refuses missing quota admission. The preflight refused while the
1 GiB invocation was active. Its attempt directory and the new
runtime state were absent. The native control exited 0 with its
cgroup removed. Live 3 GiB acceptance remains open.

The prepared native launcher binds the exact receipt, scope, binaries
and rechecked predecessor quota before it creates runtime state.
The stock process uses one CPU, 2 GiB and zero swap. Its controller
saves a journal-bound result with the sealed final proof, memory
events and mount teardown. The stage requires an authenticated
metadata admission first.

The VPS launch control passed in 0.212s with network and credentials
hidden. The synthetic receipt passed at the exact balance. Changed
receipt bytes, quota, scope status or predecessor invocation were
refused. The actual seal command refused the active predecessor
before creating an action, preflight attempt or runtime directory.

| Private result | SHA-256 |
| --- | --- |
| Prepared archive | `7e73d21df9ba42ff85460ce6467ae66b121cbc143aab06201c425685ef0a426b` |
| Prepared review | `5a3b5e2d54182fbeadff268b284e3947bfb3fa06b6f7144e2e0aac2346c51e5d` |
| Stock test binary | `7649b3c91b70a63bf46da4ee229d899e787728726a2e32b69d7866fd104cbdc8` |
| GET-only preflight | `62d31ce194a9c64fda0c7fc28fe6e0c7f74efdba0712d727d503c665ee3db939` |
| Admission launcher | `a8857660a126bf205ded9050bf65017f2ada03981ab2eea9f4bbd51edae1b404` |
| Stock launcher and controller | `2c1d9b89c364d79ef089ca824fb1196bb6721b2802ca224403f9d40799f31126` |
| Launch controls | `fb3be4be6b168e7dd86af9d9844ad2926b18e0f16b3578764e3afbb02d0fd3ac` |

The independent native terminal audit verifies the action and build
seals, exact systemd invocation, controller report, mount and cgroup
teardown, and measured resource bounds. It reconciles quota and
transfer spend, then matches every retained manifest reference to
its original upload receipt. The full cold kernel read must have
one matching byte count, SHA-256 and EROFS record.

```sh
python3 scripts/audit_completed_large_tiers.py --native-three-gib \
    PARENT ACTION_SHA256 INVOCATION
```

The local Python suite ran 333 tests with two skips. The isolated VPS
control ran all 21 large-tier tests. They covered a synthetic
934-source journal and refusal when cold proof is missing, a source
reference is lost or a pending marker remains. Live 3 GiB admission
is pending. Audit package SHA-256
`eb0242b57cfbc690fa694e155f676cf7468086edae981880058a4176059a94ab`.

#### Verify the staging limits in the native 3 GiB result

The terminal auditor now matches the test's reported 768 MiB per-file
and 772 MiB total staging ceilings to the sealed action and verifies
zero disk bytes for its generator-backed seed. The report includes both
limits and the sampled allocated state peak. A resealed test result and
controller are rejected if either limit or the seed allocation differs.

The Python suite ran 333 tests with two skips. The updated audit package
passed all 21 large-tier tests on the VPS in 2.609s under invocation
`c13e03daa1164b7da7b499149ae7b37f`, with external networking and the
credential directory inaccessible. The unit exited successfully and its
cgroup was removed. The updated archive SHA-256 is
`c4d75dc4875d966e76231ca14cf830c535b7b6ab7b1f305749e457edcd9b4b5d`.
Use `audit-storage-c4d75dc4875d966e/audit_completed_large_tiers.py` in
the prepared tools directory for the terminal audit.

The VPS ext4 filesystem reported 20870610944 free bytes at 09:33 UTC.
The launch scripts matched their existing seals and the runtime and
action were absent. This measures local capacity before launch.
The authenticated quota check and real 3 GiB run remain pending.

#### Start the retained-source 3 GiB test after the 1 GiB purge stop

The original 1 GiB publication passed an independent, complete
read-only rclone copy. Its original purge stopped with 492 confirmed,
one intent still observed in Trash and 58 untouched IDs. The new
3 GiB controller verifies that exact failed predecessor and its
original inventory. Two fresh GET preflights agreed on 1046104987253
available bytes and confirmed that the isolated test scope was absent.
The probes prepaid 64 logical operations and zero payload bytes. The
run still requires the admitted quota at startup. The independent
terminal auditor also checks both sealed preflights and the preserved
failed predecessor verdict. The 22 audit controls passed on the VPS
in 1.450s, with networking and the credential directory inaccessible.

On 2026-12-03 the real stock test started under invocation
`065e039cf3f5485d92919931af939240`. It uses the original prepared
binary hashes, the disposable scope
`/_go_sberdisk_rwtest_v150large_11733d3cda9ec129`, 4 MiB blocks,
768 MiB per-file and 772 MiB combined staging, one CPU and 2 GiB with
zero swap. The cumulative transfer ceiling is 64 GB. It retains all
created sources and its ordinary final. The action allows zero
delete or purge POSTs. Production read-only PID 2123201 remained active
with zero restarts. Terminal acceptance is pending.

| Private result | SHA-256 |
| --- | --- |
| Read-only preflight receipt | `eceb542ffe6f6305de535493299e655b41abe07b80f79c412bc4cb91e4a4ed80` |
| Reviewed stock action | `f180ac9454a20f41f8607a03ee21ee81c117b83586784d0334cb2733140c058e` |
| Native controller | `f5d337fd12815995b6b43c8208816466ed8ad470e511cd2bb8206e3bf3fe17a6` |
| Terminal audit manifest | `b7928388885aaca7df8aa887cf60ad0a1219b09d2e84e52ea4f0842cd6cdf35e` |
| Terminal watcher | `266a8b2bba8e31d4bc1f0116a17ce05d9f72ea27b7aebd37d2308d987ca6ee9c` |

The terminal watcher invocation `94d4a4e72e1243d793b5a1fe6550c2d9`
waits for the exact stock unit and saves the independent audit under
`/var/lib/sberdav-stock3gib-watch-11733d3cda9ec129`. If the stock
test fails, the watcher retains its terminal journal and evidence hashes.

#### Retain a native 3 GiB terminal checkpoint

The local collector binds the terminal systemd invocation and controller
journal to the sealed 3 GiB action. It checks the absence of the test
mount and cgroup before hashing the runtime tree. The original actor
directory stays read-only. The collector saves the inventory, journal and
local verification report in a separate directory.

The report verifies staged record lengths and SHA-256, current and retired
source ownership receipts, the cumulative transfer ledger and a verified
final receipt when present. It records pending markers and preserves the
inventory if staged data or a receipt fails verification. The collector
establishes local checkpoint evidence. The existing terminal acceptance
auditor still evaluates the full provider and cold-read result.

On the VPS the collector refused the active invocation before writing a
checkpoint. The isolated Linux suite ran 25 tests in 1.550s with the
network and token directory inaccessible. Controls cover valid retained
bytes and receipts, damage preserved without acceptance, active-unit
refusal and repeat-output refusal. The full local Python suite ran
346 tests with three skips.

Watcher invocation `641218bc06674c41bb5ef897599d012d` is attached to
the exact existing 3 GiB unit. It writes the terminal checkpoint under
`/var/lib/sberdav-stock3gib-checkpoint-11733d3cda9ec129/report`.
The tools manifest SHA-256 is
`9f32a67e290d725dd835558a0f7e7afb143e5a0e9f2164d694b5d7c61700f4ff`.

#### Terminal 3 GiB visibility failure and exact block readback

The original stock test stopped after 2843.47s under invocation
`065e039cf3f5485d92919931af939240`. The owner reported
`http=0 uncertain=true stage=visibility cause=not_visible` for one 4 MiB
upload. Its version-4 SDK journal retained the prehashed source and a
successful multipart acknowledgment. The Volume retained the exact
pending block at index 26, with five staged records and no predecessor.
The job stayed registered. There was no final, GC or purge. The original
ledger reached 2059403264/64000000000 bytes in 491 operations. The
controller exited 1, the mount and cgroup stopped, and memory peaked at
985182208 bytes with every memory event zero.

The first terminal collector refused its raw journal comparison.
Two native exports contained the same six JSON records in the same order
with different object-field order. The corrected collector compares
decoded records and verifies the terminal binding again. The isolated
Linux suite passed 26 tests. Its separate collection verified 6422
inventory entries, SHA-256 for 6135 staged records covering 805191681
bytes, and 245 original source receipts. The original actor verdict
remains failed.

The first independent GET instrument reached its block observation and
stopped at the check for an ordinary final because it listed a child of
an absent parent. The corrected instrument checks the parent first.
The separate invocation `041888eeb240424ea70590a5b5f46052` verified all
245 original source IDs and sizes and downloaded the exact pending 4 MiB.
The full SHA-256 was
`c99a2c46cef5bf61bf5f251bc8f2b4dd7daa4e642ddfcb7949c4b4c276ee28ad`,
matching the Volume and SDK intents. Two quota observations agreed.
The used-byte increase from admission was 1031798784, exactly 246 blocks.
The ordinary final directory was absent. The GET probe used 13 HTTPS
connections. Its cumulative ledger reached 2067791874/64000000000 bytes
and 619 operations, retaining both reservations. It left the original
actor and both pending markers intact.

| Private result | SHA-256 |
| --- | --- |
| Original controller report | `a2845cf386af31ce6ca30d8e6c666aa2ef2be29410968c4450f95a38d5d81224` |
| Corrected local checkpoint | `2fea3319022815812c33d90accf5aec64c8b34b0579c4cef8105e8bdbb30ce44` |
| Original evidence inventory | `5102b0ee3801f84e4a7c7e58da7313be0044a8528e6424253da7af4ee98a0b29` |
| Exact block readback tool | `6e90d778f31aae93ad963398592fe2b526a56ee77721ed9a3be13db35bbb4ad9` |

A separate stock CLI read-only mount recovered the original generation
in a private copy. The first controller mistook the private ext4 bind
mount for FUSE and exited before launching the owner. The next
controller distinguished the filesystem types. Invocation
`db7fb4d86b154d84b5dd59cb5c5b78ad` read all 4194304 verified bytes through
kernel FUSE at block 26 and received EROFS on write-open. The copied
Volume committed the same generation and pruned its five staged
records. The SDK acknowledgment and pending marker stayed intact.
The owner unmounted and exited successfully. One 4 MiB GET advanced the
carried ledger to 2071986178/64000000000 bytes and 620 operations. The
FUSE result SHA-256 is
`1ee4269136293f0232f9debda24de8ec3c9d7b7e1faf8e04ca01fc30a05a37b3`.
The independent terminal audit rehashed all 6422 original inventory
entries. In the copy, only the manifest and ledger bytes changed,
and the five verified staged records were removed. The rest of the
copy, including SDK and queue evidence, matched the original.

#### Recover the acknowledged block receipt

`-action=recover-acknowledged-block` operates on one committed block in
a stopped, exclusively owned test namespace. Recover a pending Volume
first through the regular read-only owner. Supply the logical `-file`,
`-acknowledged-block-index`, independently observed `-acknowledged-block-id`,
SHA-256 of the original marker with `-acknowledged-marker-sha256`, and
current ledger SHA-256 with `-acknowledged-ledger-sha256`. Use the
original namespace, queue, journal and volume settings. The action holds
their ordinary owner locks. It requires the exact confirmed multipart
acknowledgment, prepared digest and block size from the existing generation.
It reserves one logical verification and the block size plus one byte in
the existing ledger before authenticated GETs.

The provider proof checks two metadata observations around a bounded full
download, including the reviewed ID, size, available revision and creation
time, and every byte against SHA-256. A successful proof fsyncs a version-1
SDK receipt before retiring the exact pending marker. An identical durable
receipt left by an interruption is kept. An unacknowledged upload, a changed
marker, another receipt for that path, or a mismatch in identity or content
stops recovery. This action has no SDK writer.

On the VPS two separate metadata reads matched ID `1525129891`, size
4194304 and the creation time. The provider did not return a revision for
this object. The first receipt command refused locally because the latest
committed key can use the staging counter plus one. It left the original
marker and ledger intact. The corrected guard accepts that generation and
checks the exact immutable key for the selected block index.

The corrected VPS invocation `da36ec5afcb5459cbd4b50050bf2f571`
verified all 4194304 bytes and finished in 7.26s. The owner used one CPU,
a 2 GiB allocation ceiling and 25692 KiB peak RSS. An independent audit
matched all 6422 original inventory entries. The working copy retained
245 original receipts and gained one receipt for block 26. The queue,
manifest and other files matched the preceding copy. The cumulative
ledger reached 2076180483/64000000000 bytes and 623 operations, including
the two metadata observations and one bounded whole-block verification.
Wrong-marker and already-consumed controls refused without ledger spend.
The service exited successfully. The production read-only service still
had PID 2123201 and zero restarts. The original 3 GiB write remains failed
before final publication.

Linux SDK and ChunkFS race suites passed during development. The final
focused race checks covered missing acknowledgment, wrong IDs, changed
metadata, wrong bytes, a replaced marker, an existing durable receipt,
and the recovered generation at the staging sequence plus one. Both Go
packages and FUSE passed vet, and the Linux CLI built successfully. The
native VPS SDK and ChunkFS tests also passed with networking isolated.

| Private result | SHA-256 |
| --- | --- |
| Corrected CLI binary | `24612b43c0fb5a65e1b7a9be0ab23902ae4b57ccc7d383e5349391342986cfb1` |
| Provider metadata observation | `75e28cb50d55d960ece23aedde2d11c539fe001646ce05878f9f73685087064c` |
| Recovery output | `a2f53b876fad7ee3344879a1df842b78b56c6cc6658e32a53d1cd13931b02c3d` |
| Recovered receipt | `16b473f7466f49a697b8512632aab5ec8edfb147763bd5d95c0c7681a54a485f` |
| Cumulative ledger | `4d292abd59a0ab63f69224d4739d2d1605e8b74de4cff88defbf83855e54b3b6` |

#### Bind the next 1 GiB run to the 3 GiB quota window

The quota guard now recognizes the native retained-source 3 GiB writer.
After a successful terminal 3 GiB audit, the handoff verifies the exact
action, invocation and controller digest, and reconciles the admitted
balance, retained bytes and observed final balance. The next 1 GiB sealer
requires a separate GET preflight of its fresh scope and the same
available balance. An active writer holds the window. A terminal failure
requires a separate sealed observation of every retained source.

The next 1 GiB bundle is staged under
`/var/lib/sberdav-one-owner-tools-74e199e-2016f29fa542689f`, for
`/_go_sberdisk_rwtest_v151lifecycle_2016f29fa542689f`. Its owner and
lifecycle fixture reproduced their earlier verified binaries from the
committed `74e199e` tree. It retains the 1 CPU, 2 GiB and 64 GB transfer
limits and the independent older unresolved-quota reserve.
At staging, the live preflight, action and runtime were absent. On the VPS the
new guard refused the active 3 GiB invocation before any provider call.
The production read-only service still had PID 2123201 and zero restarts.

The local Python suite ran 343 tests with two skips. The first VPS
offline control exposed a missing test import. A separate pinned
test-only dependency supplied that import. The second offline run
passed all 54 tests in 1.712s with networking and cloud credentials
inaccessible. The prepared runtime archive kept its original seal.

| Private result | SHA-256 |
| --- | --- |
| Staged 1 GiB archive | `a3d08fbd2f369ac458e924a9731d12c487dc9664f564724547921ed69d1bdfe8` |
| Staged 1 GiB manifest | `0eabd6f16b761ee61d811ddeb67a1a0fecbf7ae20261159a21a8377d41a265e7` |
| Prepared profile | `0d23a4f5b11a8da38dead0d837d00b75bb6e3c280057334a115e21dd4ea1acf8` |
| Read-only guard result | `912693b1e30fe3cb1ab414c558fed755c07fd2c165e9c0b691fdad03eb51eedd` |

#### Account for the failed 3 GiB writer before the successor

The failure review rechecks the original action, controller, terminal
journal and all 6422 inventory entries. It derives the expected provider
listing from 245 original source receipts and the separately recovered
receipt for block 26. The original Volume still holds its pending intent.
The SDK marker, registered job and failed controller also remain sealed.

The bounded VPS observer matched all 246 object IDs and sizes and found
only the expected source directory in the test scope. Two quota readings
agreed. Available capacity decreased by exactly 1031798784 bytes from
1046104987253 to 1045073188469. The 7 listing pages and 2 quota GETs used
9 verified HTTPS connections. The cumulative ledger retains 2076180483
of 64000000000 bytes and now holds 639 operations after the conservative
16-operation reservation. The observer transferred zero file payload
and dispatched zero mutations.

| Private result | SHA-256 |
| --- | --- |
| Retained-object plan | `74cc97c0a22b927546536ccb6c80b2249631d6d863943b377f058ed6e0bbc5fe` |
| Provider review | `260c3915c3f25e91965d854b9f6a110affe7a9d1fbf3b4f56e0d612483c02534` |
| Quota handoff | `3748bd34d24428c5081eff054a79884410f5a0e579118e8a0ff2c8f3fba7128d` |
| Cumulative ledger | `e5a30f4227e1196539a81701e3a0bf98adf128d1d453609246736a2511d51bd8` |

The successor's separate preflight matched 1045073188469 available bytes
and confirmed the new scope was absent. The launch review sealed the
original staged binaries and retained the older independent unresolved
reserve of 1073741787 bytes. The local Python suite ran 350 tests with
three skips. The first isolated Linux regression lacked writable temporary
space. A separate service with a private temporary directory passed all
23 focused tests in 0.255s with networking and credentials inaccessible.

| Successor admission | SHA-256 |
| --- | --- |
| Fresh GET preflight | `f2036f60dd2aa045d3535513c1790b092e7c903ae2d2e4bb48ab824822c68885` |
| Admission receipt | `bb07fdf471a317a3ed162af5036c93c97d63cee0a7031d16a86838043e7dc364` |
| Exact action | `a008088720a278055c2d07a4611703e565dd016154496757d4d0953393271289` |

The successor launched in `sberdav-one-owner-live1g-2016f29fa542689f.service`
as invocation `889a31bb45cc4223abefdd4b9b8b7d09` with initial PID 3913469.
Systemd confirmed one CPU, 2147483648 bytes of memory, zero swap and a
12h15m runtime bound. The sole scoped writer can publish the 1073741787-byte
final and clean up at most 1024 proven sources within 4294967296 source
bytes and the 64 GB payload ledger. The original 3 GiB actor remains
failed. The active 1 GiB run has yet to supply its terminal acceptance.
The first live snapshot showed the stock Transmission process and owner
running, with its 9663676379-byte and 4099-operation observer reservation
recorded before work. The cgroup reported zero memory events. The
production read-only service still had PID 2123201 and zero restarts.

A local terminal observer is running in
`sberdav-one-owner-terminal-verifier-2016f29fa542689f.service`, invocation
`1eef8c25544a42268dc74f2fe5e91340`. It checks the original invocation and
waits for process exit and cgroup removal. Its first live observation
confirmed that it shares the host mount namespace and is restricted to
`AF_UNIX`. The active-invocation control passed and kept the terminal
evidence paths absent. The native focused suite passed three tests.
The full Python suite ran 356 tests with three skips.

After the original service stops, the observer uses the existing
collector and saves `collection.json`. A successful actor then goes
through the independent local auditor for final bytes, quota, owned GC
and purge receipts, and cold kernel readback. A passing audit produces
`acceptance.json` in the same private report directory. The observer
script SHA-256 is
`dcd9f06b637cb894cc1061001bfc23211ab323ce429b40be32c01eff172f211f`.
At the observer's first check, Transmission had reached 54.9% and the
original production service still had PID 2123201 and zero restarts.

#### Terminal multipart deadline at 59.6 percent

The successor exited after 3792.99s at 59.6 percent. The owner reported
`uncertain=true stage=multipart cause=deadline phase=request_write` on a
new HTTP/2 connection. The multipart producer had read 3440640 of 4194304
source bytes and was outside the source read when the deadline fired.
Those counters describe local reads. The provider outcome remains
unresolved. Block 140 retained its prepared version-4 SDK marker and
the Volume intent. The marker has no multipart acknowledgment.

The independent collector and a second offline audit matched 6461 sealed
inventory entries, 6137 staged records spanning 201310209 bytes, and all
272 source references and original receipts. The job remains registered
at the prepublication boundary. The cumulative ledger retains
12264144859/64000000000 bytes and 4719 operations. The writer and observer
are terminal, their cgroups and the test mount are absent, and the writer
recorded 348344320 peak bytes with zero memory events. The production
read-only mount still had PID 2123201 and zero restarts.

| Original terminal evidence | SHA-256 |
| --- | --- |
| Controller result | `6a2100965076ecffc1caee9f2250255b2dd06280a6fec3411a627721edb880d7` |
| Observer collection | `a2739494ad520a3136b6c162abff827fa9f72531944e86c429a63c9b150f56d0` |
| Terminal review | `5f3c0681511acea25c1ec40c7ca371afee4909cb244ef52461fcc7c5accd14c4` |
| Terminal inventory | `354541eab6be741b3a53dc2de87721f18ee425e05f0c08e4c7cc0397f5ddb318` |
| Expected SHA-256 of block 140 | `9b241678ba054ef6203e72b0a287f51a82e2b085eacab621d08da1fbef095f25` |

#### Read-only provider evidence for block 140

A separate native VPS observer used the SDK read-only role with verified
TLS under invocation `ec1aa02c5cf34ca1b59685611995a7e1`. Two complete
parent listings returned `not_visible` for the pending key. Both passes
matched all 272 retained source IDs and sizes with their original
receipts. The observer verified the full 4 MiB predecessor against its
receipt SHA-256 and overlaid the 33 acknowledged staging records
(1572864 bytes). The resulting SHA-256 matched the original pending
intent. The ordinary publication directory was absent.

Both quota reads returned 1043932337781 available bytes. The decrease
from the sealed preflight was 1140850688 bytes, equal to 272 blocks of
4 MiB. The pending key was absent at the two observation times. The
unknown POST and both original intent markers stay quarantined.

The probe completed with 19 HTTPS connections and zero mutations. It
pre-reserved 8388610 bytes and 32 operations on a separate continuation
of the failed actor's ledger, ending at 12272533469/64000000000 bytes
and 4751 operations. The independent post-run audit matched all 6461
original inventory entries. The observer exited with 18825216 peak
bytes, all memory events zero, and no remaining test cgroup or mount.
The production read-only service kept PID 2123201 and zero restarts.

| Observer evidence | SHA-256 |
| --- | --- |
| Provider report | `2e54ce42209caaf92ecc6b3527deac2c7ee10c0ec167ecbff199a14fa7c04a75` |
| Exact predecessor bytes | `739df34bb514bbfe4c1ac07f756efd9788fa0f35a703d14288dd79e2c1ac298e` |
| Cumulative observer ledger | `d61bdf350e55930fe5ca8ba29cbd7a0d4df37b9fac669deaffd50470d94d6bea` |

#### Offline generation rotation for the retained 1 GiB state

The native CLI planned and applied the block 140 rotation on a separate
VPS copy. The service bound the three copied directories at the original
absolute state, queue and journal paths inside its own mount namespace.
It verified the mount identities and carried forward the observer ledger.
Both runs used a private network namespace, allowed only Unix sockets,
and had no access to the credential. The first two inventory prechecks
accounted for directories incorrectly and stopped before running the CLI.
The corrected check matched all 6425 copied entries within the three
directories, with only the ledger advanced from the original.

Apply invocation `c84e262cab3846118cf7dd50b5823c1b` matched the sealed
plan. The manifest advanced from sequence 39750 to 39751, making 39752
the earliest generation for a subsequent block write. It retained generation 39751
and the original SDK marker fingerprint as a superseded intent. The
post-run audit matched all 6137 staged records, the original queue, SDK
journal and cumulative ledger. Only the copied manifest changed. All
6461 original inventory entries still matched. Apply peaked at 22716416
bytes with zero memory events. Its cgroup and all test mounts were absent
after exit. The production read-only service still had zero restarts.
Any follow-up using the rotated copy requires a separate bounded writer
action. The superseded intent continues to fence source cleanup.

| Rotation evidence | SHA-256 |
| --- | --- |
| Sealed local plan | `eaf19a5d2a3ab4934e73fc8fd495d786c11df3c1aaab901eb87867d7ab45cfc9` |
| Updated copied manifest | `939bb5791973e1444c7fc638ef80a52f79f57bcda648053e42173133bf9c0edf` |
| Independent acceptance | `6320e415108b96ba3d2f2d4525cadc27e3390869924ccbb132554333aa5a029c` |

#### Timing the immutable multipart deadline

The original SDK marker dates to 18:16:41.577 UTC. The owner logged the
first multipart failure at 18:26:41 UTC, consistent with the detached
ten-minute commit deadline that covers preflight, upload and verification.
The original journal records the number of source bytes read at failure.
It has no timestamp for the last read or for the start of the multipart
request, so it leaves the elapsed first-send window and stall duration
unresolved.

The SDK now reports `request_elapsed_ms` and, with a caller deadline,
`request_start_budget_ms` for a failed POST. On multipart transport
failure, `source_progress_age_ms` measures the time since a local read
last returned bytes. The SDK samples it before closing the pipe and
canceling the dedicated source. It omits the field if it observed no
source bytes before the failure. FUSE logs these fixed numeric fields.
They measure local timing. The original deadlines, pending journal and
no-replay policy still apply.

A deterministic regression spent 40 seconds on the session and showed
20 seconds remaining when multipart began. It measured 15 seconds since
the last local read in the partial-body case and omitted progress age
when the body had never been read. Both cases retained the version-4
marker and rejected replay before any additional POST. The regression
passed 40 repeats on Windows. The full Linux SDK and ChunkFS race suites
passed in 62.070s and 146.317s with 814 named passes including subtests.
The focused ChunkFUSE race passed 11 cases in 6.428s. Vet and CLI build
passed. The SDK race binary then passed 24 additional repeats and the
verified TLS transport checks on the one-CPU VPS with external networking
and credential access disabled. Invocation
`904978aeb12d46d8a324b424c8828ba5` exited with 58912768 peak bytes and
zero memory events. The production read-only service kept PID 2123201
and zero restarts.

The same source passed the native VPS stock Transmission and kernel FUSE
test against a network-isolated TLS emulator in 202.57s. It verified the
33554469-byte final by normal SDK and cold FUSE, checked `EROFS`, and
confirmed soft-delete and purge of all 18 original source objects. The
cumulative ledger finished at 1138786674/4000000000 bytes and 1085
operations. Systemd recorded 189050880 peak bytes with zero memory events
at the last live sample. The test invocation
`e01cd5906b924f52b4eeec6dbf86f173` printed `PASS`. Its outer service
exited 1 because the mount check also matched the systemd ext4 bind on
the work directory. A separate observer reproduced that false match,
checked for FUSE mounts specifically, and verified terminal mount and
cgroup absence. The original service exit remains recorded. The terminal
audit SHA-256 is
`1b6150f3044664f2057bc574bc07690060c0e90696549181643cb558ac0284c5`.
The live 1 GiB acceptance remains open.

#### Admit the successor after a failed immutable block upload

The successor admission checks the failed 1 GiB owner's terminal
invocation, the sealed inventory and the separate read-only provider
report. It accepts this handoff only when the exact version-4 SDK marker
is unacknowledged, the Volume still records that intent, and the original
job has neither published a final nor started cleanup. It checks the
predecessor bytes and receipt, both absence observations, the reconstructed
block SHA-256 and the carried-forward ledger. The original intent and
provider quota remain separate evidence.

The VPS check matched 272 retained sources and a 1140850688-byte decrease
in available quota to 1043932337781 bytes. It carried forward the prior
1073741787-byte unresolved reserve and added exactly 4194304 bytes for
the unknown block. A successor must use the resulting 1077936091-byte
reserve and confirm the same provider balance and an absent fresh scope
through a separate read-only preflight. The 359-test Python verifier
suite passed with three opt-in skips. No prior actor is eligible for replay.

#### Fresh 1 GiB run with multipart timing diagnostics

At 19:22:07 UTC on 2026-12-03, the native VPS started the exact
`0189aa3` owner and stock test under invocation
`419f5cc41886449fa64f49741ac15044`. The separate verified-TLS read-only
preflight confirmed the fresh scope was absent and the available balance
matched 1043932337781 bytes. The one-use scope is
`/_go_sberdisk_rwtest_v151lifecycle_4714c7cbabfc4ce8`.

The service has one CPU, 2 GiB and no swap. The profile uses one lifetime
job, 4 MiB blocks, a 192 MiB stage, at most 1024 new source objects and a
4 GiB source-byte ceiling. The 64 GB transfer ledger includes an up-front
observer reservation of 9663676379 bytes and 4099 operations. Cleanup
authority covers only the new verified sources. The
ordinary final is retained. The owner and stock test were rebuilt with
Linux Go 1.26.10. The read-only helper was cross-built with Go 1.27.4.

The local terminal observer `b6ed8951a27541c7ae977efcff53dcd9` waited
on the same actor invocation with sockets restricted to `AF_UNIX`.
At 19:23:12 UTC, stock was at 5.3 percent with the real FUSE mount active,
and 3658 staging records. At 19:25:24 UTC it reached 11.6 percent with
6117 staging records and a 201539584-byte observed peak. All memory
events remained zero. The production read-only service had PID 2123201
and zero restarts. The end-to-end result is pending.

At 19:28:05 UTC the same owner held 191889409 staged bytes in 6139
records. There were 148 records larger than 128 KiB and no source upload
receipts or pending intent yet. At 19:31:53 UTC Transmission reached
21.7 percent. The ledger had reached 9865002971/64000000000 bytes and
4147 operations, with all memory events zero at an observed peak of
327143424 bytes. A separate local snapshot at 19:32:25 UTC matched the
distinct provider IDs, sizes and SHA-256 values of 27 SDK receipts to
the Volume manifest and found zero SDK pending markers. The first
independent provider GET audit remains assigned to the held callback.
At 19:47:35 UTC Transmission had reached 37.0 percent with 124 SDK
receipts. The observer still tracked the original invocation. The
cumulative ledger stood at 10708058075/64000000000 bytes and 4348
operations, with 338665472 observed peak bytes and zero memory events.
At 20:00:31 UTC stock reached 49.1 percent with 180 current sources, 19
retired sources and 199 SDK receipts. A host check matched the running
FUSE owner's executable SHA-256 to the ChunkFUSE binary in the Linux
ZIP for `5014308`. The ledger had reached 11416895451/64000000000 bytes
and 4517 operations. Observed peak was 342425600 bytes with no memory
events and zero SDK pending markers in that snapshot.
At 20:15:02 UTC the same invocation reached 60.2 percent, beyond the
previous run's 59.6 percent stop. It had 276 upload receipts for 201
current and 75 retired sources. One new block intent and its SDK marker
were present during the active write. The ledger stood at
12306087899/64000000000 bytes and 4729 operations. The owner and
observer remained active and all memory events were zero.

At 20:42:07 UTC Transmission was at 79.9 percent. A stable local manifest
matched all 406 source references to original SDK receipts by size and
SHA-256. The receipts held 406 distinct provider IDs. The manifest had
228 current and 178 retired blocks, 6120 staged records and one pending
block. The check used local files.
The held callback still gates independent provider readback. The ledger
showed 13828620251 of 64000000000 bytes over 5092 operations. Observed peak
memory was 355753984 bytes with zero memory events. The original owner
and terminal observer remained active. The production read-only service
had PID 2123201 and zero restarts.

| Launch evidence | SHA-256 |
| --- | --- |
| Source archive | `1d9bbf70fe71777745917112ed84fb276b447b3548ea594eaa4f25ad667bfadc` |
| Owner | `31cd3727e792318dc17bb30222ba59a9aed89276059e227f6446118c0946eef3` |
| Stock test | `4d7846519cc3560176a17d2cc18e4924932461a961fcc5d20db5e513bafd7a94` |
| Fresh GET preflight | `4820ef24a638364ca03859686005d857b22b92ec3aa7c2b38a1364c900c9bd46` |
| Admission receipt | `0adf2b021f288477c86fda0d9ab2f131778493a4e77687554bd23358168d95ca` |
| One-use action | `2157a5d43f4316ca36c84ac164984d773139757bdd93e43833f17a29fc291259` |

#### Uninterrupted native 1 GiB lifecycle passed

Invocation `419f5cc41886449fa64f49741ac15044` completed in 21593.22 seconds
with stock Transmission and one writable owner. Independent
SDK readback and a cold read-only FUSE mount matched all 1073741787 bytes
of the final at provider ID 1526064372. The SHA-256 was
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
The original open descriptor remained readable and the cold mount returned
`EROFS` on a write open.

GC and permanent purge both confirmed all 554 original source objects.
The 2323644416 source bytes were returned to quota and the net increase in
used quota was exactly 1073741787 bytes. Provider capacity stayed the same
over the quota window. The independent terminal observer checked the
prepublication manifest, all 555 SDK upload receipts, all 1108 purge
records and an inventory of 2282 files. No staged records, source references
or pending SDK requests remained. The owner exited 0, the mount and cgroup
were absent, and the production read-only service still had PID 2123201
and zero restarts.

One vCPU, 2 GiB and zero swap were enforced. Peak memory was 398999552
bytes with all memory events zero. Sampled local state peaked at 205611008
bytes. The cumulative ledger ended at 33961574030 of 64000000000 bytes and
15874 operations, including the original observer reservation. Terminal
review SHA-256 was `7bbafe939b634d030541cd0d1c77c15e366a5562ae13035d8b959e0314bab0de`.
Terminal inventory SHA-256 was
`52814f0f899b2c11914719c263bcb638f819a4099cf87a8b84a0cd0e24966aa3`.

A separate native rclone invocation `a784c3679bb0419fab20f1c318956c6c`
copied the entire final in 267.26 seconds. Both listings matched ID
1526064372, and the copy matched the original SHA-256. The independent
audit matched the exact invocation and original sealed inventory and
confirmed that scratch files had been removed. The read-only action
reserved 1073741788 bytes and three commands in a continuation receipt.
The cumulative total was 35035315818 of 64000000000 bytes over 15877
operations. The action SHA-256 was
`b595630d3d299cbe21e6a8d2eeba6d6e40a98aaf50370fc87dda1dd58554520c`, and
the result SHA-256 was
`99b132b7116f77f05c4800309e5f8dfdcd6b364b799e101b1ca8647491b4c099`.

#### Admit the next native 3 GiB stock publication

The completed 1 GiB action carried an older final reservation and one
additional pending block, totaling 1077936091 bytes. Its terminal quota
handoff now accepts the same `SIZE + BLOCK` maximum as the original
admission audit and preserves the exact reserve. The regression reproduced
the previous refusal, then passed at the exact maximum and refused one
additional byte. The three local quota and terminal-audit suites passed
80 tests.

A VPS audit rechecked the original 1 GiB terminal inventory and confirmed
1042858595994 available bytes with the reserve intact. The fresh verified-TLS
GET preflight matched that balance and confirmed the new isolated scope was
absent. The required minimum was 13962837831 bytes. The preflight prepaid
32 metadata operations under a 32-connection ceiling.

The `c08d3d1` offline build reproduced the previously checked owner
SHA-256 `6676ea923b3eef27966a502ce30d9c22be8c6653f87033d9efa6033434963c7a`.
It compiled both 3 GiB stock test entry points and the read-only preflight,
and passed vet with 798928896 peak bytes and zero OOM events.

The native stock invocation `7692a17cc07e4b9593e7c9fd9d61103a` started
under `sberdav-v1-stock3gib-eacdfc24b0e44197-live.service`. It uses one
vCPU, 2 GiB and zero swap, 4 MiB blocks, a per-file stage of 768 MiB and a
combined stage of 772 MiB. The transfer ledger ceiling is 64 GB. It retains
the 3221225435-byte final and its source chunks. The reviewed action allows
zero deletion and purge requests. Its SHA-256 is
`e133799487ee001933f21bdf158f5e2f08b5c3d08c7011c4a1831b17f262784d`.

The observer `c0940bce673b4558aaa721cf97a55738` waits for that exact
invocation with network and credential access disabled. At 03:21:27 UTC
the same stock process was at 4.9 percent with 1628 staged records,
221163520 peak memory bytes and zero memory events. The production
read-only service had PID 2123201 and zero restarts.

At 03:35:39 UTC stock reached 30.4 percent with 805257217 staged bytes
in 6139 records and 44 current blocks. A stable local manifest matched
all 44 block hashes and sizes to exact original SDK receipts with distinct
provider IDs. The source GET audit remains part of terminal acceptance.
The ledger reached 369098752 bytes over 88 operations. Peak memory was
963616768 bytes with zero events. The cgroup sample had 808910848 bytes
of file cache and 102039552 anonymous bytes. The original owner stayed
active and the publication and terminal result are pending.

At 05:13:39 UTC stock reached 82.0 percent. The stable manifest matched
653 SDK receipts, including 486 current and 167 retired source references.
All sizes and SHA-256 values matched the original receipts with distinct
provider IDs. The manifest had 805289985 staged bytes in 6137 records
and one pending block. The cumulative ledger reached 6186598400 bytes
over 1475 attempts. Peak memory was 1002168320 bytes and all memory events
were zero. The same native invocation remained active.

At 05:48:46 UTC stock reached 94.8 percent. A stable manifest matched all
832 original SDK receipts, for 570 current and 262 retired references.
Provider IDs were distinct and every size and SHA-256 matched its local
receipt. There were 6118 staged records holding 805289985 bytes. Both
pending counts were zero at the snapshot. The ledger reached 8082423808
bytes over 1927 attempts and peak memory reached 1004220416 bytes with
all memory events zero. This check made no provider requests. The final
publication and cold read remain pending. The manifest SHA-256 was
`bd08fd34e6037b48a4cdab35eedee063131f49605df76e79c68426dad40402e4`.

At 06:07:08 UTC Transmission displayed 100.0 percent. The actor remained
active with 922 source references, 6122 staged records and zero pending
markers at the sample. The ledger recorded 9080668160 bytes over 2165
attempts. Peak memory was 1008340992 bytes with all events zero. The
completion callback, final publication and cold read were still pending.

At 06:08:02 UTC the same invocation logged the completion callback with 925
source references and 6101 staged records. At 06:20:32 UTC those counts
still matched and both pending marker counts were zero. The job was pending
verification with zero attempts recorded, zero sealed entries and no final.
The ledger advanced to 11081351168 bytes over 2642 attempts. Peak memory was
1020874752 bytes and all memory events stayed zero.

At 06:24:46 UTC the job reached `verified`. Its single durable entry matched
the reviewed size of 3221225435 bytes and expected SHA-256, with one
namespace seal. All 925 source references and 6101 records remained, neither
pending marker was present, and no final intent was recorded. The ledger
held 11752439808 bytes over 2804 operations. Peak memory was 1026031616
bytes with all events zero. Publication and independent readback are pending.

At 06:41:10 UTC the owner recorded the final publication intent and one
SDK version-3 pending upload. At 06:42:23 UTC the intent matched the
reviewed path, size and digest. The SDK marker matched the exact scope,
path and publication owner. Its source digest had yet to be recorded and
the multipart response was still unconfirmed. The ledger reserved the
final and continued source reads, reaching 17662214107 bytes over 3446
operations. All 925 source references and 6101 staged records remained.
Peak memory was 1038610432 bytes with zero events. The owner and observer
were active, and the production read-only service still had PID 2123201
and zero restarts.

At 08:02:20 UTC the same owner had a verified final and a complete job. A
separate read-only review finished after more than 43 minutes. It proved
the 3221225435-byte final at provider ID 1526547846 and all 925 original
sources, totaling 3879731200 source bytes. The local checkpoint audit
matched all 926 upload receipts to the verified plan, including the final
owner, and confirmed zero staged records or pending uploads. The final
SHA-256 was `68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
The plan SHA-256 was
`5f0fd241017b9c29fef3a616e88c85e056797d8385f7d0a089023165127677ea`.
At 08:05:23 UTC the cold read was in progress, with 30750637969 reserved
bytes over 6168 attempts and peak memory of 1048625152 bytes. The controller
and observer remained active. Full cold SHA-256, EROFS and terminal quota
acceptance are pending.

At 08:42:47 UTC the original stock process had read 2012217344 of
3221225435 cold kernel bytes, measured from its open file offset. Its
offset at 08:36:10 UTC was 1997537280 bytes. The cold owner and the
observer remained active. The ledger recorded 32270024593 bytes and
7617 operations at 08:42:27 UTC. This interval shows slower progress;
its cause and the whole-file hash remain unconfirmed. The production
read-only unit retained PID 2123201 and zero restarts.

#### Native 3 GiB publication and cold read passed

The original stock test completed in 21396.45s. It cold-read all
3221225435 bytes with the same SHA-256, verified three ranges, and returned
`EROFS` on a write attempt. Provider object 1526547846 and the original
925 sources remained present. The terminal quota check matched an increase
of 7100956635 used bytes, the exact sum of the final and its sources.

The same actor and its observer exited, with both cgroups and the test
mount absent. The actor used one vCPU with a 2 GiB ceiling and zero swap,
recording a peak of 1048625152 bytes and zero memory events. The independent
terminal audit matched all 926 original receipts, zero pending markers and
the stopped ledger of 33500004204 of 64000000000 bytes over 8790 attempts.
The ledger SHA-256 is
`54c057cfbb26816c136dc1ca6f3b56a9596c0d163ab62537cd6550bb32e4e4e3`.
The audit SHA-256 is
`b3b8da4f19e2a1059710106ec4ebc981a9e9b6504b58825b57bf905a81d97005`.
The working read-only service still had PID 2123201 and zero restarts.
The publication action is consumed. Source cleanup requires its own
review of that stopped ledger and the exact 925 targets.

#### Admission budget for the retained 3 GiB cleanup

For the reviewed final and 925 sources, the automatic GC worker's two
whole-list proofs and per-file check require at least three final reads
and two reads of every source. Automatic purge requires three more
final reads for planning, execution and completion. A full cold kernel
read and separate ordinary rclone read add two more final reads. The
payload floor before retries is therefore eight times 3221225435 bytes
plus twice 3879731200 bytes, totaling 33529265880 bytes.

At 08:19:33 UTC the original actor had already reserved 31467863953 bytes
while its first full cold read was in progress. Adding the cleanup floor
gives 64997129833 bytes even before the rest of that read. The original
actor continues under its sealed 64 GB limit. It must finish and record
the exact stopped ledger before a separate cleanup action can be sealed.

The stopped ledger makes the combined minimum 67029270084 bytes. An
ordinary reader with a one-byte overrun guard adds one more reserved byte.
This estimate precedes any extra GET retries. The original action made
zero GC and purge calls.

For a stopped queue-bound sandbox, `increase-transfer-limit` performs
the reviewed local increase with the same namespace and ledger locks
used by the mount. Supply the original absolute state and queue paths
and review the exact ledger bytes first. The command accepts no provider
credential or mount flags. It leaves the counters and all policy and
receipt records intact, and refuses while an incomplete policy rotation
holds its fence.

```sh
ledger_sha=$(sha256sum "$state/transfer-budget.json" | cut -d ' ' -f1)
sberdisk-chunkfuse -action=increase-transfer-limit -backend=sberdisk -multi \
  -state="$state" -completion-queue="$queue" -sandbox-root="$scope" \
  -max-live-file-bytes=3221225472 -transfer-ledger-sha256="$ledger_sha" \
  -new-transfer-limit-bytes=80000000000 -approve-transfer-limit-increase
```

Reopen with the reviewed `-max-live-transfer-bytes` value and the
corresponding ordinary file profile. A stale ledger hash or a downgrade
is refused. The command updates the ceiling only.

The actual CLI passed 16 race repetitions in 4.465 s and adjacent
rotation and live-config race tests in 32.587 s, plus vet. On the VPS,
eight repetitions passed under systemd in 2.505 s with 25% of one CPU,
512 MiB RAM, no swap, private networking and no access to credentials.
Peak cgroup memory was 24,547,328 bytes with zero OOM events. The fixture
raised 64 GB to 80 GB while preserving 33,500,004,204 reserved bytes and
8,790 attempted operations. It also checked refusal for stale review,
wrong profile, wrong queue identity, held lock and unfinished rotation.
The first local run failed because the test tried to create an existing
fixture; the corrected run retained that failure's log. Neither run
updated the live ledger. The existing production mount PID stayed
2123201 with zero restarts.

The explicit ordinary file profile above 1 GiB supports a reviewed
cumulative ceiling up to 96 GB. The default CLI allowance is 500 MB;
profiles at or below 1 GiB retain a maximum of 64 GB. A local maintenance
handle opens the original ledger under the same kernel lock without a
provider client. It raises a reviewed limit only after matching the
exact old ledger SHA-256, with reserved bytes and operations preserved.
Policy rotation can preserve an existing large ceiling. Raising it above
64 GB requires a separate ledger review. No ceiling change was applied
to the native actor at this checkpoint.

The focused Linux configuration and rotation tests passed 16 repetitions
in 60.158s. Focused FUSE, lifecycle rotation and acknowledged-block
recovery passed in 92.668s, with vet and CLI build. A corrected ledger
assertion then passed 32 repetitions in 1.535s, and the complete ChunkFS
race suite passed in 179.791s with vet and zero memory events. The first
test expected an invalid-state error for a stale ledger hash. The existing
busy error is the contract, and the corrected test checks the unchanged
ledger ceiling after refusal. Windows continues to exclude the Linux
exclusive ledger lock.

The sealed `5be78aa` race binary passed eight more ledger checks on the
target VPS. The systemd run took 1.621s with a quarter of one vCPU, a
512 MiB ceiling and zero swap. The cgroup recorded 18374656 peak bytes
and zero memory events. The test received no provider credentials and
used only synthetic local state. The production read-only unit still
had PID 2123201 and zero restarts. The terminal log SHA-256 is
`e0f7a69716188b7dd1b56bb382dad1a02a13313534e79d75589be0a60c55ee94`.

#### Separate cleanup owner for the 925 retained sources

The exact target review binds all 925 original paths, provider IDs,
sizes and digests, the protected final and the original 975-entry
terminal inventory. Its SHA-256 is
`18aa0b7166b745b5eab03411bd046466c58fee0cfb7725d9a44af647aa5ca5f0`.
It covers at most 925 soft-deletes and 925 address-specific purges,
with zero new uploads and no replay after an uncertain request.

The first live controller stopped before any ledger or provider action
when a systemd bind made the test mountpoint appear occupied. A separate
attempt raised the local ceiling to 80 GB, preserving 33500004204 bytes
and 8790 attempts. Its owner then refused the group-readable purge policy
before SDK initialization. Both failed invocations and the successful
local budget change are retained. The increased ledger SHA-256 is
`7223bdc10e046df517023779ebeebb7751f4417c9f4a25112178e142f92aa54b`.

A fresh network-isolated service validated the same mount topology,
loaded both private `0400` policies through the actual owner CLI and
matched all original evidence with the increased ledger. The owner CLI
was given a missing credential path for this preflight. The service
verified the separate read-only credential bind without reading its
contents. The report SHA-256 is
`976622c395808b1b626750ec379a1674b273c436eef13a89ad6cac8d2376bcf9`.

The separate owner started as invocation `83e75553835d441680afaa3bb0bf546e`
with the audited `5be78aa` binary. Its action SHA-256 is
`1d7fb72bd29cf49210d2f04fa4d8a9a3659e1f9543579b1e789fc7ae44c89c4a`.
At 10:12:39 UTC it had mounted its test namespace and reserved 34120793964
of 80000000000 bytes over 8868 operations. No GC or purge transaction
existed yet, and no SDK upload was pending. Peak memory was 29683712
bytes with zero events. The working read-only service still had PID
2123201 and zero restarts. Cleanup, quota return and the two final
readbacks are pending.

A separate local audit service is waiting for that exact owner to exit.
It has no network access or credential access. Before the exit it bound
the running process, boot and trusted systemd start to the root-owned
controller output descriptor. After exit it checks the exact GC and
purge transactions, SDK receipts, quota observations, protected final,
original state and cumulative ledger. Its invocation is
`39f8fc6cd3404ccd842e9e76abe90bad`. At 10:35:21 UTC the cleanup owner was
still reading proofs, with 37979553607 reserved bytes across 9481 operations
and no GC or purge transaction. The independent ordinary reader requires
a successful terminal audit and an exact separate read reservation.

#### Mounted cleanup stopped before the next source intent

The R4 controller entered the effects phase at 11:38:15 UTC and stopped
at 13:33:17 UTC with `cause=delete_window`. It had confirmed 911 of the
925 original soft-deletes. The terminal transaction was blocked with
14 unattempted references and no uncertain attempt, no Volume GC key,
no pending SDK upload and no purge transaction. The original controller
and its full-completion auditor both exited nonzero. The mount and
cgroup were absent, peak memory was 47288320 bytes and memory events
were zero. The production read-only service still had PID 2123201
and zero restarts.

An independent local inspection reconciled the retained final, every
original source, remaining references, fence and cumulative ledger.
It also recovered the exact admitted canonical plan, SHA-256
`341f6e2af1b70b40aeeb311c41682373eca7a84c8428fca3638e5ee182835dab`.
The local proof SHA-256 is
`62c5a2cb2322044f5c270729942d1c7e3f8dfee19dab00296f180a9f3d5d3c76`.
At the original stop the ledger recorded 51139952381 of 80000000000
bytes over 13656 operations. The inspection sent zero provider requests.

A separate `2d5d605` GET-only review started at 13:34:10 UTC as
invocation `13081f02de2a4af7922e1dae673810bc`, with one quarter vCPU,
256 MiB RAM, zero swap and no FUSE device. It finished at 14:10:53 UTC
and verified all 911 Trash IDs, all 14 active sources and the full
3221225435-byte protected final. It sent zero provider mutations.
The transaction stayed blocked and the state, queue and SDK journal
matched byte for byte with the transfer ledger excluded. Peak memory
was 38854656 bytes with zero memory events. The review owner exited
and the cgroup and mount were absent. The independent terminal audit
has SHA-256
`47f03180387bf7407cc4dfc07077cf35e2d0ec38b98effb10d337fe7b90cbdb7`.
The original stopped invocation and its separate full-completion audit
remain terminal.

The review read one final and 58720256 source bytes. Its ledger reached
54419898072 of 80000000000 bytes in 14101 operations. Clean-prefix GET
recovery needs one more full final read. Resuming scoped GC needs two
final reads and proof of the 14 remaining sources. Large mounted purge
needs three final reads across its phases. The cold FUSE and ordinary
rclone readbacks add two final reads and the rclone one-byte guard.
The resulting lower bound is 80248421809 cumulative bytes before retries.

A separate network-disabled invocation `c337f13ab3db4921b0d3372afbe835fc`
checked the review ledger SHA-256 and raised its ceiling to 90000000000
bytes. The spent bytes, operation count and non-ledger evidence stayed
byte-exact. The new ledger SHA-256 is
`a7797b7a9959526c4df9b0e66595925f81b9e2360de9851b259b80bc4fa4bc5e`,
leaving 9751578191 bytes above the lower bound. The original 911
confirmations still count against the same GC plan.

GET-only recovery started separately as invocation
`cc5d6f3634a1425bbaf5b2d376b0da1c`, under the same quarter-vCPU and
256 MiB limits with zero swap. It uses the original plan SHA-256 and
the updated ledger, with no FUSE device or provider mutation flags.
It finished at 17:31:16 UTC after hashing the full final. The selected
transaction changed only from blocked to recovered. All 911 source
confirmations were preserved and the preceding GET audit still accounts
for the 14 untouched sources. Recovery recorded 57641123507 bytes in
14489 operations, a 19034112-byte memory peak and zero memory events.

The first local terminal auditor rejected a different collation order
for the same 1851 path and hash rows. The retry used a separate
network-disabled invocation `612618f13b8a4365b4bb3d68abbcc48c`, retained
the exact original inventory bytes, and verified every current path
and hash in canonical order. Its SHA-256 is
`e0b40e024e6d70e540832e1c2b5dd76fddd317e69b50c1cf27ad871a0b181020`.
The original recovery was executed once.

A separate startup controller sealed the exact 14 untouched source
IDs, SHA-256 values and 58720256 bytes from the recovered transaction.
The early offline runs exposed a hidden-path permission error and a
group-readable policy copy. An empty namespace-local tmpfs and
owner-only mode 0400 let the unchanged policy pass the isolated CLI
parser. The first dispatched controller
`545003a237a4473ebe89dd3d763d6296` then stopped before launching its
FUSE owner. A systemd bind of the mountpoint itself was reported as an
ext4 mount. The recovered transaction and ledger kept their exact
hashes, and the empty report confirmed no owner launch. The stopped
controller and its audit are retained.

A fresh controller `3a6fdfcfecce48f39321572f5d7f55b7` passed an offline
admission and was dispatched with the disposable volume's parent
writable inside its private mount namespace. Its action SHA-256 is
`aa2710edf3956addcd5abb1efe986b87af6fbe25c88a3ba49d7a7f37d1ccedb3`.
It uses the same recovered transaction and source list, with one vCPU,
2 GiB and zero swap. The controller admits up to 14 address-specific
soft-deletes and has no purge policy or client upload workload.

The fresh controller completed at 18:07:04 UTC. It verified the full
final twice and the 14 remaining sources, then confirmed exactly 14
new soft-deletes. Independent local audit
`571a62bdd12e575e1edc10f9fabe618dca5db0fa26989542200cb63c89647b04`
matched all 925 confirmations, 14 new exact Trash receipts and original
final ID 1526547846. The cumulative ledger reached 64142294633 of
90000000000 bytes over 15333 operations. The owner exited, the mount
and cgroup were absent, and the 37826560-byte memory peak had zero
memory events. The live production read-only service still had PID
2123201 and zero restarts.

#### Independent phase limits for large mounted purge

The explicit large owned purge policy now gives planning and proof,
serial effects, and terminal final and quota observation separate
two-hour windows within the owner's context. A parent shutdown or
startup deadline still limits every phase. With less than five minutes
left in the effects window, the worker stops before recording the
next purge intent. It keeps the fence and existing receipts for
explicit GET-only recovery. Manual purge and the legacy mounted policy
keep their existing phase scheduling.

The loopback TLS race regression forced the effects window to close
before the first intent. It observed zero POSTs and a retained fence.
GET-only recovery preserved that count. The explicit recovered startup
then confirmed both original IDs once and measured 8192 bytes of quota
return. The test recorded strictly advancing proof, effect and result
deadlines and matched the protected final. The new case took 1.73s.
The focused suite passed in 28.530s with vet and CLI build, one CPU,
2 GiB and zero memory events. The full offline regression for
`f561b07` passed in a fresh Docker container after the earlier
`2d5d605` regression container exited with code 255 during the Docker
Desktop interruption.

The separate mounted purge started as invocation
`ad780a7812a24cc8a6dc47191e264963` at 18:10 UTC. Its independently
verified opening inventory binds the completed GC transaction, exact
925 source IDs and 3879731200 bytes, and the original protected final.
The plan SHA-256 is
`dbdd6bfbe25d1d45d5945ac77b3d5b1a44eed38f2f976d2c46301dcee297932b`.
The isolated runtime uses one vCPU, 2 GiB and zero swap. A separate
network-disabled auditor waits for the same invocation to finish and
will reconcile quota and both purge receipts per source. The next
one-use services are already waiting. An accepted purge audit admits
a nil-writer cold FUSE read of the entire final and the `EROFS` check.
Only that invocation's successful terminal evidence admits one normal
rclone `copyto`, bracketed by original ID and size listings. Its offline
reservation adds 3221225436 bytes and three operations to the same
90 GB ledger. A synthetic ledger at that ceiling accepted the exact
reservation once and rejected reapplying the old SHA-256. A failed
proof stops the dependent service before it sends provider requests.

The owner now logs planning, verification, execution and the terminal
proof for the large purge policy. The execution marker follows the
durable transaction write. Confirmation counts appear for the first new
effect, each multiple of 32 and the last source. Each count follows its
own persisted receipt. The messages contain aggregate quantities.

The focused Linux/amd64 race suite passed in 37.601s, with vet and CLI
build, on one vCPU with a 2 GiB limit and zero memory events. The window
test asserts that a stop before the first effect emits zero confirmation
markers, and explicit GET recovery and resumed execution produce the
ordered progress events. The 925-source actor used the earlier `f561b07`
binary.

#### Native purge stopped at the effects-window boundary

The original invocation reached execution at 18:42:12 UTC and stopped
before the next source intent at 20:37:18 UTC. The local terminal audit
matched 632 confirmed sources (2650800128 bytes) against both of their
durable SDK receipts. There are 293 untouched IDs (1228931072 bytes),
zero unknown effects and zero pending SDK records. The scoped transaction
stayed blocked with its fence intact. The original source-GC evidence
and protected final record matched their opening hashes. The cumulative
ledger closed at 70593134111 of 90000000000 bytes and 17405 operations.
The test mount and cgroup were absent, peak memory was 43786240 bytes,
and the cgroup recorded zero memory events. The production read-only
service kept its PID and restart count.

The quota audit and both dependent readbacks stopped at the failed
invocation's gate. They did not dispatch any provider requests. The
recovery plan was extracted from the sealed transaction. Its canonical
SHA-256 is `974776a7ee5df512195c313bc8b49957f5158d3f1c81cd8a415a203c43aa5cd1`.
The first unmounted GET recovery refused the group-readable plan before
any metered request. Both the transaction and ledger kept their hashes.
A fresh invocation `05fd3078366e45318b7be6cc2031fd6e` reads an otherwise
identical mode-0600 plan, with the original SDK journal mounted read-only,
no writer or FUSE device, one vCPU, 256 MiB and zero swap. It has started
provider checks. An isolated local auditor will accept only a recovered
transaction with exactly the same 632 confirmed sources, no new receipts,
and the same preserved evidence outside the transaction and ledger.

The GET-only recovery ended at 05:15:11 UTC on December 5. The
independent audit verified the entire 3221225435-byte final, retained
all 632 original confirmations and found no unknown effects. Only
the purge transaction and transfer ledger changed. The restored
transaction is `recovered`; cumulative spend is 73814359546 of
90000000000 bytes in 17808 operations. The 16388096-byte memory peak
had zero memory events. Audit SHA-256 is
`ec1ca1e99b8a2150df89fd163a39553bfe80c7ca9cd8613aa9dd0c787649c464`.

Separate invocation `67016c8cdbd545448790be192c0a5484` passed the
offline admission check and started with the recovered startup flag
under the original scoped policy. Its action SHA-256 is
`2eae147a2c449f26ed891f44d6a77a053dd39730eea10e46c3bb64420c995026`.
It admits only the 293 untouched IDs and retains all original receipts
and the final. This invocation uses one vCPU, 2 GiB and zero swap.
An independent audit of that invocation gates the full cold FUSE read
and EROFS check, followed by one ordinary rclone read and the aggregate
chain audit. The original controller and its dependent failures remain
recorded.

The same `f561b07` owner passed a separate network-disabled VPS FUSE
probe in invocation `d070e0ade7c04312b41b1d84760efcb4`. Under a quarter
vCPU and 256 MiB with zero swap, it fsynced two disjoint writes to a sparse
8195-byte file, unmounted, then matched the full SHA-256 and `EROFS` after
a cold read-only mount. Both owners exited and the mount was absent.
The cgroup recorded 5771264 bytes at peak and zero memory events. Two
earlier probe harness invocations failed before mounting because their
ordinary namespace did not point at the new private queue. All three
invocations hid the live state and credentials. Production kept the
same PID and restart count.

## 2026-11-24 — 512 MiB source GC: eight bounded offline passes

The 172-source 512 MiB plan's control path now has an independent
`TestGCExecution172SourcesEightBoundedOfflinePasses` regression.
With deterministic small source blocks the GC passes
24,24,24,24,24,24,24,4, cold-reopens the owner between passes
and proves the protected final unchanged. An HTTP 502 during
fifth-pass metadata preflight leaves the 96-source receipt
byte-identical, no new DELETE and the fence active; a subsequent
resume completes safely. SHA and no-replay postconditions pass
with the race detector. The retained actual 512 MiB provider
plan at `dist/fresh512-172-source-gc-review/canonical-plan.json`
is locally SHA-anchored as
`73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb`.
It binds 172 original 2 MiB objects (360710144 bytes) and one
536870875-byte protected final, with `MutationAuthorized=false`.
The full `TestGCExecution` race suite, vet and 122 Python
tests also passed. This verifies lifecycle behavior only:
the actual 512 MiB cloud deletion/quota review has not run.

## Upload visibility lookup after multipart acknowledgement

The SDK stops the upload visibility lookup at the matching basename.
Previously it read the entire parent listing before returning a match.
The regression reproduced an unrelated later-page HTTP error after the
target was visible on page one or two. The new lookup leaves the exact
path, file size and owned receipt checks in place, and keeps the pending
marker when the visibility proof fails. The original pre-POST lookup
and removal proofs still use their existing full checks. Diagnosis now
distinguishes a visibility polling limit and classified transport errors.

SDK race passed in 31.017s, ChunkFS race in 46.076s and the focused Linux
FUSE race in 193.883s. The sealed `5d1cf79` Linux run subsequently passed
the full root, rclone and ChunkFUSE race suites, vet and the CLI build in
1026.94s, with 434 named ChunkFUSE passes and 83 gated skips. The real 4 KiB canary
used a fresh scoped folder and a native Docker volume. Four scoped POSTs,
normal TLS, the original owned receipt, independent ID and full-byte
readback, and zero pending markers passed in 34.98s. The runtime exited
without OOM and discarded its temporary credential. Multipage behavior
was tested offline. The prior 1 GiB interruption did not identify the
underlying visibility error and still requires fresh end-to-end acceptance.

The 4 MiB-block, 192 MiB-staging 1 GiB profile now lives in the
ChunkFUSE test source. It uses 196 MiB aggregate staging and the
existing 24 GB live ledger ceiling. The offline and real variants
have separate opt-in flags. The Linux test binary and vet passed.
The real test skips by default and requires scoped write approval.
The native ext4-volume end-to-end trial passed in 2546.61s including
build and vet. Stock Transmission completed, the final contained all
1073741787 bytes, and the independent plan proved 577 retained sources
and the full final SHA. Three cold kernel reads and `EROFS` passed. Peak
sampled namespace usage was 204029952 bytes. The cgroup recorded a peak
of 2147733504 bytes under a nominal 2 GiB ceiling and zero OOM events.
This leaves memory headroom and uninterrupted live 1 GiB acceptance open.

`scripts/monitor_live_1gib_4mib.py --action <action.json>` now recognizes
the fresh visibility-fixed profile as well as the historical failed
profile. It binds the source archive, tracked fixture, binaries and
runtime settings to the correct profile and verifies the nonce across
the evidence directory, container, native volume and cloud scope. The
monitor reported the new run as `IN_PROGRESS` and the saved earlier
run as `FAILED` using actual Docker and snapshot evidence. All 147
Python script tests passed.

For the fresh profile, terminal acceptance also matches the retained
GET-only plan to its log digest, the final and source manifest entries,
every exact SDK upload receipt, and the publication ledger. A changed
final owner receipt or a missing retired source reference prevents
acceptance. These checks passed in the 148-test Python suite and use
the same provenance fields observed in the accepted real multifile run.

## 2026-11-23 — bounded one-pass Trash audit for real 384 MiB fixture

The two-file, 106-source real GC was interrupted at 48
confirmed soft-deletes. The newly implemented GET-only
inspection groups the 48 original cloud IDs into one strict
64-object batch, validates each pre-delete receipt and tests
the original active parents twice around **one** complete
Trash listing. On a deterministic 48-object model with
two parent directories and two Trash pages, this is six
directory GETs total, not 48 independent Trash searches.
The code refuses pagination drift, wrong IDs, changed sizes,
missing ownership, restored objects and HTTP 502.
See `docs/GC_INTERRUPTED_GET_ONLY_REVIEW.md`.

This improves the planned live diagnostic's cost and
consistency but does not grant authority to replay or purge:
real-provider GET-only verification remains outstanding.

## 2026-11-23 — new read-only provider gate for blocked 48/106 GC

The production CLI now supports
`-action=review-interrupted-completion-gc` using the original
SHA-bound dry-run plan, private state/queue/journal and the retained
cumulative transfer ledger. The action cannot obtain an SDK writer;
all deletion/cleanup/purge/upload approvals are forbidden. It must
prove both 384 MiB-tier finals in full, all 58 remaining sources by
exact ID/size/SHA, and all 48 already confirmed originals in Trash
via their own durable SDK pre-delete receipts. It checks transaction,
fence and manifest bytes again afterward. All cloud operations are
GET-only and the command never authorizes resume.

The actual offline CLI, 11 focused race regressions, general
GC-plan/execution race suites and vet all passed. See
`docs/GC_INTERRUPTED_GET_ONLY_REVIEW.md` for exact one-use live
review parameters. The cloud read-only review remains outstanding;
no new provider request was sent by this feature build.

## 2026-11-23 — retained 48/106 GC: exact SDK and manifest parity

Following the partial real-provider two-file cleanup and HTTP 502,
an independent no-provider-call audit rechecked the preserved
SDK journal: 106 v1 source upload receipts, two v2 final
upload ownership receipts and 48 v1 soft-delete intents. Each
receipt is matched to its SHA-256 domain-separated path, original
provider object ID and exact bytes. No unresolved SDK operation,
unexpected deletion marker or missing ownership claim was found.

The retained version-4 FUSE manifests contain the same exact
source state as the two committed GC passes: alpha has
`Pruning=true, GCDone=true` and no source references; beta has
`Pruning=true, GCDone=false` with all 58 unconfirmed original
keys and SHA-256 digests, no other sources and no pending writes.
The original protected final metadata remains unchanged.
The independent auditor returns `BLOCKED_REVIEW_REQUIRED`,
not `ACCEPTED`. Full script suite 117 PASS, including
17 additional negative ownership/manifest cases. Live GET-only
observation of active IDs and Trash is still the next gate.

## 2026-11-23 — two-file 384 MiB source-GC partial real run

A separately approved scoped actor soft-deleted exactly 24+24=48 of
106 source objects, with both protected finals excluded from deletion.
The next pass stopped on `CHUNKFS_PROVIDER_FAILURE http=502 uncertain=true
stage=metadata cause=http`. The durable transaction retained `Phase=blocked`,
48 confirmed receipts, no third-pass source attempt, and `gc-active.json`.
The controller's original `passed=false` result is preserved, with the
third-pass failure at `soft-delete-pass-3`; no purge was executed.

A new local, no-provider-call script checks this exact interrupted evidence:

```text
python scripts/audit_interrupted_multifile_gc.py --run dist/fresh384-106-source-gc-live --expected-plan-sha256 3633b22b2f1421bf3dd58a01fab670bf18761eed9f4fc2715f1fd3a8ca7b2018
```

The SHA-anchored audit passed: 106 protected source IDs, two final
IDs/SHA, 48 locally confirmed, 58 remaining unconfirmed, no attempts
added after pass 2, and a held GC fence. Twelve hermetic unit tests
also passed. This does not prove Trash state, permanent purge, quota
reclamation or permission to retry. Recovery requires a new exact
GET-only provider state review before any new soft-delete request.

## 4 MiB-block live GiB visibility failure

The sealed reduced-staging actor stopped at 67.9% with Transmission
write EIO. After successful multipart response validation the first
owner error reported uncertain `stage=visibility cause=metadata`
and no HTTP status. The stock test took 9317.63s. The controller
exited after 9333.05s with helpers terminal, mount absent and the
temporary credential discarded. Peak memory was 373854208 bytes,
with no OOM events.

The retained manifest has 175 current and 69 retired references,
one pending block 61 and no final. The SDK and Volume pending hashes
match for the exact 4194304-byte rewrite. An offline audit verified
all 244 original SDK receipts and the SHA-256 of 2048 staging records
totaling 184974481 bytes. Eighteen records belong to the pending block,
which has a committed predecessor. The ledger remains at
4940890112/24000000000 bytes over 1178 attempts. The original failed
runtime and its evidence are retained for independent read-only review.

An independent normal-TLS observer read the exact predecessor and
applied all 18 staged records to reconstruct the intended 4 MiB SHA-256.
Four provider observations matched the pending generation's ID, size
and full digest. The observer passed in 106.88s with a separate 25165824
byte reservation. The full original volume and ledger matched, and no
POST was sent. Both pending markers were retained.

A separate nil-writer CLI recovered the Volume intent on a native Docker
clone in 50.31s. Both kernel 32 KiB ranges matched the acknowledged bytes
and writes returned EROFS. The original predecessor moved to the retired
set, leaving 175 current and 70 retired references. The clone released
exactly 18 staging records and preserved the SDK pending marker. One
4 MiB read advanced the clone's ledger to 4945084416/24000000000 bytes
over 1179 attempts. The original stayed byte-identical. Both observers
exited without OOM and discarded temporary credentials.

## 2026-11-23 — complete independent 384 MiB real multifile acceptance

The sealed v148 real-provider `TestLargeOrdinaryMultifileStockRealProvider`
finished **PASS** (`exit=0`) in 3864.86s test time and 3872.5s
controller time. Normal stock Transmission triggered the callback;
the owner automatically published both original-file paths:
`files/large-bundle/alpha.bin` (167,772,123 bytes) and
`files/large-bundle/nested/beta.bin` (234,881,077 bytes).
The sealed stock test verified each entire final SHA-256, reviewed
106 exact 2 MiB source objects and read **six cold FUSE ranges**
with EROFS. Independent quota accounting saw a provider-used
increase of 624,951,312 bytes, exactly the two finals plus
106 × 2,097,152 source bytes. The scoped ledger stayed within
12,000,000,000 bytes (2,541,944,880 reserved / 970 ops).
The retained controller verified no pending journal markers,
108 owned receipts, clean unmount and helpers, OOM=false and
temporary-credential disposal. Peak cgroup memory was
362,409,984 bytes (2 GiB limit); sampled staging state was
203,427,840 bytes. Original retained evidence:
`dist/fresh384-multifile-live-20261123-1d1a018923e34d00`.

A second read-only acceptance audit independently binds the
106 reviewed sources and 2 final objects to their exact
SDK `pathDigest-fileId.upload-owned` receipts, matching
object SHA, ID, length and original scoped path. The SDK's
domain-separated path digest is **not** the same encoding as
the GC review's `PathDigest`: neither is substituted for the
other. The reviewed `snapshot/review.json` is a **dry-run**
(`MutationAuthorized=false`); it cannot authorize any
source deletion. The auditor also checks terminal clean state
and stock full-SHA/cold/quota pass markers. It makes no network
calls or mutations.

## 2026-11-23 — 1 GiB stock FUSE with 4 MiB blocks: OFFLINE PASS

A separate offline Linux test used 4,194,304-byte blocks on an
ordinary **1,073,741,787-byte** file. The stock Transmission
callback, automatic final, independent whole-file SHA, 587 owned
source objects and three cold FUSE reads all passed.
Test time **2730.60s**, container exited 0 without OOM.
The test reported 2,147,729,408 bytes peak memory against a
2,147,483,648-byte cgroup ceiling (a nominal 245,760-byte
overshoot). Resource headroom therefore remains an open
production consideration even though the test did not OOM.
The offline result did **not** touch SberDisk and cannot be used
as a real 1 GiB provider acceptance. Retained evidence:
`dist/ordinary-1gib-4mib-offline`.

The offline/real combined evidence auditor rejects mutated
IDs/hashes, incorrect quota, changed bounds and false cold
PASS. All 76 Python script tests PASS.
Run `python scripts/audit_completed_large_tiers.py
--live dist/fresh384-multifile-live-20261123-1d1a018923e34d00
--offline dist/ordinary-1gib-4mib-offline` locally.

## 2026-11-23 — uninterrupted 512 MiB Transmission on real SberDisk

The sealed `98020da` test passed from a fresh scope in 4192.95s including
setup and shutdown. Stock Transmission sent its normal completion callback.
The owner published all 536870875 bytes with manifest version 4 and 1977
staged records at the callback. Independent GET verified the final ID and
full SHA-256 and all 172 source IDs, sizes and digests. Three cold kernel
FUSE ranges and EROFS passed. The helper processes terminated, the mount
was absent, and the runtime exited without OOM and discarded its temporary
credential.

The cumulative ledger reached 3818550999 of 12000000000 bytes in 1534
operations. Peak cgroup memory was 374329344 bytes and peak sampled
namespace allocation was 203866112 bytes with a 192 MiB file staging cap.
The provider used-quota increase was 897581019 bytes, matching the final
and 360710144 bytes of retained sources. This run leaves those sources
available for a separate cleanup review. The uninterrupted 1 GiB tier
and sustained concurrent live workload remain open.

## 2026-11-23 — offline rotation review of the earlier interrupted 512 MiB scope

A no-credential, no-network plan-only CLI on a separate clone of the
failed v145 namespace produced a valid review for quarantined block
126: original generation `5416`, next distinct generation `5417`.
The first custom checker incorrectly compared the raw byte SHA-256
of `manifest.json` to the canonical Go typed-manifest hash,
resulting in its own retained FAIL despite CLI success.
The independent corrected verifier PASS checked the correct
distinct contracts, exact original tree/marker/budget/queue
identities, old pending SHA, new-generation name and unchanged
source+clone manifests. It neither applied the plan nor attempted
a cloud PUT. Evidence:
`dist/fresh512-offline-pending-rotation-plan-20261122-c5dfb859c2794f53/`
(`plan.json`, `result.json` and `independent-review.json`).

A *new*, independently bounded 512 MiB-minus-37-byte live stock
Transmission test was started after full Linux SDK/ChunkFS race
acceptance of the fresh-TLS mitigation, using the newly pinned
`98020dae73e85f1a38e20684ea49e35643aeb2b0` owner and
Go test helper, isolated scope
`/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b`, a
new Docker volume, 12 GB cumulative transfer limit and 2 GiB
memory. The original failed v145 actor is untouched and its
old non-replayable POST is **not** repeated. Initial monitor at
00:03:59 (+04:00) recorded 25.7% torrent progress, no OOM,
no SDK pending and zero receipts. The run subsequently passed as recorded
above. Evidence:
`dist/fresh512-fresh-tls-live-20261123-d6f4337d3a12499b/`.

## 2026-11-22 — retained real 512 MiB v145 interrupted multipart at 100%

A fresh isolated stock Transmission 512 MiB-minus-37-byte run
(`/_go_sberdisk_rwtest_v145large_3dcfc9c2f6e843c5`)
reached 100% displayed by Transmission but failed at final
write: `unexpected_eof` while awaiting a reused HTTPS
multipart POST's response headers; FUSE returned EIO,
Transmission reported `Couldn't save`, paused and exited.
No provider final existed in the saved manifest, so this
is explicitly **not** full stock or final SHA acceptance.
The original controller `passed=false` was preserved.

The retained source snapshot contains exactly 166 current
immutable blocks with 166 matching SHA/ID/size-owned upload
receipts, 1,997 staged records (201,211,904 bytes), one
quarantined `Pending` for block 126 with a matching full
2 MiB reconstructed SHA and SDK v2 marker. The source
manifest's final is nil. Completion job is registered with
zero attempts. Cumulative admission ledger still records
765,460,480 bytes / 12,000,000,000 and 365 attempts.
The failed controller exited without OOM, was unmounted,
discarded its temporary JWT and preserved a full snapshot.
`dist/audit_fresh512_failed_local_20261122.py`
independently verified *all* acknowledged local records,
their staged digests and deterministic test seed, and the
pending generation's full SHA. It only reads saved evidence.

A separate pinned SDK binary on a disposable container,
`dist/fresh512-uncertain-getonly-20261122`, passed a
sealed GET-only observation. The exact pending path was
`not_visible` in **four** independent parent GET listings,
while an existing source object was independently downloaded
and SHA-verified twice. The original pending marker and
quarantined object name remain untouched. This negative
visibility observation does **not** prove that an uncertain
POST can safely be replayed. No POST/DELETE, quarantine
release or original-volume mount occurred in this audit.

Root-cause mitigation (future binary only): the SDK's
dedicated upload HTTP transport now sets
`DisableKeepAlives=true` for both upload-session and multipart
POSTs. Every non-replayable POST starts from a fresh verified
TLS connection instead of a potentially stale reused idle
socket; response loss after dispatch is **still uncertain**
and no POST retry is introduced. A TLS loopback test proves
two actual fresh connections, normal read-only metadata
keep-alive and verified certificate chains. The pinned
failed stock binary was never changed during its run.

Next: full Linux regression/race, independent review and
bounded rotation **on a disposable clone** if needed;
new one-use live 512 MiB stock is a separate acceptance
gate. Never alter/erase the original failed actor.

## 2026-11-22 — exact published byte-range GET optimization, verified on provider

A cold 256 MiB final had previously been independently verified
with direct SDK GET and kernel FUSE. The failed 512-byte default
GNU `dd` smoke read had exposed a disproportionate number of
`ReadPublishedAt` calls. Before this change, each such call asked
the provider for the entire remaining object tail (HTTP Range
`bytes=offset-` or no Range when offset=0) and read only the
first requested bytes. A verified-TLS, one-use GET-only diagnostic
using the SDK's **exact** `DownloadURLRange` instead passed three
32 KiB reads: offset 0, midpoint and file tail, with deterministic
byte comparison and before/after object ID/size checks.
No cloud mutation, credentials remained private and were destroyed
with the diagnostic container. Evidence:
`dist/postpurge-direct-get-review-exact-v3-20261122/result.json`.

`SberDiskAdapter.ReadPublishedAt` now calls bounded exact
`DownloadURLRange` or `DownloadRange` for precisely `len(out)`
bytes after clipping to the known publication size. The original
SDK requires HTTP 206 and an exact `Content-Range` and rejects
200/full-body downgrades, missing or inconsistent range metadata.
The publication's original owned-receipt check and post-read
ID/revision pin are retained. Local TLS tests also cover the
signed-URL and ID-based variants, offset zero, the final tail
and an explicit 200 downgrade. Full Linux
`go test -count=1 ./pkg/chunkfs ./pkg/sberdisk`,
full Linux `go test -race -count=1 ./pkg/chunkfs ./pkg/sberdisk`
and `go vet` PASS. Additional Linux integration tests
`TestV110RealSDKHTTPSNamespaceMixedNetworkAdmissionAndFinalGC`
(loopback SDK) and `TestCompletionBindingKernelReadOnlyRestoresWithoutWorker`
(kernel FUSE) both PASS inside isolated, network-disabled Docker.

**Scope:** this is bounded network **byte** transfer, not
request coalescing. Each 512-byte direct-I/O read still incurs
its own metadata/GET/pin sequence. The concurrency/ownership
semantics were deliberately not weakened by unchecked caching.
The active 512 MiB stock torrent is pinned to its prior binary;
any verification of this new build on real kernel FUSE must be
separate and non-mutating until the stock acceptance concludes.

### Shared 32 KiB windows for small reads of an ordinary final

The later [bounded sequential publication windows](PUBLISHED_SEQUENTIAL_READS.md)
extend payload reuse to consecutive kernel-sized reads of files above
32 MiB, retaining a fresh provider/receipt check on every cache hit.
That separate report records its validation and live-throughput limits.

Small reads within one published window now share a 32 KiB range in the
namespace LRU. The cache counts both stored data and in-flight window
buffers against its existing capacity. Each hit checks the original
owned receipt and fresh provider ID and revision before returning bytes.
Window fills compare both provider timestamps around the bounded GET.
If both timestamps are absent or the window exceeds the remaining
transfer budget, the store reads the caller's exact range. A change to
either observed timestamp, including its first appearance, invalidates
the window and fails the read. Metadata lookups remain per read and enter the existing
network and transfer gates.

The verified-TLS loopback regression requested one 32 KiB provider
range for sixty-four 512-byte reads and admitted exactly 32768 bytes.
It also checked shared eviction, revision refusal and a 512-byte fallback
under a 4 KiB transfer budget.
Five final focused race runs passed in 4.633s. Full ChunkFS and SDK race
passed in 46.443s and 28.562s. The focused Linux FUSE/stock regression
passed in 168.323s, with vet and the CLI build.

The first real cold 512-byte-read trial matched all 32768 requested bytes
and EROFS, with clean unmount. The reads took 107.80s and bypassed the
cache, so the controller kept `passed=false`. A separate metered GET
observed a creation timestamp and no modification timestamp for this
published object. It confirmed the original identity and consumed one
metadata operation, ending at 3818584279/12000000000 bytes in 1665
operations. The first attempt to start that probe stopped before API
access because the Docker stdin flag came after the container name.
The corrected probe passed in 13.56s. The cache accepts either available
timestamp and compares both on every hit. Loopback exercises the real
metadata shape and rejects a newly populated modification timestamp.
Five focused race runs passed in 4.465s, the full ChunkFS race suite in
44.705s, and focused FUSE race in 5.810s. Vet and the CLI build passed.

On `41f1e6f`, the separate real cold FUSE run read 32 KiB of the same
512 MiB final through sixty-four 512-byte requests in 34.03s and reread
the last sector from another descriptor. It matched the previous digest,
recorded one 32768-byte window and 64 cache hits, and enforced EROFS.
The carried ledger increased by exactly 32768 bytes and ended at
3818617047/12000000000 bytes in 1732 operations. The 63.33s including
setup and shutdown preserved the original volume and all non-ledger
files. The mount was absent, the runtime exited without OOM and its
temporary credential was discarded. The result covers one read pattern
and the software continues to check provider metadata on hits.

The sealed `6b38490` archive passed full root, rclone and ChunkFUSE race,
vet and Linux build in 1070.41s, with 414 named FUSE passes and 81 opt-in
skips. The subsequent timestamp compatibility change has its own focused
race and real cold readback above.

The sealed `41f1e6f` binaries also passed the separate 384 MiB two-file
stock/FUSE offline trial in 408.35s. Independent plans proved all
402653200 bytes of both finals and 106 source objects, and six cold
ranges and EROFS passed. Peak sampled namespace allocation was
203583488 bytes and the runtime exited without OOM. The first controller
invocation stopped at flag parsing before the test. The corrected
invocation used a separate test volume.

## 2026-11-22 — composite acceptance of 69-source real purge and cold read-only final

The 256 MiB-minus-37-byte stock Transmission file (268,435,419 bytes)
remained published after exactly 69 owned 2 MiB source objects were
soft-deleted and permanently purged in bounded passes of 24, 24 and
21. The preserved terminal purge transaction has 69 `confirmed`
receipts, no `intent`, `QuotaObserved=true`, and an independently
verified SberDisk available-quota increase of **144,703,488 bytes**.
The purge plan is pinned to SHA-256
`7a058405c8dc8428ea195056a06412bd756d8e7d4e2e48eafa94b9f5206d0d52`.
Repeat GET-only recovery did not alter the completed transaction.
The purge controller's original `result.json` is correctly retained
as **`passed=false`**: its final three cold 32 KiB reads used GNU
`dd`'s implicit `bs=512`, and the first timed out after 60 seconds.

A separate isolated FUSE probe with the same pinned binary and
read-only clone of that exact post-purge volume reproduced the first
32 KiB timeout at 180 s with implicit 512 B reads. A captured
*disposable owner-only* Go SIGQUIT stack shows FUSE
`Volume.ReadAt` handling individual **512 B** reads, each entering
`ReadPublishedAt` and signed HTTPS GET. This exposed a meaningful
small-read amplification/performance issue, **not lost final data**.
Independent direct SDK GETs of offset 0, midpoint and end all passed.

A **fresh read-only kernel FUSE** probe using explicit `dd bs=32768`
on another isolated clone passed in **37.75 s**:
three deterministic 32 KiB range hashes matched at offsets
0 (7.86 s), 134,217,709 (1.27 s), and 268,402,651 (1.56 s).
It also proved `EROFS`, clean unmount, the original manifest's
byte identity, no replayed purge, no OOM and destroyed credentials.
Evidence is in
`dist/fresh256-postpurge-cold-bs32k-20261122-115e066cb7634cfa/result.json`.

The read-only local audit command now supports
`scripts/audit_purge_receipt_chain.py --gc <GC_DIR> --purge <PURGE_DIR> --cold <COLD_DIR>`.
It validates all three permanent-delete receipts, exact quota
recovery, the historical controller failure, exact original volume,
owner binary SHA, protected final identity and SHA-256 of each
independent deterministic cold range. Its real-evidence result
is **`combined_acceptance_passed=true`** while preserving
`historical_purge_controller_passed=false`. A bare original
purge result must still fail the standalone terminal gate.
The small 512 B FUSE read amplification remains an open performance
issue, and uninterrupted 512 MiB/1 GiB live Transmission tiers
remain separate release gates.

## 2026-11-25 — 3 GiB native ext4 comparison and interrupted publication

A separate network-disabled trial ran stock Transmission and
kernel FUSE with 4 MiB immutable blocks. It uses the sealed `83cb400`
source and test-only overrides for the 3 GiB ordinary ceiling, 6144
staging records and the opt-in extended read-only review. Its input
is the same 3221225435-byte virtual seed as the earlier 2 MiB trial.
The native volume carries its inputs, actual stock log and terminal
exit marker. The cgroup uses 2 vCPU and 2 GiB. The observed kernel
mount and Transmission reached 15.6 percent with no OOM events.

The earlier 2 MiB baseline recorded 2253 source objects and
29775364024 owner application bytes with 768 MiB staging. This run
kept that per-file staging limit to compare 4 MiB blocks by source
count, payload, disk use and memory. The experimental
overrides are isolated from the shipping CLI and no cloud calls are
made. Real end-to-end 3 GiB publication remains open.

The read-only endurance monitor began sampling after the workload was
already running. Its first complete sample attributed 1926230016 bytes
to file cache and 135127040 bytes to anonymous allocations. The cgroup
had 2981 memory-limit events and no OOM events. The native allocated
sizes were 552718336 bytes for state and 1430302720 bytes for the
offline cloud emulator. These are in-progress measurements. They do
not establish the workload's peak namespace size or production memory
use with SberDisk.

The original stock actor reached the completion callback and sealed
all 3221225435 logical bytes. Docker later exited 255 without OOM.
The manifest retained the unverified final intent, 6142 staged
records totaling 577978331 payload bytes and no pending source-block upload.
The emulator retained a 2001764352-byte partial temporary output.
The ordinary final route remained absent. The original process had
no terminal result and was kept stopped.

A separate read-only disk audit confirmed the sizes and SHA-256 of
all 666 current and 551 retired immutable objects, totalling 5104467968
bytes. The original manifest SHA-256 is
`d8437e3f4fbf12c0af62e7f677b1e1607e6caf7596b87f4fbb98e58518acea3c`.
An independent native ext4 copy mounted the original source graph and
read all 3221225435 bytes through kernel FUSE in a 638.25-second run.
The exact SHA-256 matched the sealed seed
`68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
Write-open returned `EROFS`. The owner exited, the mount was absent,
and local state, queue, stock and journal files stayed byte-identical.
The partial 2001764352-byte file and unresolved publication intent
remained in place. The run used no network and ended with zero OOM
events. It recorded 131599 cgroup memory-limit events, including the
local emulator's page cache. The separate proof accepts reconstruction
from staged data and immutable blocks. Continuous publication in
this comparison and real 3 GiB stock publication remain open.

## 2026-11-22 — complete real 256 MiB soft-delete GC and exact trash review

The previously accepted uninterrupted real-provider 268,435,419-byte
stock Transmission final was subjected to an exact, fixed 69-source
soft-delete transaction. Its signed dry-run SHA-256 was
`5ec4d0df6bd947bd54f2abb2bc5ffa42aa313905a5b7203394ee1beb57f53828`.
Three bounded execution passes each allowed **at most 24** deletes and
confirmed 24 / 48 / **69** cumulative source IDs. The terminal
transaction had `Phase=complete` and all 69 attempts were
`confirmed`; no unknown source or unconfirmed response was accepted.
An independent read-only final and trash review returned
`CHUNKFS_PURGE_PLAN_READONLY_PASS` with all **69 IDs** and
144,703,488 bytes staged for a later permanent purge. The final
268,435,419-byte object was preserved.

The review's immutable permanent-purge dry-run has SHA-256
`7a058405c8dc8428ea195056a06412bd756d8e7d4e2e48eafa94b9f5206d0d52`
and `MutationAuthorized=false`. The original source-volume snapshot
and local upload-owned receipts remained byte-identical. The retained
controller `dist/fresh256-69-source-gc-resume-checked/result.json`
reports `passed=true`, `trash_proofs=69`,
`final_only_verified=true`, `snapshot_copied=true`,
`jwt_discarded=true`, `oom=false` (1956.33 s). Cumulative
transfer-budget usage reached 4,556,124,514 bytes / 6,000,000,000,
with 1787 attempts.

A new reusable **read-only local** verifier
`scripts/audit_gc_receipt_chain.py` independently checks plan
digest, exact source/final identities, action fences, bounded
per-pass confirmations and retained log/checkpoint consistency,
without network calls. Eight fail-closed fixtures passed; the full
Python suite passed 44 tests. It must **not** be treated as
independent provider trash verification or authorization for purge.
The provider trash proof came from the separate real SDK CLI review.
**Permanent purge and quota reclamation are still pending.**

## 2026-11-22 — uninterrupted 256 MiB stock Transmission on real SberDisk

A fresh disposable scope passed the actual stock Transmission, kernel
FUSE and SberDisk chain using the sealed `b551737` build and verified TLS.
The original callback delivered a stage-backed `268435419`-byte torrent.
Automatic publication used manifest version 4, with 1299 staged records
at the callback and zero at completion. The separate nil-writer planner
matched the final ID and complete SHA-256, and all 69 owned source IDs,
sizes and digests. Three independent cold FUSE ranges and EROFS passed.
The same owner and helper processes terminated and the mount was absent.

The controller passed in 1746.09s, including setup and shutdown. The
ledger ended at 1680479744 of 6000000000 bytes in 629 operations. Peak
cgroup memory and sampled namespace allocation were 297992192 and
135802880 bytes. The provider used-quota delta was 413138907 bytes, equal
to the final plus the 144703488 source bytes retained for a separate
cleanup review. The local seed was generated without using disk space.
The runtime exited without OOM and discarded its temporary credential.

The same sealed root, rclone and ChunkFUSE sources passed `go test -race`,
`go vet` and CLI build in 1027.18s. ChunkFUSE reported 411 named passes
and 80 opt-in skips in 925.285s. Larger uninterrupted tiers and source
reclamation for this result remain open.

## 2026-11-22 — read-only review of quarantined failed 1 GiB upload session

The earlier fresh 1 GiB failure (27.0%, reused-connection session POST
response EOF) was reviewed in a **separate** temporary container with
the original Docker volume mounted **read-only**. Its executable was
built offline from a pinned `ba2ca21` SDK source archive and had no
SandboxWriter or cloud mutation code path. Verified-TLS `/profile`
and bounded metadata `Find` GETs were its only provider operations.
The opaque pending block key and exact journal path digest agreed:
one v2 SDK pending marker, expected size 2,097,152 bytes, and
**no recorded source checksum**.

The provider's current metadata listing returned
`provider_status=not_visible` for this scoped pending block. This
does **not** establish whether a hidden upload session has reserved its
name or expired. The result cannot authorize retry, unlink, permanent
purge, adoption, or clearing the quarantine. Original controller
`passed=false` remains unchanged; the old Docker volume and all
source receipts remain available. One-use evidence is in private
`dist/uncertain-session-review-v147/result.json` with
`read_only_review_pass=true`, `manual_review_required=true`,
`no_cloud_mutations=true`, `no_upload_retry=true`. The ephemeral
token was discarded with the temporary container.

The repository also has a general operator read-only inspection tool
at `integrations/rclone/cmd/sberdisk-rwinspect`. This observation is
an **incident review**, not recovery acceptance, and is independent
of the separate mitigated fresh 1 GiB test below.

## 2026-11-22 — fresh 1 GiB live interruption and non-replayed upload-session mitigation

A new one-use v147 real-provider run was launched from the exact
`fb68e46` source archive, with stock Transmission 4.0.5, kernel
FUSE, a verified-TLS API preflight, 2 GiB cgroup and 24 GB
cumulative application-payload budget. It ran in a fresh
`/_go_sberdisk_rwtest_v147large_<nonce>` scope and failed after
**550.97 seconds** (controller 565.20 seconds) with
`same stock client stopped during stock download`. Its internal
Transmission progress reached **27.0%**, but the torrent was
not completed, and there was no automatic final file.

The first owner failure at 2026-11-22 13:09:59 UTC was
`CHUNKFS_PROVIDER_FAILURE http=0 uncertain=true stage=session
cause=unexpected_eof phase=response_headers connection=reused`.
The remote session POST's result was ambiguous. The owner reported
FUSE EIO for subsequent writes and Transmission stopped. The
durable manifest retained `Pending` with block 24, no final, and
the queue remained `registered`. There were 61 confirmed source
upload receipts, one v2 SDK pending marker without a source checksum
(consistent with failure at session creation), and 2048 staged
records. Transfer admission was 272,629,760 of 24,000,000,000 bytes
over 130 attempted operations. The cgroup peak was 324,669,440 bytes,
`oom_kill=0`, and the container exited after controller cleanup
with credentials discarded. The retained sandbox and Docker volume
must not be reused blindly or purged without a separate identity review.
Evidence: `dist/fresh1gib-live-20261122-*/`.

The SDK now proactively calls `uploadHTTPClient.CloseIdleConnections()`
**before** dispatching a new non-idempotent `stage=session` POST.
This prevents a sequential new session from using a previously idle
keep-alive upload connection, the immediate condition observed in the
failed run. The transport remains verified-TLS; multipart keeps
ordinary connection reuse. This is a connection-admission mitigation,
**not** a retry of the POST and not a proof that fresh connections
cannot fail. After an ambiguous outcome the durable pending marker
and manual-review quarantine are still mandatory. The socket
behavior is covered by a new offline TLS regression test; the
existing lost-response/quarantine tests were updated to require a
new connection after a warm probe. Full SDK `go test -race` passed.

The separate `ba2ca21` attempt stopped at 50.8% after 4148.38s.
The first failure was `stage=session cause=unexpected_eof
phase=tls_handshake`. Transmission stopped after FUSE EIO. The retained
namespace has 261 current and eight retired sources, 269 confirmed
receipts, 2048 staged records, pending block 249, one SDK pending marker,
and a registered job with no final. The cumulative ledger was 1652555776
of 24000000000 bytes over 788 operations. The same helpers terminated,
the mount was absent, the runtime exited without OOM and discarded its
credential. Peak memory was 337166336 bytes. The original process and
pending artifacts stay quarantined.

The direct upload TLS dialer already redialed once on its own handshake
timeout. It now also redials once after EOF during the handshake, within
the same 75-second connection deadline. Only a verified connection is
handed to HTTP. Certificate failures and existing uncertain POSTs retain
their original handling. An offline regression reproduced both EOF
failures before the fix. With the fix it saw exactly one session POST
after one truncated handshake, zero after two truncated handshakes, and
no redial for a certificate failure. Five focused race repetitions,
full SDK and ChunkFS race, and vet passed in 11.331s, 31.089s and
51.149s for the three test commands. Fresh uninterrupted stock, complete
final verification and large-source reclamation remain open.

A separate real-provider canary for `0c42f3f` passed in 37.03s. An
isolated socket supplied one truncated TLS record before HTTP dispatch.
The next connection verified normal provider TLS and completed one
session POST and one multipart POST. An independent nil-writer SDK
matched the original ID and all 4096 bytes over two signed ranges.
The owner receipt retained its full SHA-256 and no pending marker
remained. The runtime exited without OOM and discarded its credential.
A new one-use 1 GiB stock/FUSE run started from this sealed build with
the 24 GB cumulative limit. That run stopped at 29.1% in 1357.70s on
`stage=session cause=deadline phase=connection`. The manifest retained
77 current sources, 2048 staged records, one Volume pending and one SDK
pending, with no final. The ledger reached 387973120 bytes in 185
operations. Helpers terminated, the mount was absent and the runtime
exited without OOM and discarded its temporary credential. The original
actor and artifacts are retained.

The first TCP attempt could consume the full shared 30-second dial
deadline, leaving no time for the existing retry. The initial attempt
now receives at most 15 seconds and the retry uses the remaining time.
This limits connection establishment before HTTP dispatch. The
regression reproduced equal deadlines on the old build and checked the
new retry window, one dispatched session POST, and no replay after a
502. Five focused SDK race repetitions passed in 12.481s. Full SDK and
ChunkFS race passed in 30.671s and 48.425s, with vet.

The `b551737` real-provider canary forced the initial TCP dial to time
out at 15014 ms. A second dial opened a verified TLS connection, with
one session POST and one multipart POST for the 4096-byte fixture.
Independent reads matched its ID and SHA-256. No pending marker remained.
The canary passed in 51.31s and its runtime exited without OOM. A new
disposable 256 MiB stock/FUSE run then started on the same sealed build
with a 128 MiB staging cap and 6 GB cumulative limit.

The sealed `0c42f3f` source passed the complete offline root, rclone and
ChunkFUSE race and vet commands plus a fresh CLI build in 1223.82s.
ChunkFUSE reported 411 named passes and 80 gated skips in 1122.351s.

## 2026-11-22 — 3 GiB stock Transmission / ChunkFUSE offline full acceptance

The isolated offline prototype, `TestLargeOrdinaryStock3GiBKernelOffline`,
finished with **PASS** and exit status 0 after 6004.08 seconds; the Go
test reported 5982.47 seconds. It used stock Transmission, a real
Linux kernel FUSE mount, the offline cloud store and a one-use retained
Docker volume. No SberDisk API access was involved (`--network none`).

The final was 3,221,225,435 bytes (3 GiB minus 37). A completion callback
occurred with 6144 staged records. Automatic publication completed,
followed by an independent read-only final and source-set review, whole
final SHA-256 comparison and a cold read-only FUSE mount with three exact
range checks and EROFS. The retained `manifest.json` has
`Final.Verified=true`, no `Pending`, and zero staged records. The
completed queue history, final manifest, and read-only GC plan share
SHA-256 `68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
The plan records **2253 immutable source objects**, 4,724,883,456
source bytes (including overwrite history), and
`MutationAuthorized=false`; no GC or purge was executed.

The isolated prototype explicitly overrode the sealed
`ba4c66a` sources: `MaxLivePublicationBytes` was raised from 1 GiB
to 3 GiB, and the manifest staged-record limit was raised from 2048
to 6144. The per-file stage cap was 805,306,368 bytes (768 MiB);
the total stage cap was 807,403,520 bytes, with 2 CPUs, a 2 GiB
cgroup limit, and no network. Recorded peak allocated namespace state
was **588,300,288 bytes**; seed disk bytes were zero. The container
cgroup memory peak was 2,147,749,888 bytes, with
`memory.events.max=170379` and `oom_kill=0`. Therefore this pass is
**not** evidence of comfortable memory headroom on a real 2 GiB VPS,
where other services also consume RAM. The retained offline proof
occupied about 7.5 GiB, including its local simulated cloud; this
must not be confused with the stage cap of a real network-backed mount.

Evidence: `dist/ordinary3gib-stock-stage768-result.json`,
`dist/ordinary3gib-stock-stage768.txt`,
`dist/ordinary3gib-stock-stage768-action.json`, and the preserved
Docker volume `go-sberdisk-ordinary3gib-stage768-4088b4044c85477d-data`.
Its result and outer log SHA-256 were separately inspected. The
finalized offline prototype is **not** standard v1 production
acceptance: 3 GiB is outside the current unmodified adapter and record
caps, and a fresh uninterrupted 3 GiB live-provider test is still
required before claiming cloud support.

## 2026-11-22 — streamed diagnostics for long independent review (future runs)

The ordinary large-stock offline acceptance harness now marks the
`LARGE_ORDINARY_INDEPENDENT_REVIEW_BEGIN` and `...COMPLETE` boundaries,
and emits a `...RUNNING` elapsed-time heartbeat every 30 seconds while
`plan-completion-gc` reviews final/source objects. Its stdout and stderr
are streamed to the one-use private `retained-plan.log` as the subprocess
runs instead of being held in `CombinedOutput` until exit. The log is
never overwritten; it survives a failing or cancelled subprocess whenever
the existing durable test artifact parent is configured. Four focused
Linux race tests cover child skipping, completed log, failed log,
cancelled log (plus exclusive creation). This only improves test
observability and diagnostics; no SberDisk requests or provider rules change.
The currently running 3 GiB experiment uses an earlier sealed binary and
does not inherit this improvement until a new one-use run.

## 2026-11-22 — independently verified recovered 1 GiB ordinary final on real SberDisk

The retained stock Transmission source for 1,073,741,787 bytes had an
independent 4096-piece, whole-SHA review and 862 original SDK source upload
receipts. An isolated, separately reviewed continuation published exactly one
ordinary final. Its queue moved from the original blocked job to `complete`,
the final manifest became `Verified=true`, staging and SDK pending markers
became zero and all 862 original receipt contents remained unchanged. One final
upload receipt was added. The publication owner's output showed
`CHUNKFS_COMPLETION_VERIFIED_FINALS files=1` and terminated without OOM.

**The historical controller report remains `passed=false`** because its
post-owner mountpoint check recorded `mount_absent=false`; a separate observer
had confirmed unmount with util-linux exit status 32 before exit. The result
was not rewritten. The reusable read-only audit
`scripts/verify_large_publication_evidence.py` checked manifests, seal,
completed queue history, 862 exact receipt hashes, the one final receipt and
monotone ledger against the retained snapshots; PASS. The Python regression
suite passed 27 tests, including seven new fail-closed audit fixtures.

A **separate GET-only real-provider process**, using a nil SDK writer, verified
TLS, a pinned upload receipt/provider identity, exact signed range reads and
a fresh copy of the cumulative transfer ledger, downloaded **all
1,073,741,787 bytes**. Full SHA-256 matched the original seal:
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
Independent audit PASS in 566.88 seconds. The copied ledger ended at
13,595,674,161 reserved application-payload bytes of 24,000,000,000 and 5664
attempted operations. The original final receipt remained byte-identical.
The audit container exited, OOM was false and tmpfs credentials were discarded.
No provider mutation or source deletion was attempted.

A **separate cold kernel FUSE mount**, also on a new copied volume and with
read-only SDK access, compared three 32 KiB ranges against the deterministic
original seed (offsets 0, 536866797 and 1073709019). The write-open guard
returned EROFS, owner exit was zero, unmount status was 32, OOM was false and
tmpfs credentials were discarded. This cold check PASS in 36.72 seconds with
98,304 additional reserved payload bytes.

Evidence is retained under private `dist/large1gib-sealed-publication-evidence`,
`dist/sealed1gib-independent-final-get-evidence-r2` and
`dist/sealed1gib-independent-cold-fuse-evidence`. The **uninterrupted
from-empty 1 GiB Transmission run** is NOT accepted, and large-size
GC/purge/quota reclamation, endurance and VPS authorization gates remain open.

## Source manifest observation at the completion callback

The single-file stock test controller now tolerates up to three seconds of
transiently missing `manifest.json` during concurrent state updates, while
requiring exactly one readable source manifest. Duplicate manifests, malformed
JSON, permission errors and timeout remain hard failures. The controller does
not retry uploads or change writer state. Focused tests cover delayed creation,
multiple candidates and a missing-manifest deadline. This guards a possible
observation race; it does not establish the cause of the older 2026-11-20
provider failure and does not satisfy the uninterrupted 1 GiB release gate.

## Preserving diagnostics from failed offline stock runs

The Linux single-file and multifile stock test harnesses normally use `t.TempDir()`.
For a large offline run where failed test state must survive, set
`SBERDISK_LARGE_STOCK_ARTIFACT_PARENT` to an **existing absolute private directory**
with adequate space, preferably on a bind-mounted host volume. Each run creates
its own `0700` child. A successful run removes only its generated child;
a failed run retains the child with `state/`, `queue/`, `journal/`, `stock/`,
and owner logs and prints the location to the test output. Do not use an ephemeral
container-only path if the container will be removed. This opt-in does not
change live-provider scope handling, authorization or destructive policy.
Inspect retained evidence and clean it manually only after diagnosis.

Ordinary namespaces allow an explicit `-max-live-file-bytes` up to
536870912 bytes (512 MiB). The CLI default and legacy layout ceiling are
100000000 bytes. The ordinary adapter and transfer ledger validate the same
bound. A larger cap requires the ordinary adapter and the original ownership
journal. The explicit cumulative payload ceiling is 12 GB. The default is
500 MB and the attempt-count guard remains 50000. Reservations survive
restart with the same budget file and scope.

GC and purge plans accept the larger final size only with ordinary route
provenance. Review and execution still require the original final owner
receipt, object identity and SHA-256. Increasing the final limit does not
grant cleanup authority or change the required source proofs.

## First tier

The first test used an explicit 128 MiB file ceiling and a 2 GB transfer
ceiling. Its fixture has one 117440549-byte file, 2 MiB immutable blocks, a
16 MiB dirty stage and a 32 MiB Transmission write cache. Stock Transmission
gets ranges from a deterministic
HTTP webseed. The test creates metainfo and the expected SHA-256 by reading
that generator in bounded buffers. It never writes a seed file. Production
CLI completion verifies the torrent pieces and publishes the ordinary final.
An unmounted GET-only plan checks the full final and every source. A separate
kernel RO mount compares three ranges, including the tail, and rejects a
write open. A one-second sample tracks allocated namespace bytes.

The fixture exercises bounded multipart prefetch and the existing ordered
parallel block reader. Live upload, finalization and readback are charged to
the same ledger, including pessimistic reservations. Only the fresh fixture
is eligible for writes. The test retains all sources and measures used quota.

The tuned kernel run passed in 195.00s against the offline backend. It
verified all 117440549 final bytes, 87 source objects and cold range reads.
Peak sampled namespace allocation was 16875520 bytes. The owner admitted
1004666918 application bytes before the separate review. This counter
includes repeated reads and intermediate generations. It led to the
explicit 2 GB ceiling for the live test. The first run used the zero-cache
stock fixture and a smaller dirty stage. It verified the final but hit the
test timeout during the follow-up read-only plan. The tuned fixture and
longer test timeout were checked in a fresh offline run.

The ChunkFS and SDK race suites passed, as did the focused kernel preparation
regression and vet. The final 2 GB build also passed the focused configuration
guards, transfer-ledger and local rotation race tests, and vet.

The real-provider test passed in 1193.26s with actual Transmission, kernel
FUSE, the current production CLI and verified TLS. It published one original
ordinary file of 117440549 bytes. The independent GET-only plan verified the
full SHA-256 and 92 distinct original source IDs. The sources comprised 57
current blocks and 35 intermediate generations, totaling 192937984 bytes.
All sources were retained. The provider's used quota increased by 310378533
bytes, exactly the combined source and final sizes.

The cold kernel mount read three matching ranges with sources retained and
rejected write access. Sampled namespace allocation peaked at 16883712 bytes.
Container memory peaked at 154816512 bytes under a 2 GiB limit. The virtual
webseed used zero fixture disk bytes. The ledger recorded 1358954607 reserved
bytes of 2000000000 after 671 attempts. SDK pending operations were zero at
acceptance. The same helper, owner and client exited, mount absence was
confirmed, OOM was false and the temporary credential was discarded.

## Second tier

The 256 MiB acceptance case uses one 268435419-byte file, 2 MiB immutable
blocks, a 32 MiB dirty stage, a 32 MiB Transmission write cache and a virtual
webseed. The last block is partial. The source uses the existing ordered
parallel read-ahead with bounded multipart prefetch. The case verifies the
whole ordinary final and every retained source with a separate GET-only
plan, then checks three cold kernel ranges and EROFS. The same cumulative
6 GB ledger covers every production CLI phase of the real test. The real
case requires a fresh dedicated scope and retains the cloud objects.

The first offline run at this size used 4 MiB blocks. It passed the full
final, source and cold FUSE checks in 912.29s. The owner alone admitted
5058396124 application bytes before the independent review, and the fixture
retained 299 source objects. Peak sampled namespace state was 34050048
bytes. That configuration exceeded the planned 4 GB ledger estimate and
was used only offline. The 112 MiB control passed in 194.95s.

With 2 MiB blocks the stock kernel test passed in 689.37s. The owner admitted
3739287516 application bytes, and the independent plan verified 417 source
objects and the exact final SHA. The cold range and EROFS checks passed.
Peak sampled namespace state was 34131968 bytes. Owner traffic plus the full
source and final GET review and up to three cold block reads comes to about
4.9 GB. That measurement sets the 6 GB live limit. The 256 MiB loopback
SDK test also verified one streamed multipart body, its Content-Length and
full SHA-256 in 2.01s.

The final 6 GB build passed `go test -race -count=1 ./pkg/chunkfs
./pkg/sberdisk`, package vet, and the focused chunkfuse configuration and
lifecycle-rotation race suite in 116.412s. The ledger regression expands a
fully spent 2 GB ceiling to 6 GB and checks the exact counters after reopen.
Chunkfuse vet, production CLI build and live helper build passed.

### First real 256 MiB attempt

The real stock and kernel run used build `2cc032e` with 2 MiB blocks and
verified TLS. It failed in 1717.97s before the completion callback, with
74.9% displayed by Transmission. The first provider error was HTTP 502
after a durable SDK receipt for the in-flight block. FUSE returned EIO and
Transmission stopped. The log gives the HTTP status and leaves the exact
GET endpoint unspecified. The final publication had no intent, and the
completion job remained registered. The namespace retained 99 current
blocks, 103 retired blocks, 280 staged records and one Volume pending
record. The SDK retained 203 receipts and zero pending markers. The
pending block had one exact receipt with matching path digest, size and
SHA-256. The ledger was 1065353216 of 6000000000 bytes across 508 attempts.
Both processes were terminal, the mount was absent, and the runtime
exited with OOM=false and the temporary credential discarded. Peak memory
was 169406464 bytes. This scope keeps its failed acceptance result.

A separate run of the same production CLI mounted the original volume
read-only with a nil SDK writer and no Transmission process. The normal
startup GET reconciled the exact 2097152-byte pending block. A cold FUSE
read returned its original SHA-256 and opening it for write returned
EROFS. The manifest committed exactly that generation and pruned five
associated staged records. Every SDK journal and queue file was
byte-identical. The one reserved GET added 2097152 bytes and one attempt
to the same ledger, reaching 1067450368 of 6000000000 bytes across 509
attempts. The recovery passed in 40.05s. The owner was terminal, the
mount was absent, and the runtime exited with OOM=false and temporary
credential discarded. Full real 256 MiB acceptance requires a fresh actor.

### Bounded verification retry

When independent verification of a pending immutable block receives HTTP
502 from a signed download URL, ChunkFS waits 200 ms and reads the same
block once more through the Store. Each admitted read has its own durable
reservation. The existing size and SHA checks decide whether to commit the
pending intent. If the second read fails or cannot reserve payload, the
original intent and staged writes remain. Metadata and ID-based GETs use
the existing SDK retry policy. Upload operations use their existing
one-attempt path. The regression covers transient and persistent signed
502, budget exhaustion, metadata 502 and signed 401.

The new regression reproduced the early quarantine on the previous build.
After the change it passed in the full ChunkFS race suite (30.773s), along
with the SDK race suite (12.256s). Focused staging, recovery and actual FUSE
tests passed race in 18.051s. Vet, the CLI build and the live helper build
passed. The signed-download failure is injected offline. The real failure
log did not retain the exact GET endpoint.

The same bounded read now serves FUSE reads, partial block rewrites, and
both serial and parallel final source streams. Each caller still checks the
block size and SHA-256 before it uses the bytes. If a partial rewrite cannot
read its original block after the retry, the original generation and the
acknowledged staged bytes remain available. That failure creates no upload
intent. Regression coverage includes a transient 502, persistent 502 and
retry admission refused by the durable ledger. It checks the exact GET and
PUT counts and the resulting staged or committed bytes.

The new regressions failed on the previous code and passed with the change.
The ChunkFS and SDK race suites passed in 49.679s and 23.022s. The focused
stock, kernel FUSE and crash recovery race cases passed in 30.416s. Vet
and the current FUSE CLI build passed. These cases injected the failure
offline. The same single-attempt policy for upload sessions remains in force.

### Signed download timeouts during block verification

When ChunkFS settles an immutable block intent, a timeout inside its
signed download can use the existing single retry allowance. Each attempt
uses the same key and makes its own durable transfer reservation. The
caller context must remain active. The returned block still needs the
exact size and SHA-256 before the manifest advances. A failed retry
preserves the intent, accepted local bytes and the existing upload
receipt. The historical live deadline in the 64 MiB staging test remains
unclassified at the transport step.

An isolated TLS peer reproduced a verification timeout after one
metadata-confirmed upload. With the new policy one timed-out attempt
followed by a successful signed GET settled the block. Two timeouts
preserved the intent, and a denied reservation produced zero extra GETs.
Every case opened one upload session and performed one multipart POST.
The root race suite and vet passed. The focused FUSE race run passed
in 57.939s, including stock progress, SIGKILL and diagnostic privacy.
FUSE vet and the CLI build passed.

A separate 4 KiB real-provider kernel FUSE case passed in 120.17s. It
used a fresh root, a disk-backed state volume, and normal verified TLS.
A local socket interrupted the first signed download before it reached
the provider. The retry fetched the exact block and let the same kernel
descriptor finish fsync. Cold reopening with a nil writer proved the
original receipt ID and complete bytes and enforced `EROFS`. The ledger
recorded 16384 bytes and four operations, including the failed attempt
and cold read. The archived state matched one committed block and one
receipt, with no pending state. The runtime exited with its mount absent,
peak memory 54792192 bytes, no OOM and its temporary credential discarded.
This case covers the bounded read retry. The continuous large-file gate
remains open.

The full FUSE race run on `10060ef` passed in 785.529s with 377 named
passes and 73 gated skips. FUSE vet passed on the same production source.

### Second real 256 MiB attempt

The fresh stock Transmission and kernel FUSE run ended after 4702.22s
with automatic publication blocked. The 268435419-byte download reached
the completion callback. The queue persisted the verified file size, SHA
and volume identity. Staging was empty, with 128 current and 216 retired
2 MiB blocks and 344 matching SDK owner receipts. The queue kept the job
blocked with zero recorded verification retries. The manifest carried
the ordinary publication route and had no final intent. The SDK journal
had no pending upload or final receipt.

The block was persisted exactly 30 minutes after the completion callback
was released. This matches the old worker's single deadline for flushing,
torrent verification and publication. The worker log recorded review
retention and did not identify the underlying error. This run is failed.
The ledger retained 2277507072 bytes out of 6 GB across 1088 operations.
The runtime peak was 172183552 bytes. The mount was absent at shutdown,
the original helpers and runtime exited, OOM was false and the temporary
credential was discarded. The original verified job and all source
objects were retained for a separate, bounded continuation.

### Bounded parallel digest

Files above the spool ceiling with blocks up to 2 MiB now use the ordered
block reader for the independent digest before publication. The same shared
RAM and GET limits apply. The digest source finishes and joins its workers
before multipart read-ahead starts. Both passes verify exact block SHA-256.
The trusted end-to-end SHA is required before the final intent is written.

The regression gates the first two GETs on one another. The sequential
build exceeded its test deadline. With read-ahead, the digest reached
the deliberate wrong SHA, performed no PUT and held at most the configured
two GET permits. All permits and the RAM reservation returned. Focused
race passed in 16.385s, ChunkFS race in 29.956s and focused kernel FUSE race
in 44.791s. Vet and CLI build passed. This is an offline measurement.

### First final from the retained verified job

A separate action pinned the original job, manifest, queue binding, ledger
and 344 SDK receipts. The CLI set the one blocked job back to `verified`.
A fresh kernel owner with bounded read-ahead published its first ordinary
final in 555.19s, including shutdown and evidence capture. It used the
sealed 268435419-byte entry, with no Transmission process, source upload
or cleanup. The manifest gained a verified final and all original source
receipts remained byte-identical. The one new final receipt was durable
and no SDK pending upload remained. The ledger reached 3351248822/6 GB
in 1348 operations. Peak RAM was 87969792 bytes. The original mount was
absent at shutdown and the continuation runtime exited without OOM.
Both the failed uninterrupted run and its separately published final
are retained. Independent GET and cold review are separate from this run.

### Separate automatic verification and publication passes

The mounted queue now persists a verified job and seals its files in one
pass. The next pass gives publication its own 30-minute deadline. It
starts from the original verified SHA and skips staging flush and torrent
hashing. Every pass still inherits cancellation from the mounted owner.
The worker logs a credential-free deadline marker when it sees an expired
context. Verified files deny writes between passes, and existing uncertain
intents use the same recovery rules.

The regression canceled the first pass after its durable boundary,
confirmed that the seal denied writes and that no final intent existed,
then verified the final and retention signal in the next pass. Both
legacy and ordinary kernel SIGKILL matrices and both ordinary stock
kernel lifecycle tests passed in the same 63.362s race run. Vet and CLI
build passed.

The full ChunkFUSE suite with the explicit 256 MiB gate passed on the
deadline split in 1514.551s, with 366 named passes and 65 gated skips. The
large stock case passed in 619.68s with 345 sources, the full final SHA
and cold range and EROFS checks. Vet and both CLI and test-helper builds
passed before the parallel review change below.

### Bounded read-only review of large source sets

An exclusive `plan-completion-gc` run measures each source's identity
before and after reading and calculates the full SHA-256. On the live
256 MiB scope, the original serial audit took about eight seconds per
source. It was stopped after 875.42s when that pace projected beyond its
45-minute deadline. The partial run produced no complete review. All
non-budget evidence matched. The ledger retained 3810525073/6 GB/1624
operations and the runtime exited without OOM or a residual mount.

The unmounted dry-run CLI now verifies up to four sources at a time. The
configured network gate and an 8 MiB window of source-block data bound
parallelism. Larger source blocks use one worker. The final file is still
verified first. Both identity checks run for each source and the plan
records sources in their original order. A failed proof cancels and
joins the other readers before returning.

The offline regression required two concurrent GETs and proved that a
corrupt source cancels its peer and yields no partial plan. The initial
test store wrapper was refused by the namespace backend type check. The
corrected test keeps the original namespace identity and wraps only the
proof store. The final GC, purge, and stock lifecycle race run passed in
148.112s. Vet, CLI and test helper builds passed.

The separate 256 MiB stock Transmission and kernel FUSE race test
passed in 601.31s. It verified 335 source objects, the full 268435419-byte
final and three cold ranges with EROFS. Namespace state peaked at a
sampled 34054144 bytes. The virtual seed required no whole-file SSD copy.

### Independent live review after retained publication

The bounded planner independently read the complete 268435419-byte final
and verified all 344 current and retired source objects in 928.11s.
Their provider IDs, sizes and SHA-256 matched the original SDK receipts.
The dry-run plan recorded proof for 721420288 source bytes. A fresh
nil-writer kernel mount returned the expected bytes for three 32 KiB
ranges and rejected a write-open with EROFS.

The cumulative ledger ended at 4808769388/6 GB across 2663 operations,
including the earlier serial audit. All other state, queue and SDK
journal files matched the post-publication snapshot. The audit and cold
mount completed in 979.52s including evidence and shutdown. The peak
was 40230912 bytes. The mounts were absent, the original helpers and
runtime exited, OOM was false and the temporary credential was discarded.
This confirms the recovered final and source set. The original stock
actor retains its failed result, and the uninterrupted live tier remains
an independent gate.

### Third real 256 MiB attempt

The fresh stock run stopped during the download in 1994.70s. Transmission
reported EIO and the last progress was 75.6%. The owner log did not record
the underlying cause. The queue remained registered with zero verified
entries and the Volume had no final or pending block intent. The SDK kept
202 confirmed source receipts and zero pending uploads. The Volume held
107 current and 95 retired sources. A host snapshot check matched all
receipts to exactly those manifest references and verified SHA-256 and
original fixture bytes for all 369 staged records, totaling 32882688
bytes. The original stock resume data and metainfo were retained.

Ledger spend was 1075838976/6 GB/513 operations. Peak memory was 167895040
bytes. The original processes and runtime exited, the mount was absent, OOM was
false and the tmpfs credential was discarded. This is a failed stock run.
Any continuation must preserve the registered job, original evidence and
cumulative spend. Further readback can distinguish retained-piece integrity
from the unresolved application error.

The FUSE file callbacks now add the operation and a fixed cause label when
an error reaches the caller as EIO. An actual kernel test staged one block,
corrupted its local record, then forced a flush by writing the next block.
The caller received EIO, the owner logged `operation=write cause=corrupt`,
and the manifest matched its original bytes. A separate test covered a
transport-body EOF without logging the URL. The focused race run passed
in 32.749s with both ENOSPC cuts, ordinary stock and the ordinary SIGKILL
matrix. Vet and CLI build passed. The reproduction exercises diagnostics
for one cause of EIO. The original live error remains unclassified.

The first cold read-only audit reopened the retained named volume and was
stopped after 645.36s. At the observed rate, its 1000-second deadline would
have expired before reading all 107 current remote blocks. It admitted 29
block reads, totaling 60817408 bytes. The ledger reached 1136656384/6 GB/542
operations. All other state, queue, stock resume and SDK files matched the
original snapshot. The owner and verifier exited, the mount was absent,
OOM was false and the temporary credential was discarded. This observation
provides throughput evidence for a longer full piece audit.

### Completed cold piece audit of the third 256 MiB scope

A separate nil-writer kernel mount checked all 1024 piece slots against the
original torrent. It verified 775 pieces totaling 203161600 bytes and
identified 65273819 bytes to fetch. The verifier saw EROFS on write-open.
The read-only audit admitted 107 additional block reads, bringing the same
ledger to 1361051648/6 GB across 649 operations. All other state, SDK, queue
and original Transmission resume files stayed byte-identical. The audit
passed in 1702.95s with a peak of 81305600 bytes. Both helpers exited, the
mount was absent and the container exited without OOM. The temporary
credential was discarded. This establishes the exact retained data for a
separate stock resume. The original download run remains failed.

### 32 MiB retained stock resume and shutdown deadline

A separate stock client used a copy of the retained resume and the same
registered torrent, with the 6 GB ledger and a 73662427-byte loopback seed
ceiling. It reached 92.0%. The observed transfer rate projected beyond the
70-minute pass deadline. The client received SIGINT to pause and close,
then continued to drain its cache near the 32 MiB staging ceiling. The
controller reached its deadline and timed out waiting for the client.
The container exited at its own deadline without OOM. A confirmed
pre-exit unmount was unavailable. Peak sampled memory was 141160448 bytes.

The terminal snapshot kept the original client evidence and 202 original
receipts byte-identical. It had 108 current and 139 retired source refs,
one pending Volume block and 248 matching SDK receipts. The SDK had no
pending marker. SHA-256 checks passed for all 346 staged records covering
33537360 bytes. The job stayed registered without a final. Its cumulative
ledger reached 1648361472/6 GB across 786 operations.

In a separate nil-writer startup, the exact pending-block signed download
hit the 20-second recovery deadline. The mount was refused and the
pending block, queue, SDK and resume evidence were preserved. The ledger
reached 1650458624/6 GB across 787 operations. That runtime stopped in
45.70s, with no mount or OOM and its temporary credential discarded.

Startup now allows 60 seconds for the exact pending block lookup and
body verification. The same admission limits and SHA-256 checks apply.
With the existing 64 KiB/s network gate, the committed 2 MiB block failed
on the old 20-second build and passed in 31.23s on the new build. The
missing and corrupt cases still refused startup. The focused race suite
passed in 32.751s, and vet and the CLI build passed.

A separate live startup with the new CLI recovered the original 2 MiB
block in a 52.56s run. A cold FUSE read matched its full SHA-256 and a
write-open returned EROFS. The manifest committed that exact generation,
retired its predecessor and removed its nine now-verified staged records.
SDK, queue and both sets of Transmission files were byte-identical.
One GET charged 2097152 bytes, bringing the ledger to 1652555776/6 GB across
788 operations. The runtime exited without OOM, its owner was terminal,
the mount was absent, and the temporary credential was discarded.

The full default ChunkFUSE race suite on `7aab420` passed in 919.343s with
372 named passes and 69 gated skips. Vet and the CLI build passed.

### 64 MiB retained stock resume and completion deadline

The next stock resume used the recovered block and a 64 MiB staging
allowance. Transmission reached 100% and invoked its normal completion
callback. The loopback seed sent 21757915 bytes against its 73662427-byte
ceiling. The old completion worker hit its combined staging and verification
deadline before publishing a final. The run ended in 1839.33s with the
registered torrent's job in `pending`, two attempts, and no sealed entries.

The final snapshot held 109 current and 159 retired refs with 268 matching
SDK receipts and 403 staged records covering 41664475 bytes in 45 blocks.
The Volume and SDK had no pending uploads. The original SDK receipts and
client evidence were preserved. The same client, seed and owner exited
with code zero, the mount was absent, OOM was false, and the temporary
credential was discarded. Peak memory was 135733248 bytes. The 6 GB ledger
reached 1780482048 bytes and 849 operations. The stock run retains its
failed publication result. The remaining job can advance on the split-pass
worker after exact state review.

### Split-pass continuation stopped at upload session timeout

The mounted split-pass owner continued the registered job from its exact
268 receipts and 45 staged blocks. In 1653.38s it confirmed 20 additional
source blocks and stopped during another upload session with a transport
timeout and uncertain outcome. The job was blocked at attempt three.
The snapshot had 121 current and 167 retired refs, 166 staged records
covering 17825755 bytes in 25 blocks, one Volume intent and one SDK
version-2 reservation without a source digest. The ledger ended at
1885339648/6 GB and 899 operations. The prior SDK and stock evidence
was preserved. The same owner exited, the mount was absent, peak memory
was 66457600 bytes, OOM was false, and the credential was discarded.

An independent nil-writer audit verified the predecessor's provider ID,
size and full SHA-256 against its receipt. Applying the three original
staged records to that predecessor reproduced the exact pending SHA-256.
The pending generation's name was absent from its parent listing. The
audit retained the uncertain session and both markers. It completed in
72.97s with 4 MiB charged across two GET reservations. The ledger reached
1889533952/6 GB and 901 operations. All other evidence was byte-identical.
The audit runtime exited with no mount or OOM and discarded its temporary
credential. The continuation retains its failed publication result.

### Upload transport phase diagnostics

The SDK records the furthest transport milestone observed for each upload
session or multipart request. The mounted owner logs one fixed phase label
alongside its existing stage and failure class. Labels cover connection
acquisition, TLS handshake, request writing, waiting for headers, and the
first response byte. The previous timeout's exact phase remains unknown.
Reservations, outcome quarantine, and retry behavior follow the existing
rules regardless of the reported phase.

A controlled TLS peer stalled the handshake and a certificate-verified
HTTP server stalled after receiving one session POST. The previous sender
omitted the phase for both failures. The new sender reported each phase,
preserved the exact SDK reservation across reopen, and issued zero further
requests. The root race suite and vet passed. The focused FUSE race suite
passed in 59.176s, including the multipart SIGKILL and stock staging
progress scenarios. FUSE vet and the CLI build passed.
The full FUSE race suite on that code passed in 991.225s, with 374 named
passes and 70 gated skips. Vet passed on the same production source.

### Stock kernel checkpoint with a 64 MiB staging budget

A separate stock Transmission and kernel FUSE run on `3b2c797` used
64 MiB of staging and 2 MiB blocks. The staging budget was changed only
in the test fixture. The offline test passed in 481.07s. It published all
268435419 bytes and verified the complete SHA-256, 247 owned source
objects, three cold read-only ranges and `EROFS`. The owner admitted
2636185564 application bytes. Sampled local namespace allocation peaked
at 67977216 bytes. The rclone race suite and vet also passed.

The same helper and owner binaries were used for a separate real-provider
attempt with verified TLS, a fresh disposable root and the existing 6 GB
cumulative ceiling. The read-only credential preflight succeeded and the
mounted owner started stock Transmission.

The stock run stopped at 75.7% after 2593.47s. The first owner failure was
a deadline reported through FUSE as `EIO`. The SDK retained a matching
receipt for the exact pending 2 MiB generation, and its own pending
journal was empty. The job was registered and had no final intent. The
snapshot held 73 current blocks, 74 matching receipts in total, and 646
staged records with 67104784 bytes in 75 blocks. Host verification matched
every record against the seed and reconstructed the pending digest. The
ledger reached 322961408/6 GB in 154 operations. The original runtime exited
with its mount absent, peak memory 218198016 bytes, no OOM and its temporary
credential discarded. The exact remote step of the original deadline
was unavailable in its diagnostic.

The first read-only follow-up on a separate copy matched provider ID and
size to the receipt. Its one full GET did not prove the bytes. The copy
retained all 738 other files byte-identical, with 325058560/6 GB in 155
operations. A second copy carried those reservations forward. It proved
the same provider ID and size before and after a full SHA-256 read, then
reconciled the exact pending block through nil-writer FUSE. A kernel read
matched the 2 MiB digest and a write was refused with `EROFS`. Only the
budget, manifest, and twenty superseded staging records changed. The
remaining 717 files were byte-identical. The follow-up finished in 63.50s
with 329252864/6 GB in 157 operations, peak memory 113336320 bytes, no mount
or OOM, and the temporary credential discarded. The failed stock run
and its original volume are preserved. Uninterrupted acceptance remains open.

### Write admission during piece verification

The mounted worker flushes staged data under namespace write admission,
then releases it for torrent piece reads. Each open Volume tracks its
manifest revision. Under write admission again, the worker checks every
original path, file identity and clean revision, then compares the queue
record under its own lock before saving the result. Changed sources use
the existing bounded attempt policy and leave the job without a seal or
publication intent. Unrelated namespace writes can proceed throughout
the remote read.

A deterministic held-GET test reproduced the write stall with the prior
worker. With the change, a sibling write and fsync completed while the
GET was still held. A concurrent rewrite of the source also completed
and synced. The stale verification left the job pending with no seal or
final intent and the rewritten bytes remained readable. The focused FUSE
race run passed in 63.104s and the ChunkFS race run in 33.820s. The CLI
build and both vet checks passed. The existing live 256 MiB attempt uses
its earlier sealed build.

On `5617396`, the full root race suite passed with 656 named passes and
10 skips. The full FUSE race suite used the CLI built from that commit
and passed in 924.192s with 377 named passes and 70 gated skips. Vet
passed for both modules. The ext4 test below was validated separately.

### ENOSPC on a disk-backed ext4 image

The [ext4 test runner](../integrations/chunkfuse/testdata/staging_ext4_enospc.sh)
creates a separate 16 MiB image inside a disposable Docker container. It
attaches only an unused loop slot and verifies ownership before detach.
The backing filesystem was Docker's `overlayfs`. The mounted ext4 image
reported 2811 data blocks with a 4096-byte allocation unit.

Six independent image runs passed under race. The underlying write
identified the failing record or temporary manifest file, and kernel FUSE
returned `ENOSPC` in both cases. The durable manifest and acknowledged
bytes stayed intact and the transfer ledger showed zero Store attempts
under pressure. The same descriptor accepted the retry after space was
released. After fsync and reopen, both blocks matched their expected bytes
and the ledger retained four operations and 16384 bytes. Each run released
the mount and loop device. The tmpfs regression and FUSE vet also passed.
The control restored the old manifest-error quarantine in isolation. It
reproduced `EIO` on the same descriptor after the manifest ENOSPC. The
current code passed again on a fresh image.

The `463e513` follow-up exercised partial truncate with one allocation
block free. The preceding build allocated the replacement tail, then
returned `ENOSPC` while writing the temporary manifest. It left one
unreferenced record and returned `EIO` on later reads and retries, even
after space was released. The shared staged-record commit now preserves
the original manifest and removes the unreferenced tail. On both tmpfs
and the disk-backed ext4 image, a repeat under pressure returned
`ENOSPC`, the original bytes remained readable, and the same descriptor
could shrink and reextend after space was released. The reextended range
read as zero and fsync passed. The mount and loop slot were released.

A separate sealed `463e513` build passed four focused Linux race tests in
34.283s. They covered interrupted initial truncate, six actual SIGKILL
points against a loopback HTTPS provider, stock Transmission automatic
finalization and cleanup, and read-only staging recovery after an
uncertain multipart response. ChunkFS race, vet and CLI build also passed.

The initial filler exposed ext4 extent metadata overhead. The test now
allocates the last blocks separately and measures exact free space before
each cut. Sustained resource testing on a larger SSD-backed filesystem
remains open.

### Latest 1 GiB uncertain write with confirmed readback

Another fresh disposable 1 GiB trial used the sealed `98020da` SDK,
the actual FUSE CLI and stock Transmission. At 44.6% the writer reported
an uncertain provider transport error and Transmission stopped on write
EIO. The first retained diagnostic did not identify a more specific
HTTP or transport stage. At 5033.70s the controller retained 214 current
source receipts, a registered job and one Volume plus one SDK pending
marker for block 220. Neither a final nor a retired source existed. The
ledger stood at 1342177280/24000000000 bytes over 640 operations and
cgroup peak memory was 331689984 bytes. The mount was absent, the same
helpers were terminal and the runtime exited with no OOM and discarded
its temporary credentials.

An offline audit checked the exact hashes of 2048 retained records
covering 183234705 staged payload bytes and tied all 214 objects to their
SDK receipts. The pending upload's 12 records cover exactly 1 MiB inside
the reconstructed 2 MiB block. Every covered byte agrees with the
original test seed and the other bytes are the upload's zero-filled
regions. This explains why the initial check against a fully downloaded
seed block failed. The reconstruction and both pending markers agree
on the exact SHA-256 of the padded upload.

An independent normal-TLS GET-only observer confirmed the same pending
provider ID, size and full SHA-256 four times and verified a separate
owned control twice. The run passed in 75.27s with a separate 12582912-byte
payload reservation. The original evidence and cumulative ledger matched
byte-for-byte. The observer exited with no OOM and discarded its temporary
credentials. Both pending markers remain and the original test still
records failure. No upload, cleanup or reclassification was performed.

A separate nil-writer CLI recovered just that Volume intent on a new
native Docker clone in 48.08s. Kernel FUSE confirmed a 32 KiB seeded
range, a 32 KiB zero-filled range and EROFS. The exact block became
the 215th manifest reference and its 12 staging records were removed
from the clone. The SDK pending marker and all queue and journal bytes
matched the original. One metered 2 MiB GET advanced only the clone's
ledger to 1344274432/24000000000 bytes over 641 operations. The original
runtime stayed failed, its full snapshot matched, and the cold runtime
unmounted and exited with no OOM and discarded credentials.

The SDK now identifies failures after successful multipart response
validation separately at the metadata visibility and durable ownership
receipt checks. In loopback the original code returned an HTTP 403 and
quarantine without a visibility-stage diagnostic. The updated check
preserved the original status, the pending source hash and exactly two
initial POSTs, with no confirmed receipt. The separate local-receipt
failure preserved the same quarantine and exposed a fixed diagnostic.
The full SDK race suite passed in 26.712s, the focused kernel/FUSE
diagnostics passed in 1.057s, and vet and the CLI build passed. The
historical 1 GiB transport error remains classified only by its retained
evidence.

The separate fresh 384 MiB, two-file real stock/FUSE trial started from
the checked `41f1e6f` artifacts. Before admission the first controller
stopped because it decoded the offline PowerShell log as UTF-8. The
corrected controller read the unchanged UTF-16 log and verified its hash
before creating the dedicated scope. Final live acceptance is pending.

### Exact rclone ranges on the 512 MiB final

The read-only SberDisk backend at `9ba0faa` sends a finite Range through
the SDK for both signed download URLs and ID-based requests. The SDK
checks HTTP 206, the full `Content-Range` and the returned length when
provided. The rclone reader clips a finite range to EOF and keeps
whole-file and open-ended streams. A signed URL refresh keeps the
requested interval and requires the same file ID and size.

The Go 1.26.10 host and plugin passed Linux race and vet for the rclone
module. The first live controller stopped before any provider call
because the compact test host lacked `lsjson`. A separate test-only host
with the upstream `lsjson` and `cat` commands loaded the same plugin
and completed the GET-only check in 52.58s. It verified the existing
provider ID and 536870875-byte size, then compared all 98304 bytes from
three 32 KiB intervals with the original deterministic seed and their
SHA-256 digests. TLS verification was enabled.

The external reader reserved 196608 payload bytes for this isolated
check. The Volume ledger stayed at 3818617047/12000000000 bytes over
1732 operations and all local evidence matched byte-for-byte. The
original and corrected results are retained separately under
`dist/rclone-bounded-ranges-20261123/` and
`dist/rclone-bounded-ranges-checked-20261123/`. Both reader runtimes
exited with no OOM and discarded their temporary credentials. The
provider's final received zero mutation requests.

### Resuming bounded source cleanup on larger finals

The exclusive GC executor now reuses the existing bounded proof pool
for unattempted sources before each pass. The pool shares the network
gate and its 8 MiB source window. Each reader verifies the complete
source digest, size and provider ID and execution compares against the
approved proof. The final still receives a full independent proof.
Cleanup waits for all readers, including cancellation and join after
a proof failure, before it records another mutation intent.

The new offline regression first confirms one deletion, then resumes
with two concurrent readers and one corrupt digest. The old serial
code timed out with one active reader. The new code canceled its peer,
left the paused transaction byte-identical and preserved all remaining
objects. Linux race tests for execution passed in 9.546s on the final
diff, with vet and the actual CLI build. The broader cleanup, purge and
planner race suite passed in 262.818s before the final scope/backend
guard was made explicit.

The exact `14d13cd` archive then passed the complete network-disabled
Linux root, rclone and ChunkFUSE race and vet suites in 1080.69s. It
built both the actual CLI and the race-enabled helper, and recorded 415
named ChunkFUSE passes and 83 gated skips.

An offline candidate review matched 172 retained sources, 360710144
bytes and 173 original SDK receipts for the accepted 512 MiB final.
It proposed eight passes of at most 24 soft-deletes and a separate
purge proof later. In its first run the verifier compared the
namespace file ID to the source path. The corrected review verifies
the manifest VolumeID and the exact source key, provider ID, size and
digest for each receipt. The candidate review performed zero provider
calls. Actual cleanup at this scale remains open.

The first local copy raised the transfer ceiling from 12 to 18 GB.
Its estimate covered the executor's whole-list proof and omitted the
Volume's second full final read before pruning in each of eight passes.
The updated estimate is 10963910027 bytes for GC and 5368708750 bytes
for a separate purge, or 20151235824 bytes including the existing spend.
A second, network-disabled native Docker copy reopened with a 24 GB
ceiling, 3818617047 previously reserved bytes and 1732 attempts.
The helper checked the exact old ledger SHA and verified every other
file byte-for-byte. Both the 12 GB original and the 18 GB copy stayed
intact. These local checks made zero provider calls.

The two-final 384 MiB scope fits within its existing 12 GB ceiling.
The estimate includes 4521459946 bytes for GC, 2818572400 for later
purge and the already reserved 2541944880 bytes. The preflight matched
106 exact source proofs and two protected finals to the original
canonical plan and checked the executor's per-file order across all
five passes. The provider's cleanup and quota return remain pending.

A fresh real-provider GET-only plan reread both protected finals and
all 106 sources on a native Docker copy in 595.58s. Every ID, size and
SHA-256 matched the original plan. Its timestamp was the sole field
difference. The original volume matched byte-for-byte. The copy kept
all other evidence and advanced the cumulative ledger by 624951312 bytes
to 3166896192/12000000000 in 1345 attempts. The planned GC now carries that
ledger forward, leaving room for the existing bounded GC and purge
estimates. The runtime exited with no OOM and discarded credentials.

The exclusive purge CLI now checks the exact Trash IDs through the
same bounded read pool used for GC proof. The network gate caps these
reads at four. The pool joins every reader before execution can use
the observations. The mounted owner retains serial checks and each
permanent delete still verifies its individual receipt and ID before
dispatch.

In the HTTPS resume regression, one of two concurrent Trash checks
returned HTTP 403. The other was canceled and no new POST was sent.
Both confirmations from the preceding pass survived, as did the
published finals and the unrelated Trash item. The serial baseline
timed out after starting one check. The new case passed in 3.31s.
The focused Linux race suite with kernel FUSE passed in 185.240s,
with vet and a CLI build.
The sealed Linux race and vet run for `f7ba922` passed in 1080.56s
and built the owner CLI and test helper. ChunkFUSE had 418 named
passes and 83 explicitly gated skips.

The verified `f7ba922` CLI rechecked two completed purge transactions
against real SberDisk using normal TLS and a separate native Docker
clone. Both transactions stayed complete, proving four exact source
IDs and the three protected finals with zero cloud POSTs. All source
files and all clone evidence except its transfer ledger matched
byte-for-byte. The clone advanced from 4595323 bytes over 211 attempts
to 4779344 bytes over 224 attempts under its existing 20 MB ceiling.
The runtime exited after 72.05s with no OOM and discarded credentials.

Purge confirmation now distinguishes an exact lookup miss from an
HTTP 404 returned by the listing endpoint. A Trash scan confirms
absence only after every expected page returns consistent metadata,
unique IDs and the reported total. A failed read after a purge POST
retains the pending intent and requires a fresh GET-only review.
The baseline falsely recorded completion in all six failure cases.
The new SDK regression kept the intent in every case and found the
exact ID on page two of a 106-entry Trash fixture. The full SDK race
suite passed in 27.614s. The focused Linux GC and purge race suite
passed in 164.342s with vet and a CLI build. The sealed `02fed25`
Linux race, vet and build completed in 1077.61s, including 418 named
ChunkFUSE passes and 83 gated skips.

The stricter `02fed25` CLI also rechecked the same two completed
transactions on a fresh native Docker copy. The real active
and Trash listings satisfied the new proof. Both recover commands
reported complete with four original source IDs and three protected
finals. The run used normal TLS, took 62.89s and made zero cloud POSTs.
The original ledger and every non-ledger byte matched. The copy's
ledger reached 4779344/20000000 bytes over 224 attempts. Both larger
GC controllers verified their local inputs with this artifact.

The removal proofs also scan the original active parent by exact
provider ID, even when that ID now has a different basename. The
active listing and Trash share the same consistent-page validation.
The two new regressions showed false completion on the baseline
when the active listing was incomplete and when the original ID
was visible under another basename. Both cases now preserve the
pending intent. The restored-ID case also verifies path reuse and
blocks a second POST. The full SDK race suite passed in 27.186s.
The focused Linux GC and purge race suite passed in 168.733s,
with vet and a CLI build.

The `1d9bacc` CLI passed both completed purge rechecks on real SberDisk
in 64.81s. It used normal TLS, no SDK writer and zero POSTs, rechecked
four source IDs and three protected finals, and verified the original
volume byte-for-byte. The isolated clone kept every non-ledger byte;
its transfer ledger reached 4779344/20000000 bytes over 224 attempts.
The runtime exited with no OOM and discarded its temporary credential.

### Two stock clients on shared ext4 staging

The private ext4 runner's `shared-stock` mode starts two unmodified
Transmission processes and one production CLI FUSE mount. The two
loopback webseeds generate distinct torrents with 92274676 total bytes
without storing seed files. Namespace state lives on a 16 MiB image with
11157504 bytes initially free. The two torrents share a 6291456-byte
staging budget, 1 MiB blocks, four network permits and an 8 MiB/s cap.
The queue and offline cloud emulator use separate paths outside the
small staging filesystem. Docker limits are 2 CPU and 2 GiB.

Both clients entered the webseed barrier and confirmed source blocks
before either completion callback. Peak sampled ext4 consumption was
6664192 bytes. The two callback jobs completed automatically and two
independent CLI plans verified both full final SHA-256 digests and 234
source objects. The cold kernel FUSE mount passed six ranges and `EROFS`
for both files. The race test passed in 208.02s. The ext4 ENOSPC regression
and `go vet` passed and both images released their mount and loop device.

The first run proved overlapping staging and both publications. Its
independent plan was refused because the test's output parent lacked the
required private mode. The corrected run created a mode-0700 parent.
The existing single-torrent 112 MiB test passed separately in 172.34s
after the test helper reuse, with 69 source objects and a cold remount.
Sustained SSD testing and real-provider acceptance of this workload remain
open.

The runner's `shared-stock-large` mode passed under race in 730.56s with
two stock torrents of 293601268 bytes in total, one 64 MiB ext4 image,
and a shared 25165824-byte staging cap. Each client had confirmed blocks
before either completion callback. The overlapping sample showed eight
and fourteen blocks. Peak sampled ext4 usage was 25731072 bytes out of
57311232 initially free. Independent plans verified both full final
digests and 461 source objects. Six cold ranges and `EROFS` passed. The
2 GiB container measured a peak of 1549017088 bytes including page cache
and build processes, with zero OOM events. The image released its mount
and loop device. FUSE vet passed.

The opt-in `shared-stock-endurance` profile processed two unmodified
stock clients with 637534196 total bytes under the race detector in
1877.58s. A separate 96 MiB ext4 image provided the staging filesystem.
The shared payload cap was 33554432 bytes and sampled ext4 usage peaked
at 34508800 bytes. Both clients made overlapping progress with 17 and 16
confirmed blocks before either callback. Both automatic finals passed
independent full SHA-256 and the plans verified all 1220 retained source
objects. Six cold ranges and EROFS passed. The runner released the exact
mount and loop device, and vet passed.

The 2 CPU and 2 GiB cgroup reported a peak of 2147737600 bytes across
103 samples, including page cache. It reported zero OOM events and kills.
The provider was a local store. Live multi-torrent endurance and the full
target-host resource gate remain open.

The opt-in two-stock native-disk profile covers two simultaneous real
Transmission processes writing 243269620 bytes through one mount. Its
network-disabled run passed in 303.16s. Both clients committed sources
before either callback, with an overlapping sample of eight and 35
blocks. The 64 MiB shared staging cap gave a sampled physical peak of
68399104 bytes. Exact retained-reference review proved 113 source
objects and both final digests. Six cold ranges and EROFS passed.

The sealed `3b33047` owner and test binary passed the same 232 MiB
profile on a fresh native Docker volume with the network disabled.
The host run took 322.02s. Both clients had eight and 25 confirmed
blocks at the overlap check. Both full final hashes, all 116 retained
source proofs and the cold mount checks passed. The 64 MiB shared payload
cap held with 68407296 sampled physical bytes. Both helpers ended, no
mount remained, and the runtime exited without OOM. The planned live
run uses those same verified binaries in a separate SberDisk scope.

The first native test completed both publications but its verifier
expected a temporary source object for every logical block. Staged
publication can write some final bytes directly from local staging.
The verifier now compares each retained current and retired reference
against the independent plan. The ext4 regression also passed in
196.57s with 208 source proofs and released its loop device. The Docker
runtime exited without OOM and vet passed. The real-provider version is
guarded by the explicit test scope and write authorization. Its live
result remains open.

The sealed `bdc16ae` archive passed the full network-disabled Linux
race and vet suites for the root, rclone and ChunkFUSE modules and built
the CLI and helper. The host run took 1084.03s. ChunkFUSE completed in
989.756s with 414 named passes and 83 gated skips. The subsequent
rclone range change has its own full rclone module and live read proof.

### Bounded reads for torrent piece verification

The mounted queue now gives staging its own pass. When a staging deadline
lands between blocks after confirmed progress, the Volume keeps that
progress and the queue retains its pending job. The next pass resumes the
remaining durable stage. Once staging has finished, a fresh pass verifies
the pieces and commits the seal. Publication has its own following pass.
An uncertain upload intent still blocks at the existing reconciliation
boundary.

A paced two-block regression previously failed at a 250 ms pass deadline.
It now confirms one block before yielding, reopens the original Volume,
commits the remaining stage, and verifies and publishes the full file in
separate passes. The regression checks the original job bytes and the
first block's identity across restart. The focused race suite with stock
and SIGKILL scenarios passed in 48.666s. Vet and the CLI build passed.

The isolated stock and kernel run with the split passes and 64 MiB staging
passed under race in 520.90s. The independent review verified all
268435419 final bytes, 254 source objects, cold ranges and EROFS. The owner
admitted 2701197276 application bytes. Peak sampled namespace allocation
was 67952640 bytes. This run used the loopback provider.

The full default ChunkFUSE suite on `e9bd3e8` passed under race in 923.811s
with 373 named passes and 69 gated skips. Vet and the CLI build passed.

Mounted staging now checks the worker's 500 ms scheduling interval between
verified blocks. The current block retains its IO context and recovery
contract. At the next safe boundary the worker releases namespace admission
and rechecks the job on another turn. The paced regression proved another
file could commit a write and `fsync` while the first job was still staged.
The earlier split-pass build drained both remaining blocks under the same
lock. The new regression passed in 5.17s. Focused stock, FUSE, completion
and crash cases passed under race in 46.644s, and vet and the CLI build passed.

The two-client kernel test stages a 393229-byte single-file torrent and a
114020-byte multi-file torrent through stock Transmission. While the first
job is flushing, a descriptor for the second torrent commits a write and
`fsync`. The old worker drained the first stage before the second write
could commit. The new worker left 16 staged records at the observed
boundary. The loopback run also verified nine source objects, the three
ordinary finals, cold reads and `EROFS`. It passed under race in 53.46s.
The focused group passed in 79.411s. Vet and the live helper build passed.

The full production-code baseline on `c27cb19` passed under race in
953.595s with 373 named passes and 69 gated skips. Vet and the CLI build
passed. The two-client harness was validated separately in `9fa2c23`.

The fresh real SberDisk run used the same two stock clients and the actual
CLI. The second descriptor completed its write, `fsync` and readback while
the first torrent had two confirmed blocks and 20 staged records. Both
jobs then published automatically. One GET-only plan verified the first
final and seven sources. The second planner returned a generic refusal,
so the initial run retains its failed review result after 771.42s. Three
finals and nine sources were retained, with twelve SDK receipts and no
pending markers. Its ledger reached 3095130/20 MB and 56 operations.

A separate nil-writer run verified the second job's two final IDs, two
source IDs, sizes and SHA-256 values. Cold kernel FUSE read all three
finals totaling 507249 bytes and returned `EROFS` for write-open. The first
plan and all other non-budget evidence were byte-identical. The review
passed in 195.81s and the same ledger reached 3930046/20 MB and 77
operations. Both runtimes exited without OOM or a mount and discarded
their temporary credentials. Peak memory was 88166400 and 23699456 bytes
respectively. The fresh scope retained every confirmed object.

After flushing staging, completion can use the existing ordered read-ahead
for clean files above 32 MiB with blocks up to 2 MiB. The stream verifies
each immutable block and emits it in logical order for SHA-1 piece checks
and the per-file SHA-256. It reserves 24 MiB against the shared finalization
budget, shares the source GET limit and pins its source generation until
close. Closing joins the readers before returning the pin and reservation.
The transfer ledger retains any payload admitted before cancellation,
including read-ahead. The failure path preserves read and close errors
for the owner diagnostic.

The regression gated two reads on one another, verified the whole stream
and checked the shared reservation and pin before and after close. It
also canceled a held GET and checked that the RAM, permits and snapshot
pin were returned. ChunkFS race passed in 34.258s and vet passed.

The focused FUSE race run passed in 669.491s, including both SIGKILL
matrices, the stock cleanup lifecycle and the 256 MiB kernel case. The
large case took 605.69s and independently checked the full 268435419-byte
final, 335 source objects, cold ranges and EROFS. Sampled namespace state
peaked at 34160640 bytes. Vet and the current CLI build passed. These
verification-stream results are offline. The fresh live 256 MiB actor
started from its previously sealed binary.

## Shared staging comparison

The two staging fixes were checked against the same 268435419-byte fixture
with 2 MiB blocks. The offline stock and kernel test passed in 618.58s.
The owner admitted 3334537180 application bytes, 404750336 fewer than the
previous run. The independent plan verified 353 source objects, down from
417. It confirmed the full final digest, cold ranges and EROFS. Peak sampled
namespace allocation was 34074624 bytes. This is one offline comparison
with a virtual webseed. Provider timing and traffic are measured separately.

The staging build passed full `go test -race -count=1 ./...` in root
(630 named passes, 10 skips), rclone (57, 2) and chunkfuse (362, 65).
Chunkfuse took 937.837s. All three `go vet ./...` checks and the current
CLI build passed before the verification retry was added.

### Matched 256 MiB staging allowances

Two offline race runs on `e8390f2` used the same 268435419-byte stock
torrent, 2 MiB blocks, and 2 CPU and 2 GiB container limits. The 64 MiB
variant changed only the test's staging allowance. Both runs independently
verified the full final SHA-256, source objects, cold ranges and EROFS.

| Staging allowance | Run time | Owner application bytes | Source objects | Peak sampled namespace bytes |
| --- | ---: | ---: | ---: | ---: |
| 32 MiB | 605.16s | 3158376412 | 328 | 34041856 |
| 64 MiB | 495.76s | 2573271004 | 237 | 67883008 |

The larger allowance used 585105408 fewer owner application bytes and
produced 91 fewer source objects in these runs. It used 33841152 more
sampled namespace bytes at peak. Both runs used a loopback provider.

The caps are experimental admission policies. Provider capacity, 512 MiB,
GiB and large multi-file cases need independent measurement. Interrupted
large transfers and endurance also remain separate acceptance gates.

### 128 MiB staging checkpoint with signed GET retry

The offline 256 MiB stock and kernel FUSE test on `c1d9874` used 128 MiB
of staging and retained the 2 MiB block size. The larger staging cap was
set in this test fixture. The run passed in 407.25s. Independent review
verified the entire 268435419-byte final, 174 source objects, cold kernel
ranges, and `EROFS`. The owner admitted 2170617820 application bytes and
peak sampled namespace allocation was 135802880 bytes. The rclone race
suite and vet passed separately.

The same helper and CLI binaries started a fresh real-provider attempt
with the existing 6 GB cumulative transfer ceiling and verified TLS.
The measured offline traffic plus the independent review allowance was
2810249143 bytes.

The real run stopped at 65.6% after 351.88s. The first logged failure was
HTTP 502 on the multipart POST. The mounted state held six committed
blocks with matching receipts and one unresolved SDK version-2 marker.
The marker's complete source digest and the Volume's intent matched the
exact 2 MiB block rebuilt from 22 staged records. Host verification
matched all 1304 staged records and their 134099104 bytes against the
seed, across 103 dirty blocks. The job remained registered with no final
intent. The cumulative ledger was 27262976/6 GB in 13 operations. The same
owner and stock client exited with no mount or OOM. Peak memory was
282034176 bytes and the temporary credential was discarded.

A separate GET-only audit on a copy took 18.41s. The exact name was absent
from the provider's parent listing. The audit used zero file-payload GETs.
The transfer ledger, SDK marker, manifest, staged records and queue remained
byte-identical. The audit runtime exited without OOM and discarded its
temporary credential. The multipart outcome remains unknown and the
original scope stays preserved. Uninterrupted acceptance remains open.

### Read-only mount with an absent pending block

The SberDisk multi-file read-only mount first tries the existing exact
pending-block recovery. When the provider's exact file lookup returns
404, the mount exposes the committed refs and acknowledged staged
records. The kernel enforces `EROFS`. The upload intent and SDK marker
remain available for later review. Writable startup and cleanup planning
still require resolved dependencies. Other provider errors retain the
existing startup behavior.

A verified loopback TLS peer consumed one multipart POST and returned
502. The older kernel FUSE mount refused the staged bytes after the
exact lookup found the name absent. The new read-only mount returned
the exact staged bytes and `EROFS`, with the manifest and SDK marker
byte-identical. Writable startup refused the unresolved block and the
multipart count remained one. The focused FUSE race suite passed in
89.206s. It covered the previous confirmed-block recovery, stock staging
and the multipart-response SIGKILL cut. FUSE vet and the CLI build passed.

The real-provider CLI on `d61d427` passed a separate read-only test on a
copy of the 128 MiB staging scope in 38.45s. After the exact target was
absent, the kernel returned the full 2 MiB block with the retained SHA-256
and refused a write with `EROFS`. One startup verification reservation
advanced the ledger to 29360128/6 GB in 14 operations. The manifest, SDK
marker, all 1304 staged records, queue and stock state stayed byte-identical.
The mount was absent, the same owner and runtime exited, peak memory
was 167911424 bytes, no OOM occurred, and the temporary credential was
discarded. The original unknown POST and failed stock run stay preserved.

### Local rotation of an unresolved block generation

`plan-pending-block-rotation` and `apply-pending-block-rotation` are
unmounted CLI actions for one known local file. They take `-backend=sberdisk`,
`-multi`, the original `-state`, `-completion-queue`, `-sdk-journal-dir`,
`-file`, and the original block and staging limits. A private external
file supplied as `-pending-block-plan` receives the plan. Apply requires
that same file and its exact `-pending-block-plan-sha256`.

Planning checks the namespace, queue, cumulative ledger, manifest and
SDK marker under the original owner locks. The acknowledged local records
must reconstruct the pending block and match the Volume intent SHA-256.
The scoped version-2 SDK marker must agree on size and any recorded source
hash. The SDK can leave this hash empty when a session or partial body
fails before it has consumed the full source. Without an explicit proof file,
the local action requires a block without a committed predecessor. With
`-pending-block-predecessor=/private/predecessor.bin`, it accepts a private
regular file of exactly one block, rejects symlinks and public permissions,
and verifies the full bytes against the predecessor SHA in the manifest.
The proof file must be outside state, queue and SDK journal. The predecessor
key/SHA and proof path are included in the exact plan. Both planning and
apply overlay the acknowledged records in sequence and require the resulting
full block to match the pending intent SHA. Neither action fetches a missing
predecessor or calls the Store; obtain and budget any independent download
separately before planning. Apply atomically records the old
unresolved intent and marker fingerprint in manifest version 3, then
advances the sequence.
The SDK marker remains in place. A separate flush can use a different
immutable key. Version-3 manifests fence old readers and keep cleanup
blocked while they hold an unresolved old generation.

The stopped `ba2ca21` 1 GiB fixture held a pressure-selected pending
block behind the first staging record. Twelve durable records independently
reconstructed the exact 2 MiB intent with no committed predecessor.
Rotation review now finds the acknowledged records for that block
anywhere in the journal. The regression reproduced the old refusal,
then verified local rotation without Store I/O, the original flush order,
a distinct committed key, and all acknowledged bytes. The focused and
full Linux ChunkFS race suites passed in 1.394s and 61.454s. ChunkFS and
FUSE vet and the CLI build passed.

The sealed `a449c93` CLI then planned and applied that rotation on a
new copy of the original 1 GiB Docker volume with networking disabled.
The previous CLI refused the same checkpoint. The review preserved the
original volume, all 2048 staged records, the uncertain SDK marker, the
queue and the ledger at 1652555776 of 24000000000 bytes in 788 operations.
The selected manifest alone advanced its sequence and recorded the
superseded intent. The first controller stopped after planning because
it compared the raw manifest hash to the CLI's canonical hash with a
newline. The corrected separate copy passed in 15.69s, with the runtime
exited and no OOM. The original 50.8% stock actor remains failed.

A one-use provider helper on a new copy issued one session POST and one
multipart POST for the exact next generation. The local manifest committed
the 2 MiB block at index 249, pruned its twelve staged records, kept the
old marker, and retained 270 confirmed receipts. The writer controller
failed in 37.88s after the commit because its check treated an index into
the sorted key list as a logical block number. The consumed writer was
left stopped. No repeat POST was made.

An independent nil-writer GET matched the committed provider ID, size and
every byte against the original SHA-256 and confirmed that the earlier
unresolved key was absent from the listing. This had 14 verified TLS
responses, zero POSTs and byte-identical non-ledger evidence. The helper
passed within the 27.80s review. Its controller failed comparing the
persisted ledger schema to in-memory statistics. Separate local readback
matched the scope, limit and counters, at 1658847232/24000000000 bytes and
791 operations. Both controller failures remain in the record. The
runtimes exited without OOM and discarded their temporary credentials.

A cold read-only FUSE mount of the same retained checkpoint then passed
in 53.78s. Three 256 KiB torrent pieces came from the verified new block
and one from untouched local staging. All matched the original torrent
hashes. EROFS, clean unmount and byte-identical non-ledger evidence passed.
One additional 2 MiB GET advanced the carried ledger to 1660944384 bytes
and 792 operations. The runtime exited without OOM and discarded its
temporary credential. The full partial torrent bitmap remains unverified.

The unit test retained an old object whose successful write response
was lost, rejected a stale plan, applied the exact local transition,
reopened, and verified one new upload under a different key. Ordinary
final publication succeeded and cleanup refused the unresolved old key.
The full root race suite and vet passed. The focused FUSE race suite
passed in 111.010s with lifecycle rotation, cleanup fences and read-only
recovery. CLI build and FUSE vet passed. A sealed `ad354b3` source snapshot
and its prebuilt CLI passed the complete offline FUSE race run in 946.383s,
with 378 named passes, 74 gated skips and a successful vet run. An earlier
run against the changing workspace recorded two CLI build failures while
the sources were being edited. Both tests passed on the sealed snapshot.

The actual CLI used a separate copy of the retained 256 MiB state for
plan and apply. Docker had no network and no credentials. A wrong SHA-256
was refused. The correct plan changed only the expected manifest fields
in 12.86s. The 1304 staging records, old marker and receipts, queue and
ledger at 29360128/6 GB in 14 operations were byte-identical. The source
volume was mounted read-only and retained. The local action did not
publish the file.

The first provider proof stopped in 60.83s on a test HTTP guard that
required the SDK source SHA-256 before the session POST. The SDK only
writes that checksum while streaming the multipart body. The guard rejected
the request before delegating the session POST. The actor retained its
second pending intent and an exact size-bound SDK marker with an empty
source hash. It added one 2097152-byte reservation to the existing ledger
for a total of 31457280/6 GB in 15 operations. The runtime exited without
OOM and discarded its temporary JWT. This actor and its key stay retained.

A separate no-network copy exercised the early-marker path in 27.00s.
The previous CLI refused it. The new CLI also refused the wrong plan hash,
then applied the exact plan and changed only the manifest. It preserved
both marker files and all six receipts, acknowledged staging, queue records
and ledger byte-for-byte. The planned third immutable key differs from both
archived keys. The local step issued zero cloud requests. FUSE race checks
for the read-only mount, local lifecycle rotation and cleanup CLI guards
passed in 6.789s. FUSE vet and the updated CLI build passed.

On a separate real-provider copy, the third key was absent before upload.
The 2097152-byte flush passed in 114.81s with one session POST and one
multipart POST over verified TLS. The Volume committed the block after a
full GET and a separate nil-writer SDK client verified the same provider ID,
size, receipt and SHA-256 with its own full GET. The 22 local records for
that block were removed after commit. All other staging, queue records, old
receipts and both earlier marker files matched the starting bytes. The
ledger reached 37748736/6 GB in 18 operations. Peak container memory was
161968128 bytes. The actor exited without OOM and discarded its JWT.

A different cold, nil-writer mount of the actual CLI verified 544 of 1024
torrent pieces, 142606336 complete bytes, and returned EROFS for a write
open. It read all seven committed block objects through the verified API
and matched the original torrent metainfo checksums. It passed in 96.59s.
The original resume file, both unresolved markers and all non-budget state
were byte-identical. The cumulative ledger reached 52428800/6 GB in 25
operations. The mount was absent before container exit, all helpers were
terminal and the temporary JWT was discarded. This checkpoint covers block
recovery and cold partial-torrent reads. Full stock resume, publication of
this torrent and a healthy fresh 256 MiB provider run remain open here.

### Connection failure during the stock resume

Stock Transmission opened a separate copy of the proven resume state
through the actual writable kernel FUSE mount. It transferred 48758784
bytes from the bounded loopback seed and reached 83.7%. At 358.02s the run
stopped with EIO. The first provider diagnostic identified the upload
session stage and the connection phase with no HTTP status. The transport
error did not identify a more specific cause. The job stayed registered
with no final and one new pending block. All seven earlier receipts, both
earlier markers and the original stock state remained byte-identical. The
stopped state held 14 committed sources and 1301 staging records totaling
134099088 bytes. The expected 2097152-byte pending block matched the Volume
SHA-256 using 20 retained records. The ledger reached 83886080/6 GB in 40
operations and peak memory was 240799744 bytes. The owned processes exited,
the mount was absent and Docker discarded the temporary JWT.

A separate read-only copy verified that the exact pending name was absent
from its provider parent listing and that the final path was absent. It
passed in 24.69s with zero payload reads. Every file and the cumulative
ledger matched byte-for-byte. Absence confirms the visible provider state
at observation time. It does not settle the earlier session or authorize
its replay. Retain the stopped writer and all three markers.

The SDK upload transport now retries one failed dial within a shared
30-second deadline when the dial returned no connection and the error is
a typed dial failure. The HTTP request keeps its existing single dispatch
and journal. The offline SDK fixture proved two dial attempts and one
session POST, followed by durable quarantine after a 502 response. A read-
only real upload-host probe passed in 9.47s after a synthetic first dial
failure. It made one provider GET with verified TLS and received HTTP 405.
The Docker runtime exited without OOM and discarded its temporary JWT.
The root race suite and vet passed. Focused FUSE race tests for the
read-only mount, cleanup gates and safe dial diagnostics passed. FUSE
vet and the CLI build passed. The rclone race and vet check passed on
the preceding `5347521` checkpoint.
This exercises the connection retry. The original actor's underlying
connection error was not classified as a typed dial failure. Full stock
resume and fresh uninterrupted 256 MiB and 512 MiB runs remain open.

### Stock completion hook followed by HTTP 502

The updated actual CLI planned and applied a local rotation of the next
pending block in 12.69s on a separate no-network copy. The wrong plan
hash was refused. The exact apply changed only the manifest, kept all
three prior markers and preserved 83886080/6 GB in 40 operations.

On a different real-provider copy, stock Transmission reported 100% and
ran its original completion callback. The loopback seed sent 42467291
bytes within the reviewed cap. The owner stopped in 568.80s after HTTP 502
at upload-session creation, before publication. The queue is blocked and
the manifest holds no final. It has 28 confirmed sources and 1305 staged
records totaling 134099088 bytes. The new pending block's 13 retained
records contain 1310720 bytes. Reconstructing the sparse block with its
zero-filled gaps matched the complete 2097152-byte intent SHA-256. The
old receipts, all three earlier markers and original stock files matched
their starting hashes. The actor stopped at 144703488/6 GB in 69 operations
with peak memory 252874752 bytes. The mount was absent, the helpers were
terminal and Docker discarded the temporary JWT.

A separate verified-TLS GET audit passed in 24.66s. It observed that
the exact pending object and final path were absent, with no payload GET
and every local file and ledger entry byte-identical. The blocked job and
all four marker files are retained. The new TCP retry is limited to
connection establishment and does not replay the received 502 response.

On a separate copy, the actual CLI cold-mounted read-only and verified
694 of 1024 pieces against the original torrent metainfo, totaling
181927936 bytes. The set includes all 544 pieces from the prior cold
checkpoint. This mount exposed the acknowledged staging, returned EROFS
for a write open and retained the blocked job, manifests and all four
markers. The run passed in 254.58s, with 28 committed-object payload GETs
and one metered unsuccessful pending lookup. The cumulative ledger reached
205520896/6 GB in 98 operations. All non-budget files matched byte-for-byte.
The mount was absent, all helpers exited and Docker discarded the temporary
JWT. The full final remains absent. The pieces that still need verification
or download account for 86507483 bytes of the torrent length.

The sealed `80e25f1` source and CLI passed the full offline FUSE race suite
in 960.226s with 378 named passes and 74 gated skips. FUSE vet and the rclone
race suite and vet passed in the same no-network Docker run. Total host
time was 982.03s.

### Saved stock progress can falsely report seeding after a failed write

The local rotation for the 694-piece checkpoint passed in 13.94s. It
changed only the manifest and retained all four journal markers and the
205520896/6 GB ledger in 98 operations. A separate copy mounted with
the existing stock resume file and a 4 MiB Transmission cache. The stock
client reported seeding throughout the observed run. The completion hook
never ran. The live runtime reached its 6350-second container deadline,
then exited without OOM. That container exit does not establish graceful
helper shutdown or pre-exit unmount.

The stopped Docker volume was copied and checked against all 1366 original
input file hashes. Every original matched, including the ledger. The job
is still blocked. The manifest has 28 committed sources, 1305 staged records
and no new pending or final intent. This actor did no budgeted payload I/O.
The earlier independent kernel read had proved only 694 complete pieces.
The existing resume file and the actor evidence are retained.

A fresh Transmission profile on another copy also reported seeding, then
ran the callback. It sent zero webseed bytes and did not advance the
manifest write sequence. The previous CLI uploaded 16 additional source
blocks from staging before the controller stopped the stock client. The
run took 700.38s. The stopped state contains 44 source receipts, 1047
staged records totaling 107884688 bytes and the original four unresolved
markers. No new pending block or final exists. The queue is pending and
the ledger is 276824064/6 GB in 132 operations. The helpers exited, the
mount was absent and Docker discarded the credential tmpfs.

### Fully verify existing files in a fresh Transmission profile

On a local Linux disk, Transmission 4.0.5 opened a sparse 268435419-byte
file containing the exact first 256 KiB torrent piece and zeros elsewhere.
With a fresh profile in `fast` mode it reported seeding and invoked the
completion callback. With `full` it verified the file, reported incomplete
download progress and left the callback untouched. Both commands included
`-v`. The first piece SHA-1 matched the original torrent; the test ran
without a network.

Set `"torrent-added-verify-mode": "full"` in the stopped client's fresh
profile before starting a recovery against existing mounted files. Keep
the original resume files for review. Transmission 4.0.5's fast-mode seed
check combines expected file size, modification time and the first piece.
The CLI starts the torrent before its subsequent explicit recheck, so
the profile setting also guards that startup decision. The mounted
completion worker still verifies the full metainfo before publishing.
[Transmission settings](https://raw.githubusercontent.com/transmission/transmission/4.0.5/docs/Editing-Configuration-Files.md) ·
[Torrent startup](https://github.com/transmission/transmission/blob/4.0.5/libtransmission/torrent.cc#L886-L959) ·
[CLI startup](https://github.com/transmission/transmission/blob/4.0.5/cli/cli.cc#L268-L287).

The separate real 256 MiB run with a fresh `full` profile performed the
recheck, wrote missing bytes and reached 92.6%. It stopped after the local
webseed refused more payload at its fixture allowance. The seed
receipt recorded 103251968 bytes delivered against the 103284699-byte
ceiling. The callback and final were absent. The controller sent SIGINT
to the exact stock PID and observed normal exit for all three helpers.
The mount was absent, Docker exited without OOM and discarded its JWT.
The run took 2277.47s with peak memory of 295751680 bytes.

The stopped volume has 50 current source receipts, 2026 staged
records totaling 194113680 bytes and a blocked job. The 44 earlier
receipts and four uncertain markers matched byte-for-byte. There was no
new pending upload. The saved stock bitfield reported 15182 blocks.
The cumulative ledger was 511705088/6 GB in 244 operations. This run
retains its failed acceptance outcome and provides a new bounded
checkpoint for resuming the saved stock profile.

Stock then resumed the saved profile and reached 100% using 19693531
new webseed bytes. The callback left the original job pending with one
attempt. The controller expected a regular marker file while the hook
created a directory. It stopped the owner before publication and reported
a missing callback. The stopped state confirms the directory and the
pending job. Future controllers check the directory marker.

The interrupted harness took 622.48s and preserved the earlier receipts
and four uncertain markers. There are 58 current sources, 2026 durable
records totaling 194670699 bytes, and no pending block or final. The
ledger is 583008256/6 GB in 278 operations. Peak memory was 289767424
bytes. The helpers exited cleanly, the mount was absent, and Docker
exited without OOM and discarded the credential.

A separate owner then processed the saved pending job and verified the
268435419-byte final in 1980.80s. The version-4 manifest discarded its
staged records and retained all 58 sources and four uncertain markers.
The original SDK and stock files matched. The ledger was
1484783542/6 GB in 456 operations, and peak memory was 291213312 bytes.
The owner exited cleanly, the mount was absent, and Docker exited
without OOM and discarded the credential.

### Publish directly from verified staging

Ordinary large files above 32 MiB with block sizes up to 2 MiB can retain
acknowledged staging through piece verification, the durable namespace
seal and final upload. The staged source uses the same ordered read-ahead
and independently checks immutable block and record digests. The mounted
worker releases namespace admission during the read and rechecks each
original file identity and revision before the seal. When needed it frees
enough staging for one block of shared admission before verification.
Sealed bytes count against the shared limit without locking the active
finalizer, and sealed fsync can acknowledge their existing durability.

The version-4 manifest freezes these records with the ordinary route.
The finalizer uses at most a 40 MiB application reservation. It keeps
the records through an unconfirmed final outcome. Only verified readback
can commit a new read source and release staging. A later read then uses
the ordinary final and its existing publication receipt. Older owners
refuse the new volume format. Committed and retired cloud chunks retain
their original references and cleanup authority.

On disk, the race test for a lost applied reply reopened the original
staged bytes, recovered the exact final and released the records with one
original final call. ChunkFS race passed in 39.630s. The namespace, queue
and batch focused races passed, including the shared staging admission
test. FUSE vet and CLI build passed. The first budget test fixture needed
an initialized namespace seal map. The corrected suite passed.

An initial stock/kernel offline 256 MiB run passed in 496.13s with an
independent full SHA-256, 258 original sources and three cold ranges.
Peak sampled state was 34091008 bytes.

The sealed headroom build passed the same offline 256 MiB check in
505.04s. The independent read checked all 268435419 final bytes, 263
sources, the three cold ranges and `EROFS`. Peak sampled namespace
allocation was 34045952 bytes. The 112 MiB fixture with a 96 MiB stage
passed on the same build in 78.47s. It retained 815 records at the
callback, 10 cloud sources and a version-4 final manifest. The full
117440549-byte SHA-256, cold ranges and `EROFS` matched. Peak sampled
state was 101122048 bytes and owner admission totaled 310509606 bytes.

The current CLI on a separate real copy of the false callback stopped at
source integrity verification in 60.06s. All manifests, the four SDK
markers, 44 receipts and stock files matched byte-for-byte. Only the job
status and the cumulative ledger changed. There was no new upload or
final. Three 2 MiB GET reservations advanced the ledger to
283115520/6 GB in 135 operations. The same helpers exited, the mount was
absent and Docker discarded the credentials. Full live publication with
the direct staged path then passed in a fresh 112 MiB scope.

### Real staged publication at 112 MiB

Stock Transmission, the production FUSE CLI and the real SberDisk API
passed in 1744.98s on a native Linux Docker volume with verified TLS.
The stock callback found 827 staged records. The version-4 final manifest
kept the same ten verified cloud source references and released the stage.
Independent GET verified all 117440549 final bytes, the provider identity,
and ten source IDs, sizes and SHA-256 values. A separate cold kernel mount
matched three ranges and returned `EROFS` for a write open. Both helpers
were terminal, the mount was absent, Docker exited without OOM and discarded
the temporary JWT. Host time was 1753.03s.

Peak memory was 299868160 bytes and peak sampled namespace allocation was
101187584 bytes with a 96 MiB per-file staging ceiling. The virtual webseed
used zero seed disk bytes. Account quota observation rose 138412069 bytes,
equal to the final plus ten 2 MiB sources. The final cumulative ledger
was 448888943/2 GB in 76 attempts. This checkpoint retained the independently
reviewed sources for the subsequent cleanup test.

### Cold kernel lookup reports the persisted size

The cold lookup regression returned zero bytes for a persisted 9493-byte
sparse file on the previous build. The corrected kernel lookup and
`stat` agree on 9493 bytes. The focused kernel check passed in 1.063s.
Namespace race passed in 1.535s, and FUSE vet and CLI build passed.
The sealed `8072570` baseline passed the complete default ChunkFUSE race
suite in 907.221s, with 391 named passes and 74 gated skips. Root and rclone
race and all three vet checks passed in the same offline Docker run. Total
host time was 994.01s.

### Reproduce the staged publication profile

Set `SBERDISK_LARGE_STOCK_STAGED=1` for the existing large stock fixtures
to exercise publication with records still in staging. The 112, 256
and 512 MiB fixtures use per-file stage ceilings of 96, 128 and 192 MiB
and one additional 2 MiB block of shared headroom. The larger fixtures
also keep their existing size-specific opt-ins. The ordinary CLI and
default test limits are unaffected.

The profile requires at least one staged record at the completion
callback. The existing proof checks that the final manifest is version
4, that the same sources remain after publication and that all final
bytes and cold ranges match. The report includes both stage ceilings.
The 112 MiB fixture passed under race in 96.98s with 821 staged records,
10 verified sources and 101171200 sampled namespace bytes.
The 256 MiB fixture passed under race in 265.37s with 1313 staged records,
74 verified sources and a version-4 manifest. Independent review matched
all 268435419 final bytes and the three cold ranges. The write open
returned `EROFS`. Sampled namespace allocation was 135680000 bytes
and owner admission totaled 1312882652 application bytes.
The 512 MiB fixture passed under race in 612.98s with 1898 staged records
at the callback and a version-4 final manifest. Independent proof checked
536870875 final bytes, 187 sources, three cold ranges and `EROFS`.
Sampled namespace allocation peaked at 203878400 bytes. The owner admitted
3019964380 application bytes. This run used an offline provider under
2 CPU and 2 GiB. FUSE vet passed. Live acceptance at this tier is still open.

### Manual GC initial source review

The first independent review of a manual GC execution now uses the
existing planner's bounded source workers. The network gate, four-worker
ceiling and 8 MiB block window apply to this phase. The execution still
compares the full approved plan before creating the transaction and runs
its separate pre-delete proof.

The regression holds two source GETs and corrupts the first. The old
serial path reached the test deadline with one request active during the
proof. The new path cancels and joins the peers, creates no transaction
and preserves the original manifest. The focused GC, purge and owner
cleanup race suite passed in 176.234s. Vet and the CLI build passed.

### Interrupted final stream before source pruning

The 112 MiB manual GC passed the first two full proofs and stopped on an
unexpected EOF in the final read immediately before pruning. The original
actor took 1748.98s and saved the blocked transaction with zero delete
attempts. The final remains verified, all ten sources are live, and the
original SDK journal bytes match. The ledger reached 843153630/2 GB in
143 operations. The mount was absent, the helpers ended, and Docker
exited without OOM and discarded the credential.

The exact-plan continuation passed in 1765.53s. It sent the first
soft-delete for each of the ten reviewed sources and confirmed all ten.
The manifest is final-only, the original SDK upload receipts match and
the ledger reached 1099006248/2 GB in 197 operations. Peak memory was
28897280 bytes. All helpers exited, the mount was absent, and Docker
discarded the credential. The ten objects entered Trash for the
separate purge review.

The initial pruning check can now reopen one EOF-interrupted final from
byte zero. It uses the same durable ledger for both whole-object
reservations. The full hash and close-time identity still gate pruning.
An error during close after a short read preserves that evidence and
prevents a retry. Repeated EOF and exhausted budget leave the original
manifest and source set intact. The tests use a physical local namespace
and a truncated stream. ChunkFS race passed in 40.118s. Focused FUSE GC
and purge race passed in 156.132s, and both vet checks and CLI build passed.

### 112 MiB final after exact source purge

The GET-only purge plan matched the ten soft-deleted IDs, their sizes
and original final in 980.92s. Execution confirmed all ten permanent
deletions for 20971520 bytes in 1896.42s. The final's full proof passed
and provider available quota increased by exactly 20971520 bytes.
The original execution wrapper reported failure because it expected
the queue binding file to remain byte-identical. The independent
disk audit found exactly the required `PurgeProtocol=1` upgrade, ten
attempted and ten absent receipts for the reviewed IDs, the completed
transaction and the ledger update. The original final manifest, source
receipts and all other prior files matched byte-for-byte.

A separate nil-writer cold kernel mount passed in 78.20s. Three 32 KiB
ranges matched the original virtual source and a write open returned
`EROFS`. The final had zero source references. All non-budget files
matched and the cumulative ledger ended at 1451426199/2 GB in 262
operations. All helpers exited, the mount was absent and Docker
discarded the credentials. The purge had ten confirmed attempts and
its plan is consumed.

### Bounded final proof

Full-stream final verification reads the declared byte count and a
one-byte EOF check. The oversized-response regression supplies the
correct SHA-256 prefix and more than 1 MiB of extra response data.
The verifier returns corruption after the first excess byte. ChunkFS
race passed in 40.183s. The focused kernel stock, crash and GC race
suite passed in 193.169s. Both vet checks and the CLI build passed.

### Fresh 256 MiB stock timeout with a confirmed final receipt

The uninterrupted stock run reached its completion callback at 22:44:51
local time, with a verified job at 22:53:43 and a final intent at
23:07:13. At 23:17:18 the ledger reserved the full final readback.
The 100-minute test controller expired at 23:22:47 while that read was
still unconfirmed. The harness did not prove helper termination or
unmount before Docker exit. Docker reported no OOM and discarded its
temporary credential.

The stopped state has a version-4 manifest with 1325 staged records,
75 source references and one unverified final. Its 268435419-byte
version-2 provider receipt matches the original final SHA-256 and the
verified queue entry. The SDK retained 76 receipts and zero pending
markers. The ledger is 1323302838/6 GB in 379 operations and peak memory
was 324059136 bytes. The original continuous test remains failed.

The complete default race suite on `940063b` passed with 392 named
ChunkFUSE passes and 74 gated skips. Root and rclone race and all three
vet runs passed. Total host runtime was 1009.86s.

The mounted worker now sizes the ordinary publication pass from the
sealed queue entries. Each started 128 MiB grants 30 minutes, with a
minimum of 30 minutes and a maximum of 120. Queue admission and torrent
piece verification retain their 30-minute limits. The regression checks
both sides of the first threshold, aggregate sizes, the 256 and 512 MiB
fixtures and the cap. The fixture timeouts now cover the working phases
and verification at 180 and 330 minutes respectively. The focused
completion, stock and cleanup race suite passed in 489.223s, followed
by FUSE vet and CLI build. The new limits still require a fresh real
stock run for continuous acceptance.

The first independent full GET of the retained verified 256 MiB final
stopped in 696.55s. Its diagnostic groups a differing length, SHA, read
error, or close-time identity proof, so it does not establish which
check failed. The new copy carried forward the GET reservation
1753218961/6 GB in 457 operations and kept every other file byte-exact.
The helpers exited, the mount was absent, and Docker discarded the
credential.

The next independent review used 32 ranges of up to 8 MiB. It checked
all 268435419 bytes and the original SHA-256, provider ID and upload
receipt in 1361.75s. A cold nil-writer FUSE mount matched three 32 KiB
ranges and returned `EROFS` for a write open. Every file other than
the ledger remained byte-identical. The ledger reached
2021752684/6 GB in 492 operations, and all helpers and the mount exited.

Separately, the first GET-only recovery of the fresh run's confirmed
receipt stopped with `unexpected EOF` after 1382.62s. Provider
publication was already confirmed in the SDK journal. The namespace
still had the original unverified final, source references and staging.
Every file other than the ledger remained byte-identical. The ledger
reached 1591738257/6 GB in 380 operations. The mount was absent, helpers
were terminal and Docker discarded the temporary credential.

Large ordinary SberDisk final verification now streams sequential ranges
of up to 8 MiB above 128 MiB. One HTTP body is active per proof and the
existing network pacer regulates bytes as they are read. Each range
charges its own durable reservation. The proof holds the original
provider ID and available creation and revision fields across every
signed range, checks the final EOF and validates the whole-file SHA-256
before committing or settling a matching pending journal marker.

The final range implementation passed the ChunkFS race suite in 41.683s
and the focused ChunkFUSE stock, crash and GC race suite in 199.059s.
Both vet checks and the CLI build passed. The tests cover the exact
GET count, a short range, an excess tail byte, a changed identity and
refusal when the remaining ledger cannot cover the file. On the prior
size-aware build, offline stock 256 and 512 MiB passed full final SHA,
source proof, three cold kernel ranges and EROFS in 270.88s and 636.58s,
with 73 and 190 retained sources respectively.

The actual CLI then recovered the fresh run's confirmed final on a new
copy in 1462.17s. Its 32 metered ranges and two metadata reservations
verified the original 268435419-byte SHA-256 and object identity. The
local final changed only to verified and cleared 1325 staged records.
The earlier receipts, queue and source references remained byte-exact.
Three cold kernel ranges and EROFS passed under a separate nil-writer
mount. The ledger advanced to 1860271980/6 GB in 417 operations,
including the failed long GET and the cold ranges. Both helpers ended,
the mount was absent and Docker exited without OOM and discarded its
temporary credential. The original continuous actor remains failed.

The normal mounted owner completed the original verified queue job on
a new copy in 37.91s. It rechecked the published file with two metadata
admissions, zero payload and no new upload receipt. The manifest, stock
files and SDK journal matched byte-for-byte, and the original job is now
complete. The ledger remains at 1860271980/6 GB, with 419 operations.
The mount and helper exited, Docker reported no OOM and discarded the
temporary credential.

Stock 256 and 512 MiB with the current build passed the offline kernel
profiles in 265.53s and 616.07s. They verified the full expected bytes,
73 and 185 source objects respectively, three cold ranges and EROFS.

The sealed `f5fcb80` full regression passed in 1018.55s. It reported
393 named ChunkFUSE passes, 74 gated skips and successful root and
rclone race and vet checks. A separate verified-TLS loopback then
changed the revision between two ranges of the same ID. The verifier
refused the next body request and failed the final pin. The regression
passed in 1.105s and ChunkFS race in 42.397s, followed by vet.

### Exact HTTP range boundaries

Each large-final verification request now sets both ends of the
interval, including the range starting at byte zero. The SDK requires
HTTP 206, the requested start and end, the original total length and
the expected Content-Length when present. The verifier checks EOF at
each boundary. Truncation or excess data in any range stops verification
before the manifest is marked verified. The existing reservation and
provider identity checks still apply to each range.

Against the retained 117440549-byte provider final, a separate
verified-TLS probe used three bounded 4096-byte requests at the start,
middle and end. All three returned the exact 206 interval and original
seed bytes, with the same ID, size and revision before and after. The
probe took 18.59s, used an independent 12288-byte reservation and had
no access to the original volume. The container exited without OOM
and discarded the temporary credential.

A second bounded read on the same retained final verified the entire
8388608-byte interval starting at offset 8388608. SberDisk returned the
exact HTTP 206 headers, original seed bytes and EOF with unchanged
metadata identity. The GET-only probe passed in 36.08s with normal TLS
and its own 8 MiB reservation.

Linux SDK and ChunkFS race suites passed in 18.740s and 43.407s.
The SDK regressions reject a full response, changed interval or total,
and a mismatched Content-Length for both download paths. ChunkFS tests
also reject extra data in the first interval and in the final interval
without settling the publication. Two ChunkFUSE SDK and kernel loopback
regressions passed under race in 10.808s. Vet and both Linux builds passed.

The range build also passed the stock 256 and 512 MiB kernel profiles
under race on an independent Docker disk volume in 284.93s and 604.85s.
The tests verified every final byte, 75 and 182 original source objects,
three cold ranges, and EROFS. Peak sampled namespace allocation was
135798784 and 204066816 bytes. The cloud side of those two profiles ran
against the offline store.

The full sealed `f331eff` regression passed in 1043.92s with root,
rclone and ChunkFUSE race and vet. ChunkFUSE reported 393 named passes
and 74 gated skips. This checkpoint includes exact range requests and
the 30-second TLS timeout.

### Fresh 256 MiB multipart TLS timeout

The next fresh stock test on the metered recovery build reached 99.1%.
It stopped on a verified-TLS handshake timeout opening the multipart
connection, before the completion callback. The owner then returned
write errors against the unresolved block. The test failed in 2138.88s
and finished host teardown in 2150.19s. The job stayed registered with
zero completion attempts and no final intent. The stopped volume has
54 committed blocks with 54 matching receipts, 1282 staged records
containing 134168560 bytes, and one pending block and SDK reservation.
The ledger was 228589568/6 GB in 109 operations. The helpers ended, the
mount was absent, and Docker exited without OOM and discarded the
temporary credential. Peak cgroup memory was 296398848 bytes.

A separate GET-only audit on a new copy verified all staged records
against their SHA-256 and the virtual seed, rebuilt the pending block,
and matched all 54 local receipts. SberDisk returned the exact ID and
full SHA-256 of one committed 2 MiB control object, with no pending
target in its parent listing and no final at the ordinary route.
The runtime audit passed in 31.75s. The cumulative ledger advanced to
230686720/6 GB in 114 operations, with every other recorded file
byte-identical. Both pending markers remain intact. The cloud listing
observation leaves the outcome of the previously issued upload session
unresolved. The audit sent zero POSTs and the runtime exited without OOM.

The upload transport now allows 30 seconds for a verified TLS handshake.
The regression opens a new connection after the session response and
holds the multipart handshake for 11 seconds. The earlier build failed
at the same TLS milestone as the live scope. The new build received a
verified response with one session POST and one multipart POST and the
original body. The existing timeout and ambiguous response tests still
hold the durable markers and refuse replay.

A new disposable real scope exercised the updated SDK with a controlled
11005 ms delay before the first upload ClientHello. The 4096-byte file
uploaded over verified TLS and two exact signed ranges matched the
original bytes. The independent SDK observed the same ID, size and
revision. The durable owner receipt matched the source and the journal
had zero pending uploads. The run took 47.62s, retained the file and
receipt, and discarded the temporary credential on container exit.

Linux SDK and ChunkFS race suites passed in 29.106s and 44.657s.
The focused stock 112 MiB and two SDK/kernel scenarios passed in
180.544s under race, with vet and both builds passing.

### Fresh 256 MiB upload-session TLS timeout

A fresh 256 MiB stock run with the 30-second handshake window reported
100% in Transmission. The owner logged a TLS handshake timeout while
opening a new upload session. The saved callback had entered its local
barrier, and the controller stopped before releasing it to enqueue the
job. The run failed in 2258.49s and the exact scope was retained. The
job remains registered with zero attempts and no final. The manifest
keeps 58 committed blocks, one pending block and 1273 staged records
with 134151792 bytes. The SDK has 58 matching receipts and one
size-bound pending marker. The ledger was 247463936/6 GB in 118
operations. The mount was absent before Docker exit. Helper exit was
unconfirmed at the pre-stop check. Docker exited without OOM and
discarded the temporary credential. Peak memory was 305438720 bytes.

A separate GET-only copy passed in 30.72s. The audit matched all staged
records against the seed, reconstructed the pending digest, matched all
58 receipts and downloaded one committed 2 MiB control with the original
ID, size and SHA-256. The exact pending object was absent from its
parent listing and the ordinary final route was absent. Both pending
markers and all non-budget bytes were preserved. The cumulative ledger
advanced to 249561088/6 GB in 123 operations. The audit helper and
container exited and the temporary credential was discarded. The
outcome of the original attempt remains quarantined.

The SDK now allows one fresh direct connection after a TLS handshake
deadline, within the same 75-second connection budget. Connection setup
completes before net/http receives the connection or accesses the request
body. An expired caller context or a certificate verification failure
ends the operation. Proxy connections use the standard transport.
The HTTP/2 regression delivered exactly one POST and returned its original
502 after a controlled first handshake timeout. Two handshake timeouts or
a certificate failure delivered zero POSTs.

A fresh real 4096-byte canary held the first upload TLS handshake until
its 30-second deadline. The recorded delay was 31000 ms. The second
connection passed certificate verification and the upload completed
with a durable owner receipt and zero pending markers. An independent
SDK matched the original full SHA-256 and ID using two exact signed
ranges. The run took 74.88s. Its helper and container exited and the
temporary credential was discarded. This is a controlled connection
failure check at the canary size.

Linux SDK and ChunkFS race suites passed in 29.662s and 42.953s.
The two focused SDK/kernel scenarios passed under race in 10.886s.
SDK, ChunkFS and ChunkFUSE vet and the CLI and helper builds passed.

### Fresh 256 MiB verification stop after callback

The pre-HTTP TLS retry build reached stock seeding and released the
actual callback to enqueue the job. The owner made three verification
attempts and retained the job as blocked. The test failed in 3365.60s
and host teardown ended in 3380.25s. The owner log lacks an error
category for these verification failures. The scope has 77 committed
blocks and matched receipts, zero pending markers and no final intent.
Its 1307 staged records contain 132186075 bytes. The ledger stopped at
446693376/6 GB in 213 operations. Helpers were terminal, the mount was
absent and Docker exited without OOM and discarded the temporary
credential. Peak memory was 314269696 bytes.

A no-network host check matched every staged record to its recorded
SHA-256 and original virtual seed. It also matched all 77 receipts,
the queue metainfo and the Transmission files. The exact audit plan
pins 1405 saved files and allows up to 154 block GET reservations,
322961408 bytes and zero POSTs.
The new verification diagnostic reports a fixed error category before
persisting an unsuccessful attempt. A focused logger test and vet
passed on the host. The original verification cause remains unresolved.

The separate real GET audit ran the original piece verifier against
the copied volume with a nil writer. All 1024 pieces and the full
268435419-byte SHA-256 matched after 77 block reads. It passed in
222.13s and finished host teardown in 245.98s. All 1405 non-budget
and ledger snapshot paths remained present. Every file other than
the ledger matched byte-for-byte. The ledger reached 608174080/6 GB
in 290 operations, with zero POSTs. Both helpers exited and Docker
discarded the temporary credential. The original blocked job and its
three attempts remain recorded.

#### First publication from that verified input

The mounted CLI requeued the reviewed job on a new copy of the
GET-audited volume. It repeated normal piece verification and published
the first ordinary final. The owner verified all 268435419 bytes
with 32 exact signed ranges and completed the queue. The final manifest
released acknowledged staging. The 77 source references and receipts
and the original Transmission files matched the prior copy. Exactly one
version-2 receipt bound the original size, SHA-256, owner and provider ID.
There were zero pending uploads and no source upload, delete or purge.

The run passed in 1433.75s. The cumulative ledger advanced from
608174080/6 GB in 290 operations to 1629487030/6 GB in 558 operations.
The exact payload delta covers three traversals of the 77 blocks and
one upload and one full read of the final. The mount and helpers
exited cleanly, Docker reported no OOM and discarded the temporary
credential. The original uninterrupted actor remains failed. A separate
read-only final, source and cold mount review follows this checkpoint.

The first two review harnesses stopped before file reads. The first
passed a mount-only flag to the planner. The second chose a plan output
parent that failed the CLI's private-directory check. Both copies kept
the same cumulative ledger and all saved file bytes. A fresh review
uses a mode-0700 plan directory and the mount flag only at cold start.

That review read the whole final and advanced to the independent source
proofs. It stopped on unexpected EOF in a source GET at 676.64s.
The cumulative ledger advanced to 1906311057/6 GB in 604 operations,
including the full final and four source payload reservations. The
final, queue, receipts and all saved non-budget bytes matched the
prior copy. No mount was opened. Both helpers exited and Docker
discarded the temporary credential.

An immutable SberDisk block read that ends in EOF can now retry once
under the same network gate and a new durable reservation. The shared
reader covers both lookup and download interruptions and also applies
during independent cleanup source proofs. The usual ID, length and SHA
checks still apply. Verified TLS loopback regressed a truncated body,
truncated metadata, repeated interruption and budget refusal. The
ChunkFS and SDK race suites passed in 45.306s and 30.520s. The focused
GC review, cancellation and kernel SDK cases passed under race in
4.294s. Vet and both Linux builds passed.

The next reviewed copy started from the spent ledger and passed the
independent whole final and all 77 source proofs, with each provider
ID, size and SHA-256 matching the durable receipts. Its first cold
reader used the default 512-byte `dd` buffer and timed out after
three small reads. The combined harness recorded the cold failure
in 1026.03s. Its ledger reached 2336228716/6 GB in 874 operations.
All non-budget bytes matched. The container exited without OOM
and discarded the temporary credential. Pre-exit unmount was
unconfirmed in this attempt.

A distinct cold-only copy pinned the successful GET plan and used
three aligned 32768-byte direct reads with a timeout around each
in-container reader. All ranges and EROFS passed in 77.56s. The
ledger advanced by exactly 98304 bytes and three operations to
2336327020/6 GB in 877 operations. All non-budget bytes remained
identical. The same owner exited, the mount was absent and Docker
exited without OOM and discarded the temporary credential. The
separate stages establish the retained final and cold readback.
Continuous stock acceptance at 256 MiB remains open.

The sealed `e721910` Linux regression passed root, rclone and
ChunkFUSE race and vet in 1069.45s, with 396 named ChunkFUSE passes
and 75 gated skips. Its disk-backed stock 256 and 512 MiB cases
passed in 261.30s and 586.94s with 72 and 185 sources respectively,
full final SHA and cold EROFS. These two stock profiles used the
offline cloud store.

The registered stock fixture now aborts its waiting callback on teardown.
The callback writes an exit marker and the fixture waits for it when
the callback had entered. The barrier regression exited without a
release or an enqueue. It and the ordinary stock automatic lifecycle
and two-client staging progress scenarios passed race in 97.817s.
ChunkFUSE vet and both builds passed. The earlier actor's pre-stop
helper result remains unconfirmed.

The sealed `0549004` build passed full root, rclone and ChunkFUSE
race and vet in 1033.58s, with 394 named ChunkFUSE passes and 74
gated skips. Independent disk-backed stock profiles under race passed
256 and 512 MiB in 286.37s and 617.77s. They proved the complete
final SHA-256, 73 and 182 retained source objects, three cold ranges,
and EROFS. Peak sampled namespace state was 135720960 and
204152832 bytes. Those profiles used the offline cloud store.

## 512 MiB SDK streaming checkpoint

The SDK loopback peer received one 536870912-byte multipart file with
the exact Content-Length and SHA-256, after one create-only session.
The source generator and the peer use bounded buffers. Both the existing
256 MiB case and the 512 MiB case passed race in 6.857s, including 3.80s
for the larger case. SDK vet passed. This checks the SDK stream against a
local HTTP peer. The production CLI, stock kernel path and provider limits
have their own acceptance gates for this tier.

### GiB multipart streaming

An opt-in SDK loopback fixture sent 1073741824 and 4294967333 bytes.
Each run used one create-only session and one multipart request. The
peer checked Content-Length including the multipart framing and hashed
the entire body. The second test crosses the unsigned 32-bit length
boundary and includes a partial source buffer at the end.
The Linux race cases passed in 6.60s and 27.00s, with SDK vet passing.
The network-isolated 2 vCPU and 2 GiB container reported
164245504 bytes of peak memory, including compilation and both cases.
The mounted publication ceiling is 512 MiB. GiB-sized FUSE and
provider publication acceptance remains open.

### First 1 GiB stock and kernel prototype

A sealed `0549004` snapshot with an isolated 1 GiB ceiling and stock
fixture passed on a separate Docker disk volume under race in 1939.54s.
The profile used a 1073741787-byte virtual seed, 2 MiB blocks, a
256 MiB per-file staging allowance and a 258 MiB aggregate allowance.
Stock Transmission reached its callback and the mounted owner published
the final automatically. The independent planner checked its full
SHA-256 and 853 current and retired source objects. A separate cold
mount passed three ranges and EROFS. The maximum sampled namespace
allocation was 207306752 bytes. Cgroup peak was 2147524608 bytes,
including the offline store page cache under the 2 GiB limit.

The owner admitted 10613686200 bytes. Adding the independent final,
all retained sources and three 2 MiB cold allowances gives a planning
estimate of 13482590099 bytes. The next explicit test tier needs a
larger transfer ceiling than the 12 GB ledger used for 512 MiB.
The prototype ran without network access. The mounted live CLI
ceiling at this checkpoint is 512 MiB.

### Explicit 1 GiB limits

The ordinary CLI accepts an explicit file ceiling up to 1 GiB and
a cumulative payload ceiling up to 24 GB. The latter covers the
13.482 GB prototype estimate with headroom for real-provider variance.
The default file and ledger ceilings are 100 MB and 500 MB. Each
existing ledger retains its own limit, reservations and attempt count.
The legacy layout has a 100 MB file ceiling. Verified publication
uses 30-minute intervals per started 128 MiB, with a four-hour
maximum across the whole job. Queue admission and piece verification
each keep a 30-minute window.

Run the disk-backed 1 GiB stock fixture with
`SBERDISK_OFFLINE_1_GIB_STOCK=1` and `SBERDISK_LARGE_STOCK_STAGED=1`.
Real 1 GiB publication and cold reads remain separate acceptance items.
The integrated fixture passed under race in 2141.48s with all
1073741787 bytes, 870 retained source objects, three cold ranges
and EROFS. Peak sampled namespace state was 206753792 bytes,
the owner admitted 10812915640 bytes and the planning estimate
was 13717471123 bytes. The isolated 2 GiB cgroup reported zero
OOM events and kills. The CLI boundary and publication deadline
regressions passed. ChunkFS and SDK race passed in 61.727s and
37.626s. Vet and both builds passed.

### Scoped provider test for the 1 GiB tier

The same stock and kernel fixture now has a provider entry point gated
by `SBERDISK_LIVE_1_GIB_STOCK=1` and the live-write approval flag. The
reviewed profile uses a fresh disposable root, 2 MiB blocks, 256 MiB
per-file staging, 258 MiB aggregate staging, a 24 GB cumulative ledger
and an eight-hour test window. It produces one ordinary final at the
original torrent path and keeps its source objects for independent proof.

The updated fixture passed on a network-isolated Docker disk in 2041.04s.
It verified all 1073741787 final bytes, 865 retained source objects, three
cold ranges and EROFS. Peak sampled namespace allocation was 207110144
bytes. The owner admitted 10924064696 bytes and the planning estimate was
13818134419 bytes. The 2 GiB cgroup reached its memory limit while
including the offline cloud store page cache, with no OOM events or kills.
The provider entry point skipped in isolation. Tier and publication
deadline checks, both core race suites, vet and Linux builds passed.
Provider acceptance at 1 GiB remains open.

The first live 1 GiB run reached 20.2% and stopped after DNS failed
during verification of the first cloud block. The SDK had written one
matching upload receipt and held no pending upload. ChunkFS retained
its pending intent, no committed block reference, 2048 staged records
totaling 183612657 bytes, and the registered job with no final. The
existing ledger had charged one upload and one verification reservation,
for 4194304 bytes of 24 GB in two operations. The original run stopped
in 125.14s including the host controller. Peak memory was 319578112
bytes, the mount was absent, helpers and Docker exited without OOM
and the temporary credential was discarded.

The immutable block GET now shares the existing one-retry allowance
with transient DNS errors. The classification uses the typed resolver
flags for temporary failure or timeout, and an authoritative missing
name returns the original error. Each repeated read takes a fresh
reservation for the same key. The live log identifies DNS without
identifying the resolver's subtype.

A verified-TLS loopback reproduced the earlier failure after one
confirmed upload session and multipart POST. The updated code passed
isolated and repeated DNS failures, rejected a retry beyond the ledger,
and preserved the original receipt and pending intent on failure.
The earlier signed-timeout and interrupted-read cases passed too.
Five focused race repetitions passed in 20.785s. SDK and ChunkFS race,
vet and the mounted Linux owner build passed.

A separate nil-writer audit verified the original block ID, size and
full SHA-256 in 58.81s. All 2048 local records matched their durable
digests. The first record was a one-byte zero at the end of the file,
consistent with preallocation. The other 2047 matched the virtual seed.
The tail record reconstructed the exact pending block SHA-256. The
final route was absent. The audit preserved all non-ledger bytes and
advanced the ledger to 6291456 bytes of 24 GB in six operations.

The actual nil-writer FUSE startup recovered that block and pruned
its one staged record. It preserved the other proof and returned EROFS
on opening for write. The controller expected two block GETs and
reported failure after a single startup fetch served the following
kernel read from the verified cache. The startup observed one miss and
16 hits, with the exact manifest and artifact changes. Its ledger ended
at 8388608 bytes over seven operations in 63.14s.

A separate cold FUSE mount of the recovered manifest passed in 61.41s.
One GET verified the logical tail and EROFS. All bytes except the
ledger matched the recovered scope. The ledger reached 10485760 bytes
over eight operations. Both owners and runtimes exited, the mounts were
absent, and the temporary credentials were discarded without OOM.

A distinct GET-only canary injected one temporary DNS failure before
the first signed dial. The retry fetched the same provider ID, size and
SHA-256 over verified TLS. Both 2 MiB reservations were charged, and
two metadata checks brought the ledger to 14680064 bytes over 12
operations. All non-ledger files matched. It passed in 75.55s and the
runtime exited without OOM after discarding its temporary credential.

The sealed `61039d3` root, rclone and ChunkFUSE race and vet passed in
1054.17s with 396 named ChunkFUSE passes and 78 gated skips. The owner
binary matched the focused DNS build.

### Sealed live 1 GiB source and signed GET timeout

The second fresh real run reached 100% in stock Transmission, ran its
completion callback and sealed one 1073741787-byte entry. Publication
stopped on a signed source download timeout after 16366.09s. The queue
held the verified entry in `blocked`. The version 4 Volume kept all 2048
staged records and 862 source receipts, including 411 historical
generations. There was no final intent or pending upload in either
journal. The ledger ended at 7528775680 of 24000000000 bytes across
3592 operations. The mount disappeared and the runtime exited without
OOM after discarding its temporary credential.

Finalization source reads now share the existing one-retry allowance
with a timeout inside a signed immutable block GET while the caller
context remains valid. The repeated exact-key read re-enters aggregate
network and transfer admission. Ordinary filesystem reads retain their
previous policy. Persistent timeout or exhausted admission before the
first final upload preserves the source and creates no final intent.
ChunkFS race passed in 43.349s, focused ChunkFUSE race passed in 31.591s,
and vet and the Linux owner build passed. The original real actor stays
failed. Separate read-only review precedes any resumed publication.

The previous full run stopped on two tests. One required a remote GET
even with a wholly covered staged block. The other observed a stock
hook marker before the enqueue process committed its job. The fixtures
now retain a real remote dependency and wait for durable enqueue. Both
passed five race repetitions in 42.185s. The sealed `cc17add` regression
then passed root, rclone and ChunkFUSE race and vet in 1269.01s, with
404 named FUSE passes and 79 opt-in skips. The Linux owner and helper
built from the same snapshot.

A separately owned nil-writer reader verified all 4096 torrent pieces,
the sealed SHA-256 of all 1073741787 bytes and 451 exact current source
IDs and receipts in 1711.91s. The intended ordinary path was absent before
and after the review. The reader kept every non-budget file byte-identical
and advanced the ledger to 8474591232 of 24000000000 bytes across 4496
operations. The first review controller stopped during a local file-list
comparison before credentials or network access. Its evidence is retained.

### Regression coverage for disk-backed profiles

The sealed `902e344` build independently passed 256 and 512 MiB
stock disk profiles under race in 280.89s and 611.10s. Whole final
SHA-256, 74 and 187 retained sources, cold ranges and EROFS passed.
Its full ChunkFUSE suite stopped on a cold shutdown test that read
the active queue record without taking the queue lock. The mounted
worker can replace that record between the reader's Lstat and Open.
The fixture now uses the locked CLI status path. Both shutdown
outcomes passed in 20 consecutive race iterations in 108.09s,
and ChunkFUSE vet passed.
The full sealed `6f246dc` repetition passed root, rclone and ChunkFUSE
race and vet in 1237.23s. ChunkFUSE reported 395 named passes and
75 gated skips. The owner binary hash matched the earlier disk profile.

### First 3 GiB disk-backed stock prototype

An isolated test build of `0987bb4` raised the ordinary file ceiling
to 3 GiB for the offline provider. Stock Transmission on kernel FUSE
reached the callback and the owner reported a verified final of
3221225435 bytes. The owner admitted 52971962296 application bytes.
The separate final and source review stopped immediately with exit 1.
The controller reported failure after 7837.14s including setup. Its
temporary directory cleanup removed the planner log and final state.
The exact planner failure remains unresolved. The test used 2 vCPU
and 2 GiB with a native Docker disk and no network.

A second isolated stock run retained its original manifest, queue and
planner output. It published 3221225435 bytes and then failed the dry-run
review after 7800.53s. The owner admitted 52755955640 application bytes.
A separate read-only disk audit matched the whole final against the
virtual seed and independently hashed 1471 current and 3754 historical
source objects in 53.28s. The diagnostic CLI reproduced the 4096-reference
refusal on that exact state. An experimental 8192-reference build reviewed
all 5225 objects and the final in 266.94s, with three fresh FUSE ranges
and EROFS. The retained source objects totaled 10957619200 bytes.
The experiment used no network, mutations, or OOM kills. Production
cleanup scope limits and multi-GiB provider acceptance remain open.

Cleanup review now reports the observed reference count and the 4096
reference ceiling when a volume or namespace exceeds it. The count is
the one observed at refusal. Existing budget classification, evidence
retention and admission checks apply. Focused ChunkFS and ChunkFUSE
race checks, vet and a Linux owner build passed in 149.86s including
setup. The FUSE checks recorded 58 named passes and 9 opt-in skips.

The production CLI now offers `-gc-extended-review` with the existing
GET-only plan action. It caps observations at 8192 references per
namespace and writes a version 2 report. Cleanup execution, recovery
and mounted policies accept only the existing version 1 plans. The
Linux CLI verified the exact 5225-source retained scope in 274.53s on
disk, including three cold FUSE ranges and EROFS. Execution refused the
version 2 report despite its exact SHA-256 and the offline approval flag.
State and queue hashes matched before and after refusal. No network
or deletion was used. ChunkFS and focused ChunkFUSE race suites passed
in 62.956s and 259.033s, with vet and the CLI build.

### Experimental 3 GiB provider stream and exact signed ranges

An isolated publication adapter with a 3 GiB ceiling uploaded a virtual
3221225435-byte ordinary file on real SberDisk in 646.28s. The owner-bound
receipt matched the complete source digest. The initial read-only verifier
stopped after 681.58s with 136 admitted signed intervals and a generic
read or integrity error. The exact cause of that stop is unresolved.
Its cumulative ledger kept 4362076123 of 8000000000 bytes in 142
operations. The runtime exited without OOM and discarded its credential.

An independent GET-only diagnostic checked the original ID, receipt and
exact signed intervals at the start, near the first stop, and at the end.
All three matched the original byte generator in 49.97s. The original
receipt stayed byte-identical, with the ledger at 4387241910 bytes in
147 operations. A separate full GET-only diagnostic then matched all
3221225435 bytes and the original SHA-256 in 1868.95s. It verified
384 signed intervals, with one separately metered retry of the interval
starting at 33554432 bytes after `unexpected_eof`. It kept the exact
original owner receipt and ended at 7616855953 of 8000000000 bytes in
534 operations. The runtime exited without OOM and discarded its temporary
credential. This independently verifies the direct adapter and uses a
test-only whole-interval retry. The 3 GiB stock FUSE path through SberDisk
remains open.

The production range reader now allows a single metered retry within an
existing signed interval after a transient transport failure. If a body
already yielded bytes, it closes and rechecks that identity and asks for
the exact suffix still unread. A failed identity proof, exhausted budget
or repeated interruption stops reading. The previous build reproduced
both one-time 502 and partial-body EOF failures. ChunkFS race passed in
44.336s, SDK race in 30.455s and focused FUSE race in 18.333s, with vet and
the Linux owner build.

### Staging write pressure and source generations

When a file reaches its staging byte or record limit, ChunkFS compares
the staged bytes of its first eight distinct dirty blocks. It commits
the candidate that releases the most staging and uses journal order to
break ties. Explicit flush and truncation use journal order. The
regression writes a sparse tail followed by denser blocks, reopens
the volume, checks every acknowledged byte and verifies the order of
an explicit flush.

In a paired, network-isolated 256 MiB stock Transmission and kernel
FUSE run, the old pressure path produced 73 source objects and
1308622776 admitted owner bytes in 280.73s. The new path produced 70
sources and 1270874040 bytes in 266.12s. Both passed whole SHA-256,
all source proofs, cold reads and EROFS. Both measured 135770112 bytes
of peak namespace allocation. This pair measures the 256 MiB fixture.
Larger workload acceptance remains open.

ChunkFS race passed in 46.812s and the Linux owner and vet passed.
Four focused kernel checks passed in 93.92s including setup. They
covered corrupt staging, ENOSPC, staging progress and two concurrent
stock clients.

The full regression from `b9cafb0` passed on a native Docker disk with
2 vCPU and 2 GiB in 1019.89s, including setup. The root, rclone and
ChunkFUSE modules passed race and vet. ChunkFUSE recorded 396 named
passes and 78 opt-in skips. Both the Linux owner and test helper built
from that same source snapshot.

A fresh SberDisk canary exercised `Volume.WriteAt` on a native Docker
disk with 64 KiB blocks and 128 KiB of staging. One verified TLS upload
committed the dense block. A nil-writer adapter matched its provider ID,
size, complete bytes and owned receipt. It reopened all 196608 logical
bytes with 65537 bytes still staged and the original volume manifest
intact. The cumulative ledger rose from 131072 bytes in 2 operations to
262144 bytes in 6 operations against a 5 MB ceiling. The canary passed
in 41.55s including setup. The SDK had one receipt and no pending marker.
The runtime exited without OOM and its temporary credential was discarded.

Volume reads, staging flushes and completion snapshots can now assemble
a fully covered block from verified journal records. Overlaps alone do
not fill a gap. The original generation remains on record when the new
block commits. The regression reproduced an unnecessary failed GET on
`5262261`, then passed after reopen, staged verification and flush.
ChunkFS race passed in 45.642s. The focused kernel and stock tests, vet
and Linux owner build passed in 277.95s including setup, with 15 named
passes and one opt-in skip.

A separate real SberDisk canary passed in 48.34s on a native Docker disk.
A gap required one metered GET. Full staging coverage required zero
GETs for the reopened Volume read and staged verification stream. The
new generation then required one PUT and one verification GET. A fresh
nil-writer adapter independently matched both provider IDs, sizes,
SHA-256 digests and receipts. The ledger ended at 458752 of 5000000 bytes
in 11 operations. Both generations remain available, with no pending
SDK marker. The runtime exited and discarded its temporary credential.

### Disk-backed 384 MiB multifile stock profile

The opt-in `SBERDISK_OFFLINE_LARGE_MULTIFILE_STOCK=1` test uses one
torrent with two virtual files totaling 402653200 bytes. Two different
seed streams share the piece that crosses the file boundary. Stock
Transmission completed both files on the same FUSE mount, and the owner
published both original ordinary routes. The independent dry-run verified
the full SHA-256 of both finals and 113 retained sources. A separate
cold mount passed three ranges and EROFS per file.

The network-isolated 2 vCPU and 2 GiB container passed race in 469.74s.
Peak sampled namespace allocation was 203403264 bytes with a 192 MiB
aggregate staging allowance. The cgroup reported 979365888 bytes at
peak, including the offline cloud store page cache, and zero OOM events.
ChunkFUSE vet and both Linux builds passed.

The first fixture stopped on the tracker's scrape request. The next
fixture published both finals and stopped before source proof because the
plan directory was insufficiently private. The final run handled the
tracker request and wrote its plan in the mode-0700 profile directory.

The shared test now has a provider mode gated by
`SBERDISK_LIVE_LARGE_MULTIFILE_STOCK=1` and the live-write approval flag.
It requires a fresh disposable root, 2 MiB blocks, a 256 MiB per-file
limit, the same 192 MiB aggregate staging allowance and a 12 GB
cumulative ledger. The two original final routes require distinct
provider IDs and whole-file SHA-256 before the cold mount. The dry-run
review and nil-writer cold mount keep the source objects.

The updated disk profile passed race in 439.32s with 111 retained
sources, peak namespace allocation of 203194368 bytes, cgroup peak
970244096 bytes and zero OOM events. The unselected provider mode
skipped in the network-isolated container. Vet and Linux builds passed.
A separate 112 MiB stock profile after the disk sampler extraction
passed in 174.05s, with 70 source objects, full final SHA-256 and cold
EROFS. Two earlier smoke controller starts failed on bind path and
argument quoting before the test ran. Provider acceptance for the
384 MiB multifile case remains open.

### First two-file provider run at 384 MiB

Stock Transmission reached 35.5%. The SDK logged an unexpected EOF
while awaiting upload-session response headers, and FUSE returned EIO.
The stock test stopped in 114.11s. The host controller finished in 124.17s
with no mount, terminal helpers, 239001600 bytes peak cgroup memory,
no OOM and temporary credential discard.

The first file retained two committed blocks and 981 staged records.
The second retained 66 staged records. The 1047 records accounted for
107429889 bytes. The queue stayed registered with zero attempts and
no finals. Both pending markers and the original receipts were retained.
The ledger ended at 10485760 bytes of 12 GB over five operations.

An independent copy passed a nil-writer audit in 36.81s. All staged
records matched their stored digests, and 1046 matched the corresponding
seed bytes. The remaining record was the initial, exact one-byte zero
at the end of the second file, consistent with preallocation. The first
strict seed review stopped locally on that record before starting a
container or sending requests. Fifteen staged records reconstructed the
pending block's exact digest.

One real GET confirmed a committed source's original ID, size and full
SHA-256. The pending name was absent from its parent listing and both
ordinary final routes were absent. The only local change was cumulative
ledger accounting to 12582912 bytes of 12 GB over 11 operations. The
audit sent zero POSTs, retained both markers and exited without OOM
after discarding its temporary credential.

## 512 MiB stock kernel checkpoint

The explicit offline fixture uses a 536870875-byte virtual seed, 2 MiB
blocks, a 64 MiB dirty stage and the original 32 MiB Transmission cache.
Stock Transmission and the production CLI passed the kernel race scenario
in 1194.71s. The independent plan read the full final and verified 649
source objects. Three cold ranges and EROFS passed. The highest sampled
namespace allocation was 68227072 bytes. ChunkFUSE vet passed.

The owner reported 6622871516 application bytes. Adding the full independent
source and final review and three 2 MiB cold allowances yields an estimated
8527085495 bytes. This estimate informs the next live ledger ceiling. The
container had a 2 GiB memory limit and reported `memory.peak` of 2147487744
bytes. That counter includes filesystem cache for the offline store and
build processes. This run measures the offline stock path.

The new explicit live tier uses a fresh dedicated scope, a 512 MiB file
ceiling and a 12 GB cumulative ledger. The ledger ceiling covers the
8.53 GB offline estimate and leaves about 3.47 GB for live variance and
additional verified reads. The CLI retains its 100 MB file and 500 MB
ledger defaults. The 256 MiB fixture uses its original 6 GB ceiling.
An increase of an existing ledger requires a separate local rotation
and retains its spend and operation count.

The 512 MiB and 12 GB guards passed the ChunkFS and SDK race suites in
49.364s and 23.403s. The ChunkFUSE guard, dry-run plan, rotation and stock
regressions passed race in 140.706s. Vet and CLI and helper builds passed.
The full default ChunkFUSE race suite on `de45155` passed in 1075.157s
with 371 named passes and 69 gated skips. Vet and the CLI build passed.
The separately reported 512 MiB fixture uses an explicit offline gate.
Provider publication and continuous stock acceptance at 512 MiB are open.

### 512 MiB with a 128 MiB staging allowance

The stock and kernel FUSE test on `c6d8afc` reused the existing signed GET
retry code. The test fixture used 128 MiB of staging and the same 2 MiB
blocks. It passed under race in 911.33s. Independent review verified all
536870875 final bytes, 426 source objects, and three cold ranges with
`EROFS`. The owner admitted 4976607196 application bytes. Peak sampled
namespace allocation was 136282112 bytes. This run used an offline
provider. Continuous real acceptance stays open.

## First 512 MiB provider run

The stock client reached 20.4% in 398.71s. The first FUSE write failure
logged `stage=session cause=unexpected_eof` with an uncertain upload
outcome. The stock client subsequently reported `EIO` and exited. The
job remained registered with no final. The local manifest retained 9
confirmed blocks, 717 staged records totaling 67092480 bytes, and one
2 MiB pending block. The SDK retained the 9 matching receipts and a
version-2 reservation without a source digest. The original helper
and owner exited, the mount was absent and the container reported no
OOM. Peak memory was 197685248 bytes. The cumulative ledger ended at
39845888 bytes and 19 operations on the 12 GB allowance.

A separate nil-writer SDK audit checked every staged record against its
digest and the virtual seed and reconstructed the exact pending block
digest. It independently read and verified one committed 2 MiB control
block. The exact pending name was absent from its parent listing. The
name observation cannot resolve the prior session's outcome. Both GET
reservations were recorded, bringing the ledger to 44040192 bytes and
21 operations. Manifest, staging, queue, resume and SDK files were
byte-identical through the audit. It completed in 35.86s and retained
the reservation and pending block. The original live actor remains a
failed run. No POST was sent by the audit.

The current CLI then attempted one independent nil-writer FUSE startup on
the same scope. The exact pending key returned HTTP 404, and the owner
exited before exposing the mount. The manifest, pending SDK reservation,
staging, queue and Transmission files remained byte-identical. The recovery
GET charged 2097152 bytes, bringing the cumulative ledger to 46137344 of
12 GB across 22 operations. The refusal check passed in 39.67s with peak
memory of 18923520 bytes. The mount was absent, the runtime exited without
OOM, and the temporary credential was discarded. The original session's
outcome remains unknown.

### 512 MiB session response header interruption

A fresh stock and kernel run used the verified-TLS redial and immutable
GET retry build. Transmission reached 67.1% and stopped on EIO after the
SDK reported `stage=session cause=unexpected_eof phase=response_headers`.
The first failure occurred while waiting for response headers after
request write. The remote session outcome remains unknown. The run
failed in 2397.08s, or 2411.78s including the host controller. The mount
was absent, owned helpers exited, peak cgroup memory was 371351552 bytes,
the runtime reported no OOM and the temporary credential was discarded.

The stopped volume retained a registered job with zero attempts,
76 committed source blocks and their 76 matching receipts, and no final
intent. Its 2048 acknowledged staged records covered 195802224 bytes
across 161 logical blocks. The Volume pending intent and its SDK v2
reservation were both present. The cumulative ledger ended at
337641472 bytes of 12 GB across 161 operations.

A separate nil-writer audit verified every staged record against its
stored SHA-256 and the deterministic seed. Thirteen records reconstructed
the pending block and matched its Volume SHA-256. An independent real
GET verified the control block's original provider ID, size and full SHA.
The pending name was absent in its parent listing and the final route was
absent. The audit issued no POST. All non-ledger bytes matched the original,
including both pending records. The cumulative ledger reached 339738624
bytes of 12 GB across 166 operations. The audit passed in 53.83s with
terminal helpers, Docker exit without OOM and temporary credential
discard. Preserve the failed stock actor and the original unknown request.

### Verified replacement generation for one 512 MiB source block

The exact local CLI plan passed on a network-free copy in 37.69s. The
wrong plan hash was refused. Applying the reviewed hash changed only the
manifest, from a pending block to an archived generation and a distinct
next immutable key. All records, receipts, the SDK marker, the queue
and the 339738624-byte ledger at 166 operations were preserved.

A separate guarded provider actor sent one session POST and one
multipart POST for the new 2 MiB key. The volume committed the block
after its full GET. Exactly 13 staged records for that block were
pruned and one receipt added. The other inputs and archived marker
were unchanged. The test helper then used the logical block number as
an index into a 77-element key list and panicked before its independent
readback. The original actor retains its failed exit after 66.12s,
with the committed manifest and 343932928 bytes across 168 operations.
The helper now checks membership in the key list.

A distinct nil-writer run confirmed the new block's exact provider ID,
size and SHA-256 in 49.59s. No upload was repeated. The old marker and
all other non-ledger bytes were unchanged. The cumulative ledger reached
346030080 bytes of 12 GB across 171 operations. Both provider runners
exited without OOM and discarded their credentials. The 512 MiB
torrent remains incomplete.

The next isolated copy opened in the actual nil-writer kernel mount.
It verified 1240 of 2048 torrent pieces, covering 325058560 bytes, and
reported 211812315 bytes still missing. The write open returned EROFS.
The run used 77 application block GETs and preserved every non-ledger
file byte-for-byte. The ledger reached 507510784 bytes of 12 GB over
248 operations. The check passed in 310.84s. The owner stopped cleanly,
the mount was absent, the runtime reported no OOM and its temporary
credential was discarded.

### Retained 512 MiB stock completion refused incomplete input

The next stock run used a copy of the saved client profile and the
original torrent. Transmission advanced from 67.2% to 100% and invoked
its completion callback. The owner refused the source on a piece
integrity failure before a final intent. The stop retained the job
pending with one attempt, 165 receipts, 2028 staged records and the
archived unresolved upload. There was no new SDK or Volume pending
intent. All original receipts, pending evidence and stock files were
byte-identical. The cumulative ledger reached 914358272 bytes of 12 GB
over 442 operations.

The local audit matched all 2028 staged digests and seed contents,
totaling 200572891 bytes. Each source reference matched its exact
receipt. Committed block ranges and staged records still left 25460736
bytes uncovered, with the first hole in torrent piece 1128. Stock
reported no full verification phase and requested 175636443 seed bytes
without hitting its allowance. This is consistent with the old resume
profile treating incomplete pieces as satisfied. The original actor
remains failed. Its three helpers exited normally, the mount was absent,
peak memory was 345890816 bytes and there was no OOM. The one-use
controller took 722.88s and discarded the temporary credential.

### Full Transmission recheck publishes the retained 512 MiB final

An independent writer copy opened the same reviewed torrent on a fresh
Transmission profile with `torrent-added-verify-mode=full` and a 4 MiB
cache. Stock reported local verification before the controller started
the virtual seed. The older pending job exhausted its verification
attempts on the incomplete source. The fresh matching callback allowed
one local retry after checking that the blocked job had no seals or
final intent. The seed served 204472320 bytes.

The owner verified the original torrent pieces and published the first
536870875-byte ordinary file. The owner read back the full file and
verified its SHA-256. The job completed with a verified version-4
manifest and zero staged records. It retained 246 current and 66
historical source objects, their 312 receipts, the new final receipt
and the original unresolved marker. The original SDK and stock evidence
remained byte-identical. The cumulative ledger reached 5265948598 bytes
of 12 GB over 2074 operations.

The recovery passed in 3561.11s with peak memory of 312934400 bytes.
The stock client, seed and owner exited normally, the mount was absent,
Docker exited without OOM and its temporary credential was discarded.
This scope provides a recovered final. Continuous 512 MiB provider
acceptance from an empty scope remains open.

The independent nil-writer review matched the original provider ID,
receipt and full SHA-256 in 64 exact signed ranges. Its accounting
assertion expected 64 attempts and stopped the controller after those
checks. The range reader also reserves two zero-byte operations to
check identity at open and close. The retained review records exactly
536870875 additional bytes and 66 operations, and carries forward
5802819473 bytes of 12 GB at 2140 operations. The controller's failed
result is retained.

A separate cold-only run used that cumulative ledger. It read three
32768-byte ranges through the actual nil-writer kernel mount, matched
the original bytes and received EROFS on a write open. All other local
files matched byte-for-byte. The ledger advanced to 5802917777 bytes
of 12 GB in 2143 operations. The cold run passed in 37.62s, with the
mount absent, helpers terminal, no OOM and temporary credential discard.

### Connection reuse in upload diagnostics

The SDK and mounted owner now report whether the last connection assigned
to a failed upload request was new or reused. The label is omitted if
the transport never assigned a connection. It carries no address,
request target or session details.

A verified-TLS regression warmed the upload connection, consumed one
session POST and closed the connection before response headers. The SDK
reported the EOF phase and connection reuse, preserved the reservation,
and a fresh writer refused to repeat the pending upload. The fresh
connection and handshake timeout cases passed in the same test. Twelve
race repetitions passed in 10.420s, followed by the SDK and ChunkFS race
suites, ChunkFUSE tier and deadline checks, vet and the Linux owner build.
The sealed `0987bb4` full regression passed ChunkFUSE, rclone and root
race and vet in 1077.16s. ChunkFUSE reported 396 named passes and 78
gated skips. The sealed owner hash matched the focused candidate.

### 2026-11-28 retained 512 MiB pre-resume audit

The first continuation of the stopped 512 MiB job reached 100% in
Transmission but publication was blocked after torrent piece 745 failed
verification. The job remains blocked with three attempts, no final and
zero SDK pending markers. The retained copy's ledger reached
3642753024/12000000000 bytes and 1737 operations. That consumed actor is
preserved and must not be resumed.

A separate read-only preflight then checked the untouched original
checkpoint before any further stock-client run. It mounted the saved
namespace read-only and stopped at torrent piece 57, offset 14942208,
after 46.50 seconds. The verified torrent piece SHA-1 and deterministic
seed piece SHA-1 are both
`6e2d4c52fbd8515cec58b45785e414a25a1a009c`. The corresponding 2 MiB
source block 7 has manifest SHA-256
`bf65246bc86311c2cbcecfe66bfe881510f2532d978533ed640555e2532a6b5e`,
while the expected deterministic block SHA-256 is
`56f18e594b45aeb7dd874a16e671172b6705c1b16ed329aae9afe3d5ed3404e3`.
The manifest hash still matches the original checkpoint plan, so this
content mismatch predates the continuation. Correction: the pinned resume
SHA `8704deead47a2bc9be31ec6a1c2fe3ed40b59bf5b18920a9c757f3282fb3fa95`
marks none of piece 57's sixteen blocks as received. Comparing those missing
bytes with the completed torrent cannot prove source corruption. The later
post-completion piece 745 failure still requires investigation.

The original registered job remains at zero attempts with no final or
pending SDK markers. No POST, retry, enqueue, cleanup, GC or purge ran.
The read-only audit reserved exactly 16777216 additional payload bytes
and eight operations, carrying the original 12 GB ceiling forward to
2306867200 bytes and 1100 operations. The test mount was absent at exit;
the installed SberDisk mount remained read-only. Keep both actors and
their evidence. Do not repair or replay this consumed fixture.

The initial full nil-writer torrent-piece pre-resume gate was too strict for
partial downloads. It now verifies every received block claim against the
fixture seed after checking seed hashes against the original torrent,
counts missing blocks separately, and carries GET spend forward without
reset. Full file verification remains required after completion. A focused
race test covers that ledger handoff.
The focused race regressions for the handoff, structured mismatch
diagnostics and no-PUT preflight passed, as did `go vet`.

| Evidence | SHA-256 |
| --- | --- |
| Original pre-resume plan | `724dea462c54d894c0d1d53b5ff8d7c682d3d4f5f3e1ed63b664e68bed260145` |
| Read-only action | `b71cd3b0b17d4adb8f21a9c98c5d82714e506ed27c57995e952f714af3c0dcb5` |
| Read-only audit log | `884cb840a9446a3bb27955c6c7ff31c433c72246987c708632074764fcf83422` |
| Original manifest | `46b10976a11930df8419cd0f612b667ff9171fbb249b9ffedf1953c568e9668f` |
| Post-audit ledger | `6aee2455416310f801f4173902450f1a43ee338f7dcfec8c2082f18b81f60010` |
| Updated retained gate test binary | `d717c054e84a43bd8fa8402770b7266e81c29a1c3c4aea8a6ca84b98ba530d3c` |
| Linux owner build with pre-resume gate | `96cb160aa9d880f14994f9fde4d69289971137a042abe43e742c64df22db729d` |

### 2026-11-28 corrected real received-block audit and stock recheck

The corrected pre-resume audit of the untouched checkpoint failed in
380.18s at received block 11920, piece 745, offset 195297280. Its bytes came
from committed block 93, generation 4311, with no staged overlay. This
establishes the same mismatch before the earlier continuation; piece 57
remains a missing-data observation and is not evidence of received-data
corruption. All 1127 original files except the GET ledger stayed exact.
The ledger now holds 2503999488 / 12 GB / 1194 operations, after 94 GETs.
Combining the original and prior copy while removing their common prefix
gives known same-scope spend 3856662528 bytes / 1839 operations. Neither
old ledger was reset. A future copy also needs unused generations above
the prior copy's sequence 5315, rather than restarting from original 4569.

Retained stock starts now force `--verify` after the strict independent
preflight. A network-disabled native VPS race control reproduced callback
with bad bytes from stale received/checked claims and matching mtime when
the flag was absent. With it, stock Transmission repaired the piece and
the entire 64 KiB file matched before callback. Combined race PASS6.88s;
focused retained race, vet and build passed. The real actors remain
stopped; no repair or live continuation was performed. See
[VPS audit and control](VPS_KERNEL_PREFLIGHT.md#2026-11-28-received-block-cloud-audit-result).

## Local compaction at the staging record ceiling

Two native 1 GiB checkpoints reached the record ceiling before the
192 MiB staged-payload allowance. One held 6144 records and 100646913
payload bytes. Its intervals formed 348 connected ranges within their
own blocks. The other held 6124 records and 100319233 bytes across 337
connected ranges. The largest connected range in each had 48 records and
786432 bytes. These counts come from read-only manifest observations.

At record pressure, with room for the incoming payload, `WriteAt` can
merge one connected range before admitting another upload. A candidate
requires at least eight records and 128 KiB of contiguous coverage.
It verifies every selected record and overlays overlaps in write order.
The new record and manifest are synced through the existing staging
protocol before pruning the original files. The temporary payload is
at most one logical block and fits the existing physical reserve check.
Under byte pressure, when a stream holds records, or on definite local
ENOSPC before replacement, the existing pressure flush provides relief.

The 6144-record negative control admitted the next write after a 4 MiB
PUT. The updated path admitted it with zero Store PUTs and preserved an
overlap and a sparse hole after reopen. A corrupt input and a conflicting
output file both preserved the original manifest and files. Focused
ChunkFS race passed in 52.620s, the full ChunkFS race in 117.902s, and
the new Docker kernel FUSE case in 2.731s including race startup.
The focused FUSE race suite also passed in 249.865s. It included the
33554469-byte stock Transmission lifecycle through final publication,
15 source soft deletes and purges, and a complete cold read, as well as
pending-block startup recovery and three kernel ENOSPC cases. ChunkFS
and FUSE vet and the CLI build passed with a peak of 1148383232 bytes
and zero memory events in the network-disabled fixture.

The same kernel case passed natively on VPS in 5.76s, invocation
`0a16395d869e407a8da6f36fd1b6b0ca`. The 6144-record fixture acknowledged
a 16 KiB write, read back its original range, hole and new range, and
reported zero metered bytes and operations. It used half a CPU and
1 GiB without swap, with peak 171012096 bytes and zero memory events.
The kernel mount closed and the cgroup was absent at exit. The test
binary SHA-256 was
`a6bc630da207b1e2c2937f5d727154a2261e494f54a9e3fff6ebf59c0845b743`.
The unit used local test data, a private network and no credential
access. Long-run transfer savings on the real provider remain open.

The current-code replay of four record-headroom race cases ran on the native
VPS from commit `26673cc`. The cases cover retaining admitted payload headroom,
compaction at the 6144-record ceiling, preserving the old manifest on corrupt
or conflicting output, and the absolute tiny-record ceiling. All passed in
56.437s (9.755s CPU) in an unprivileged `sberdav` unit with a private network,
no swap, 20% CPU quota and 768 MiB memory limit. It had no SberDisk credentials
or API access; the binary was removed after the run. Test binary SHA-256:
`17b06ae7f7b8adf9ad5ae72ff82780699d8ae32971cca04a2fc91c4a0e582894`.
This verifies the local staging safeguards on the current build; it does not
measure long-run real-provider savings or close the broader mixed-workload
acceptance gate.

### Paired replay using native staging geometry

The paired offline fixture reproduced the original acknowledged offsets,
record lengths and predecessor block indices from the 6144-record native
checkpoint, with independently generated bytes. Both branches received the
same 2048 writes (33538049 bytes) in the same order. The control replaced
only `volume_io.go` with its version before compaction. During the writes,
the control used 28 PUTs and 48 GETs. The compaction branch used zero
transfer operations and held 120700930 staged payload bytes within the
192 MiB cap.

After explicit `Sync`, the control had used 189 PUTs and 348 GETs, while
the compaction branch used 180 PUTs and 330 GETs. The difference was 27
operations and 113246208 bytes of application payload (108 MiB). Each
branch reopened and matched the full 1 GiB SHA-256
`38065c3b04a37235e05ad40b180ef86c35ab8acbdab7023efdee9e858aa3839c`.
The isolated comparison used one CPU and 2 GiB and exited 0 with peak
924188672 bytes and zero memory events. Its input contains only record
geometry and block indices. These measurements cover the replay through
`Sync`. The current stock lifecycle and real-provider savings are separate
acceptance checks.

| Replay with `Sync` | SHA-256 |
| --- | --- |
| Geometry | `ff714484f24a3048195c0e0f4148c2acf969c78013a1c974240af470c0ba0657` |
| Control log | `163a09eb55577b5598f8268604c7810c4d65bc9e8eb7aab908dce3590b2ea84f` |
| Compaction log | `aec019e896cdec4079cefbe8eb2f462cdf88f42c8cf6a1becc659f091b79e429` |

The full one-vCPU stock/kernel lifecycle with the exact `8ecd76f` owner
passed in 7583.00s in network-disabled Docker. The container ID is
`8b1c66ef00fe52fb11ee27c650a4a101eceec150d6c86213317ebc5c8bd97965`.
One stock writer produced the 1073741787-byte final under the 192 MiB
staging limit. All 537 original sources were proved, soft-deleted and
selectively purged, releasing 2252341248 bytes of emulated provider
quota. The cold kernel read matched all bytes and EROFS with 1025
payload GETs. The cumulative ledger ended at 33508458089 of 64000000000
bytes over 24912 operations.

The separate Docker observer confirmed exit 0, no OOM and no network.
The final mount snapshot was empty. The 2 GiB cgroup recorded 2147762176
peak bytes and 50501 memory-limit events with zero OOM events. A sampled
cold-stage snapshot recorded about 80 MB anonymous memory and 1.10 GB
file cache. The test log SHA-256 is
`f15414fb431b0ed7fbeb217b834e52374a3038ea33750e515ebeb06fa5efba26`.


### Signed 422 during the post-purge 3 GiB cold read

The completed purge audit confirmed 925 permanent deletions and quota
return of 3879731200 bytes. The separately admitted cold reader stopped
at 08:32 UTC on signed download HTTP 422 during range open. Its terminal
report remained FAIL, with no full digest, no provider mutations, mount
absent and zero memory events (peak 73347072 bytes). The failure reason
at the provider remains unproven. Preserve the original invocation and
report SHA-256 `40717125f047be647492033735edeb48a2f5033be67a42626faf9f0fcb06a9ef`.

The new code permits one separately metered signed-range 422 retry after
fresh identity/revision lookup. It never retries a metadata API 422 and
keeps the existing exact range, budget, cancellation and ownership guards.
Old-code negative control failed; the five-group Linux race test passed
in 6.185 seconds with vet, zero memory events, and exact ledger assertions.

The subsequent native cold-read unit itself exited 1 after the signed
download HTTP 422. Its sealed owner SHA-256 was
`9c22721b935cdd4d38edb404932c60fab771bb92db67abf05b0738764719cdfa`, while
the owner build containing the bounded 422 retry was
`60fb77714a9bb34c95347c85fb25f6b704ec3a0eab91f16285e16268ae524ea4`. Its
terminal report records zero provider mutations and a failed full read, so it
does not validate the new retry. Preserve that invocation and report; any
live check of the retry needs a fresh read-only invocation and a new durable
budget reservation.

The signed-range recovery work continued after `7bf1b8f`: commits `ff063b6`
and `da3e3c2` add the bounded fresh-connection preference and its header-stall
regression. Current source through `38dd8c7` passed full `go test -race
./pkg/chunkfs` (153.692 seconds), full root `go test -race ./cmd/... ./internal/...
./pkg/...`, and root/chunkfs `go vet` in network-isolated Docker. The three
focused signed-range identity/budget tests passed again. This is offline proof;
native live acceptance of the fresh-connection preference remains open.

At the latest VPS poll, combined purge invocation
`919acb9aca514afba6e23ae847c040af` and its GET-only audit
`a8bf3168e39c4f498e5cb3b935294945` were both still active. Production RO mount
remained PID 2123201 with zero restarts. Do not start the separate cold reader
until those services are terminal and its exact current budget is re-audited.

A stopped-state local audit matched all 3718 files to the previous purge
inventory except ledger spend. Old cumulative ledger 83632954139/90000000000
bytes, 28389 operations. Two complete reads require at least 90075405010
bytes, so the existing ceiling cannot admit both. The audit SHA-256 is
`2b9f91c9bede49b26c646c4f2a7d9df1ad85901fb7e13cf07e2c83b975444fc7`.
The new Go owner (SHA-256
`60fb77714a9bb34c95347c85fb25f6b704ec3a0eab91f16285e16268ae524ea4`)
passed the local transfer-limit race case and build on Go 1.26.10.
Its isolated maintenance action increased only the ceiling to 96000000000,
with the exact previous SHA, no credential, no network and no reset of
spend or operations. Budget report SHA-256:
`1a3173f87b0eaad7ace4842c83f46536e63c5bf6de8aca351dd3f2abb10577fe`.

A separate new cold read-only service, not a replay of the failed actor,
started at 10:06 UTC as invocation `f5b0e45e6d1d4e12bcbf9bae02893a56`.
It uses one CPU, 2 GiB and no swap; expected final 3221225435 bytes and
the original full SHA-256. It records prefix progress every 128 MiB and
requires EROFS, a full digest, mount absent, original non-ledger inventory
and enough remaining budget for the independent rclone read. At 10:06 UTC
it was active, zero restarts. Production RO PID 2123201 remained unchanged.
The new readback is not accepted before its terminal report.

At 10:26 UTC the cold successor had reported 671088640 bytes of
prefix progress (640 MiB), without claiming a complete digest. A separate
network-isolated root-local terminal auditor was admitted for invocation
`f5b0e45e6d1d4e12bcbf9bae02893a56`, with audit invocation
`741cc909799943dfb663850dcf3241ea` and script SHA-256
`bc6905dd707f6a9a5e51ac3b125450286b432a00ccb4758c904210a9eaca308f`.
It checks the exact systemd terminal instance, controller and owner
seals, monotonic prefix checkpoints, original non-ledger inventory,
ledger accounting, full SHA-256 and EROFS before accepting a success.
It has no network or credentials and does not launch rclone or mutate
provider state. Terminal acceptance remains open.

At 11:54 UTC the same exact successor invocation terminated and its independent
terminal audit passed. It read all 3221225435 bytes; the cold digest matched
the expected full SHA-256
`68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`, EROFS
was confirmed, provider mutations were zero, the mount was absent, and peak
memory was 66764800 bytes with no memory events. The audit report SHA-256 is
`c0fa4d27ffcdb60eadbcccbde97b31190788fc5266db99b45b9967ee50cf3cb1`; its
controller terminal SHA-256 is
`727e19031d75db2e92486005ae8f8d805e609fd3d7f67980896b6c93ae8322e8`.
It verified owner SHA-256
`60fb77714a9bb34c95347c85fb25f6b704ec3a0eab91f16285e16268ae524ea4`, source
SHA-256 `7b9eab0638644047b90ef0677f32348a9b8e83f10e0427a67cc90a53a4a30e42`,
and the exact readback-budget receipt. The cumulative ledger ended at
86883539702/96000000000 bytes and 37632 operations, without reset. The last
23 minutes of this read overlapped the separately scoped 1236-object purge;
the independent audit still proved zero mutations by this reader. This passes
the live cold-read and signed-422-retry gate for that sealed build, but does
not exercise the later bounded fresh-connection preference in `ff063b6` and
`da3e3c2`. Independent ordinary-rclone readback remains open.


### Bounded fresh signed connection preference after transport stalls

On 2026-12-05 the live cold reader reported a 120-second body stall
followed by repeated range-open delays of about 30 seconds; successful
bodies transferred in roughly 0.1–0.2 seconds. This is consistent with
repeated transport recovery, not proof of the provider-side root cause.
The original live reader was not replaced or interrupted.

The successor prefers independent signed-download connections for one
minute after a signed range transport timeout/deadline/reset. This is
adapter-local, synchronized, and the active window is not extended by
subsequent failures. It does not change request ranges, retry limits,
ledger reservations, identity proofs or metadata/upload transport. Caller
cancellation, HTTP errors and integrity failures do not activate it.

The HTTP/2 loopback negative control against 0614aec failed in both direct
interval and streaming remainder modes because the following independent
read reused the poisoned connection. The fixed version passed three race
iterations across five focused test groups (8.598 s total), including
exact GET ranges, exact ledger charges, an uninterrupted concurrent
stream, bounded expiry and concurrent preference updates. Vet passed;
all cgroup memory events were zero. This is offline proof only. Native
performance and the full successor regression remain acceptance gates.

## 2026-12-06 — ordinary rclone read of the purged 3 GiB final

A single strict-TLS ordinary rclone `copyto` read the retained final at
`/_go_sberdisk_rwtest_v150large_eacdfc24b0e44197/files/large-ordinary.bin`.
The provider identity listings immediately before and after the copy were
identical: ID `1526547846`, size `3221225435`. The VPS copy had the exact
expected size and SHA-256
`68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b`.
No provider mutation was used. The existing reservation remained unchanged
at `90104765138/96000000000` bytes and `37635` operations.

The read ran as `sberdav` under a 1-vCPU, 2-GiB, no-swap systemd unit. A
preflight confirmed that the credential was available through a read-only
bind mount and the production FUSE path was absent inside the private unit.
The production read-only mount remained PID `2123201`, with no restart. The
rclone host/plugin were the sealed build from commit `cab8fb0`; this is an
independent reader result for that build, not a rebuild of the newer source.

The action unit `v150large-rclone-readback-v3.service`, invocation
`b5c0acc951df446f82f0d38e80f48d21`, exited 1 after the copy. Its controller
terminal receipt was not written, so the unit is not recorded as a clean
PASS and the action was not rerun. A separate audit verified the exact local
size/SHA, matching before/after identity CSVs, unchanged ledger and terminal
unit state. The retained private audit is in ignored
`dist/current-rc-readback-v3/independent-audit.json` (SHA-256
`68e0f70d24f11f0ff9fb57ef9c92f5d0212d5b139f08e8620496e451d857fc3d`). The
provider data-integrity readback passes; controller terminal-reporting
reliability remains open.

## 2026-12-08 — retained 4 GiB cold read-only acceptance path

The live `v151large_427b23417cd641d0` actor completed publication and an
independent GET-only review of the final and all 1,491 source objects, but its
8-hour process timed out during the full cold FUSE SHA read. The actor is
terminal and must not be replayed. Three cold ranges had passed; full SHA and
EROFS were not established.

`TestLargeOrdinaryStock4GiBRetainedColdReadOnly` continues only that readback.
It requires the exact retained plan digest, scope, provider ID, final size/SHA,
queue digest and namespace digest. It creates the SDK client with
`sdk.NewReadOnly`, reopens the existing 96 GB transfer ledger without changing
its ceiling or counters, and requires three cold ranges, full-byte SHA-256,
`EROFS`, and unchanged queue/namespace digests. The only allowed state change
is the cumulative ledger increasing for observed GET traffic. It uses the
original mountpoint because the completion queue binding includes that path.
Read-only queue binding now opens through the review-only API; any binding
migration fails closed. The exact authorized tmpfs credential was verified at
mode `0600`. The first live read-only attempt used `cat`; after four minutes it
had read 64,094,208 bytes (~16 MiB/min), so it was stopped before the bounded
deadline. The test mount was removed, production RO remained mounted, and the
plan SHA stayed exact. The original ledger was retained at
`46,001,356,689/96,000,000,000` bytes and `10,044` ops (increase of 66,289,664
bytes / 563 ops); no refund or reset. The helper now uses `dd` with 1 MiB
reads to reduce small FUSE read calls. A later live 1 MiB-block reader reached
558 MiB after 11.5 minutes; one provider range read took 62 seconds across
metadata lookup/open. The bounded consumer timeout is now 110 minutes inside
the unchanged 2-hour outer test limit. The earlier 90-minute reader has ended;
its retained partial result and the separate v4b continuation are recorded
below. Linux/amd64 test-binary cross-compilation and `go vet ./...` passed.
Full cold SHA and EROFS remain open pending a complete read.

The v3 live 1 MiB reader stopped at its 90-minute read deadline after
4,233,101,312 of 4,294,967,259 bytes. Its partial digest was
`d577940af430a32823f6253ab0bb61014ac86bd2a240027f789aa2d6e496e87f`; that is
not full-file acceptance. The 96 GB ledger advanced to
50,247,139,217 bytes / 14,096 operations and was neither reset nor refunded.
The test mount and scope/cgroup were absent afterward, while production RO
`/mnt/sberdisk` remained the same `sber: fuse.rclone` mount. A pre-exec
permission-denied launch did not run the test or change the ledger.

A separate v4b GET-only continuation passed in 4868.77s on the same retained
final and original ledger. With a 110-minute consumer inside the unchanged
2-hour test/scope bound, one CPU and 2 GiB/no swap, it read all 4,294,967,259
bytes and matched SHA-256
`8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`. Three
cold ranges, EROFS, exact plan/final identity, and unchanged queue/namespace
digests passed. The SDK blocked mutations. The ledger advanced from
50,247,139,217/96,000,000,000 bytes and 14,096 ops to 54,542,204,780 bytes and
18,195 ops without reset/refund. Independent teardown found the scope/cgroup
and exact test mount absent; production RO PID 2123201 remained unchanged.
Invocation is `e1bbc5784cf9444183f85364d50a15dc`; test binary SHA-256 is
`6f5e69c3ee492f49bce86a95777fa90931a34d49d9e289ae3e4f2a44c81b899f`. The
earlier v3 timeout remains retained and the writer was not replayed.
