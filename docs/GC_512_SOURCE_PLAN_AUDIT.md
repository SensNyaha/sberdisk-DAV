# Offline preflight: retained 512 MiB / 172-source cleanup plan

## 2026-11-25 real provider follow-up

A separate writer-free SberDisk run read the complete protected final
and all 172 original sources using verified TLS. The fresh plan differs
from the original only in `CreatedAt`. Its SHA-256 is
`7f8efb8c37dcac23d85c7e1af872fc196be84d1ddb40096b1a9d44860d7528c5`.
The copied ledger added 897581019 reserved bytes, reaching 4716198066
of 24000000000 bytes over 2316 operations. The source volume and all
non-ledger files remained byte-identical. This completes the live
GET-only evidence gate. Bounded soft-delete and quota measurement are
separate runs.

## Original static review

This is a **read-only static evidence check**, not an operator approval
and not a replacement for independent verified-TLS cloud GETs. It must
never send a POST, run `resume-completion-gc`, or issue a purge.

Original source: `dist/fresh512-172-source-gc-review/`.
Retained original scope:
`/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b`.

Pinned SHA-256 of the **canonical plan bytes**:

`73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb`.

## Verification command (Windows PowerShell)

From the repository root:

```powershell
python .\scripts\audit_512_gc_plan.py `
  --plan .\dist\fresh512-172-source-gc-review\canonical-plan.json `
  --review .\dist\fresh512-172-source-gc-review\review.json `
  --expected-plan-sha256 73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb `
  --expected-scope /_go_sberdisk_rwtest_v145large_d6f4337d3a12499b
```

This script verifies exact SHA-256 of the approved file bytes, scope,
dry-run / fresh-review contract, one protected final with a pinned
original provider ID and SHA-256, 172 distinct original cloud IDs,
all `scope\x00key` path digests, and exact one-to-one equality of
the 172 plan sources and independently saved review candidates.

The original source total is **360,710,144 bytes**, and the ordinary
final is **536,870,875 bytes**. The approved pass budget is exactly
`24,24,24,24,24,24,24,4`. The plan authorizes zero uploads, zero
purges and zero cloud mutation. The retained review records **3,818,617,047 bytes reserved**
in the original transfer ledger; the script checks the metadata,
but does not independently read or hash that ledger file. Increasing
its limit is separate and must preserve the original ledger and evidence.

The script rejects any mismatched plan digest, modified original ID,
duplicate source identity, foreign volume, changed source hash/path,
altered final identity, wrong pass limit, or an apparent preauthorized
mutation. It never requires an SDK token or enters a Docker volume.

## Test evidence

```powershell
python -m unittest discover -s scripts -p test_audit_512_gc_plan.py -v
python -m unittest discover -s scripts -p test_*.py -q
```

The first suite has ten negative/positive cases, plus the retained
real-plan evidence when available. The hermetic model remains suitable
for CI without private SberDisk artifacts.

## What this does NOT prove

The offline auditor does **not** read any live SberDisk object, confirm
current provider IDs / SHA-256, locate a soft-deleted object in Trash,
validate today's free quota, or authorize the first DELETE. The
original GC plan is still `DryRun=true`,
`MutationAuthorized=false`, `RequiresFreshReview=true`.

Only a separate original-scope GET-only live review and explicitly
approved bounded GC actor could advance the real 512 MiB test.
The two-client real shared-staging test has its own namespace and
transfer budget and must not be disturbed.
