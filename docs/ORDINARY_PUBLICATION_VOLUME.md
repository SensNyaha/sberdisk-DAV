# Immutable Volume publication routes — 2026-11-18

The Volume/SDK foundation for the
[ordinary publication contract](ORDINARY_PUBLICATION_PLAN.md) now works on
the real provider. It is deliberately not yet selected by namespace,
completion or producer CLI code. Full P0-01 still requires namespace layout
and producer fences, sealed original torrent routes, whole-list collision
preflight, GC integration and fresh stock/FUSE/normal-reader acceptance.
The main consumed torrent scope is unchanged and must not be migrated.

## Durable route and ownership contract

`Volume.BindPublication` binds one clean Volume to a canonical `files/...`
key before its first final intent. The transition persists manifest2 with an
immutable `PublicationKey`; identical binding is a local no-op, different
binding and migration of an existing legacy final are refused. Unsupported
backend capability/path checks run before persisting the binding. The old
`final/<VolumeID>/...` rule remains authoritative for manifest1; its optional
new field is omitted, preserving legacy metadata/hash encoding. Mixed
versions, missing/invalid routes and unknown formats fail closed. Reference
reviews include the immutable route for the later all-manifest GC proof.

`Publication` binds VolumeID, key, independently trusted size and SHA. Its
stable SHA-256 context uses a fixed domain separator and fixed-struct JSON
encoding. `PublicationStore` separates ordinary publication from legacy
`FinalStore`: put, full read and range read require the exact owner evidence.
Finalization, GET-only final recovery and source pruning use that interface
for manifest2. After pruning, Volume reads also require it; matching bytes
alone cannot adopt another Volume's ordinary path.

`NewSberDiskPublicationAdapter` explicitly takes the private SDK journal,
checks a supplied writer's exact root/journal binding before network IO, and
supports a nil writer for cold GET-only access. Final uploads use the
[pending3/receipt2 SDK protocol](SDK_UPLOAD_OWNER_CONTEXT.md). Full/range
reads require the original receipt with exact provider ID/size/source SHA and
caller context. Closing the reader freshly checks identity/receipt and
available revision metadata; callers must check the close error. The Volume
verifier and range implementation do so; the SDK adapter's repeated close
retains that result. Lost receipt/foreign caller/changed ID cannot be adopted.
Ordinary observation keys are only enabled by this explicit constructor.
Legacy upload/read and source deletion/purge prefix gates remain unchanged.

TransferBudget, NetworkStore and ReadCache forward the ownership contract
without caching final provenance. Whole reads reserve the trusted full size
before dispatch, failed proofs retain reservations, stream permits remain
held through close/identity proof, and range/upload pacing stays shared.
The offline emulator separately retains exclusive local publication receipts
outside `files/`; those are not provider-ID or real crash evidence.

## Tests and actual old-owner fence

Focused core race passed1.592s; SDK binding race1.021s. Coverage includes
binding/reopen before final, exact route immutability, ordinary publish/prune/
cold read, missing/foreign origin, lost response with durable receipt versus
missing receipt, no mutation replay, malformed/mixed manifests, legacy API
refusal, owner-context separation and shared budget/stream lifetime. Initial
pacing assertion failed because admission charges read windows including EOF,
not just returned payload; the corrected assertion preserves that contract.

Verified loopback TLS exercises actual SDK upload/receipt and nil-writer
reads, foreign owner refusal and provider ID change after reading. The
previous production CLI is run against a bound manifest2 **before any final
intent**, with no queue flag: it refuses before publication, leaving all
original state and emulator object hashes unchanged. The new owner can reopen
the same route. Initial evidence-digest setup failure is retained; the final
focused integration race/vet/helper build passed5.546s, followed by stronger
cloud snapshot assertions in the full final run.

Full root race/vet passed619 named tests/10 gated skips; native rclone passed
57/2. Final full chunkfuse race passed620.343s (host627.27s),339 named passes/
51 gated skips; vet and current CLI build passed. This includes the actual
old-CLI/cloud-snapshot fence and all legacy stock/kernel/SIGKILL regressions.
Production code is frozen after the post-read identity
check; subsequent changes only strengthen tests, comments and documentation.

## Independent real Volume fixture

A new disposable scope published two4096-byte Volumes as
`files/torrent/alpha/same.bin` and `files/torrent/beta/same.bin`, with distinct
bytes/SHA/VolumeIDs and two retained4096-byte source objects outside `files/`.
Actual production Volume/SDK calls passed49.78s (host49.95s): both manifest2
routes and owner-bound finals verified, SDK pending0. Default pinned SDK TLS
was observed through TLS verified chains;64 connection acquisitions stayed
within the128 guard. Static code bounds allow at most16 directory/session/
multipart mutations, two source and two final uploads; no deletion/purge
method is invoked. The new cumulative ledger was32768/1000000 bytes,12 ops.

A separate process/SDK without writer passed GET-only review23.45s
(host30.00s). It reopened both manifests, verified original final IDs and
whole SHA, local owner receipts, foreign Volume refusal and206 ranges, plus
original source IDs/bytes/SHA. Normal SDK listing proved exactly the original
two folder paths with identical basenames and no source/service objects in
the output tree. Every original local non-budget file was byte-identical.
The same ledger advanced to57378/1000000 bytes,24 ops, without reset/refund;
26 connection acquisitions stayed below64. All four cloud objects remain.

Both helpers were terminal before exact idle runtime stop; runtimes exited
without OOM and discarded tmpfs JWT. Peaks were19533824 and19329024 bytes.
The original torrent volume, all its evidence and39498671/75M/1479 ledger
remained unchanged. Exact roots/IDs/hashes/runtimes and source data are private,
ignored under `dist/publication-volume-*` and `dist/publication-route-*`.

This is real Volume publication plus separate owner-aware cold SDK reading
and normal SDK listing. It is not stock Transmission/FUSE ordinary completion,
real ordinary-route source GC/purge, automatic migration, whole namespace
collision/fairness or end-to-end normal-rclone read acceptance. Those remain
the next required integration block; production/full-v1 acceptance is open.
