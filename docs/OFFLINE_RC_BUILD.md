# Internal offline RC binary build and audit

Status: **offline build accepted**, not a production-ready or public release.
The writable torrent path remains the guarded ChunkFUSE implementation.
The production rclone SberDisk plugin is read-only; the experimental RW
plugin is a separate, sandbox-constrained test component.

## Reproduction (Linux Docker)

Use the local test image, prepopulated module/build caches, and a fresh
output directory. No provider token, browser profile, application state,
external network, or privileged capability is required.

From the repository root:

```sh
commit="$(git rev-parse HEAD)"
out="$(pwd)/dist/rc-build-$commit"
mkdir -p "$(dirname "$out")"
mkdir "$out"
git archive --format=tar -o "$out/source.tar" "$commit"
sha256sum "$out/source.tar" > "$out/source.sha256"
docker run --name "sberdisk-rc-build-$commit" \
  --network none --cpus 2 --memory 2g \
  -e GOPATH=/go -e GOCACHE=/root/.cache/go-build \
  -v "$out:/artifacts" \
  --mount type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod \
  --mount type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build \
  go-sberdisk-v103-torrent:test sh -c '
    mkdir /src && tar -xf /artifacts/source.tar -C /src &&
    cd /src && sh scripts/build_offline_rc.sh'
python3 scripts/audit_offline_rc_build.py "$out/rc-build"
```

The build requires Go 1.26.10, Linux/amd64, CGO, offline caches and rclone
module v1.75.2. It produces a matching host and two plugins from one immutable
source tree and toolchain. The separate host has no embedded SberDisk
provider. RO plugin registers only `sberdisk`; the separate experimental
RW plugin registers `sberdisk_rw_test` and its imported read-only delegate
`sberdisk`. Never load the experimental plugin in a production RO process.
The actual dynamically loaded providers are verified without credentials.

The independent Python audit requires explicit terminal success, an exact
six-file binary allowlist, SHA-256 and ELF64/amd64 identity, exact Go build
settings, rclone dependency version and checksum, separate provider
registration evidence, dynamic dependency logs and zero observed OOM
counters. It validates retained evidence; it is not a cryptographic signature
or independent rebuild. Use only artifacts produced by a trusted build.
The build directory is **not** a distribution archive; never copy its
temporary HOME/config directory or arbitrary evidence into a release.
Public licensing/third-party notices and actual VPS compatibility remain
separate gates.

## 2026-11-24 reference evidence

Sealed code `a2cd5b0`, source archive SHA-256
`6b8e31ead9214a1b76d402ed20e8a660c47c61ca003db977f2dff00f0a40a3b2`.
The new build runner was staged separately from that sealed code, with SHA
`9c195446cdee0a786fb89b6756eb3803f90eb3afc0ce8d9ac658890409596c05`.
Original first attempt retained at `dist/a2cd5b0-sealed-regression/rc-build`:
the initial symmetric plugin-registration assertion was wrong, because
the experimental RW package imports the RO implementation. The build
runner and audit were corrected to require the actual asymmetric contract.
Second attempt in `dist/a2cd5b0-rc-build-v2/` exited 0, OOMKilled=false.
All six binary hashes match the first build byte-for-byte in the same
environment and cached toolchain (not cross-host reproducibility evidence).

| Artifact | SHA-256 |
| --- | --- |
| bin/rclone | 575e9b8f47592f6ab821d2ccd75efc2ce20820cee5ba57bee8690c108e348793 |
| bin/sberdisk-auth | 3c8047dfe382c0ce797c6418590c0631f26a9497e025ab30bb52a5bc4907d056 |
| bin/sberdisk-chunkfuse | bd2f3d2701fb7bd89e5cce504212fc48c9ee7f18f3b911fe2ad94bff229c6875 |
| bin/sberdisk-chunkmerge | 736811c673864568003bbafa6e5d5a46c820e4717f1f0c38452e34a86411eaf4 |
| plugins-ro/librcloneplugin_backend_sberdisk.so | daea32461de527a23c012326dd32160810dee3bab2e7f0dca545d3f81ef0a1e8 |
| plugins-rw-test/librcloneplugin_backend_sberdisk_rw_test.so | c11e9e4bd1352d45d4b8326f0dca63fb959e584c9b35e7a82e3d16e75a6b8016 |

`audit-result.json` SHA-256:
`7fed10ad9d60f57305ba9aa9226223e046aef866d9d6ae85a7d59796a806c1eb`.
Build log SHA-256:
`f515ed88db2a9dbc913b1f4b218f9a2c64641a4668144d220214f27b5d6bb789`.
Go reports the custom rclone host as `v1.75.2-DEV`; exact module dependency
v1.75.2 and its checksum match host and both plugins. Upstream rclone
reports missing overview documentation for the custom providers, but
registration and tests succeed; do not describe the output as warning-free.
Second-run memory peak 395096064 bytes; all cgroup max/OOM events zero.
14 independent audit tests passed, including corrupted binary, extra
artifact, unsafe manifest path, incorrect backend isolation, wrong
toolchain/module and missing/positive OOM counter.

No VPS deployment, provider access or production authorization occurred.
