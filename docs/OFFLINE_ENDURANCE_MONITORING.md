# Read-only offline endurance resource observation

The isolated stock Transmission endurance fixture runs the two clients through
one FUSE owner, using an offline provider emulator and a separate bounded ext4
staging filesystem. The host-side resource observer is optional and must not
restart, stop, remove or otherwise modify the actor.

Example (PowerShell, from the repository root, while the existing actor runs):

```powershell
.\scripts\monitor_offline_endurance_resources.ps1 `
  -Container go-sberdisk-fa45442-endurance608 `
  -OutputDirectory .\dist\fa45442-offline-endurance608 `
  -IntervalSeconds 10 -MaxMinutes 20
```

The output directory must already exist. The observer verifies the exact
container identity, isolated network, profile CPU count and 2 GiB memory
limit. It writes one JSON line per sample to `resource-samples.jsonl` and records terminal Docker
state in `docker-terminal.json`. It does not expose environment variables or
credentials. The time limit bounds only observation; it does not stop the
workload. Use a distinct evidence directory for each actor.

Interpretation:

- `memory_current` and `memory_peak` are cgroup counters, not process RSS.
- `anon`, `file`, `kernel` and active/inactive file counters separate anonymous
  allocations from the offline provider's local filesystem cache.
- `max` counts memory-limit pressure. A high value, even without OOM, is not
  evidence of ample memory headroom. Small transient peak overshoots of the
  configured limit must be reported rather than hidden.
- `oom`, `oom_kill` and `oom_group_kill` are cumulative event counters sampled
  only while the container is reachable; Docker `OOMKilled` is separate.
- Sampling started late in the current 608 MiB fixture; the initial phases
  are not fully covered by these periodic observations.
- Exit 0 in the observer is **not** acceptance of the fixture. Require the
  fixture's explicit final PASS, exit code 0, matching final/source inventory,
  cold read checks and `STAGING_EXT4_MOUNT_AND_LOOP_RELEASED`. The monitor
  never issues any cloud request and cannot certify production memory use.

The terminal branch was tested against a fresh, isolated zero-exit smoke
container. The running branch was tested against the existing 608 MiB
endurance actor; its JSONL entries were parsed on the host and all observed
samples had the same container ID. These tests do not imply that the endurance
fixture has already completed.

The observer also accepts the isolated `go-sberdisk-ordinary3gib-native-4mib-`
profile with its exact test nonce. Its `disk_allocated_bytes` fields measure
native ext4 allocation for `state` and the separate `cloud` emulator. A sample
marked `disk_sample_complete=false` reports memory only. This can happen while
a file disappears during the disk walk. Use complete samples to compare disk
allocation. The `-MaxMinutes` ceiling allows up to four hours of observation.

The `sberdisk-one-owner-offline1g-<7 hex digits>` profile uses one vCPU,
2 GiB and no swap. It records the same memory counters as the two-vCPU
profiles. All profiles also record `cpu.stat` usage, scheduling periods and
throttling counters. Compute differences between successive samples when
measuring a phase. File cache includes the local provider emulator, so the
reported cgroup peak covers the complete offline fixture.

The one-vCPU observer attached to the running 1 GiB fixture after publication.
Consecutive samples kept the same Docker ID, recorded CPU usage and scheduling
periods, and showed about 95 MB of anonymous memory and 1.92 GB of file cache
with zero OOM events at that checkpoint. Earlier phases have their own
controller evidence.
