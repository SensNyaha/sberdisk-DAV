# Source snapshot lifetime and cleanup admission — 2026-11-17

P0-03 now protects external `Volume.OpenStream` snapshots from source GC.
This is a component improvement; automatic cleanup, real destructive GC,
purge/quota reclamation and production acceptance remain open.

## Change

An external stream snapshots immutable source references. Previously an
owner could overwrite a block, publish a final and GC the retired old
generation while the stream still needed it. Closing the Volume also
released its process lock before that stream closed, allowing a new owner
to delete its sources. An offline regression reproduced the first problem:
GC returned nil instead of refusing (**FAIL 0.305s** package duration).
The initial regression harness had a string/ref type error, fixed before
that behavioral reproduction.

`OpenStream` now pins the Volume until the stream closes. GC, reviewed GC,
GC recovery and final GC commit return `ErrBusy` while a pin exists, before
pruning, intent changes or remote deletion. Reads and stream Close serialize;
Close waits for an in-flight source read before releasing the pin. EOF or
context cancellation does not silently retire the pin: callers must close
the stream. Internal finalizer snapshots remain protected by the existing
Volume mutex and do not acquire external pins.

`Volume.Close` stops Volume operations immediately, but retains the kernel
ownership lock until the last external stream closes. Streams can finish
reading using their captured store; keep that backing store alive too.
The last stream Close releases the deferred lock. Repeated Close is safe.
A leaked stream conservatively blocks cleanup/reopen rather than deleting
its sources. Pins are in-process and need no persistent schema change:
after process death its streams no longer exist and OS locks are released.

Tests cover overwrite/retirement, publication with an older snapshot open,
two independently closed readers, source preservation before pruning,
owner Close/reopen refusal, old-generation bytes after owner Close, final-only
cold reads after cleanup, and concurrent Close during a held source GET.
Corrected focused race suite PASS **1.540s**. Full root race/vet PASS:
ChunkFS **24.318s**, SDK **8.573s**. Full dependent chunkfuse race/vet with
current CLI, actual kernel FUSE and stock Transmission/client crash opt-in
PASS **153.174s**, **143 passed / 20 gated skips**. A subsequently added
opt-in real helper compiled/vetted and ran separately as recorded below;
it was not part of that full-suite test inventory.

## Real-provider GET-only component canary

Used the retained failed preparation from
[reviewed cleanup acceptance](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md).
The original volume was mounted read-only at `/source`; a new independent
local copy retained its original transfer ledger, source references, queue,
seal and uncertain-final SDK marker. The adapter had **no SDK writer**.

On that copy, opened a source snapshot, closed its Volume, confirmed another
owner still received `ErrBusy`, then downloaded/read the snapshot and compared
its whole SHA-256 with the independent original seed. After stream Close,
a new owner opened and closed successfully. No FUSE mount, final recovery,
GC or cloud mutation was invoked by this canary.

Actual verified-TLS canary **PASS 11.94s**: **32,771 logical bytes**, one
64-KiB source GET, preserved-copy ledger **163,843 → 229,379 / 5,000,000**.
Raw namespace/manifests/queue/journal digest matched both the original and
copy before/after; only the copy ledger advanced. Original evidence remained
read-only and unchanged, including quarantine. Under 2 CPU / 2 GiB, cgroup
memory peak was **19,668,992 bytes**. Terminal helper/idle process inventory
was checked before stopping the exact runtime and discarding its tmpfs JWT;
the private output/evidence volumes remain retained. The two earlier failed
preparations and their two audits were also confirmed exited/OOM=false.

This proves source-stream lifetime on the real GET path. It does **not**
turn the failed preparation into final-publication acceptance or prove real
trash-ID/soft-delete behavior. Runtime idle sleep may exit 137 after the
explicit stop; that is distinct from an OOM or a killed SDK operation.

## Next

Integrate these primitives into future automatic cleanup admission, preserve
completion events during GC fencing, and test concurrent active clients,
readers and cleanup. Current explicit executor remains unmounted; real
destructive acceptance still requires a concrete fresh plan and separate
scoped approval. Do not discard or automatically replay the retained
uncertain final to manufacture such a plan.

Code: [stream](../pkg/chunkfs/stream.go), [ownership](../pkg/chunkfs/volume.go),
[GC guards](../pkg/chunkfs/finalize.go),
[regressions](../pkg/chunkfs/stream_gc_test.go),
[real canary](../integrations/chunkfuse/completion_reader_pins_live_test.go).
