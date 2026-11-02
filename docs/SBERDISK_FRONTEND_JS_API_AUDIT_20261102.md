# Frontend JavaScript API audit — public, unauthenticated snapshot

Date: 2026-11-02. This is a **static frontend call-site inventory**, not a claim that
the server permits or correctly handles each method and its parameters.

## Collection

- Source: `https://files.sberdisk.ru/` (public HTML, public JS).
- Downloaded 16 same-origin public JS files including runtime environment, ~2,035,947 bytes
  of JS total. No HTTP cookies, JWT, HAR, account data or write requests were used.
- The main webpack application file on this snapshot is
  `/js/main.6ed4179cf3027e1fb149.bundle.js`.
- The bundled JS SDK is `/js/js-sdk.315565f0ee46129c93c3.bundle.js`.
- Frontend runtime explicitly sets `API_SERVICE_URL=https://apigw.sberdisk.ru`,
  `API_UPLOAD_SERVICE_URL=https://upload.sberdisk.ru` and
  `API_SOCKET_URL=wss://centrifugo.sberdisk.ru/connection/websocket`.
- No `sourceMappingURL` references were present in the downloaded scripts.
- Scanner matched 82 broad path candidates (some refer to static icons or unrelated libraries)
  and **69 exact-looking method+path pairs** through direct
  `Kp.getRequest/postRequest/deleteRequest/putRequest` references in the main bundle.
  HTTP methods and route path strings below are directly observed client call sites.
- Source JS and summary stay in the local system TEMP scratch directory;
  neither code nor output contains an Authorization JWT or user cloud files.

## API call sites found in main bundle

| Method | Frontend route template |
|---|---|
| `DELETE` | `/share/link/${e}` |
| `DELETE` | `/share/links` |
| `GET` | `/auth/email/verification` |
| `GET` | `/auth/login` |
| `GET` | `/auth/sberIdInfo` |
| `GET` | `/captcha/api` |
| `GET` | `/feature-check` |
| `GET` | `/files` |
| `GET` | `/files/favorite` |
| `GET` | `/files/gallery` |
| `GET` | `/files/recent` |
| `GET` | `/files/share` |
| `GET` | `/notifications` |
| `GET` | `/notifications/${e}` |
| `GET` | `/profile` |
| `GET` | `/protected-folder/reset-password/${e}` |
| `GET` | `/pub/v1/elk/init` |
| `GET` | `/quote` |
| `GET` | `/search` |
| `GET` | `/share/link/${e}` |
| `GET` | `/share/link/view` |
| `GET` | `/share/list/${e}` |
| `GET` | `/socket/connection-token` |
| `GET` | `/socket/private-token` |
| `GET` | `/subscriptions` |
| `GET` | `/subscriptions/history` |
| `GET` | `/tariffs` |
| `GET` | `/v1/collections` |
| `POST` | `/ai-feature/prompt` |
| `POST` | `/archive/get-link` |
| `POST` | `/auth/login/password` |
| `POST` | `/auth/logout` |
| `POST` | `/auth/password/change` |
| `POST` | `/auth/password/reset` |
| `POST` | `/auth/password/restore` |
| `POST` | `/auth/self-logout` |
| `POST` | `/avatar` |
| `POST` | `/custom-analytics` |
| `POST` | `/files/copy` |
| `POST` | `/files/create` |
| `POST` | `/files/delete` |
| `POST` | `/files/favorite` |
| `POST` | `/files/move` |
| `POST` | `/files/rename/${e}` |
| `POST` | `/payment/sberpay/web` |
| `POST` | `/payment/sberpay/web/status` |
| `POST` | `/profile` |
| `POST` | `/profile/current_email/check_verification_code` |
| `POST` | `/profile/current_email/send_verification_code` |
| `POST` | `/profile/email/verify/${e}` |
| `POST` | `/promotions/promocode` |
| `POST` | `/protected-folder/auth` |
| `POST` | `/protected-folder/check-folder` |
| `POST` | `/protected-folder/create` |
| `POST` | `/protected-folder/remove` |
| `POST` | `/protected-folder/request-reset-password` |
| `POST` | `/protected-folder/reset-password/${e.token}` |
| `POST` | `/register/token/verify` |
| `POST` | `/share/link/check-password/${e}` |
| `POST` | `/share/link/copy` |
| `POST` | `/share/link/create/${e}` |
| `POST` | `/share/settings/${t}` |
| `POST` | `/subscriptions/subscription/cancel/${e}` |
| `POST` | `/trash/delete` |
| `POST` | `/trash/files/delete` |
| `POST` | `/trash/restore` |
| `POST` | `/upload/multisessions` |
| `POST` | `/upload/session` |
| `PUT` | `/feature` |

Additional direct, non-`Kp` frontend call site:

- `POST https://upload.sberdisk.ru/upload/file/{sessionId}` using `XMLHttpRequest`,
  `withCredentials=true`, `FormData` with `file` and `path`, upload progress,
  a 72,000,000-millisecond timeout, and client-side status handling.
  No live provider requests have been executed.

## Selected argument bodies, as constructed in the frontend

| Method/route | Client-generated request shape |
|---|---|
| `POST /files/create` | `{filePath, fileName, autoRename:false}` |
| `POST /files/copy` | `{files, autoRename:true}` (default in this wrapper) |
| `POST /files/move` | `{files, autoRename:false}` (default in this wrapper) |
| `POST /files/rename/{fileId}` | `{fileName, autoRename:false}` |
| `POST /files/delete` | `{fileIds}` |
| `POST /files/favorite` | `{fileIds,isFavorite}` |
| `POST /trash/files/delete` | `{fileIds}` |
| `POST /trash/restore` | `{fileIds}` |
| `POST /upload/session` | `{autoRename:true,category:"Autoload",createsFolders:true,filePath,fileType,size}` |
| `POST /upload/multisessions` | `{files:[{id,autoRename:true,category:"Autoload",createsFolders:true,filePath,fileType,size}]}` |
| `POST /share/link/copy` | `{token,files}` |
| `POST /share/link/check-password/{hash}` | `{linkCode}` |
| `POST /share/settings/{id}` | `{expiredAt,id,link_type:mode,mode,linkCode}` |

GET examples and observed query defaults:
- `GET /files/favorite`: `cnt=20,page=1` and optional `sort,direction`.
- `GET /files/gallery`: `cnt=20,page=1` and optional `sort,direction`.
- `GET /files/recent`: `cnt=20,page=1`.
- `GET /files/share`: `cnt=50,page=1` and optional `sort,direction`.
- `GET /search`: `cnt=20,page=1,searchRequest`.
- `GET /share/link/view`: `count=20,page=1,token` and optional
  `path,sort,direction`.

Other observed routes that are not necessarily covered by the 69-method regex:
- `/file/preview/{fileId}/{widthOrType}/{heightOrOther}` and
  `/file/poster/{fileId}`, with an optional `?v=` version suffix.
- `/upload/file/{sessionId}` as noted above.
- `/auth/oidc/sbid`, `/api/oidc/reset` and others detected by
  broad literal search but not yet classified to a request method.

## What is NOT established

- Backend acceptance, schema validation, error responses, transaction safety,
  upload limits, resumability or session retention by static code alone.
- Whether a backend offers **server-side compose/append** or immutable
  incremental objects: the client does not show evidence of one here,
  but absence from the frontend cannot prove the backend lacks the capability.
- Whether the backend can accept >100 MB uploads (the current
  pre-existing project cloud traffic policy is <=100 MB).
- A complete set of APIs: dynamically constructed URLs, lazy-loaded bundles,
  mobile-only operations, non-frontend methods and server-internal endpoints
  may not appear in these 69 matches.
- Production writable FUSE or cloud-side torrent-piece compaction.

## Next safe verification

Use a user-owned authorized local browser session or existing secured
`token.json` **without printing or uploading the JWT**. Limit active
probing to known read-only GET/HEAD requests; capture redacted status, response
shapes, pagination, quotas and error codes. Do not execute write, rename,
delete, copy, share or session-creation POSTs without explicit disposable
sandbox approval. A valid JWT alone may not reproduce browser-session
cookies, CSRF or origin-dependent behaviors.
