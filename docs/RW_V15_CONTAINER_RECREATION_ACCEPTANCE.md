# Experimental SberDisk RW v15 — Docker volume recreation acceptance

Date: 2026-10-31. **Actual Docker container deletion and recreation
tested offline.** No SberDisk credentials, real cloud calls, FUSE mount,
VPS access or production backend modifications.

## Why this matters

A container's writable `overlayfs` survives a process restart but
can be destroyed when the Docker container is replaced. For an
unofficial SberDisk upload API, losing a pending upload journal could
allow the VFS retry mechanism to start a second upload session.
The journal and the VFS writeback cache therefore need durable,
separate volumes outside the container's overlay layer.

## Environment and repeatable automation

Source: `scripts/test_v15_docker_recreate.ps1`.
Test binary: `go test -c -o /tmp/sberdisk-v15-sdk-tests
./pkg/sberdisk` with `GOPROXY=off GOSUMDB=off`, built in the
existing Ubuntu Go container. Test entrypoint:
`TestSandboxDockerVolumeRecreation`, enabled only when
`SBERDISK_V15_VOLUME_ACCEPTANCE=offline-only`.

The Windows Docker Desktop host used image
`go-sberdisk-ubuntu-test:24.04`. The script creates two unique
Docker named volumes:
- `sberdisk-v15-20261031-recreate-a1-journal`
- `sberdisk-v15-20261031-recreate-a1-vfs-cache`

Each test container uses `--network none --cpus 2 --memory 2g
--memory-swap 2g` and ONLY these two volumes. Test binary is copied
to the container without adding any JWT, source tree, FUSE device,
or SberDisk network access. The script refuses to reuse an existing
volume or container name, to protect any prior quarantine markers.

## Actual run: three separate containers

**Container 1 (prepare):** wrote a journal v2 marker for a
synthetic 1 MiB path with expected size, timestamp and source
SHA-256, and wrote exactly 1 MiB of deterministic non-secret
fixture data to the separate VFS-cache volume. The fixture
was fsynced; both volumes used private permissions.
Output: `V15_PREPARE_1MIB_MARKER_AND_VOLUME_FIXTURE_PASS`.
The container was then deleted with `docker rm`.

**Container 2 (verify):** newly created with the SAME two volumes,
read the marker's schema, timestamp, byte size and SHA-256;
verified that the cached fixture has the exact 1 MiB and SHA-256;
created a fresh SDK writer pointed ONLY at a local mock; and
attempted an upload to the pending path. The upload was rejected
before source consumption or HTTP requests, with
`NETWORK_REQUESTS=0`. Marker remained intact.
Output: `V15_VERIFY_AFTER_CONTAINER_DELETE_RECREATE_PASS`.
This container was also deleted.

**Container 3 (audit):** a third offline container independently
ran `sberdisk-rwpreflight` against the same two mounted volumes.
It found the expected `pendingUploads: 1`. Both volume filesystems
passed the ephemeral-filesystem rejection gate.
Output: `V15_HOST_VOLUME_PREFLIGHT_AFTER_RECREATE_PASS`.
This container was deleted. The two named volumes are retained
for subsequent operator inspection, not cleaned automatically.

## Repeat safely

Compile the offline test binary in the Ubuntu build container:

```sh
cd /project
GOPROXY=off GOSUMDB=off go test -c \
  -o /tmp/sberdisk-v15-sdk-tests ./pkg/sberdisk
```

Copy it to a Windows host temporary file with `docker cp` and run:

```powershell
.\scripts\test_v15_docker_recreate.ps1 `
  -BinaryHostPath "$env:TEMP\go-sberdisk-v15-sdk-tests-linux-amd64" `
  -Prefix "sberdisk-v15-NEW-UNIQUE-PREFIX"
```

Never reuse previous volumes; test scripts intentionally do not
remove persistent journal markers or volumes after success.

## Important limitations

- The 1 MiB fixture is **not a real rclone VFS writeback queue**.
  No actual rclone FUSE mount/remount or VFS retry was performed.
  The environment blocked the earlier attempted RW FUSE mount.
- No real cloud write, intentional cloud upload-session interruption,
  server-side expiry/abort check, or live readback occurred.
- Retained Docker named volumes prove persistence on this host
  across container replacement, NOT persistence after power loss.
- Cloud-side exactly-once semantics and safe automatic quarantine
  resolution are still unverified. Pending paths stay blocked.
- Existing-object overwrite, POSIX in-place writes and database
  storage through WebDAV/rclone are not production-supported.
- Production `/mnt/sberdisk` remained read-only; VPS untouched.
- v15 clarifies preflight JSON field names:
  `journalFilesystemAllowed` / `vfsCacheFilesystemAllowed`.
  These only indicate that a known ephemeral filesystem was not
  detected; they do **not** by themselves prove durability.
