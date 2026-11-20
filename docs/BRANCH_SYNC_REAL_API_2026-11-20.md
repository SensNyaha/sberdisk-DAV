# Main / backup history consolidation and live API verification — 2026-11-20

## History reconciliation

The backup remote is the local bare repository `go-sberdisk-DAV-history.git`, not a second independent Git working branch. At reconciliation the working tree was clean:

- `main`: `cf61b4083c1636319f95568635b4ce40cb990556` — bounded final stream read.
- `backup/main`: `b4eda7d8f3eaf193c061d2111697098000f87270` — pinned real-provider metadata GET smoke.
- `git merge-base main backup/main`: `b4eda7d`.
- `git rev-list --left-right --count main...backup/main`: **8 0**. Backup had no unique commits or conflicts.

Before the fast-forward, both tips were preserved in local and backup Git under `safety/pre-sync-backup-b4eda7d` and `safety/pre-sync-main-cf61b40`. The only history update was `git push backup main`, a non-force fast-forward. Fresh fetch verified **0 0**, clean working tree, same `cf61b40` on both branches. `git fsck --connectivity-only --no-reflogs` exited 0; unreferenced historical Git trees/blobs were retained rather than pruned.

## Actual SberDisk after consolidation

Tests used the unchanged pinned native production SDK (`cf66a37aee53c33a0881e85f50dc1d712f65fe0da211bf21d16dd2537ed5b469` SHA-256), an existing protected local Windows credential file and normal verified TLS to the real `apigw.sberdisk.ru`:

1. `scripts/test_real_api_ro_scoped.ps1` on the previously failed `/_go_sberdisk_rwtest_v146stagefair_57cc64afe9b14e1b`: authenticated `GET /profile` PASS; limited `GET /files` PASS, `Page 1/1; total 1`.
2. The same read-only check on the retained finished 112-MiB scope `/_go_sberdisk_rwtest_v137large_f4b96c3bc1bc417f`: authenticated `GET /profile` PASS; limited `GET /files` PASS, `Page 1/2; total 2`.

Neither check printed file names/IDs or raw credentials. No provider POST or DELETE was repeated, no ledger was reset, and the active `go-sberdisk-staged-profile-large256-325afca97aeb421e` Docker container was left running.

An independent read-only production SDK SHA-256 probe for the existing 117,440,549-byte final is stored outside Git in ignored `dist/real-api-read-112-merged`. It binds the expected SHA-256 from the retained v4 manifest and accepts at most the expected body length plus one byte. Report its separate result only after an explicit successful terminal exit; the historical test already verified this file, but that fact must not be confused with a new PASS.
