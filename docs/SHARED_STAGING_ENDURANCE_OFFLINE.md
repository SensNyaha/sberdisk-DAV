# 608 MiB two-stock shared-staging endurance — offline ext4 acceptance

2026-11-24, immutable Git source at `fa45442`. Linux kernel FUSE,
two independent stock Transmission clients, one owner, network-isolated
Docker container with 2 vCPU and 2 GiB memory limit. Provider is the
local offline store, **not the real SberDisk API**.

Fixture `TestOrdinaryStockEnduranceSharedStagingOnExt4` exercised an
independent loop-backed 96 MiB ext4 filesystem, 2 MiB chunks, a shared
32 MiB staged-payload ceiling and 48 MiB physical staging guard.

## Retained exact evidence

`dist/fa45442-offline-endurance608/` (local, ignored by Git):

| Artifact | SHA-256 |
| --- | --- |
| `source.tar` | `bcff10314ef3b398e9db05ba1d56fde7e2ede5529e457cc65f99e17cb2409794` |
| `endurance.log` | `786e3bb039a5614aacaf33f2e0f533d1616e9fb91c77f305871a9f053af869c0` |
| `docker-terminal.json` | `109dab32e0683765da8ba4fd14ba076f87d091f05def32487384f63113516986` |
| `resource-samples.jsonl` | `8bf479751d1ef1dd0479a053292f6e90ad0f6a7497d8e6d79d1506dc88ec60c2` |
| `alpha.bin.plan.json` | `404af4fce99290d642974a8c0f9c26e9fbd0b6bfd17e5d35234e30a743672d62` |

The retained output explicitly ends:

```text
SHARED_STAGING_BOTH_STOCKS_ADVANCED blocks=[16 27] peak_physical_bytes=34508800
SHARED_STAGING_EXT4_FINALS_PASS bytes=637534196 sources=1241 staged_payload_limit=33554432 peak_physical_bytes=34508800 initial_free_bytes=88080384
--- PASS: TestOrdinaryStockEnduranceSharedStagingOnExt4 (1912.05s)
PASS
ok   example.com/go-sberdisk-chunkfuse   1913.076s
STAGING_EXT4_MOUNT_AND_LOOP_RELEASED
```

Both callbacks finished and both independent ordinary-final and source
reviews succeeded. The fixture validates the expected complete final
SHA-256 and all retained source references for each file, then reads
six cold FUSE ranges and rejects writes with EROFS. The original ext4
mount and loop device were released. Docker exited 0, OOMKilled=false.

The alpha plan was copied independently while the test was running:
335544337 final bytes, SHA-256
`188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11`,
624 source objects / 1308622848 bytes. The beta plan was validated by
the fixture, but its temporary file was cleaned up at test completion
before a separate host copy could be retained. Do not claim two
independently retained plan files. The aggregate inventory includes
historical rewrites; it is not a count of unique logical pieces.

## Resource limits and qualification

- Final bytes **637534196**, two files, both clients overlapped.
- Physical stage **34508800** bytes against a 50331648-byte guard.
  Payload ceiling is 33554432 bytes; physical overhead is separate.
- 26 cgroup samples from 17:22:05 to 17:26:35 UTC, i.e. only
  the late verification phase of the run. All belong to the same
  container ID and configured limits. The reported peak counter is
  cumulative, not a per-sample estimate.
- Peak cgroup memory 2147741696 bytes (transient 258048 bytes above
  the configured 2147483648-byte limit). Observed maximum anonymous
  memory 60874752 bytes; observed maximum file cache 2065289216 bytes.
  These maxima are not necessarily concurrent.
- The last sampled cumulative max-event counter reached 24773.
  All recorded oom, oom_kill and oom_group_kill counters were zero;
  Docker terminal OOMKilled=false. File-cache reclaim dominated
  memory pressure. This is **not** proof of ample headroom or a
  production memory acceptance. Earlier phases are not periodically
  sampled; production VPS remains a separate gate.

This closes the defined 608 MiB offline endurance fixture, not the
larger real-provider or long-duration production acceptance. No
cloud deletion or real quota recovery is implied.
