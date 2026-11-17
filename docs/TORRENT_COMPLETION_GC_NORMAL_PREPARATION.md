# Normal stock-client cleanup preparation — 2026-11-17

Subsequent [approved real source GC](TORRENT_COMPLETION_REAL_REVIEWED_GC.md)
completed this exact four-source soft-delete scope and independent final-only
reads. No permanent purge/quota reclamation is accepted; the preparation-only
statements below describe the earlier checkpoint.

The earlier [preparation failures](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md)
remain retained failures. A new independent normal-transport run now has
completed single/multifile stock Transmission evidence and concrete private
GC plans. **No source deletion, permanent purge or quota reclamation has
been executed.** This is preparation for separately scoped destructive
acceptance, not completion of P0-03 or the full automatic pipeline.

## Change

Reused the existing stock-client acceptance instead of the held-response
fault scenario to prepare the fixture. The original test keeps its existing
settings. The new mode lowers the policy to **5,000,000 transfer bytes** and
**1 MiB maximum final size**, with 64-KiB source blocks and 128/256-KiB stage
limits. It uses the production SDK transport without an HTTP response gate.
Before creating its new root, it checks profile, quota headroom and the
known upload route with GET. HTTP 405 with verified TLS proves route
reachability only; it is not evidence of upload/mutation permission.

Stock Transmission downloads the original private single-file torrent and
a two-file torrent through kernel FUSE. The existing worker independently
checks original torrent pieces, seals files and publishes ordinary finals.
The harness checks an FD kept open across completion, fsync/EROFS, duplicate
completion idempotence, independent ordinary bytes and cold remount. It
stops clients/mounts and releases the ledger owner before actual live CLI
`plan-completion-gc` calls. Planning uses no SDK writer and compares raw
namespace/manifests/queue/journal digests before/after; only transfer ledger
admission advances. Plans and the aggregate proposal are private/exclusive.

The worker now calls the existing whitelist-only `logProviderFailure` when
retaining a failed completion. HTTP status/stage/fixed cause are available
without raw error strings, tokens, session URLs, paths or API bodies. This
does not change retry, quarantine or completion decisions. Earlier failures
cannot be retrospectively diagnosed from missing logs or declared to have
been caused by the fault transport merely because the new run passed.

## Validation

New offline normal-preparation race test PASS **8.39s** (**9.413s** package):
actual stock clients/kernel FUSE and trusted-CA SDK HTTPS mock, then the
production writer-free planning action. The offline mock remains in-process;
live planning below uses the actual CLI. Current immutable CLI/test builds,
gofmt and vet passed. Full dependent chunkfuse race/vet with explicit current
CLI and stock client-crash opt-in PASS **171.312s**, **144 passed / 22 gated
skips**. Root SDK/ChunkFS and native rclone source were unchanged in this
block; prior results are not presented as newly rerun tests.

Real-provider normal preparation **PASS 131.69s** with verified TLS:

- Initial quota/profile passed; upload GET returned **405 / HTTP/2.0** with
  a verified certificate chain.
- Single final **70,001 bytes**; two multifile finals **49,003** and
  **65,017 bytes**. All **184,021 bytes** matched independent originals;
  open-FD read/fsync/EROFS and cold remount passed.
- **Four sources**, each **65,536 bytes**, remain active: **262,144 bytes**.
  No SDK pending operation remained. Observed used-quota change was
  **+446,165 bytes**, matching this fixture's sources plus ordinary finals;
  this is not an account-wide exclusivity guarantee.
- Two private plans: one file/two sources and two files/two sources. Exact
  IDs/paths/SHA and exact plan-file hashes were exported for local review
  under ignored `dist`; no runtime mapping, plan or credential is committed.
  Aggregate review confirmed the same original infohash/queue identities.
- Conservative ledger **1,338,495 → 1,784,660 / 5,000,000** after both
  actual CLI reviews, without reset. Raw evidence digest unchanged.
- Container had **2 CPU / 2 GiB**; peak across the complete run including
  planner CLIs was **35,901,440 bytes** (the earlier pre-planner result
  snapshot recorded 32,415,744 bytes). Only idle sleep remained after terminal
  helpers/clients/mounts. The exact runtime was stopped, OOM=false, tmpfs JWT
  discarded, fixture/private plans retained.

This does not retroactively clear either earlier uncertain fixture or its
SDK marker. No writer harness on an uncertain old path was replayed.

## Destructive gate

The reviewable next scope is **at most four soft-delete operations for these
four exact source IDs**, preserving all three byte-verified ordinary finals.
No account-wide trash route or permanent purge is part of this scope.
Separate user approval is required by AGENTS.md and the task contract.

Each job's plan fingerprints the whole namespace and queue. After the first
job completes, the second original plan is stale: regenerate/review that
plan and require its exact source identities/paths/sizes/digests and final
identities to match the approved proposal before sending anything. The CLI
still requires the new exact plan SHA; do not bypass the stale-plan guard.
Stop and preserve evidence on any uncertain operation, never resend POST.

Following approved cleanup, independently verify exact owned trash IDs,
final-only cold reads and no remaining source references. Selective purge,
actual quota reclamation, full crash matrix and automatic worker/events
integration remain separate open gates.

Code: [normal-path fixture/plans](../integrations/chunkfuse/completion_gc_normal_prepare_test.go),
[shared stock-client acceptance](../integrations/chunkfuse/completion_client_test.go),
[worker](../integrations/chunkfuse/completion_worker.go),
[safe diagnostics](../integrations/chunkfuse/provider_diagnostics.go).
