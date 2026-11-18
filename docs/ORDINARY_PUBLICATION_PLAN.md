# Ordinary publication: implementation contract for the next P0 block

Current bounded automatic stock/final/GC/purge works on the real provider;
[fresh retired-aware acceptance](TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md)
does not satisfy ordinary physical layout. Namespace batch publication and
GC observation still require `final/<volume-id>/<basename>`. Volume/SDK now
support an explicitly bound ordinary route; changing only the batch key
would still bypass namespace ownership/fencing and pruning safety.

The first prerequisite is now implemented in the SDK:
[caller-bound pending3/receipt2 provenance](SDK_UPLOAD_OWNER_CONTEXT.md),
with a fresh real verified-TLS canary. It is now wired into immutable Volume
publication: [manifest2/routes/owner-aware SDK and real fixture](ORDINARY_PUBLICATION_VOLUME.md).
Namespace layout/producer fencing and completion/GC integration below remain
required; a route primitive is not the completed P0-01 goal.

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
