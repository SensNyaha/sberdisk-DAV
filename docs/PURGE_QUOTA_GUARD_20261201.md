# Quota evidence validation and common untouched-source admission

2026-12-01; based on 584d846. Follow-up to
[Purge observation guard](PURGE_OBSERVATION_GUARD_20261201.md).

The SDK already checks /quote for explicit, nonnegative used bytes and
positive total capacity. The completion layer formerly trusted any
successful Store quota return and did not validate the quota values
or observation flag when reopening a saved transaction. A Store
decorator could return a contradictory snapshot without error. Also,
the two purge planners had separate untouched-source predicates.

The new QuotaSnapshot.Valid checks total > 0, 0 <= used <= total and
available == total - used. An all-zero snapshot is not an observation.
Both the reviewed plan and its separate fresh execution baseline must
be valid. An observed post-purge snapshot is valid only on a complete
transaction; an unobserved one must be empty. A changed account total
or unexpected but arithmetically valid delta is not automatically
proof of corruption: quota is account-wide and not deletion authority.

After exact permanent-delete effects and final-file proof, a failed
or malformed quota read is recorded as QuotaObserved=false and an
empty QuotaAfter. The effect receipts are not downgraded or replayed.
A completed transaction remains immutable on GET-only recheck. This
does NOT claim quota return if the observation is unavailable. The
independent lifecycle acceptance gate still requires the expected
quota delta.

All three untouched-source checks (manual plan, automatic owner plan,
and execution state validation) now use UntouchedOwnedPurge, including
absence contradiction and residual pending digest checks. No change
to mutation targets, request retries, transaction format, or limits.

## Validation

Isolated archive of 584d846, SHA-256
6a6861fe293f5f5eaa917b792cf1976ddc645637e8d098ef8244ea668e276b56,
overlaid with only the seven changed/new Go files. Network disabled,
one CPU, 2 GiB. Other developer's two uncommitted integration fixtures
were not included.

- Existing ChunkFS owned-purge focused race tests PASS (1.237s).
- Existing SDK quota response test PASS (1.060s), ChunkFS vet PASS.
- New ChunkFUSE quota guard tests PASS (17.783s): invalid preflight
  rejected before any permanent POST; three invalid post-effect quota
  cases including nonzero value plus error keep all exact receipts,
  suppress false quota evidence and never repost on terminal recheck.
  Eleven transaction validation variants check valid capacity changes,
  missing/contradictory baseline or result, negative values, and
  invalid observation flags.
- Read-only local historical compatibility scan of available
  dist/ purge/pass/result JSON: 30 unique transaction records,
  16 complete, 12 paused, 1 blocked, 1 prepared. All pass new quota
  invariants. This is a sample, not a full inventory of VPS history.

Artifacts: dist/584d846-purge-quota-guard/. Wider regression status
recorded below at terminal disposition.

## Non-interference

The fresh 4fee90a native 1 GiB actor remains pinned to its original
binaries. At inspection the invocation 4a481d5314f14edfb02f6071d19e6c56
was active with no restart. Stock progress moved from 67.1% to 69.5%;
ledger 12901679067 / 64000000000 bytes, 4871 ops at 69.5%.
No provider request was made for this patch. No running actor or
historical checkpoint was modified. Current patch still requires
native/live acceptance.
