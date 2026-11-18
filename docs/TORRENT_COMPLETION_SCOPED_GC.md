# Opt-in scoped owner GC transactions — 2026-11-17

P0-03 now has a second, explicit owner policy mode. Version 1
`exact-owned-soft-delete` keeps global transaction admission. A **new** private
policy with `Version: 2` and `Mode: "exact-owned-soft-delete-scoped"` selects
scoped admission for new transactions. Its SHA and the existing chunk/live
cleanup approvals are still mandatory. This does not expand an approved
target allowlist, authorize any new real source deletion or enable purge.

The initial review is still a complete, uncached whole-list proof. Admission
persists GC tx **Version 2** with an explicit `Scoped` binding to the completed
job SHA and stable queue owner SHA. Queue identity, state/backend/sandbox/
mountpoint ownership, original exact source/final IDs and hashes, and selected
durable seals remain fixed. GCProtocol upgrades monotonically to **2** before
the first source effect. A tx is valid only with its corresponding version/
Scoped shape. Version 1 transactions are never converted by recovery.

After owner event/policy/plan admission and local dependency validation, the
scoped owner releases `ioMu` before its post-intent independent cloud proofs
and source deletion. The immutable selected VolumeIDs and permanent completion
seals prevent writes/truncate, unlink/rename/replacement, and ancestor moves.
All live and tombstoned volume directories must be tracked; all reference keys
must belong to their own canonical immutable VolumeID namespace, with unique
volume ownership and existing metadata/reference bounds. Selected source
progress, exact final state and per-source intent/confirmation rules are
unchanged. No shared-reference assumption is weakened to a name scan.

Recovery deliberately does **not** require unrelated namespace, manifest or
queue job digests to match their historical whole-list values. It freshly
revalidates current ownership, selected job/seals/route, tracked physical
metadata, canonical source namespaces and every remaining selected source.
Only an exact owned-Trash receipt permits source-ref retirement. Unknown POST
intents still require the separate writer-free GET recovery; only untouched
sources can receive first POSTs on explicit resume. Matching GET-recovered
owner startup still needs the same original policy/admission and explicit
startup flag before a new FUSE mount is exposed.

The producer gate allows a disjoint torrent registration/enqueue while exactly
one valid scoped tx owns its matching active marker. Equal, ancestor and
descendant target paths remain blocked. Missing/foreign/malformed markers,
owner/job/identity changes, multiple unfinished txs, any legacy unfinished GC
and all purge fences fail closed. Manual GC/purge operations and new RW mount
startup retain their global unfinished-transaction fence. Existing mounted
unrelated writers can continue even if scoped cleanup stops after an unknown
source result; the selected files stay sealed and the worker never retries it.

Compatibility: old owners reject GCProtocol 2 when binding. Pre-scoped strict
producers reject the retained tx's unknown `Scoped` field; upgrade owner and
producer binaries together. Ordinary subsequent legacy GC does not downgrade
the protocol. Stable ownership excludes monotonic GC/purge capability fields,
so a later separately authorized purge capability does not invalidate completed
scoped history. Namespace format, exact GC review plan format, provider API
schemas and permanent-delete consent remain unchanged.

Limits remain substantial. SDK pending-upload/replacement quarantine stays
global and can conservatively stop cleanup if another upload overlaps a guard
check. Its evidence is never ignored/cleared. The single completion loop still
waits for the cleanup attempt; callbacks can enqueue disjoint work, whose final
publication follows later. The selected Volume mutex still serializes its own
operations over GC network calls; arbitrary client scheduling/latency is not
proven. Fresh automatic policy derivation, automatic quota purge, broader real
faults/large workloads/endurance and both full v1 acceptance gates remain open.

Offline scenarios exercise actual SDK HTTPS with verified loopback TLS: held
applied DELETE while unrelated kernel write/fsync/rename and the producer's
register/enqueue complete; sealed target mutation and overlapping producer
refusal; cold reopen and writer-free completed-history repeat after newer
jobs/seals/manifests; applied/unapplied unknown result followed by durable
unrelated writes and independent GET recovery. Actual owned worker SIGKILL
is also performed **after** a separate file's upload and callback have been
acknowledged while the source POST is held; cold recovery preserves those
bytes without replaying the unknown deletion. The unapplied case stays blocked.
These are mock fault proofs, not real-provider crash acceptance.

Full chunkfuse race/kernel/stock-client/SIGKILL regression **PASS 312.099s,
227 named passes / 34 gated skips**, then vet/build passed. That full run
preceded the final scoped-only physical-metadata hardening: selected persisted
route/ancestors must equal the owner's current route, and **every** tracked
manifest is reread through `PersistedManifestSHA256` and compared with its
memory snapshot before admission/recovery. After those changes, the entire
scoped race/kernel/SIGKILL set passed **45.847s**, including ten corrupt-state
refusals before cloud payload/effects: job, queue identity, owner binding,
memory/disk seal, disk route, disk manifest, orphan directory, cold duplicate
VolumeID and on-disk alias after Open. Vet/build passed again. The default
legacy branch was unchanged by that final hardening. Mixed legacy/scoped
history, monotonic capability upgrades and the runnable pre-scoped producer's
actual refusal are covered. All these tests ran with Docker networking disabled.

A **fresh write-only real-provider preparation** with the final immutable
CLI/helper passed **124.14s / host124.38s**. It used stock single/multifile
Transmission, real SDK/FUSE/automatic finals/cold reads and actual GET-only CLI
plans with verified TLS. Four 65,536-byte sources (**262,144 bytes**) and three
independently verified ordinary finals (**184,021 bytes**) remain. This proves
the existing write/completion/preparation path with the new code; it **does
not prove scoped GC concurrency on the real provider**. No source removal or
purge was executed or approved for this new root.

New root: `/_go_sberdisk_rwtest_v131gcprepare_26cb2a53056d4055`; durable volume
`go-sberdisk-owner-scoped-prepare-data-26cb2a53056d4055`. Its own original ledger
is **1,784,660/5,000,000 bytes**, max file 1,048,576 bytes; no existing scope's
ledger was reset. The prepared private Version-2 policy has SHA256
`ddfd55b6acbb2934d8412b9d335163cb2fd7f208d550521ba3ef6c35c88f22d0`.
The production decoder verified those exact canonical bytes/hash locally in a
network-disabled, writer/JWT-free helper (PASS 0.02s). Exact IDs/paths/SHA and
the immutable run mapping stay in ignored `dist/owner-scoped-*` artifacts;
the scope review records **soft_delete_approved=false / purge_approved=false**.

The host preparation driver's initial stop assertion expected mountpoint's
not-mounted code 1 and therefore exited nonzero **after** the API test passed.
That result/log remains retained. Read-only inspection of the same runtime
proved only idle `sleep` remained and mountpoint reported “not a mountpoint”
with code 32. No helper/API operation was restarted. The exact idle runtime
was then stopped; OOM=false, cgroup peak 37,310,464 bytes, private JWT tmpfs
discarded. Original sources/finals/plans/journal/ledger were preserved.

Subsequent [approved bounded acceptance](TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md)
passed real admitted scoped stock progress/GC/automatic new final/independent
cold proof in 109.03s, then writer-free completed repeat in 19.12s with unchanged
durable evidence. The four original source approvals are consumed; all old
finals and the new final/source remain. Current ledger3,805,991/5,000,000, no
purge authorization for this root. The following was the pre-approval gate:

Next acceptance must demonstrate stock-client writes/fsync/callback progress
on the same real mount **after scoped transaction admission**, followed by
exact-ID GC, independent cold final/source-ownership proof and no replay.
Its real destructive scope needs separate concrete consent; the old four-ID
approvals belonged to other already completed scopes. This preparation is not
that acceptance and does not close P0-03 or the full production lifecycle.
