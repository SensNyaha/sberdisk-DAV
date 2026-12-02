# Signed immutable GET reset and retained 1 GiB recovery

2026-12-01; based on fbcc820. The 4fee90a native one-owner actor
da7d84aea2f44208, invocation 4a481d5314f14edfb02f6071d19e6c56,
failed at 81.4% after 5039.18s. Its terminal journal records exit 1
even though the transient unit has been unloaded. The first observed
failure classification is connection_reset, read_phase=download_headers;
the exact transport mechanism is not proved.

Terminal collector completed; independent acceptance auditor refused PASS.
415 source references/receipts, 6125 staged records (201310209 bytes),
416 SDK owned receipts, one Volume pending and zero SDK pending.
No final, GC or purge. Memory peak 354983936 bytes, all memory events zero.
Ledger 13971226587/64000000000 bytes, 5126 ops. Terminal cgroup and
mount absent; production RO PID 2123201 unchanged, no restarts.

Evidence in dist/fresh-one-owner-1g-4fee90a-da7d84aea2f44208/:
- Review: 41b10c03db79928404f4ec09d8d2c70c0c187b199a2868a0e106d7c1afa8964e
- Inventory: 3df9582c87f74cbc10d8d7bcf5911cb5d8aff15ffa006f4ec00d376936cb9db0
- Journal: 4b26522fc9d8926cbfd2559f427113b4caff91a2bec314dbbb761f517988fe53
- Controller: b648c882881ba3df2d6a935f8adb6cebfc8aaba6ff0cb562ac96be7df5685b64

## Product patch

Classify a typed signed immutable GET connection reset while the parent
context is live, retire idle read connections, and permit the existing
single retry on the independent signed TLS transport. The retry
re-enters the Store for a separate durable reservation. No added third
attempt, no retry of metadata reset, generic text, cancellation, PUT,
POST, or mutation. Normal identity/content verification remains required.
Persistent failure preserves the pending intent.

Sealed archive of fbcc820, SHA
1abe78d8b252bc9570b65c318d73e84f359ab0040d92e048e61c8f87917debe8,
with exactly three changed/new Go files overlaid. Offline Linux,
one CPU, 2 GiB. Three actual TCP reset tests on verified TLS loopback
(transient, persistent, budget refusal) preserve a single SDK upload
and session. Four classification subtests cover signed, metadata,
canceled and generic text causes under all three read policies.
Focused race PASS 2.553s; full ChunkFS race PASS 137.005s; both
ChunkFS/ChunkFUSE vet and owner build PASS. Container exit 0,
OOMKilled=false, all memory events zero. Owner SHA
bf275b36c14db8face5a42684116fc5c5cf7eb82efee76ff2f451b1291247ee7.
Artifacts: dist/fbcc820-signed-reset/.

Previous fbcc820 quota-guard extended tests also finished: purge race
230.286s, owner purge race 52.308s, vet and build PASS; container exit
0, all memory events zero. Tests gated on live/kernel availability
remain distinct; no claim that every gated test ran.

## Stock Transmission and kernel FUSE regression

The 2026-12-02 test overlays the two integration fixtures on `37f9cf1`.
The verified-TLS loopback provider resets the first signed source GET
after a successful multipart upload and before response headers. The
second GET reached a different TCP connection. The original source
ID, size and SHA matched the durable SDK receipt. The provider saw
zero replayed session or multipart requests for that source.

Stock Transmission completed both jobs. The owner published and
verified three files, soft-deleted and purged four owned sources, and
the cold FUSE mount checked all final bytes and `EROFS`. The reset
case passed in 14.19s within a five-test race run of 70.716s. ChunkFUSE
vet passed. The one-vCPU container had a 2 GiB limit and no swap,
peaked at 200515584 bytes, recorded zero memory events and exited 0
with no remaining FUSE mounts.

Disabling only the signed-reset classification in a separate source
copy reproduced the expected failure in 4.71s. Verification remained
pending with a classified connection reset. The log had no verified
final, soft-delete completion or purge completion. The first runner
expected a read-phase field that this diagnostic does not emit. The
corrected runner checked the actual pending and provider diagnostics
and revalidated the complete matrix.

Logs are in `dist/ordinary-kernel-signed-reset-37f9cf1-verified/`.
The SHA-256 values are `7c3f0916c3c64def9e15dee96a260b917ee468e9e1568c6b124623e70b5fed29`
for `kernel.log` and `6e1ee904264359687c9b1c7c237955d6c5af3d4ce1be681b589d094a18b87ed7`
for `negative.log`. This regression used an emulator for the
provider. The separate [real API run](LARGE_AUTOMATIC_LIFECYCLE.md#fresh-provider-lifecycle-with-signed-get-reset-recovery)
has its own ledger and terminal acceptance criteria.

## GET-only recovery of block 74

Separate copy /var/lib/sberdav-recovery-da7d84aea2f44208-fbcc820,
6573 entries matched before recovery. The original 6585-entry
inventory was rehashed before and after. The first copy tool call
was blocked by the client; its unchanged retry succeeded.

One-use read-only SDK helper built from sealed fbcc820:
2340660223acea8cffa8c0c2bba2e2a009e28489714829ff3bb109119b5b1cae.
Two exact full GETs, original provider IDs and before/after
metadata, both 4194304 bytes, exact SHA:
- pending ID 1520774400:
  dff352ffeaf70fdd30145d0a1b039cc0970a209f1d3a572da9f40c3ba001e8b7
- predecessor ID 1520625273:
  c7c32e6a994fec5d4d43afb80a21a3352ea848d26f638cb581c1cc3d34798284

GET-only service exit 0, 8.410s. Prior to network, copy ledger
conservatively reserved 16777216 bytes / 1024 ops without refund.
Separate network-disabled recovery reconstructed the pending block
from the predecessor and ten exact staged records. Production
Volume.Recover committed using only the verified in-memory bytes.
Exit 0, 2.343s; 416 references, 6115 records, pending absent.
Only copied manifest and ledger changed, ten exact stage files
pruned, four proof files added. Copied journal/stock/queue unchanged.
Recovered manifest SHA:
298a46dc08b7a024e9b16ace14f46bf4f5e7c7141aae95922f3cd9a7466b1b6e.
Recovered ledger SHA:
b69de433c02fd928ba44a1ab673fd394dd4406d31701e663e1fa368274837af5.
Cumulative spend 13988003803 bytes / 6150 ops before claim audit.

## Pre-resume audit (active, not PASS)

The current-source claim helper, built from fbcc820 plus the reset
patch, SHA c051d7916344f42b16a3cc8dccc72dcacfd523b646e45fc997561cae904806f2,
runs as sberdav-recovery-claims-da7d84aea2f44208.service,
invocation 6757db6c3f174c278e9491cc4d2364c6. No writer,
NewReadOnly SDK, exact key allowlist, at most 512 Store GETs,
256 MiB memory, 50% CPU, zero swap, runtime limit 1900s.
It independently reproduced all 4096 piece hashes and full seed SHA.
Claimed blocks 53424, missing 12112, 221 current references.
All admitted reads use the cumulative copy ledger.
No Transmission resume, final publication, purge or new actor has
been started. Do not replay the original failed actor or reset
the ledger. The copied queue and stock still use original absolute
paths and need a reviewed continuation namespace before writing.
Private helper sources in dist/fbcc820-recovery-da7d84aea2f44208/.
Other developer's two uncommitted integration fixtures are untouched.
Fresh uninterrupted 1 GiB lifecycle and v1 remain open.

## Terminal pre-resume audit: mismatch, do not resume

The exact claim invocation 6757db6c3f174c278e9491cc4d2364c6
exited 1 after 66.040s. It verified 8112 claimed blocks, then stopped
at claimed 16 KiB block 8144 (torrent piece 509, absolute offset
133431296, logical 4 MiB group 31, offset in group 3407872).
No successful claim-audit result exists. The original actor remains
unchanged. Group 31 and its overlapping record set are identical in
the original and the recovered manifest; there are no overlapping
staging records. The repair touched only group 74. Thus this mismatch
cannot be attributed to that local recovery. The group 31 immutable
reference is bound to the exact SDK receipt for ID 1520754286,
4194304 bytes, SHA fb43b9dfabc4f4639e2beee946f89aa3d95ab911c389a1bb8b1c30c8827d1a31.
The underlying cause of the wrong received claim remains unproved.
The audit itself verified bytes through Volume.ReadAt; a received
claim is not proof of correct content.

Final copied ledger 14122221531 / 64000000000 bytes, 6182 ops,
SHA 7a971d750d3679480daf504988ef4570b01a2a11fbb2ae36d2f3cbf10191583a.
The recovered manifest SHA is unchanged. The original 6585-entry
inventory was reverified after the audit. No writer or cloud mutation.
Do not start Transmission using the original received-block claims;
an explicitly reviewed re-verification or claim reset on a separate
continuation, preserving cumulative spend, is required. No replay or
new write actor is authorized by this result. Production RO unchanged.
