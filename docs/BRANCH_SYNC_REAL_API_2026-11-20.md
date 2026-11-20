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

## Independent real API content reads

A read-only production SDK diagnostic, built for Windows from the current merged repository, lives in ignored `dist/real-api-read-112-merged` and uses the existing protected local JWT. It binds the expected SHA-256 `22283f48d8bb71fd4b8abe38e53ac0a0fb916c81248a908631dc60889994a4e0` and 117,440,549-byte length from the retained version-4 manifest, and caps body reads at expected bytes plus one.

- **Full independent GET / SHA-256: INCOMPLETE.** The streamed body did not finish within the bounded 12-minute context; the SDK returned `context deadline exceeded`, exit 1. This is not a data-corruption finding or a passed whole-file SHA test. Do not infer that it is safe to retry uncertain POSTs.
- **First 4,096 bytes: PASS.** The actual cloud download matched all bytes of the deterministic original virtual-webseed fixture.
- **Last 4,096 bytes: PASS.** A separate bounded SDK HTTP Range read from offset `117436453` matched every byte against the same deterministic source. The SDK requires HTTP 206 and a matching `Content-Range` on nonzero offsets.
- **ChunkFS regression: PASS.** The merged `go test -race -count=1 ./pkg/chunkfs` returned PASS (50.586s) and `go vet ./pkg/chunkfs` passed in a resource-limited offline container.

No mutation, cleanup, GC, replay, or token export was performed. The in-progress 256-MiB stock Transmission/FUSE container and retained live scopes were left untouched. A future whole-file proof must use an independently bounded read window and account for observed slow provider streaming; this run did **not** prove the entire 112 MiB anew.
