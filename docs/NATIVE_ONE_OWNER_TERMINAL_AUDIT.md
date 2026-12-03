# Native one-owner terminal evidence audit

2026-11-29, follow-up to `ad46499`. The current 1 GiB real-provider actor
uses the unchanged sealed `3486f84` binaries, scope suffix
`759ec30623794cd3`, invocation `c98bd4fafdc44d8184647fd4a2d53a02`.
No actor, mount, credential, policy or transfer ledger was restarted,
changed or reset by this tooling.

## Why a second collector is needed

The original private collector requires a live systemctl InvocationID even
after completion. The actual successful 512 MiB transient service now shows
LoadState=not-found, ActiveState=inactive, MainPID=0 and an empty InvocationID.
A successful transient unit may be unloaded before inspection. Its journal
still has the exact manager start and successful deactivation records.
A missing unit by itself is **not** a success proof.

The new collector checks current terminal state, absence of the cgroup
and mount, the exact action/runner/preflight/binary digests, and one complete
systemd journal lifecycle. PID 1 and actor invocation fields, a single boot,
the single start/terminal event and exact controller JSON are bound. An
unloaded successful unit needs that journal; a failed loaded unit remains
failed. Active units are refused before inventory or writes.

The collector writes only three exclusive mode-0600 files after the terminal
checks: `terminal-journal.jsonl`, `terminal-inventory.json` and
`terminal-review.json`. Do not run both collectors against the same parent.
An interrupted collection or existing output is a refusal, not permission
to erase files or replay. It requires a manifest and local ledger; a failure
before their creation requires a separate diagnostic review.

## Independent local acceptance

`audit_native_one_owner_lifecycle.py` consumes those sealed terminal files
and their independently recorded SHA-256 values plus the original action
SHA and invocation. It verifies the complete collected inventory, exact
terminal journal/controller/result, cumulative budget and resources,
final SHA/size/ownership, canonical GC/purge plan seals, exact original
current/retired source identities and confirmed effects, native upload,
soft-delete and both permanent-purge SDK records, quota delta and absence
of pending/superseded intents and active GC fence. The manifest's valid
post-GC state is Verified=true, Pruning=true, GCDone=true, GCKey empty,
not Pruning=false (see volume.go and finalize tests).

A local PASS is an evidence audit for this particular 1 GiB profile. It
does not make any API calls, establish current provider state, authorize
mutations, or accept v1 production. Independent normal rclone readback,
larger real tiers, recovery/endurance, final regression and deployment/auth
gates remain distinct.

### Original manifest proof after cleanup

The large lifecycle fixture writes the exact prepublication manifest
while the stock callback is held. The terminal audit matches its saved
SHA-256, volume, logical length, block size and staged record count.
The original current and retired references must match the keys and
SHA-256 digests in the independently verified cleanup inventory.
The snapshot remains available after GC removes those references from
the current manifest. Historical reports retain their original scope of
verification. Their audit reports the manifest snapshot as unverified.

The local Python suite ran 325 tests with two skips. The audit accepted
the exact manifest and rejected a missing snapshot, changed bytes,
a different volume or stage count, and changed or duplicate references.
The one-CPU, 2 GiB loopback kernel run passed the stock lifecycle in
226.09s and the injected HTTP 403 read failure in 52.62s under race.
The latter verified that the original manifest and source proof survived
kernel EIO with the callback held. Vet and mount teardown checks passed.
Peak memory was 693198848 bytes and memory events were zero.

Kernel race log SHA-256
`459eca58f46cc549da2a270a1c71eac2b76fac65a9d99f9b31b518a5933e7d35`.

## Execution (only after the existing actor is terminal)

The current isolated VPS audit-tool directory is
`/root/sberdav-rc-audit-20261129-ad46499`. It contains the collector,
auditor, terminal-proof helper and existing purge audit dependencies.
It is separate from the sealed actor and its state.

```sh
cd /root/sberdav-rc-audit-20261129-ad46499
P=/var/lib/sberdav-v1-lifecycle1g-759ec30623794cd3-live
A=dcd217de9306fe37dbf35a2d68b0ae0639e02a0a0c5532819007352f25868afb
I=c98bd4fafdc44d8184647fd4a2d53a02
python3 collect_native_one_owner_lifecycle.py "$P" --action-sha "$A" --invocation "$I"
# Use the two exact hashes printed by the successful collection:
python3 audit_native_one_owner_lifecycle.py "$P" --action-sha "$A" --invocation "$I" \
  --review-sha <collector-review-sha256> --inventory-sha <collector-inventory-sha256>
```

Record hashes outside the collected state. Do not execute the old collector
after the new collector. Do not rerun a consumed stock actor or resume any
uncertain upload from a mere filename/metadata match.

## Validation

- 21 independent audit regressions and 15 journal-proof regressions pass.
  These include changed source IDs/keys, purge receipts, plan seals,
  final owner, manifest flags, pending intents, quota, ledger reset,
  duplicate reports and cross-invocation journal evidence.
- Real read-only native controls: the earlier successful 512 MiB unit
  (unloaded) and failed 1 GiB unit (loaded) were both correctly identified
  from their exact journals. These controls check lifecycle identity,
  not a new provider acceptance or successful 1 GiB controller result.
- The active guard was tested against the running current unit and refused.
  No collector outputs were created in its parent.
- The existing 512 MiB terminal state independently matched canonical
  GC/purge plan hashes, 507 source receipts/Trash entries, 508 upload
  receipts and all 1014 purge records, and the final-only manifest schema.
  No provider calls or mutations were used.
- Current 1 GiB actor passed the old 63.3% failure point, with 66.1% observed
  over SSH, original invocation, zero restarts/memory events, 233684992-byte
  peak and 16143876059/64000000000 bytes/5644 operations at observation.
  Still active, no terminal result and no 1 GiB acceptance.

- Final Windows Python suite: 233 tests, 231 passed / 2 skipped / 0 failed.
