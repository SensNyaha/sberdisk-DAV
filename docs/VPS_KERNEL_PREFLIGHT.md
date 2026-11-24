# Offline VPS kernel preflight

This is a bounded, credential-free **preflight**, not production approval.
It tests the selected Linux kernel FUSE and stock Transmission paths under
the intended VPS resource limits (2 vCPU, 2 GiB RAM). It does not install
anything on a VPS, use account credentials, or reach SberDisk.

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

## Required evidence

The runner checks cgroup v2 limits, loopback-only networking and absence of
SberDisk environment configuration. It builds a current Linux CLI with
`-trimpath`, records Go version/build info/SHA-256, runs vet, and tests:

- stock Transmission SIGKILL/restart and cold SHA;
- GC and permanent-purge pending fences permitting only read-only kernel mounts;
- cold completion binding without a completion worker;
- stock single/multifile ordinary completion through SDK TLS emulator;
- owned purge worker and cold finals.

Each mandatory test must explicitly report PASS (a skipped mandatory test is
not acceptance). The last record must be `OFFLINE_VPS_KERNEL_PREFLIGHT_PASS`;
also check Docker exit code 0, `OOMKilled=false`, six lines in
`kernel-preflight/required.tsv`, and the recorded cgroup memory events.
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
