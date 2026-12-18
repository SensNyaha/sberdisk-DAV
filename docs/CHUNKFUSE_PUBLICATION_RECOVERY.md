# Recovering an interrupted ChunkFUSE publication

For a writable ordinary completion mount, opt in with:

```text
-auto-reconcile-publication -final-spool-max-bytes=3221225472
```

These flags do not alter how torrent pieces are written. The spool is for
the final HTTP upload only. A 3 GiB spool configuration admits at most
3 GiB of concurrent scratch files in the namespace, with a 2 GiB physical
free-space floor. Eligible finals are assembled from the sealed source
and checked against its SHA-256 before creating the final upload intent.
The final is then sent from a private temporary file, not live cloud
chunk GETs. The default 32 MiB per-file spool and streaming path remain
available; exceeding the opt-in cap uses the streaming path.

## What automatic recovery can establish

1. An interrupted or unverified final intent in the mounted worker
   enters durable `reconciling`. It performs up to three spaced
   read-only checks, without creating an upload session.
2. An original receipt, exact object identity, length and SHA-256
   must all agree. Recovery then reconciles the local state and
   the next pass completes the job, or handles untouched sibling files
   which never had their own publication intent.
3. An absent, corrupt, foreign or unprovable result never authorizes
   a replay. After the probe budget, the job is `blocked` for review
   and the original source and pending journal are retained.

The currently verified SberDisk contract has no authoritative read-only
terminal status for a previously interrupted upload session. A missing
object, long elapsed time, HTTP 409, or a connection reset cannot prove
that a new POST is safe. Confirmed no-dispatch failures already classified
by the worker retain the normal bounded retry policy.

Enabling the flags does not rewrite existing blocked jobs. An older
binary may reject a queue entry in `reconciling`; it must never be treated
as a fresh torrent. Keep the queue, state and SDK journal together.
