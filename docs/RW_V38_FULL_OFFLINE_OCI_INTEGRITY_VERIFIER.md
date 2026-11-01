# v38 — full offline integrity validation of exported RO OCI image

Date: 2026-11-01. This validation does not use Docker, cloud
credentials, SberDisk endpoints or the VPS.

## Objective

The v36 release bundle includes a 41,607,168-byte
`docker save` image tar, a SHA-256 sidecar, and a
machine-readable metadata file. A single outer SHA-256 protects
against corruption only if the checksum is trusted. v38 additionally
validates the *internal* content-addressed OCI/Docker layout.

## Verification

`scripts/verify_v38_image_export.py`:

1. Checks the exact expected archive basename.
2. Requires the v36 JSON metadata, SHA-256 sidecar, image name,
   file size and known Linux amd64 / UID:GID 65532 identity.
3. Streams the entire tar through SHA-256 and compares to BOTH
   metadata and checksum sidecar.
4. Opens tar via Python's standard library without extracting files.
5. Rejects absolute paths, parent traversal, symlinks, hardlinks,
   duplicate member names and missing control metadata.
6. Parses `index.json` and Docker `manifest.json` and checks
   the exact RO image tag.
7. Independently recomputes **every** OCI
   `blobs/sha256/<digest>` content hash.
8. Requires all referenced layers and image config digests exist.
9. Validates Docker image ID against either a verified OCI index
   descriptor digest (Docker Desktop) or image config digest
   (classic Docker), plus Linux amd64 and non-root user.

Execution:

```powershell
python scripts/verify_v38_image_export.py `
  dist/sberdisk-ro-webdav-v36-linux-amd64.tar
python scripts/test_v38_image_export.py
```

## Results

- Full 41,607,168-byte image tar passed all checks.
- SHA-256:
  `D3A9358CBB16A4864355FF036F2F78D90C332B7F4D59F736559314F77F417980`
- Exactly **13** OCI content-addressed blobs verified.
- User identity: `65532:65532`; platform Linux amd64.
- Three tests passed, including corrupt SHA sidecar rejection
  and a deliberately modified OCI blob whose external checksum
  and manifest had been recomputed to match the corruption.
  Only the independent internal blob checksum caught this latter
  tampering.

The test corruption occurs ONLY in a temporary copy of the image
tar, not in the real v36 release artifact.

## Security boundary

These checks detect accidental or inconsistent tampering.
If a malicious party changes BOTH the tar contents and trusted
manifest plus all OCI digests, this local validation cannot establish
publisher identity. Transfer the trusted checksum over an independent
authenticated channel, and consider artifact signing later.

No Docker image was imported into production, no VPS deployment
occurred, and the real cloud mount stays read-only.
