# Native 1 GiB callback proof: terminal evidence and bounded read retry

2026-12-01. Starting source revision: `568c26f` (includes product
changes through `40e6ac1`). The latest independent 1 GiB actor used
`71e7113`, scope suffix `ae84e5e9bb0f4946`, invocation
`78e76d36ca3a4388a57388408adaeb56`.

## Terminal disposition

The stock Transmission reached Seeding, and its callback was held for
independent source verification. The test stopped during that verification
with the generic diagnostic "cleanup object review failed". No particular
underlying transport, metadata, or integrity failure is established by
that diagnostic. Do not infer the cause from a separate older timeout.

The owner did not publish the final or start GC/purge. The terminal
collector verified exact local ownership receipts for all 562 current
and retired references and SHA-256 for 5982 staging records (200294363
bytes). Pending Volume and SDK markers are absent. The failed
invocation has no remaining cgroup or test mount. Keep the original
scope and ledger frozen; never restart the consumed actor.

| Observation | Value |
|---|---|
| Controller | pass_result=false, test_exit=1 |
| Elapsed | 7435.3s |
| Peak memory | 359514112 bytes |
| Memory events | all zero |
| Cumulative spend | 15732834267 / 64000000000 bytes; 5546 ops |
| Terminal inventory | 6591 entries |
| Manifest SHA-256 | 442da92f6a805b09f61ec100996de6151603beb59cb6688d214ed94dca9561e8 |
| Production RO | PID 2123201; active; zero restarts |

The prior collector correctly refused to interpret reset systemctl
properties as a successful invocation but could not capture a failed
transient service after automatic unloading. The exact PID 1 journal
shows the process exit (exited/status 1), then the manager's
exit-code failure. The controller's unique journal report matches its
file. The revised collector admits this narrow terminal failure case,
requiring the original invocation and boot, unique ordered exit and
failure records with structured fields, and a matching failed controller.
It never promotes an unloaded failure to a success. Missing or
ambiguous records remain a refusal.

The staged v2 collector was independently hash-checked on the VPS
before use. Collection passed with terminal_success=false,
acceptance_proved=false and mutation_authorized=false. The independent
acceptance auditor rejected the result as "not a successful terminal
invocation" (exit 1). No provider calls or mutations were used.

| Evidence | SHA-256 |
|---|---|
| Original action | 2359d0440f609468c67504f316e742f1b69d65f5be9ea2996f6eb85cf7d6b8d3 |
| Controller | 8c254bda863bbb6685e726bd7355045c0b550a61ad64c2ca328a66fa1b21f14a |
| Review | d5c7631c8543f1b5802bd17af63455c28532e8e042ad7a066986f8d21cf1e230 |
| Inventory | 279f3c9a7e79b24897ea14bfffcd43403d8882efc41ea336ce0add186a50df9d |
| Journal | 291d6e819e79cacb16d1d5d90f1083c90ac9c8808ad14e7f4f3c92349ddc245f |

Matching private local copies under
`dist/fresh-one-owner-1g-71e7113-ae84e5e9bb0f4946/`.

## Narrow product improvement

Batched source proof already prepays up to two payload GET attempts
per source. `ReadReviewedChunk` now allows a signed body timeout to
consume that existing single retry, just as a header timeout or
truncated response can. No third attempt, no change to ordinary
immutable reads, no new upload or mutation retry. The child timeout
stays bounded by the parent context. Every retry resolves the same
expected identity and passes through the same Store admission and
budget. The caller still verifies complete size and SHA and performs
the final parent metadata recheck. Persistent errors, changed identities,
digest mismatch, and budget refusal remain blocking.

The callback proof now records the existing safe cleanup/provider
classification before returning its generic failure. Cleanup diagnostics
include the fixed pagination/timeout labels and immutable read phase
where present. They never emit raw paths, signed URLs, or arbitrary
provider error text. This closes a diagnostic gap, not proof that the
latest live failure was a timeout.

Five isolated TLS tests reproduce a partial body stall and check
transient recovery, persistent failure, one-read budget refusal,
identity change before retry, and unchanged ordinary read behavior.
All passed with race detector (5.045s including race startup), no POST.
The 23 terminal unit and 22 one-owner auditor tests passed; the full
Python discovery suite ran 281 tests, 279 passed and 2 skipped.
The latter included the concurrent developer's separate shared audit
work in the working tree; only the explicitly changed files in this
document belong to this patch.

## Identity-bound proof for small cleanup sets

The per-object source path used below the batch threshold now passes the
observed provider ID and size to the same reviewed-read operation used by
the batched path. It still checks the full SHA-256 and rechecks metadata
after the read. An already approved ID mismatch fails before reserving
payload. A signed timeout can use one new charged GET under the original
context. A changed ID or denied transfer reservation stops the proof.

The regression reproduced an unbound GET on the earlier code. The new
controls cover a healthy read, one timeout, persistent timeouts, an exhausted
ledger, an identity change before the retry and a changed approved ID.
The existing active 1 GiB VPS observer uses its original sealed build
and the batched path.

The focused Linux run passed 92 tests including subtests under race in
97.239s, covering the real planner and GC execution paths. Vet passed.
The one-CPU, 2 GiB network-disabled container exited 0 with peak memory
750944256 bytes, zero memory events and no remaining FUSE mount.

| Private result | SHA-256 |
| --- | --- |
| Previous unbound behavior | `0ae66d4cde8f090ef7ba4bc892941bc1a49b7baeb7d0b148ff9b4835cc4a02fd` |
| Focused Linux race | `0604257f48c8f49dcf15ca892c937235ffee221607aed8a1508e5577745b2c32` |

## Other observed release evidence

The earlier recovered `759ec30623794cd3` claim audit confirmed all
43312 claimed blocks / 709623808 bytes; retained stock later resumed,
published a verified 1 GiB final and stopped during cleanup admission.
The independent `058fa3b` run also published a verified 1 GiB final
but stopped during GC at 740/826 confirms. These are separate documented
actors and not a completed uninterrupted real 1 GiB lifecycle.
The earlier `82394b8` offline candidate logs show exit 0, full
ChunkFUSE race 1516.875s, vet and six-artifact build PASS, all memory
events zero. The current patch is later than that sealed build and
requires its own regression.

At inspection no new live actor was active, production RO unchanged.
The prepared 608 MiB two-stock scope and other developer's in-progress
files are left alone. No new cloud GET, POST, DELETE or scope launch
was performed by this patch. Fresh proof/recovery of this frozen actor,
new current-build live acceptance, cleanup, and v1 remain open.

## Final focused regression

Full ChunkFS race passed in 130.118s; the cleanup classification privacy
test passed in 1.028s. ChunkFS and ChunkFUSE vet and the owner build
passed. Isolated one-CPU/2-GiB offline container exited 0, OOMKilled=false;
all six memory.events counters were zero. Full current-build native/live
acceptance remains open.
