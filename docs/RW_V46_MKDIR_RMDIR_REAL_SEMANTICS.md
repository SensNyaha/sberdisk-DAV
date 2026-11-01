# v46 — fix rclone mkdir/rmdir semantics for empty directories

Date: 2026-11-02. Local tests only; production mount stays RO.

## Real operator run a3 — observed results

The operator resumed an empty SberDisk sandbox from previous
successful SDK smoke. The following passed:
- local tmpfs credential had mode 0600;
- the existing SberDisk sandbox root was listed as empty.

The custom rclone host now recognised `mkdir`, but issued
`Warning: running mkdir on a remote which can't have empty
directories does nothing` twice, then reported
`V43_LIVE_PLUGIN_MKDIR_PASS` incorrectly.
The first file upload received `sberdisk /files: HTTP 422`.
No rename, copy or move was attempted. This **does not**
constitute a verified real cloud plugin upload.

Both v43nov2026a3 evidence volumes were independently read-only
inspected: **zero files** in both journal and cache. There
is no local evidence that an upload session was started.
The earlier SDK upload/delete remains a valid separate PASS.

## Root causes (confirmed against actual rclone v1.75.2 source)

1. Experimental `backendrw.NewFs` advertised an
   `fs.Features` value without
   `CanHaveEmptyDirectories: true`. The remote does
   support empty folders and the SDK had previously created
   them on the actual provider.
2. `rclone mkdir rwlab:alpha` calls `Fs.Mkdir(ctx, "")`
   with the directory already encoded in `Fs.Root()`.
   The backend interpreted the empty `dir` argument as a
   successful no-op, so `alpha` and `beta` were NEVER
   created. This caused `/files` 422 while looking up
   the missing upload parent.
3. `rclone rmdir rwlab:alpha` similarly calls
   `Fs.Rmdir(ctx, "")`, previously wrongly rejected.

## Fix

- Advertise `CanHaveEmptyDirectories: true` only on the
  sandbox RW backend; the production RO backend is unchanged.
- `Mkdir(ctx,dir)` now always resolves `f.target(dir)`
  and calls `SandboxWriter.EnsureDirectory`.
- `EnsureDirectory` checks an existing directory and returns
  success, refuses a file at the same path, creates a missing
  in-sandbox directory, and **will not implicitly create**
  the sandbox root.
- `Rmdir(ctx,dir)` likewise resolves the current root and
  may remove an empty child folder, but never the sandbox
  root itself.
- The live acceptance now performs an independent read-only
  `lsf --dirs-only` and **must see both `alpha/` and
  `beta/` before any plugin upload**. An unsuccessful
  folder listing is a hard failure, not PASS.

## Evidence: actual offline tests

- An offline-only tagged integration test uses a mocked
  SberDisk HTTP provider and durable journal to exercise
  `Mkdir(ctx,"")` and `Rmdir(ctx,"")` for rclone-style
  nested Fs roots. Verifies correct create/delete HTTP
  calls, idempotent mkdir, and non-deletable sandbox root:
  **PASS**.
- Default SDK race tests and nested rclone backend race tests,
  `go vet`, shell syntax and custom host build: **PASS**.
- Go plugin dynamic build: **PASS**.
- The test is included in GitHub CI; no actual SberDisk
  cloud test was executed in this change.

## Next operator test

The prior a3 run could not create either empty child folder.
The next run uses a fresh TestId, same unique existing
sandbox root and `-ResumeExistingSandbox`. It first
checks the cloud root is empty. Do not reuse previous
a1/a2/a3 journal volumes or silently retry operations.

```powershell
.\scripts\test_v43_live_plugin_rw_manual.ps1 -TokenFile "D:\Users\mikhail.makarov\Desktop\Сортированные файлы\Личные озабоченности\sberdisk-v43-private\token.json" -SandboxRoot "/_go_sberdisk_rwtest_v43nov2026unique01" -TestId "v43nov2026a4" -ApproveCloudWrites -ResumeExistingSandbox
```

If anything fails after a mutation, do not repeat without
review of the durable journal and actual cloud state.
