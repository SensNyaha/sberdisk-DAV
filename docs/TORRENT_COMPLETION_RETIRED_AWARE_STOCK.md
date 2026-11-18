# Fresh retired-aware uninterrupted stock lifecycle — 2026-11-18

A **new** stock Transmission4.0.5 torrent passed the complete production-CLI
lifecycle **553.35s / host553.61s**, without maintenance/recovery between its
download, automatic piece verification/final publication, source GC, permanent
purge and independent cold read. The file has1,048,559 varied bytes (1MiB−17),
64 torrent pieces and16 logical64-KiB blocks. It produced17 owned immutable
sources, exercising the extra retired-version allowance that the earlier
nine-source test lacked. Earlier consumed failures remain failures.

## Reviewed bounds and accounting

The local exact rotationd3036d7f raised the payload maximum25M→75M without
resetting20,226,705 reserved bytes/1,054 operations. Seven original admissions
and their historical policy authority survived. Cumulative ceilings became
eight jobs/eighty sources/5,242,880 bytes: sixteen old sources plus at most64
new sources for one new job. Both ledgers gained their sixth sealed history
revision. Only the two policy ledgers and payload ceiling changed among old
files; new plan/commit receipts were added. No network or credentials were
used for planning/applying the local change. User payload/owned-test mutation
authority persists; the actual run remains concretely bounded.

The new route/work directory were absent before startup. The test helper's
optional maximum includes current and Retired sources; zero preserves all
older exact-logical-count gates. The production policy remains the authority
before any admission/POST. The helper validates actual source count/size,
every confirmed receipt and exact source list against that ceiling. It does
not ignore unknown objects or expand limits on the fly.

Exactly17 source uploads,17 confirmed soft-delete attempts and17 confirmed
permanent-purge attempts were observed. SDK origin receipt growth is exactly17;
there are no extra unaccounted source uploads or pending SDK operations. The
new GC and purge transactions are complete. The purge receipt and independent
quota observation show **1,114,112 bytes reclaimed** (17×65,536). Whole-cycle
available quota fell by **1,048,559 bytes**, exactly the retained new ordinary
final. This is a measured bounded result, not a general provider guarantee.

## Retention, cold proof and runtime

All eleven previous finals, four old owned Trash objects and two protected
source references survived with their expected identities/bytes. An old final
descriptor stayed readable and sealed files rejected mutation. After the same
owner exited normally, a new nil-writer reader verified new final ID/whole SHA,
permanent source absence and original dependencies. Completed cleanup
consumers preserved evidence bytes. A cold kernel RO mount verified thirteen
logical files and EROFS. The original expected SHA is retained when a protected
route also has an ordinary final; it is never replaced with a current read.

Independent host/readonly-volume audit verified **69 original queue records,
69 SDK records and26 old state files byte-identical**, excluding only the
mutable tree/budget from original state. All seven old admission prefixes and
six history revisions survived. Twelve ordinary finals, four old Trash objects
and two protected references now remain. Lifetime jobs are spent at eight;
actual owned sources are33 of80, but source headroom does not grant a ninth job.

Latest ledger: **39,498,671/75,000,000 bytes,1,479 operations**, no reset.
Same helper/CLI/stock client terminal, mount absent, runtime exited/OOM=false,
measured cgroup peak51,802,112 bytes under2CPU/2GiB, tmpfs JWT discarded.
No daemon restart, forced process kill, HTTP routing override or TLS bypass.
No lost-response or crash recovery was exercised in this healthy run.

Offline new bounded-allowance scenario PASS16.70s. Focused race package
PASS91.394s covers the original exact-one/exact-nine, concurrent stock and
retained-current+Retired regressions; vet/helper build PASS. Only test code
changed after the full332-test/47-gated-skip production baseline711.023s and
vet/CLI build. The same tested production binary ran live above.

Exact private plans, policy/binary hashes, receipts, quota result and audits
remain ignored under `dist/retired-aware-stock-*`. Never replay this consumed
actor or its POSTs, reset its ledger or treat headroom as unlimited authority.
This closes the fresh healthy multi-chunk scenario after the retained failures.
It does not prove arbitrary sizes, multifile retired-version scheduling,
starvation-freedom, real fault/endurance or full v1. Physical final publication
still uses `final/<volume-id>/<basename>`; ordinary torrent layout is the next
implementation gap, before general production acceptance.
