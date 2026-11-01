# v39 — actual rootless WebDAV image, video-sized range acceptance

Date: 2026-11-01. No SberDisk credential use, VPS deployment or cloud mutation.

## Objective

Check the actual rootless release image under realistic media-player
read patterns, rather than assuming that a 29-byte fixture proves video
seek compatibility.

## Offline execution

`integrations/rclone/cmd/sberdisk-v39-stream-probe/main.go` is compiled
with the explicit `sberdisk_offline_lab` tag. It uses only local HTTP
on `127.0.0.1:8686`. The test Docker container uses
`--network none --read-only --user 65532:65532`, drops all Linux
capabilities, and has **2 CPU / 2 GiB memory** limits. The filesystem
contains exactly 8 MiB of freshly generated synthetic random video-like
bytes in tmpfs. No private paths, tokens or real videos are read.

The test uses the existing production image
`sberdisk-ro-webdav:v35-config-verified`, the same rclone WebDAV
executable staged for the VPS.

Checked all of:
- unauthenticated Range GET denied (401) and no media payload disclosed;
- authenticated HEAD reports the exact 8 MiB byte length;
- authenticated full GET matches source SHA-256;
- six individual single-byte/offset/boundary ranges return 206,
  exact Content-Range and byte-equal bodies;
- eight concurrent randomly offset seek requests verify exact bytes;
- a seek starting beyond EOF returns 416, not a silent full-file GET;
- PUT, DELETE, MKCOL, MOVE, COPY and PROPPATCH all fail;
- no destination file appears and the original 8 MiB source is unchanged.

Reproduction:

```powershell
# Compile the offline probe in the Ubuntu Go development container:
docker exec go-sberdisk-ubuntu sh -lc 'cd /project/integrations/rclone && GOPROXY=off GOSUMDB=off go build -tags sberdisk_offline_lab -o /tmp/sberdisk-v39-stream-probe ./cmd/sberdisk-v39-stream-probe'
docker cp go-sberdisk-ubuntu:/tmp/sberdisk-v39-stream-probe "$env:TEMP\sberdisk-v39-stream-probe-linux-amd64"
.\scripts\test_v39_streaming_in_image.ps1 -ProbeBinary "$env:TEMP\sberdisk-v39-stream-probe-linux-amd64" -ContainerName sberdisk-v39-stream-fresh-unique
```

Recorded result:

`V39_ACTUAL_ROOTLESS_WEBDAV_VIDEO_SHA256_RANGES_CONCURRENT_SEEKS_AND_DENY_WRITE_PASS`

`V39_PRODUCTION_IMAGE_OFFLINE_STREAMING_ACCEPTANCE_PASS`

## Boundaries

This verifies generic media HTTP byte-range behavior in actual rclone.
It does not establish whether Media Station X supplies HTTP Basic auth,
whether a particular codec is supported by a TV, or whether a remote
SberDisk connection can sustain video bitrate. The public-only MSX demo
does not authorize exposing private files.
