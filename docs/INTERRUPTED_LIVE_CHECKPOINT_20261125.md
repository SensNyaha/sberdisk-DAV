# Interrupted live GC and source review — 2026-11-25

Two previously launched live actors stopped at practically the same time:
2026-11-25 08:03:41 UTC (12:03:41 at the development PC).
Both Docker records show exited 255, OOMKilled=false. The cause is
unknown; this is not evidence of an API fault or of successful completion.

The independent local inspection used stopped containers, read-only
volume mounts and an isolated network-disabled Docker helper. No token
or credential file was read, no source volume was mounted writable, and
no provider request was sent by the audit.

## 512 MiB cleanup

Actor `go-sberdisk-fresh512-172gc-resume-06581f5d28084549`.
The current transaction was copied without changing its source volume.
The phase is paused; all 72 attempts are confirmed. No new durable intent
is present. The receipt is byte-identical to pass 3; the active fence
still references the original 172-source plan.

The independent paused-prefix auditor checks the pinned canonical
plan and historical source review, the original consent for 172 IDs,
the continuation consent for the remaining 124 IDs, all three exact
24-source prefixes, unchanged queue seal, log markers, original
48-confirmed baseline, current receipt bytes, active fence and
non-regressing cumulative transfer ledger.

```text
python scripts/audit_gc_paused_prefix.py --dist dist --snapshot dist/98aa42a-interrupted-actors-audit
```

Verified local count 72; remaining 100. Transfer ledger 11225757578 /
24000000000 bytes, 5303 attempted operations. Since the continuation
baseline, an additional 1627389878 bytes and 591 operations were charged.
Keep these charges, including incomplete reads, on the next exact clone.

| Local snapshot artifact | SHA-256 |
| --- | --- |
| gc-current-tx.json | abb054756f87d4b67e30a05bb6c6b3012e1e318d7c23048b7168adb846b2f1da |
| gc-active.json | 90916ef538a9226cf6cc6ae4ef14f5a8ef3c17b4378da8f2bca867a3d7d53a86 |
| gc-budget.json | d0bf4eaf0a385969d6b8dc80899f9bfd51a2556990aa15a9706708479609cba6 |

No authorization to perform deletion is produced by the auditor.
A new verified-TLS GET-only check must prove the original final, exact
72 Trash IDs and all 100 remaining source IDs before further deletion.
The audit does not assert current provider visibility. Permanent purge
and exact quota recovery remain independent later gates.

## Interrupted 1 GiB full-source review

Actor `go-sberdisk-final-full-source-recheck-a8325aa29ec64eea`.
The last retained progress marker is 384 original torrent pieces,
24 source proofs and 25 data attempts, not a complete reconstruction.
All 591 regular non-ledger files under state, queue and journal matched
their read-only donor by filename and SHA-256, including the pending
multipart marker and blocked job. SHA-256 of the sorted local comparison
manifest: `2b170be63be1741a16cfa3c46f0abec9374c0459d4ec5dab5edc3a5f6092e454`.
This is a scoped state comparison, not a whole-volume or provider proof.

The carried ledger is 12486442971 / 24000000000 bytes, 2852 operations,
an increase of 113246208 bytes and 83 operations from the action baseline.
The increase is a reservation count, not proof that every requested byte
was received. Its SHA-256 is
`95518051ac27555f5f0c416b6f9e62bc07396976a798e08d5a30294cfa186ffe`.
The original multipart uncertainty remains quarantined. Do not replay
the uncertain POST or treat the source reconstruction as accepted.

All copied evidence and the terminal Docker projection are retained
under `dist/98aa42a-interrupted-actors-audit/`. The ten synthetic
paused-prefix audit tests passed. No live credential is configured for
the current remote session. Neither stopped actor was restarted.

## Latest sealed-code regression

The immutable `98aa42a` archive SHA-256 is
`4ea5641261fa5211a30e92bf954ee2ae634689b7e5fd5c3c9dc1101ae386c627`.
The network-disabled Docker actor completed with exit 0 and no OOM:
ChunkFS 123 top-level PASS (48.772 s), GC172 1 PASS (13.869 s),
purge172 1 PASS (105.026 s), interrupted review 15 PASS (11.732 s);
no gated skips or failures in these selected suites. Race Detector
and both vet checks passed. Full Python discovery: 169/169 PASS.
Logs: `dist/98aa42a-focused-regression/`. The first launch failed
before testing due to PowerShell/shell quoting; the corrected
launch used separate selectors on the identical archived source.

## Later read and resume attempts

The first verified-TLS review after the stop proved the protected
final, 100 active source IDs and 72 Trash IDs in 661.52 seconds. It
preserved the stopped evidence and advanced the cumulative ledger to
11978635109 bytes and 5676 operations. The Windows controller reported
a file-descriptor error when flushing the result file. The matching
CLI success marker, result contents and native ledger were verified
separately.

The new `152ee29` release build checks one ordinary final with a
whole-file digest and exact metadata before and after. Its first live
pass stopped before adding an intent. A native ext4 audit confirmed
the same 72 confirmed records and the same receipt SHA-256. The
ledger reached 12448397157 bytes and 6009 operations. The subsequent
GET-only review also stopped with Docker exit 255. The frozen receipt
and empty SDK pending inventory matched the prior checkpoint. Its
ledger reached 12658112357 bytes and 6037 operations. No new soft
deletion, final-only verification, purge or quota release is evidenced.

The all-source 1 GiB read also stopped with exit 255 after its last
retained checkpoint at 128 pieces. The native scope retained its
original unresolved upload marker. Its ledger reached 12536774619
bytes and 2888 operations. The complete 1 GiB result remains open.

The 512 MiB terminal purge auditor accepts later daemon stops through
repeatable `--daemon-stop STOPPED_ACTOR GET_REVIEW` pairs in execution
order. Each pair carries the stopped action, exit-255 evidence, exact
paused snapshot and the succeeding independent GET-only proof.
Unchanged checkpoints still preserve the new read reservations. A
pending SDK marker, a different receipt or a skipped review blocks
the audit.

## Exact signed ranges after the latest stop

A nil-writer probe on a fresh ext4 copy independently checked three
8 MiB ranges of the protected 512 MiB final at offsets 192, 200 and
208 MiB. The exact provider ID and size matched before and after the
reads. Each signed range matched the original deterministic seed
byte for byte. Three reads shared the four-permit network gate, with
a measured peak of three permits. The run passed in 43.52 seconds
with zero mutation requests. Non-budget evidence was byte-identical,
the container exited without OOM and the temporary credential was
discarded. The carried ledger is 12683278181 of 24000000000 bytes
over 6042 operations. These checks cover the selected window and do
not replace the full protected-final, active-source and Trash proof.

When interrupted or partial reads occur between a stopped writer and
the next successful review, the audit reads them from the review
directory's numbered `prior-reads/001`, `prior-reads/002` folders.
Each folder carries its action, local outcome, cumulative ledger,
unchanged paused receipt and fence, and empty SDK pending inventory.
The same rules verified the two actual intervening reads from native
volumes. Their combined 234881024 reserved bytes and 33 operations
are carried into the next full review. The interrupted read remains
an incomplete provider observation.

## Durable 1 GiB source window

On a new native ext4 copy, the nil-writer probe verified original
blocks 0–15, the first 256 torrent pieces and all 67108864 logical
bytes against the same stock seed. It saved one exact provider
ID, size and SHA-256 proof per block to ext4. Each receipt was
flushed before proceeding. The 16 data GETs completed in 267.64
seconds with zero mutation requests. The original pending multipart
marker and all 603 non-budget files under state, queue, journal
and stock matched the donors. The exact final path remained absent
in both metadata checks. The ledger is 12603883483 bytes and 2938
operations. The test exited without OOM and discarded its temporary
credential. This accepts the first source window and leaves the
remaining windows and uninterrupted real publication open.

## Successful independent 512 MiB review and next pass

The next full verified-TLS review on ext4 passed in 597.08 seconds.
It independently proved the protected final, 100 active sources
and 72 exact Trash IDs. It sent zero cloud mutations, retained the
non-budget evidence and the donor ledger, and advanced the copied
ledger by 746586075 bytes to 13429864256 bytes and 6412 operations.
The CLI log survives on the native test volume. All helpers stopped
and the temporary credential was discarded.

The local historical audit independently matches both prior
interruptions and both intervening reads to the new bounded actor.
The first daemon review's JSON result was recovered byte-for-byte
against its previously pinned SHA-256. Its original host log is
empty after the filesystem interruption. The historical copy
identifies its success line as a transcript of the earlier direct
tool observation. The successful latest review has its native log.

The new `152ee29` actor began pass four after this proof on a
separate ext4 copy. Its exact plan permits only the 100 untouched
soft deletions in passes of 24, 24, 24, 24 and 4. The run carries all
prior spending, and the first 72 confirmed receipts remain guarded.
Full completion and the subsequent permanent purge with quota
verification remain open.

Pass four completed on the optimized native build. The independent
receipt audit matched the 24 new targets, the unchanged first 72
confirmations, the queue seal and the original plan. The receipt is
`24320848453bdef1ed69c2d70ac6cdba3f7593f9a07fd8937dc6b80e215a2743`.
It accounts for 96 of 172 soft deletions with 76 remaining. The pass
reserved exactly 746586075 bytes, one full final and all 100
untouched sources at entry. Its local ledger reached 14176450331
bytes and 6828 operations.

Pass five also completed on ext4. The local audit matched all 120
confirmed queue entries to their exact native SDK Trash receipts and
verified the unchanged first 96 entries, original plan, queue seal
and CLI exit zero. The pass-five receipt is
`85986d87d04c54c4fd06ebd30ef408837a60fa431ccdd7652bbad884c1494c79`.
The fifth pass reserved 696254427 bytes, the full final plus all 76
untouched sources at entry. The rolling ledger read at the checkpoint
recorded 14872704758 bytes and 7172 operations. There are 52 sources
left for soft deletion. Pass six is in progress.

The independent 1 GiB source continuation copied the exact 16 block
receipts from the verified ext4 window and started at block 16.
It checks missing blocks against both the deterministic seed and
original torrent, persists each receipt atomically and retains the
unresolved multipart marker. Its scope is the remaining 240 blocks
with at most 480 data GETs. At the first observed checkpoint it had
24 native receipts in total. Full reconstruction and fresh live
publication remain separate open checks.

An independent local audit of the running continuation matched 72
native receipts to the original manifest, immutable object IDs and
SDK upload receipts. They cover 1152 torrent pieces and 301989888
logical bytes. It also matched the first 16 receipt bytes and the
original pending multipart marker to their pinned digests. The
receipt inventory SHA-256 is
`13d978c62edea4cd531e9fb333886bc480a8e89e236dd03db7fba2706e3dfa25`.
The concurrent ledger snapshot recorded 12847153115 reserved bytes
and 3113 operations. The local audit made zero provider calls. The
remaining source checks are in progress.

The reusable local auditor `scripts/audit_retained_1gib_sources.py`
compares exported native checkpoints against the original read-only
snapshot and the carried receipt digests. Its first ext4 run matched
168 native source receipts, 2688 pieces and 704643072 logical bytes.
All non-budget files matched the original donor byte-for-byte. It
matched every proof to its original SDK upload receipt, including
the retained final owner's pending intent. The receipt inventory
SHA-256 is `efa61705aeda3dab8f25d7f362452d7f7d6c90d20f7c4b449b12e5f1081c257f`.
The cumulative snapshot was 13249806299 reserved bytes and 3399
operations. The audit made no provider calls. All 178 offline
Python tests passed, including five focused proof and accounting cases.
The command-line audit of a later exported native snapshot passed
with 179 receipts, 2864 pieces and 750780416 logical bytes.

## Full Linux regression on native ext4

The sealed `83cb400` source completed in 1207.006 seconds on native
ext4 with kernel FUSE, 2 vCPU, 2 GiB and Docker networking disabled.
ChunkFUSE passed `go test -race` in 1109.117 seconds. Its log contains
461 passing tests and subtests, with 85 opt-in skips and zero failures.
The rclone module and root SDK also passed `go test -race`. All three
modules passed `go vet`, and both the CLI and test helper built.
The final marker was `SEALED_FULL_RACE_VET_BUILD_PASS`. The native
exit file and Docker both recorded exit 0. Peak cgroup memory was
1629032448 bytes, with zero `max`, OOM and OOM-kill events.

The source archive SHA-256 is
`5c90f8d5374095984d33e6553bcfdc15a8af4e8e34d55fd93115129b0b00abc8`.
The CLI and helper SHA-256 values are respectively
`e15129126fd40dd034e0ae1ff0a1fe76de947b9cf13f71fbceeb2462ad0ee49c`
and `d62893d9ba93b81ca5d20a0810e9c11a2b834fddf86c6a2d00b3db9948b2bd78`.
The terminal log is retained on ext4 and in an exact local export
with SHA-256 `f8f8a56c176a0f7f4eb7e45edf8075dfeb0863b1d53a3c3731755a051776a291`.
Provider lifecycle gates are still tracked separately.

The fresh 1 GiB stock profile now pins that exact archive, CLI,
test helper and terminal regression log. The controller mounts the
native build volume read-only, checks both executables before using
the credential and saves the actual stock log and exit code on the
working ext4 volume. The acceptance monitor requires the matching
terminal evidence and existing independent final proof. Local
preflight passed without provider access. The fresh stock write is
queued behind the quota-sensitive 512 MiB cleanup run.

## Completed 512 MiB soft deletion and permanent purge start

Passes six, seven and eight confirmed 144, 168 and 172 cumulative
targets. An offline read of the stopped ext4 volume matched each
pass receipt and the original prefix to exact SDK Trash IDs. The
terminal receipt SHA-256 is
`104cb60a9691106bd56d42c89e186a07ce55a394b6e91299cc2a4a9f1d859b55`.
The provider plan independently verified the complete 536870875-byte
final, zero remaining source references and all 172 Trash targets
totalling 360710144 bytes. The continuation passed in 3843.69 seconds.
Original ownership records and donor state were retained. The ledger
ended at 17198558833 reserved bytes and 7805 operations. The runtime
stopped without OOM and discarded the temporary credential.

The new permanent-purge actor started from the exact verified plan
`7ef10a8d3b1f91453a1c13c26ff32f85e8994b6b0cb78a6cd5c074ed8a387e36`
with the carried ledger. It permits 172 exact IDs in eight passes,
up to 24 per pass, and verifies the full final before proceeding.
The quota comparison and independent cold FUSE proof remain open.

Permanent purge pass one completed with 24 exact confirmations.
The independent local audit matched all 48 SDK attempt and absence
records on ext4 to the original IDs and sizes. It also matched the
CLI exit zero and paused receipt SHA-256
`c7b4a6167199870f3becbc31804d96bbce67a12ab0ebf45768ded8abd878b0b4`.
The rolling ledger recorded 17735429708 bytes and 7928 operations.
The second pass completed with 48 cumulative confirmations and 96
matching SDK attempt and absence records. Its paused receipt SHA-256
is `ff54ef9967f593515f06bb0384524ae42267f37d5f1b0447b6f0cd51243a0b14`.
The first 24 confirmations and original quota baseline are unchanged.
The rolling ledger recorded 18280689191 bytes and 8055 operations.
The third pass completed with 72 cumulative confirmations. The
independent audit matched 144 native SDK attempt and absence records,
both previous receipts and the unchanged quota baseline. The receipt
SHA-256 is `bcdde76399531ca314e56cf4990fd89a47a6f470004e3e3f6e2c21cd6ae477db`.
The rolling ledger recorded 18825948674 bytes and 8177 operations.
The fourth pass completed with 96 cumulative confirmations. The
independent audit matched 192 native SDK records, the unchanged first
72 confirmations and the original quota baseline. The receipt SHA-256
is `096471a2cb3d94b57f399915130c6c50fbefc8642c8eabefb2a7af442fb739b4`.
The rolling ledger recorded 19354430941 bytes and 8297 operations.
The fifth pass completed with 120 cumulative confirmations. The
independent audit matched 240 native SDK records and the unchanged
first 96 confirmations and quota baseline. The paused receipt
SHA-256 is `932a906da94cfb25fad4d74cd9fce0e69055e7a89b111715bd552416835ed96f`.
The rolling ledger recorded 19891301816 bytes and 8417 operations.
The sixth pass completed with 144 cumulative confirmations. The
independent audit matched 288 SDK attempt and absence records and the
unchanged first 120 confirmations and quota baseline. The paused
receipt SHA-256 is
`3f1443ac2abfa13032414fc1bb62fa800abc39ccfbc6d39da4fbff15bf73a124`.
The rolling ledger recorded 20428172691 bytes and 8532 operations.
The seventh pass completed with 168 cumulative confirmations. The
independent audit matched 336 SDK attempt and absence records and the
unchanged first 144 confirmations and quota baseline. The paused
receipt SHA-256 is
`0efe07e56b22914c40d70c405bf00abdecd5f920fbcb4cefe811e7a0edf87555`.
The rolling ledger recorded 21015375214 bytes and 8665 operations.
The eighth pass is running with four targets left overall.

The reusable receipt-chain auditor now requires the complete native
SDK journal for terminal 512 MiB purge acceptance. It derives each
attempt and absence record from the original scope, path, provider ID
and size. It refuses missing, extra or mismatched records and any
pending marker. The shared record derivation matched the 48 actual
ext4 records from pass one. Terminal verification requires all 344
records in addition to the existing quota and cold FUSE checks.

The 1 GiB GET-only continuation stopped in 2051.55 seconds after a
payload interruption at block 233. It preserved blocks 0 through 232,
3728 torrent pieces and 977272832 logical bytes. The subsequent native
local audit matched all 233 receipts and the unchanged donor state.
Their inventory SHA-256 is
`fa4d37300f0dd771d150e6a3acf885d491603d546107b88b156dcb8817abe9c3`.
The ledger ended at 13530824667 bytes and 3598 operations. The stopped
actor retained the unverified upload marker and recorded zero mutations.
A separate ext4 actor started GET-only verification for the 23 missing
blocks. It carries all 233 proof bytes and the ledger with a cap of 46
data GETs. The interrupted read and original failed upload are retained.

## Completed 1 GiB source reconstruction on real SberDisk

The last 23 current source blocks passed their original ID, size,
block SHA-256 and torrent piece checks with exactly 23 data GETs. The
two-worker nil-writer run took 279.56 seconds and sent zero mutations.
The exact final path was absent at both metadata boundaries. The
whole deterministic seed SHA-256 matched the original completion
seal, and the original unverified final intent, SDK pending marker
and upload receipts remained byte-identical.

The independent audit of the stopped ext4 snapshot matched 256 block
receipts and all 4096 torrent pieces covering 1073741787 bytes. Its
receipt inventory SHA-256 is
`f3421ec906a85566c56623ef43687d819e96b1b76f9bbc0bd6cff0097be4e085`.
The ledger advanced by 96468992 reserved bytes and 71 operations to
13627293659 of 24000000000 bytes and 3669 operations. The native command
and controller passed with exit 0. The runtime then stopped without OOM
and discarded its temporary credential. This completes the source
reconstruction gate. Fresh uninterrupted publication of a 1 GiB final
remains open.

## Quota response validation

An incomplete `/quote` response with missing `used.bytes` previously
looked like a fully empty account. Two regressions reproduced that
condition in the adapter and after five confirmed fixture purges. The
adapter now requires an explicit integer, including when it is zero.
Missing and null usage values fail validation. The purge regression
retains the five successful POST confirmations and records no quota
observation when the read is incomplete. The SDK's existing bounded
GET retry policy handles transient HTTP failures.

On native ext4 the revised code passed ChunkFS race in 48.658 seconds,
SDK race in 31.987 seconds and the focused FUSE purge/owner race in
283.455 seconds, with vet and CLI build. A separate nil-writer CLI
run against real SberDisk passed the full quota arithmetic check in
23.38 seconds using verified TLS. It fetched zero file payload,
sent no mutations, left the temporary local state empty and stopped
without OOM. The temporary credential was discarded. This validates
the response schema against the live API. The running 512 MiB purge
uses its original pinned build and has a separate quota comparison.

## Kernel read-only probe through a mountpoint alias

The sealed `382ee8c` full Linux run recorded 461 passing tests and
subtests, 85 skips and one failure in 1094.582 seconds of ChunkFUSE.
The temporary directory was reached through a symlink. The stock cold
mount probe compared that path to the kernel's resolved mountinfo path
and reported a false failure. The run stopped before rclone and root
suite execution. Its native log and exit 1 are retained.

With the exact original binaries, the isolated test reproduced the
same failure through a symlink and passed in 12.80 seconds through the
canonical ext4 path. The revised probe checks the filesystem magic and
kernel read-only flag with `statfs`. It still reads every original file
and checks `EROFS` on write-open. The revised race-enabled test passed
in 12.95 and 13.13 seconds through the symlink and canonical path,
respectively. These targeted runs used no external network or credentials.

## SDK metadata GET framing

The earlier decoder accepted a complete first JSON value before it knew
whether the HTTP body ended cleanly. Regressions reproduced acceptance of
an oversized body, a second JSON value, invalid trailing data, a truncated
HTTP response and non-object JSON. The reader now enforces one complete
object and a total body limit of 8 MiB, including whitespace. A response
exactly at the limit passes with an intact object and clean EOF.

The first revision lost the decoder's `io.ErrUnexpectedEOF` classification
for interrupted metadata JSON. The final implementation keeps the streaming
decoder and the existing bounded source-read retry. On ext4, ChunkFS and SDK
race passed in 59.484 and 39.438 seconds. Five focused integration tests,
including the 172-source purge/recovery and ordinary stock kernel lifecycle,
passed under race in 131.010 seconds. Vet and the CLI build passed.

The new CLI then accepted live `/files` and `/quote` on verified TLS in
24.36 seconds. Quota arithmetic matched, local ext4 state remained empty,
and the process used no mutation or file payload calls. The test runtime
exited without OOM and discarded its temporary credential.

## Completed 512 MiB permanent purge before Docker interruption

The eighth native CLI pass completed with exit 0, confirming all 172
permanent removals and recovering 360710144 available bytes. Docker
later recorded exit 255 and `OOMKilled=false` without a host controller
result. The independent read-only ext4 export matched the full chain,
all 344 SDK attempt/absence records and the original plan and quota
baseline. The exact terminal receipt SHA-256 is
`364c85faa04260c9033df58979665d1223268421edf603493192855c949e1627`.
The purge fence and SDK pending markers were absent. The stopped ledger
is 22042731291 of 24000000000 bytes over 8804 operations. The original
controller remains interrupted. A separate nil-writer native actor
started the completed-transaction GET and cold FUSE acceptance, carrying
the same receipt and ledger from the stopped volume.

The separate nil-writer ext4 run passed in 370.56 seconds. It verified
the complete final contents and all 172 original ID absences, then
mounted the final-only namespace read-only. Three exact 32 KiB ranges
matched the original seed, writes returned `EROFS`, and the FUSE owner
unmounted and exited. The original receipt and all non-budget files
were byte-identical. The clone reserved 536969179 additional bytes over
74 operations, reaching 22579700470 of 24000000000 bytes and 8878
operations. It made no provider mutations, had no OOM and discarded the
temporary credential. The original controller's interruption remains.

The independent split-run auditor matched all eight confirmations,
the exact quota return, all 344 native SDK records and both snapshots.
It accepted the combined 512 MiB purge/quota/cold-read result. Its
regression refuses mismatched stop status, reset counters or changed
non-budget evidence. All 180 Python tests passed.

## Sealed Linux regression after the mountpoint fix

The native ext4 volume retained the terminal exit-0 marker for `6f55d4b`
with all three Go modules passing race and vet and both binaries built.
ChunkFUSE took 1138.294 seconds, with 462 passing tests and subtests,
85 gated skips and zero failures. Peak cgroup memory was 1338507264
bytes with no memory-limit or OOM events. Its archive SHA-256 was
`4356b63dd12c40080a5abef53c32e21183730564c61bc47cb5de9a5fe5a72d6f`.
The native log SHA-256 is
`9bb4b60381386101217676a1378f46c18c6659a6c6d615683904da0bed8f0d43`.
Docker later exited 255 at the same timestamp as the two independent
actors. The terminal test marker and the runtime exit are retained
separately.

After the 512 MiB quota and cold-read checks completed, the next real
1 GiB stock test started on the sealed `6f55d4b` suite artifacts in a
new ext4 scope. The preflight independently matched the native exit
marker, archived Go source and the exact CLI and helper hashes. The
one-use run has 4 MiB blocks, 192 MiB per-file staging, a 24 GB
cumulative ledger, 2 vCPU and 2 GiB of RAM. It passed real API setup,
mounted FUSE and reached 11.6 percent in stock Transmission with zero
pending SDK intents. The runner retains the stock log and terminal exit
on ext4. Uninterrupted publication and cold readback on this run remain
open.
