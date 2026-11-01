# v40 — bounded read-only smoke of the EXISTING live SberDisk FUSE

Date: 2026-11-01. The already running `go-sberdisk-live`
container was left in place; no changes to its configuration,
mount flags, credentials, database or cloud objects were performed.

Reproducible command (operator machine):

```powershell
.\scripts\test_v40_live_ro_fuse.ps1
```

## Directly observed

1. `findmnt` confirmed `fuse.rclone` with an explicit `ro`
   option before any remote operation.
2. Three successive `ls -A /mnt/sberdisk` commands finished
   successfully within a 30-second bound per trial. **Output
   was redirected to /dev/null inside the container**; no remote
   filenames, object counts, tokens or personal data were displayed.
3. Container cgroup `memory.events` reported `oom_kill 0`.
4. A final independent `findmnt` confirmed the mount remained
   `fuse.rclone ro`.

Output:

```text
V40_LIVE_FUSE_RO_MOUNT_OPTIONS_PASS
V40_LIVE_FUSE_READONLY_ROOT_LIST_3_PASS
V40_LIVE_FUSE_NO_OOM_KILL_PASS
V40_LIVE_FUSE_RO_UNCHANGED_PASS
```

## Honest limitations

The mounted rclone client may serve all or part of its directory
listing from local caches. These checks demonstrate the **existing
live mount is usable read-only at the time of test**, but they do
NOT establish fresh authenticated provider API connectivity, TLS
certificate correctness for a new gateway, or successful file
streaming from the future VPS. They do not measure throughput.

No synthetic upload, POST, PUT, DELETE, mount restart or VPS
deployment was attempted. Such operations are out of scope.

The next manual checkpoint is installing the prebuilt vetted
gateway on the VPS with private token/htpasswd and HTTPS proxy
secrets; this remains an explicit operator-approved step.
