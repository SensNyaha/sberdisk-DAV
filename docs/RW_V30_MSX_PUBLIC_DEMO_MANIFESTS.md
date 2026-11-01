# v30 — safe, public-only Media Station X JSON manifests

Date: 2026-11-01. This is a **PUBLIC DEMO generator**,
not an authenticated private SberDisk media bridge.

## Official MSX contract

Media Station X expects a start-parameter JSON with a
`parameter` such as `content:https://HOST/msx/content.json`.
The referenced content JSON can supply `items`, and a playable
video item uses `action: "video:https://HOST/path/movie.mp4"`.

Official documentation:
- https://msx.benzac.de/wiki/index.php?title=Setup_Start_Parameter
- https://msx.benzac.de/wiki/index.php?title=Content_Root_Object
- https://msx.benzac.de/wiki/index.php?title=Content_Item_Object
- https://msx.benzac.de/wiki/index.php?title=Actions

## What was implemented

`integrations/rclone/cmd/sberdisk-msx-demo` is a standalone
local CLI producing `start.json` and `content.json`
from a deliberately supplied **public** HTTPS origin and one
public media URL on the same origin.

It requires:
- explicit `-public-demo-only` flag
- HTTPS only, no URL userinfo, query or fragment
- media URL on exactly the same HTTPS host as the JSON manifests
- rejects all SberDisk/Sberbank domains (private/download URLs)
- absolute, existing, private (0700) output directory
- refuses symlink output directory and refuses overwrites
- file contents are local public-only JSON, written mode 0600

Run ONLY with a public fixture:

```sh
sberdisk-msx-demo \
 -public-demo-only \
 -base-https-origin https://media.example.test \
 -public-media-url https://media.example.test/videos/public-demo.mp4 \
 -out-dir /private/msx-public-demo
```

This generates placeholders; the `example.test` hostname is
not a reachable production service. To actually use these JSON
files in MSX, the operator must publish them through a trusted
HTTPS origin under `/msx/`, add appropriate CORS response headers,
and separately make the media file available at its URL.

## Critical private-data limitation

The SberDAV read-only WebDAV gateway uses HTTP Basic auth.
MSX's JSON player video actions use ordinary HTTPS URLs;
the rclone WebDAV credentials are NOT guaranteed to be supplied
by Media Station X during playback. Therefore v26 WebDAV alone
does not establish private SberDisk playback compatibility.

Do **not** put SberDisk JWT, cookies, API session IDs, signed
download URLs or private file paths in MSX JSON, M3U, app
start parameters, or public reverse-proxy logs.

Before enabling private media, we need a separately designed,
authenticated read-only streaming gateway with controlled
access, authorization scope, HTTPS and tested range requests
that never discloses provider credentials to client devices.
This has NOT been implemented in v30.

Offline Go race tests verify schema, optional strings, HTTPS
and same-origin constraints, private/signed URL rejection and
write-once directory restrictions. No real cloud writes/reads.
