# v122 — read-only observation of the current public upload client

Date: 2026-11-16. This observation informs replacement design; it is not
acceptance of a server-side overwrite API or rclone Update.

The public app returned HTTP 403 to a non-browser request. A bounded native
Chrome test using the existing dedicated profile then navigated normally
with TLS validation and the Chromium sandbox enabled. It saved **only
public same-origin .js assets**, fetched with credentials omitted and
redirects rejected. No API response, page text/file listing, cookie, HTTP
header or SSO URL was exported. Raw upstream assets stay in the private
Windows store outside Git and release artifacts.

```text
V122_PUBLIC_JS_ASSETS_ONLY_PASS files=17 bytes=2042623
--- PASS: TestV122ReadOnlyPublicBrowserAssets (7.07s)
```

The captured main bundle was
`https://files.sberdisk.ru/js/main.0796168e14ae768a0edf.bundle.js`, SHA-256
`5329d3c57221eb0a4a7126c60fe188a4bec7aa8d7f165e421e060241d9797a7e`.
Its single-session and multisession upload functions set autoRename=true,
category=Autoload and createsFolders=true, with file path, MIME and size.
The multisession request includes the existing client correlation id.
This agrees with the earlier redacted HAR's create/auto-rename flow. The
SDK's create-only false setting remains a separately tested exact-name policy.

No dedicated replacement flag/flow was identified in the 17 captured
resources. This does **not** establish absence from the provider or from
unloaded app code. The source also references `/upload/session`; its actual
request/response behavior was not exercised, so no new route is enabled.
Only already-observed upload/rename/move operations may be used for the
next client-managed replacement design.

The pinned rclone interface requires updating an object's content, but
does not promise a provider-level atomic overwrite:
[rclone v1.75.2 fs/types.go](https://github.com/rclone/rclone/blob/v1.75.2/fs/types.go).
A possible staged upload + backup rename + publication rename therefore
needs its own durable transaction/recovery rules and explicit non-atomic
semantics before enabling experimental Object.Update. A lost mutation
response must preserve all involved names and never automatically retry.

No cloud file was created, changed or deleted in v122. The preceding real
RW acceptance remains [v121](RW_V121_BATCH_PUBLICATION.md). Full v1 and
ordinary rclone RW are still incomplete.
