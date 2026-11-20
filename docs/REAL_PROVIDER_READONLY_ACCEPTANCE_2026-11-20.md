# Authenticated real SberDisk API GET smoke — 2026-11-20

## Live acceptance

This check used the **real** production SDK client against `https://apigw.sberdisk.ru` with server TLS verification enabled. A protected, existing Windows credential file was passed to the pinned native SDK CLI by **path**, not token value. The token was neither copied into the repository nor printed.

The read-only probe returned:
- `GET /profile`: **HTTP 200 authorized**, CLI exit 0.
- `GET /files` with `parent=/_go_sberdisk_rwtest_v146stagefair_57cc64afe9b14e1b`, `page=1`, `cnt=1`: **PASS**, `Page 1/1; total 1`.
- Native CLI SHA-256: `cf66a37aee53c33a0881e85f50dc1d712f65fe0da211bf21d16dd2537ed5b469`.
- Read-only helper guards: incorrect scope refused; unexpected CLI digest refused **before** network access.
- No provider POST, PUT, upload, DELETE, trash action or content download; returned entry names/IDs were not logged.

Repeat from the repository root on the authorized Windows host:

```powershell
.\scripts\test_real_api_ro_scoped.ps1 -Scope '/_go_sberdisk_rwtest_v146stagefair_57cc64afe9b14e1b'
```

The helper requires the pinned local SDK binary and private local token already present. It prints only a pass/fail summary and limited page metadata. The historical uncertain uploads and the old live actor's journal/transfer ledger are **not** reconciled solely by this directory listing. This smoke confirms authenticated metadata GET access, **not** successful new cloud writes, object SHA-256, torrent completion or permission to replay an unresolved mutation.

Any new write acceptance should have a freshly named disposable scope, an independent durable request ledger and a bounded payload; reconcile every uncertain POST before retry or cleanup.
