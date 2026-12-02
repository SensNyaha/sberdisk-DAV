# Ordinary publication recovery and source cleanup

## Recover one sealed final with an unmounted CLI

Run `-action=recover-final -multi` with the original `-state`,
`-completion-queue`, and `-mountpoint` paths and the exact logical `-file`.
For SberDisk, supply the original sandbox, SDK journal, and transfer ledger
configuration. The command checks the queue binding, cleanup fence, and
original route, size, and SHA-256 seal. For an unverified final with a
confirmed original upload, it verifies every byte and reconciles the local
final record. An already verified final receives an identity preflight.
The command leaves the torrent job in its existing state and uses a nil
cloud writer. An ambiguous upload remains blocked.

The disk-backed CLI test restored the original manifest byte for byte,
preserved the blocked job and final bytes, and refused a changed seal or
write approval. The ordinary and legacy kernel crash cases, namespace
binding and cleanup regressions ran alongside the new test.
The focused Linux race run passed in 48.846s, with `go vet` and the CLI
build. This test used an offline provider and a real local filesystem.

The sealed `0c42f3f` CLI passed a real-provider recovery in 36.81s.
The original volume was mounted read-only as the source of a separate
copy. Only the selected 70001-byte final's `Verified` flag was cleared
in that copy to exercise the unverified-intent branch. The CLI used the
original queue seal and SDK owner receipt, verified the full SberDisk
file, and restored the selected manifest byte for byte. All other state,
queue and journal files matched the starting snapshot. The copied ledger
advanced from 3785758 bytes in 157 operations to 3855759 bytes in 158
operations within the original 20 MB limit. The original ledger matched
its snapshot. The runtime exited without OOM and discarded its temporary
credential. The injected fault was local to the copy.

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

## Target lookup refusal before upload

The sandbox uploader reserves the exact path before checking whether it is
already occupied. When the lookup fails before any upload POST, the SDK
reports a definite non-dispatch only after unlinking and syncing that
attempt's reservation. If release fails, the upload outcome stays
quarantined. If a session POST might have reached the provider, subsequent
failures also keep the reservation.

ChunkFS uses the existing locally refused upload path for this SDK result.
It removes its own unsent block or final intent and retains the staged
writes, existing source refs, and bound publication route. The admitted
ledger entry remains charged. A later explicit operation can proceed
through the ordinary create-only checks.

The loopback SDK regression failed on the previous implementation with
an uncertain ChunkFS intent after a GET 403. It passed with the change,
checking zero upload POSTs on refusal, the exact staged bytes after a
cold reopen, and successful source and ordinary final publication after
explicit retries. A separate SDK test forced journal release failure and
verified that a fresh writer refused the same path with zero network calls.
The focused ChunkFUSE race suite, including stock and SIGKILL tests,
passed in 40.424s. Both full root and rclone race suites, all three vet
checks, and the ChunkFUSE CLI build passed. The tests inject the lookup
failure offline.

The subsequent full default ChunkFUSE race suite on `e8390f2` passed in
1083.877s with 372 named passes and 69 gated skips. Vet and the CLI build
passed on the same source.

## Parent lookup failure before create

A parent directory is checked before its create POST and before
the file-upload session. If the initial lookup or the second
lookup inside mkdir fails, the SDK now marks that directory POST
as undispatched. ChunkFS can clear the upload intent through the
existing undispatched path and return the original GET error.
A failed response after a directory create is sent keeps the
file intent quarantined.

The verified-TLS loopback fixture covered both block sync and
ordinary final publication. With the old adapter, four exhausted
GET cases produced uncertain file intents despite zero create
and upload POSTs. With the change, each case preserved the
acknowledged bytes and a subsequent explicit attempt completed
one file upload. The two create-response failures retained their
intents and a second attempt sent no POST. No SDK file-upload
marker was created during the failed parent preparation.

The initial negative runner returned to normal after one
recoverable HTTP 502. The corrected fixture holds the failure
through the current lookup's GET retries. Its negative control
completed in 4.74s and four focused race repetitions passed in
20.838s. Full SDK and ChunkFS race passed in 74.792s and 183.742s.
Rclone race, both module vets and ChunkFUSE vet and CLI build
passed. The one-CPU, 2 GiB runner exited 0 with a 1236455424-byte
peak and zero memory events.

The first native run stopped at fixture setup because its
temporary journal lacked explicit 0700 permissions. After the
fixture correction, the Linux race recheck passed in 5.967s.
All six native VPS cases passed in 4.45s under invocation
`f2424b6ea0d9490588866198dadbc2e4` with half a CPU, 512 MiB,
an isolated network and credentials inaccessible. Peak was
7413760 bytes, every memory event was zero and its cgroup was
absent after exit 0. The terminal log SHA-256 is
`c13ebc5c5587239dba104d7fbec3cf522edd3aab351b18252ecdfcdc2e3e00cd`.

## Applied multipart before durable confirmation

The response test installs a request-scoped trace on the ordinary final
upload in the owned test process. It keeps the SDK's standard TLS transport.
It lets the SDK parse the successful multipart reply, then holds the first
response byte of the SDK's follow-up visibility GET. At this point the
original intent and full source digest are durable. An independent client
waits for the exact object within a bounded GET budget, reads the full final
and checks its ID and revision while the SDK still has no durable owner
receipt. Only after this proof does the parent SIGKILL the exact owned
process and detach its stale mount.

A fresh process with a nil writer mounts the same namespace, verifies sealed
reads from the preserved sources and observes the blocked job. A second
independent GET checks the same provider ID, revision and bytes. The pending
marker and unverified publication intent survive. The fixture charges both
independent bounded downloads in a separate observer ledger before the first
GET. Matching content without a durable caller receipt leaves the original
intent unresolved. An interruption during request creation or transmission
of a partial body is covered separately below.

The initial variant tried to hold the multipart response itself. The first
independent visibility GET returned 404, so that run failed before the
intended cut. A separate normal read-only rclone run later found the same
16507-byte file and matched every byte to the original. The original
failure and its unresolved marker are retained. Its terminal helper and
exact stale mount were checked, the mount was detached, and the idle
runtime exited with the temporary credential discarded.

The post-success visibility variant passed on the real provider in 98.14s.
The fixture verified 16507 final bytes and the same provider ID and revision
both before SIGKILL and after restart. The fresh FUSE owner had a nil writer,
read the original bytes from the five retained source blocks and returned
EROFS on write. The job stayed blocked with its original pending3 record,
unverified Volume intent and zero new final upload calls. The namespace
ledger reserved 114934 bytes across 24 attempts, plus 33016 bytes reserved
by the external observer. Used quota increased by 36987 bytes, the sum
of the five 4096-byte source blocks and the final. The helper processes
were terminal, the mount was absent, and the runtime exited with OOM=false
and the temporary credential discarded. Both offline matrices and the new
response case passed kernel race tests in 35.498s, together with vet.

## Interrupted session and partial multipart

Two additional fixtures target the early request boundaries. The session
cut observes the first response byte for the JSON session request on the
SDK's verified TLS upload connection. The owner dies before processing that
response or starting multipart. This observation does not identify a
provider-side session or establish that the server accepted it.

The body cut makes 32768 bytes of the 65573-byte file available, then holds
the remaining source bytes. It measures Linux `TCP_INFO` on the exact
multipart upload socket. The cut requires at least 24576 newly acknowledged
TCP bytes after the upload headers were written, with the SDK still waiting
for the rest of the source. The TCP count includes TLS and protocol overhead
and records transport progress. It does not establish the provider's
internal multipart state. Each cut uses an actual SIGKILL of the owned
FUSE process and waits for that process before detaching its stale mount.

The new nil-writer process opens the original queue, manifest and ledger,
reads the complete original source bytes through kernel FUSE and checks
denial of writes. The ordinary final intent remains unverified and the
pending3 marker still has no completed source digest. The job stays blocked
and no new final upload is called. An independent GET checks the complete
`files/` directory for visible output. The verified-TLS offline peer also
checks one final session and zero committed final bodies for each fixture.

The two new kernel cases, the post-success visibility case and the two
previous kernel matrices passed race in 47.683s. Vet and the live helper
build passed. The production transport uses its original configuration.

The real session cut passed in 124.20s. After restart the mounted owner
read the complete 16507-byte source from its five original chunks. The
independent listing showed an empty output directory. The original pending
record survived with zero final uploads during recovery. The transfer ledger
reserved 114934 of 5000000 bytes across 24 attempts, and used quota increased
by 20480 bytes, matching the five source chunks. The mount was absent and
the runtime exited with no OOM and a discarded tmpfs credential.

The real multipart body cut passed in 181.34s. The source delivered exactly
32768 of 65573 bytes, and the TCP acknowledgment counter increased by 33215
bytes on the upload connection. The runtime recorded no completed digest.
After restart the nil-writer mount read the entire original source, the
independent GET found an empty `files/` directory, and the pending record
and blocked job survived with zero new uploads. The durable ledger reserved
409674 of 5000000 bytes across 72 attempts. Used quota increased by 69632
bytes, matching the seventeen original chunks. The mount was absent and
the runtime exited with no OOM and a discarded tmpfs credential.

These two scopes retain their original chunks and unresolved intents. They
establish safe blocking and readable sources for the tested boundaries.
Automatic recovery of an unresolved server-side operation remains open.

## Resume when the owner receipt is already durable

For an unverified ordinary final intent, `RecoverFinal` now retires a
residual SDK pending3 marker if its owner, path, size, full source SHA and
original attempt time match the existing receipt for the exact provider ID.
The recovery stream must match the trusted size and SHA, and its close must
recheck the provider ID and available revision. The settlement operation
checks the original marker inode and both records again, syncs the original
receipt, and removes only that local marker. The namespace must exclusively
own the SDK journal and the original writer must have terminated.

No additional full read is needed to settle the marker. Existing network
and cumulative payload accounting wrap the recovery stream. The original
receipt survives and the completion worker records the verified final and
job normally. A crash after marker removal can still recover from that
receipt using the existing independent GET. A missing receipt, a different
owner, changed marker, wrong digest or failed identity check leaves the
original evidence protected. This path neither creates new receipts nor
replays a potentially executed mutation.

The fixture uses a real normal upload to produce the confirmed owner receipt.
It captures the original pending metadata while the SDK is checking
visibility, then reconstructs that marker after the upload returns and
before Volume verification. An actual SIGKILL follows reconstruction. The
fresh nil-writer helper exercises the production restart path against this
exact journal image. The fixture does not interrupt the SDK unlink syscall.

The fresh real-provider run passed in 130.72s with verified TLS. After
SIGKILL the nil-writer owner reopened the same namespace and completed the
job. Independent GET matched the original provider identity and all 16507
bytes. The fresh FUSE mount read the original data and rejected writes with
EROFS. The journal retained six original owner receipts with zero pending
markers. Recovery issued zero upload calls. The five source blocks and the
final were retained. The cumulative ledger reserved 131441 of 5000000 bytes
across 29 attempts. Used quota increased by 36987 bytes, matching those six
objects. Both helpers were terminal, the mount was absent, and the runtime
exited with OOM=false and the temporary credential discarded. Peak memory
was 29089792 bytes.

The first real run failed in the test while it read the job without the
queue lock. Its retained state already showed a completed job, a verified
final and zero pending markers. The test now reads under the queue lock and
reports the underlying error. That first scope remains recorded as a failed
run and was left intact. The passing run used a separate scope and ledger.

`go test -race -count=1 ./...` and `go vet ./...` passed in the root and
rclone modules. In chunkfuse, `go test -race -count=1` passed the legacy and
ordinary kernel crash matrices, the interrupted request and applied response
cases, and the confirmed-marker case in 44.375s. Focused ordinary SDK volume
and stock kernel regressions passed in 33.038s. Chunkfuse vet and the live
test build passed. The live case is `TestOrdinaryCompletionConfirmedMarkerRecoveryReal`.

Settlement applies to unverified ordinary final intents with both original
records. The next case covers the pre-SDK applied response with an
unresolved pending record.

## First byte of the multipart response

The separate fixture holds the production SDK's first-byte callback for
the one final multipart request on verified TLS. The queue has durable
file seals, the Volume has an unverified intent, and the SDK pending3
record contains the complete source SHA-256. The callback stays held while
an independent reader checks the provider ID, revision fields and full
file digest. Only that proof allows the fixture to record the crash boundary
and send SIGKILL to the original mounted owner. A failed observation still
stops the owned helper and detaches its mount after termination.

The nil-writer restart proves the original source bytes through kernel
FUSE, EROFS, the blocked job, and the exact retained pending record. The
independent GET repeats the final identity and byte proof and the helper
checks zero new final calls. The verified-TLS offline case passed in 3.19s.
Both legacy and ordinary matrices, the earlier request cuts, the post-upload
visibility cut and the confirmed-marker cut passed in the same 54.582s
race run. Vet and live test helper build passed.

For the fresh live case the observer's separate 33016-byte reservation
covers two full downloads. Its metadata budget permits 24 exact-path
visibility probes, with two seconds between 404 responses, and three
identity rechecks. The original real first-byte attempt remains failed on
HTTP 404. A later read on that scope matched the file. Live first-byte
acceptance requires the independent proof while the callback is held.

The fresh real run passed in 131.87s, and host checks and shutdown took
138.55s in total. Independent GET verified the same provider ID, revision
fields and all 16507 final bytes before SIGKILL and after restart. The nil
writer reopened the original source data through kernel FUSE, returned
EROFS on write, kept the job blocked and preserved the original pending3
record. Recovery made zero new final calls. Five original source receipts
and the cloud final were retained. The ledger was 114934/5000000/24 and
the separate observer reservation was 33016 bytes. Provider used quota
increased by 36987 bytes. Both helpers and the runtime exited, the mount
was absent, OOM was false and the tmpfs credential was discarded. Peak
memory was 29421568 bytes. This proves safe recovery for the observed
applied response. The unresolved pending operation remains quarantined.

## Exact ordinary source cleanup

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

## Four-source VPS deployment cleanup

The separate VPS deployment review with SHA-256
`fef995b2d8d8b168db9dff99af28ef6b37f3b2676f8724c0b6edce7d8d9b75bf`
is complete. Its terminal log confirms all four permanent purges and exactly
262144 bytes returned in both quota counters. The committed transaction has
four confirmed objects, and GET-only purge recovery passed.

A separate final-only cold mount read all 184021 bytes across the three
protected finals and returned EROFS for each. The owner exited 0, the mount
was absent and the non-budget evidence digest matched. Peak memory was
13406208 bytes with zero memory events. The cumulative ledger ended at
4210229 of 20000000 bytes over 170 operations. The test used a separate
scope from the earlier mounted cleanup described above.
