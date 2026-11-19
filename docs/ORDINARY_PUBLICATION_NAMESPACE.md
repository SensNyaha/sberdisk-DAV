# Ordinary namespace publication — 2026-11-19

New production CLI `-multi` namespaces now default to ordinary published
paths below the owned scope's `files/` directory. A private, separate,
absolute `-completion-queue` is required. A single-file torrent publishes
`files/name`; a multifile torrent retains `files/torrent/subdir/name`.
Identical basenames in different directories remain separate objects.
Chunk service data stays outside `files/`; it is still visible elsewhere
in the account. The ordinary `sberdisk` rclone backend remains read-only.

## Formats and compatibility

- Namespace3 persists `PublicationPrefix=files`, the original queue path,
  queue identity and completion seals. Initial bootstrap commits the path
  before accepting a queue identity; only an empty, root-only namespace and
  fresh queue may finish that bootstrap. Lost identity after data exists is
  refused. Missing tree metadata cannot adopt an orphaned volume directory.
- Completion binding2 adds explicit `PublicationProtocol=1` and prefix.
  Owners, producers and GET-only review validate the durable namespace,
  original queue identity and layout together. Actual previous CLI owner and
  producer binaries refuse the new metadata without changing evidence; the
  producer test first proves that same binary can register a legacy job.
- Each published Volume uses manifest2 and the immutable route from its
  sealed original torrent path. Caller-bound SDK pending3/receipt2 continue
  to bind VolumeID, path, size and SHA before POST/success. Readonly adapters
  receive the original journal explicitly and create no SDK writer.
- Existing namespace1/2, manifests and legacy final paths are preserved.
  `-legacy-publication` selects a fresh legacy experimental namespace; it
  cannot downgrade namespace3. A legacy namespace refuses a mixed ordinary
  manifest. Mount and producer binaries must be upgraded together. There is
  no automatic migration of existing data or the consumed main test scope.

## Completion and cleanup

Batch finalization checks every local path, original seal, route and resource
limit under admission, persists route bindings, then releases admission before
whole-list GET preflight. Every target is checked before any first final
intent/upload. An occupied name, including equal foreign bytes, is refused.
GET preflight walks existing parents; a missing-parent HTTP422 is never used
as evidence that the target is absent. A conflict can leave a local immutable
route binding; it creates no final intent and uploads no earlier batch item.
Each Volume repeats target preflight before its own first final intent.
Existing finals require their original owner receipt and fresh identity.

Completion GC plans carry explicit publication protocol/prefix and each
file's caller context. Observation, exact execution, scoped ownership,
purge context and completed GET-only repeats retain that route proof.
Downgraded layouts, changed paths or foreign contexts are refused before a
GC transaction or manifest change. Legacy canonical JSON/hashes remain
unchanged through omitted optional fields. Source ownership/key rules,
all-manifest dependency review, reader pins, uncertain-operation quarantine,
original-ID receipts and lifetime resource limits remain in force. Unknown
POST outcomes are never replayed.

## Validation and limits

Production changes passed full race tests: root 619 named passes/10skips,
rclone 57/2 and chunkfuse 356/52 (607.633s). All module vet checks and current CLI
build passed. Focused ordinary namespace/target/old-binary/SDK GC and purge
tests passed in 17.573s. They cover nested same-basename files, empty files,
foreign whole-list collision, fresh/missing/malformed binding and queue
identity, source pruning, cold final-only reads, nil-writer completed repeats
and refusal of tampered GC authority.

The offline stock Transmission/kernel test passed a full automatic
final→owned-GC→purge lifecycle, retained open-descriptor read/fsync/EROFS,
nil-writer original final-ID/SHA proof and cold final-only RO remount. A
separate preparation mode explicitly forbids deletion/purge approval flags,
supplies no cleanup policies, retains every source and verifies there are no
GC/purge transactions. Both final focused stock cases passed race in 24.455s,
then vet and the immutable live preparation helper build passed.

An earlier offline cold-RO launcher mistakenly supplied RW cleanup policies;
its failure is retained, and RO now receives neither policy. The preparation
planner also initially refused its test-only output directory's permissions;
plans now use a dedicated 0700 directory. Neither was a real-provider mutation
failure. Full regression counts above precede these test-only additions;
production code did not change afterward.

Real automatic source deletion/purge for this new layout has not been
accepted. Automatic permission review rejected the fresh bounded live
lifecycle twice before execution, requiring separate exact-scope consent
despite the active broad RW/necessary-deletion goal. The safe preparation
uses no deletion policy, destructive flags or GC/purge transactions. This
report must distinguish retained-source/cold-kernel reads from final-only
cold reads after source deletion.

## Real preparation and ordinary rclone read

Fresh verified-TLS scope `/_go_sberdisk_rwtest_v135ordinary_0e10c668c1d64cbe`,
volume `go-sberdisk-ordinary-stock-data-0e10c668c1d64cbe`, passed the actual
current CLI/stock preparation in 225.82s (host 226.08s). The CLI initialized
the default namespace3 before any data, with payload 0, then completed a
70001-byte single-file torrent and a multifile torrent containing
`Release/alpha/same.bin` (49003 bytes) and `Release/beta/same.bin` (65017 bytes). Original
metainfo verification, automatic ordinary finals and retained open-descriptor
read/fsync/EROFS passed. All four 64-KiB source objects remain active.

Two actual production CLI GET-only plans independently proved original
source/final IDs, sizes, SHA and publication context. A separate nil-writer
review read the owner-bound ordinary final bytes. A cold actual CLI RO mount
read all three logical files and refused writes; these kernel reads retained
sources and are not a final-only-after-GC claim. All non-budget state/queue/
SDK evidence stayed byte-identical. SDK pending 0, GC/purge transactions 0,
delete/purge POSTs 0. The cumulative ledger is 1784660/20000000 bytes and 48
attempted operations, without reset. The old main volume, including its
39498671/75000000/1479 ledger, remained byte-identical.

An independent ordinary read-only `sberdisk` rclone host/plugin pair rooted
at `scope/files` listed exactly these three files and read 184021 bytes with
all SHA matching the independent seed. PASS in 54.28s, no retries or writer.
Its separate external-reader admission reserved 1000000 bytes pessimistically
before commands; this is additional to the Volume ledger, which rclone did
not change. It is not an unmetered reset of Volume spend.

Both real runtimes exited with OOM=false after the same helper/client/CLI or
reader was terminal; the FUSE mount was absent (mountpoint exit 32). Temporary
JWTs were discarded. Memory peaks 47017984 and 44527616 bytes respectively.
Private plans, original receipts, seed, action/evidence hashes and logs are
retained only under ignored `dist/ordinary-stock-*`.

Next bounded continuation is prepared, not executed: mounted owned GC and
selective permanent purge of exactly the four reviewed source IDs/262144
bytes, preserving all three original final IDs. No new producer/data upload;
maximum four soft-delete and four purge POSTs, no uncertain replay. The private
`dist/ordinary-retained-cleanup-scope-review.json` binds original evidence,
exact ID/path/size/SHA and proposed two-job/four-source lifetime policies.
Review SHA256 is
`205271c1b11925f63721f872f5297e48a6336b0a8987b15f6ab776790be81a89`.
Automatic review requires separate exact-scope consent; it has not been
granted for this new root. Do not rerun the consumed preparation actor.

No new real-process crash cuts, multi-GB workloads, endurance, general
fairness, complete auth bootstrap or full production/v1 acceptance are
claimed. Historical legacy-layout fault tests do not prove equivalent
ordinary-layout real crash acceptance. Full P0-01/P0-03 remain open.
