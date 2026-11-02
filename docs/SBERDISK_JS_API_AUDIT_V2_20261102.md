# SberDisk JavaScript audit v2 — upload semantics and live read-only API shapes

Date: 2026-11-02. Extends `SBERDISK_FRONTEND_JS_API_AUDIT_20261102.md`.

## Evidence and scope

The same 16 publicly served scripts collected from
`https://files.sberdisk.ru/` (~2,035,947 bytes) were inspected again.
No browser or application JS was executed against an authenticated
session. Static findings are explicitly separate from the six
user-authorized **read-only** GET calls below.

The local token was read only by a short script on the authorized
computer and transferred as an Authorization cookie directly to
`https://apigw.sberdisk.ru` over verified TLS. The token was supplied
to curl on stdin rather than in command arguments, the process
environment or a file. Redirects were disabled and response bodies
were inspected in memory; only HTTP statuses and JSON FIELD NAMES
were printed. No personal filenames, quota values, tokens, account
identifiers, signed URLs or raw responses were retained.

## JS HTTP-call inventory correction

A deeper scan of the public main bundle found **74 direct
`Kp.*Request` call sites**, of which 69 have statically recoverable
`METHOD /path` templates and five have dynamically provided URLs.
Additional non-wrapper calls include:

- `POST /upload/file/{sessionId}` using XMLHttpRequest.
- `POST /support` using browser fetch with a form field called
  `data` (JSON) and repeated `file[]` attachments.
- A `HEAD` request to a dynamically computed Sber-ID resource,
  used for connectivity/auth state probing.

The 69-call catalog is a route set seen in the frontend, not the
universe of server endpoints. Some paths are authentication,
payments or unrelated to the SberDisk filesystem. Neither complete
API specifications nor supported server-side options can be deduced
from frontend literals alone.

## File-upload contract observed in JavaScript (static evidence)

1. `POST https://upload.sberdisk.ru/upload/session`:
   `{autoRename:true,category:"Autoload",createsFolders:true,
   filePath,fileType,size}`.
2. Alternative multi-file preparation:
   `POST https://upload.sberdisk.ru/upload/multisessions` with
   `{files:[{id,autoRename:true,category:"Autoload",createsFolders:true,
   filePath,fileType,size}]}`.
3. The client extracts `sessionId` and `fileId` for each file.
4. `POST https://upload.sberdisk.ru/upload/file/{sessionId}` uses
   `XMLHttpRequest`, `withCredentials=true`, a `FormData` body with
   `file` and `path`, progress handlers, and a 72,000,000 ms timeout.
   Its File-to-Blob helper builds `new Blob([file], {type: MIME})`:
   this is the entire selected browser File, not a piece slice.
5. The frontend checks `file.size > 1048576e4` and rejects a larger
   file before creating a session: 10,485,760,000 bytes (~9.77 GiB).
   This is **a browser CLIENT limit**, not a proven provider-side cap.

No `Content-Range`, `partNumber`, `chunkSize`, direct file slicing
or server-side `compose/append` operation was identified in the main
bundle's uploader path. A `multisessions` request prepares multiple
files; it is **not** evidence of combining their contents.

## Real authenticated GET tests (no mutations)

The frontend configures HTTP headers:
`Language: ru`, `Platform: web`,
`Origin: https://files.sberdisk.ru`,
`Referer: https://files.sberdisk.ru/`; TimeZone is also sent by
the frontend. Initial minimal requests returned
`422 InvalidLanguage (4001005)`; with Language but without Origin,
`422 InvalidHeaderOrigin (4001000)`. Sending the expected
browser headers allowed the following requests to pass using the
existing authorization cookie:

| HTTP | Query tested | Status | JSON structure |
|---|---|---|---|
| GET /quote | none | 200 | `all,used,categories,label` |
| GET /files | `cnt=1,page=1,parent=/` | 200 | `data,links,meta` |
| GET /files/favorite | `cnt=1,page=1` | 200 | `data,links,meta` |
| GET /files/recent | `cnt=1,page=1` | 200 | `data,links,meta` |
| GET /files/gallery | `cnt=1,page=1` | 200 | `data,links,meta` |
| GET /files/share | `cnt=1,page=1` | 200 | `data,links,meta` |

Observed **keys only** in `/quote`:
- `all` and `used`: `bytes,size`
- `categories`: `audio,document,image,other,trash,video`

Observed `/files` pagination and links:
- `meta`: `current_page,from,last_page,links,path,per_page,to,total`
- `links`: `first,last,next,prev`.

Observed field names of one file/directory object (also seen in
recent/gallery/shared responses):
`bytes,createdAt,downloadUrl,downloadsAmount,ext,filePath,groups,id,
isAppCategory,isEditable,isFolder,isPasswordProtected,isPrint,
lastChangeAt,lastChangeAuthor,location,mimeType,name,preview,size,
systemType,type,uploadAt`.
These field names do not establish their possible values or full
validation rules.

The existing Go SDK in `pkg/sberdisk/operations.go` already sends
`Origin`, `Referer`, `platform` and `language` on GETs. No
SDK header patch was necessary. The token file contains the
Authorization credential; the successful GET calls did not require
an `api_session` cookie in this particular session.

## Consequences for go-sberdisk-DAV

- Authorized read access is working on the real provider with the
  available local Authorization cookie; no need to copy it to chat.
- The browser upload flow is whole-file-per-session, so the ordinary
  frontend does not solve cloud-backed random positional writes
  for an unchanged torrent client.
- For a final object larger than the browser's limit, using the SDK
  instead of browser JS does NOT itself prove the provider permits
  the object; a controlled provider cap test is still required.
- No evidence of a remote server-side compose API in this snapshot.
  Not finding one does not prove that no unexposed API exists.
- A chunk-aware filesystem/write layer or alternative upload
  composition remains unimplemented. Production FUSE remains RO.

## Reproducibility and safety

- `scripts/audit_sberdisk_frontend_readonly.py`: public, no token.
- `scripts/audit_sberdisk_frontend_routes_detail.py`: local JS call-site
  inspection, no token.
- `scripts/audit_sberdisk_js_callsite_catalog.py`: extracts direct
  method/route, body and query expressions from the downloaded bundle.
- `scripts/audit_sberdisk_live_readonly_shapes.py`: active, fixed-host,
  fixed-allowlist GETs ONLY; needs `SBERDISK_AUDIT_TOKEN_FILE` set
  locally to the existing token.json. Prints shape and status only.
  Do not run against third-party accounts.

No POST/PUT/PATCH/DELETE was sent to the provider. No arbitrary URL
from JS, download URL, share URL, or third-party host was contacted
using account cookies. All larger-file, upload, rename, delete,
compaction and resumability verification remains outstanding.
