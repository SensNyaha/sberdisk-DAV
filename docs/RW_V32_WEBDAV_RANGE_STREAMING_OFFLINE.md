# v32 — authenticated HTTP Range 206 in the actual rootless RO WebDAV image

Date: 2026-11-01. Verified offline; no SberDisk traffic.

The existing build-tag-gated `sberdisk-v26-webdav-probe` was
extended with two media-player-relevant checks:

- Authenticated `Range: bytes=4-10` GET for a fixed local text
  fixture returns HTTP **206 Partial Content**, exact
  `Content-Range: bytes 4-10/29`, exact `offline` bytes.
- Authenticated `HEAD` returns HTTP **200** and the file size.

The probe still confirms anonymous GET 401, authenticated GET 200,
WebDAV PROPFIND 207, denied PUT/DELETE, and unchanged backing data.

The compiled probe was mounted read-only into the **actual
production image**, running nonroot UID 65532, network disabled,
read-only filesystem and all capabilities dropped:

```text
V32_WEBDAV_AUTHENTICATED_RANGE_206_AND_HEAD_PASS
V26_REAL_RCLONE_WEBDAV_AUTH_GET_PROPFIND_AND_DENY_WRITE_PASS
V29_ACTUAL_PRODUCTION_IMAGE_READONLY_DAV_PASS
V29_ACTUAL_PRODUCTION_ROOTLESS_WEBDAV_OFFLINE_ACCEPTANCE_PASS
```

The successful run used an isolated test-only container
`sberdisk-v29-roimage-a4` and removed it after completion.

**Scope:** rclone's HTTP Range logic using the local filesystem
backend works under the final security constraints. This does
not prove all SberDisk files support seeks, that Media Station X
supplies Basic auth on media requests, or that HTTPS proxy/CORS
has been deployed. Private media streaming still requires
a carefully controlled separate MSX gateway.
