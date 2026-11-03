# v100 — host-side read-only SberDisk canary preflight

Date: 2026-11-03. No real provider mutation was executed.

## Scope

A reusable Windows-host read-only script is available at
`scripts/v100_readonly_sandbox_preflight.py`.

It reads a private locally supplied cookie JSON file, invokes only
the official SDK-observed `GET /quote` and paginated `GET /files`
contract through curl with verified HTTPS and no redirects, and
reports ONLY the following:
- whether the quota JSON has valid total/used byte counters;
- total free bytes from the `all.bytes - used.bytes` response;
- the size reported for `categories.trash.bytes` when present;
- whether exactly one **folder** with the specified sandbox name
  exists in the root account listing.

The script does not create, upload, rename, move, delete, empty
trash, display cloud filenames or print credentials. It accepts
only a top-level `_go_sberdisk_rwtest_<unique>` sandbox name.
The token is provided as local stdin to curl, never as a CLI
argument, log line, URL or repository content.

It requires two local environment variables:
`SBERDISK_AUDIT_TOKEN_FILE` (absolute private JSON path) and
`SBERDISK_PROBE_ROOT` (just the existing sandbox folder name).

## Real API read-only observation

On the authorized Windows development host, the initial scoped
read-only query succeeded on 2026-11-03:

```
V100_QUOTA_READONLY_PASS
QUOTA_AVAILABLE_BYTES 1090055924210
TRASH_REPORTED_BYTES 114907857
V100_EXISTING_SANDBOX_FOUND_READONLY_PASS
```

These are a one-time snapshot of the account API and are not
a guaranteed cloud quota reservation. In particular the reported
trash bytes do not prove either billable trash occupancy or
quota reclamation after `POST /files/delete`.

## Isolated network compatibility

The pre-existing Ubuntu test container intentionally pins
`apigw.sberdisk.ru` to `127.0.0.1`, and the v98 security guard
correctly refuses to use real credentials there.

A TEMPORARY, separately named Ubuntu container was created with:
- 2 CPU / 2 GiB RAM limit;
- normal public DNS, without any override of the earlier container;
- system CA certificates;
- project code mounted for building;
- no automatically mounted account credentials.

The official API host resolved to a public IPv4 address and the
new FUSE CLI built successfully inside this isolated environment.
However, copying authentication material into that environment
was blocked by the host's secret-protection mechanism. This
boundary was respected; no alternative transfer of the secret or
bypass was attempted.

The temporary container and its empty dedicated Docker state
volume were REMOVED. The original offline development container,
the existing account sandbox and local source repository remain
unchanged except for this generic read-only script and report.

## What remains

1. A dedicated permitted credential delivery path or already
   authorized live test environment is needed before verifying
   chunkfs writes/cleanup against actual SberDisk endpoints.
2. Production cloud tests must use a unique disposable sandbox,
   small files no larger than 100,000,000 bytes, and the v99 durable
   transfer admission guard. Any unknown upload/delete remains in
   a quarantine journal; no blind retries.
3. Neither permanent remote trash removal nor account quota
   reclamation has been validated. Do not infer it from the
   normal delete API or from these read-only observations.
4. A safe cloud trial should prove multipart final streaming,
   randomized writes, exact final hash, range reads, low local RAM
   and storage use, and explicit post-final source cleanup.

The verified local acceptance chain remains stock Transmission
→ real Linux FUSE → chunkfs → production SDK → pinned HTTPS mock,
with 24 SDK uploads, 22 deletes, two normal final objects and
9,240,576 conservatively admitted payload bytes under v99.
