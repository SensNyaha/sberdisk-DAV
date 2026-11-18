# Stock progress during admitted scoped purge — 2026-11-18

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
The real admitted-purge/client-progress result is not yet established.
This is a scheduling barrier before SDK activity, not HTTP uncertainty, crash,
general starvation-freedom, endurance, large workload or full v1 acceptance.
