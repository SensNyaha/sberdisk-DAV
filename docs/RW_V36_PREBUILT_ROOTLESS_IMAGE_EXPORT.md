# v36 — prebuilt rootless read-only WebDAV image for a small VPS

Date: 2026-11-01. **No VPS deployment** and no SberDisk API
requests or cloud modifications.

## Why ship a prebuilt image

The intended VPS has only two CPU cores and 2 GiB of RAM.
Running the full Go+rclone module build on the VPS would
unnecessarily consume CPU, memory and disk. The build is
therefore performed on the already validated Windows
Docker Desktop Linux builder, once, using the v34 cached
public module download layer and an explicitly network-free
Go compile RUN.

The result is a Linux amd64 image running as **UID/GID 65532**,
containing:
- native strictly read-only rclone SberDisk WebDAV backend,
- GET-only SberDisk healthcheck,
- pinned configuration/private-file fail-closed validator,
- CA trust bundle and fixed entrypoint.

No experimental RW SberDisk backend is linked in the gateway
binary; no secret file is copied into the image.
The existing production RO FUSE mount is independent.

## Archive creation (offline)

```powershell
.\scripts\export_v36_ro_gateway.ps1 `
  -Image 'sberdisk-ro-webdav:v35-config-verified' `
  -ArchiveName 'sberdisk-ro-webdav-v36-linux-amd64.tar'
```

The exporter:
1. Rejects unsafe image tags, unsupported architectures and root UID.
2. Runs a real immutable, rootless image with `--network none`
   to verify the three RO executables and CA bundle exist and
   NO secret files are present inside the runtime filesystem.
3. Serializes the image with `docker save` to `dist/`;
   never overwrites an existing tar or manifest.
4. Computes SHA-256, size, exact source Git commit and image ID;
   writes a machine-readable `.manifest.json` sidecar.
5. Does not push to a registry, upload to the VPS, start the
   service, access the user's JWT or mutate cloud data.
6. Requires a clean Git source tree before declaring success.

## Future operator-only VPS workflow (not executed)

After explicit separate approval for VPS deployment:

```sh
sha256sum -c sberdisk-ro-webdav-v36-linux-amd64.tar.sha256
docker load -i sberdisk-ro-webdav-v36-linux-amd64.tar
```

The exporter supplies a `.sha256` sidecar; compare it with the
manifest SHA-256 and verify it came from a trusted channel before
running `sha256sum -c`. The manifest records the Git revision at
EXPORT time, not an independently attested compilation provenance.
Then review `deploy/ro-webdav/compose.yaml` and mount only
operator-supplied private token/htpasswd as group 65532,
mode 0640. Ensure a valid HTTPS reverse proxy and do not
publish the container's HTTP Basic authentication listener.

**No automatic VPS deployment, cloud mutation or trial upload**
is part of v36. A production deployment will still require
authorization and successful live, strictly READ-ONLY GET checks.

## Limitations

This is a transferable image artifact, NOT a signed software
supply chain. SHA-256 detects changed bytes only when the
checksum is independently trusted. The image must be transferred
and verified over an authenticated trusted channel. The
Docker Compose file currently describes a `build:` action;
for deployment using a prebuilt image it must be explicitly
pinned to the exported image tag and digest after verification.
Never silently rebuild this image on the low-memory VPS.
