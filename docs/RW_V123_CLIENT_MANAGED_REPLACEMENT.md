# v123 — SDK replacement with retained previous content

Date: 2026-11-16. Real SDK replacement passed in **50.05s**. This is a
client-managed non-atomic protocol built from previously observed upload
and rename operations. It does not establish server-side overwrite/CAS,
and `rclone Object.Update` is not enabled by this SDK-only milestone.

## SDK protocol

`SandboxWriter.ReplaceWithBackup(ctx, full, expectedID, mime, size, source)`
requires a persistent private journal and an existing regular file with
the caller's expected ID. It is confined to the dedicated SDK sandbox.

1. Stream-hash the original and confirm its ID, size and parent/basename
   before and after downloading. Save an exclusive private replacement plan.
2. Create a unique same-directory `.go-sberdisk-new-<transaction>.bin` using
   ordinary create-only Upload. Hash the source stream and independently
   download/verify the candidate before changing the original name.
3. Acquire durable reservations for target, candidate and backup names.
   Recheck the original content/identity and backup-name absence.
4. Rename the original to `.go-sberdisk-previous-<transaction>.bin`, verify
   its old ID/content, then rename the candidate to the original basename.
5. Independently verify both published new content and retained backup.
   Persist verified state, release path markers, then mark completion.

There is a window where the target name is absent between renames. The
method is not atomic across cloud names and does not claim protection
against independent external clients. Use exclusive access to the fixture
and a shared durable SDK journal. In-process Remove now also claims the
same path, preventing it from deleting the original during preparation.

No cloud delete or rollback is issued. Every failure after the initial
plan requires reconciliation, including failures before the first rename.
A lost rename response preserves all three reservations and the current
plan. A fresh writer refuses to start that target again. Another independent
replacement after verified completion archives the prior local receipt;
an outdated expected ID does not rotate that receipt or start an upload.

The private `.replacement` record contains paths, IDs, sizes, digests and
phase, but no JWT, upload session or signed URL. Updates are file-synced and
atomically renamed, with directory fsync on Linux, following existing SDK
journal conventions. Completed receipts use `.completed-replacement`.
Do not reset/delete these records to retry an uncertain operation.

`InspectReplacement(ctx, full)` performs GET-only identity/hash checks of
the involved names. It does not resume POST, clear markers or roll back.
Its public result omits paths and secrets; a false match flag means proof
is unavailable, not necessarily that the name is absent. Transport errors
are returned. A candidate digest may be unavailable if preparation failed
before its verified record was saved.

The mutation receipt returns current and backup SDK Entries to the caller;
as with other SDK Entries, transient download URLs must not be logged or
included in release artifacts. Private fixture results store only booleans,
sizes, counters, hashes and quota values.

## Actual SberDisk test

A fresh runtime used a new strictly named v123 disposable root. It created
a **65,549-byte** random original and replaced it with a **131,109-byte**
random candidate. All original/new fixture bytes were independently saved
before mutation. Default verified TLS remained enabled.

The test observed exactly two upload-session POSTs, two upload-file POSTs
(original and candidate) and two rename POSTs. The rename operations retained
the observed object IDs in this fixture. A fresh client prohibited POST on
both metadata and upload transports, inspected the completed transaction,
then downloaded new target and backup for independent byte-for-byte checks.
The candidate name was no longer present; both required versions remained.

```text
V123_ORIGINAL_CREATE_PASS
V123_REAL_REPLACEMENT_OLD_BACKUP_AND_NEW_TARGET_INDEPENDENT_BYTES_PASS_NO_DELETE
--- PASS: TestV123RealReplacementRetainsOriginal (50.05s)
```

- Available quota: **1,086,989,120,451 → 1,086,988,923,793** bytes. The
  **196,658-byte** decrease exactly equals original + new content.
- Deletion POSTs: **zero**. SDK pending path markers after success: **zero**.
- Runtime: 2 CPU / 2 GiB, no additional swap, read-only root. Measured
  cgroup memory peak **18,812,928 bytes**. This small fixture does not
  establish large-file memory/performance behavior.
- Test process exited 0 before stopping its idle sleep runtime. Runtime
  stop yielded exit 137 with OOMKilled=false and discarded the tmpfs JWT.
  Both cloud versions and the private non-secret result/journal volume remain.
- This storage test provisioned the service JWT through stdin into private
  tmpfs; it was not a new mTLS or browser-auth acceptance test.

## Offline validation and open work

SDK race/vet passed after final changes (8.231s). Tests cover verified
replacement, repeated independent generations/history, stale expected IDs,
candidate corruption, malformed active records, and Remove racing preparation.
For each rename, the mock applies the operation then returns HTTP 503:
a fresh writer remains blocked and GET-only inspection proves the retained
state without changing markers or replaying any POST.

Final broader regression also passed: complete root-module race/vet,
chunkfuse race/vet (55.895s), and both rclone backend packages' race/vet.
The same v123 mock cases additionally passed in a native Windows test
binary, including active-record replacement and completed-history archival.
Windows filesystem tests do not establish Linux directory-fsync guarantees.

The completed-receipt stale-ID check and same-writer Remove guard were added
after the real happy-path run and validated by these tests. Actual mid-rename
process crash/recovery, interrupted candidate-upload recovery, external
concurrent mutation, multi-GB replacement, rclone Update integration and full
v1 remain open. There is no automatic resume or backup pruning command.

## Durable rename intent, 2026-11-27

New replacements write a version 2 record and bind all three path
reservations to the transaction ID. The journal syncs
`old_rename_intent` before dispatching the original-to-backup rename and
`publish_rename_intent` before dispatching the candidate-to-target rename.
An inspection after an uncertain outcome reports the last saved intent.
Both intent phases continue to block mutation. Version 1 records remain
readable, including completed records from earlier releases.

Readback now also requires a stable provider revision when the first
metadata response includes one. A test changes the original revision
during download while keeping its path, ID, size and bytes. The SDK
stops before creating a transaction or sending a POST.

The two applied-then-503 tests check the intent and all three reservation
owners as each rename arrives. A fresh writer and GET-only inspection
preserve the exact journal, and the request counters prove zero replay.
Both regressions failed against the previous SDK. The corrected SDK race
suite passed in 30.941s. Both rclone backend race suites, vet for all three
packages, and the focused native Windows replacement tests passed. This
checkpoint used loopback fixtures. Cross-process exclusion, explicit
recovery and actual provider crash acceptance remain open.

## Local replacement guard, 2026-11-27

Independent replacement writers sharing the same private local journal
must lock the same target sidecar before checking the provider or reading,
archiving or creating the transaction record. A busy guard rejects the
operation before the first request. OS locking releases the guard on
process exit and preserves the sidecar inode across transactions. The
guard covers replacement owners using the shared journal. Independent
provider clients and operations with separate journals still require
exclusive access during replacement.

The regression failed against the intent-only SDK because the blocked
writer reached the provider. The root-module race suite, vet and command
builds passed with the guard. The reusable manifest-lock tests verified
exclusion between processes and release after process exit on Linux and
Windows. Focused Windows replacement tests and the Darwin ARM64
cross-build passed. Both rclone backend race suites and vet passed.
Explicit recovery and mid-rename crash acceptance on SberDisk remain open.

## Recovery of a published replacement, 2026-11-27

`InspectReplacement` returns the transaction ID alongside the phase and
the match results. Pass the exact ID and the same target to
`SandboxWriter.RecoverPublishedReplacement` with the original local
journal. The SDK takes the target guard, checks the version 2 record and
its path reservations, streams both published files through SHA-256, then
checks the parent listing for both exact objects and the absent candidate
name. The provider request path uses GET only. After proof, the SDK
records verification, releases the transaction's own reservations and
marks the transaction complete. Recovery can finish partial local
release and return the same receipt on a repeat call with fresh proof.

An unapplied publication, wrong transaction, foreign or missing
reservation, changed backup, reappearing candidate or failed directory
listing preserves the pending evidence. A failed directory listing with
HTTP 404 is distinct from a successful listing with an absent candidate.
The offline tests cover applied rename with lost response, rejection
before apply, both confirmed phases and partial local release. Earlier
stages and legacy version 1 transactions remain inspectable and require
operator review. Controlled provider crash acceptance remains open.

Use the same sandbox root and journal directory that the replacement
writer used. Supply the exact target path inside that sandbox. Inspect
returns JSON including `Transaction` and `Phase`. Recover verifies the
provider state again before reporting success and prints the transaction
and the two provider IDs. Both commands default to a ten-minute deadline
and accept `--timeout` to extend it for a full readback.

```sh
sberdisk replacement inspect --token-file "$TOKEN_FILE" --sandbox-root "$ROOT" \
  --journal-dir "$JOURNAL" --target "$TARGET"
sberdisk replacement recover --token-file "$TOKEN_FILE" --sandbox-root "$ROOT" \
  --journal-dir "$JOURNAL" --target "$TARGET" --transaction "$TRANSACTION"
```

Linux SDK, chunkmerge, CLI and both rclone backends passed the race and
vet checks. The Linux command build and native Windows CLI test passed.
Windows SDK runs in the default profile temp directory intermittently
returned `ERROR_DIR_NOT_EMPTY` during test cleanup. Ten focused runs with
temporary fixtures on the workspace volume passed with all fixtures removed.

A later generation now archives the preceding completed receipt after
checking the expected provider object and its stable readback. A crash
can leave both the archive and active record. The next writer compares
their exact bytes under the target guard and syncs the archive before
retiring the active record. A different archive preserves both files and
blocks cloud mutation. The fault regression failed against the previous
SDK. The corrected SDK and CLI race/vet checks and five focused Windows
runs with workspace temporary files passed.

## Resume after the original became the backup

`sberdisk replacement resume` can dispatch the candidate's first rename
to the final name from `old_rename_intent` or `old_renamed` in a v2
journal. Use the same token, root, journal, target and transaction options
as for `recover`. Keep exclusive access to the affected provider names
during the operation. The SDK takes the local target guard, checks all
three original reservations, verifies the backup and candidate in full,
then requires a fresh parent listing with both exact identities and a
vacant target. It saves the second intent before dispatch and checks the
full published layout before releasing the reservations.

If the second dispatch may already have happened, `resume` refuses it.
Use `recover` to recognize a fully published result through GET. An
unconfirmed first rename, an occupied target, changed content, missing
ownership proof or an older journal stops the operation with its evidence
intact. Offline tests cover a lost first response followed by a single
publication, both outcomes of a lost second response and refusal cases.

## Resume before the first rename

A new replacement upload records the candidate's provider ID, size and
source SHA-256 in a durable receipt owned by the replacement transaction.
In `preparing`, `replacement resume` requires this receipt and an exact
full candidate readback. A residual upload marker can be released after
the exact receipt, marker and cloud object agree. A missing receipt leaves
the transaction in quarantine.

In `candidate_verified` or `reserved`, the existing v2 journal already
contains both expected hashes and provider IDs. Resume verifies the
original and candidate in full and checks a fresh, complete parent listing
for their identities and the vacant backup name. A partially reserved
transaction may acquire its missing reservations. A foreign claim or
changed object stops the operation. Before the first rename, the SDK
saves its intent. It then verifies the backup and checks the candidate's
identity again before saving and sending the publication intent.

Use the same options as in the commands above, with `resume` and the
exact `--transaction`. If the first rename already has a durable intent,
the existing backup-and-vacancy proof determines whether publication can
continue. An earlier upload with an uncertain outcome and no confirmed
receipt stays quarantined. Legacy version 1 records remain inspectable.

Three focused SDK race repetitions passed in 8.035s. They covered
receipt-before-release, partially acquired reservations, a fully reserved
transaction, conflicting evidence and an uncertain first rename. The old
SDK refused the owned candidate cut. The fixed SDK, CLI and rclone RW
race suites and vet passed, with Linux CLI build and Windows SDK test
cross-build. Eight actual SIGKILL repetitions on a loopback provider
passed in 1.868s. The replacement child stopped after the durable
candidate receipt and before either rename. The observer resumed the
same transaction, preserved both exact IDs and contents, and observed
one upload, two renames and zero deletes in total. The real-provider
acceptance of the earlier phases remains open.

The same Linux binary passed three native VPS repetitions under
systemd at half a CPU and 256 MiB with zero swap. The unit had only
loopback, with the credential path hidden. Peak memory was 9306112
bytes and all memory events were zero. The test service and cgroup
exited, and production read-only kept PID 2123201 and zero restarts.
The native log SHA-256 is
`e5130f15056f809093a84f636a1ba976ebe87ca48874e000f063f26a7ddd9376`.

### Prepare the real-provider candidate receipt cut

`TestRealReplacementSIGKILLAfterCandidateReceipt` uses the scoped
verified-TLS transport and the cumulative 8 MiB and 128-operation
budget. The writer has one root creation, two upload sessions and
two multipart requests. The transport stops it by SIGKILL after the
exact candidate receipt is durable and before candidate readback.
At this point the original replacement record remains `preparing`
and the writer has no rename slot.

The observer reopens the original journal and proves the same receipt,
both full files and a vacant backup name with GET requests. It admits
the exact original-to-backup rename followed by the exact
candidate-to-target rename. Each attempted slot is recorded before
dispatch. A final GET-only reconciliation checks both retained files,
the completed transaction and the released reservations.

Six race repetitions of the loopback cut and transport gates passed
in 1.875s, with SDK vet passing. The ordered gate refused publication
before backup and refused a repeated request. The prepared binary
passed three more repetitions on the VPS at half a CPU and 256 MiB
with only loopback and the credential path hidden. Peak memory was
5591040 bytes with zero memory events. The live scope
`/_go_sberdisk_rwtest_v1replacecrash_f31db0896dca4097` is prepared
for a later provider preflight. Its runtime directory and service
were absent while the separate 1 GiB writer was active.

| Private result | SHA-256 |
| --- | --- |
| Prepared review | `b406414e6d208a3a6ec27aa22451b04450aaa99ec8ba92bdfe34fbc8483ada43` |
| Native test binary | `7a54d75cdff6731a3181aba08b3a22ccbac866e644a5c923886e82f869e2203d` |
| Native loopback log | `951f4ef98baf6a734eda24c23cc75f7bc9e59a6a679016620fed374195762f79` |

## Native interruption checks after rename

The native VPS test `TestRealReplacementSIGKILLAfterPublication` exercises
the cut after the second verified-TLS response has arrived and before the
SDK can receive it. The child durably records that response boundary and
its intent before killing its own process. The parent requires SIGKILL,
reopens the original private journal, independently proves both files and
uses a GET-only transport for recovery. Its application-payload and request
reservations start from the child's final totals. The test is one-use and
retains the exact attempts, boundary, journal and original cloud versions.
The fixture and its budget test compile and pass the focused offline race
and vet checks. The real-provider test has a separate explicit opt-in.

### Native real-provider acceptance after the second rename

Commit `555226a` passed `TestRealReplacementSIGKILLAfterPublication` in
16.74s on the one-vCPU VPS. The writer received a valid second rename
response over verified TLS and died by SIGKILL before returning it to the
SDK. The new observer found the original `publish_rename_intent` and all
three reservations. It verified the original 16401-byte backup and the
65712-byte target by exact provider ID and full SHA-256, confirmed the
candidate name was absent, and settled the same transaction. The cloud
retains both files and the local journal retains the completed record.

The independently audited writer ledger contained 29 attempts and
1132258 reserved bytes with one folder create, two sessions, two multipart
uploads and two renames. The observer made eight GETs, including two
payload reads. Cumulative reservation reached 1656546 of 8388608 bytes
in 37 of 128 attempts. The service exited zero, peaked at 49876992 bytes,
and recorded zero memory-limit and OOM events. The installed read-only
mount kept its PID and zero restarts. This fixture scope is consumed.

The private action hash is
`d6da8d6de84839caf3500d70503e7d90dd915597b7cce59022a865345a43d7d5`.
The transcript hash is
`21bef0587fa7557e25cbea30dfa456975719eebf23ba3290f28de3675d4389de`.
The independent audit hash is
`33b77db32b21509bb7422468f828ff28936aa203f43bc9a431cf794c7513c3d8`.
### Native real-provider acceptance after the first rename

The sibling test `TestRealReplacementSIGKILLAfterBackup` used a separate
fresh scope and withheld the first successful rename response. Its observer
starts with the exact carried writer budget. It allows a single POST for
the original candidate ID and exact final-name request body. Once that
slot is used, it performs GET-only settlement and rechecks the retained
backup and final. The offline admission test refuses another ID, a changed
body or a second publication attempt.

The real VPS test on `fe95a8f` passed in 22.30s. The writer's 25
attempts reserved 870069 bytes through the first rename. It died by
SIGKILL with its `old_rename_intent` and three reservations intact.
The observer confirmed the backup and candidate, sent one exact
candidate-to-target rename, then verified both provider IDs and full
SHA-256 values through GET. Independent auditing matched the original
16401-byte and 65712-byte fixture hashes. It found one observer POST,
24 GETs of which six carried payload, and a completed local journal.
The cumulative ledger reached 2442978 of 8388608 bytes in 50 of 128
attempts. The VPS service peaked at 49844224 bytes, exited zero with
zero OOM events, and left the installed mount running at its original
PID. The fresh scope is consumed with both files retained.

Action SHA-256 `33fbfdf96520c529ec2b4175a8238782db1f47a93a8629f3ddef41a136aab12d`.
Terminal SHA-256 `c9458066da858a74de2948e7e821e3d065f95aa0471fd3544ee4d9e230411441`.
Independent audit SHA-256 `b9761318702438bced43df0593a93f740f68fe3354685bffb638163258269798`.

### Read-only recovery after the candidate-receipt cut

The fresh candidate-receipt scope
`/_go_sberdisk_rwtest_v1replacecrash_6661403471634310` stopped after the
second rename POST was accepted but not yet visible to the original observer.
That actor was retained; neither rename was replayed. A separately built CLI
used the sealed plan SHA-256
`70a66f7516b1c1316546556a4d6e09a5a086bcbabe366902c6d29e24c8a0cd3f` and a
mutation-blocked `NewReadOnly` client. Independent inspection found the new
target ID `1537132087`, size `65712`, SHA-256
`4dafaa5d08eb1a99142c0245449bd4a26e7c23d830a7af4176b0e106b463d3a7`, and the
original backup ID `1537132033`, size `16401`, SHA-256
`6d49335db326d5202de13e1b1e2c23a96a0634b72947f3235df126dcadc4cd31`. The
candidate name and original target identity were absent. Exact namespace and
both full payloads were rechecked during `replacement recover`; the local
journal reached `complete` and all three pending markers were released. The
read-only transport makes cloud mutation impossible during both commands.

The sealed admission, boundary, writer-attempt and observer-attempt hashes
remained unchanged. The recovery receipt SHA-256 is
`130074657d76cfe092c73c78ebb1f3839e6598edaf7ded1d1b017bc6cab94afb`; captured
inspection JSON SHA-256 is
`b0a4f0f7c24d363c0b3d26ea9e8bf045f165c418e2c0a7240081019a0fec5622`. No cloud
cleanup or quota change was attempted. The test mount was absent and production
read-only remained on PID `2123201` with zero restarts. This accepts the
candidate-receipt cut only; remaining crash boundaries, shared-client races
and production acceptance remain open.
