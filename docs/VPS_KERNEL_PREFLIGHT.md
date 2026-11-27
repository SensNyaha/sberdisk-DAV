# Offline kernel preflight for Docker and VPS

This preflight tests Linux kernel FUSE and stock Transmission against a
loopback SberDisk emulator. Docker uses 2 vCPU and 2 GiB RAM. A transient
systemd service on the VPS can use an explicit 1 or 2 vCPU profile with
2 GiB RAM. Both modes require a network namespace with only loopback.

## Run on Linux Docker

Prerequisites: Docker Engine with cgroup v2, /dev/fuse, an available
local test image built from `integrations/chunkfuse/testdata/v103.Dockerfile`
and previously populated Go module/build caches. Do not pass live
environment settings or mount credential/state directories. The image
contains Go and stock Transmission tools; no cloud credentials.

From the repository root, select an exact reviewed commit:

```sh
commit="$(git rev-parse HEAD)"
out="$(pwd)/dist/kernel-preflight-$commit"
mkdir -p "$(dirname "$out")"
mkdir "$out"
git archive --format=tar -o "$out/source.tar" "$commit"
sha256sum "$out/source.tar" > "$out/source.sha256"
docker run --name "sberdisk-preflight-$commit" \
  --network none --cpus 2 --memory 2g \
  --cap-add SYS_ADMIN --device /dev/fuse \
  --security-opt apparmor=unconfined \
  -v "$out:/artifacts" \
  --mount type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod \
  --mount type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build \
  go-sberdisk-v103-torrent:test sh -c '
    mkdir /src && tar -xf /artifacts/source.tar -C /src &&
    cd /src/integrations/chunkfuse &&
    sh testdata/vps_kernel_preflight.sh'
```

Use the disposable test image only; the elevated capability is necessary for
the isolated FUSE fixture, not a recommended production-container policy.
If mandatory dependencies or cached modules are absent, the preflight fails
rather than using external networking. Use a fresh output directory and
container name for a new attempt; retain prior failures.

## Run on a native Linux VPS

Prepare a Linux amd64 bundle from the same Git snapshot using the cached
builder above. Replace the command after the image name with the following.

```sh
sh -ec '
  mkdir /src && tar -xf /artifacts/source.tar -C /src
  cd /src/integrations/chunkfuse
  export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local CGO_ENABLED=1
  go version > /artifacts/go-version.txt
  go vet . > /artifacts/vet.log 2>&1
  go build -trimpath -o /artifacts/owner .
  go test -race -trimpath -c -o /artifacts/chunkfuse.test .
  cp testdata/vps_kernel_preflight.sh /artifacts/
  cd /artifacts
  go version -m owner > owner-build-info.txt
  go version -m chunkfuse.test > test-build-info.txt
  sha256sum owner chunkfuse.test vps_kernel_preflight.sh > SHA256SUMS
'
```

Transfer the two executables, the runner and `SHA256SUMS` over SSH to a
fresh root-owned directory with mode `0700` on the VPS data filesystem.
Verify the transferred hashes there. On Ubuntu 24.04 the runtime tools
come from the `transmission-cli` and `fuse3` packages. The VPS uses the
prebuilt executables directly.

Run the unit as root for the isolated FUSE fixtures. In the example,
`$bundle` is the fresh absolute directory and the preflight has one vCPU.
Choose a fresh unit name for another run. Adapt the hidden paths to the
deployed credential, configuration, executable and mount paths.

```sh
cd "$bundle"
sha256sum -c SHA256SUMS
chmod 0700 owner chunkfuse.test vps_kernel_preflight.sh
systemd-run --wait --collect --pipe --unit=sberdav-kernel-preflight \
  -p PrivateNetwork=yes -p PrivateMounts=yes -p PrivateTmp=yes \
  -p ProtectHome=yes -p CPUQuota=100% -p MemoryMax=2G -p MemorySwapMax=0 \
  -p RuntimeMaxSec=15min -p TemporaryFileSystem=/mnt:ro \
  -p 'InaccessiblePaths=/run/sberdav-credentials /etc/sberdav /opt/sberdav' \
  /bin/sh "$bundle/vps_kernel_preflight.sh" --native "$bundle" 1
```

For the two-vCPU profile use `CPUQuota=200%` and pass `2` as the last
argument. The runner reads the effective settings from the unit's cgroup
and writes evidence to `$bundle/kernel-preflight`. Test files live under
that directory on the data filesystem.

## Required evidence

The runner checks cgroup v2 limits, loopback-only networking and absence of
SberDisk environment configuration. The Docker run builds the Linux CLI and
runs vet. The native run verifies the prebuilt bundle. Both test:

- stock Transmission SIGKILL/restart and cold SHA;
- GC and permanent-purge pending fences permitting only read-only kernel mounts;
- cold completion binding without a completion worker;
- stock single/multifile ordinary completion through SDK TLS emulator;
- owned purge worker and cold finals.

Each mandatory test must explicitly report PASS (a skipped mandatory test is
not acceptance). The last record must be `OFFLINE_VPS_KERNEL_PREFLIGHT_PASS`.
Check exit code 0 from Docker or the transient unit, six lines in
`kernel-preflight/required.tsv`, and the recorded cgroup memory events.
For Docker, also confirm `OOMKilled=false`.
The runner checks OOM event counters, records the peak, and deliberately
does not turn cache pressure into a claim of unlimited headroom.

The remaining real SberDisk 1 GiB, real cleanup and actual VPS/credentials/
systemd acceptance are independent gates. The experimental writable
ChunkFUSE path is not equivalent to production RW rclone/WebDAV support.

## 2026-11-24 verified reference run

Immutable source `193032d`, archive SHA-256
`8b4d942aa7a9ed7c447508025e60b256a5be9875e46885ca2bbdd0a8d5b542fc`.
The new runner was copied separately into the evidence directory and its
SHA-256 matched the tracked script:
`ea6b2303c8e8580d36c2876a2037d66c7796f01a99b9ba127eeb1dda8f9c8698`.

The network-isolated Docker run used Go 1.26.10 linux/amd64,
2 vCPU and 2 GiB. All six required top-level tests passed under
Race Detector; inspection of the logs found no skipped tests.
The runner also built and vetted the CLI.

| Required test | Time, seconds |
| --- | ---: |
| Stock Transmission SIGKILL and resume | 28.44 |
| GC pending fence kernel RO | 0.32 |
| Purge pending fence kernel RO | 3.32 |
| Cold completion binding without worker | 0.25 |
| Stock single and multifile automatic completion | 10.12 |
| Owner purge worker, kernel mount and cold finals | 4.54 |

Both single-file and multifile automatic completion emitted explicit
open-FD read and write-EROFS success markers. The restarted Transmission
reused ten pieces and verified its complete 8388608-byte file.
The entire container ran about 64 seconds and exited 0, OOMKilled=false.

Cgroup peak: 296480768 bytes. Final low/high/max/oom/oom_kill/
oom_group_kill counters all zero. The separate negative tests refused
an unexpected SBERDISK environment setting and a one-CPU limit.

Artifacts retained under `dist/193032d-vps-kernel-regression/`:

| Artifact | SHA-256 |
| --- | --- |
| kernel-preflight/owner | bd2f3d2701fb7bd89e5cce504212fc48c9ee7f18f3b911fe2ad94bff229c6875 |
| kernel-preflight/required.tsv | 93ba48e78df9b1a096dc136e88fc9c7886dd3a8a80cfef1bf89dfe1abf5faba8 |
| kernel-preflight/memory-peak.txt | 81e8518edc98772cfc33313b7b889a6e2beff75fefc2a542840e056a4e971b48 |
| kernel-preflight/memory-after.txt | 28fe05a1d7b8467a03fb54454f7b6a130fab752864d0454f5f6c4a4b6ce307f2 |
| kernel-preflight/status.txt | efa70f345ecdcc193d9dc4ee203df4d665c3354612b5c0134cb1fd7e1637ea26 |

This reference run is on the development machine's Linux Docker kernel,
not the target VPS. It does not replace the larger endurance run,
real-provider tests, production service deployment or live quota evidence.

## 2026-11-27 — native Ubuntu 24.04 VPS checkpoint

The VPS has one vCPU and 4 GB of RAM. Linux reports 4102388 KiB in
`MemTotal`. The six required race tests passed under a transient systemd
unit capped at one vCPU and 2 GiB, with swap disabled and work files on ext4.
They exercised the native kernel with stock Transmission 4.0.5 and the
loopback fixture. The cgroup peak was 138522624 bytes, with zero memory
limit and OOM events. The same runner passed all six tests under the
existing two-vCPU Docker profile. The Docker peak of 614912000 bytes
includes compilation.

On the VPS, a two-vCPU request against a one-vCPU quota and a run with the
host network were both rejected before any test started. The test unit
could not see the mounted account, its config or its token. The existing
read-only service stayed active at the same PID with zero restarts.

The bundle was built using Go 1.26.10 from `cddf370`; the updated runner
was copied separately and verified against the workspace file. Linux
ChunkFUSE vet and CLI build passed.

| Evidence | SHA-256 |
| --- | --- |
| Source archive | `97ed278b1fe84826b9aff4b7fc75da92169888ee2aa74e3a2317694530902a1e` |
| Owner CLI | `5bcc7af2070138a353eaa25f738dc82083e03d61ab0f8079d5aabc907aaad533` |
| Race suite | `769654a880e414cabc7023e7d50997e251cac2977494f6e6754542797341f58f` |
| Runner | `0e9bfe29758d47ad400bb7600659ea8f6df335ddfe553aa244dcd1db847b1bc0` |
| VPS `required.tsv` | `93ba48e78df9b1a096dc136e88fc9c7886dd3a8a80cfef1bf89dfe1abf5faba8` |
| VPS `memory-after.txt` | `28fe05a1d7b8467a03fb54454f7b6a130fab752864d0454f5f6c4a4b6ce307f2` |

The VPS live read-only rclone checkpoint is recorded separately in the
[release audit](RELEASE_STATUS.md). Live Torrent Storage publication,
cleanup and endurance on the VPS remain open.
