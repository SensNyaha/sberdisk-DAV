# v43 — observed rename / copy / move wired into experimental rclone backend

Date: 2026-11-01. Production SberDisk FUSE remains strictly READ-ONLY.

## Implemented

`SandboxWriter.RenameFile` uses observed
`POST /files/rename/{id}` with exact `fileName` and
`autoRename=false`. `TransferFile` uses observed
`POST /files/copy` or `POST /files/move` with
`files:[{fromPath,toPath}]`, where `toPath` is the
destination DIRECTORY, and `autoRename=false`.

The rclone experimental `sberdisk_rw_test` backend now
advertises `fs.Copier` and `fs.Mover`, including:
- server-side same-name copy into another sandbox directory;
- server-side same-name move between sandbox directories;
- server-side rename within the same directory.

It deliberately refuses overwrites, moving directories or
atomic cross-directory move+rename (unsupported contract).
The normal `sberdisk` RO backend is unchanged.

## Safety

All source and destination paths must remain inside one
dedicated `/_go_sberdisk_rwtest_<unique>` sandbox.
Existing destination files are NEVER overwritten.
The source is required to be a regular file.

Before POST, the writer serializes both paths in this
process and uses private durable journal markers on both.
If a POST fails/returns unexpected status or the resulting
metadata cannot be confirmed, both names remain quarantined.
No automatic retry or deletion is attempted after an
ambiguous result. Successful source/destination verification
releases the two markers.

This is a conservative safety measure, **not** a distributed
transaction, atomic multi-file operation or proof that a
provider operation ID implies completed bytes. No protocol
for recovering unknown server-side mutations was invented.

## Results — actually executed

- Go race/unit tests: mock rename, copy, move, delete
  with exact endpoint bodies and independent metadata
  checks: PASS.
- Deliberately injected HTTP 503 on rename: exactly one
  POST, crash-persistent quarantine and blocked repeat
  rename/delete: PASS.
- rclone backend feature detection identifies Copier and
  Mover but not DirMover: PASS.
- Real `.so` loaded by matching custom rclone binary
  and `sberdisk_rw_test` registered: PASS.
- Go vet, mock tests, normal root SDK tests: PASS.
- Production read-only FUSE unchanged: confirmed.

## Real provider result — NOT EXECUTED

A separate cloud test container was created, without a token.
The attempt to transfer the existing credential from the live
RO container into the isolated test environment was blocked
by the execution security boundary. The test container had
no credential and was removed; its empty evidence volumes
were removed. **No real SberDisk rename, copy, move, upload
or delete was executed in v43.**

The provider's semantics for these operations remain
`unverified_live`. Successful mock tests MUST NOT be
represented as successful real-cloud provider operations.

## Prepared operator-only acceptance

The scripts:
- `scripts/test_v43_live_plugin_rw_manual.ps1`
- `integrations/rclone/testdata/v43_live_rw_plugin_cycle.sh`

prepare and exercise a fresh disposable Docker container with
2 CPU / 2 GiB RAM, separate volumes and direct read-only
mount of an operator-selected existing local token file.
The token is **never copied into a source/archive/temp file**.
The script accepts a fresh unique sandbox root and a
mandatory opt-in switch. It performs:
1. SDK sandbox create/upload/independent SHA256/delete.
2. Native rclone plugin mkdir, create-only 256 KiB upload.
3. Server-side rename, copy, move with readback and byte
   comparisons after each operation.
4. Delete only the synthetic test files and directories,
   after previous steps passed.

On failure it stops rather than repeating ambiguous writes,
and preserves the journal volume for inspection. The
disposable container is removed to revoke the token bind.
An empty sandbox root is intentionally left intact.

Manual invocation (never paste token contents into chat):
```powershell
.\scripts\test_v43_live_plugin_rw_manual.ps1 -TokenFile "C:\secure\sberdisk-token.json" -SandboxRoot "/_go_sberdisk_rwtest_v43nov2026unique01" -TestId "v43nov2026a1" -ApproveCloudWrites
```

PowerShell parsing and offline shell syntax both pass. The
manual script has **not** been executed on the provider.
Its run requires an operator-authorized, existing local
token file. No VPS deployment was performed.
