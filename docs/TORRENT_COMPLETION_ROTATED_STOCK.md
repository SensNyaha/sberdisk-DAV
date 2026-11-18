# Stock lifecycle after cumulative policy rotation — 2026-11-18

A shared acceptance scenario now follows the next future torrent after an
explicit cumulative policy rotation. It downloads through stock Transmission
on a single production mount, waits for automatic ordinary final publication,
source GC and permanent owned purge, then verifies the result through a new
writer-free namespace and cold kernel RO mount. The original records and
earlier test objects remain protected throughout.

The offline launcher uses `runMultiMountWithLifecycle` with the real SDK and
verified loopback TLS. The separate live launcher starts the immutable actual
production CLI with both reviewed policies and all required mutation roles.
It has no test DNS/endpoint override or TLS bypass. Both use the same stock,
completion/GC/purge, preservation, quota, terminal and cold-read assertions.
Actual CLI parsing/live backend startup remain part of the live acceptance,
not a claim supported by the in-process offline launcher.

The new torrent is 4 KiB. Exactly one immutable source is admitted to GC and
permanent purge. Assertions bind its GC/purge receipts, original policy SHA,
source identity/whole SHA, confirmed attempt counts and ordinary final. Both
cumulative admission lists must grow by exactly one; their original entries,
policy hashes and sealed histories must remain unchanged. Original queue/SDK
records and manifests retain their byte hashes. A completed `.job` may move
from the active queue to `history` only with the exact same bytes.

An existing final descriptor remains readable across the new cycle. Earlier
ordinary final IDs, live source references/IDs/whole SHA and exact owned old
Trash are independently checked. Completed files reject writes with EROFS.
The permanent purge receipt must observe available quota increasing by the
source block size; an independent whole-cycle quota observation must show
only the 4-KiB ordinary final added. A quota-observation failure never causes
a repeated POST. A fresh SDK adapter without a writer verifies final ID/whole
SHA and exact permanent absence, then both completed consumers run again
without changing durable evidence. Cold kernel reads cover every preserved
final, the new final and the unrelated source-backed file, with kernel EROFS.

Offline validation: **PASS 13.67 s / race package 14.703 s**, vet and immutable
helper build PASS. The new future source is 4 KiB in this mock fixture; two
earlier finals, one active source and foreign Trash survive. Total mock delete/
purge counts increase by exactly one, including after the completed repeat.
No production code changed in this block. The previous full production
baseline remains root581 named passes/6 skips and chunkfuse321 passes/40 skips,
race572.889s plus vet/build. The new live entry point is gated/skipped in the
offline run; it has not established real-provider completion by compilation.

The initial strengthened metadata assertion failed because a fixture's old
completed job was legitimately archived at worker startup. The exact original
bytes survived. The assertion now permits only that precise path transition;
the production archive mechanism was unchanged. The failed log is retained
privately as `dist/rotated-stock-initial-archive-path-assertion-failure.txt`.

Real GET-only preparation: actual immutable CLI `preflight` with normal
verified TLS confirmed current auth, exact retained root and quota in 23.84 s.
The Docker volume was readonly; no SDK writer or file-payload operation was
constructed. Before/after SHA lists of all original state/queue/SDK files were
identical, including the original 4,911,612/5,000,000 ledger and 239 attempts.
The same CLI was terminal, exact runtime exited/OOM=false, tmpfs JWT discarded.
Private evidence is `dist/rotated-stock-auth-preflight-*`.

The user then authorized payload as large as needed; future increases no
longer need repeated resource-consent questions. Each actual run still uses
an explicit bounded plan and preserves cumulative spend/attempts. The current
reviewed plan raises 5M to 6M and source-GC/purge caps to two lifetime jobs/two
sources/131,072 bytes, including one consumed old job. The prepared next real
cycle admits at most one new 64-KiB source and preserves five old ordinary
finals, two active source references and four old owned Trash objects.
Private exact reviews/runners remain under ignored `dist/rotated-stock-*`
and `dist/lifecycle-rotation-*`. Do not replay consumed actors.

## Real application and uninterrupted lifecycle

The exact reviewed local 6M rotation was applied with network disabled and no
credentials. Only the four planned binding/GC/purge/budget targets changed;
the immutable approved plan and completed tx were added. Reserved payload
remained 4,911,612 and attempts 239 exactly. Original GC/purge reservations and
SDK/job evidence survived. The exact local runtime exited/OOM=false.

Actual immutable production CLI uninterrupted stock lifecycle **PASS 140.29 s /
host 140.59 s** on normal verified-TLS SberDisk. One new 4-KiB private torrent
downloaded, completed and published its ordinary final; automatic GC then
permanently purged exactly its one 64-KiB source. The purge's available quota
delta was **+65,536 bytes**; independent whole-cycle available delta **-4,096**
matches only the added ordinary final. No soft-delete-only quota claim.

The existing descriptor/seal, fresh nil-writer final ID/whole SHA/permanent
absence, old 5 final IDs/bytes, both unrelated live source refs/IDs/whole SHA,
all 4 old owned Trash and cold 7 whole-file/EROFS checks passed. Both completed
consumers repeated without changing durable evidence. Independent host audit
found **23 original queue records and 9 original SDK records byte-identical**;
the original admission prefixes, policies and history were preserved. Exactly
one confirmed new soft-delete and one confirmed permanent intent exist;
pending SDK operations 0. The original one-job authority was not reassigned.

Live completion ledger was 5,821,363/6,000,000 with 327 attempts. The same helper,
stock client and actual CLI were terminal and the kernel mount absent before
the exact idle runtime was stopped. OOM=false; cgroup memory peak 45,916,160
bytes under a 2-GiB container limit; tmpfs JWT discarded. This small workload's
observed peak is not a large-workload/VPS RAM acceptance claim.

Fresh independent actual CLI processes then ran only the exact completed
`recover-completion-gc` and `recover-completion-purge` plans with **no SDK
writer or mutation approvals: PASS 57.09 s**, both exit 0. All original state,
queue and SDK file bytes except the transfer ledger were identical. Only
8,192 read bytes and 7 attempts were added. Latest original ledger is
**5,829,555/6,000,000,334 attempts**, with 170,445 bytes remaining; no reset.
That runtime was also terminal/exited/OOM=false and its tmpfs JWT discarded.

Private complete evidence includes `dist/lifecycle-rotation-applied-*`,
`dist/rotated-stock-live-{action,observation,host-proof,stop,...}` and
`dist/rotated-stock-completed-*`; exact IDs/paths/SHA, policies and binaries
remain ignored. The two-job GC/purge policies are now SPENT. Do not replay
these actors or POSTs. A future rotation preserves both old reservations.
The user's payload grant persists; future reviewed increases need no repeated
consent. Broader admitted-purge/client progress, real-provider faults,
fairness/endurance, large workloads and full production acceptance remain open.
