# Staged verification snapshot groundwork (2026-11-20)

This block shares verified immutable block reads and ordered local journal overlays among normal ReadAt, clean snapshot streams, and parallel verification. A new opt-in OpenStagedVerificationStream reads acknowledged staging without forcing remote upload first.

StagedVerificationRevision must be checked by the caller before and after verification under the namespace writer gate; any changed revision or failed read invalidates the result. This is groundwork: the production completion worker still uses the existing clean-only verification and flush path. No cloud upload, publication, garbage collection, or retry behavior was changed by this block.

The snapshot copies metadata, not staged payload bytes. Source reads verify full block length and SHA-256, local records verify exact file size and SHA-256 before overlay in journal order, and sparse holes remain zero. A concurrent flush can remove staged record files; the stream then fails closed instead of yielding unchecked bytes. A stream pins the owning volume until Close. Large streams retain the existing bounded parallel reader and namespace RAM/GET budgets.

Validation ran on a real filesystem in a separate network-disabled Go Docker container using the repository as a bind mount. New regression tests cover overlapping stage writes on top of a verified source, a sparse tail, clean-stream refusal, revision invalidation, reopen with persistent stage files, and corruption refusal with reservation release. Full ChunkFS race suite and module compile/vet were requested separately.

**Not a live-provider acceptance.** The existing live SberDisk actors, unresolved POST intents, durable request ledger, and production container were not touched. A new disposable bounded provider scope is required before claiming real API validation of staged completion.
