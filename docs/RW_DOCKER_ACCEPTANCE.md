# Experimental RW gate — isolated Ubuntu Docker FUSE

**Status 2026-10-31: offline FUSE RW PASS; real SberDisk HTTP RW NOT IMPLEMENTED.**
There is no permission to modify the user's real SberDisk personal files.

## Confirmed HTTP observations

| Operation | Method | Route | HAR success |
|---|---|---|---|
| Create folder | POST | `/files/create` | 201 |
| Rename file | POST | `/files/rename/{id}` | 200 |
| Delete | POST | `/files/delete` | 200 |
| Start upload session | POST | `/upload/multisessions` | 200 |
| Upload file bytes | POST | `/upload/file/{sessionId}` | 200 |

Base: `https://apigw.sberdisk.ru`, authorized by SberDisk
`Authorization` JWT cookie (optional `api_session` cookie observed).
Method, endpoint and status were confirmed; **request/response field
names, content types, upload session response and retry/overwrite semantics
have NOT been confirmed**. No invented request bodies or production POST
calls are permitted. `pkg/sberdisk/mutation_contract.go` stores only
method/path/success metadata, not an executable write transport.

## Isolated mockrw implementation

The module `integrations/rclone/mockrw` implements the rclone
`fs.Fs`, `fs.Object` and `fs.Mover` contracts against a **local**
scratch directory, allowing `Put/Update/Mkdir/Rmdir/Remove/Move`.
Writes use temporary files, buffered streaming, fsync, atomic local
rename, cancellation and cleanup; paths and symlinks are guarded.
It has **no HTTP code or SberDisk credentials**.

The distinct Go plugin is `integrations/rclone/plugin-mockrw`,
registered as `sberdisk_mockrw`. It is **not** imported into
`integrations/rclone/plugin`, which remains the real read-only backend.
To instantiate mockrw, both gates must hold:

- `SBERDISK_OFFLINE_RW_TEST=1`
- `root_dir` is a local existing directory under
  `/tmp/sberdisk-mock-rw` (no symlink escape).

Otherwise initialization fails closed.

## Actual Docker acceptance performed

Container `go-sberdisk-rw-test`, image
`go-sberdisk-ubuntu-test:24.04`:

- `--network none` — **no network route to SberDisk**.
- `--cpus 2 --memory 2g --memory-swap 2g`;
  cgroup `cpu.max=200000 100000`,
  `memory.max=2147483648`, `memory.swap.max=0`.
- No `/run/sberdisk/token.json`; no Sber ID state.
- Plugin `/opt/sberdisk-mockrw-v2/librcloneplugin_backend_mockrw.so`
  loads only `sberdisk_mockrw`, not `sberdisk`.
- FUSE mount: `/mnt/sberdisk-mock-rw`,
  `fuse.rclone` with RW options
  `--vfs-cache-mode=writes --vfs-write-back=0s`.
- Go race tests: PASS. Plugin registration and offline gate: PASS.

Run via:
```powershell
docker exec go-sberdisk-rw-test findmnt -T /mnt/sberdisk-mock-rw
docker exec go-sberdisk-rw-test bash /tmp/mockrw-probe.sh
```

The stored probe (in repository at
`integrations/rclone/testdata/mockrw/probe.sh`) checked:

1. Nested `mkdir`, `create`, read-back: PASS
2. Rename, overwrite and content verification: PASS
3. Non-empty directory deletion rejected: PASS
4. 32 MiB single-file write/read: PASS
5. Four simultaneous 8 MiB file writes: PASS
6. Compare FUSE bytes against backing-store bytes: PASS
7. Delete files, remove directories and verify backing-store cleanup: PASS

Additionally, an 8 MiB **random** binary file was created, copied
via FUSE and verified in the backing directory. The FUSE mount was
unmounted and remounted using the isolated v2 plugin; exact content
comparison after remount and deletion both passed.
`memory.events`: oom=0, oom_kill=0, max=0.
Docker RSS observed after the acceptance run: about 122.5 MiB.
Tests are deterministic except generated random fixture contents;
no real cloud files are read or written by this container.

## How to capture remaining HTTP payload contracts safely

On the trusted Windows PC with an existing HAR containing the
**user's own test-only** create/upload/rename/delete actions:

```powershell
python .\scripts\extract_write_har_schema.py "C:\private\sberdisk-write.har" --out "$env:TEMP\sberdisk-write-schema.json"
```

The redactor keeps only POST route **templates**, status, request MIME
and field names/types of JSON or form parameters, and response field types.
It discards URLs with IDs, queries, all headers, cookies, raw binary,
all request and response **values**, OIDC state and personal filenames.
Review its output before sharing. Never share or commit the original
HAR. Tests in `scripts/test_extract_write_har_schema.py` assert that
synthetic JWT, names and other secret values are not emitted.

Next engineering gates after obtaining **verified** write shapes:
implement SDK upload sessions plus create/rename/delete; wire to the
real rclone backend behind a separate explicit RW switch; add failure
and conflict handling on a local HTTP mock; then run real RW in
**a disposable empty cloud test directory only**, still inside Docker
with 2 vCPU/2 GiB. The VPS remains out of scope until all gates pass.

## Additional observed HAR mutation contracts

A second local HAR contained five successful (HTTP 200)
`apigw.sberdisk.ru` POST mutations:

- 1 × rename: JSON `fileName:string`, `autoRename:boolean`.
- 2 × move: JSON `files:[{fromPath:string,toPath:string}]`,
  `autoRename:boolean`.
- 1 × copy: same JSON as move.
- 1 × delete: JSON `fileIds:string[]`, not JSON numbers.

Response for each: `operationId:string` and
`payload.message:string`. A receipt does **not** establish completion:
read-after-write and object-list convergence still need verification.

`pkg/sberdisk/mutation_observed.go` implements validated builders
and a deliberately loopback-restricted, explicitly opted-in
single-shot HTTP fixture executor. It is not callable against real
`apigw.sberdisk.ru` and is not used by production rclone.

The raw browser HAR contains private file listings and is not in
this repository. Sanitized field-only summary:
`docs/perf/sberdisk-observed-write-schema-redacted.json`.
No evidence of `/files/create` or upload session calls appeared
in this additional HAR. Therefore **real cloud RW remains blocked**.
