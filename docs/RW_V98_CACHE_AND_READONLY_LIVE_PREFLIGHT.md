# v98 — bounded shared read cache, quota preflight, live DNS safety

Date: 2026-11-03. Scope: code, full offline regression, and READ-ONLY
real SberDisk HTTPS checks only. **No real cloud mutation performed.**

## Why

Torrent clients repeatedly read small spans of previously uploaded
immutable chunks for piece verification. Without a cache, each small
ReadAt could issue a full remote block GET. This increases network use,
remote latency, egress and local RAM transient allocations on a
2-vCPU/2-GiB RAM VPS.

## Implementation

`pkg/chunkfs/read_cache.go` adds a shared bounded in-memory LRU
`ReadCache` implementing `Store`, `FinalStore`, `GCStore`.
It is constructed once per namespace in
`integrations/chunkfuse/namespace.go` with **16 MiB total cache
capacity across ALL files and volumes in that mount**, NOT 16 MiB per
file. Repeated immutable block GETs are returned from local memory,
with data copied on return to prevent mutation.

The cache is:
- write-through for immutable uploads: PutOnce invalidates the key;
  a verified GET populates the cache;
- bounded: oversized objects are returned but never cached, and
  least-recently-used entries are evicted until the budget holds;
- transparent: the underlying Go SDK/HTTPS API and persistent manifest
  remain authoritative, not the cache;
- deletion-safe: DeleteChunk invalidates before attempting the
  mutation, even on a potentially lost response; cloud existence
  checks are ALWAYS delegated to the real underlying Store, never
  inferred from in-memory entries;
- concurrency-safe: inflight GETs never repopulate a key after a
  concurrent PutOnce/DeleteChunk because the mutation advances a
  cache epoch;
- ephemeral: the cache contains no tokens and needs no new SSD
  files; data is fetched and hash-checked again when the process
  restarts.

Per-mount cache stats (hits, misses, evictions, resident bytes and
capacity) are logged at clean FUSE unmount, without cloud object
names, signed URLs or credentials.

One v97 real Transmission -> FUSE -> production SDK HTTPS loopback run
reported:

```
CHUNKFS_READ_CACHE_STATS hits=35 misses=18 evictions=0 entries=18 bytes=1179648 capacity=16777216
V97_REAL_TRANSMISSION_KERNEL_FUSE_SDK_HTTPS_FINAL_GC_PASS files=2 bytes=1310720 uploads=24 deletes=22
```

These are fixture observations, not a claimed WAN speedup.

## Read-only cloud quota preflight

`pkg/chunkfs/quota.go` reads the observed `GET /quote` endpoint
through the existing authorized SDK and validates account total/used
bytes before returning an availability estimate. It rejects absent,
negative, non-numeric or inconsistent quotas. This read-only
snapshot is **not** a reservation and does not prove that moving
cloud chunks into trash returns the quota.

The guarded Linux CLI gains `-action preflight` when used with
`-backend sberdisk -multi`. It requires:
- an existing sandbox whose name is
  `/_go_sberdisk_rwtest_<unique>`, not arbitrary personal folders;
- an existing mode-0700 private state directory and separate
  mode-0700 SDK journal directory;
- a separate private mode-0600 token JSON file;
- working verified HTTPS access to the official API.

It performs only a DNS validation, read-only folder lookup and
`GET /quote`, printing quota numbers and the file test cap. It does
NOT construct an SDK SandboxWriter or create/upload/delete a cloud
object; no `-approve-live-writes` or deletion approval is required.

Illustrative command form:

```sh
/tmp/chunkfuse-v98 -backend sberdisk -multi -action preflight \
  -state /private/chunkfs-state \
  -sdk-journal-dir /private/sdk-upload-journal \
  -token-file /private/authorization.json \
  -sandbox-root /_go_sberdisk_rwtest_UNIQUE1234 \
  -max-live-file-bytes 100000000
```

## Network guard and actual observations

`integrations/chunkfuse/backend_dns_guard.go` now rejects any
official cloud DNS resolution which includes a loopback, private,
link-local, unspecified or otherwise non-public IP. The guard runs
BEFORE use of credentials in the live CLI. This is deliberately
separate from internal localhost HTTPS SDK mock tests.

On the authorized Windows host a previously established protected
read-only audit was rerun against the REAL SberDisk HTTPS endpoint:
six GET requests (`/quote`, `/files`, `/files/favorite`,
`/files/recent`, `/files/gallery`, `/files/share`) all returned
HTTP 200 with the observed JSON schemas.

On the Ubuntu development container, however, `getent hosts
apigw.sberdisk.ru` resolved to `127.0.0.1`. A first read-only
preflight could not verify the sandbox. After adding the DNS guard,
it failed explicitly with:

```
cloud endpoint resolves to a private or non-routable address
```

This is expected fail-closed behavior. The container's DNS/hosts
configuration has NOT been modified and no insecure certificate
override was used. The private token was copied temporarily to a
mode-0600 tmpfs path, then explicitly erased from tmpfs. No
real cloud write, upload session, delete, or trash purge was run.

## Verification

```sh
cd /project
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 ./...
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go vet ./...

cd integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 ./...
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go build -o /tmp/chunkfuse-v98 .
```

Additional race tests include two volumes sharing one LRU, a
one-block eviction budget, immutable-key conflict, defensive copies,
cancelled reads, stale read-after-delete prevention with an in-flight
GET, API quota shape validation using local HTTPS, mixed
public/private DNS rejection, and the real stock Transmission test.

## Work remaining before production

1. Run a separately approved, isolated, small real-cloud chunkfs
   test in an environment with publicly resolved verified HTTPS
   endpoints, under the existing hard 100,000,000-byte test cap.
2. Test cloud upload timeout/ambiguous writes, signed-link/range
   support, object limits, and eventual consistency against the
   actual provider. Never blindly retry a non-idempotent POST/DELETE.
3. Determine whether cloud deletion is just a move to trash;
   quota reclamation needs separately scoped review/approval.
4. Implement persistent global cloud-transfer budgeting, retry
   admission, instrumentation of actual WAN transferred bytes, and
   validation of realistic 2-vCPU/2-GiB RAM/40-GiB SSD loads.
5. Don't assume server-side compose or unlimited final object size.
   The finalizer still streams all chunks through the VPS and
   publishes a full regular file, with temporary overlap in cloud
   quota.
