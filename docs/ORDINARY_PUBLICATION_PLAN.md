# Ordinary publication: implementation contract for the next P0 block

Namespace3/default ordinary layout, sealed original paths, producer fencing,
whole-list GET collision preflight and owner-context completion/GC integration
are implemented. A fresh VPS stock fixture also passed mounted automatic
owner-policy GC and purge for exactly four sources (262144 bytes), with
independent SDK listing, final reads, cold RO/EROFS and source-absence proof.
Afterward, installed normal RO rclone copied the same three files from files/
and matched all seed bytes and SHA values after purge.
Fresh stock single/multifile real automatic finals and an
independent normal RO rclone read passed. On 2026-12-06 a separate exact-plan
continuation in a fresh ordinary scope also completed GC and purge for nine
sources, preserved three final IDs/SHA, returned exactly 589824 quota bytes,
and passed post-purge cold FUSE/EROFS plus normal rclone full-file reads. The
rclone process logged `no overview data found for "sberdisk"` while exiting
zero and matching all bytes. This is emitted during rclone backend registration:
the pinned [v1.75.2 registry](https://github.com/rclone/rclone/blob/v1.75.2/fs/registry.go#L405-L409)
loads overview metadata and logs when none is embedded for the out-of-tree
backend. It is not a provider request or copy error; keep it visible and do not
hide it by lowering log levels. Broader ordinary-layout fault acceptance,
larger workloads and endurance remain open; the full P0 goal is not complete.
See the current
[implementation/upgrade/validation report](ORDINARY_PUBLICATION_NAMESPACE.md)
and [VPS GC/purge evidence](VPS_KERNEL_PREFLIGHT.md#exact-source-cleanup-and-final-only-readback-in-the-same-scope-2026-12-06).

Earlier prerequisites are the [caller-bound pending3/receipt2 SDK protocol](SDK_UPLOAD_OWNER_CONTEXT.md)
and [immutable manifest2 Volume routes](ORDINARY_PUBLICATION_VOLUME.md).
The contract below remains authoritative for remaining acceptance work.

Implement a published output directory `files/` under the explicitly owned
cloud scope. Single files publish as `files/name`; multifile torrents publish
as `files/torrent/subdir/name`, preserving their original logical paths.
Service chunk objects and local receipts remain outside that output directory.
A normal SDK/rclone reader rooted at `scope/files` must see only ordinary
final files; do not claim that sibling service data is hidden from the entire
cloud account or invent a provider hidden-file API.

Required invariants and order:

1. Add an immutable per-volume publication-route binding, persisted before the
   final intent/SDK request. Bind the full canonical output path to that volume,
   retaining the existing size/SHA/receipt rules. A new manifest format must
   make old Volume implementations refuse this state; never loosen the old
   final-key prefix into an arbitrary unbound upload key.
   Derive the SDK caller context with a fixed domain separator and an
   unambiguous encoding of VolumeID, canonical key, trusted size and SHA.
   Both confirmed adoption and GET-only recovery must require the original
   matching owner receipt, not just matching remote content. Supply the
   journal explicitly to readonly adapters without constructing an SDK writer;
   do not clear pending3 or manufacture receipt2 during content inspection.
2. Persist output layout/prefix in a fenced namespace format and completion
   binding capability. Older owners/producers must refuse it even if queue
   flags are omitted. Existing format2 namespaces and already published legacy
   finals retain their original paths/authority; no implicit rewriting of live
   evidence or migration of the current consumed test root.
3. Derive the route from sealed original torrent paths, then use it consistently
   in batch publication, final adoption, GET-only recovery, GC/purge planning
   and execution. All-manifest dependencies, exact provider IDs, immutable
   upload origins, source pins, unknown-POST quarantine and lifetime budgets
   remain authoritative. Source key ownership rules are unchanged.
4. Preflight the whole list for collisions/aliases and unsupported path lengths
   before the first final intent. Retain both versions and refuse conflicts;
   do not infer an atomic overwrite or silently accept provider auto-renaming.
   Preserve the two-final/shared RAM/network limits and nested-parent SDK flow.
5. Prove single/multifile paths (including identical basenames in different
   folders), restart/idempotence, lost-response refusal/recovery, source GC and
   old/new owner fencing offline. Then use a fresh disposable real scope for
   stock completion and an independent normal SDK/rclone listing/read of the
   output tree. Temporary sources must never appear in that output tree.

An initial opt-in rollout may protect existing users while the feature is
tested. Full P0-01/v1 acceptance still requires the intended ordinary layout
for new production namespaces and documented legacy operation/upgrade. A route
binding primitive or opt-in-only fixture is not the completed user goal.
