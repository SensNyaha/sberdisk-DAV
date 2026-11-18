# Stock-client progress after scoped GC admission — 2026-11-18

The scoped GC protocol is committed in `2ac6375`. A separate acceptance helper
now exercises stock Transmission on the **same kernel mount after durable GC
admission**, followed by source cleanup, queued final publication and fresh
nil-writer cold proof. No new live deletion has been authorized or executed.

The test-only `scopedAdmissionProof` pauses one fresh Version-2 transaction
after event/policy/plan admission, physical dependency validation and `ioMu`
release, before its independent execution proof and any source POST. It does
not wrap HTTP transport, disable TLS, delay a provider response, or claim a
mid-POST failure. While that barrier remains held, stock Transmission downloads
an independent 4,096-byte private torrent through FUSE; an actual producer CLI
registers/enqueues its callback, fsync succeeds and the new file reads correctly.
The original transaction must still have zero attempts at that point.

After release, the existing production worker finishes only the exact policy
targets and automatically publishes the new torrent. Original descriptors
still match the old final hashes; the new unapproved source stays referenced.
A fresh namespace and nil-writer adapter reuse the original transfer ledger.
Uncached metadata/whole-file SHA proofs verify original final IDs and the new
ordinary final; exact owned-Trash proofs bind the old source IDs. A fresh
kernel RO mount reads all files and refuses writable opens with EROFS.

This harness assembles the production namespace/store/worker and FUSE API in
one helper, using the real external producer CLI and stock client. It does
not run the owner through the CLI mount command; that wiring has separate
existing kernel coverage. Its controlled pre-proof barrier is not general
provider latency/failure/fairness acceptance. SDK quarantine remains global.

The owner stop flag is now atomic so a concurrent acceptance observer can
detect a stopped consumer without a data race. Observation does not declare
the owner terminal: cancellation still waits for the same worker handle and
owned stock process, then unmounts before closing namespace/budget resources.
Failure cancels before releasing the barrier; it must not start new source
POSTs merely to clean up a failed test. A dedicated admitted-cancellation
regression retains the zero-attempt scoped tx/fence and permits unrelated work.

Validation on a network-disabled, verified-loopback SDK fixture:

- Scoped/preflight race/kernel/actual-SIGKILL regression PASS **80.753s**;
  the new stock progress/cold scenario itself PASS **13.84s**.
- After final live-helper teardown and cancellation guards, stock+admitted
  cancellation race PASS **13.720s** (cancellation **1.57s**), vet/build PASS.
- Real tests remain explicitly gated; the normal suite cannot create a live
  writer or run destructive cloud operations.

A separate **real GET-only** helper passed **9.76s / host10.20s** using normal
verified TLS: profile reachable and the original four source plus three final
IDs/sizes still matched the private review. No SDK writer, namespace mount or
payload download existed; the original volume/ledger was not mounted. Its own
runtime stopped/OOM=false and private JWT tmpfs was discarded. This is current
authorization/identity evidence, not a source SHA reread or scoped-GC PASS.

The retained new root is `/_go_sberdisk_rwtest_v131gcprepare_26cb2a53056d4055`,
original ledger **1,784,660/5,000,000**, unchanged. The Version-2 policy SHA is
`ddfd55b6acbb2934d8412b9d335163cb2fd7f208d550521ba3ef6c35c88f22d0`.
The private action review SHA is
`8c4bb731a73df9dda13a5310e2e9a3b67fe0c642e11d03c609a1de81ec1203b3`.
It pins immutable CLI/helper/driver hashes, exact private scope review hash,
four old source targets/262,144 bytes, three retained old finals, a separate
4,096-byte progress torrent whose new source is retained, max file 1,048,576
and total application payload 5,000,000 bytes. Purge is forbidden.

The ignored live driver requires a separate explicit consent record bound to
both action/policy hashes and this root. It refuses an already running volume
owner, changed original ledger or immutable artifact, and writes an exclusive
run map before starting. It will not retry/restart an uncertain request or
reuse a previous run file. The helper itself repeats fresh integrity/identity
review before effects and refuses pending GC/SDK evidence. The old four-ID
approvals apply to different, already completed scopes and are not reused.

Exact IDs/paths/SHA, full policy, action review and run scripts are private in
ignored `dist/owner-scoped-*` and `dist/scoped-progress-*`. The real admitted
progress/GC/cold acceptance remains pending separate scoped consent. Full
dynamic lifecycle, purge automation, large/endurance and production acceptance
remain open.
