# Native 1 GiB checkpoint recovery (2026-11-29)

Follow-up to [the signed-download body timeout](VPS_IMMUTABLE_BODY_TIMEOUT_20261129.md).
Original actor `759ec30623794cd3`, invocation
`c98bd4fafdc44d8184647fd4a2d53a02`, remains failed at 66.1%.
Do not restart that actor or reuse its frozen historical ledger.

## Exact recovery on a copied checkpoint

The sealed source for the tools is `38bc403`, tar SHA-256
`ddb5b32a1bf3b3e834c20680ee923a8c46f977d2329e1d0fffbfa79c3c77800a`.
The original terminal inventory (6784 entries) was fully rehashed.
The copied `state`, `journal`, `queue`, `stock` subtree contains
6767 entries, all exactly matching the frozen inventory before recovery.
The first local copy attempt requested source.torrent at the wrong level;
the torrent was already included under stock/. No network or provider
operation occurred during either copy/inventory verification.

Copy: `/var/lib/sberdav-recovery-759ec30623794cd3-38bc403`.
Original is not a continuation branch. Only the copy owns new spend.
Do not reset, refund or merge competing branches without a new review.
The copied queue/stock paths still bind the original absolute paths.
Do not start a writer directly on this copy: a new reviewed mount namespace
and explicit continuation admission are required.

The one-use helper built offline with no external network (vet clean):
`18db6c89bf64878568666fb2118ae2037dacba93562ce90d03050e74aaaf9915`.
In the restricted native GET-only unit, invocation
`302dee8e0ced450f9dd929657c99e589`, exact local SDK receipts and
before/after provider ID, size, path and revision were checked. Full
4 MiB bodies matched their expected SHA-256:

| Object | Provider ID | SHA-256 |
|---|---:|---|
| pending | 1516805461 | d3a4a867d367f9894453dbdfc613f1a5dbba5214c7c905d1a8ec7afbddd873e1 |
| predecessor | 1516706322 | f8a2b0f09b17d8935a8132b13873041306c0a26e3366df5e6960496167d40d75 |

Runtime 4.640s, exit 0. No SDK writer or cloud mutation. Before GETs,
the copy ledger durably reserved 16777216 bytes / 1024 operations,
preserving cumulative spend and original ceiling. No refund.

The separate offline local recovery unit had PrivateNetwork=yes and
credential paths inaccessible. It reconstructed the pending bytes from
the independently downloaded predecessor and all 32 retained staged
records for block 18. Reconstruction matched the full pending proof.
Production `Volume.Recover` used an exact in-memory GET-only Store,
then committed the verified existing object without a new PUT. Exit 0,
runtime 1.958s. The predecessor is now retired, not deleted.

Independent recursive diff: all 6784 original entries still match;
only copied manifest and ledger changed, exactly 32 confirmed stage
files were pruned, four proof files added. Copied stock, queue, and SDK
journal are byte-identical. References 590 -> 591, records 6144 -> 6112,
pending 1 -> 0. The final is still absent. No GC or purge performed.

- Original manifest: f4ff9cd6f782587b41148d52ad646254206d8efe9259db1de4c19df5c16844e7
- Recovered manifest: 1000877ac68dc192a67fe2ab098622acb75130aa18070f2a2a4d0b713721dd5d
- Original ledger: 801269ec1cdf437f4c39a825f9171916f537804dc6e4bd6323248f1263af8b6f
- Recovered ledger before claim audit: 587c8bb0f87cc7692effe21fbc33d3e88758e1800cc2139a6982fdca85a06965
- Recovered cumulative spend: 16173236187 / 64000000000 bytes; 6671 ops.

## Claimed-block audit, distinct from stock resume

The existing retained stock fixture is specifically 512 MiB. Do not
substitute that profile for this 1 GiB scope. A separate bounded
read-only helper uses the production torrent and resume parser, independently
reproduces all 4096 torrent piece hashes and the full seed SHA, then
compares every claimed 16 KiB block to the reconstructed volume. It reads
in 4 MiB groups, with the current exact source keys as its allowlist and
at most 512 Store GETs. Every admitted GET passes through the durable
copy ledger; no writer is constructed. This is not a kernel FUSE readback
or a resumed Transmission run. No local full-file seed is created.

Torrent SHA: 6f3f2238179da91ad663f867dc3a154ef23c768858624361b55dfd51e860f553.
Resume SHA: 027bf12fb863a10d6cf579d13d3c4b0d9fe99691040eca6a94b68f319513919b.
Audit binary: 095a5d37dfc0d782053b2b7037ba89f97b346aeaf43eb0432afc9011e02d511e.
One-use unit `sberdav-recovery-claims-759ec30623794cd3.service`,
invocation `9e0e0a4b1a364934a551aa4887f86847`, 256 MiB memory,
50% CPU, zero swap, 1900s runtime limit. Original claim count 43312,
missing 22224, 227 current refs. The unit exited successfully: all 43312
claimed blocks (709623808 bytes) matched the independent seed, using 227
source GETs in 240 groups and zero mutations. Result SHA-256:
1e06040ed6a2465142b9e6d77722e772da66c698d36f287a0eb83fcfe5ad58ee.
The copy ledger reached 17125343195/64000000000 bytes and 6898 ops;
raw SHA-256 e3899adce5d7bec7fd86eb331bb791cf6f597b8010e815f752e79b11b92d31dd.
The failed original actor and its ledger remain frozen.

Private source and builds retained under
`dist/38bc403-pending-recovery-759ec30623794cd3/`.
First two claim helper build attempts failed locally (shell quoting,
unused imports), corrected v3 build/vet passed before deployment.
Production RO stayed active, PID 2123201, NRestarts=0.
Fresh uninterrupted 1 GiB, resumed publication/cleanup, and v1 remain open.

## Offline kernel preflight

Sealed 38bc403 source: all six required kernel FUSE/stock Transmission race
tests passed, no skips. Container exit 0, OOMKilled=false, all cgroup
memory events zero, peak 631500800 bytes. Runtime 81.45s including
build and vet. Owner SHA 92abea9f3af398437d4e10f20aabea148742b9f025dc9450085fb8bb6d677706
matches the independent recovery build. Logs in kernel-preflight/.

The separate real kernel FUSE preflight read three claimed 32768-byte ranges
at offsets 0, 536870912, and 1042776064 from the recovered copy. Expected
SHA-256 values were f848f416e29a58040f337c37a71a5c08ed70a7b45f6db4a4958d1c52962e753f,
6612bf156f5e2d3ea766cb70aef97bab5da39f160220758c6f3c7871a3c51c48,
and cab7203989eeeaae3306deda8e9c0d4ccc18bbd848409ef7f70150194f1f88a0.
All matched through the mounted kernel path, with two 4 MiB source GETs.
The first one-use unit failed before mounting because NoNewPrivileges blocked
fusermount3; it made no cloud request or state change. The separately planned
v2 unit, `sberdav-kernel-read-v2-759ec306-38bc403.service` (invocation
34744ca54ce543cf8c51754b8f57f156), exited 0 in 8.847s. Result SHA-256:
e0dde55595fbf8660d9f68b7e64b6de0af1902929269772ea801b8661f311e12.
The copy ledger is now 17133731803/64000000000 bytes and 6900 ops, raw
SHA-256 d5613d51cf82de10ea850417175e71b82151dd97c261c227b22cf8b17173bdbb.
Both test mounts are absent; production RO is still PID 2123201 with zero
restarts. There was no writer, POST, cleanup, or stock restart. This validates
sampled claimed ranges, not a completed 1 GiB lifecycle or v1 acceptance.

## Exact retained lifecycle continuation runner

The current source now contains a separate one-use 1 GiB continuation path.
It cannot create a fresh namespace or adopt the failed original actor. A
SHA-256-bound external plan must identify the recovered copy bind-mounted at
the original absolute paths and pin the namespace tree, recovered manifest,
cumulative ledger, queue identity/job/binding, both empty cleanup policy
ledgers, original torrent/resume and complete Transmission client inventory,
plus the terminal claim and kernel-read results.

The runner forces Transmission disk verification before downloading missing
pieces. At its callback barrier it performs full provider proofs for every
current and retired source and checks each exact owned receipt. It then requires
the complete kernel SHA before releasing the original completion callback.
Only the source set observed at that barrier may enter final publication,
owned soft-delete and selective purge. Terminal acceptance additionally checks
per-object confirmed effects, quota deltas, an open FD, full normal-SDK final
SHA, cold full kernel SHA and EROFS. The failed original state remains frozen.

The synthetic recovered-checkpoint fixture and plan guards pass under the race
detector; go vet passes. A distinct network-disabled preflight is available for
the VPS bind-copy. No continuation writer or new cloud mutation has run yet.

## VPS preflight of the continuation plan

The runner checks the production owner hash and rebuilds the original torrent
from the deterministic seed before mounting. Its loopback seed limit reserves
bytes atomically across concurrent requests. The callback records the exact
provider source identities and hashes after confirming the manifest did not
change during the independent reads. The whole-run quota comparison starts
with the 591 sources already present and uses the full source set for the
separate purge quota check.

The native checkpoint check passed in 7.63s with one CPU and a 512 MiB
limit. The unit bound the copy read-only at the original absolute path,
disabled networking and had no access to the token. It found 591 source
references, 6112 staged records and a cumulative reservation of 17133731803
bytes over 6900 operations. The sealed plan SHA-256 was
`3fc2a2f22b82d0556ef74386b5db1496912fbdf2020f877d5d672c04db0a3ebd`
and the native test binary SHA-256 was
`d269b5571220ca44e0d5aada94dac57a8613ef4ae22492d3e16652d3240b6432`.
Focused Linux race tests and vet also passed.

The live continuation started once in
`sberdav-retained-live1g-759ec306.service`, invocation
`a0e1c6bfb8da475dad42d08ed80faeae`. The unit uses one CPU, 1536 MiB RAM,
zero swap and a 44100s runtime ceiling. The first poll showed Transmission
verifying the recovered file at 0.78%, with 66.08% reported valid, and
17150509019 bytes reserved over 6904 operations. The production RO mount
was active at PID 2123201 with zero restarts. Final publication and cleanup
require terminal evidence from this invocation.

## Independent audit of the resumed actor

`scripts/audit_retained_native_lifecycle.py` uses the sealed plan and
test binary, production owner, exact systemd invocation and original
manifest and ledger hashes. It requires a successful process exit and
the matching test's PASS sequence in the systemd journal. It checks both
test mount paths and confirms the service cgroup has no processes.

The audit uses the same durable receipt checks as the fresh lifecycle audit.
It matches the callback's source list to all 591 original keys, hashes
and SDK upload receipts, including the recovered pending block. It then
verifies the final manifest, exact GC and purge effects and the cumulative
transfer ledger. It compares the whole-run quota delta to the original
591 sources and the purge delta to the actual total number of removed
sources. Full SDK and cold kernel reads are evidenced by the sealed test
result. The auditor itself reads local evidence and makes no provider calls.

Four retained systemd proof tests and the 21 existing fresh lifecycle
audit tests pass. On the VPS, the auditor refused the exact live running
invocation before checking the terminal files.

## Cached source reads during Transmission verification

The resumed check uses small reads from the mounted file. The previous cache
path copied and hashed the entire immutable block for each partial read.
The updated path verifies the full payload, saves its digest in the bounded
cache, checks it against the manifest and copies only the requested range.
It still verifies the staged records and applies them in journal order.
Cold misses use the existing network and durable payload limits. Cache
invalidation rules out reinserting bytes from a GET that overlapped deletion.

On Linux, the warm 16 KiB range benchmark against a 4 MiB block went from
2.03–2.12 ms and about 4 MiB allocated per read to 1.96–3.26 μs and 16 KiB.
This is a local cache measurement. The current VPS process was built before
this change. Its live recheck reached 81.25% in the same invocation.

The ChunkFS package passed its Linux race suite, and the final cache
tests covered wrong manifest digests, private range copies and a GET
overlapping deletion. Kernel FUSE tests passed for staged RO recovery,
stock Transmission SIGKILL/resume with all 8 MiB verified, and the
two-file stock lifecycle through the local HTTPS SDK emulator.
Owner vet and build passed.

After disk verification the same VPS actor resumed downloading. At 68.1%
it had passed the original 66.1% failure point. The observed ledger was
18358468571 bytes over 7192 operations, and peak memory was 101101568
bytes. Publication and cleanup await this invocation's terminal result.

The next code revision reduces staging allocations on each small write
by reusing spare capacity in the record list and reading the committed
staged byte count for pressure decisions. The persisted format and
write/sync/rename order are unchanged. A failed local append with spare
capacity preserved the old manifest, acknowledged data and byte count.
The focused ChunkFS race pass took 47.08s. Native Linux kernel tests
passed in 32.18s with three ENOSPC boundaries, global staging pressure
and stock Transmission SIGKILL/resume. Vet and owner build also passed.

## Scheduling at the staging record ceiling

The live actor still used the earlier pressure policy. A read-only
snapshot at sequence 49053 showed 6144 staged records across 165 blocks.
The byte budget had headroom. The old policy considered eight blocks and
selected 64 records (1 MiB). Ranking all blocks by record count yields 128
records (2 MiB) for the same full 4 MiB block upload in this snapshot.

At the record limit the scheduler now chooses the block that frees the most
record slots, with journal order breaking ties. At the byte limit it keeps
the eight-block lookahead. Explicit flush and truncation still use journal
order. The limits and on-disk format are unchanged.

With 6144 evenly sized staged writes and a denser block outside the first
eight candidates, the regression admits 49 additional writes after one
upload, frees 96 record slots and verifies every staged byte in the
uploaded block. The one-CPU Linux ChunkFS race checks passed in 55.34s.
Kernel FUSE passed ENOSPC, global staging pressure and the 8 MiB stock
Transmission SIGKILL/resume in 31.03s. Vet and owner build passed.

## Resumed download complete

The same VPS invocation reached seeding and recorded `hook.entered`.
The 1073741787-byte volume had 251 current and 686 retired source
references, 6131 staged records totaling 100450267 bytes, and no active
pending or final record in the observed manifest. Its memory peak was
215445504 bytes. The copy ledger had reserved 22338863067 bytes over
8141 operations. The original registered job remains behind the
prepublication proof and full kernel hash. The completed download is
evidence of stock resume on the VPS. Publication and cleanup require
the remaining invocation evidence.

## Prepublication proof and completion verification

At 05:01:43 UTC on 2026-11-30 the same invocation recorded the independent
provider identity, full SHA-256 and owned receipt proof for all 937 sources.
It also read the full 1073741787 bytes through kernel FUSE and matched the
deterministic seed SHA-256. The source proof SHA-256 is
`56969585df13a0770d5d5eabfb99e71525405628df99c37a0a4e01e0256c21d7`.

The callback was released only after these checks. At 05:06:47 UTC the
mounted worker committed the `verified` job after its own torrent piece
and file hash verification. The observed copy ledger was subsequently
24612175835 of 64000000000 bytes over 8685 attempted operations. At this
checkpoint the exact invocation still ran with zero restarts and a
235360256-byte memory peak. Publication, GC, purge and cold readback
require separate evidence from later stages.

At 05:19:20 UTC the SDK durably recorded the owner-bound version 2 receipt
for the 1073741787-byte final. Its source SHA-256 matched the independent
prepublication proof. At 05:20:33 UTC the journal had 938 upload receipts
and zero pending uploads, and the copy ledger had reserved 27925675958 bytes
over 9185 operations. The same invocation was live, the manifest final
remained unverified and the queue had no GC or purge transaction. The receipt
proves the upload response and original source identity. Full provider
readback and cleanup still require confirmation.

At 05:23:48 UTC the owner completed the provider readback and committed
the verified final. The queue archived its completed publication job and
recorded a cleanup event. At 05:24:41 UTC the final was not yet pruning,
there was no cleanup transaction, and the same process remained active.
The cumulative ledger had 28697427857 bytes reserved over 9296 operations.
The terminal independent SDK/cold kernel reads, exact cleanup effects and
quota result remain open.

## Terminal result of the retained lifecycle actor

On 2026-11-30 at 07:23:48 UTC the two-hour cleanup deadline expired in
source `metadata_before` during detached review. Invocation
`a0e1c6bfb8da475dad42d08ed80faeae` exited 1 after 18201.48s. The verified
final remained out of pruning and no GC or purge transaction was present.
The journal held 938 upload receipts and zero pending uploads. The retained
ledger was 32224837484 of 64000000000 bytes over 12103 operations. Memory
peak was 235360256 bytes, with no remaining mount or cgroup. The original
actor stays terminal. The production RO mount retained its PID.

## Separate GET-only cleanup review from the verified final

An offline preparation revalidated all 937 original source receipts and
the one owner-bound final receipt. It copied 958 entries in state, queue
and SDK journal to a new private directory and matched their exact bytes,
modes and owners. The original remained unchanged. The review snapshot
SHA-256 is `29cf0c2e976e5b5c3489031261b313a18ac4879c21534682e48f304a1815c653`.

Invocation `17a642ef72544ac8b735b9ea0cddc9d2` started the native
`plan-completion-gc` command using the verified `da290b3` owner binary
`18e6d05f5dbdb7f6f5fa7f27032d907199e34f1ad81557275faada8c056da908`.
The unit binds only the copy to the original CLI paths in a private mount
namespace and mounts its SDK journal read-only. It has one CPU, 1536 MiB
RAM, no swap and a 6900s lifetime. Its ledger inherits 32224837484 bytes
and 12103 operations with the original 64 GB limit. The first observation
showed 32333889388 bytes over 12118 operations on the copy and the same
original ledger hash. This action only plans from current provider IDs and
content. Cleanup dispatch requires the completed and reconciled plan.

The local auditor `scripts/audit_retained_gc_review.py` reconciles the
planner's terminal journal marker and exact plan SHA-256 with the sealed
copy, original source proofs, archived job, manifest and final upload
receipt. It requires the original inventory to match and the copy to
differ only at the cumulative transfer ledger. The ledger's mode stays
`0600`. Its atomic write adopts the planner's UID and GID, which the
audit matches against the exact invocation's journal record. The audit
uses no provider calls and grants no deletion authority.

The audit suite passed 162 Python tests and the native terminal verifier
passed 15 tests. The audit on the VPS rejected the still-running planner,
as expected. A separate in-memory comparison used all 937 original rows
and matched the saved archive, copied manifest, protected final receipt
and custody of the ledger. That comparison used the already retained
source proof. Positive planner acceptance requires its terminal evidence.

The exact planner exited 0 at 08:51 UTC on 2026-11-30. Its plan
SHA-256 is `05c426c05f3fadd0a9eef2642012cc5aab45c0badd76dc9063922cf8dae64e4c`.
The independent terminal audit matched all 937 source IDs, keys, sizes
and SHA-256 values (3930062848 bytes) and the exact original final
(1073741787 bytes and the owner-bound receipt). It matched the original
inventory and every non-ledger entry in the copy. The copy's mode-0600
ledger advanced by 5003804635 bytes and 1071 operations to 37228642119
of 64000000000 bytes and 13174 operations. The original retained ledger
kept its earlier SHA. The cgroup was gone, and systemd recorded a 29.9 MiB
peak with zero swap. Production RO kept PID 2123201 and zero restarts.

The exact limits for a separate soft-delete execution are recorded in the
private action review with SHA-256
`2cfdd3a4d7da721defcea9e958a5e9742904f1aff4f226bd35366ed1645518de`.
Its boundary is 937 address-specific soft deletes, zero upload or purge
POSTs, the same carried ledger, and the existing protected final. It
requires a fresh CLI proof before dispatch and never repeats an unknown
POST. The earlier failed actor and original snapshot are retained.

The first new soft-delete invocation `0f899dc421ac4c9da84720bff5552e7c`
exited with systemd `226/NAMESPACE` before the owner executed. The
production FUSE mount rejected traversal during direct namespace
masking. The terminal auditor rechecked the full copy and original, and
the ledger still held 37228642119 bytes over 13174 operations with no GC
or purge transaction. The failed systemd invocation is retained.

A separate loopback-only preflight confirmed the private read-only
`/mnt` tmpfs hides production, the copied state and both journals bind at
their original paths with the expected access, and the plan SHA matches.
The updated soft-delete action review SHA-256 is
`feb249db23bf080edeee4eab8b19eb879243b47e1a120b154a88181c0033f229`.

The new `sberdav-cleanup-soft-delete-v2-759ec306-da290b3.service`
invocation `90787a503da14fb281a63f140f3206e4` entered fresh provider GET
verification. At 08:56 UTC it was running as PID 2895950 within one CPU,
1536 MiB and a four-hour service lifetime. The copied ledger reached
37295750983 bytes over 13184 operations. The queue still had zero cleanup
transactions. This checkpoint proves startup and read progress. Exact
soft-delete effects require the terminal receipts from the same unit.
The production RO owner was active at PID 2123201 with zero restarts.

The terminal soft-delete auditor checks the exact systemd invocation,
transaction and all SDK Trash receipts against the original source
proof. It permits only the final-only manifest transition, cumulative
ledger, exact Trash receipts and completed transaction. The archive,
binding bytes, upload receipts and unrelated evidence must stay exact.
The audit completed 12 focused tests across GC planning and execution.
The full Python suite ran 249 tests with two gated skips. A native call
refused the active invocation before inspecting its mutable evidence.
The 12 focused fixtures also passed with native Linux file modes in a
loopback-only VPS unit without access to credentials or the production
mount. The unit exited 0 after 443ms.
Fresh provider Trash, final content and quota still require a separate
GET-only plan after a successful soft-delete terminal result.

At 09:30 UTC the same live invocation recorded its exact `prepared`
transaction and started the additional read proof. An independent local
comparison matched the transaction plan and active fence to the sealed
SHA-256. It matched the original inventory and all copied evidence
outside the ledger, the binding rewrite and the two transaction records.
The binding content and protected final manifest matched their originals.
The audited ledger observation was 42383441698 of 64000000000 bytes over
14265 operations. The transaction had zero attempts and the SDK had zero
Trash receipts. The production RO service was active with no restarts.

The retained purge-review auditor is ready for a separate terminal
GET-only plan. It rechecks the completed GC audit, every exact source
object, the final-only frame and manifest digest, the quota arithmetic
and the cumulative ledger. The purge plan's receipt-set digest must
match the actual completed Go transaction bytes. That encoding was
checked against the older, already consumed four-source VPS plan.
The full Python suite ran 256 tests with two gated skips. Nineteen
focused audit fixtures passed in a native loopback-only VPS unit with
credentials inaccessible. These checks grant no purge authority.

The temporary terminal observer
`sberdav-retained-gc-terminal-observer-759ec306.service` started in
invocation `4e8b4ca58ba74ff9aa5a86ae61960a7c` as PID 2906887. It observes
the exact existing GC invocation with credentials hidden, loopback only,
64 MiB of memory and a four-hour lifetime. The operator SHA-256 is
`8a43b16de7501ec56b7255fadfa7885584535518d991b7f88b35efc31cec89c7`.
On an audited successful terminal result it writes only the private
`review/gc-terminal-audit.json` report. This service performs no provider
operation. The GC owner was still active when the observer announced
readiness. The ledger then held 45344620285 of 64000000000 bytes over
14864 operations during the additional read proof.

At 10:04 UTC the same GC invocation finished the source proof and opened
the `executing` phase with zero attempts. The Volume then read the entire
protected final again before admitting source effects. At 10:09 UTC an
independent active snapshot matched four confirmed soft deletes and one
in-flight intent to the exact reviewed source keys and SDK receipts. A
later snapshot matched 13 confirmations and one in-flight intent, with 14
exact Trash receipts and the verified final's key, size and SHA-256 intact.
The ledger reserved 48309993176 of 64000000000 bytes over 15473 operations
at this checkpoint. The terminal observer was active. These are progress
observations for the same invocation; whole-scope confirmation requires
its terminal audit.

At 10:22 UTC another exact receipt comparison matched 58 confirmed
effects and 58 original-ID Trash receipts, with one further in-flight
intent and the protected final intact. The cumulative ledger was
48309993176 of 64000000000 bytes over 15563 operations. It retained all
previous reservations.

## Completed 937-source soft delete and current Trash review

At 12:16:45 UTC the exact original soft-delete invocation
`90787a503da14fb281a63f140f3206e4` emitted its complete commit marker
and exited 0. The independent terminal observer exited 0 after writing
`review/gc-terminal-audit.json` at 12:17:00 UTC. Its SHA-256 is
`dd604a374ef916c3c84b6535b00998512740756961c354fa6bf12f086572e8d5`.
The transaction SHA-256 is
`32c011dd7ecea7e887b56feca67c6c5a8b3ac677847a15687b42acac5783164f`.
The local audit matched 937 confirmed original IDs totalling
3930062848 bytes, the same verified 1073741787-byte final with zero
source references, and the exact frozen donor bytes. The ledger carried
48309993176 of 64000000000 bytes over 17320 operations. Production RO
remained active with its original PID and no restarts.

Separate unit `sberdav-retained-purge-plan-759ec306-ae7583f.service`,
invocation `6dab04085c4a4e1cba1c0f86a8f479c4`, started a fresh GET-only
plan on the same completed private copy. It pins the packaged
`ae7583f` binary, original canonical paths in a private mount namespace,
one CPU, 1536 MiB, no swap and a two-hour lifetime. The journal and
existing credential are bound read-only. The command verifies current
Trash, the protected final and quota before writing a new review.
Permanent purge requires a separate invocation with the audited plan.

The GET-only review exited 0. The independent auditor matched the
937 original IDs, byte counts and original SHA-256 rows, the final-only
frame, complete GC transaction bytes and quota observation. Purge plan
SHA-256 is `691fb664cbfb97a41db0f13130e9a97aa7ecdcc2c9513aac1195efe597bce06b`.
The ledger then held 49383734963 of 64000000000 bytes over 17468 operations.

After a successful loopback namespace preflight, separate selective
purge invocation `c3457a5cce984e00b8b499299395680e` started as PID
2960500. Its exact action SHA-256 is
`790c1199399c15c91c948b611fa476fe24d8a5f85ff87f22619bc2cf9dc7a06a`.
The scope permits at most 937 address-specific purge POSTs, no uploads
or soft deletes, and has a four-hour cap with one CPU and 1536 MiB.
It repeats the whole reviewed final and Trash proof before effects.
At 14:50 UTC the transaction contained two confirmed effects and one
in-flight intent. The ledger had 50457476750 bytes over 17636 operations.

The independent pre-effect inventory sealed 1895 non-ledger entries
with SHA-256 `d33acaa4389b3d3e5a7e4ca70d843d5e470310255156b04a5fc6be99cfa2b3f7`.
The separate loopback-only terminal observer is active in invocation
`7f49c8d0eebd4602913ca9360e034c93`. It checks the exact native exit and
quota marker, all 1874 attempted/absent records, unchanged final and
other files, original donor bytes and cumulative ledger before publishing
a local terminal report. The new audit script passed six tests locally
and on the native VPS. The full Python regression passed 268 tests
with two gated skips.

### Permanent purge and quota return confirmed

The exact invocation `c3457a5cce984e00b8b499299395680e` exited 0 with
all 937 source effects confirmed. The independent terminal audit
SHA-256 is
`13079147023919b77be0447edfd7510a7ae5269a9d31fa6b7535d2e0ecbbcde9`.
It matched 1874 SDK attempt/absence records, the protected final and the
frozen original donor. The provider returned 3930062848 bytes of quota.
The audit made zero provider calls. The cumulative ledger reached
51531218537 of 64000000000 bytes over 19638 attempts. The production
read-only mount retained its original PID. Independent cold readback of
the complete retained 1 GiB final remains open.

### Independent ordinary rclone read after purge

On the one-vCPU VPS, the packaged `475c9e8` rclone and read-only SberDisk
plugin listed the retained final, downloaded all 1073741787 bytes with
`copyto`, and listed it again. Both listings returned ID 1517585045 and
the same size. The full copy matched SHA-256
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
Invocation `96f7fbd9798c44989d157649832ee46f` exited 0 after 272.44s
with one transfer limited to 4 MiB/s, 50% CPU and 512 MiB without swap.
Peak memory was 537149440 bytes, with 7136 memory-limit events and zero
OOM events. The temporary copy and cgroup were absent after exit.

The independent local audit bound the result to the native invocation
and matched all 3763 non-budget files. Its SHA-256 is
`388904a710ed06f90b0650b96c3733f142fe07d217ed5f5094c9fd70bcfd550b`.
The ledger reserved one whole-file read and three rclone commands,
ending at 52604960324 of 64000000000 bytes over 19641 operations. Two
earlier setup attempts stopped before reservation and provider access,
first on original ledger permissions and then on the offline adapter's
object ceiling. The successful action used the original local ledger
owner and ran the network client as `sberdav` with a read-only credential
bind. The production read-only service had PID 2123201 and zero restarts.
The independent cold kernel read of this 1 GiB final is still pending.

### Native full cold FUSE read of the retained 1 GiB final

The exact `058fa3b` archived owner started a separate read-only kernel
mount of a byte-identical copy of the completed checkpoint. The private
namespace binds that copy at the original queue and state paths. The
inventory matched all 3763 non-budget files. The independent preflight
verified journal and credential read-only binds and the copied ledger's
accessibility without external networking.
Its invocation was `b3a6cbf85253499fb7168d7831fcfe7a`.

The one-use read action SHA-256 is
`94ffab772eba64ae8256e0243a6c51d606a24c6e63230efa10d4bd635f8c729d`.
It carries the rclone read spend at 52604960324 of 64000000000 bytes over
19641 operations. The new action permits at most 1600 MiB of reserved
payload and 24000 operations over four hours, on one CPU and 1 GiB without
swap. Its target is the complete 1073741787-byte file under ID 1517585045.

Read-only invocation `d662705ed8204f4a9c24299081421b76` passed the
complete kernel read in 6824.47s with EROFS, ID 1517585045 and SHA-256
`94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432`.
The original owner build reserved 1073872859 additional bytes over
18432 operations, reaching 53678833183 of 64000000000 bytes over 38073
operations. Peak memory was 63664128 bytes with zero memory events.

The credential-free observer `20a210a8cc2f4dc7bfff5a17d784abd3` confirmed
owner exit 0, mount and cgroup absence and all 3763 non-budget files.
The source evidence remained byte-exact and the terminal observer made
zero provider calls. Its audit SHA-256 is
`d93da698d50dbf855637e435155ac729e27c880fd258242fa307e46f507923e8`.
