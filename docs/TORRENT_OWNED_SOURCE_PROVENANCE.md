# Durable provenance for new immutable sources — 2026-11-18

P0-03 needs a bounded dynamic cleanup policy that can distinguish sources
created by this namespace from historical or foreign objects. Successful SDK
uploads previously removed their pending marker without retaining origin.
This block adds that prerequisite; it does **not** enable dynamic cleanup.

`SandboxWriter.UploadOwned` requires a private durable journal before any
source/network access. It uses the existing create-only upload flow, retains
pending quarantine after any uncertain mutating request, and additionally
requires a positive observed provider ID and exact metadata pathname (including
the observed parent-style `filePath`). After a successful multipart response and
visibility checks, it writes a new exclusive `*.upload-owned` receipt, fsyncs
its file and directory, and only then releases the upload pending marker and
returns success. Receipt write/sync failure retains pending evidence; another
writer must not repeat the POST. A receipt alongside pending evidence does not
clear quarantine or authorize cleanup.

The version-1 receipt contains only root/path digest, observed provider ID,
size, complete source SHA-256 and timestamps. Its filename binds path digest
and ID; contents are strict, bounded to 2048 bytes, regular-file checked and
private (0600 file / 0700 journal on Linux). `ReadSandboxOwnedUpload` performs
only bounded local reads without a writer. It refuses missing/corrupt/foreign
proof instead of scanning names or adopting a historical object. The local
journal remains trusted private state, not a signature or independent proof of
current provider contents. Any future consumer must additionally verify fresh
cloud ID/size/whole SHA, original completion/seals, all live references,
namespace ownership, SDK quarantine and bounded mutation authority.

Only `SberDiskAdapter.PutOnce` for immutable `chunkfs/` sources uses the new
variant. Generic SDK `Upload`, ordinary final publication and native rclone
behavior retain their previous semantics. Historical chunks are not migrated.
Receipts remain audit evidence and are not pruned by this change; long-run
retention/backpressure and dynamic policy integration remain work for P0-03.

Validation:

- Full root `go test -race -count=1 ./...`: PASS, 574 named passes / 6 skips,
  host78.51s; root vet PASS.
- Full chunkfuse race suite before the added canary: PASS, 233 named passes /
  36 gated skips, Go364.711s / host372.06s; vet PASS.
- Subsequent focused kernel provenance race: PASS2.268s (actual mock FUSE
  case1.24s), vet and immutable helper build PASS. No production changes
  followed the full suites.
- SDK regressions cover exact ID/path/root binding, immutable receipt/private
  content, corrupt/symlink/permissive files, journal-less refusal, receipt
  failure after successful HTTP response with restart/no POST replay, and a
  receipt coexisting with pending quarantine without releasing it.

Real verified-TLS SDK/kernel canary **PASS26.82s / host27.05s** on the existing
root26cb disposable fixture. One exclusive 4096-byte kernel file was written,
fsynced and closed. Exactly one 65536-byte padded source was retained. Fresh
API metadata and whole source GET matched its ID/size/SHA receipt. The existing
legacy source had no origin receipt and was correctly refused without adoption.
After closing the namespace and transfer-budget owner, a fresh nil-writer
adapter reopened the same state/ledger; receipt bytes/fields matched, cold
kernel RO read returned the original file, and writable open returned EROFS.
No cleanup worker, source deletion, final publication or purge ran in this
canary. The four existing finals, four old Trash sources and old referenced
source were preserved; the new canary source/file also remain referenced.

Original ledger advanced **3,805,991 → 4,068,135 / 5,000,000**, no reset;
**931,865 bytes remain**. The 262144-byte delta includes one source upload,
independent full source GET and cold-read reservations. The helper terminated,
mount was absent (mountpoint exit32), exact idle container stopped/OOM=false,
peak20,926,464 bytes; private tmpfs JWT discarded. Private action/helper SHA,
run/result/source-ID/receipt/ledger/stop evidence remain ignored in
`dist/owned-source-canary-*`, with full suite summaries in
`dist/owned-upload-*-summary.json`.

This is healthy small-source acceptance, not a real receipt-boundary SIGKILL,
provider mid-session/body crash test, dynamic GC/purge lifecycle, arbitrary
concurrency, endurance or production acceptance. A crash can leave a receipt
and pending marker together; that state stays conservatively blocked. There is
no new automatic reconciliation or ownership migration in this block.
