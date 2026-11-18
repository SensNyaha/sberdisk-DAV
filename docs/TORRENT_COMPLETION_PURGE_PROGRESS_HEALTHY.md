# Healthy real concurrent stock lifecycle — 2026-11-18

The separate EOF-fixed, one-use actor **PASS155.08s / host155.27s** on the
real provider with verified TLS. Two stock Transmission4.0.5 clients used new
4-KiB torrents and distinct logical names/work directory. The previously
failed actors, logs, recovered transactions and old cloud data remain intact.

No policy expansion was needed: the applied six-job policies had four consumed
admissions and two unused slots. The new exact review bound the original
rotation/policy/evidence hashes and the current6,996,616/10,000,000 budget,
494 operations. A test-only gate accepts that exact later metadata counter;
it does not reset spend, allow arbitrary drift or change production rotation.
Both new routes must be absent. The old actor gates remain unchanged in scope.

The SDK includes the [bounded pre-response GET EOF retry](SDK_GET_EOF_RETRY.md).
No fault was injected into this healthy actor and no HTTP/TLS routing changed.
The scheduling barrier pauses A after durable scoped purge admission releases
namespace admission, before any permanent intent or SDK attempt. While A is
paused, B registered, downloaded, fsynced, proved its whole cloud source SHA
and immutable origin, and enqueued its completion callback. Both queue and
SDK still showed zero A purge attempts at that point.

After release, both automatic finals, source GC and permanent purges completed
without recovery or replay. Exactly two new64-KiB sources were soft-deleted
and permanently purged, with one confirmed attempt per operation. Fresh
nil-writer inspection verified final ID/SHA and exact source absence. Eight
old finals, four old owned Trash objects and two active source references
remained intact. Completed cleanup consumers preserved all evidence bytes.
Cold kernel RO readback verified all11 distinct logical files and EROFS.

Quota accounting includes B's concurrent source upload: available quota fell
65,536 bytes at A's barrier; A's receipt has net delta0, B's+65,536. Independent
whole-cycle delta is−8,192 bytes, exactly the two retained4-KiB ordinary finals.
These are bounded observations, not a general provider quota contract.

An independent host audit verified **45 original queue records,21 original
SDK records and20 original state files byte-identical**, excluding the two
growing admission ledgers and mutable tree/budget. Original admission prefixes
and all three history entries survived. Both source/purge ledgers now contain
six admissions; all six dynamically admitted sources have completed purge
proof. SDK pending count is zero. The six-job policies are spent.

Latest ledger: **8,180,061/10,000,000 bytes,654 operations**, without reset.
There are ten ordinary finals, two protected source references and four old
owned Trash objects. Same helper/clients terminal, mount absent, runtime
exited/OOM=false, measured cgroup peak37,298,176 bytes under2GiB; tmpfs JWT
discarded. Exact private plans, binary/policy hashes, barrier/result/receipts,
volume snapshots and audit are ignored under `dist/purge-progress-eof-fixed-*`.

Validation: full production baseline root588/chunkfuse326/rclone57 named race
passes, vet/build; chunkfuse626.614s. After that baseline only the gated live
test was changed. Focused stock/no-replay/lifecycle race package PASS55.277s,
vet/helper build PASS; the new gate then ran in the real actor above. Production
code did not change after the full baseline.

The first automatic approval review rejected execution using the older
per-scope consent rule. Read-only `get_goal` verification established the
later explicit full-RW/necessary-deletion authorization, and review allowed
the same exact command. The rejected attempt did not execute or mutate data.

This closes the fresh healthy concurrent scenario after the retained failures.
It does not establish the cause of the older post-confirmed stop, prove large
workloads or starvation-freedom, or close real fault/endurance acceptance.
Next P0-03 work broadens bounded multi-job/size/fault coverage before production
acceptance. Ordinary torrent layout and the remaining full-v1 requirements
also remain open. Never replay the now-consumed actor or its purge requests.
