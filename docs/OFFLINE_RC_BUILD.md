# Internal offline RC binary build and audit

Status: **offline build accepted**, not a production-ready or public release.
The writable torrent path remains the guarded ChunkFUSE implementation.
The production rclone SberDisk plugin is read-only; the experimental RW
plugin is a separate, sandbox-constrained test component.

## 2026-12-14 deployment artifact from hosted-green `723f380`

Hosted run [49212665711](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49212665711)
passed all eight jobs for `723f380c454100f9e71413312ebe5e54ac075a16`,
including the independent A/B reproducible-package job. One additional local
build produced a retained deployment artifact for that exact commit, without
repeating the full regression or A/B test. Its sealed source has 953 files;
the existing pinned Go 1.26.11 builder ran with networking disabled, two CPU
and 2 GiB limits, and a fresh task-owned cache. The first attempt failed on
the old cache's filesystem ACL; that failed log/state is preserved. The fresh
build passed the independent six-binary, provider-isolation, dependency,
memory-event and archive checks, with zero OOM events.

The ZIP is 59,408,589 bytes, SHA-256
`e905e78aaa9ea27b7ff0324a9ee088dd1211a8f9cba192814dd64397bf05a24e`.
All six binary/plugin hashes are identical to the earlier `4edb11c` build;
the intervening changes affect tests, documentation and CI, not production
Go source or module dependencies. The new archive binds the artifact to the
exact hosted-green source. This does not claim local repetition of the A/B
build or independent equality with an unavailable hosted ZIP.

The standard `stage-ro` tool installed the RO pair into the inactive VPS
directory `/opt/sberdav/releases/723f380c454100f9e71413312ebe5e54ac075a16`.
Independent remote SHA checks match the retained manifest:

| File | SHA-256 |
| --- | --- |
| rclone | `486091bc7ad1f57c3fbed5fc3f7e7b87ded1ac509876103d7e6aa855a58ae424` |
| RO plugin | `e4ad8b92f6f2ef85e4c763da7f4a7a880c1eb09471c6d916cdff2df8a1da5354` |

Production `/mnt/sberdisk` remains the original RO mount, PID 2123201 and
zero restarts. No service, credential or release selector was changed.
The uploaded ZIP and three exact temporary staging-script copies were
removed after local evidence retention; `df` free space increased by
59,461,632 bytes to 11,795,542,016 bytes (72% used). Persistent release
files account for about 59 MB of net SSD growth. Evidence, failure logs,
container states, source archive, ZIP and remote `release.json` are in ignored
`dist/rc-deploy-723f380-v2-20261214/` (first attempt lacks the `v2` suffix).
The manifest remains `production_accepted=false`; actual rollout, rollback,
authorization and remaining real-provider acceptance are open.

## 2026-12-13 internal candidate from `4edb11c`

The sealed archive for commit `4edb11c1a6f0c86b14b61bb983f0708c2c298bb2`
passed the private-content audit: 953 files, 9,175,040 bytes, SHA-256
`ab7059d5bdf5dba7f123dacdfe77e621a3de45d50b1d7e1bcd886af5325b447e`.
Two Linux/amd64 builds used the pinned Go 1.26.11 Trixie image
`sha256:e38b9d87c900de416a12351135e18daa9e477a79faa60fcb108f9b8279b85f8c`.
Dependency download used the checksummed module graph; both compiler
containers ran with networking disabled, one CPU, 2 GiB RAM and no swap.
All six binary/plugin hashes matched across builds. Their cgroup memory peaks
were 904,482,816 and 397,189,120 bytes; all OOM counters were zero. Two
independent 59,395,095-byte ZIP assemblies matched byte-for-byte, SHA-256
`fce5da4d322399317dbbe74902b5c582c0addf41788ac4a4f67ec1e3e1f5b774`.
The local package verifier passed. Evidence is retained in ignored
`dist/rc-current-4edb11c/`. The manifest correctly remains
`production_accepted=false`; hosted CI, publication, deployment and rollback
are still open.

The VPS had 12,073,508,864 bytes free before the build and 11,410,440,192
after the second assembly (71% to 73% used). Available RAM after the build was
2,569,113,600 bytes, swap remained off, and production `/mnt/sberdisk` stayed
read-only at PID 2123201 with zero restarts.
After the ZIP and complete build evidence were copied and verified locally,
the exact 771,239,404-byte `/var/tmp` build tree and its unused builder image
were removed. `df` free space rose by 790,732,800 bytes to 12,082,262,016
(71% used). The shared Docker build cache (3.797 GB, 2.72 GB reclaimable) was
left intact; no broad Docker prune was run.

## 2026-12-13 internal candidate from `b0f1574`

The sealed source archive for `b0f15743c966c8e96bd631875e72cdd9a93eac9f`
passed the private-content audit: 952 files, 9,144,320 bytes, SHA-256
`14aa4b34552a7a2bed8d4bfd92b4a2c5b97bf18547b1b70f3ff223cababa54da`.
Six Linux/amd64 binaries were built with pinned Go image
`sha256:ff4c919f3ee4aa8f1711320d9a3a0fcd3e4966811c74b7d7b041073bc173da05`,
network disabled, CPU limited to 25% and memory limited to 1.5 GiB. The audit
passed checksums, ELF/ABI and plugin isolation; peak memory was 882,028,544
bytes and OOM events were zero. Two independent package assemblies matched at
59,386,301 bytes, SHA-256
`90a869f4c8b6f8b8ff9493619ae6d265d7adf01759bc66a61ee6dd1c73cba899`.
This verifies the internal offline artifact only: hosted CI, real-provider
purge/quota checks and production acceptance remain open. After copying and
verifying outputs locally, the exact completed remote build tree was removed;
`df` showed 544,047,104 bytes freed. Detailed logs and outputs are retained
under ignored `dist/rc-current-b0f15743c966c8e96bd631875e72cdd9a93eac9f/`.

## 2026-12-13 internal candidate from `1eb669e`

The sealed source archive for `1eb669e280d26d8bf77287f964d9e530308f8bb6`
passed the private-content audit: 952 files, 9,154,560 bytes, SHA-256
`82a9b5b78c640c7c53b220ca2801b287554de4dab05ab2c4b62a68a70631b8d9`. Two
independent builds used the already-installed Go image
`sha256:ff4c919f3ee4aa8f1711320d9a3a0fcd3e4966811c74b7d7b041073bc173da05`,
network disabled, 25% CPU and 1.5 GiB RAM with swap disabled. Both passed the
binary/ABI/plugin-isolation audit and their six `SHA256SUMS` files matched.
Cgroup peaks were 587,591,680 and 405,458,944 bytes; all OOM counters were
zero. Two independently assembled packages matched byte-for-byte at
59,390,312 bytes, SHA-256
`07efa51f8f11c9c6a24047d015d1218b35138bc85391d42be41df6a035d3b83d`.
The manifest records `production_accepted=false`; this is internal RC evidence,
not hosted CI or production acceptance. The rclone host emitted its known
missing overview-data diagnostics for the two custom providers; package and
plugin-isolation audits passed.

The build started with 11,882,827,776 bytes free (72% used) and ended at
11,520,839,680 bytes free (73%). After copying and hash-verifying the package
and non-secret audit evidence under ignored
`dist/rc-current-1eb669e280d26d8bf77287f964d9e530308f8bb6/`, the two exact
completed remote build directories were removed. `df` then measured
11,891,851,264 bytes free (72%), a net reclaim of 371,011,584 bytes from the
pre-cleanup sample. The reusable module/build caches and Docker image/cache
were retained. Production `/mnt/sberdisk` stayed read-only at PID 2123201 with
zero restarts.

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

The current build requires Go 1.26.11, Linux/amd64, CGO, offline caches and
rclone module v1.75.2. It produces a matching host and two plugins from one immutable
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

For commits containing the hosted artifact-upload step, a successful
`offline-rc-package` job uploads the byte-reproducible ZIP, package report and
`SHA256SUMS` as `sberdav-internal-rc-<commit>` for 14 days. This is an internal
candidate only; its manifest keeps `production_accepted=false`.

## 2026-12-05 Linux candidate from d7b7b78

This candidate adds the read-only queue lock for proof-only cleanup
reviews. The source archive SHA-256 is
`942eecdc8cae3dfb3e25e5135185c55f120a8ce999525c34f69654afef1a3b92`.
Formatting, full race, vet and six Linux binaries passed in the
isolated one-vCPU, 2 GiB container. The race reports include 1179 root,
73 rclone and 628 ChunkFUSE passes, with 15, two and 106 respective
skips. ChunkFUSE took 1564.316s, including the mandatory read-only
queue fixture. The peak was 1200623616 bytes with zero memory events.
The exact-source race executable also passed the fixture on the VPS.
[Native regression](SHARED_STAGING_TWO_STOCK_LIVE.md#separate-get-only-review-of-the-beta-sources).

Two assemblies reproduced 58913713 bytes with SHA-256
`53d48c9c713ed432cba5c4db7eaca9c83b0a1a1b04317ac06f4e078ee6f3da2a`.
Independent verification matched all six ELF binaries. An initial
packaging wrapper transcribed one extra character in the runner SHA-256
and stopped before writing an archive. Packaging with the exact runner
digest succeeded. The network-disabled extraction verified the CLI,
isolated rclone plugin registration and synthetic credential import.
rclone emitted its existing provider overview warnings and the smoke
container exited zero. The archived owner SHA-256 is
`2aab99f6f0c1dc2e7a752a1ab275b08530802645ae7712032180e5b8ab8ff97f`.

## 2026-12-05 Linux candidate from e5f8d61

This candidate adds durable progress markers for large mounted purge.
From source SHA-256 `4030be19340d9213435de9c69d3ab5bd27a31e91f6ce810e0d6ddbec48091681`,
the one-vCPU, 2 GiB offline container passed formatting, race, vet,
and the six-artifact Linux build. The race reports include 1179 root,
73 rclone and 627 ChunkFUSE passes, with 15, two and 106 respective
skips. ChunkFUSE race took 1757.113s. Peak memory was 1187000320 bytes
with zero memory events. The independent build audit matched all six
binaries, including owner SHA-256
`6fd94d32ea2b8090ebf1a1dc52169ddd6c100a42c0908dcce89b6d81caa94632`.

Two packages reproduced 58911198 bytes and SHA-256
`ce5a720a90b9bcffe27c18c95ab9a9bdad58c70fa546e46dc27ae665f5dafedd`.
The ZIP verifier matched the build, source inventory and separate
plugin pairings. Extracted executables passed the network-disabled
CLI, plugin registration and synthetic credential import checks.
rclone emitted its existing provider overview warnings and the smoke
container exited zero. The successor `d7b7b78` also passed the full
regression with the read-only queue fixture gated explicitly.

## 2026-12-04 Linux candidate from f561b07

The candidate includes the GET-only audit for an interrupted owned GC
and independent proof, effect and result deadlines for large mounted
purge. Its source archive SHA-256 is
`52e1d97e5612f7e256f998f431496db1f83ec6b82dacaff5f1b8490080bfc875`.
The same isolated one-vCPU, 2 GiB container passed formatting, race,
vet and the Linux build. The race logs recorded 1179 root, 73 rclone
and 627 ChunkFUSE passes, with 15, two and 106 respective skips.
ChunkFUSE took 2023.494s. The container exited zero after 2382.79s,
with 1748619264 bytes of peak memory and zero memory events.

Two assemblies from the verified build produced 58905687 bytes with
SHA-256 `7f4adffa9145897d8ed09f72865d9c472aeb0acf9861f4be8940849e5390f445`.
The independent archive verifier matched six binaries and 928 source
files. A network-disabled extraction verified executable modes, the
ChunkFUSE CLI, separate rclone plugin registration and synthetic token
import. rclone emitted the existing provider overview warnings and the
smoke exited zero. The archived ChunkFUSE owner SHA-256 is
`9c22721b935cdd4d38edb404932c60fab771bb92db67abf05b0738764719cdfa`.
The same binary passed a native offline sparse-file write,
cold read and EROFS smoke and was used for the separate 14-source
continuation on the VPS.
[Native evidence](ORDINARY_LARGE_FILE_TIER.md#independent-phase-limits-for-large-mounted-purge).

## 2026-12-04 Linux candidate from 9176b9d

This candidate adds the offline `increase-transfer-limit` command. The
archived owner SHA-256 is
`13472ba0ebb9295154a9034c4d39657abe29567197f1f7ad699180bb02c8d2dc`,
the same build used for the eight local CLI checks on the target VPS.

The sealed source archive SHA-256 is
`f1bded82413fe25983c3ed45186009d7108d1ff16e250edd4b96bcc8615a8cde`.
It passed formatting, race and vet in a network-isolated one-vCPU,
2 GiB container. The race logs recorded 1179 root, 73 rclone and 625
ChunkFUSE passes, with 15, two and 105 respective skips. ChunkFUSE took
1700.968s. The peak was 1474949120 bytes with zero memory events. The
runner then stopped with exit 2 before building because its container
omitted `GOCACHE`. Its original output is retained.

A separate one-vCPU, 2 GiB build used the same source hash and explicit
`GOCACHE`. It passed the six-binary audit and exited zero, with peak
574005248 bytes and zero memory events. Two ZIP assemblies produced the
same 58895380 bytes with SHA-256
`3a43f7f6af2e9affa4746982d92f87aa6990c80e6b421629ba201e7ae24bdaaa`.
The independent ZIP audit matched all six binaries and 927 source files.
After extraction, the CLI exposed the new action and ledger SHA flag,
both rclone plugins registered in their separate roles, and synthetic
credential import passed. rclone emitted the existing provider overview
warning while the smoke process exited zero.

## 2026-12-04 Linux candidate from c2642da

This candidate adds phase timings for slow ordinary FUSE reads. Formatting,
race, vet and six binary builds passed. The audit counted 1179 root,
73 rclone and 624 ChunkFUSE race passes, including subtests, with
respective skip counts of 15, two and 105. The one-CPU container exited 0
under a 2 GiB limit, with a peak of 1684484096 bytes and zero memory events.

Two assemblies produced the same 58883692-byte
`go-sberdisk-dav-rc-c2642da-linux-amd64.zip` with SHA-256
`5ded20012d314d7cbfcd1c05f49aef16dc03586ea835423c7326e655e8531455`.
The audit matched 925 source files and six binary digests. The extracted
ChunkFUSE binary has the same SHA-256 as the owner built for the native
offline timing test. The two rclone plugin registrations and synthetic
credential import passed after extraction. rclone emitted the provider
overview warning and the offline smoke run exited 0.

## 2026-12-04 Linux candidate from 5be78aa

This candidate admits the reviewed larger transfer ledger for ordinary
files over 1 GiB. Formatting, race, vet and six binary builds passed.
The audit counted 1179 root, 73 rclone and 623 ChunkFUSE race passes,
including subtests, with respective skip counts of 15, two and 105.
The one-CPU container with a 2 GiB limit exited 0 with a peak of
1239183360 bytes and zero memory events.

Two assemblies produced the same 58878233-byte
`go-sberdisk-dav-rc-5be78aa-linux-amd64.zip` with SHA-256
`4ec5e1e767cc6f28aa2b6da5c37c5aa8c75547fecee1d8fccd6bebaaffdcbc29`.
The audit matched 924 source files and six binary digests. The extracted
CLI advertised the 96 GB ceiling, both plugin registrations and the
synthetic credential import passed. rclone emitted the provider overview
warning and the offline smoke run exited 0.

## 2026-12-04 Linux candidate from dd22653

This candidate keeps quarantined volumes out of shared staging pressure
selection. Formatting, race, vet and six binary builds passed. The audit
counted 1178 root, 73 rclone and 622 ChunkFUSE race passes, including
subtests, with respective skip counts of 15, two and 105. The one-CPU
container with a 2 GiB limit exited 0 at a peak of 1477251072 bytes and
zero memory events.

Two assemblies produced the same 58872889-byte
`go-sberdisk-dav-rc-dd22653-linux-amd64.zip` with SHA-256
`91e6514ccf042b1e5fcc3c3762fbf31ac4f07f3e378993298d1d972ffeee2355`.
The audit matched 924 source files and six binary digests. A fresh offline
extraction checked the two rclone plugins, ChunkFUSE help and synthetic
credential import with its empty private guard. rclone emitted the
provider overview warning and the smoke run exited 0.

## 2026-12-04 Linux candidate from 1f21c9e

This candidate includes cancellable staging admission for file I/O. The
sealed source passed formatting, race, vet and six binary builds. The
audit counted 1178 root, 73 rclone and 621 ChunkFUSE race passes, including
subtests, with respective skip counts of 15, two and 105. The one-CPU
container with a 2 GiB limit exited 0 with no memory events at a peak of
1269805056 bytes.

Two assemblies produced the same 58868462-byte
`go-sberdisk-dav-rc-1f21c9e-linux-amd64.zip` with SHA-256
`b9cfbcde74a23f4534e1913f958a61505686c65e012904ca1151a6c5b97eb605`.
The independent audit matched 924 source files and six binaries. The
extraction smoke checked the separate rclone plugins, ChunkFUSE help and
synthetic credential import. rclone emitted its provider overview warning
and the smoke container exited 0.

## 2026-12-04 Linux candidate from 6bb7f9f

This candidate includes the ChunkFUSE file-range check before staging
admission. The full offline suite passed formatting, race, vet and six
binary builds. The audit counted 1178 root, 73 rclone and 620 ChunkFUSE
race passes, including subtests, with respective skip counts of 15, two
and 105. The kernel range regression passed in that suite. On one CPU
and 2 GiB the container exited 0 with a peak of 1190912000 bytes and no
memory events.

Two assemblies produced the same 58867816-byte
`go-sberdisk-dav-rc-6bb7f9f-linux-amd64.zip` with SHA-256
`d7003d05ce6a79988f62967c91159d48253cc15ad61061080630c6879be1a009`.
The audit matched 924 source files and six binaries. A fresh extraction
tested both rclone plugins separately, ChunkFUSE help, and synthetic JWT
import with an empty private guard. rclone emitted its provider overview
warning and the offline smoke run exited 0.

## 2026-12-04 Windows tools from 91ada95

Two Go 1.26.10 builds produced identical Windows executables. The native
Windows suite passed 252 cases and skipped six. It covered the old token
being replaced during renewal or provider verification, cancellation while
waiting for a credential writer, import and inspection, rclone read-only
registration and copy, and three-piece torrent verification.

Two assemblies produced the same 26351537-byte archive
`go-sberdisk-dav-tools-91ada95-windows-amd64.zip`. A fresh extraction ran
all three executables and the independent archive audit matched all seven
members to the manifest. The test credentials were synthetic.

| Windows candidate | SHA-256 |
| --- | --- |
| Source archive | `1deb2717f692ee5f230bb9a35064a0163ea08f92b858f1cf51819fbc07014158` |
| Native test report | `babb4a533033ee336ff4bf270b1c88632b26331403fbeec41a9cbe537b06b691` |
| Windows ZIP | `60df2905051c89a7689c406699eb06e56a293618ae293e00ee5bd5736a80a9df` |

The focused Linux run reproduced both original renewal failures and passed
96 race checks of the three regressions. The full auth, CLI and SDK race
suites, vet and CLI build passed with a peak of 330321920 bytes and zero
memory events. The first container exited before tests because its offline
dependency cache was absent. The rerun used the existing read-only cache.
Live SSO rotation remains a separate check.

### Linux candidate from the same source

The sealed `91ada95` source passed formatting, race, vet and the six-binary
build. The audit counted 1178 root, 73 rclone and 620 ChunkFUSE race passes,
including subtests, with respective skip counts of 15, two and 105. The
offline one-CPU container exited 0 with a 2 GiB limit and zero memory
events at a peak of 1186603008 bytes.

Two assemblies produced the same 58865855-byte
`go-sberdisk-dav-rc-91ada95-linux-amd64.zip` with SHA-256
`cdebffec108a59a8a085f2821fc3e70c7bcecee10bc114acc8d0e608e29acf99`.
The independent audit matched 924 source files and all six binaries.
The extraction loaded the two rclone plugins separately and ran ChunkFUSE
help. The packaged auth CLI imported and inspected a synthetic JWT.
The log redacted its value and the mode-0600 guard was empty. rclone
emitted its known provider overview warning and the smoke run exited 0.

## 2026-12-04 Linux candidate from c44f6e8

The exact source with serialized volume manifest accounting passed 1174
root, 73 rclone and 619 ChunkFUSE race checks, including subtests. The
respective skip counts were 15, two and 105. Formatting, vet and the
six-binary build passed. The one-CPU container exited 0 with a 2 GiB limit,
no network and no memory events at a peak of 1199493120 bytes. The source
archive SHA-256 was
`8113cf5baf733aa23a74a69ca8818a6866aac22bf1ca5df17229b10f40da6f83`.

Two assemblies produced the same 58854277-byte
`go-sberdisk-dav-rc-c44f6e8-linux-amd64.zip` with SHA-256
`b21bbdc24616b5b50f36ed09a840fd0245cb9faa15bf5447e1c74f7abd109cdf`.
The audit matched 924 source files and all six binaries. A fresh extraction
loaded both rclone plugins separately and ran the ChunkFUSE CLI help.
rclone emitted its known provider overview warning and returned the expected
provider registry. The smoke container exited 0.

## 2026-12-04 Windows tools from 7df4d17

Two Go 1.26.10 builds produced identical Windows executables. Native
Windows checks passed 249 cases with six skips, including credential
import, the canceled renewal waiters, the read-only rclone backend, a full
local copy and three-piece torrent verification. The first native run
failed the two chunkmerge cases at Go's default cache permissions. The
same sealed source and executables passed after setting `GOCACHE` to a
writable workspace directory. The first result is retained with SHA-256
`880e708df3a083bf3ac3d68c6ec317da7d95083049a7a4a01ebce664828b0b4e`.

Two assemblies produced the same 26344072-byte archive
`go-sberdisk-dav-tools-7df4d17-windows-amd64.zip`. A fresh extraction ran
the three executables and the independent archive check matched all seven
members to the manifest and native report.

| Windows candidate | SHA-256 |
| --- | --- |
| Source archive | `7ea8c04658673ae7cbb51c70bdcadd5bc97be327d0daf2516759a375af3f5e2b` |
| Native test report | `1b2bb92fc046c2256ce1c75afa07d7a254ac91f38bb566820c96b6abb0a5ba50` |
| Windows ZIP | `b116c301e6643d947ded139345051addfc23de42680d400a94e938e86e20e7bd` |

### Linux candidate from the same source

The sealed `7df4d17` source passed formatting, race, vet and the six-binary
build. The audit counted 1175 root passes, 73 rclone passes and 620 ChunkFUSE
passes, including subtests, with respective skip counts of 15, two and 105.
The offline one-CPU container exited 0 with a 2 GiB limit and no memory
events at a peak of 1267621888 bytes.

Two packaging runs produced the same 58857633-byte
`go-sberdisk-dav-rc-7df4d17-linux-amd64.zip` with SHA-256
`9230ccdd8b36b1aa180ec5fcf1ae4a3e493e2509a88549d500612185605071af`.
The audit matched 924 source files and all six binaries. A fresh extraction
confirmed separate rclone plugin registration and ChunkFUSE CLI help.
rclone emitted its known provider overview warning and the smoke run
exited 0.

## 2026-12-04 Linux candidate from 41da745

The sealed `41da745` source passed formatting, race and vet in all three
modules with Go 1.26.10. The audit counted 1173 root passes, 73 rclone
passes and 619 ChunkFUSE passes, including subtests. The respective
skip counts were 15, two and 105. The suite covered kernel stock
Transmission, interrupted completion, ENOSPC and both namespace write
regressions. The network-disabled one-CPU container
exited 0 with a 2 GiB limit and no memory events at a peak of 1197154304 bytes.

Two packaging runs produced the same 58853594-byte
`go-sberdisk-dav-rc-41da745-linux-amd64.zip` with SHA-256
`66db8ac458c232b0ad0ec908231d68bff217a553c23f6043d8bccce77a2d5aae`.
The audit matched 924 source files and six binary hashes to the build.
A separate extraction loaded each rclone plugin and the ChunkFUSE CLI.

The preceding `c08d3d1` tree passed the same full Linux profile with 618
ChunkFUSE passes. Its owner SHA-256 matches the sealed `c08d3d1` binary in
the active native 3 GiB stock test. The regression exited 0 with zero
memory events and a peak of 1352916992 bytes.
[VPS profile](ORDINARY_LARGE_FILE_TIER.md#admit-the-next-native-3-gib-stock-publication).

## 2026-12-04 Linux candidate from 9429f76

The sealed `9429f76` source passed formatting, race and vet across the
root, rclone and ChunkFUSE modules with Go 1.26.10. The audit counted
1173, 73 and 617 passes respectively, including subtests. The respective
skip counts were 15, two and 105. The required kernel tests covered stock
Transmission resume, completion recovery after SIGKILL, staged writes,
automatic finalization and ownership-checked cleanup. Docker recorded
exit 0 with one CPU, 2 GiB, disabled networking and no memory events at
a peak of 1200570368 bytes.

Two packaging runs produced the same 58837037-byte ZIP
`go-sberdisk-dav-rc-9429f76-linux-amd64.zip` with SHA-256
`a465bf02f8c9e8e65674bee5d18d47b351f5a72e7d6bee4f78e284a6eda783ae`.
The audit matched 924 source files and six binary hashes to the build.
A fresh extraction loaded each rclone plugin separately and found the
ChunkFUSE recovery option. The predecessor `eb2b28e` also passed its
full Linux regression and six-binary build. Both runs were offline.

## 2026-12-03 Linux and Windows candidates from 3157722

Both candidates use one immutable source archive. The Linux build audit
matched all six executable and plugin hashes. Two ZIP assemblies
produced the same 58797450 bytes. An isolated Linux extraction loaded
the read-only and test rclone plugins separately and found
`recover-acknowledged-block` in the packaged FUSE help. The root and
rclone race and vet stages passed with 1165 and 73 race passes and
15 and 2 skips respectively, counting subtests. ChunkFUSE passed 617
checks with 105 opt-in skips in 1722.949s. The kernel cases included
stock Transmission restart, staged-write recovery, automatic publication,
owned cleanup and recovery from a read failure. The container used one
CPU, 2 GiB and zero swap. It exited successfully at a peak of 1774190592
bytes, with zero memory events. The regression's rebuild matched all six
ZIP binaries byte-for-byte by SHA-256.

The Windows tools built twice byte-for-byte on Go 1.26.10, and two ZIP
assemblies produced the same 26341086 bytes. The extracted binaries
started natively. The smoke tests verified synthetic JWT import and
preservation on invalid input, three pieces of an independent 32771-byte
torrent, read-only rclone registration and a byte-for-byte local copy.
The focused Windows SDK passed 170 cases, including recovery of the
acknowledged upload receipt. The auth, CLI and rclone suites passed
34, 8 and 28 cases respectively across the two runs. Both runs retained
an intermittent Windows `TempDir` removal failure in different suites.
The failing lines occurred during cleanup after the test assertions.

The upstream rclone v1.75.2 registry looks up overview YAML in its
embedded table when registering an external backend. Both candidates
still emit the resulting overview diagnostic. The same processes
successfully list the intended providers.

On the target VPS the verified Linux ZIP staged the exact rclone host and
read-only plugin in a separate directory. A transient service with no
external network or credential access loaded the plugin and copied the
32771-byte fixture with the original SHA-256. The staged pair contained
no experimental writer plugin. The production read-only mount kept PID
2123201 and zero restarts.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `96d67ad21ec53110367ee3d6be67a0cb2351d31459f2385f4208910b3d3f92d7` |
| Linux ZIP | `eb55fb041928e9c3150a5d6b43686af2d6095e6f824aff468c8244dc4fdc62b1` |
| Windows ZIP | `97e0964a8ed95d5c6df6a59611bcc6882f1824a840a066b9ed5f52a7a6ad3395` |
| Linux extraction runner | `16ee78390406cf08fb418feaf9fbb41fe4b1c23a6f9d4424b0f26e3a47f89b10` |
| Complete Linux regression runner | `985ee48042dc93ced75f5766582c01fd23ac284c1a5e9785dca10a33144356ab` |
| ChunkFUSE race log | `e2ba22237f7bb78e5204bb5bf8d6382522199a4d0e2d1a69c2563f10e5f70676` |
| Terminal Linux regression audit | `af9c1ff8c850a5de001acf5478cdd89d506813946d06e919b21564e4b0941a34` |
| Windows native checks, first attempt | `e566c3ba9699c7b26e80a48062a6500c870bfd2baa41e2f944a3cef7040b5ff1` |
| Windows native checks, second attempt | `164c5d516aa4035a469679ad5bfc02bdcb75f3f5957b8d3817fecf8bbfee34df` |
| Target VPS read-only pair smoke | `0fb43f3150bb0f44c796b8051d4862a8f41d32d36d53db4f2937486c75719e44` |

After the regression container exits, capture its terminal output and
the required runtime fields. The audit checks the format, race and vet
stages, requires named kernel tests to pass, and compares the rebuilt
artifacts with the exact archived source and ZIP.

```sh
out=dist/3157722-v1-regression
container=sberdisk-v1-regression-3157722
docker logs "$container" > "$out/runner.log" 2>&1
docker inspect --format '{"container_id":{{json .Id}},"status":{{json .State.Status}},"running":{{json .State.Running}},"exit_code":{{json .State.ExitCode}},"oom_killed":{{json .State.OOMKilled}},"network_mode":{{json .HostConfig.NetworkMode}},"cpu_nanocores":{{json .HostConfig.NanoCpus}},"memory_bytes":{{json .HostConfig.Memory}},"memory_and_swap_bytes":{{json .HostConfig.MemorySwap}},"devices":{{json .HostConfig.Devices}}}' \
  "$container" > "$out/container.json"
python3 scripts/audit_offline_regression.py "$out" dist/go-sberdisk-dav-rc-3157722-linux-amd64.zip \
  --archive-sha256 eb55fb041928e9c3150a5d6b43686af2d6095e6f824aff468c8244dc4fdc62b1 \
  --runner-sha256 985ee48042dc93ced75f5766582c01fd23ac284c1a5e9785dca10a33144356ab
```

### Windows fixture cleanup at the owned directory boundary

Native tests from `5014308` exercised replacement journals and again
reported `ERROR_DIR_NOT_EMPTY` during the testing package's cleanup.
The original SDK report is retained. The Windows helper now creates and
removes its own fixture directory with a two-second retry budget for
sharing violations, access denied and directory-not-empty errors. It
reports persistent failures. The same replacement tests passed 24 runs
with the updated helper, and the auth suite passed. The first native
rerun exposed the same cleanup error in an acknowledged upload receipt
fixture. The receipt and prepared upload fixtures now use the same
helper. Those tests passed 32 repetitions on Windows.

The first expanded Windows chunkmerge suite ran outside the source
directory. A separate run from the exact archived source passed the
read-only single-file and multifile cases and reproduced the known
directory-sync failure in write-stage cases. Windows tools cover metadata
and file verification through the read-only CLI cases. Durable staging is
tested on Linux. Both original Windows reports are retained.

| Original Windows evidence | SHA-256 |
| --- | --- |
| Native smoke and test report | `ce8cbec64dc9e2322ee5342b402999738f92632cc1b4663b9143c5be4a6a5839` |
| Full chunkmerge CLI suite from the archived source | `a28a27cb7cd0ded1b3383f327f5ec70a226e0905b8ff3f865ee26d312a76092e` |

The `72be2f8` Windows archive passed native execution of the three
packaged tools, synthetic token import and redaction, rclone read-only
provider registration and local copy, and three-piece torrent
verification. The native suites passed 248 cases with six skips,
including 176 SDK cases. Both executable builds and both ZIP assemblies
matched byte-for-byte. The independent ZIP check matched all seven members
and the native report to the manifest. The internal archive contains
26343272 bytes.

| Windows candidate | SHA-256 |
| --- | --- |
| Source archive | `7435d7b332b05d1447729f5d0fd35f2f19ced5b54f47260968aebee9a1d2eb6d` |
| Native test report | `9340d8f183712c0e8b61d0e12332f6f4fa424709d81fc98ecda22441b7c3767d` |
| Windows ZIP | `d1527dd87107a8b432318a89df619799215a33669e58a572ad49e2335425f956` |

### Linux candidate from 5014308

An independent offline Go 1.26.10 build from `5014308` produced six Linux
artifacts. The build audit verified their hashes, dynamic dependencies
and plugin registration. The packaging audit checked 921 source files.
Two ZIP assemblies produced the same 58826689 bytes. The extracted copy
loaded the read-only and test rclone plugins in their intended directories
and found the ChunkFUSE recovery command in its help output. The packaged
ChunkFUSE binary matches the SHA-256 of the owner in native invocation
`419f5cc41886449fa64f49741ac15044`.

The full Linux regression passed formatting, race and vet. It recorded
1169 root passes, 73 rclone passes and 617 ChunkFUSE passes, counting
subtests. The corresponding skips were 15, two and 105. The kernel cases
included stock Transmission crash recovery, automatic publication and
cleanup, and source proof retention after a kernel read failure. Container
`eb2395d9d9e185230aa0e0f7c69e750f20610578113175a423c9c833b427a440`
exited 0 with one CPU, 2 GiB, networking disabled and zero memory events
at a peak of 1690116096 bytes. The independent audit matched the six
regression binaries to the ZIP. A PowerShell quoting error affected the
first metadata capture. The audit passed after reading the same terminal
container with a corrected JSON format.

A VPS service staged the exact rclone host and read-only plugin from the
ZIP and copied a local 32771-byte fixture with matching SHA-256. It ran
in a private network namespace with credential access disabled. The
service exited with a peak of 7864320 memory bytes and zero memory
events. The production read-only service still had PID 2123201 and zero
restarts. The registry emitted the existing external-backend overview
diagnostic and listed the expected `sberdisk` provider.

| Linux candidate | SHA-256 |
| --- | --- |
| Source archive | `8bcd564ed503191acb840350a158eda3a94d2364ebb435b0d94efa6feee8c5d9` |
| Offline build script | `9c195446cdee0a786fb89b6756eb3803f90eb3afc0ce8d9ac658890409596c05` |
| Linux ZIP | `f9e80f44a94d0d963ff39547c0d12a8e49edbf422f77ec547e62da9e425b759a` |
| Linux extraction runner | `9654b943175f523feb19dbe511695d87e34a1605dfbac83bfe1b05b24ff80a2f` |
| Full Linux regression audit | `54e60f516840e5fbc225f9c59530b08beab42b02ba37a93e3d78993c1a7ac7b4` |
| VPS read-only pair smoke | `d7c16f6e34c9cef3482cb1a6a1bbb7b370db4d1cf5f14747ff36c40ed2d7bb13` |

### Windows fixture cleanup after atomic replacement

A synthetic probe with Go 1.26.10 wrote, renamed, read and removed
1024 files through the standard library. One initial removal reported
`ERROR_DIR_NOT_EMPTY` while the synthetic file was already absent. The
same removal succeeded after a bounded retry in 3.64 ms. The direct
write control passed 1024 removals on the first attempt. The original
auth tests produced three cleanup errors during the 256-repeat control.

The affected auth and replacement fixtures now retry that exact Windows
status before standard test cleanup. The replacement fixture closes its
loopback server before cleaning the journal. Under Go 1.26.10, the
updated auth cases passed 512 executions and the targeted SDK case and
subcase passed 320 checks, with zero cleanup errors. The broader Windows
auth and selected SDK suites passed 34 and 170 checks, with five auth
opt-in skips. The focused Linux race tests and vet also passed.

| Private result | SHA-256 |
| --- | --- |
| Standard-library probe | `451663898311fb9a2954f2d4999850aab2213cbcc0459397d4e703aefdf81502` |
| Go 1.26.10 probe result | `7ce6e3c4eb692433ada7ee03c8b672acf45351410716f0b6028b9dc22dd43e93` |
| Original auth control | `88af6567028166a89997a56914fdffdd46e60278bc3861f8343dda32dc37778f` |
| Updated focused auth | `e78f9fd70a29d16d89de21cbac68b808cc887898d89c748bdc1f2458f8f56f61` |
| Updated focused SDK | `fd87fddc86e8c3f2dc608bee86aa11bf6f829665a1725050fc03bf9669fc3b29` |
| Updated broader auth | `85c26cbb8d86f8f91a83ed4d713e26a4fc8c8b24dafb76f893b7326915bc8b33` |
| Updated broader SDK | `f7768da1722f63e8631130080e6f0ff53941cb341fa9d7aa5a3227807dc14402` |

## 2026-12-03 offline build checkpoint from 057aebb

The isolated Linux/amd64 build audited all six executables and
plugins. It includes the fresh TLS transport for selective purge.
Two ZIP assemblies produced the same 58740217 bytes. Linux
extraction ran the FUSE help command and loaded each rclone plugin
variant separately. The existing provider-overview diagnostic
appeared during registration.

The archive is `dist/go-sberdisk-dav-rc-057aebb-linux-amd64.zip`.
The automated permission reviewer timed out twice before dispatching
the full kernel FUSE regression. The archive has build and extraction
evidence. The full regression of this source remains open.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `c7250d371079bc22846040cfccf7befb6c36315f880b9cbf762454b484dbda76` |
| Verified ZIP | `3633caf4126d3d0ce6dd496d43bcecc7a7180b23901533769d14d227015fd8e5` |
| Extracted archive smoke runner | `5e1961ffd2fafda3f804ccfdf658aa71b87271c4dbbbd1ca6ba0cbb43d869663` |

## 2026-12-03 internal candidate from a5f3ac0

The Linux/amd64 build includes the mounted large-GC verification and
execution events. The offline build audit verified the six binaries.
Only the ChunkFUSE binary changed from the audited `cd59c80` package.
Two ZIP assemblies reproduced the same 58711433 bytes. An isolated
Linux extraction ran ChunkFUSE help and loaded both rclone plugin
variants separately. The existing provider-overview diagnostic still
appeared during registration.

The actual kernel FUSE and stock Transmission loopback lifecycle
passed under race in 212.48s. It verified all 33554469 final bytes,
14 exact soft-deletes and permanent purges, quota, full cold SHA-256
and EROFS. The local tests also covered owned-worker restart.
Combined race time was 217.822s at one CPU and 2 GiB with swap
disabled. Peak memory was 776822784 bytes and all memory events were
zero. The full regression passed formatting, race and vet across the
root, rclone and ChunkFUSE modules with 1150, 73 and 611 passes and
15, 2 and 105 gated skips, counting subtests. ChunkFUSE took 1702.099s.
The one-CPU, 2 GiB and zero-swap container exited 0 with a peak of
1329205248 bytes and zero memory events. Its audited rebuild matched
all six binaries in the verified ZIP.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `1d5eac3aa8620c47af2ee88612c578ee7d25a23b26c2a5123df661104c71f3f9` |
| Build runner | `97ccbae6641feae79a39a25a313e40b865bd1c8befe6a293071ef11126729fd1` |
| ChunkFUSE binary | `0165fa63038b410d5ec72d12fda99855411fee0572f7e1d647bcc6d2ac35a33f` |
| Verified ZIP | `ae29cc385b1be8133736b923ab204250af5c0ded13e52ef13867c95413dfb25a` |
| Extracted archive smoke runner | `46e1232b7f020fc5077a2ab4aa013e734fe6cd2be444e18bd4535e9aea85bc16` |
| Full regression runner | `c7b0eb135307b0614feb717c26e1a00c92675088700ed113f7269672e6d4f4c4` |
| Root race log | `6f67b826bf0d573491814f6e6be46df26cac1af61b06bd78fb88feb4b26983b2` |
| rclone race log | `a16f31745fcb30a7c84a924a894be5e646ca4330ff907f272fd411a1ebefecd5` |
| ChunkFUSE race log | `5dd401fbd58cb0f12b893f4bd0559f12748ed475a129ddd68f351ec9584453f8` |

The archive is `dist/go-sberdisk-dav-rc-a5f3ac0-linux-amd64.zip`. It
is an internal candidate for testing. The original live VPS test
continues with its sealed executable.

## 2026-12-03 internal candidate from cd59c80

The clean `cd59c80` tree passed formatting, Linux race and vet
across the root, rclone and ChunkFUSE modules with 1150, 73 and 611
passes and 15, 2 and 105 gated skips, counting subtests. ChunkFUSE
took 1729.200s. The additional test retained the exact prepublication
manifest after a kernel read error and passed in 51.67s. The isolated
one-CPU, 2 GiB and zero-swap container exited 0 with a 1721233408-byte
peak and zero memory events.

The independent build audit matched all six executable and plugin
hashes to the preceding `0fe299e` candidate. Two ZIP assemblies
from the tested build produced the same 58699059 bytes. A separate
Linux container extracted the archive, ran the ChunkFUSE help
command and loaded the RO and experimental RW plugins separately.
It exited 0. The custom providers still emit their known missing
overview diagnostic. The archive documents the remaining production
acceptance gates.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `ef7b3834dc010b17f8984ea6d7d4988cd3eba65f48d15b721b0f4e3e6b61cb22` |
| Regression runner | `1a52398df862f2b3e21a39984b98d6c28ba39f4bae8227bb18d1ab3a21ad3bc9` |
| ChunkFUSE race log | `d736b5b5b67407f5763b46c49361c98c852db06e8ea568093a7d597a332b8cac` |
| Build audit | `e5dd318ce3ca019d91c37d5f5d2bccde65662b93e403e70f1f20a277a2b54dc7` |
| Verified ZIP | `f4dcc98b96915e3e18729514494881700cab598ab8b4fe7591d7a7f21db7c23d` |
| Archive smoke runner | `b187963a29d651997efff36d0e13e2f4f254b7bfd9cd1b7ad4321c294d4d1dc3` |

## 2026-12-03 internal candidate from 0fe299e

The sealed candidate includes the ordinary FUSE signed response-body
retry. Formatting, full Linux race and vet passed across the root,
rclone and ChunkFUSE modules with 1150, 73 and 610 passes and 15, 2
and 105 gated skips, counting subtests. ChunkFUSE took 1782.822s.
The one-CPU, 2 GiB and zero-swap container exited 0 with a
1344823296-byte peak and zero memory events.

The six-artifact build auditor and independent ZIP verification passed.
Two assemblies of `dist/go-sberdisk-dav-rc-0fe299e-linux-amd64.zip`
produced the same 58685334 bytes. A separate network-isolated Linux
container extracted the archive, preserved executable modes, ran the
ChunkFUSE help command and loaded each matching rclone plugin. The
read-only plugin exposed only the read-only SberDisk backend. The
packaged ChunkFUSE owner is byte-identical to the one staged for the
independent VPS cold read.
[Prepared cold read](LARGE_AUTOMATIC_LIFECYCLE.md#stage-the-independent-cold-source-read-on-the-vps).

| Private result | SHA-256 |
| --- | --- |
| Source archive | `83e7eeae8d7418a075856ddc8cf76393c6a61ae3bd9c6c88e4b5928c49799134` |
| Source build script | `9c195446cdee0a786fb89b6756eb3803f90eb3afc0ce8d9ac658890409596c05` |
| Full regression runner | `118042c7bd0a890e2ed5ce88e999d34e77abeaa159cf8a51c221a95f46930b71` |
| ChunkFUSE race log | `673164e3b8202547f6476a31a1d89f8e4e9e4cf04a9500493a3422913b75c304` |
| Verified ZIP | `d8acc3af8875b622e651419cc2e1127d536aa9c59533df103107be9bdde200ec` |
| Extracted archive smoke script | `f37a80bb6efecee30d45c8fe8f513fcd63e2cda70a86d66e66e1ef3b3ae2679b` |

## 2026-12-02 internal candidate from 30da7f1

The candidate confines the metadata reset retry to immutable block
lookups. Formatting, race and vet passed in all three Go modules.
Root, rclone and ChunkFUSE recorded 1134, 73 and 603 passes including
subtests, with 14, 2 and 104 gated skips. ChunkFUSE ran in 1492.450s.
The one-CPU, 2 GiB and zero-swap container exited 0 with a
1347772416-byte peak and zero memory events. The original
`a3e3bb2` failure in the writer's earlier retry controls remains
in its separate regression log.

The verified 58624374-byte archive is
`dist/go-sberdisk-dav-rc-30da7f1-linux-amd64.zip`. A second
assembly reproduced its SHA-256. A fresh offline Linux extract
preserved executable modes, ran the ChunkFUSE help command and
loaded each matching rclone plugin. The read-only plugin exposed
only the read-only SberDisk backend. The archived ChunkFUSE binary
matches the owner executable of the staged 608 MiB bundle.

| Private result | SHA-256 |
| --- | --- |
| Source archive | `cb352252775fd42b13d260821afb1a2639cf3b280694821f861e4391c8139db2` |
| Build and regression runner | `f449ccd780ce8a6663dc104979f43176fca6ecc6b071507c6b01223364fa944b` |
| ChunkFUSE race log | `ee8fcd4ea3294e4de81284bfbb19844929811b390e0288e8208f5418b764ff28` |
| Verified ZIP | `1e1e6cd853ff6d66d17ffe61999cca57b962590ff958cb2151d1965dae832ebf` |

This archive covers `30da7f1`. The subsequent replacement recovery
revision `4775edd` passed formatting, full race and vet across the root,
rclone and ChunkFUSE modules with 1147, 73 and 608 passes and 14, 2 and
104 gated skips, counting subtests. ChunkFUSE took 1510.537s. The
offline build produced six verified binaries, with a 1326620672-byte
peak and zero memory events. The source archive SHA-256 was
`c65517c94e616dce31631c54a000ea9abd3259a47b94340f2963831c4081026b`.
The ChunkFUSE race log SHA-256 was
`6f46642c442f6334c237e1e2ecea85ae3979f44c117eb842d6a268b6067b2ae9`.

## 2026-12-02 internal candidate from 3eff407

The sealed source includes the wider acknowledged-upload visibility
window and streamed publication request gate. Formatting, full Linux
race and vet passed in all three Go modules. Root, rclone and ChunkFUSE
recorded 1112, 73 and 598 passes including subtests, with 14, 2 and
104 gated skips. ChunkFUSE took 1591.406s. The isolated one-CPU,
2 GiB and zero-swap container exited 0 with a 1242783744-byte peak
and zero memory events. The separate current Python auditor suite
ran 308 tests including two skips.

The 58602848-byte `dist/go-sberdisk-dav-rc-3eff407-linux-amd64.zip`
passed independent verification of its six binaries and archive.
Its ChunkFUSE owner is byte-identical to the active native 608 MiB
owner. The archive precedes the buffer reuse and parent preflight
changes. [Native runtime](SHARED_STAGING_TWO_STOCK_LIVE.md#fresh-608-mib-runtime-with-the-longer-visibility-window).

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `d935e32d30a7cb995e31d202bf307f110bc5bd52627a9d1946409bd301c041ed` |
| RC ZIP | `60e1f1fb9bdf01cf0cf813d78d264ec70e875f750d6f3d125148dc528338a0d0` |
| Packaged ChunkFUSE owner | `15e585727e85da429898c0198085aeadf11c7d65764b60e4e5da726e5b68f6d3` |
| Packaged read-only rclone plugin | `cfce49a17f570dd68171de551e28feb2622935deb165f907c8b34c49e7976b78` |

## 2026-12-02 internal candidate from d06161d

The sealed source includes multipart producer cancellation and
diagnostics at the transport failure boundary. Gofmt, full race
and vet passed in all three Go modules. Root, rclone and ChunkFUSE
recorded 1107, 73 and 598 passes including subtests and 14, 2 and
104 gated skips. ChunkFUSE took 1611.725s. The isolated one-CPU,
2 GiB container exited 0 with no swap, 1416011776 peak bytes and
all memory events at zero. The separate Python run completed
307 tests including two skips.

The 58597055-byte `dist/go-sberdisk-dav-rc-d06161d-linux-amd64.zip`
passed the independent six-binary and archive audits. It contains
902 source files and predates the subsequent publication request
gate. The retained build and test outputs are under
`dist/d06161d-v1-regression/`.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `f21de8cef59a08bbf7372438c9b3e00d5c34989e2c077559232de0e230f33b42` |
| RC ZIP | `4763176cdd1d359a522759592b2d027a53e8cea40c8dc228359ba808d2f25bbc` |
| Packaged ChunkFUSE owner | `5695062e0230dfad1cb71ea512c3cddd0eb994b4d7245117fffedfd58ff9a5d1` |
| Packaged read-only rclone plugin | `0ad20ef176b23a54580a15d5a0eed126ad337ba28df103e158ca74a64a7c0223` |

## 2026-12-01 internal candidate from 71e7113

The sealed source passed gofmt, full race and vet in the root, rclone
and ChunkFUSE modules. It recorded 987, 73 and 556 passes including
subtests, and 14, 2 and 104 gated skips. ChunkFUSE took 1470.390s.
The isolated two-CPU, 2 GiB build exited 0 with swap disabled,
1128693760 peak bytes and zero memory events.

The 58438156-byte `dist/go-sberdisk-dav-rc-71e7113-linux-amd64.zip` passed
the independent six-binary and archive audits. The packaged owner
matches the native 1 GiB actor with the bounded upload visibility
retry. The subsequent durable multipart acknowledgment is in
`95ad85c` and its separate regression.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `5871366b688d7146bbd28b75eac8e5f17839199563467fee368c563b85713432` |
| RC ZIP | `cd85f933460f7858afb73ced8be8ea78489fb6e474c43b390ed2516ec5459a0c` |
| Packaged ChunkFUSE owner | `98848c5e971630ad73ee5c3795861a5da1da004228c14fa40d0ec3d2f3f778e5` |
| Packaged read-only rclone plugin | `83d0853d8a55c6c2e9a7b3816870288638441cde5d7ada91a5275be2debd5699` |

## 2026-12-01 internal candidate from 95ad85c

The durable multipart acknowledgment candidate passed gofmt, full
Linux race and vet in the root, rclone and ChunkFUSE modules. It
recorded 992, 73 and 556 passes including subtests, with 14, 2 and
104 gated skips. ChunkFUSE took 1474.818s. The isolated 2 GiB build
exited 0 with swap disabled, a 1249021952-byte peak and zero memory
events.

The 58469570-byte `dist/go-sberdisk-dav-rc-95ad85c-linux-amd64.zip`
passed the independent six-binary and archive audits. The later
`a60ffbb` candidate includes both listing and pending-marker fixes.
Its full regression and package build use a separate sealed source.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `ed644d2f34e73dbfa092c1c6a8c7e5838f9c34a89f7080e128b2ca749df664ed` |
| RC ZIP | `f1305950833c668b43567680fbe2b3ebc28474c55e094240afe5e1a06052d130` |
| Packaged ChunkFUSE owner | `a38516c0c30a148a38d90c07b192efb7c6f06453940ee816da4ec66a7efc18a5` |
| Packaged read-only rclone plugin | `7bbc8e6a97a62cd96aa9619b6216a8f151f0cf5fd35d83f293d412908d93f06d` |

## 2026-12-01 internal candidate from a60ffbb

The candidate with the listing absence proof and private pending
markers passed gofmt, full Linux race and vet in the root, rclone
and ChunkFUSE modules. It recorded 996, 73 and 556 passes including
subtests, with 14, 2 and 104 gated skips. ChunkFUSE took 1523.415s.
The isolated one-CPU, 2 GiB build exited 0 with swap disabled,
a 1277345792-byte peak and zero memory events.

The 58477265-byte `dist/go-sberdisk-dav-rc-a60ffbb-linux-amd64.zip`
passed both the six-artifact build audit and independent ZIP
verification. Its packaged ChunkFUSE executable is byte-identical
to the owner staged for the 608 MiB VPS profile.
The later `82394b8` offline regression also covers the single
post-acknowledgment GET retry and the terminal collector correction.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `e4c9f23b8cdecd2c9a2cbe8a390df3a2578a5a633d3723381360c4e02af17b5b` |
| RC ZIP | `bbe34862750f8f5a7b6e133d7bd31657effdb17fd4b3964fff3244252964a27b` |
| Packaged ChunkFUSE owner | `67661aecc2cbcd89ea642a8e6f100f70fbea5d8c25f947e6b53e2700b6dce5d2` |
| Packaged read-only rclone plugin | `c13a3231ef4ddd7d2c0f1aa35b84f193bb127b800c1a4e1975e0c002feb39a48` |

## 2026-12-01 internal candidate from 82394b8

The candidate with the post-acknowledgment GET retry and the
controller-path correction passed gofmt, full Linux race and vet
in the root, rclone and ChunkFUSE modules. It recorded 999, 73 and
556 passes including subtests, with 14, 2 and 104 gated skips.
ChunkFUSE took 1516.875s. The isolated one-CPU, 2 GiB build exited
0 with swap disabled, a 1298415616-byte peak and zero memory events.

The 58483324-byte `dist/go-sberdisk-dav-rc-82394b8-linux-amd64.zip`
passed the six-artifact build check and a separate ZIP verification.
The reviewed source-read retry and terminal failure capture in
`ff4467e` were added later and have their own validation record.
[Native source-verification work](VPS_PREPUBLICATION_REVIEW_20261201.md).

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `60c819971647d1cf983ad2b23bd64cbbd69adcfb98a0163775d8c1188f1e428f` |
| RC ZIP | `beb4d322600da62b159a8c27f4f31b32d10a7ca2a7f42c70e84577ed95039422` |
| Packaged ChunkFUSE owner | `bdfa45168a46a3958256744d5d7f31ab5a9cb82a6156341c7f913d15b38fa1de` |
| Packaged read-only rclone plugin | `b6bacb4a79ba7bb8346a98487243f61fb79a8849e2abde4b2b5811cc5486ffd3` |

## 2026-12-01 internal candidate from 2047005

The candidate including reviewed source body timeout recovery passed
gofmt, full Linux race and vet in the root, rclone and ChunkFUSE
modules. It recorded 1005, 73 and 556 passes including subtests, with
14, 2 and 104 gated skips. ChunkFUSE took 1483.048s. The isolated
one-CPU, 2 GiB build exited 0 with swap disabled, a 1765007360-byte
peak and zero memory events.

The 58494798-byte `dist/go-sberdisk-dav-rc-2047005-linux-amd64.zip`
passed both independent build and ZIP audits. Its ChunkFUSE owner
matches the separate pre-HTTP/2 native comparison build. The full
live 608 MiB test uses the later `51f0940` source. The offline full
regression of `51f0940` and the separate full 1 GiB offline lifecycle
of `2047005` are running independently.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `72c56ecc52506bf681a943ba5d44e863fafdabb733f7ac38cfedc66eb460bb08` |
| RC ZIP | `fb070ec8c30d3e087172fa75eb90d70f4121be884713062ed6af115e2f7f85a4` |
| Packaged ChunkFUSE owner | `d8898f00f3826b2d7eabf853754b8f792c11ddd7e3ed6d3a62293f1b56b107a7` |
| Packaged read-only rclone plugin | `b6bacb4a79ba7bb8346a98487243f61fb79a8849e2abde4b2b5811cc5486ffd3` |

## 2026-12-02 internal candidate from c4d43f8

The verification-stream signed body-timeout candidate passed gofmt,
full Linux race and vet in the root, rclone and ChunkFUSE modules.
It recorded 1101, 73 and 591 passes including subtests and
14, 2 and 104 gated skips. ChunkFUSE took 1573.414s. The
one-CPU, 2 GiB container exited 0 with swap disabled and reached
a 1337040896-byte peak with zero memory events.

The 58559810-byte `dist/go-sberdisk-dav-rc-c4d43f8-linux-amd64.zip`
passed independent build and ZIP audits. Its ChunkFUSE owner
matches the focused verification-stream proof. The active 1 GiB
VPS test uses the sealed `8fc8160` owner.
[Stream verification evidence](LARGE_AUTOMATIC_LIFECYCLE.md#retry-a-signed-body-timeout-during-torrent-verification).

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `1097cf631634fea7b3dd3567988cb591eacdcc1c0189b9145ee01876a51d3d49` |
| RC ZIP | `eaabb90292691ccd41dc0fe47797ed33d6e463ca8bb2bad7626515c665d63e1e` |
| Packaged ChunkFUSE owner | `8aaa00afa02cb1bd6df5fbc6059bb5f863cc7e779844fd407c2302f5038f4545` |
| Packaged read-only rclone plugin | `f050d077a4a7879c188e815335d804a669dee051eacfe8c9297c223e888e545c` |

## 2026-12-02 internal candidate from a81f52e

The sealed source passed gofmt and full Linux race and vet across the
root, rclone and ChunkFUSE modules. It recorded 1104, 73 and 598 passes
including subtests, with 14, 2 and 104 gated skips. ChunkFUSE took
1551.099s. The regression container recorded 1370988544 peak bytes and
zero memory events. Its combined wrapper stopped after Go validation
because the Go image lacks Python. The separate host audit ran 304
Python tests with two skips. The first separate Go build stopped
before compiling because its cache variable was unset. A separate
one-CPU, 2 GiB build with the bound cache passed the six-binary and
loader checks, with 759504896 peak bytes and zero memory events.

The 58579495-byte `dist/go-sberdisk-dav-rc-a81f52e-linux-amd64.zip`
passed independent ZIP verification. It contains the exact release
builder from the sealed source archive.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `92d992e7a14470f77b254d130d6b3995dafe208bf5244c92253533f669b6b7d8` |
| RC ZIP | `b8f5aa82dd819c3c5e193fce912a6816d6dad62fbd73086bd5eb9481cf7a00cb` |
| Packaged ChunkFUSE owner | `ba30be5325080c31463ab31322a88ea89c09a3a58be4bc6fc09ae758df69bc06` |
| Packaged read-only rclone plugin | `f050d077a4a7879c188e815335d804a669dee051eacfe8c9297c223e888e545c` |

## 2026-12-02 internal candidate from 3103bac

The sealed source passed gofmt and full Linux race and vet in the
root, rclone and ChunkFUSE modules. It recorded 1103, 73 and 591
passes including subtests and 14, 2 and 104 gated skips. ChunkFUSE
took 1579.440s. The isolated one-CPU, 2 GiB container exited 0 with
swap disabled, peak memory 1194778624 bytes and zero memory events.

The 58564733-byte `dist/go-sberdisk-dav-rc-3103bac-linux-amd64.zip`
passed independent six-binary and archive verification. The
packaged ChunkFUSE binary matches the owner staged for the 608 MiB
VPS profile. The production read-only mount and the active 1 GiB
trial use their existing binaries.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `2a558833469c978e2296f905339f5b707a351e01f4ad378dc10b9ed1bd758f84` |
| RC ZIP | `e7bb50e1a7676cfd2ac2cbc765cf464ef67365c8cf23e9b266071e8db0a49852` |
| Packaged ChunkFUSE owner | `fc3450074e199e94105917941b210412db259b6d8aa06c839402a62d220a53cf` |
| Packaged read-only rclone plugin | `f050d077a4a7879c188e815335d804a669dee051eacfe8c9297c223e888e545c` |

## 2026-12-02 native Windows checks from 3103bac

The Windows amd64 runs used Go 1.27.4 and an archived source tree.
The focused CLI and auth suite reported 42 passes. The focused SDK
read suite reported 13 passes, including subtests. Root vet passed.
The built CLIs imported and inspected a synthetic token, rejected an
invalid replacement while preserving the original file, and verified
all three pieces of an independent 32771-byte torrent. The Windows
browser launcher passed its login and renewal check-only modes under
a disposable LOCALAPPDATA with three SID-restricted directories. No
browser was launched and the launcher created no token.

The original full Windows suite exited 1. Its log records failures
in ChunkFS, chunkmerge, the chunkmerge CLI and the SDK write tests,
including Linux writer locking, directory sync, POSIX permissions,
and extensionless child executable paths. The two offline torrent
CLI tests now build a native executable filename. Their Windows run
passed single-file and multifile verification and corruption refusal.
Only the directory-sync-dependent sparse-stage subtest is skipped
on Windows. Both tests also passed with the Linux race detector,
including the sparse-stage subtest. Live browser SSO and Linux
FUSE acceptance remain release checks.

| Private result | SHA-256 |
| --- | --- |
| Focused supported-path evidence | `359b708f0c8dcc108bd1b2182246d7abd6d48f001823405f5528b180de44c952` |
| Browser launcher check-only | `4941691d94b97bfdd7475b3634e4573e98b23273a055dd17cf91729f53242065` |
| Original full Windows failure log | `f8804ece8489ed7714a247899721ff00915a48d7cdee3ad0c3c045b817d682ff` |
| Updated torrent CLI tests, Windows | `b0ccd64b2e0910ea874ddf5403fcf0ff97b2f90645f604691e5bceb5da07f630` |
| Updated torrent CLI race tests, Linux | `704edb7077fbcf07021fc6bc07ad0efb6cfacaddb1a60464c29b30b080eea556` |

## 2026-12-03 native Windows checks with pinned Go

The Windows/amd64 rclone read-only build initially requested a
`go.mod` update under `-mod=readonly`. A separate offline dependency
diagnosis found three Windows transitive requirements with hashes
already present in `go.sum`. The updated module pins those versions
and leaves `go.sum` byte-identical. The Windows build passed with
Go 1.26.10, as did the Linux rclone race and vet suites and the
matching host's loading of both plugins. The CI job now checks the
Windows cross-build with `-mod=readonly`.

The original Windows CLI accepted a non-JWT string and replaced
the synthetic credential. The new import checks the JWT's
expiration claim before saving. The same regression failed
against the old code and passed twice with the corrected Linux
CLI and auth race suites. On Windows, the compiled CLI imported
and inspected a synthetic JWT, refused malformed input, and
preserved the saved file byte-for-byte. The CLI printed no token
in any of these cases.

The native smoke test also verified all three pieces of an
independent 32771-byte torrent. The Windows rclone registered
`sberdisk` as its sole SberDisk backend, listed a private local
fixture and copied it byte-for-byte. From the pinned test binaries
the current native auth, CLI, focused SDK and rclone backend runs
reported 34, 8, 112 and 28 passes including subtests, with five
auth opt-in skips. An earlier Windows run of the auth suite
reported an intermittent `TempDir` cleanup failure and is retained.
The same native **non-401 renewal** test repeated 256 times passed
254 times and reported two `The directory is not empty` cleanup
errors after its credential assertions. Both reported directories
were empty on subsequent inspection. The repeated test log SHA-256
was `6c9c7632de79e7e6c40eed191e058df2d348f466477d448afba38a39c9dc153d`.
The host build and smoke checks use test data and loopback fixtures.

The outputs and evidence are under
`dist/windows-native-token-validation-ef0f4b3/`. This build
starts from `ef0f4b3` and applies the exact token-import and
rclone module changes recorded in `OVERLAY.SHA256`.

| Private result | SHA-256 |
| --- | --- |
| Native smoke report | `c879627a0e654e96ebfca7cbb76581297b1419d3d32b67ca691884cf2e980f83` |
| Windows rclone | `c43cd6ec878a9e0030b5e2d1cbb745c10b6908442e9fb5afa3ee4f2dbde38b60` |
| Windows auth CLI | `e4c5715ea7f96d376a961db571df1ff072868e6283780f4f1dd1238672825b60` |
| Windows chunkmerge CLI | `3eaea834a7ec3544dd5ecc97ecd826b9671e083307bafb067f3e8a09acad9836` |

The clean build from commit `fe3ce9e` reproduced all three native-tested
binaries byte-for-byte. The source archive SHA-256 was
`8e4e72df0094e3c8f7449f1c2e64b4d8a45905e3164b23920f4f92702ce53bd0`.
Two assemblies of `dist/go-sberdisk-dav-tools-fe3ce9e-windows-amd64.zip`
produced the same 26327705 bytes with SHA-256
`e97c237981b4ba639d2c532a472dc1b4ee79219203f625f1586db442729204b4`.
The archive passed entry and checksum verification. The extracted binaries
passed native CLI start and rclone provider-registration checks with an
empty config. It contains the executables, usage notes, manifest and checksums.

## 2026-12-02 internal candidate from 8fc8160

The signed connection-reset recovery candidate passed gofmt and
full Linux race and vet in the root, rclone and ChunkFUSE modules.
It recorded 1093, 73 and 590 passes including subtests and
14, 2 and 104 gated skips. ChunkFUSE took 1563.628s. The
one-CPU, 2 GiB container exited 0 with swap disabled and reached
a 1361043456-byte peak with zero memory events.

The 58549810-byte `dist/go-sberdisk-dav-rc-8fc8160-linux-amd64.zip`
passed the independent build and ZIP audits. Its ChunkFUSE binary
matches the native 1 GiB VPS test owner. The provider lifecycle is
still running. [Fresh VPS evidence](LARGE_AUTOMATIC_LIFECYCLE.md#fresh-provider-lifecycle-with-signed-get-reset-recovery).

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `c48dce1ad655a433eeffacda59e335497c91664c9f8c4b4756ee4dad3b63ae7f` |
| RC ZIP | `3facf44f74b3a5b1f581dc0540371d803ecff4031835fbf6e24a13158d5cc9c4` |
| Packaged ChunkFUSE owner | `e118aefcba891e3289cdc24d1618f53fa36b7f2be3b6a27f8a9430c275d91cc4` |
| Packaged read-only rclone plugin | `f050d077a4a7879c188e815335d804a669dee051eacfe8c9297c223e888e545c` |

The exact ZIP passed `stage-ro` into a separate native VPS review
directory. The staged executable and read-only plugin matched the
archive hashes and root-owned modes 0755 and 0644. The release
receipt SHA-256 is
`0225e2ce21b2bce40cbd932b598e71f92fd75d1b894004a4c03dd1100aa5031f`.

Systemd invocation `577db8ef8579491b862b9cd49713dbc9` ran as
`sberdav` with loopback only, the credential path inaccessible and
the production mount hidden. The same rclone host reported
`rclone v1.75.2-DEV` and added only `sberdisk` to its provider
baseline. The known provider-overview diagnostic was emitted.
The invocation exited successfully after 0.363s, with 13918208
peak memory bytes, zero memory events and no remaining cgroup.
The production read-only service was active at PID 2123201
with zero restarts. The native probe report SHA-256 is
`fc0a6dead447ab65d43afb978e094f45186d7474199747a5442a6e477f081766`.

## 2026-12-02 internal candidate from 4fee90a

The acknowledged visibility-window build passed gofmt and full
Linux race and vet in the root, rclone and ChunkFUSE modules.
It recorded 1015, 73 and 556 passes including subtests, with 14, 2
and 104 gated skips. ChunkFUSE took 1526.119s. The isolated one-CPU,
2 GiB container exited 0 with swap disabled and reached a
1209135104-byte peak with zero memory events.

The 58520899-byte archive passed the build and ZIP audits. Its
ChunkFUSE owner matches the original VPS run, which later stopped
during a signed GET connection reset. This remains an internal
candidate. See [the VPS diagnosis](VPS_SIGNED_RESET_RECOVERY_20261201.md).

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `0cce09995e7075c3212a1b50162600da4825775559c9e8dbc58539905144bb33` |
| RC ZIP | `11655e7cc3cc12e1f4599ea2e85bd4bc7642cbcce78c167f103f25ad18c90b9a` |
| Packaged ChunkFUSE owner | `c6ba26af508bd9330a23886d41744d5ac08ab3a0b4fdde14e9ea81c2d0ef441c` |
| Packaged read-only rclone plugin | `f050d077a4a7879c188e815335d804a669dee051eacfe8c9297c223e888e545c` |

## 2026-12-01 internal candidate from cd78c68

The independent signed final range retry build passed gofmt and
full Linux race and vet in the root, rclone and ChunkFUSE modules.
It recorded 1009, 73 and 556 passes including subtests, with 14, 2
and 104 gated skips. ChunkFUSE took 1572.869s. The isolated one-CPU,
2 GiB build exited 0 with swap disabled, a 1179430912-byte peak
and zero memory events.

The 58512621-byte `dist/go-sberdisk-dav-rc-cd78c68-linux-amd64.zip`
passed both the independent binary check and ZIP audit. This
internal release candidate predates the longer acknowledged upload
visibility window. The real provider lifecycle gate remains open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `d05e19d1866f32d2980ebfb2c54ecdd9c80f22e198dfcba749fa75b10cde5bb3` |
| RC ZIP | `fc8eab3c1ce76e0486137de47edcd0ac3ef033dcaafe894d18c0adcf7316b5b6` |
| Packaged ChunkFUSE owner | `5ca245b920966a3cfa62673086cb0460ca9a47bb5cd58d66a72c628281400e2c` |
| Packaged read-only rclone plugin | `cb366884a74cc86e60774b741171b944b202dbed3012f6dcb85ccbe0c5c157e4` |

## 2026-12-01 internal candidate from d240b85

The independent signed block retry build passed gofmt and full Linux
race and vet in the root, rclone and ChunkFUSE modules. It recorded
1006, 73 and 556 passes including subtests, with 14, 2 and 104 gated
skips. ChunkFUSE took 1538.983s. The isolated one-CPU, 2 GiB build
exited 0 with swap disabled, a 1348194304-byte peak and zero memory
events.

The 58509929-byte `dist/go-sberdisk-dav-rc-d240b85-linux-amd64.zip`
passed both the independent binary check and ZIP audit. Its owner
matches the prepared 1 GiB VPS artifact byte for byte. The later signed
final range fix in `cd78c68` has its own verified package.
The real provider lifecycle gate remains open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `b514aef8a276d7b4c3dae270f626fb2a2b57dc374f0c7261075086420b53a3c8` |
| RC ZIP | `cde5bfe80bd71c35668e35e1810e6bd7581f098543b72f866ff9699a59138258` |
| Packaged ChunkFUSE owner | `8477fc81ab4abd94be49ba8462b3ab0f5a5e6f30575fd5906e2a8415fd279347` |
| Packaged read-only rclone plugin | `cb366884a74cc86e60774b741171b944b202dbed3012f6dcb85ccbe0c5c157e4` |

## 2026-12-01 internal candidate from 51f0940

The candidate including idle signed-read connection retirement
passed gofmt, full Linux race and vet in the root, rclone and
ChunkFUSE modules. It recorded 1005, 73 and 556 passes including
subtests, with 14, 2 and 104 gated skips. ChunkFUSE took 1528.890s.
The isolated one-CPU, 2 GiB build exited 0 with swap disabled,
a 1225445376-byte peak and zero memory events.

The 58500598-byte `dist/go-sberdisk-dav-rc-51f0940-linux-amd64.zip`
passed both independent build and ZIP audits. Its ChunkFUSE owner
matches the running 608 MiB VPS binary and the staged 1 GiB owner.
The current Python audit and deployment test discovery ran 281
tests with 279 passes and two skips. The provider lifecycle
acceptance remains open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `1bb122d02025dde876732673e10877333b25dc8e2cd4b01928b27a42aeb1b4f5` |
| RC ZIP | `3ecfda0335d1909cd83e499f93ef237fc0b21316ffd893ec6e9b857e126ca1ee` |
| Packaged ChunkFUSE owner | `26d75b5214d458fa9af49e9eda25181dfc99ea13a048c6d936cc69edc43ca81b` |
| Packaged read-only rclone plugin | `01a83a1d0f8e674a6cf532a4520eafd7ebe972ccd0d67e65d58fbb3fc2a9726e` |

## 2026-12-01 internal candidate from b043366

The sealed source passed gofmt, full race and vet in all three modules.
Root, rclone and ChunkFUSE recorded 983, 73 and 556 passes including
subtests, with 14, 2 and 103 gated skips. ChunkFUSE took 1470.361s.
The one-use builder exited 0 with two CPUs, 2 GiB and no swap,
1365450752 peak bytes and zero memory events.

The 58428518-byte `dist/go-sberdisk-dav-rc-b043366-linux-amd64.zip` passed
both the six-binary and archive audits. Its ChunkFUSE owner is byte
identical to the sealed native real 1 GiB actor. That actor reached a
post-acknowledgment visibility failure during stock transfer. The
archive keeps its internal status.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `bafa9f76da8d0eb3e19a9e94fa2a3b196bfe9274f53b14a4695c107372da0c1f` |
| RC ZIP | `a83d1c30406473a2a61d0a45934ad5a24c54d8e566b87f513355dd44b6b50f74` |
| Packaged ChunkFUSE owner | `4bfaf7ba235d0cf8f52cd7a0a7abba5ecdafd3d445484b2b3840ff19f9691303` |
| Packaged read-only rclone plugin | `2a999732f3a2ef2263c4e097baf40f72db5e0c6983ebaf94e5832ddefe307652` |

## 2026-12-01 internal candidate from 971c7d7

The sealed source passed formatting, full race and vet in the root,
rclone and ChunkFUSE modules with 983, 73 and 553 passes including
subtests. The respective gated skips were 14, 2 and 103. ChunkFUSE took
1452.345s. The isolated two-CPU, 2 GiB builder exited 0 with no swap,
1741029376 peak bytes and zero memory events.

The 58423834-byte `dist/go-sberdisk-dav-rc-971c7d7-linux-amd64.zip` passed
the independent six-binary and archive audits. It includes the larger
native read-only FUSE requests and the delayed metadata preflight
recovery. The later large GC deadline changes are in the sealed
`b043366` offline regression and VPS lifecycle.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `12218077a0c54473e63ab4ca317ecd8d69a714235ba066ce735417ebaa4e96c3` |
| RC ZIP | `50f58fe0cf19afd7bc38657617f7dbf4a3c4786961f7aad19179a35bc82b2be0` |
| Packaged ChunkFUSE owner | `61566817c678bcb17b9661b0cbc2e077f87a4683a3756bcb798bda7859e622db` |
| Packaged read-only rclone plugin | `2a999732f3a2ef2263c4e097baf40f72db5e0c6983ebaf94e5832ddefe307652` |

## 2026-11-30 internal candidates from ae153ff and bddc47b

Both sealed sources passed formatting, full race and vet in the root,
rclone and ChunkFUSE modules. Each Linux/amd64 ZIP passed the independent
six-binary build audit and archive verification. The network-disabled
builders used two CPUs and 2 GiB with no swap, exited 0 and recorded zero
memory events. The newer package includes stricter metadata absence and
streaming pagination through `bddc47b`, before the subsequent delayed
preflight and kernel request-size changes. Production acceptance is open.

| Metric | ae153ff | bddc47b |
| --- | ---: | ---: |
| Root passes / gated skips | 971 / 14 | 975 / 14 |
| rclone passes / gated skips | 73 / 2 | 73 / 2 |
| ChunkFUSE passes / gated skips | 553 / 103 | 553 / 103 |
| ChunkFUSE seconds | 1455.570 | 1420.110 |
| Peak bytes | 1365200896 | 1233473536 |
| ZIP bytes | 58408701 | 58415451 |

| Input or output | ae153ff SHA-256 | bddc47b SHA-256 |
| --- | --- | --- |
| Source archive | `4658ba127b17c48802e9c0b22bfbab97ad2e13e9ff2e9e010571cef914468f9d` | `e18092cf621a16c25f7f5c0081d7fe95ba2fb7c1b1e4babfbfa5b7d6ad15817b` |
| RC ZIP | `aaf30b007c399a61f98822780168bba61c0f617c886a8a1219d3bccf19fdfa01` | `57557678b2999c7f24e6866b76873f5ccde3cd64bb05d0fae56577c361a1d189` |
| Packaged ChunkFUSE owner | `e3bfad7e39156ac5753b9226763a198942a865c275d4f1c5003c0ec4259ee2b3` | `de81cb58b652b3942f9b12d2609d37349dad0eac6dc1ef9d7772ed604d8e36cb` |
| Packaged read-only rclone plugin | `76c3b39815b8b5c44fece1302098c7f94e37be618b13811faaf521a4d498bf60` | `c3331558c870977b8e2a72b96e356a5a5214d701ab0ccf044464af5820d08699` |

## 2026-11-30 internal candidate from cf6cc8e

The sealed compaction and pinned-range source passed formatting, full race
and vet in the root, rclone and ChunkFUSE modules. The suites recorded
965, 73 and 551 passes including subtests, with 14, 2 and 103 gated
skips. ChunkFUSE took 1461.322s. The network-disabled build container
used two CPUs, 2 GiB and no swap and exited 0 with 1177137152 peak
bytes and zero memory events. The signed-source timeout recovery fixture
that failed on the earlier build passed in this run.

The 58404375-byte `dist/go-sberdisk-dav-rc-cf6cc8e-linux-amd64.zip` passed
the independent six-binary build audit and ZIP verification. Its sealed
878-file source predates the subsequent journal and listing fixes. Full
regression of `ae153ff` is active. Production acceptance for the archive
remains open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `f595e34af5e03f8ca2971b3ba6d0885cd712fc80a56f669280897f6fa72ab521` |
| RC ZIP | `8dc7ca273824561068aa95eaea7dffda8f77221e5cf8ba1c7d8e2ad6c33ab6e2` |
| Packaged ChunkFUSE owner | `a36d83918a7dabcc2803d79ce20e96409fe3aee2bdf5e9fb46266387b4c475db` |
| Packaged read-only rclone plugin | `b7a79259893c5ee73287f40a2c39c199a3e209cf20c94f9efe27ed5c3db47582` |

## 2026-11-30 regression on 8ecd76f

The sealed compaction tree passed formatting, root and rclone race and
vet. ChunkFUSE race recorded 549 passes and 103 gated skips including
subtests. It exited 1 in 1501.164s after the signed-source timeout
recovery test polled the queue at the wall-clock retry boundary and
observed an incomplete job with zero uploads. Peak was 1156562944 bytes
with zero memory events. The failing log is retained. The run did not
produce a verified RC.

The revised fixture checks that the original deadline survives reopening
the durable queue and that polling before it performs no work. It then
advances the fixture's persisted deadline and checks the same recovery,
exhaustion and original publication proofs without sleeping across the
deadline. Production retry timing and worker code are unchanged. The two
source-timeout tests passed 24 race repetitions in 49.683s, with vet and
zero memory events. A fresh full regression is required for packaging.

## 2026-11-30 internal candidate from 058fa3b

The sealed Linux source passed formatting, full race and vet for root,
rclone and ChunkFUSE. The suites recorded 961, 73 and 550 passes including
subtests, with 14, 2 and 103 gated skips. ChunkFUSE took 1467.428s. The
network-disabled build container used two CPUs, 2 GiB and no swap, built
all six binaries and exited 0 with peak 1161412608 bytes and zero memory
events.

The 58383056-byte `dist/go-sberdisk-dav-rc-058fa3b-linux-amd64.zip` passed
the independent build audit and ZIP verification. It contains the
876-file source archive and uses the same ChunkFUSE binary as the
active prepared-source VPS lifecycle. A separate Windows/amd64 build
and focused SDK test passed. The Linux package's production acceptance
is pending.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `75f5c3ecb15f0874ea6f18c17296fef2ca54d27c8d53a625c045d0b20edad3e2` |
| RC ZIP | `01d288b7e63c50c2d58d92b2cf5516abfdef9dbb6ffbf8c6a87124ec2cd545d3` |
| Packaged ChunkFUSE owner | `30e5347010d25bdc4e2e463168ef61344e3388c2395dc958aafb3f6037ad3fb0` |
| Packaged read-only rclone plugin | `b7a79259893c5ee73287f40a2c39c199a3e209cf20c94f9efe27ed5c3db47582` |

The exact ZIP also passed `stage-ro` on the native VPS in a separate
review directory containing the matching host, read-only plugin and
release receipt. Receipt SHA-256 is
`55ab50e38bb1c9f502a9e49c2325dbfd4d6fd731347c1fb94a829a7d6db37802`.
Invocation `bfc0c2937e7e48a89526febc018133a1` ran as `sberdav` in a
private network namespace with credential access masked. The host
reported `rclone v1.75.2-DEV`, registered `sberdisk` as its sole SberDisk
provider and exited 0 in 331 ms. The existing provider-overview warning
was also present. The production read-only service was active at
PID 2123201 with zero restarts.

## 2026-11-30 internal candidate from 475c9e8

The sealed Linux source passed formatting, full race and vet for root,
rclone and ChunkFUSE. The suites recorded 958, 73 and 546 passes including
subtests, with 14, 2 and 103 gated skips. ChunkFUSE took 1703.002s. The
network-disabled build container used two CPUs, 2 GiB and no swap. It
built all six binaries and exited 0 with a peak of 1343082496 bytes and
zero memory events.

The 58369591-byte `dist/go-sberdisk-dav-rc-475c9e8-linux-amd64.zip` passed
the build audit and separate ZIP verification. It contains the 876-file
source archive, the bounded connection-reset retry for publication reads
and the mounted GC transfer-budget admission check. Production acceptance
is pending.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `0b870e663fc6059b9b8f2f0f9c7aaa6b54b10a3abcfa10e5b9e43671adf8f561` |
| RC ZIP | `83956f08677e372c7e6c697433c51e2121d1c173980bbb572f8bf1c7af90b6c1` |
| Packaged ChunkFUSE owner | `eaa7cca7f08ace2c90826b0186116445db4414ef5a8e3321519bb31c441dbe54` |
| Packaged read-only rclone plugin | `8d083442d42a5d229edeb4f33691b59af3592dacbf3843dc8be1e8b2ab0ed20f` |

## 2026-11-30 internal candidate from c9c689f

The sealed Linux source passed formatting, full race and vet for root,
rclone and ChunkFUSE. The suites recorded 957, 73 and 540 passes including
subtests, with 14, 2 and 102 gated skips. The ChunkFUSE suite took 1511.009s.
The network-disabled build container used two CPUs, 2 GiB and no swap.
It built all six binaries and exited 0 with a memory peak of 1362780160
bytes and zero memory events.

The 58353960-byte `dist/go-sberdisk-dav-rc-c9c689f-linux-amd64.zip` passed
the build audit and separate ZIP verification. It contains the 876-file
source archive and the direct FUSE range retry. The isolated kernel and
native VPS loopback tests also exercised this owner's exact read code.
Full provider-read and production acceptance remain open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `166e77db423fa204ba2f1df3871473179d3d52913cd9116d7a0851b3be6ec73b` |
| RC ZIP | `28c26c9c707681208f004028a7c180efb1ed446f6d4c733965fa3447db3f3c3a` |
| Packaged ChunkFUSE owner | `41dfbf86ffc56e2bc06acf27738715ac3c22b4e902e3aad3e22fd0fd81a381e0` |

## 2026-11-30 internal candidate from 5ce187d

The sealed source passed formatting and full Linux race and vet for root,
rclone and ChunkFUSE. The suites recorded 951, 73 and 540 passes including
subtests, and 14, 2 and 101 gated skips. ChunkFUSE took 1459.603s.
The first container completed the checks and then stopped at the build
preflight because the launcher omitted `GOCACHE`. A separate build-only
container used the same sealed source and an explicit cache path, built
all six binaries and exited 0. Both used two CPUs, 2 GiB, no swap and
external networking disabled. They had zero memory events and peaks of
1195933696 and 400257024 bytes, respectively.

The build audit and independent ZIP verification passed for
`dist/go-sberdisk-dav-rc-5ce187d-linux-amd64.zip` (58345565 bytes), which
contains the 876-file source archive. This candidate includes the metered
whole-file verification stall limit. The direct FUSE range retry is in
a subsequent source commit. Production acceptance remains open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `0a73e8885a5f6a58dd19bd925ad913dece979552de0e00c764f63609c7a26dd4` |
| RC ZIP | `08947f9b3d4e527a811a5711acd9dd54181775e9b839175b4987dba8628805ab` |
| Packaged ChunkFUSE owner | `910d4ee51dd5d39084a82f7e15f819164bade5e298fbf1bbe509ddc3292ea6a8` |

## 2026-11-30 internal candidate from 2e91953

The sealed source passed formatting, full Linux race and vet for root,
rclone and ChunkFUSE. The three suites recorded 950, 73 and 540 passes
including subtests, and 14, 2 and 101 gated skips. ChunkFUSE took
1440.817s. The same offline container built all six binaries and exited
0 with zero memory events and a 1437626368-byte memory peak under two
CPUs, 2 GiB and no swap.

The 876-file source archive, build evidence and 58338925-byte
`dist/go-sberdisk-dav-rc-2e91953-linux-amd64.zip` passed the separate
build and package checks. This candidate includes the combined selective
purge confirmation. The range stall fixes are in subsequent source
commits. Production acceptance remains open.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `571aa951acb8f215d2bdd11a31cf7b33e3c277d4d9099324d1c0644282d94bf6` |
| RC ZIP | `5bec86907e6f1256601d81167775ae8836f8a687ab2864b80d61442399e1fe8c` |
| Packaged ChunkFUSE owner | `dc0c750180eb37c1274a6d4b59386bf8c67f9909b0024cc027c44d8d73c7a5f8` |

## 2026-11-30 internal candidates from a52b16d and ae7583f

Both source archives passed formatting, full Linux race and vet for
root, rclone and ChunkFUSE. The network-disabled containers each used
two CPUs, 2 GiB and no swap, built the six binaries and exited 0 with
all memory event counters zero. Both 874-file source archives and ZIP
packages passed independent verification.

| Candidate | Race passes including subtests (root / rclone / ChunkFUSE) | Gated skips | ChunkFUSE | Memory peak |
| --- | ---: | ---: | ---: | ---: |
| `a52b16d` | 946 / 73 / 539 | 14 / 2 / 101 | 1473.558s | 1337212928 B |
| `ae7583f` | 949 / 73 / 539 | 14 / 2 / 101 | 1488.705s | 1166499840 B |

| Input or output | SHA-256 |
| --- | --- |
| `a52b16d` source archive | `e551bc7e3d9f40a881db91afde18b114f72ad1a4ee4a74e5a31b37a1f963a862` |
| `a52b16d` RC ZIP (58326784 B) | `bbf1eab50e7892c9b539ac50b9e8147009cb7fd58b713b7f4cf732c99eb9ab6e` |
| `a52b16d` packaged ChunkFUSE owner | `3e231b2a9ee80de321706e0ce12787ea10b6dcefb8cce74a552de82823b4672d` |
| `ae7583f` source archive | `64396633ae47aa14f0738594eec273dbe132a56941ac983b319c22c6190ef574` |
| `ae7583f` RC ZIP (58329287 B) | `fb2c3f32b495b839b8c716c8355b27db94e5b725208f876ea63b8976fef3206c` |
| `ae7583f` packaged ChunkFUSE owner | `e1ef28fb322d39eaaec33e98fc3f6c1c92972a3ceb8c27f45769adb436b9303c` |

The later package contains the combined removal confirmation and the
short-fragment FUSE read fix. Its exact packaged owner passed the
separate native loopback test with the unaligned buffer.

## 2026-11-30 internal candidate from 9024008

Source `902400831f6387cf092499596b3a7a166d654a39` passed formatting,
race and vet for the root, rclone and ChunkFUSE modules. The race suites
recorded 938, 73 and 539 passes including subtests, with 14, 2 and 101
gated skips. ChunkFUSE took 1507.774s. The same network-disabled container
built all six binaries and exited 0 with a 1183305728-byte peak, zero
memory events, two CPUs, 2 GiB and no swap.

The build audit verified the six binaries and both plugin registrations.
The rclone host still emits the known missing overview documentation
messages when loading the custom providers. The 58308056-byte
`dist/go-sberdisk-dav-rc-9024008-linux-amd64.zip` passed standalone
verification and includes the 872-file source archive, build script
and binaries.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `c4aa8a512494c088b37966871df3ad60b21d0970d8c0eac226dd7104df57f22e` |
| RC ZIP | `b7b1b26d944aa99bae59f8dbc73bc8307a33849a48eed748b99b10ec8b50c455` |
| Packaged ChunkFUSE owner | `95cc3efef52742211c260a7c5d140c241fea730d0dbe6bf4d7d045e4f9323755` |

This candidate includes the manual purge first-pass budget check and its
regressions. Live GC continues under its earlier sealed owner. A real,
separately reviewed purge of that scope remains a release gate.

On the VPS the first RO staging invocation exited before staging because
the installer audit module was missing. With both scripts present and
the release directory verified empty, isolated invocation
`4e17fe71d13b4100a29109bfb876bf62` verified the archive and staged the
root-owned pair under `/var/lib/sberdav-rc-install-9024008/releases`.
The loopback-only probe as `sberdav`, invocation
`add4a42c771e48039fa04d2e5e235622`, checked both hashes and file modes
and observed only the added `sberdisk` provider. Its exit was zero.

Separate real-provider invocation `e6dbdd5b87254c6683c39b6f439e863f`
mounted the staged pair read-only as `sberdav`. It matched all 70001
bytes to the original generated SHA-256, received `EROFS` on write-open
and unmounted with rclone exit 0. The test unit exited 0 in 1.689s.
The working RO service remained on the same invocation and PID with
zero restarts. This checks the staged rclone pair on the VPS. The
ChunkFUSE owner in this package has its own acceptance gates.

## 2026-11-30 internal candidate from d3ed635

Source `d3ed6357fbd105f54b5bf9aba3c41f52ad322eec` passed formatting,
race and vet for the root, rclone and ChunkFUSE modules, with 938, 73 and
529 passes including subtests and 14, 2 and 101 gated skips. ChunkFUSE
took 1509.570s. The network-disabled two-CPU test container had 2 GiB,
no swap, zero memory events and a 1535131648-byte peak.

That container stopped at the release build because `GOCACHE` was unset.
A separate network-disabled builder used the exact same source archive
and an explicit cache. It exited 0 with zero memory events and a
562335744-byte peak. All six binaries and both plugin registrations
passed the build audit. The independently verified 58297853-byte
`dist/go-sberdisk-dav-rc-d3ed635-linux-amd64.zip` contains 870 source files.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `278f197c00edc9655e75abb3cc06444dbb796e4403f6c1d081cc5e31766aaf45` |
| RC ZIP | `6a23ae48cfb8cb186bffd51119b58a675904ccc3f6a0badec23e132cd7cf49ff` |
| Packaged ChunkFUSE owner | `c9782c992e7617cafc94df731862e22e4b29b5da80c16a32d14a52c9f3b16753` |

This archive contains the range-aware GC review minimum. The later
first-pass execution budget checks have separate validation records.

## 2026-11-30 internal candidate from da290b3

Source `da290b30dab2ca914aa4d08a9d89e7bab2949cd1` passed formatting, race
and vet for the root, rclone and ChunkFUSE modules. The suites recorded
937, 73 and 525 passes including subtests, and 14, 2 and 101 gated skips.
ChunkFUSE took 1457.249s. The network-disabled two-CPU Linux container
used 2 GiB with no swap, exited 0 with zero memory events, and peaked at
1678585856 bytes. All six binary artifacts passed the build audit.

The 58283533-byte `dist/go-sberdisk-dav-rc-da290b3-linux-amd64.zip` passed
standalone archive verification. Its source archive contains 866 files.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `8e1f724e81b3c9b0832a2b7b1ead4eecc3a5ade0136439b27217b0edcfc89bf0` |
| RC ZIP | `b7ee97ca0f852328be34ce344231dc03abb8f77b9ea990e5503037222cb80f2b` |
| Packaged ChunkFUSE owner | `18e6d05f5dbdb7f6f5fa7f27032d907199e34f1ad81557275faada8c056da908` |

The packaged owner matches the binary used for the separate native
937-source GET-only plan. Its later operation-budget fix has its own
focused Linux and VPS results in [release status](RELEASE_STATUS.md).

## 2026-11-30 internal candidate from ea51b54

Source `ea51b54ef0fa1334913ed21146aa7f47c78a1fe4` passed formatting, race
and vet for all three Linux modules. The suites recorded 930, 73 and 524
passes including subtests, with 14, 2 and 101 gated skips respectively.
ChunkFUSE took 1483.491s. The network-disabled container used two CPUs,
2 GiB and no swap, exited 0 with no memory events, and peaked at
1283514368 bytes. All six binary artifacts passed the build audit.

The 58255296-byte `dist/go-sberdisk-dav-rc-ea51b54-linux-amd64.zip` passed
standalone archive verification. Its source archive contains 865 files.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `8343432967ac6984515e48fafa73ed1ce680de83dd2e0c0c81cbb35230a0188f` |
| RC ZIP | `b9aa2dca228571f816f88310b04bc0768be311d229875146c24bf557c89f3ce3` |
| Packaged ChunkFUSE owner | `42726755c3fbcb53898c32caf98edb5cda277aa752447e3d4590bf15a3e768e8` |

The packaged owner matches the binary from the five-case native purge
verification. The rclone host and plugins passed the offline loader audit.
The subsequent source batch proof changes are outside this candidate.

## 2026-11-30 internal candidate from ad3da86

Source commit `ad3da86b8eabadefe8f9b852100eb4a6bc059782` passed full
Linux race and vet for the root, rclone and ChunkFUSE modules. The race
suites recorded 926, 73 and 523 passes respectively, including subtests,
with 14, 2 and 101 gated skips. ChunkFUSE took 1493.329s. The container
exited 0 with two CPUs, 2 GiB, no swap and no memory events. Peak memory
was 1394315264 bytes. The six binary artifacts passed the build audit.
Packaging and audit script tests passed 235 of 237 checks with two skips.

`dist/go-sberdisk-dav-rc-ad3da86-linux-amd64.zip` contains the 865-file
source archive, the matching build script and all six audited binaries.
It is 58248175 bytes and passed a separate package verification.

| Input or output | SHA-256 |
| --- | --- |
| Source archive | `ff723f56b9d889be8b04ee952ef73f5e714dda9d2ea02f8834e502f162282fff` |
| RC ZIP | `482d550f1a530cf48f33bdce80d7be698d425c3788390c5064097d21fc631324` |
| Packaged ChunkFUSE owner | `c5deb9a1f45a5a551653a8526e165bc0404f49fcfecfb188827ff0713db081d7` |

The packaged owner hash matches the binary that passed all nine native
VPS checks with one CPU. The packaged rclone executable and read-only
plugin hashes match the pair already staged and tested against the real API
on the VPS. Newer cleanup changes have their own focused acceptance and are
outside this source snapshot. The archive remains an internal candidate.

## 2026-11-30 internal candidate from dac73fa

The clean source archive for `dac73fa3e497c419bc9dd1d8d1c5e6b219d0c996`
passed formatting, full Linux race suites and vet for all three modules.
The network-disabled container used Go 1.26.10, two CPUs and 2 GiB without
swap. Its exit was zero and the cgroup reported no memory or OOM events.
Peak memory was 1302622208 bytes.

| Module | Race tests and subtests passed | Skipped by test gates |
| --- | ---: | ---: |
| Root SDK and CLI | 926 | 14 |
| rclone integration | 73 | 2 |
| ChunkFUSE | 523 | 101 |

The ChunkFUSE suite took 1692.58s and included actual stock Transmission
SIGKILL/resume on kernel FUSE. The Python scripts passed 235 of 237 tests
with two skips. The six binary artifacts passed the independent audit
including SHA-256, toolchain, module and loaded provider checks. The rclone
host reports its known overview documentation warnings for the custom
providers.

The verified internal archive `dist/go-sberdisk-dav-rc-dac73fa-linux-amd64.zip`
contains 865 source files in the Git archive, the build script, six binaries
and the package manifest and instructions. It is 58244455 bytes, SHA-256
`10fb47c7c8623cd304396b6745c2c550d751da627ed9d5255956c6fda128992f`.
Git source archive SHA-256 is
`491fa29e221fba0ebeae95e141b4e372c4070a10069060dd5bff8d5f6b2d33e0`.
The retained offline logs are under `dist/dac73fa-v1-regression/`.
The original VPS 1 GiB continuation uses its earlier sealed build. Its
live final publication and cleanup remain separate acceptance gates.

The exact RC owner binary
`b0da03eb4fd106340789325911cb2aee35d1b5b11af5194157ec4c74d938e2c2`
also passed the six required native VPS checks. The race helper came
from the same source archive and had SHA-256
`44369c2300b2121ac4d9fc47efd193660df4294f97e92731f1d7fba8e9d4c056`.
Unit `sberdav-kernel-preflight-dac73fa.service` ran for 54s in
invocation `de9f5a77a3654e90b2519501e324008b`, with one CPU, 2 GiB,
zero swap, private mounts, loopback only and credentials inaccessible.

Stock Transmission SIGKILL/resume, the GC and purge recovery fences,
completion binding, stock ordinary completion and owner purge with
cold readback all passed. The service exited 0. Peak memory was
136601600 bytes, all memory event counters were zero, and there
were no remaining test mounts. Production RO stayed active with zero
restarts. Native logs are under
`/var/lib/sberdav-kernel-preflight-dac73fa/kernel-preflight`.

The same ZIP passed `stage-ro` on the VPS after archive SHA-256
verification. It staged the versioned rclone binary, read-only plugin and
release manifest under `/var/lib/sberdav-rc-install-dac73fa/releases`.
The root-owned executable used mode 0755 and the plugin and manifest used
0644. A separate systemd probe as `sberdav` confirmed the staged plugin
added only the `sberdisk` provider to the same host's baseline. It ran
with loopback only and credential paths inaccessible. Invocation
`99f1413b18424f53b5c60a58e96d2755` exited 0. The production RO service
retained its existing PID and zero restarts.

The staged pair then mounted the retained ordinary test outputs through the
real provider in a private mount namespace as `sberdav`. Invocation
`276f70a185784781a1869a951f5bb133` read all 70001 bytes of the known test
file, matched its independently generated SHA-256 and received `EROFS`
on write-open. The temporary rclone process exited 0 after unmount and
the production RO service retained the same PID and zero restarts.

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

## 2026-11-25 internal ZIP

`dist/go-sberdisk-dav-rc-a2cd5b0-linux-amd64.zip` contains `source.tar`
from the sealed commit, the exact build runner, six audited Linux
binaries, package instructions and a manifest. The archive is 57773865
bytes. Its SHA-256 is
`dacacda43038362b1fb62e60e978e7db13e32eba217015cb2a48ce07a2b3ed80`.
A second assembly from the same inputs reproduced this hash.

Verify the assembled archive independently from the build directory:

```powershell
python scripts/package_offline_rc.py verify dist/go-sberdisk-dav-rc-a2cd5b0-linux-amd64.zip
```

To rebuild it from the retained, audited inputs:

```powershell
python scripts/package_offline_rc.py build `
  --root dist/a2cd5b0-rc-build-v2/rc-build `
  --source dist/a2cd5b0-rc-build-v2/source.tar `
  --source-sha256 6b8e31ead9214a1b76d402ed20e8a660c47c61ca003db977f2dff00f0a40a3b2 `
  --builder dist/a2cd5b0-rc-build-v2/build-runner.sh `
  --builder-sha256 9c195446cdee0a786fb89b6756eb3803f90eb3afc0ce8d9ac658890409596c05 `
  --commit a2cd5b0c9d4d677a47f169b73c1308bec71a0a25 `
  --output dist/go-sberdisk-dav-rc-a2cd5b0-linux-amd64-rebuild.zip
```

The packager uses an explicit file allowlist, validates the Git archive
identity, and rejects private runtime paths and recognized credential
signatures. Linux extraction preserved executable modes. The unpacked
ChunkFUSE help and actual rclone loader checks passed in Docker with
the network disabled. rclone retained the known provider-overview
warnings. All 151 Python tests passed. This is an internal candidate
for offline testing. Production acceptance still requires the live
provider and target-host gates.

## Stage the read-only pair on Linux

The packager can stage an immutable rclone host and read-only plugin
from an independently verified ZIP. Use the stage tool from the reviewed
source tree and the expected archive checksum from the release record.

```sh
sudo install -d -m 0755 /opt/sberdav/releases
sudo python3 scripts/package_offline_rc.py stage-ro "$archive" \
  --archive-sha256 "$expected_sha256" --releases-dir /opt/sberdav/releases
```

The `releases` directory must be owned by the installer and writable
only by that owner. The command creates a directory named by the full
Git commit. It verifies the ZIP and each staged file before publishing
the pair, and records their checksums in `release.json`. An existing
version causes an error. The directory's only loadable plugin is the
read-only backend. After an interrupted command, check the existing
version and its two checksums before selecting it.

Check the staged pair as the service user before selecting it.

```sh
release="/opt/sberdav/releases/$commit"
sudo -u sberdav env RCLONE_CONFIG=/dev/null \
  RCLONE_PLUGIN_PATH="$release/plugins-ro" "$release/bin/rclone" config providers
```

The output should include `sberdisk`. For a systemd upgrade, save the
current service configuration, then set the rclone executable and
`RCLONE_PLUGIN_PATH` to the same versioned directory in the service
configuration. Run `systemctl daemon-reload`, restart during the
maintenance window, and check service status and an actual mount read.
To roll back, restore both paths and repeat the reload, restart and
read. Keep the previous version directory until the new mount has
passed. The staging command leaves service configuration, credentials
and mount directories outside the release tree.

### Install the native read-only service

For a first installation, stage the verified archive and set `release`
to its full version directory as shown above. Install FUSE3 and create
the dedicated `sberdav` system user and group if they are absent. Use an
empty `/mnt/sberdisk` directory for this initial mount.

```sh
getent group sberdav >/dev/null || sudo groupadd --system sberdav
id -u sberdav >/dev/null 2>&1 || sudo useradd --system --gid sberdav \
  --home-dir /var/lib/sberdav --shell /usr/sbin/nologin sberdav
sudo install -d -m 0755 /etc/sberdav /usr/local/libexec
sudo install -d -m 0750 -o sberdav -g sberdav /mnt/sberdisk
sudo install -m 0755 deploy/systemd/sberdav-mount-ro.sh /usr/local/libexec/sberdav-mount-ro
sudo install -m 0755 deploy/systemd/sberdav-auth-token-owner.sh /usr/local/libexec/sberdav-auth-token-owner
sudo install -m 0640 -o root -g sberdav deploy/systemd/sberdav-rclone.conf /etc/sberdav/rclone.conf
sudo install -m 0644 deploy/systemd/sberdav-mount.service deploy/systemd/sberdav-mount.path /etc/systemd/system/
sudo ln -sT -- "$release" /opt/sberdav/current
sudo systemctl daemon-reload
sudo systemctl enable --now sberdav-mount.path sberdav-mount.service
```

The service reads the `0600` token in the `0700` tmpfs credential directory.
A restricted privileged pre-start helper accepts only a regular root- or
`sberdav`-owned token, refuses symlinks, and hands an attended root-owned
bootstrap token to `sberdav`. The rclone launcher points the `sber` remote
at this same protected file. The backend reloads it on each request, so an
atomic JWT replacement does not restart or unmount the active FUSE process.
Rclone maps remote options to
`RCLONE_CONFIG_<REMOTE>_<OPTION>` environment variables; see the
[rclone environment-variable documentation](https://rclone.org/docs/#environment-variables).
The path unit starts the mount when a credential appears and leaves an
already active mount running after later replacements.
With `Type=notify`,
the service reports readiness after rclone mounts the remote. The unit
uses the host mount namespace so the directory is visible to consumers.
See [rclone mount under systemd](https://rclone.org/commands/rclone_mount/#systemd)
and [systemd filesystem namespaces](https://www.freedesktop.org/software/systemd/man/255/systemd.exec.html#PrivateMounts=).

```sh
systemctl is-active sberdav-mount.service
findmnt --mountpoint /mnt/sberdisk -o TARGET,FSTYPE,OPTIONS
```

Expect `fuse.rclone` and the `ro` mount option. Verify a known readable
file as the `sberdav` user. The launcher resolves `/opt/sberdav/current`
once per start and opens both rclone and the plugin from that version.
During a maintenance window, stage the next release and select it.
Use the same commands with the previous version directory to roll back.

```sh
sudo ln -sT -- "$next_release" /opt/sberdav/current.next
sudo mv -T -- /opt/sberdav/current.next /opt/sberdav/current
sudo systemctl restart sberdav-mount.service
```

#### Native service template rehearsal

Systemd 255 on the VPS verified the service and its path unit. In a
transient test, the path unit waited for the synthetic readiness file
and started the service when it arrived. rclone signaled readiness with
the mount visible on the host. A full local 32771-byte read matched the
fixture SHA-256 and the kernel returned `EROFS` on a write open.

An atomic selector change while the first mount was running preserved
its process and loaded pair. Two fresh starts loaded the second test
directory and the original directory in turn. The rehearsal used copies
of the same checked release. It verified the executable and loaded
plugin paths for all three invocations, recorded zero IP traffic and
removed each test mount and cgroup. The launcher also refused a release
with the plugin missing. The production read-only service finished with
PID 2123201 and zero restarts.

The first local transfer used the wrong working directory for the
fixture. The successful run set the local backend's directory explicitly
in a fresh test unit. Its acceptance report SHA-256 is
`4d083cdfa7c3716ff538b9f956556557fe970b32c8e78a69119d53ca1651d2ec`.
The rehearsal covers late file arrival and service restarts. A host
reboot with production credentials remains an acceptance check.

### Native read-only upgrade and rollback rehearsal

The VPS staged `d06161d` from its verified ZIP into a private
release tree. An atomic local selector chose the already staged
`dac73fa` pair, the new pair and the original pair again. Both
packages had the same rclone executable hash and distinct
read-only plugin hashes. Each kernel mount confirmed its actual
loaded plugin path for the selected release.

Three unprivileged transient systemd runs used verified TLS,
one protected test path and the existing credential through a
read-only binding. Each native mount verified provider ID
1511715005, all 70001 bytes, the original SHA-256 and `EROFS`.
All three owners exited 0 with mounts and cgroups absent and
zero memory events. The highest peak was 17752064 bytes. The
private selector ended on the original release. The production
mount remained at PID 2123201 with zero restarts. This is the
read-only interruption and rollback rehearsal on an isolated
mount. Host reboot and production activation remain open.

| Phase | Invocation | Result SHA-256 |
| --- | --- | --- |
| Original | `da4ea6fc442b4da5ae4bf182ba02cf2a` | `6fbd781b0679308ca36712414c91f8efdc1e15730eb694c46e67a2dafd7178ae` |
| Candidate | `2a7a047b9550488ba6d07df5b2434b86` | `98bc27b32ac59e9a20b0119ea6ca191b6b6aefedf77d8e6551e2fb3cf0f35a16` |
| Rollback | `33bfb285fde94df7a6aea21f321924e6` | `3810717b6a8c9b9cfde2a662cb13a000c1b44961efad7367aac1524fc0315943` |

The action SHA-256 is
`75721e18dd483565b8a6ac1a31fa3ad7693a9ec15977ff8c14bbc4bd5205e98e`.
The candidate release receipt SHA-256 is
`0de2616dfaa320a2b3a97a9eb11cf0d26882d251f1a0b6b3242b0511f9bee24f`.

### Start when the tmpfs credential arrives

Install and enable [the native mount and path units](#install-the-native-read-only-service).
The service condition and the rclone configuration use the same path
for the credential.

At boot, systemd can start the service if the token already exists.
When the token is restored later, the path unit starts the mount. A later
atomic replacement leaves the FUSE PID and mount intact; the backend reads
the new file on its next request.

For a manual recovery, create the private credential directory if
needed and pipe one JWT from a trusted source into the CLI on stdin.
Run the importer as the service user. For example, with an installed
auth CLI and a protected input file selected by the operator,

```sh
sudo install -d -m 0700 -o sberdav -g sberdav /run/sberdav-credentials
sudo -u sberdav sberdisk-auth token import \
  --file /run/sberdav-credentials/token.json < "$protected_input"
systemctl is-active sberdav-mount.path sberdav-mount.service
```

The importer refuses empty, multiline or oversized input before
changing the credential store. The file is lost on reboot because it
lives on tmpfs. The path unit starts the mount once a manual import or
auth watcher restores the file. Token rotation leaves the mount running. For
maintenance, stop the path unit before stopping the mount service so token
publication cannot start it.

### Restore the credential from the trusted agent

The native `sberdav-auth-watch.service` runs as `sberdav`, creates the
private runtime directory and publishes provider-verified credentials
to the file watched by `sberdav-mount.path`. Its protected runtime
directory survives a watcher stop and is recreated after boot.
The service uses the trusted agent's private overlay address and
mutual TLS. The agent and VPS require working routes to each other
through the private network and the VPS needs outbound SberDisk HTTPS.

Install the RC auth binary at `/usr/local/bin/sberdisk-auth` and put the
agent CA, client certificate and client key at the three paths in
`deploy/systemd/sberdav-auth-watch.service`. The service manager reads
these files and exposes them to the watcher through `LoadCredential`.
Keep the source key and its parent directory private to root.
See the [systemd service documentation](https://www.freedesktop.org/software/systemd/man/255/systemd.exec.html).

Set the endpoint and certificate identity in the root-owned
`/etc/sberdav/auth-watch.env` file. For example,

```ini
SBERDAV_AGENT_ENDPOINT=https://100.80.10.20:9443
SBERDAV_AGENT_SERVER_NAME=sberdisk-agent.internal
```

```sh
sudo install -m 0644 deploy/systemd/sberdav-auth-watch.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now sberdav-auth-watch.service
journalctl -u sberdav-auth-watch.service -n 10
```

`updated` reports a verified atomic replacement. `current` reports
that the provider still accepts the stored value. A provider 401
reports `action_required`; temporary provider or network faults
report `retry`. Failures preserve the stored credential. The watcher
logs status and backoff only.


### 2026-12-05 Linux RC from 7bf1b8f

Full network-isolated Linux regression and six-binary build completed
with exit 0 on one CPU and 2 GiB memory, no swap. Root 1185 PASS/15 SKIP,
rclone 73 PASS/2 SKIP, ChunkFUSE 630 PASS/106 SKIP (named test and subtest
markers). All six required kernel cases passed. Peak memory 1277018112
bytes; all cgroup OOM counters zero. Go 1.26.10, source commit
`7bf1b8fb306807be7dd51a77b72cd3676369d19a` and source archive SHA-256
`7b9eab0638644047b90ef0677f32348a9b8e83f10e0427a67cc90a53a4a30e42`.
The independently verified ZIP `go-sberdisk-dav-rc-7bf1b8f-linux-amd64.zip`
(58935119 bytes) reproduced SHA-256
`c2ff9545da07d9c465547538325736a2f4a4e20baaf0adf535d12b7c5e67c14d`.
The six packaged binary hashes matched the regression build; the
ChunkFUSE binary matches the live cold reader owner SHA-256
`60fb77714a9bb34c95347c85fb25f6b704ec3a0eab91f16285e16268ae524ea4`.
The archive is internal and production_accepted=false.
