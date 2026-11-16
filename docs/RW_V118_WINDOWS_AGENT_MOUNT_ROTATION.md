# v118 — Windows mTLS agent and JWT replacement on an attached FUSE mount

Date: 2026-11-16. A native Windows agent served credentials to a Linux
consumer through Docker Desktop's private host gateway. A newly renewed
JWT restored a failed uncached read on the **same kernel mount and open
file descriptor**. This is controlled cross-OS integration, not Internet
dual-NAT/overlay or unattended scheduling acceptance.

## New production read-only mode

The experimental multi-file chunkfuse CLI now supports `-read-only` for
offline and guarded SberDisk mounts. It passes `ro` to the kernel through
go-fuse and creates no `SandboxWriter` for the live adapter. The flag
requires a multi-file mount and rejects write/delete approvals or other
actions. Existing RW mode retains the same default path/options.
For an existing experimental mount configuration, use `-multi -read-only`
and omit mutation-approval switches. Preserve its original block/file/stage
and transfer-cap parameters. Local state/ledger still need a writable private
audit directory even though kernel content operations and cloud writes are
read-only; attaching the preserved source volume readonly is a separate
protection used by this test.

An actual offline kernel-FUSE race test reads its fixture, then requires
EROFS for create, write-open, truncate, mkdir, rename and unlink. The
volume manifest stays byte-for-byte unchanged. Configuration tests reject
contradictory approvals and mutation actions. Full module race/vet,
production CLI build and auth compatibility tests passed.

## Preserving the old fixture

Automatic approval review rejected the first proposed runtime because it
would attach the retained v116 volume writable. That command did not run.
The safer approved execution attached the source volume **read-only** and
made a separate audit copy of namespace, SDK journal and transfer ledger
in the new v118 volume. Initial tree/ledger copies matched with `cmp`.

The audit copy retained the original 150,000,000-byte cap and 52,953,088
reserved-byte baseline; it was not initialized from zero. Only its local
read counter advanced. The original budget remained 52,953,088 bytes /
140 operations. Original/audit manifests had identical SHA-256 afterwards,
and their tree JSON matched. This audit fork is not a new writable cloud
namespace: the adapter has no SDK writer and the kernel mount is ro.

## Real Windows → Linux execution

The bounded Windows test used the production `NewAgentServer`, listening
only on **127.0.0.1**. A fresh test CA/server/client pair was created inside
the existing private Windows store. No system CA, firewall rule, persistent
service or scheduled task was installed. Only the consumer certificate/key
and CA certificate crossed to Linux tmpfs through stdin. **No JWT or SSO
profile was provisioned directly to the consumer.** The server key stayed
on Windows; the agent reads the protected working token file each time.

The Linux production `auth remote-pull` client connected to that native
Windows process through Docker Desktop gateway **192.168.65.254**, using
both certificate-chain verification and `agent.test` server-name validation.
A deliberately wrong name was rejected without creating a consumer token.
The first correct mTLS pull supplied a service JWT and allowed the guarded
real-provider read-only FUSE mount to open the existing v116 test file.

The test retained the mount and file descriptor throughout:

1. A 4-KiB read in source block 0 matched the independent local fixture.
   Write-open on the real mount returned EROFS.
2. The consumer's private tmpfs token was atomically replaced by an invalid
   local fixture value. Reading **uncached block 1** caused an actual
   metadata HTTP 401 and FUSE EIO. Cached content was not used to disguise
   the authentication failure.
3. The trusted-PC standard Windows helper performed normal headless SSO
   renewal, verified the new JWT and atomically updated the working store.
   An in-process hash comparison confirmed the value changed. The Windows
   agent was not restarted.
4. A second production mTLS pull delivered a JWT different from the first.
   The original FUSE descriptor then read the same formerly failing block,
   matching the independent fixture. The kernel mount ID was unchanged.

The consumer returned **exit 0 in 139.49 seconds**:

```text
CHUNKFS_PROVIDER_FAILURE http=401 uncertain=false stage=metadata cause=http
V118_REAL_RO_FUSE_INITIAL_READ_THEN_UNCACHED_401_EIO_PASS_WAITING_WINDOWS_RENEWAL
V118_WINDOWS_MTLS_NEW_JWT_SAME_KERNEL_MOUNT_FD_READ_RECOVERY_PASS reserved_before=52953088 reserved_after=53739520
--- PASS: TestV118RealMountedTokenRotationFromWindowsAgent (139.49s)
PASS
```

The native Windows agent independently recorded **two authenticated
requests** and exited cleanly after its private stop receipt (531.63 seconds
total lifetime). Its log included the expected rejected wrong-name TLS
handshake; no certificate validation was disabled. Public-provider TLS and
the Chrome sandbox stayed enabled. No MFA input or SSO data export occurred.

## Resources and closing checks

- Linux consumer: 2 CPU, 2 GiB, zero additional swap, read-only root;
  measured cgroup peak **28,807,168 bytes**. Native Windows Chrome/agent
  resource use is outside that Linux cgroup measurement.
- Audit ledger: **53,739,520 / 150,000,000** reserved payload bytes. The
  increment **786,432** is three pessimistic 256-KiB GET reservations,
  including the failed unauthorized read. These are not TLS wire bytes.
- Cache statistics: three misses, two retained entries, zero evictions;
  the failed fetch was not permanently cached.
- Available account quota before/after: **1,087,129,633,929 bytes**;
  Trash before/after: **115,956,433 bytes**. No provider file write, deletion,
  source pruning, cloud namespace creation or uncertain-upload replay.
- The original fixture was confirmed `RW=false` by Docker inspection.
  Consumer/mount processes were terminal before stopping its runtime;
  the mountpoint check returned 32 (not mounted). Tmpfs JWT/client keys were
  discarded; private non-secret audit/result volume and Windows receipts
  remain. Windows test PKI stays in the private store, not a release ZIP.

Focused kernel-RO race tests and full module race/vet passed; the full
module run took 52.054 seconds. Current `sberdisk-v118-chunkfuse` was built.

## Remaining limits

The controller explicitly invoked Windows renewal and consumer pulls; no
unattended scheduler was installed. The route was Docker Desktop on the
same physical PC, not two Internet-NAT hosts or a verified VPN mesh. Fresh
bootstrap, real SSO/MFA expiry cycles, persistent agent operation, ordinary
rclone RW and the rest of full v1 remain open. A controlled mounted-file
recovery does not establish all outage/concurrency/large-file behavior.
