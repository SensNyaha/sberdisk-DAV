# v112 — real-provider spool, FUSE parent fix and stock Transmission

Date: 2026-11-15. Development acceptance, not a full v1 release.

Follow-up: [v113](RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md) adds a controlled
real FUSE SIGKILL with mixed committed-source and acknowledged dirty data.
The observations below remain the v112 snapshot; no cleanup is implied.

## Confirmed production defect and fix

A fresh real Linux FUSE write created a local 64-KiB fixture but `fsync`
returned EIO. The immutable intent stayed in the volume manifest, while
the SDK journal contained no upload reservation. Independent authenticated
GETs showed HTTP 200 for the existing `chunkfs` directory and **HTTP 422**
for the nonexistent new volume's parent, both with successful TLS checks.

`SandboxWriter.Upload` checks for an existing destination before creating
its upload session. The observed provider does not treat listing a missing
parent as an empty listing. `createsFolders=true` in the subsequent session
request cannot repair that earlier metadata lookup.

`SberDiskAdapter` now ensures scoped parents in ancestor order before both
immutable and ordinary-final uploads. A mutex serializes directory setup
between concurrent volumes; only confirmed directories are cached. It
never creates a sandbox root implicitly. Ordinary rclone stays read-only.

Both HTTPS emulators now model missing-parent HTTP 422, explicit directory
creation and rejection of sessions under missing parents. The v94 SDK
regression explicitly asserts this real contract before its full
random-write/final/GC cycle. The former emulators incorrectly allowed
listing any nonexistent directory and had concealed this production gap.

The first failed FUSE namespace was preserved, including its pending
64-KiB immutable intent and local source records. It was not reset,
replayed or silently reconciled as successful. The fixed acceptance used
a fresh dedicated root and a separate persistent namespace/journal.

## Safe diagnosis and host-canary continuation

New SDK errors distinguish session transport, multipart transport,
response invariant and source failures without retaining session URLs,
response values or credentials. Fixed categories include DNS, deadline,
TLS trust/hostname/certificate validation and unexpected EOF. The raw
`url.Error` is not reachable through these sanitized errors. Existing
uncertain-upload and HTTP-status behavior remains available to callers.

`Client.ProbeUpload` performs exactly one bounded GET against the pinned
known session route, never follows redirects and never creates a session.
A real Go host probe returned **405, HTTP/2.0, verified TLS**. A 405 does
not by itself establish permission to mutate or a working upload contract.

The canary gained `health`, `setup` and `resume`. Resume refuses any
pending SDK session or existing final intent, independently verifies ALL
existing fixture chunks before the first possible new upload, and offers
only missing names to the SDK's create-only uploader. A complete repeated
resume produces zero uploads; corruption prevents all missing uploads.

### Actual Windows-host 9-MiB publication

In a second, independent scope, nine 1-MiB blocks uploaded and passed
independent remote readback. Preparation stopped at the final 99-byte
block with a generic error and **zero SDK pending markers**. A read-only
inventory confirmed exactly nine intact chunks and no final file. The
cause of that initial stop was not recoverable from its older diagnostic
output; no particular TLS/network/provider error is claimed retrospectively.

The guarded resume independently verified the nine existing chunks and
uploaded only the missing 99 bytes. All ten source objects then matched
their independent deterministic fixture.

The production bounded spool helper fetched and SHA-256-verified all
**9,437,283 bytes BEFORE** the final intent/session POST. Exactly one
ordinary final object was uploaded and independently downloaded and
checked against its trusted SHA-256 plus three Range reads. A separate
new Windows process repeated whole-file/Range verification successfully.
The ten source chunks remain; the old v111 uncertain scope was untouched.

```text
V111_LIVE_SOURCE_PREPARED_PASS bytes=9437283 chunks=10
V111_REMOTE_SOURCE_SPOOLED_BEFORE_POST_PASS bytes=9437283
V111_LIVE_SPOOLED_FINAL_SHA256_RANGE_PASS bytes=9437283
```

This proves the bounded disk-spool strategy on the actual provider for
this fixture. It does not prove large-file streaming above the 32-MiB
spool threshold, multipart-part resume or giant torrent acceptance.

## Actual Linux FUSE acceptance

The isolated runtime used 2 vCPU, 2 GiB RAM, swap disabled, a read-only
root filesystem and an ext4-backed named volume for persistent journals.
Only the SberDisk JWT was provisioned through stdin into a 0600 tmpfs file;
SSO cookies and browser profiles were not transferred. The JWT itself
is not cryptographically folder-scoped: the sandbox boundary is enforced
by the SDK/backend. Official-host DNS and verified TLS remained enabled.

On a fresh real root after the parent fix:

1. Create one new random 64-KiB file through the kernel FUSE mount using
   exclusive creation; explicit fsync and independent byte comparison pass.
2. Overwrite 4 KiB at byte offset 28,672, fsync and compare exact bytes.
3. Write 4 KiB at offset 131,072, leaving a sparse zero-filled gap;
   fsync and compare the resulting **135,168-byte** logical file.
4. Create a logical subdirectory and move the file into it. This exercises
   the persistent FUSE namespace, not the native provider move endpoint.
5. Fully unmount and start a new FUSE process on the same named-volume
   state. Read all bytes from the real cloud and compare with the independent
   ext4 fixture. The fresh cache reported two misses/two remote block reads.
6. Unmount, supply the independent full-file SHA-256/size, and publish one
   ordinary 135,168-byte final object through the production Linux Volume.
   Independent full remote final readback passes.

Fixture SHA-256:
`176d7ddbacb1cb3edadefb80238af149f95d1ebd1d379005a563867740a7fb8e`.

```text
V112_FIXED_REAL_FUSE_64K_FSYNC_BYTE_COMPARE_PASS
V112_REAL_FUSE_POSITIONAL_OVERWRITE_PASS
V112_REAL_FUSE_SPARSE_HOLE_132K_PASS
V112_REAL_FUSE_NAMESPACE_MOVE_PASS
V112_REAL_FUSE_REMOUNT_REMOTE_BYTE_COMPARE_PASS
CHUNKFS_V92_FINAL_INDEPENDENTLY_VERIFIED
```

Before source GC, FUSE reads still use immutable source blocks. Independent
ordinary-final verification is performed by `Volume.Finalize`; only the
post-GC/pruning read path uses the final object's Range API. Do not infer
post-GC FUSE acceptance from the pre-GC remount alone.

### Actual stock Transmission

`scripts/test_v112_real_transmission.sh` requires explicit live-test opt-in
and verifies the mount's `chunkfs-sberdisk-sandbox` source. It exclusively
reserves its fixture directory, creates a private **256-KiB** random torrent,
and runs unmodified Transmission against a loopback-only tracker/webseed.
DHT, PEX, local discovery, uTP and port mapping are disabled for this fixture.
The destination is the real SberDisk-backed FUSE mount, not a local emulator.

Transmission reported completion and exited. An explicit file fsync after
client exit and byte comparison with the independent seed both passed.
The same data passed full comparison after a fresh FUSE process restarted
on persistent state. This is a local-source torrent test with a real cloud
destination; it is not an Internet swarm benchmark.

```text
V112_REAL_PROVIDER_STOCK_TRANSMISSION_STARTED
V112_STOCK_TRANSMISSION_REAL_PROVIDER_FSYNC_BYTE_COMPARE_PASS
V112_REAL_TRANSMISSION_REMOUNT_REMOTE_BYTE_COMPARE_PASS
```

Torrent fixture SHA-256:
`55a124a55caa39e587dbf0ee35288334ce5ac27e231c854516b169b3bccc2676`.

After the fresh-process cloud comparison, the FUSE writer was unmounted.
The real production Linux finalizer published this torrent's **262,144-byte**
ordinary final object using the independent seed SHA-256. Its independent
full remote final readback passed. Both Linux volume manifests then had
`Final.Verified=true`, zero dirty records and no pending immutable intent;
the SDK journal had zero pending uploads. The 132-KiB file has two active
source blocks and one retired generation; the torrent has four source blocks.

The real-runtime cgroup values were `cpu.max=200000 100000`,
`memory.max=2147483648`, `memory.swap.max=0`. Observed peak was
**30,093,312 bytes** for these small live fixtures (the cloud emulator was
not in this container). This is not a prediction for large/concurrent torrents.
The durable namespace ledger recorded **2,760,704 reserved application
payload bytes**, 34 operations, against an unchanged 40,000,000-byte cap.
These are conservative application reservations, not NIC byte measurements.

### Actual quota observation

Before v112 writes, available capacity was 1,087,237,051,826 bytes; after
the host and Linux fixtures it was 1,087,217,321,196 bytes. The measured
**19,730,630-byte** difference equals the retained fixtures:

- Host sources plus ordinary final: 2 × 9,437,283 = 18,874,566 bytes.
- Linux sources: 7 × 65,536 = 458,752 bytes.
- Linux ordinary finals: 135,168 + 262,144 = 397,312 bytes.

Trash remained 115,956,433 bytes. No source deletion/quota reclamation is
implied: all these test sources were still retained at this measurement.

## Certificate hypothesis

No revoked-certificate failure was observed in these current checks.
Windows curl 8.21.0 uses Schannel here and returned `ssl_verify_result=0`
on the metadata and upload probes without disabling peer or revocation
checks. Schannel performs CRL checks by default according to the
[primary curl certificate documentation](https://curl.se/docs/sslcerts.html).
Go host probes, source uploads/downloads, 9-MiB final publication and Linux
real-provider FUSE also succeeded with default certificate verification.

The reproduced FUSE EIO was the missing-parent HTTP 422, not a TLS error.
The cause of the earlier v111 generic uncertain result remains unknown;
these observations do not retroactively diagnose that failed session or
guarantee every future certificate chain served by the provider.
No new TLS-verification bypass was enabled.

## Verification and preserved state

- Full root test/race/vet passed, plus Windows host cross-build.
- Linux chunkfuse module race tests and vet passed with strict-parent emulation.
- Ordinary and experimental rclone backend race/vet passed.
- Offline kernel FUSE + SDK HTTPS tests v97/v103/v106/v108/v110 passed
  with no selected skips under 2 CPU/2 GiB; cgroup peak 1,125,531,648 bytes.
- New tests cover fixed safe transport categories, redacted error chains,
  no POST replay after lost session/multipart responses, a single pinned
  nonredirecting probe, precise response-invariant diagnostics and guarded
  source resume without rewriting existing chunks.

A read-only exact-ID/size plan was prepared for **three 64-KiB** source
objects of the 132-KiB FUSE fixture (two active blocks and one retired
generation). Their independently verified ordinary final is to be kept.
Explicit user approval was requested before soft-delete; no approval or
deletion is implied by the plan. The plan excludes the separate host
fixture, Transmission source objects, old uncertain uploads and all other
account data. Permanent Trash deletion is not part of this request.

Private scope/receipt mappings are in ignored local run metadata and the
user's private store. Persistent Linux manifests/receipts remain in the
dedicated named volume. Never package those local run files, credentials,
profiles or private state into a source/release archive.

After both real final publications and all comparisons, no FUSE writer,
Transmission or webseed remained running. The dedicated test container was
stopped with its persistent volume retained; the tmpfs JWT copy is not
persisted. Further live checks must start the existing runtime and securely
provision the JWT again, without resetting namespace, budget or quarantine.

## Remaining acceptance work

- After explicit source-cleanup permission: verify exact-ID soft-delete,
  no source objects remaining for that file and post-GC final-only FUSE
  readback after restart. Measure quota/Trash without assuming reclamation.
- Controlled real-provider process crash/reconciliation and Transmission
  restart/resume; no blind replay of uncertain POSTs.
- Larger real streamed finals above 32 MiB, sustained traffic and concurrent
  torrents under the resource budgets. Small success does not prove 1 TB.
- Automatic browser SSO renewal, outbound-only remote-auth topology,
  production rclone RW integration and the remaining full v1 contract.
