# Stock progress during admitted scoped purge — 2026-11-18

Latest separate healthy real run PASS155.08s, including both automatic
lifecycles/cold11 and independent preservation audit. The historical failed
actor below remains FAIL; see the [new exact scope and limits](TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md).

A new acceptance scenario starts two ordinary stock Transmission clients on
one mounted namespace. Torrent A reaches automatic final/source GC and durable
scoped permanent-purge admission. A test-only scheduling barrier then pauses
its independent final proof after namespace admission is released, before any
permanent intent or SDK request. Torrent B must register, download, fsync,
enqueue its callback and independently prove its complete cloud source while
that same A transaction remains prepared with zero attempts.

The barrier wraps only `ObjectInspector.InspectObject`. It observes the exact
persisted prepared scoped tx/policy, does not alter HTTP routing/TLS, and never
holds or changes a provider response. Selected A remains sealed/EROFS. B's
callback must remain pending because the serial completion loop is paused in
A's purge; its source must nevertheless be clean/durable with provider ID,
whole-block SHA and immutable UploadOwned origin proved before release.
The queue and SDK both must show zero purge attempts and exact owned A Trash.

After release, both automatic ordinary finals, GC and owned permanent purges
must complete. Original cumulative admission prefixes and sealed policy history
survive; each new job reserves exactly one source. Fresh nil-writer final ID/
SHA/permanent-absence proof, protected old final IDs/bytes/source refs/owned
Trash, completed consumer idempotence and kernel cold RO/EROFS follow.

Quota is checked with the concurrent upload accounted for. A's pre-admission
quota precedes B's one-block upload; while A is paused, available quota must
fall by exactly that block. When A then purges an equal-size source, its
recorded net delta is zero. B's later purge observes one-block reclamation.
The final independent whole-cycle delta is only the two4-KiB ordinary finals
added. A zero A delta here does not imply purge failed, nor authorize a retry.

Offline verified-loopback SDK/kernel/stock validation passed **17.79s**;
the focused race package including the two existing stock lifecycle regressions
passed **39.938s**. Vet and immutable test helper build pass; the real entry
point is gated/skipped offline. No production code changed. The existing
full production baseline is root581 named passes and chunkfuse321 passes plus
race/vet/build; this focused run is additional test coverage, not a new full
baseline or a production acceptance claim.

The initial test fixture omitted its mountpoint directory and failed before
starting the clients. It now creates the directory just as the production
mount entry point does; the untouched failed log is retained in ignored
`dist/owner-purge-progress-initial-mount-fixture-failure.txt`.

Real preparation is local only so far: the actual CLI planned an explicit
second rotation from6M to10M, preserving5,829,555 reserved bytes/334 attempts,
both earlier GC/purge admissions and original records. Next policy ceilings
are four lifetime jobs/four sources/262,144 bytes, including two consumed jobs.
The next test permits only two new4-KiB torrents, at most two new64-KiB sources,
two soft-delete and two permanent POSTs, while preserving six old finals, two
active source references and four old owned Trash objects. The user's payload
grant persists; no repeated resource consent is needed. A bounded exact plan
and private binary/policy/preservation hashes remain mandatory for each run.
The original volume's files were byte-identical after network-free planning;
the planning runtime exited/OOM=false without credentials.

Private exact reviews/plans/helpers remain under ignored
`dist/owner-purge-progress-*`. Apply that exact local plan, then run its new
one-use live actor; do not repurpose the earlier consumed lifecycle actors.
## Retained real failure and separate GET recovery

The exact local6M→10M rotation was applied without resetting5,829,555 bytes/
334 attempts. The original two admissions and histories survived; only the
source/purge ledgers and payload ceiling changed, plus the new plan/tx receipts.
The binding already supported format2 and remained unchanged. No network or
credentials were used for this local operation.

The real normal-TLS owner/SDK/FUSE test **FAILED133.73s** after proving the
intended B progress at the A barrier. B registered/downloaded/fsynced, confirmed
its cloud whole-block SHA/origin and callback while A had zero queue/SDK purge
attempts. Both new source-GC POSTs and both permanent purge POSTs
were confirmed. A finished; B stopped after its confirmed purge but before its
terminal final/quota proof, leaving a blocked tx. There were no pending SDK
operations. The original loop omitted non-provider error classification, so
the original stop cause remains **unknown**. Do not label it a proved network
EOF, a crash, or healthy full-run acceptance.

The failed actor is consumed and was not replayed. Same helper/stock clients
were terminal, mount absent, exact runtime stopped/OOM=false; measured cgroup
peak42,950,656 bytes and tmpfs JWT discarded. Ledger was6,493,107/10,000,000,
423 attempts at that stop. All raw evidence stays in ignored
`dist/owner-purge-progress-live-*`.

Separate exact-plan **GET-only actual CLI recovery PASS37.09s**, without an
SDK writer or mutation approvals, completed B using its already confirmed
attempt. All SDK bytes were identical. Only that purge tx and its active fence
changed; no permanent request was repeated. The runtime exited/OOM=false and
discarded its JWT. Ledger then6,501,299/10,000,000,431 attempts, without reset.
Host audit independently verified **31 original queue records,13 original SDK
records and16 original state files byte-identical**, plus both original
admission prefixes/policy history. The two old/new confirmed effects remain
distinguishable in their retained records.

A new diagnostic regression injects an offline final metadata EOF only after
successful purge confirmation. The real owner loop now logs the existing safe
cleanup classification; final verification failures retain `stage=result` and
their original error chain. It proves `cause=unexpected_eof object=final
step=metadata_before`, private error text absent, all confirmed attempts
preserved, fresh owner refusal and separate nil-writer recovery with no new
POST. Focused race tests PASS14.939s. This closes the diagnostic gap; it does
not establish the lost original cause or change mutation/recovery policy.
Full chunkfuse race **PASS610.175s / host618.95s**, **324 named passes /
43 gated skips**, vet and immutable CLI/helper build PASS. Root SDK code is
unchanged from the previous581-test race/vet baseline. The synthetic EOF
regression proves classification/privacy/error-chain and no-replay recovery;
the two real operator steps above remain distinguished from a healthy run.

An independent fresh real SDK/FUSE process then performed a **nil-writer cold
audit PASS56.56s / host63.59s**, with no mutation approvals. Both new ordinary
finals matched the original torrent bytes and IDs; both exact source IDs were
permanently absent with original provenance/confirmed receipts. Six old final
IDs/bytes, both old live source refs/whole SHA, all four old owned Trash, seven
original manifests and cold9/kernel EROFS passed. Completed GC/purge consumers
repeated without changing evidence. All original state/queue/SDK bytes except
the transfer ledger were identical before/after this audit.

The independent quota observation was**-8192 bytes** relative to the retained
last complete pre-run purge snapshot, matching only the two new finals.
The original failed actor's in-memory initial quota was not exported; the cold
report names this retained measured baseline explicitly. A's own purge receipt
delta0 includes B's simultaneous64-KiB upload; B's recovered delta+65536 is
recorded separately. These observations never authorize a repeated POST.

Latest original ledger is **6,996,616/10,000,000,483 attempts**, with3,003,384
bytes remaining, no reset. There are eight ordinary finals, two protected live
source references and four old owned Trash objects; the four-job policies are
spent and all four dynamically admitted sources have completed purge proof.
The cold runtime was terminal, mount absent, exited/OOM=false, measured peak
24,084,480 bytes under1GiB, tmpfs JWT discarded. Private complete evidence is
`dist/owner-purge-progress-{recovered-host-proof,cold-*,blocked-recovery-*}`;
failed logs and pre-recovery txs remain retained. No consumed actor was replayed.

The real disjoint-progress property and separate safe recovery/cold state are
accepted within this bounded scope. The original concurrent run remains FAIL
with unknown cause. A fresh healthy concurrent run using the new diagnostics,
broader fairness/endurance/fault and production acceptance remain open.

This scheduling barrier is before SDK activity. No general starvation-freedom,
endurance, large-workload or full v1 acceptance is claimed.

## Fresh scope after recovery

The next actor uses new `purge-progress-fresh-{a,b}.bin` names and a separate
work directory. The original actor/gate, failed logs, recovered tx and eight
earlier ordinary finals remain intact. The shared test helper now accepts two
explicit disposable route names and verifies both are absent before client
startup. Offline original-name and fresh-name variants passed18.31s/17.99s;
the focused race package including diagnostic no-replay and existing lifecycle
regressions passed55.816s, vet/helper build PASS. Production code is unchanged
from the full610.175s/324-test diagnostic baseline.

Actual CLI network-free planning against the retained volume passed with all
original bytes unchanged. It keeps the10M payload ceiling and current6,996,616
reserved bytes/483 attempts, raises cumulative policies from four to six jobs/
sources and393,216 source bytes, and closes the old four-admission prefix in
history. Only two new4-KiB jobs/two64-KiB sources are allowed. Eight old finals,
four old Trash and two active source refs are reviewed for preservation.
The exact private plan and binary/policy hashes are ignored under
`dist/purge-progress-fresh-*`. That plan was applied; its actor failed before
mutation on metadata EOF, consuming11 metadata operations but no payload.
The [SDK fix](SDK_GET_EOF_RETRY.md) and subsequent separate
[healthy actor](TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md) preserve these
failures without reusing or reclassifying their actors.
