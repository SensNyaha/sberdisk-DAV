# Completion staged-data preflight (2026-11-20)

For pending completion jobs with a staged source and combined logical torrent size no greater than 4 MiB, the actual Linux completion worker now checks torrent piece SHA-1 and per-file SHA-256 against a bounded stream of **acknowledged staging plus verified remote immutable blocks** before the first completion-driven cloud PUT. It retains the normal exclusive namespace writer admission while reading this preflight. This can reject an incorrect callback or corrupt retained stage without consuming an upload attempt.

After a successful preflight the established incremental FlushStaged logic remains authoritative. Each dirty generation still goes through a single journaled upload, independent GET, durable source receipt, and staged-record pruning. Existing clean-only verification, revision guards, durable sealing and separate final publication remain in place: early staged verification does **not** seal/publish and cannot substitute for verification after flush. On large torrents (>4 MiB), the prior incremental path is unchanged to avoid doubling provider GET/verify traffic and extending the critical write gate.

The limit is aggregate across all files, with overflow-safe sum. Preflight uses the existing bounded parallel source reader and RAM/GET budget. An invalid piece fails closed, leaves the actual staged disk payload intact and does not send any cloud PUT from the completion worker. Existing queue attempt/backoff/block semantics remain intact.

Coverage: real local disk negative-case test creates an unflushed 19,003-byte staged file, changes one byte relative to its torrent metainfo, and proves the completed event fails three times without generating any source object, pruning stage, publishing a final, or bypassing queue blocking. Existing tests cover normal completion, staging turn yielding, restart, races, and eventual clean publication.

Live API limitation: this change has not been executed against the actual SberDisk provider. Testing it there requires a fresh independently bounded disposable namespace; do not reuse an uncertain upload or a consumed actor.
