# Ordinary publication recovery and source cleanup

The completion crash harness now exercises the legacy layout and the default
ordinary layout with the same six durable boundaries. The ordinary fixture
uses a distinct original filename for each case. It writes via kernel FUSE
and runs the completion worker in a fresh owned process. Recovery reopens
the original namespace, queue, manifests, SDK journal and transfer ledger.

| SIGKILL boundary | Required recovery | Final uploads during recovery |
| --- | --- | ---: |
| Durable pending queue entry | Complete and verify the original file | 1 |
| Durable seal before final intent | Complete and verify the original file | 1 |
| Durable final intent before upload | Retain the blocked intent and allow sealed reads | 0 |
| Confirmed SDK owner receipt before Volume verification | Verify the original provider ID and complete with a nil writer | 0 |
| Verified Volume before queue completion | Verify the original provider ID and complete with a nil writer | 0 |
| Durable completed queue entry | Preserve the completed state and original provider ID with a nil writer | 0 |

The harness checks actual SIGKILL on the owned child before detaching its
stale kernel mount. A fresh FUSE descriptor verifies every source-backed
byte and rejects writes after restoring the seal. For each completed ordinary
case, the helper checks the immutable `files/` route, original provider ID,
caller-bound SDK receipt and full final bytes. The intent cut happens before
multipart starts. The receipt cut happens after confirmation is durable.
These cases leave the real session creation and mid-body crash gates open.

Both kernel matrices passed with the race detector and verified loopback TLS
in 32.556s. The ordinary matrix took 15.83s. `go vet` and the isolated live
test binary build also passed. The test changes leave the production CLI
artifact from the [namespace acceptance](ORDINARY_PUBLICATION_NAMESPACE.md)
in use for the retained cleanup continuation.

The ordinary matrix also passed against the real provider with verified TLS
in 459.88s. Five jobs completed and one blocked at the pre-upload intent.
The first two fresh recovery processes each issued one initial final upload.
The remaining four issued zero. The test preserved thirty 4096-byte source
blocks and five 16507-byte ordinary finals. The six independent ledgers
reserved 735152 bytes across 159 attempted operations. The quota snapshots
span the separately approved cleanup running in parallel, so the matrix
uses object verification for its storage evidence. The same child processes
were terminal, all six mountpoints were absent and the runtime exited with
OOM=false and a discarded tmpfs credential. Peak memory was 22466560 bytes.

The first offline build initially failed where the older shutdown harness
still used the original helper signature. The shared entry point was restored
before both kernel matrices and vet passed. No real test used that build.

For source cleanup the user authorized only the four source IDs already
observed in the ordinary stock scope. The runtime verifies the approved
review hash, every original state/queue/SDK evidence hash and both original
GET plan hashes before it can create a writer. The current production CLI
then repeats both GET plans and compares original sources and finals,
including provider IDs, sizes, hashes and ownership context. The mounted
owner gets the two original completed jobs with an exact cumulative cap of
four chunks and 262144 bytes. The test compares GC and purge receipts back
to those plans, then checks the original final IDs and bytes with a nil
writer and a fresh final-only kernel RO mount.

The approved real cleanup passed in 235.03s. All four soft-deletes and all
four permanent purges have confirmed receipts. The provider quota snapshots
around the two purges each show 131072 bytes returned, for 262144 bytes total.
The nil-writer audit independently observed the absence of the four original
source IDs, zero remaining manifest source references and the three original
final IDs and hashes. The actual current CLI cold RO mount read all 184021
final bytes and rejected writes with EROFS. Post-cleanup GET and FUSE checks
preserved non-budget evidence. The same owner and helper exited, the mount
was absent, OOM was false and the tmpfs credential was discarded.

The cleanup reached 4227281 reserved bytes out of 20000000 and 189 attempted
operations, including the original 1784660 bytes and 48 operations. The
unrelated historical test volume stayed byte-identical. The approved review
has been consumed. Its prior live preparation and both earlier auto-review
rejections are recorded in the [namespace report](ORDINARY_PUBLICATION_NAMESPACE.md).

A separate nil-writer runtime repeated both completed GC and both completed
purge CLI recovery actions in 118.41s. All four reported `phase=complete`.
State, queue and SDK evidence stayed byte-identical apart from the expected
read accounting, which reached 4595323/20000000 bytes and 211 attempted
operations. The runtime exited and discarded the temporary credential.
