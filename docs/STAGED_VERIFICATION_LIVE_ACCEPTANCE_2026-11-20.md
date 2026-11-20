# 2026-11-20 staged-completion SDK, kernel and provider acceptance checkpoint

## Completed offline acceptance

The committed staged preflight implementation (d545177, d94eeb9) passed the full Linux `TestCompletion*` package with `go test -race -count=1` (241.993s) and `go vet`. Independent focused tests passed the staged-worker deadline/restart checkpoint, cross-file torrent piece verification, and false-callback refusal with no cloud PUT on real local files.

The unmodified stock Transmission, production SDK HTTPS-loopback emulator and real Linux kernel FUSE lifecycle also passed under `-race`:
`TestOrdinaryStockSDKKernelAutomaticLifecycle` in 20.54s. Three final files across two stock jobs were independently verified, and four owned source objects completed soft-delete and permanent purge. This is **not** the live provider.

## Live SberDisk: failed actor, retained evidence

The fresh provider test used production CLI SHA-256
`6cdad49dc3d935e88a9a62b94ba7e02289af5955a57b9c207425e9722f162bc1`, a fresh independent namespace `/_go_sberdisk_rwtest_v146stagefair_57cc64afe9b14e1b`, a 20,000,000-byte cumulative transfer cap, a 1-MiB logical file cap and the original existing write-only staging-progress acceptance. No broad delete or permanent purge flags were set.

The earlier local preparations in `dist/staged-preflight-live-ccf116ed867e4b43` were rejected before a provider mutation because the immutable CLI was missing, then the Windows secret bind had non-private permissions, then the same one-use local work path existed. These failures were **not replayed against the cloud**.

The new `57cc64afe9b14e1b` actor reached the actual provider and performed at least two budgeted cloud-side payload attempts. Its stock/FUSE staging test stopped on a missing `manifest.json` during a concurrent local observation at approximately 21.12 seconds after the test began. The manifest was found later in the persisted state. A non-POSIX Docker Desktop Windows-host bind race is a hypothesis, **not an established root cause**; no assertion of successful completion, recovery or cleanup is made.

Retained host evidence in ignored `dist/staged-preflight-live-57cc64afe9b14e1b/ordinary-stock`:
- transfer budget reserved **131072 / 20000000 bytes**, without reset;
- **one SDK journal file**, **five queue files** and **34 remaining staged record files** at review;
- original scope, tree, files, stock evidence, and both owner logs remain for a separate read-only reconciliation;
- no provider POST from this actor was repeated and no selected source was deleted.

A fresh Linux Docker volume `go-sberdisk-staged-live-12bf2368ada94e68` was prepared for independent ext4 verification but the invocation was blocked by tool policy before any container or API run. The unused empty volume was removed. The temporarily exported credential bytes (verified identical SHA-256 to their source without exposing their content) were deleted from the Windows host. The existing original authorized runtime was not restarted or modified.

## Remaining gate

Before a new live run, perform a read-only exact provider/SDK/source/journal reconciliation of the retained failed actor. Reproduce with a new independent Linux-native persistent volume only if the environment permits and the already-issued attempt evidence stays intact. Never replay the consumed actor or turn an unconfirmed provider request into an assumed safe retry.

The staged preflight change is validated locally and against the actual SDK emulator, **not accepted on the live provider**.
