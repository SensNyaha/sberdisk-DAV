# Native 1 GiB checkpoint recovery (2026-11-29)

Follow-up to [the signed-download body timeout](VPS_IMMUTABLE_BODY_TIMEOUT_20261129.md).
Original actor `759ec30623794cd3`, invocation
`c98bd4fafdc44d8184647fd4a2d53a02`, remains failed at 66.1%.
Do not restart that actor or reuse its frozen historical ledger.

## Exact recovery on a copied checkpoint

The sealed source for the tools is `38bc403`, tar SHA-256
`ddb5b32a1bf3b3e834c20680ee923a8c46f977d2329e1d0fffbfa79c3c77800a`.
The original terminal inventory (6784 entries) was fully rehashed.
The copied `state`, `journal`, `queue`, `stock` subtree contains
6767 entries, all exactly matching the frozen inventory before recovery.
The first local copy attempt requested source.torrent at the wrong level;
the torrent was already included under stock/. No network or provider
operation occurred during either copy/inventory verification.

Copy: `/var/lib/sberdav-recovery-759ec30623794cd3-38bc403`.
Original is not a continuation branch. Only the copy owns new spend.
Do not reset, refund or merge competing branches without a new review.
The copied queue/stock paths still bind the original absolute paths.
Do not start a writer directly on this copy: a new reviewed mount namespace
and explicit continuation admission are required.

The one-use helper built offline with no external network (vet clean):
`18db6c89bf64878568666fb2118ae2037dacba93562ce90d03050e74aaaf9915`.
In the restricted native GET-only unit, invocation
`302dee8e0ced450f9dd929657c99e589`, exact local SDK receipts and
before/after provider ID, size, path and revision were checked. Full
4 MiB bodies matched their expected SHA-256:

| Object | Provider ID | SHA-256 |
|---|---:|---|
| pending | 1516805461 | d3a4a867d367f9894453dbdfc613f1a5dbba5214c7c905d1a8ec7afbddd873e1 |
| predecessor | 1516706322 | f8a2b0f09b17d8935a8132b13873041306c0a26e3366df5e6960496167d40d75 |

Runtime 4.640s, exit 0. No SDK writer or cloud mutation. Before GETs,
the copy ledger durably reserved 16777216 bytes / 1024 operations,
preserving cumulative spend and original ceiling. No refund.

The separate offline local recovery unit had PrivateNetwork=yes and
credential paths inaccessible. It reconstructed the pending bytes from
the independently downloaded predecessor and all 32 retained staged
records for block 18. Reconstruction matched the full pending proof.
Production `Volume.Recover` used an exact in-memory GET-only Store,
then committed the verified existing object without a new PUT. Exit 0,
runtime 1.958s. The predecessor is now retired, not deleted.

Independent recursive diff: all 6784 original entries still match;
only copied manifest and ledger changed, exactly 32 confirmed stage
files were pruned, four proof files added. Copied stock, queue, and SDK
journal are byte-identical. References 590 -> 591, records 6144 -> 6112,
pending 1 -> 0. The final is still absent. No GC or purge performed.

- Original manifest: f4ff9cd6f782587b41148d52ad646254206d8efe9259db1de4c19df5c16844e7
- Recovered manifest: 1000877ac68dc192a67fe2ab098622acb75130aa18070f2a2a4d0b713721dd5d
- Original ledger: 801269ec1cdf437f4c39a825f9171916f537804dc6e4bd6323248f1263af8b6f
- Recovered ledger before claim audit: 587c8bb0f87cc7692effe21fbc33d3e88758e1800cc2139a6982fdca85a06965
- Recovered cumulative spend: 16173236187 / 64000000000 bytes; 6671 ops.

## Claimed-block audit, distinct from stock resume

The existing retained stock fixture is specifically 512 MiB. Do not
substitute that profile for this 1 GiB scope. A separate bounded
read-only helper uses the production torrent and resume parser, independently
reproduces all 4096 torrent piece hashes and the full seed SHA, then
compares every claimed 16 KiB block to the reconstructed volume. It reads
in 4 MiB groups, with the current exact source keys as its allowlist and
at most 512 Store GETs. Every admitted GET passes through the durable
copy ledger; no writer is constructed. This is not a kernel FUSE readback
or a resumed Transmission run. No local full-file seed is created.

Torrent SHA: 6f3f2238179da91ad663f867dc3a154ef23c768858624361b55dfd51e860f553.
Resume SHA: 027bf12fb863a10d6cf579d13d3c4b0d9fe99691040eca6a94b68f319513919b.
Audit binary: 095a5d37dfc0d782053b2b7037ba89f97b346aeaf43eb0432afc9011e02d511e.
One-use unit `sberdav-recovery-claims-759ec30623794cd3.service`,
invocation `9e0e0a4b1a364934a551aa4887f86847`, 256 MiB memory,
50% CPU, zero swap, 1900s runtime limit. Original claim count 43312,
missing 22224, 227 current refs. Initial live observation:
active, 0 restarts, peak 39358464 bytes, ledger 16290676699 bytes /
6699 ops. This is an active checkpoint, **not an audit PASS**.
All further same-scope actions must inherit the latest copy ledger and
wait for terminal proof. On failure retain evidence; do not replay automatically.

Private source and builds retained under
`dist/38bc403-pending-recovery-759ec30623794cd3/`.
First two claim helper build attempts failed locally (shell quoting,
unused imports), corrected v3 build/vet passed before deployment.
Production RO stayed active, PID 2123201, NRestarts=0.
Fresh uninterrupted 1 GiB, resumed publication/cleanup, and v1 remain open.

## Offline kernel preflight

Sealed 38bc403 source: all six required kernel FUSE/stock Transmission race
tests passed, no skips. Container exit 0, OOMKilled=false, all cgroup
memory events zero, peak 631500800 bytes. Runtime 81.45s including
build and vet. Owner SHA 92abea9f3af398437d4e10f20aabea148742b9f025dc9450085fb8bb6d677706
matches the independent recovery build. Logs in kernel-preflight/.

Claim audit observed 15520/43312 verified blocks, 254279680 bytes,
64 GETs; active, not terminal.
