# v45 — enable missing rclone verbs; resume an empty existing sandbox

Date: 2026-11-02.

## Operator evidence

The operator ran the v43 isolated live acceptance a second time:

- `V43_TMPFS_TOKEN_0600_PASS`
- `SANDBOX_FOLDER_CREATED`
- `TEST_SUBFOLDER_CREATED`
- `BINARY_UPLOAD_OK`
- `BINARY_SHA256_READBACK_OK`
- `TEST_ARTIFACTS_CLEANED`
- `SBERDISK_CLOUD_SANDBOX_RW_SMOKE_PASS`
- `V43_LIVE_SANDBOX_SDK_UPLOAD_AND_DELETE_PASS`

The **very next step** failed with `unknown command "mkdir" for "rclone"`.
No test action had reached the experimental rclone plugin. The error was
due to a deliberate minimal custom rclone host omitting the packages
that register `mkdir`, `moveto` and `rmdir`, not an SberDisk API failure.

Both evidence volumes from the a2 run were inspected read-only, with
zero files found. The existing production `/mnt/sberdisk` remained
`fuse.rclone ro`.

## Fix

Import `github.com/rclone/rclone/cmd/mkdir`,
`github.com/rclone/rclone/cmd/moveto`, and
`github.com/rclone/rclone/cmd/rmdir` in the **custom host executable**
`integrations/rclone/cmd/rclone-host/main.go`.

A new offline gate
`integrations/rclone/testdata/v45_rclone_host_commands.sh` runs
the newly compiled real executable's `--help` and requires that all
seven commands used by the end-to-end script be registered:
`config copyto deletefile lsf mkdir moveto rmdir`.
CI now builds this exact host and runs the gate. This prevents another
silent omission of a necessary CLI command.

The cloud script now supports an explicit
`SBERDISK_V43_RESUME_EXISTING_SANDBOX=YES` mode. In that mode it:
- requires a fresh, private journal with zero pending entries;
- performs a read-only listing of the existing sandbox root;
- refuses to proceed if the directory has any files/subdirectories;
- **does not repeat** the already successful SDK cloud upload test;
- starts directly with the rclone plugin mkdir/upload/rename/copy/move/delete test.

Without this flag, the original sandbox-creation and SDK test remain.
The PowerShell launcher surfaces the flag as `-ResumeExistingSandbox`.
It always requires `-ApproveCloudWrites` and a fresh `-TestId`.

## Actual offline test result

The custom host built offline with pinned Go/rclone dependencies.
The gate returned:

```text
V45_RCLONE_HOST_ALL_LIVE_CYCLE_VERBS_REGISTERED_PASS
```

This confirms command registration, not yet successful real cloud
copy/rename/move. The next real provider acceptance is an explicitly
operator-run action with a local token file (never uploaded to chat).

## Exact operator command after a2 (no fresh SDK re-upload)

```powershell
.\scripts\test_v43_live_plugin_rw_manual.ps1 -TokenFile "D:\Users\mikhail.makarov\Desktop\Сортированные файлы\Личные озабоченности\sberdisk-v43-private\token.json" -SandboxRoot "/_go_sberdisk_rwtest_v43nov2026unique01" -TestId "v43nov2026a3" -ApproveCloudWrites -ResumeExistingSandbox
```

Do **not** run this command with the previous a1/a2 TestIds.
If an operation errors after any POST, do not blindly repeat the
procedure: preserve the evidence volumes for inspection. The flags
allow write/delete operations only inside the supplied unique test
sandbox, and the production RO container is not modified.
