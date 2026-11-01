# v41 — unattended, fail-closed pre-VPS release acceptance

Date: 2026-11-01. All testing ran on the authorized development
computer. No VPS modification, cloud write, JWT disclosure or live
mount change.

## One-command acceptance

```powershell
.\scripts\test_v41_release_gate.ps1 -CheckExistingLiveMount
```

To run offline-only on a machine without an existing production
SberDisk FUSE mount, omit `-CheckExistingLiveMount`.

The script allows **only** the verified prebuilt image
`sberdisk-ro-webdav:v35-config-verified`, and requires its
current local Docker image ID to match the release's independent
v36 manifest. It rejects substitute images and mismatched
checksums. It is read/test-only; it never calls Compose up,
pull, build or Docker mount.

## Automated checks and measured results

1. Local image ID matches trusted export manifest: PASS.
2. v24 redacted upload protocol evidence gate: PASS.
3. v35 secure RO Compose configuration including injected unsafe
   configurations: PASS (2 unittest methods, 11 variants).
4. v37 pinned no-build/no-pull Compose and mutation matrix:
   PASS (2 unittest methods, 10 variants).
5. v38 full OCI layer checksum, archive SHA-256 and corruption
   detection: PASS (3 unittest methods).
6. v39 **actual rootless image** with synthetic 8 MiB source:
   SHA-256 full GET, six exact 206 ranges, eight simultaneous
   seeks, invalid 416, HEAD, 401 anonymous and denied writes:
   PASS.
7. v40 (explicit `-CheckExistingLiveMount`): `fuse.rclone ro`
   before and after three bounded root listings, no OOM kills:
   PASS.

Final observed marker:
`V41_PRE_VPS_AUTOMATED_TEST_GATE_PASS`.

All resource-intensive media tests are local, `--network none`
and use neither public cloud tokens nor provider data.

## Important non-guarantees

This release gate does not attest TLS termination or reverse-proxy
config on a future VPS, the current validity of the cloud JWT for
a newly started WebDAV gateway, the Media Station X device's
handling of HTTP Basic, 1 TB media serving performance, or
actual installation on target hardware.

The live RO root listing may have been served from rclone cache;
it is not the same as independently verifying the SberDisk API.
A real public launch still requires operator approval, HTTPS
configuration and manual client compatibility tests.

The experimental RW backend remains excluded from the RO
gateway binary, and unknown upload sessions remain quarantined.
