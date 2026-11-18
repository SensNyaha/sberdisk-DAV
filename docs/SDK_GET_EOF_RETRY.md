# Bounded GET retry for pre-response EOF — 2026-11-18

The next fresh admitted-purge actor failed before mounting, starting either
Transmission client or making a new cloud mutation: exact source metadata
inspection returned `sberdisk /files GET transport: unexpected EOF` after
28.75s. Its new names/work directory/policy remain separate from the earlier
post-confirmed purge failure. This is a directly observed transport failure;
it does not establish the lost cause of that earlier stop.

Independent audit proves no cloud upload/delete/purge or new reservation in
this actor. All47 queue files,21 SDK files and21 original state files except
the transfer ledger were byte-identical. The only admission change was11
zero-payload operations: reserved bytes remained6,996,616/10,000,000 and
attempts became494. The four old jobs remain consumed under the six-job policy;
two slots are unused. All SDK pending counts are zero. Same helper was terminal,
mount absent, runtime exited/OOM=false, peak20,701,184 bytes and JWT discarded.
The failed actor is consumed; its artifacts are `dist/purge-progress-fresh-*`.

The SDK's GET-only request loop previously retried one response-header timeout
and returned EOF immediately. It now retries **at most one** pre-response
`io.EOF` or `io.ErrUnexpectedEOF`, sharing the existing one-transport-retry
budget with timeouts. The200-ms delay, context cancellation and total four-step
HTTP status/auth loop remain bounded. A mixed EOF→timeout sequence stops after
two calls. Arbitrary errors and TLS certificate failures are not retried by
this new rule. No TLS, endpoint, cookie or redirect behavior changed.

Only `Client.request`'s confirmed GET path is affected; mutation methods cannot
enter it. POST upload/rename/move/delete/purge uncertainty/quarantine and
no-replay behavior are unchanged. EOF after a response/stream body has already
been returned is not replayed here, nor is an HTTP Range response silently
resumed. Metadata JSON body-decoding failures are also outside this change.
The70-second metadata context still accommodates at most two30-second header
waits. Final errors retain errors.Is/As while every URL-bearing wrapper is
stripped before diagnostic text is emitted.

Focused SDK race tests PASS2.261s: EOF/unexpected EOF followed by success,
exhaustion, mixed timeout budget, cancellation, private URL redaction, legacy
timeout/non-timeout controls and mutation/no-replay regressions. Full root
race/vet PASS588 named tests/6 gated skips; native rclone integration race/vet
PASS57 tests/2 skips. Full chunkfuse race PASS626.614s (host634.89s),
326 named passes/44 gated skips; vet and production CLI/helper builds PASS.

A separate bounded **real-provider GET-only canary PASS6.28s / host12.36s**
injects one synthetic EOF before the first `/files` request is sent, then
delegates to the original pinned verified-TLS transport. It verified the exact
retained root and authenticated server profile using two real GETs. Non-GET,
other-host/non-HTTPS and more than32 metadata requests are refused. There is no
SDK writer or file-content read and no TLS/endpoint override. The real volume
was readonly; every state/queue/SDK file including the ledger remained byte-
identical. Runtime terminal/exited/OOM=false/JWT discarded. This synthetic cut
plus real GET proof is distinct from a naturally recurring network failure.
The live helper was gated-compiled/vetted separately after the full root run;
production SDK source was unchanged. Private exact evidence is ignored under
`dist/sdk-get-eof-*` and `dist/get-eof-*`.

At this checkpoint ledger was6,996,616/10,000,000,494 attempts. The six-job
policies still have four old reservations and two unused slots. Next use a
new reviewed actor/snapshot/new names with the patched SDK. Do not rerun the
consumed preflight actor or reset its accumulated operation count. A healthy
concurrent lifecycle subsequently passed in a separate
[new one-use scope](TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md). Broader
network/body failure coverage and full production acceptance remain open.
