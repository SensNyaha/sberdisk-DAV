# v102 — safe resumption of interrupted canary uploads

Date: 2026-11-03. This stage adds recoverable canary operations and
tests against offline stores. **No real cloud mutation was performed.**

## Why

v101 canary-write is strictly one-shot. A real network interruption
after an immutable block was uploaded could leave a durable
`Volume.Pending` intent. Repeating `canary-write` is rightly
forbidden, but before v102 there was no canary-specific command for
read-only reconciliation of this block or continuation after it
was independently verified.

## New guarded actions

Both actions operate on the same previously created
`canary-<id>/canary.json`, its existing `volume/manifest.json`,
the exact existing sandbox and the durable v99 transfer-budget ledger.

**canary-recover-block** performs `Volume.Recover` only when a
pending immutable upload intent is present. It fetches the
exact remote block, verifies its expected byte count and SHA-256,
and commits the corresponding manifest update if and only if the
bytes match. It does not repeat the unknown POST. A missing or
unreadable remote block leaves the intent pending. This action
requires NO cloud write or cleanup approval.

**canary-resume** requires `-approve-live-writes`. It refuses to
proceed if an unresolved block PUT exists or any final object
publication is already recorded, whether verified or uncertain.
The caller must first use `canary-recover-block` or
`canary-recover-final` as appropriate.

With no unresolved intent, canary-resume reconstructs each block
from the durable, non-secret deterministic v101 canary fixture.
It independently reads existing logical bytes and writes only spans
which are missing or differ; any failed remote GET aborts the run
instead of being interpreted as zero-filled data. It handles an
interrupted initial sparse truncate (by extending the local logical
size), fsyncs dirty records, verifies the full logical source,
streams one final object and separately verifies its SHA-256.

After publishing the final object, v101 canary-check and the
separately approved canary-cleanup continue to work unchanged.
No source chunk deletion is implicit in canary-resume.

## Lost journal and concurrent safety

v102 explicitly requires an existing **regular private**
`volume/manifest.json` before any read-only canary command or
resume. This prevents `chunkfs.Open` from accidentally assigning
a NEW VolumeID when a previously created local journal has been
lost. Creating a new volume could strand cloud objects under the
old ID, break GC, or cause a misleading success.

The existing exclusive volume lock and provider-scoped v99 transfer
budget remain in effect. Reusing an already claimed test ID via
`canary-write` remains forbidden.

## Command shape

Keep the exact same sandbox, state, SDK journal, block size,
per-file limit and transfer budget as the original v101 canary.

```sh
# After a lost immutable chunk upload response:
chunkfuse -backend sberdisk -multi -action canary-recover-block \
 -state "$STATE" -sdk-journal-dir "$JOURNAL" \
 -token-file "$TOKEN" -sandbox-root "$ROOT" \
 -canary-id "$ID" -block-bytes 262144 \
 -max-live-file-bytes 100000000 -max-live-transfer-bytes 100000000

# Only if independent block reconciliation completed successfully:
chunkfuse -backend sberdisk -multi -action canary-resume \
 -state "$STATE" -sdk-journal-dir "$JOURNAL" \
 -token-file "$TOKEN" -sandbox-root "$ROOT" \
 -canary-id "$ID" -block-bytes 262144 \
 -max-live-file-bytes 100000000 -max-live-transfer-bytes 100000000 \
 -approve-live-writes

# For an uncertain FINAL multipart POST, use the existing
# read-only canary-recover-final, NEVER canary-resume.
```

No script or code obtains, exports, copies or prints Authorization
secrets. Windows cannot be used as a substitute for Linux's
crash-durable filesystem lock/fsync semantics.

## Automated negative-fault acceptance

`integrations/chunkfuse/canary_resume_test.go` verifies:

1. One immutable PUT committed by the backend but its response
   was lost. canary-resume refuses the unknown state.
2. canary-recover-block confirms the existing object by reading
   it, without another POST. canary-resume then finishes the
   partial write, publishes a SHA-256-verified normal object,
   and canary-cleanup removes the old source generations.
3. The same unknown PUT when the server did NOT commit remains
   pending. Three attempts at read-only recovery do not generate
   a duplicate POST, and canary-resume continues to refuse.
4. A missing local manifest never creates a new volume and
   no cloud object is touched.
5. A successfully published final object cannot be republished
   via canary-resume.
6. A power interruption after the initial partial sparse
   truncate can be resumed safely and independently verified.
7. Guard tests reject canary-resume without cloud write approval
   but allow read-only canary-recover-block without it.

Reproduce:

```sh
cd /project/integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off \
  go test -race -count=1 -run 'TestV101|TestV102' -v ./...
```

Remaining production acceptance work: real SberDisk API canary,
provider throttling/range behavior, trash/quota checks, and sustained
torrent workloads on 2 vCPU / 2 GiB RAM. The earlier credential
security boundary remains respected.
