# Owned cleanup capacity diagnostics — 2026-11-18

The multi-chunk real run correctly retained ten current+retired source objects
under a nine-new-source allowance, but the owner silently deferred that job.
The production source-GC consumer now logs an explicit aggregate warning:

```
CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED required_jobs=7 max_jobs=7 required_source_objects=16 max_source_objects=15 required_source_bytes=1048576 max_source_bytes=983040
```

These are **cumulative lifetime totals**, including the six prior admissions
and all ten sources of the selected job. They are not logical block counts or
new transfer limits. Current and Retired references keep their existing equal
protection. The capacity check, policy ceilings, admission/intent order and
no-uncertain-POST-replay rules are unchanged. No limit increases automatically.

The error retains the existing `errCleanupOwnedLimit` identity through
`errors.Is`, with aggregate fields available through `errors.As`; its error
text remains the fixed generic message. Only numeric counts/ceilings are logged,
never paths, IDs, hashes, policy contents or provider errors. Each job logs once
per owner lifetime, preventing a half-second warning storm. The in-memory set is
bounded by the same active/history candidate limits as existing worker state;
a fresh consumer instance can emit its one warning again. A capacity-deferred job remains
unadmitted, without a durable transaction, and later jobs can still be considered.

## Validation and real retained scope

A deterministic SDK/namespace integration creates two immutable versions of one
block before completion. Under the exact limit, the source consumer retains
both versions and the final, makes no selected admission/transaction/deletion,
logs once across four scans, consumes no retry traffic and preserves the selected
manifest bytes. A fresh consumer instance preserves the limits and may log once again.
Separate tests cover the jobs/objects/bytes dimensions, cause identity and
privacy. Focused race package PASS77.869s, including previous owned recovery,
actual SIGKILL, kernel, post-confirmed no-replay and multi-chunk regressions.
Full chunkfuse race **PASS711.023s / host724.95s**,332 named passes/47 gated
skips; vet and current production CLI build PASS. This includes the complete
kernel/actual-CLI/owned-SIGKILL set. Root/rclone source is unchanged from the
previous full SDK baseline; those suites were not repeated for this consumer-
only diagnostic change.

The exact retained real scope was tested separately with the **production
consumer and a nil SDK writer**, without mutation flags or a kernel mount.
It bound the current original policy, independent ten-source GET plan and
11,813,633-byte/746-operation ledger. **PASS28.06s / host29.64s**: exactly one
warning above, all six admissions preserved, no SDK pending operation, no cloud
mutation and all state/queue/SDK bytes except the budget identical. The helper
was terminal; runtime exited/OOM=false, measured peak21,958,656 bytes and tmpfs
JWT discarded. This is a real capacity diagnostic proof, not a cleanup pass.

Latest original ledger is **11,838,209/25,000,000 bytes,765 operations**, no reset.
The completed524,305-byte final and all ten source objects remain; original
failed stock actor stays FAIL. Its incomplete pre-exit unmount proof is retained
in [the multi-chunk report](TORRENT_COMPLETION_MULTICHUNK_CAPACITY.md).

## Prepared next review

The actual production local planner produced a separate exact rotation review
without network/credentials and with every original file byte unchanged.
It keeps seven lifetime jobs and the25-MB payload maximum, increasing cumulative
source capacity15→16 and bytes983,040→1,048,576. All six previous admissions,
four history entries and current spend/operations are bound. A new private
preservation review retains11 ordinary finals, four old Trash objects and two
protected source references. The ten selected sources total655,360 bytes.

Private plan SHA starts81e1c92c; exact plans/policies/reviews are ignored under
`dist/retired-capacity-*`, diagnostic evidence under `dist/cleanup-capacity-*`.
**The new rotation is prepared only, not applied.** Next build/review a separate
retained-job cleanup continuation, apply the exact local plan, then consume the
untouched sources through the owner. Do not replay Transmission, registration,
uploads or a prior consumed actor. A later cleanup pass cannot reclassify the
original multi-chunk run as healthy uninterrupted acceptance.

Fresh larger lifecycle coverage needs an explicit bounded allowance for retired
versions and a clear refusal when exceeded. Large/fault/endurance tests,
ordinary torrent layout and full production acceptance remain open.
