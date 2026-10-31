# v24 — auditable SberDisk upload-session contract evidence

Date: 2026-11-01. Offline static inventory; no credentials or cloud traffic.

## Verified from SberDisk HAR-derived REDACTED schemas

The only recorded upload/session endpoints are:
- `POST https://upload.sberdisk.ru/upload/multisessions` (session creation)
- `POST https://upload.sberdisk.ru/upload/file/{sessionId}` (multipart upload)
- `GET https://download.sberdisk.ru/download/file/{id}` (download)

All three have previously observed successful HTTP 200 responses.
Five other observed mutation routes use `apigw.sberdisk.ru`.
The source files are:
`docs/perf/sberdisk-upload-schema-redacted.json` and
`docs/perf/sberdisk-observed-write-schema-redacted.json`.
They contain field TYPES and redacted path templates, not tokens,
individual session IDs, filenames, cookies or file contents.

## Not established

No supplied HAR-derived evidence establishes:
- a SberDisk upload-session status endpoint
- server-side expiry/cancellation API or lifetime guarantee
- idempotency keys for session creation
- what HTTP 409 actually means for an older reserved filename
- whether a hidden pending session appears in GET /files listing

**Absence from these HARs is not proof an endpoint does not exist.**
No speculative status/abort path was called or implemented.

## Critical different-product distinction

Sber's public developer documentation describes:
`GET /fintech/api/v1/files/upload/{fileId}/state`
for the **Sber Business/Fintech Files API** on
`fintech.sberbank.ru:9443`. This service requires a different
authorization scope (`FILES`) and an unrelated API root.
It is **NOT** evidence that a corresponding status endpoint exists
on consumer SberDisk `upload.sberdisk.ru`.
We must not silently transplant Fintech endpoint names, tokens,
or session identifiers into SberDisk code.

Public source:
https://developers.sber.ru/docs/ru/sber-api/specifications/files/get-upload-state
https://developers.sber.ru/docs/ru/sber-api/specifications/files/files-overview

## Reproducible local evidence gate

```powershell
python scripts/test_v24_upload_contract.py
python scripts/audit_v24_upload_contract.py --check
```

The audit output intentionally contains only trusted fixed hosts,
method/path templates, response codes and a list of UNVERIFIED
session capabilities; it never opens raw HARs or sends a request.
A new, unknown endpoint in the redacted inventory is a hard
error requiring human scrutiny, not a capability advertisement.
Four unit tests cover observed data, malicious fake status
endpoint, non-redacted input and mismatched service host.

No real provider writes were authorized or executed in v24.
