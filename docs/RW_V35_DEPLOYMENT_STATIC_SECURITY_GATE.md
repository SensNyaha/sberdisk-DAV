# v35 — fail-closed offline deployment readiness gate

The staged read-only SberDisk WebDAV Compose is inspected by
`python scripts/check_v35_ro_deploy.py` without starting a
container or touching credentials or remote cloud APIs.

It executes `docker compose config --format json` and rejects:
- any host port not bound to localhost;
- writable container root, privileged/root user, FUSE device,
  non-dropped Linux capabilities, or missing no-new-privileges;
- excessive/missing memory, CPU, PID limits;
- credentials passed through environment;
- any writable secret/config bind or auto-created missing secret path;
- missing strict read-only authenticated WebDAV entrypoint;
- missing strict TLS identity verification;
- linked experimental RW backend in the rclone.conf;
- Go compilation without `RUN --network=none GOPROXY=off`.

The accompanying test script also mutates 11 individual
configuration controls and verifies all unsafe variants
fail validation. Static inspection is a safety gate, NOT
proof of complete image security or host network isolation.

Acceptance:
```powershell
python scripts/check_v35_ro_deploy.py
python scripts/test_v35_ro_deploy.py
```

Results: PASS. No SberDisk login, cloud write, VPS deployment
or production FUSE remount performed.
