## 2026-12-19 — account-RW torrent throughput and exact cleanup

- Re-downloaded the retained 2.28 GB single-file torrent through an isolated
  account-RW rclone mount and loopback Range webseed. At the old 2 MiB/s cap,
  measured provider upload windows matched the cap; a second run saturated
  8 MiB/s and completed on the first attempt. An independent cacheless full
  GET matched source size and SHA-256.
- Raised the production account-RW mount limit from 2M to the tested 8M,
  retained a root-only rollback copy, restarted the service and verified
  fuse.rclone rw plus a service-user API listing. Only the bandwidth flag
  changed.
- Added account-root selective purge and GET-only recovery methods. They bind
  the account journal to one validated disposable test root, require the exact
  owned Trash receipt, use one exact-ID POST and never replay an unknown
  outcome.
- Account-RW mkdir, rmdir, copy, move/rename and file-remove errors now stop
  both rclone retry levels. Offline regressions cover each mutation path so an
  ambiguous provider response cannot be replayed automatically.
- The isolated object was reconciled and purged; source data and private
  evidence were retained. Auth behind NAT remains untested, optional and
  excluded from v1.
- The full pkg/sberdisk test suite passed in 64.284 s and go vet passed. The
  race suite could not run because CGO is disabled and Docker/WSL are
  unavailable in the current Windows session.
- Details and limits: docs/RW_THROUGHPUT_DIAGNOSIS.md,
  docs/ACCOUNT_RW_CANDIDATE.md and docs/RELEASE_STATUS.md.

## 1.1.0 - Account read/write mount

- Adds the opt-in `sberdisk_rw` rclone backend for a single Linux/amd64 mount
  providing reads and writes across one account. The separate read-only and
  sandbox backends remain available.
- Supports separately verified file creation, move, soft-delete, durable
  writeback recovery and opt-in non-atomic replacement with preserved backups.
- Packages the matched host, account plugin and read-only journal inspector.
  Linux staging verifies the archive SHA-256 before extracting any binaries
  and never activates the mount automatically.
- Authentication delivery behind NAT is not part of this release.


## 2026-12-17 — two-client live recovery

- Verified recovery of two interrupted Transmission downloads on a separate
  VPS mount, both full cold reads and independent read-only rclone copies.
  The [release audit](docs/RELEASE_STATUS.md#live-two-client-recovery-on-the-vps)
  records timing and limits. Both finals and all source objects were retained.
- Documented manual Windows JWT delivery. Authentication behind NAT remains
  untested and outside v1.

## 2026-12-17 — production read-only rollout and exact-head CI

- Hosted GitHub Actions run 49886530235 passed all 8 jobs for source commit
  70401a99baaab48bb10abdc9c8ef63c1f11d1d14, including Windows journal,
  ChunkFUSE race, qBittorrent/kernel-FUSE, stock crash recovery and offline RC
  package jobs. GitHub artifact 17039918090 is 59,474,988 bytes with outer
  artifact digest
  ee82196fedef093bd82a984fea80a9c12a30c05ba22388e4b3b63dac8d80bbe0.
- The sealed 960-file source archive passed A/B identity checks
  (SHA-256 689b0ea6dcf11d9544c328adff70df204699888e250bc68a92c5ad58b6476962).
  No Go, module, or offline builder input changed after the independently
  audited binary build at 9798357. Two audited binary roots matched the six
  expected hashes. Two current-source Linux/amd64 package assemblies were
  byte-identical and passed the package verifier (SHA-256
  29af07f19d7ba9a64681a4d9f0da71cc47ff8d81a51400a020fc1868c49f7b1f).
  Docker Engine was unavailable in this Windows session; the exact-source
  hosted packaging job did build and verify the RC. The package manifest
  intentionally remains production_accepted=false.
- After a hash-bound review, the staged read-only candidate was switched onto
  /mnt/sberdisk under the 180-second rollback watchdog. Candidate API listing,
  both retained sentinel sizes/full SHA-256 values, and EROFS passed. A
  controlled service restart changed PID 22341 to 22454; API, both sentinels
  and EROFS passed again. The watchdog was disarmed only after all checks.
  No cloud mutation, VPS reboot, or third-party Docker change occurred.
- Post-rollout VPS state: fuse.rclone ro, service active with zero restarts,
  path watcher active, 69% disk use with about 13.28 GB free, about 3.2 GiB
  RAM available, no swap, and all three existing containers running.
- Re-audited the retained 11h11m10s two-Transmission endurance result:
  637,534,196 final bytes, 1,178 exact owned source purges, exact
  2,470,445,056-byte provider quota release, post-purge cold SHA/EROFS for
  both files, 155,971,584-byte peak memory and OOM=0. The installed ChunkFUSE
  binary hash matches this candidate. Its terminal transfer-ledger snapshot
  is unavailable, and the run did not exercise restart-under-load. Other
  expensive real Transmission/qBittorrent, 4-GiB lifecycle, 1,491-source
  purge and crash-recovery results were reused because no Go/module inputs
  changed. The historical quota variance remains accepted by the user after
  exact later write accounting.
- An isolated read-only FUSE shadow unit recovered after its own cgroup's
  network access was blocked and restored. Both sentinel files retained their
  full expected SHA-256 values on the same mount PID; the production RO mount
  was unchanged. This verifies recovery from controlled egress loss, not an
  external carrier outage or a private-overlay/NAT topology.
- v1.0 is not published by this entry. Gate B still lacks a live private
  overlay/outbound-only acceptance for a VPS behind NAT; the current tested
  token path is restricted PC-to-public-VPS SSH push. Future action-required
  recovery also remains a user-attended case. See docs/RELEASE_STATUS.md and
  docs/REMOTE_AUTH.md.

## 2026-12-16 — Validate hosted RC and protected auth recovery

- The read-only mount path unit now starts when its 0600 token already exists
  and also watches for later token delivery. A live one-reboot shadow test
  confirmed automatic mount startup after scheduled token delivery, 146-entry
  read access, and `EROFS`; the original production mount was restored and
  checked afterward. The shadow service logged a non-fatal "no overview data
  found" message during startup; see `docs/RELEASE_STATUS.md`.
- Added a root-run one-shot rollback helper and 180-second systemd timer.
  The helper verifies the retained unit/config backup identities before
  restoring the incumbent read-only service. Its mocked restore and
  fail-closed checks passed; it remains unarmed until final hosted CI and the
  reviewed production rollout.

- The hourly JWT delivery worker was later found stopped with Task Scheduler
  result `0xC000013A` (cause unknown). A fresh path, ACL, pinned-host,
  forced-command and verified-TLS API preflight passed. The existing task was
  restarted and provider-verified delivery succeeded at 15:56 UTC. JWT expiry
  refresh and whole-VPS reboot recovery remain unproven.
- Task Scheduler now has a bounded three-retry, two-minute recovery policy for
  unexpected worker failures. A manual SSO requirement is logged and exits
  cleanly without retries. The live task definition and installed runner hash
  match the repository. A scheduled time-trigger probe confirmed the retry
  policy; the manually started auth instance itself required manual recovery
  after a forced termination.
- The Windows renewal loop now logs `delivery=not-attempted` and exits nonzero on `manual-login-required`; it preserves the prior VPS token and does not retry unattended login hourly. PowerShell syntax passed; the pinned, networkless Docker static guard passed 5/5. The installed Task Scheduler copy initially remained untouched. After the user's attended window and a fresh path/ACL/host-key/API preflight, the exact runner was installed at 04:03 UTC, the previous copy was retained as a private hash-verified backup, and only the delivery task was restarted. Its first run recorded `renewal=ok-or-not-due delivery=provider-verified` without MFA. JWT expiry refresh and VPS mount restart/reconnect remain unproven.
- The documentation checkpoint commit `d7c4790` triggered hosted run `49647066601`. Its qBittorrent/FUSE job stopped in apt dependency installation with exit 100 before the test began; detailed logs require repository-admin access. The exact pinned Ubuntu 24.04 apt install succeeded in a clean local Docker container, so CI now gives apt three bounded transport retries while retaining the exact qBittorrent/libtorrent versions. Hosted run [49648562269](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49648562269) on `b10ab9854576b51114410f3bc92c6ee50f60adca` passed all 8/8 jobs, including the qBittorrent/FUSE gate. GitHub lists RC artifact SHA-256 `55cb79428051cf476eef1d239b7891a3c4cd93f3f3e955e8630d72d43f5bbebc` (59,459,093 bytes).
- The latest documentation checkpoint `dfecd69a21c5b910b939ec4bf66ef45e3bea64b9` passed all eight hosted jobs in run `49676620294`; the hosted RC artifact is 59,460,245 bytes, SHA-256 `f193d5ce5f1219397d010c08789413824dc45cabbe90bd474504e83b9a059c05`. The Task Scheduler completed four consecutive full hourly intervals at 2026-12-15 21:41:15, 22:41:16, 23:41:18 and 2026-12-16 00:41:21 UTC with `renewal=ok-or-not-due delivery=provider-verified`. This proves repeated delivery while the JWT is valid, not refresh after expiry; no MFA challenge occurred.
- Hosted GitHub run [49633823278](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49633823278) passed all eight jobs for `6a3eff18f13a338e391a7a476a0276022af0d856`. The hosted RC artifact digest is `sha256:f7b7530dab0d6ae2897aa949a57199f58eef5fc5c81a405f672c2b0999f153b6`.
- The exact reproducible local A/B package for product source `bcafe382aaec994fbee7c21eb092ebb5b14df156` remains verified at ZIP SHA-256 `d08fda6703922a19d60567c6b5772e42d2a098b304d1d008dfb76e50ea0c6d87`. The only changes from that source to the hosted-green `6a3eff1` are three documentation/backlog files; no Go or test source changed.
- The candidate RO host/plugin and auth CLI were staged in a versioned release and SHA-verified. A single `restrict` SSH key now reaches the fixed forced importer. One headless task call and one scheduled worker call both reported `renewal=ok-or-not-due` and `delivery=provider-verified`; MFA was not triggered. The VPS token remains in tmpfs at `0600 sberdav:sberdav` and its Authorization value matched the trusted PC in memory.
- The isolated candidate FUSE mount listed 146 entries, rejected creation with `EROFS`, and passed the same checks after an explicit service restart. A separate no-token path-activation simulation started the RO shadow mount after a temporary token appeared and passed listing/EROFS. Temporary mounts, tokens, units and transfer files were removed. The production mount remains on PID 2123201 with zero restarts; no production service switch or VPS reboot was performed.
- Hosted run `49848789042` passed all 8 jobs on `dd99645`. The user accepted the historical 8,537,580-byte quota variance as a documented limitation: a later isolated write scope showed an exact `UsedBytes` increase equal to the uploaded sources and finals. No provider response is required; the unsent support draft is superseded. The variance no longer blocks release, while `production_accepted=false` remains until other gates pass.
- The Windows renewal task now includes an hourly recovery trigger alongside its interactive logon trigger. An isolated scheduled action recovered after forced termination; the updated actual task has both triggers, the expected runner hash, and a fresh provider-verified delivery. JWT-expiry refresh, direct termination of the actual worker after this change, and VPS reboot remain untested.
- Exact production unit/config rollback copies are stored root-only under `/var/lib/sberdav-maintenance/`. The versioned switch review, including a 180-second one-shot automatic rollback watchdog and required read/SHA/EROFS checks, is prepared at `dist/production-rollout-review-6a3eff1.json` (SHA-256 `9b1b3b0675503778a47ea94e7309b8b59f87058bd5e2f5484601f3a728be6c04`). It is not armed or executed pending the remaining acceptance gates and rollout window.

## 2026-12-15 — Prepare unattended verified token delivery

- `token import --verify` checks the candidate JWT through verified-TLS
  `GET /profile` before atomic save and retains the existing credential on
  verification failure. Verified imports skip an unchanged valid token so
  periodic delivery does not rewrite the mount's credential file.
- Added a restricted SSH forced-command importer and Windows logon/hourly
  headless-renewal/stdin-delivery task using the existing SSH endpoint. The
  task uses the pinned host key and records only redacted status. It adds no
  listener or port forwarding.
- Focused Go tests, `go vet`, Windows/Linux CLI builds, PowerShell parse and
  static service guards passed. The SSH route and task remain templates only;
  they are not installed or live-accepted. Production mount unchanged.

## 2026-12-14 — Keep the native mount across JWT rotation

- The candidate read-only systemd unit now reads the protected tmpfs token
  through the backend's per-request reload source. A restricted pre-start
  helper admits the root-owned bootstrap token; the path unit starts an
  absent mount but does not restart an active FUSE process after rotation.
- The previous `LoadCredential` snapshot and restart unit contradicted the
  v1 same-mount JWT acceptance contract. Actual provider-backed rotation,
  reconnect and reboot acceptance remain open. The active VPS production
  mount and running endurance actor were not changed by this source update.
- The native synthetic path/rotation probe, exact unit `systemd-analyze verify`,
  focused rclone token-file replacement test and Windows unit checks passed.

## 2026-12-14 — Make native auth watcher read the protected bootstrap token

- The VPS bootstrap token is `root:root 0600` in tmpfs, while the candidate
  mTLS watcher runs as `sberdav`. Its first token comparison would fail before
  a remote refresh. The unit now invokes a narrowly scoped privileged helper
  that accepts only an existing regular `0600` token owned by root or
  `sberdav`, refuses symlinks, and hands ownership to `sberdav`; an absent
  token remains available for first remote import. The watcher itself stays
  unprivileged and uses the staged release auth binary.
- The Linux unit contract and shell syntax passed offline. A synthetic VPS
  root-owned token was handed to `sberdav` and a symlink was refused; the real
  root-owned token, production mount, and active endurance actor were unchanged.
  The helper is installed inactive. Actual mTLS renewal and rotation remain
  open until attended SSO and private overlay are available.
- An isolated native systemd oneshot repeated the handoff under the watcher's
  unprivileged user, strict filesystem sandbox, disabled network and
  `ExecStartPre=+`; its synthetic token became readable and the unit exited 0.
  The fixture was removed while the real token remained root-owned 0600.

## 2026-12-14 — Recover metadata GETs on a busy HTTP/2 connection

- An unrelated active response can keep an HTTP/2 connection busy after a
  metadata header timeout. Closing idle connections did not retire that
  connection, so the permitted retry could hit the same stall again.
- After an admitted timeout/reset retry, standard transports now use a
  separate connection pool with keep-alive disabled for that retry. TLS,
  proxy, dial, header timeout, redirects and read-only wrappers are retained;
  active bodies and upload transports remain intact. Retry counts, deadlines
  and mutation rules are unchanged; custom transports retain prior behavior.
- The busy-stream loopback negative control failed on the old SDK in normal
  and read-only modes (two GETs, one connection). The fix recovered on the
  second connection and preserved the original response bytes. Full SDK race
  passed in 64.681s; ChunkFS race in 76.979s, vet and owner build passed.
- The real endurance actor remains sealed to `6eec3bb`; this change is not
  deployed into it and does not establish a new live-provider PASS.

## 2026-12-13 — Complete beta source GC and rebuild the internal RC

- The ordinary-layout beta fixture reached terminal GC for all 625 reviewed
  source IDs. The exact final remains intact, has no source references, and
  passes the independent local manifest/receipt audit.
- The apparent GET-only transport failure was a planner scope bug: terminal
  `retained` GC history for alpha blocked an unrelated completed beta job.
  The purge planner now skips terminal retained transactions entirely, leaving
  their live reference protected and outside purge authority. A focused race
  regression passed on VPS (3.041s).
- A new read-only beta purge plan matched all 625 exact source identities,
  paths, sizes and SHA values and preserved the final. The first bounded batch
  is running with at most 64 single-ID purge requests; quota release is not yet
  proven.
- Built and audited a reproducible internal Linux/amd64 RC from `b0f1574`.
  The ZIP repeated byte-for-byte; OOM count was zero. This does not claim
  hosted CI or production acceptance.
- Removed the exact completed temporary RC build tree after local checksum
  verification, freeing 544,047,104 bytes on VPS. No durable test or recovery
  evidence was removed.

## 2026-12-12 — Use the guarded Windows browser-auth helper

- Updated the trusted-PC browser wrapper to the helper containing the
  fail-fast SSO interaction guard. Forced headless renewal returns
  `action_required` when Sber ID needs user input; attended `browser-login`
  still verifies the resulting JWT through `GET /profile`.
- Live attended login passed in the dedicated Chrome profile. Headless refresh,
  VPS credential rotation and production auth lifecycle acceptance remain open.
- Added a focused Linux GC recovery regression: an uncertain source deletion
  followed by a transport error in exact trash reconciliation logs the
  `source_reconcile` phase and never replays DELETE. This offline result does
  not explain the earlier live worker's generic `volume_recovery` failure.
- Extended that regression through the live-shaped `NetworkStore` and
  `TransferBudget` decorators. Separately, one GET-only `/quote` on VPS used
  the original ledger (one operation, zero payload bytes), with no token or
  mount changes. The current snapshot is not a causal post-purge comparison.

## 2026-12-12 — Finish current-token handoff and audit alpha recovery

- The current authorized token was handed off to VPS tmpfs with mode 0600;
  verified-TLS `GET /profile` passed before and after atomic replacement, with
  no mount restart. A GET-only alpha recovery using the byte-identical
  `e51486a` binary still failed at generic `volume_recovery` / HTTP 0; state and
  the unknown DELETE remain preserved. The completed 32 MB temporary build
  tree was removed after saving its provenance log.

## 2026-12-09 — Repeat completion corruption recovery refusals in Linux CI

- Added five `-race` repetitions of queue corruption/rebinding/overflow and
  unsafe or corrupt history refusal. CI requires five explicit PASS records
  for each test. These are local-only fixtures with no provider requests;
  hosted execution is pending.

## 2026-12-09 — Repeat completion cancellation recovery in Linux CI

- Added five `-race` repetitions of source GET cancellation/deadline
  classification and graceful worker shutdown while the immutable GET is
  blocked. CI requires five explicit PASS lines for each test. The tests
  preserve attempt=0, pending state, no seal and no mutation request. The
  workflow change is committed but hosted execution is still pending.

## 2026-12-09 — HTTP/2 mounted completion shutdown coverage

- Extended the kernel-FUSE unknown-final shutdown fixture with verified TLS
  HTTP/2 applied and absent outcomes. The HTTP/2 mock applies or rejects the
  upload, withholds the final response, and observes cancellation of the
  request stream on unmount. CI requires explicit PASS lines for all four
  protocol/outcome combinations. The Linux test binary cross-compiles; runtime
  execution remains pending, so no acceptance pass is claimed.

## 2026-12-09 — HTTP/2 multipart cancellation regression

- Extended the no-blind-retry multipart cancellation case to verified loopback
  TLS HTTP/2 alongside HTTP/1.1. The fixture confirms the negotiated protocol,
  cancellation result, one session POST/one multipart POST, and persistent
  journal quarantine after reopening a fresh writer. Five focused local
  iterations passed. Linux CI now repeats both cases five times under `-race`
  and requires all ten PASS markers. This does not establish provider-side or
  mounted FUSE cancellation behavior; those release gates remain open.

## 2026-12-09 — Real-provider Transmission/FUSE dual-crash recovery PASS

- One-use scope `/_go_sberdisk_rwtest_v116dual_2ac1d36a63574c2f` passed
  against SberDisk with verified TLS. Stock Transmission and its separately
  owned FUSE writer were SIGKILLed at an acknowledged partial-write boundary.
  Cold read-only recovery verified provider identities, staged records and
  EROFS; Transmission resumed and produced the exact 8 MiB final SHA-256
  `f05d7fc1a3a636e5acdaee76a78350a1fdb28d6e4aabd6c10a9ec0fc5cf6e366`.
  The run reused eight pre-crash blocks, verified 48 staged records, and ended
  at cumulative ledger 29,360,128/150,000,000 bytes and 112 operations. Plan
  SHA-256 `5bb71828270f2349802fe2f13235b97553d188830da8ba841178d11b4df17975`;
  unit `sberdav-v116-dualcrash-2ac1d36a63574c2f.service` exited 0 in 150.71s,
  peak memory 44,716,032 bytes, swap 0, restarts 0. No final publication,
  cleanup, delete or purge was part of this test. Earlier failed scopes remain
  retained and must not be replayed.
- A separate mutation-blocked local audit of terminal receipts, sealed plan,
  seed SHA, manifest and original cumulative ledger passed. It confirmed no
  pending SDK upload intent and no test mount. VPS disk before temporary-binary
  removal was 35,038,072,832 used / 6,470,725,632 free; after removing only
  `/var/tmp/v116-dualcrash-linux.test` (22,507,520 bytes), it was
  35,015,565,312 used / 6,493,233,152 free (85%). Since the recorded turn
  baseline, used space is up 14,696,448 bytes. Available host RAM was
  2,568,564,736 bytes, swap 0; production RO PID 2123201 remained active with
  zero restarts and 30,703,616-byte current / 32,559,104-byte peak memory.
  Credential remained on tmpfs with mode 0600. Hosted CI, broader restart/fault
  coverage, multi-client endurance and production acceptance remain open.
## 2026-12-09 — Prepared real Transmission/FUSE dual-crash gate

- Added an opt-in real-provider test that stops stock Transmission at a stable
  partially written boundary, sends SIGKILL to Transmission and its separately
  owned FUSE process, then checks exact read-only recovery state, block IDs,
  staged bytes and EROFS before resuming Transmission to a full 8 MiB SHA-256
  check. The test seals its exact scope/source/budget plan before creating the
  provider root; GC, delete and purge are disabled. Linux/amd64 test-binary
  compilation passed. The existing offline stock crash/resume regression had
  already passed on the VPS.
- The first real attempt stopped at local credential validation: the approved
  `/run/sberdisk-credentials/token.json` existed with mode 0600 but was empty.
  No DNS/profile/quota call or provider mutation occurred, and no provider test
  root was created. Its failed unit and empty local scope are retained. The
  test now validates token presence before creating local scope state and
  records the plan SHA in its terminal receipt. Real-provider acceptance
  remains open until a valid non-empty private token is available.
- After a valid JWT was securely copied from the Windows credential store,
  Windows and VPS `doctor` both returned HTTP 200 with certificate validation
  enabled. The next one-use scope
  `/_go_sberdisk_rwtest_v116dual_ce51a61bc6d748ec` created only its empty
  provider root, then failed before the first transfer: the parent pre-created
  a mountpoint that the owner helper creates itself. The scope is retained and
  will not be replayed. The harness no longer pre-creates that mountpoint;
  rebuilt Linux test binary SHA-256 is recorded by the next run.
- VPS disk was 85% used with 6,507,831,296 bytes free at final check; net
  used-space change over this work was +98,304 bytes. Docker overlay was 6.8
  GiB, Go build cache 681 MiB and retained test/evidence data about 1.2 GiB;
  none was removed because it is active build state or retained evidence. Host
  available RAM was 2,579,402,752 bytes, swap 0; production RO rclone PID
  2123201 remained active with 0 restarts and 31 MiB peak. No OOM was
  reported. No temporary VPS artifacts were removed.

## 2026-12-09 — Preserve completion retry state on graceful cancellation

- A worker cancelled during read-only source verification now exits without incrementing the completion attempt counter or scheduling backoff. Corrupt or uncertain state retains the existing review/quarantine behavior. The new regression passed on the target VPS with `PrivateNetwork`, 20% CPU, 768 MiB RAM and no swap; the job remained pending at attempt 0 with no seal or provider requests. Bounded normal unmount during an unknown final POST response is covered separately in `docs/TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md`.

## 2026-12-07 — upload journal inspection and bounded Windows replacement

- Serialized upload-journal scans and reads with same-process marker updates so diagnostic/recovery readers cannot observe partial marker transitions. Windows retries transient rename sharing failures for a bounded 140 ms and fails closed if a separate handle continues to block replacement. Focused Windows regressions and vet passed; Linux SDK/ChunkFS VPS suites passed under `PrivateNetwork`. The full VPS ChunkFUSE suite exposed and led to correction of a stale 12-hour expectation for the 4 GiB saturation case; the focused corrected test passed. A post-fix full run stalled in a stock/FUSE test after publication; that test passes when isolated, and both outcomes are retained as an unresolved suite-level issue. See `docs/SDK_UPLOAD_OWNER_CONTEXT.md` and `docs/VPS_KERNEL_PREFLIGHT.md`.

## 2026-12-06 — Partial multipart request body reset

- Added a TCP reset fixture after the peer reads 32 KiB from a 4 MiB multipart part. SDK quarantine and no-replay passed in Docker and VPS race runs; the complete SDK race suite and vet passed in Docker. The test does not infer remote cleanup from a client-side reset. Simultaneous client/FUSE kill remains open. See `docs/VPS_UPLOAD_SESSION_RESPONSE_CUT.md`.
## 2026-12-06 — HTTP/2 upload-session response cut

- The offline mutation guard now permits HTTPS test endpoints only on loopback with an explicit port; TLS verification remains enabled. Added a real HTTP/2 TLS stream-reset regression: after a partial successful session response, the SDK keeps the path quarantined and sends no repeat POST. Five focused race tests passed in Docker and on the VPS with `PrivateNetwork`, no token or provider API access. The complete SDK race suite and vet passed in Docker. Multipart mid-body and simultaneous client/FUSE kill remain open. See `docs/VPS_UPLOAD_SESSION_RESPONSE_CUT.md`.
## 2026-12-06 — Truncated upload-session response recovery

- Added a regression for a session-creation POST whose successful response body is cut mid-JSON. The SDK retains the uncertain marker and refuses to repeat the pathname mutation. Focused Linux race passed in Docker and on the VPS under `PrivateNetwork` with no credentials or provider access. This validates quarantine behavior only; it does not prove whether SberDisk created a session. See `docs/VPS_UPLOAD_SESSION_RESPONSE_CUT.md`.
## 2026-12-06 — Safer upload-preflight transport diagnostics

- Added fixed transport-family labels for otherwise unclassified preflight failures. The label is derived only from Go error types; it never includes error text or private request details. Existing GET retry bounds, durable name claims, and no-replay behavior are unchanged. Focused SDK and ChunkFUSE Linux race tests passed offline and on the VPS under `PrivateNetwork`. This adds diagnostic detail for any future failure; it does not explain or authorize replay of the retained 1-GiB actor. See `docs/VPS_KERNEL_PREFLIGHT.md`.

## 2026-12-06 — VPS post-purge readback

- Confirmed both final ordinary-layout files after source purge with a cold read-only FUSE mount and independent normal rclone. Both full SHA-256 values and byte counts matched the publication receipts; FUSE writes returned `EROFS`. The rclone reader used the read-only plugin and exact sandbox paths. Setup failures and the final wrapper CRLF false negative are documented; the downloaded files themselves passed. The transfer ledger changed only for the FUSE read, not rclone. Production RO stayed active at PID 2123201 with zero restarts. This closes readback for the consumed scope, not full v1 acceptance. See `docs/VPS_PURGE_RECOVERY_V21.md`.

## 2026-12-06 - VPS shared purge completed with one retained unknown intent

- Bounded v22 completed the next 64 IDs: 1,225 confirmed, one retained, 10 untouched; independent audit verified all 128 receipts. Final v23 owner log and durable queue show terminal `complete`: all 10 last IDs confirmed, 1,235 total confirmed and one retained. The v23 wrapper reported false because it rejected the owner's valid `complete` phase; independent receipt/transaction audit verified all 10 targets, so the consumed actor was not rerun. Ledger is 37,535,022,792 / 39,000,000,000 bytes and 18,005 ops; provider quota availability increased 2,589,978,624 bytes. Production RO PID 2123201 unchanged. Post-cleanup cold kernel and normal rclone readbacks remain. Details: `docs/VPS_PURGE_RECOVERY_V21.md`.

## 2026-12-06 - VPS bounded purge resume v21

- After the successful GET-only recovery, a fresh review selected the exact next 64 owned IDs (134,217,728 bytes). All 64 completed; an independent local audit verified all 128 SDK attempt/absence receipts against target intent digest, ID, size, phase and transaction state. Combined transaction is 1,161 confirmed, one retained, 74 untouched. Delta: 637,534,196 bytes / 236 operations; ledger: 35,622,420,204 / 39,000,000,000 bytes and 17,555 ops. The guard ended normally; test mount absent and production RO PID 2123201 unchanged. Details: `docs/VPS_PURGE_RECOVERY_V21.md`. Remaining cleanup and independent cold/rclone readback are open.

## 2026-12-06 - VPS shared purge recovery v21

- Preserved the failed v20 actor after its guard stopped it before any selected purge receipt. A local-only ledger increase changed the cap from 36 GB to 39 GB while preserving 34,347,351,812 reserved bytes and 17,211 operations.
- A fresh GET-only recovery verified the exact transaction and committed `recovered`: 1,097 confirmed, one retained, 138 untouched. It sent zero purge mutations and changed no SDK journal files. Delta: 637,534,196 bytes / 108 operations; total: 34,984,886,008 / 39,000,000,000 bytes and 17,319 ops. Production RO stayed on PID 2123201 with zero restarts. Evidence and limits: `docs/VPS_PURGE_RECOVERY_V21.md`; the next bounded resume and independent cold reads remain open.

## 2026-12-05 - VPS owner-purge recovery records retained exact ID

- A bounded, GET-only successor confirmed provider ID `1524174472` (2 MiB)
  remains in Trash and safely changed its owner transaction state from
  unresolved `intent` to `retained`. The 585 prior confirmations remain; 650
  other sources remain unattempted. No purge POST was sent or replayed, and the
  SDK journal stayed unchanged. Ledger delta: 637,534,196 bytes and 108 ops;
  final 28,097,838,943/32,000,000,000 bytes and 15,100 ops. VPS peak memory
  47,144,960 bytes, OOM events zero, test mount absent, production RO PID
  2123201 unchanged. The remaining targets, cold readback and production
  acceptance are still open. See `docs/SHARED_STAGING_TWO_STOCK_LIVE.md`.

# Changelog

## 2026-12-09 — Read-only replacement inspection and recovery

- `sberdisk replacement inspect` and `recover` now require a read-only SDK
  client that blocks every non-GET request on all transports. A dedicated
  `SandboxReplacementInspector` exposes only inspection and GET-proven local
  recovery; `resume` remains the explicitly mutating operation. Focused CLI
  and SDK tests and `go vet` passed.
- The retained candidate-receipt SIGKILL scope
  `/_go_sberdisk_rwtest_v1replacecrash_6661403471634310` passed exact
  mutation-blocked inspection and recovery. Full target/backup SHA and IDs
  matched; local journal reached `complete`, pending markers reached zero,
  and attempt/admission evidence stayed byte-identical. No cloud mutation,
  cleanup or purge occurred. See
  [replacement recovery](docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md).
- Linux and Windows CI now repeat the read-only inspector and transport guards
  five times and require all ten named PASS lines; the exact Windows step
  simulation passed locally. Hosted workflow execution remains open.

## 2026-12-06 — bounded VPS purge pass v19

- The next 64 exact owned IDs completed on VPS with 128 confirmed SDK receipt files. A separate local audit recomputed the next-target set from v18 state and matched receipt intent digest, provider ID and size for every target. Combined state is 1,097 confirmed, one retained, 138 untouched. Ledger is 33,911,144,179 / 36,000,000,000 bytes and 17,130 operations (pass delta 637,534,196 bytes / 236 operations). Production RO stayed on PID 2123201 without restart. The consumed run and evidence are retained under ignored `dist/`; do not replay it.

## 2026-12-06 — continued VPS cleanup with the next 64 exact IDs

- Bounded v18 pass succeeded on the reviewed next 64 owned chunks (134,217,728 bytes). Independent local audit reconstructed the same 64 targets from the previous transaction and matched every attempt/absence receipt pair to exact provider ID and size. Combined state is 1,033 confirmed, one retained, 202 untouched. Ledger is 33,273,609,983 / 36,000,000,000 bytes and 16,894 operations; pass delta was 637,534,196 bytes / 236 operations. Production RO unit remained PID 2123201 with no restart. Do not replay v18; remaining cleanup and readback acceptance are open.

## 2026-12-06 — recovered and advanced the VPS combined purge

- The new immutable-final body retry completed a real GET-only recovery on VPS: the blocked transaction became `recovered` with its exact 905 confirmations, one retained target, and 330 untouched targets preserved. The fresh final proof spent 637,534,196 bytes and 108 operations; SDK mutation journal remained unchanged.
- A separate reviewed v17 resume pass purged exactly 64 of the next 64 owned chunks (134,217,728 bytes) and independently confirmed all 128 SDK attempt/absence receipts by provider ID and size. Transaction state is 969 confirmed, one retained, 266 untouched. The pass spent 637,534,196 bytes and 236 operations; cumulative ledger is 32,636,075,787 / 36,000,000,000 bytes and 16,658 operations, with no reset. Owner process exited successfully, test mount absent, VPS peak about 33 MB with zero swap/OOM, and production RO PID 2123201 remained active without restart. Do not replay v16 or v17. Private plans and evidence stay ignored under `dist/`; the remaining cleanup, cold-read, ordinary-reader and production acceptance work is open.

## 2026-12-05 — one bounded restart for failed immutable-final reads

- Completion GC now restarts a full immutable-final proof once after any body-read error when close succeeded and the caller context remains live. The second GET must still pass full size, SHA-256, and post-read identity checks; close errors, cancellation, integrity failures, and a second read failure stop the proof. The focused Linux regression binary compiled locally, `go vet` passed, and the targeted offline test passed on the VPS. This VPS regression used no SberDisk credentials or API requests; the prior live cleanup run remains blocked and was not replayed.

## 2026-12-05 — owner purge recovery retains exact still-trashed intent

- GET-only recovery can durably mark a queue `intent` as `retained` only when a fresh exact-ID observation proves the original object remains in Trash and the SDK has neither attempt nor pending receipt. The retained object is skipped permanently in that transaction; resume can continue other reviewed targets without replaying its POST. Exact observations are revalidated on every resume. The complete result/log now reports retained counts separately from confirmed purges.
- The updated owner recovery test and five-stage actual-SIGKILL fixture passed; all completion purge race tests passed (217.983s, network isolated). Current full ChunkFUSE race passed in 793.382s, and nested `go vet ./...` plus CLI build passed. Full suite initially timed out at the default 600s, then exposed one stale progress-log expectation; the corrected complete run passed. VPS successor remains open. Prior VPS transaction/evidence was not changed.

## 2026-12-05 — real-provider P0-02 upload-preflight retry evidence

- Live canary can inject one synthetic `ECONNREFUSED` before `/files` preflight; retry then reaches the real verified-TLS provider. Four bounded POSTs uploaded one 4-KiB owner-bound object. Separate GET-only review confirmed provider ID, full SHA-256, owner receipt and zero mutations. The consumed writer harness initially failed a too-strict page-count assertion after successful upload; it was corrected and Linux SDK full race/vet passed. No writer replay. Production RO mount unchanged. See `docs/LARGE_AUTOMATIC_LIFECYCLE.md`.

## 2026-12-05 — GET-only диагностика owned purge

- Добавлены `sberdisk trash purge-inspect` и строго scoped `purge-recover` для локального SDK purge journal. VPS inspect подтвердил, что неопределённый ID остаётся в Trash; mutation не отправлялась. Транзакция ChunkFUSE остаётся blocked, поскольку в SDK journal нет attempt receipt. Повторять исходный POST запрещено.
- `go test ./cmd/sberdisk`, `go vet ./cmd/sberdisk`, targeted owner-fence race и полный Docker release gate `go test -race -count=1 ./cmd/... ./internal/... ./pkg/...` плюс `go vet ./cmd/... ./internal/... ./pkg/...` прошли без сети при лимитах 1 CPU/2 ГиБ. Переносимость race fixture исправлена на `t.TempDir()`.

## 2026-12-05 — завершён cold-read 3 ГиБ с HTTP 422 retry

- Точный отдельный read-only successor завершился успешно: все 3 221 225 435 байт и SHA-256 финала совпали, EROFS подтверждён, provider mutations — 0, mount отсутствует, пик памяти 66 764 800 байт, memory events — 0. Независимый терминальный аудит прошёл; cumulative ledger 86 883 539 702 / 96 000 000 000 байт, 37 632 операции, без сброса. Этот sealed build содержит bounded signed-422 retry, но предшествует свежему соединению preference; обычное rclone readback и live acceptance именно поздней preference остаются открытыми.

## 2026-12-05 — полная race-проверка cold-read кандидата

- Для текущего `chunkfs` пакета прошёл полный `go test -race` в network-isolated Docker за 153,692 с; `go vet` и три целевых регрессии диапазонов/идентичности также прошли. Live-acceptance свежих TLS соединений остаётся открытой: отдельные VPS purge и аудит всё ещё активны, production RO mount не менялся.
- Дополнительно прошёл полный root-контур `go test -race ./cmd/... ./internal/... ./pkg/...` и `go vet` тех же пакетов. SDK race занял 61,554 с; секреты и внешняя сеть в контейнер не передавались.

## 2026-12-05 — сверка 3 ГиБ cold-read owner

- Сопоставлены sealed owner и source SHA-256 завершившегося cold read после HTTP 422. Этот invocation использовал старую сборку без bounded signed-422 retry и не является live-проверкой нового кода; отчёт фиксирует ноль provider mutations и неполное чтение. Его не перезапускали. Для проверки исправления нужен отдельный fresh read-only invocation с новым ledger reservation.

## 2026-12-05 — проверка restart пагинации upload preflight

- Добавлен regression для сбоя transport на второй странице `/files`: retry возвращается к первой странице, обнаруживает target на второй и не отправляет session POST. Windows, Linux race и native VPS unit прошли; VPS запуск изолирован в `PrivateNetwork` с лимитами 20% CPU / 768 МиБ, без токена и API.

## 2026-12-05 — ограниченное восстановление upload preflight

- Перед первым session POST SDK теперь также делает ограниченный повтор metadata GET при отказе/обрыве соединения и сетевой недоступности. Существующий предел остаётся: максимум три полных листинга; session POST возможен только после успешного доказательства отсутствия имени. HTTP, отмена, TLS/JSON и неизвестные ошибки не расширяют retry.
- Connection-refused и network-unreachable прошли end-to-end race-тест, Linux vet и native VPS race unit за 10,987 с (20% CPU / 768 МиБ, PrivateNetwork, без credentials/API). Причина прежнего реального transport failure остаётся неизвестной.

## 2026-12-05 — native VPS regression фрагментированного staging

- Четыре race-сценария по 6144 записям проверены на VPS из текущей сборки: сохранение headroom, compaction, сохранность manifest при ошибке и предел мелких записей. Изолированный unprivileged unit прошёл за 56,437 с под лимитами 20% CPU / 768 МиБ, без сети к API и swap. Сценарий не доказывает экономию трафика на реальном провайдере.

## 2026-12-05 — безопасные категории сетевых ошибок upload preflight

- SDK теперь различает отказ/обрыв соединения, недоступность узла или сети и закрытый сокет. ChunkFUSE пропускает только фиксированные категории в журнал; исходный текст ошибки, URL и подпись не выводятся. Retry-политика и граница до POST не менялись.
- Проверка SDK прошла локально, три группы ChunkFUSE — в network-isolated Linux Docker с `-race`. Два classifier-теста из собранных Linux-бинарников прошли и на VPS (`PrivateNetwork`, user `sberdav`, CPU 10%, RAM 512 MiB, без credentials/API); текущий общий purge не затронут.

## 2026-12-05 — дедлайны фоновой авторизации

- Проверка статуса Manager в периодическом renewal учитывает контекст вызывающего кода при ожидании конкурирующего обновления. Поздний результат updated/current после дедлайна попытки не объявляется успехом, применяется обычный retry/backoff.
- Отрицательные тесты воспроизвели оба дефекта; 32 целевых race-проверки, Linux Auth/CLI 48 PASS / 2 SKIP, Windows 48 PASS / 5 SKIP, Linux vet и OOM=0. Live fresh SSO/MFA/overlay не приняты.

## 2026-12-05 — ограниченный выбор свежих signed GET соединений

- После транспортного таймаута или reset подписанного диапазона адаптер на одну минуту предпочитает отдельные TLS-соединения. Не меняются ограничения повторов, ledger и проверки идентичности. Окно не продлевается при новых сбоях внутри него; отмена вызывающим кодом, HTTP и ошибки целостности его не включают.
- Отрицательный контроль воспроизвёл повторное использование проблемного HTTP/2 соединения в двух режимах. Три целевых race-прогона пяти групп, vet и контроль OOM прошли. На реальном API новый механизм ещё не проверен.

## 2026-12-05 — штатное резервирование независимого readback

- `reserve-readback-budget` резервирует размер проверяемого финала + 1 байт и три логические операции в существующем ledger под блокировками исходного namespace/queue и по точному SHA-256. Никаких credentials, монтирования или облачных запросов; лимит и прежний расход сохраняются.
- Целевой Linux race (4.708 с), vet и сборка прошли; проверены отказ при активном owner/GC/purge, устаревшем SHA, неверном размере, недостатке байтов/операций и посторонних параметрах CLI. Реальная остановленная 3 ГиБ очередь ещё не проверена новой командой.
- Полная регрессия предыдущего `7bf1b8f` прошла; воспроизводимый Linux RC ZIP и независимый аудит сохранены (production_accepted=false). Alpha/Beta завершили 1236 soft-delete; запущен свежий GET-only общий purge-план.

## 2026-12-05 — независимый аудит первого общего purge двух заданий

- `scripts/audit_combined_purge_review.py` проверяет точное объединение двух завершённых, хешированных GC-транзакций и новый GET-only purge-план, включая общую контрольную сумму квитанций, два финальных объекта, отсутствие предыдущего purge и арифметику квоты. Не выполняет запросы или облачные операции и не выдаёт разрешение на purge.
- Девять офлайн-тестов на масштабе 626 + 610 чанков прошли, включая подмену ID, дублирование, неполное подтверждение, изменение финала, несовпадение снимков, ошибочный digest и JSON numeric aliases. Реальная квитанция Alpha совпала по SHA и каноническому Go JSON; совместимость обоих реальных планов проверена с явно синтетической квитанцией Beta и синтетическим purge-планом (не live acceptance).

## 2026-12-05 — ограниченное восстановление signed GET HTTP 422

- Опубликованные диапазоны допускают один отдельно учтённый повтор подписанного GET после HTTP 422 и новой сверки исходного ID/ревизии. Повторный 422 остаётся ошибкой. Обычный API 422, исчерпание бюджета и изменение идентичности не допускают повторного скачивания.
- Отрицательный контроль воспроизвёл прежний отказ, целевая Linux race-проверка пяти групп (6,185 с), vet и контроль OOM прошли. Реальный post-purge readback 3 ГиБ остаётся FAIL: причина ответа провайдера не доказана, новый код ещё не принят на реальном API.

## 2026-12-05 — изоляция корневой Go-регрессии

- Корневые `make test`, `make vet` и SDK CI проверяют `cmd`, `internal` и `pkg`, а не приватные артефакты `dist/`. Вложенные модули rclone и ChunkFUSE сохраняют отдельные проверки.
- `scripts/root_go.py` предоставляет те же корневые команды на Windows и Linux. Регрессия с двумя несовместимыми пакетами внутри искусственного `dist/` воспроизводит отказ старого `go list ./...` и подтверждает изоляцию новых команд.
- Все 11 корневых Linux-пакетов обнаружены (9 с тестами); полный scoped race прошёл. Четыре Python-теста прошли на Windows и Linux. Linux `make vet` прошёл в отдельном контейнере без сети. Первый запуск `make` остановился из-за отсутствия утилиты в тестовом образе; этот результат сохранён отдельно.
- Повторная Linux-проверка `make test` завершилась `SCOPED_ROOT_MAKE_PASS`, все счётчики OOM равны нулю.
- Аудитор релиза теперь требует точные 9 корневых пакетов с тестами и 2 без тестов. Отсутствующие, лишние, дублированные и неожиданные cached-результаты отклоняются. Шесть тестов аудитора прошли, сохранённый root race `eeffa46` принят (1179 PASS, 15 SKIP). При добавлении нового корневого пакета инвентарь аудитора необходимо обновить.
- Это исправление контура сборки, а не утверждение о полной Windows-совместимости файловых тестов или закрытии live v1 acceptance.

## 2026-12-05 — runbook и VPS-регрессия v1-кандидата

- Добавлено практическое [руководство Ubuntu](docs/RUNBOOK.md) с проверкой SHA,
  read-only staging rclone, авторизацией через защищённый файл, отдельным
  Transmission-сценарием и диагностикой восстановления.
- Изолированная репетиция распаковки, `stage-ro`, проверки bash-фрагментов и
  загрузки read-only провайдера прошла на VPS без токена и без изменения
  production mount. Полная regression-контейнерная проверка `10b2f35` также
  завершилась успешно; production acceptance остаётся открытой.
- Следующий полный Docker-кандидат `eeffa46` прошёл root/rclone/ChunkFUSE
  race+vet и offline-сборку без OOM. Повторная упаковка и extraction smoke
  дали архив SHA-256 `078b9c830bf8c51224f1dd17344d37d7ce95080032b2462b0ca87c9944de4389`;
  архив остаётся внутренним кандидатом, `production_accepted=false`.

## 2026-12-04 — apply a reviewed transfer limit from ChunkFUSE CLI

- `increase-transfer-limit` updates the existing stopped sandbox ledger
  under the original namespace and queue locks. The exact ledger SHA-256
  and explicit approval bind the requested ceiling. It uses no credentials
  or network client and preserves accumulated spend and attempts.

## 2026-12-04 — distinguish slow phases of published FUSE reads

- Slow ordinary SberDisk reads report the lookup, range opening, payload
  read and closing proof times together. The report includes byte counts
  and elapsed times without filenames, provider IDs or signed URLs.

## 2026-12-04 — allow reviewed transfer ceilings for ordinary files over 1 GiB

- An explicitly configured ordinary file tier above 1 GiB supports a
  cumulative transfer ceiling up to 96 GB. The local maintenance handle
  takes the same exclusive ledger lock and preserves counters on a
  hash-checked increase.

## 2026-12-04 — preserve shared staging progress around quarantined uploads

- Quarantined records still count against the staging limit. A disjoint
  write can reclaim enough space from writable files. When writable staging
  is insufficient, the request fails before flushing any of it.
- Requests on a quarantined file keep its pending state and leave other
  files' staging alone. A new uncertain upload still stops the request.

## 2026-12-04 — let cancelled file requests leave shared staging admission

- A write, truncate or fsync waiting for another file's staging operation
  returns when its context expires. The operation that already holds
  admission keeps responsibility for its commit.

## 2026-12-04 — validate ChunkFUSE file ranges before reserving staging

- Reject an out-of-range write before staging its prefix or flushing a
  different file. An invalid truncate also leaves the shared staging and
  transfer ledger untouched.

## 2026-12-04 — preserve credentials published during JWT renewal

- Imports and automatic JWT publishers share a local file lock. A renewal
  compares the credential file it started with before writing. The watcher
  retries verification when another writer changed the credentials during
  the request.

## 2026-12-04 — respect caller cancellation while waiting for JWT renewal

- Credential reads and refresh requests can leave the renewal queue when
  their context expires. The active renewal remains serialized and can
  commit a fresh credential once.

## 2026-12-04 — include the last block of the configured file ceiling

- Round the virtual `statfs` capacity up to whole blocks. The write and
  truncate checks still enforce the configured byte limit.

## 2026-12-04 — reserve disk space for the serialized volume manifest

- Account for the exact size of the temporary manifest in the shared SSD
  reserve until its replacement completes. A refused reservation leaves the
  current manifest available for a retry.

## 2026-12-04 — roll back uncommitted file creation

- Sync a new volume's parent before naming the file in the namespace tree.
  A definite failure before the tree commit discards only the directory
  created for that attempt. An uncertain tree commit keeps the volume.

## 2026-12-04 — keep writes moving during completion queue reads

- Wait for completion job reads and completed event publication outside
  namespace write admission. Source verification and sealing still use
  the namespace guard.

## 2026-12-03 — give waiting network payloads a turn

- Let the current waiter accumulate tokens for one payload quantum up to
  64 KiB, then give other waiting operations a turn. Remote calls keep their
  existing concurrency and cancellation preserves transfer accounting.

## 2026-12-03 — share the physical SSD reserve with staging

- Account for active staged writes and finalization spools together when
  enforcing the live namespace SSD floor. The stage reservation covers
  writes and shrinking truncates until the operation returns.

## 2026-12-03 — keep prepublication source verification evidence

- Persist independent source and ownership proof before the separate full
  FUSE read. A failed kernel read keeps the callback held and reports the
  number of bytes read.
- Retain the exact prepublication manifest so the terminal audit can
  compare its current and retired sources to the cleanup plans. Expose
  the independently verified final ID, SHA-256 and terminal evidence
  seals for a read-only rclone observer.

## 2026-12-03 — quota handoff after a prepublication failure

- Verify a sealed source-only provider observation against the original
  terminal inventory, job, manifest and upload receipts before a new
  test takes the quota window. Preserve the inherited unresolved reserve.

## 2026-12-03 — signed response-body recovery for ordinary FUSE reads

- Retry one classified signed response-body deadline on a fresh TLS
  connection with a separate GET reservation. Return the range only
  after full immutable-block verification.

## 2026-12-03 — dual-process crash regression

- Exercise a kernel FUSE write interrupted by SIGKILL of both the owner and
  stock Transmission. Verify GET-only recovery, reused pieces, automatic
  publication, full cold read and the unchanged original upload receipt.

## 2026-12-03 — Windows tools and token import

- Pin the Windows rclone transitive requirements at the versions already
  recorded in `go.sum` and check the Windows build with `-mod=readonly` in CI.
- Reject malformed JWT input and JWTs without a readable expiration before
  replacing the saved credential.
- Verify the Windows/amd64 tools from a clean build and record the
  reproducible archive and its native smoke checks.

## 2026-12-02 — signed read recovery during the torrent lifecycle

- Retry a classified TCP reset on a fresh TLS connection when reading
  an immutable source block or an exact published range.
- Use the bounded signed body-timeout retry in clean and staged torrent
  verification streams. Each retry carries its own transfer reservation
  and runs under the original context.
- When a streamed range ends before its declared length, reserve and
  read the exact missing bytes once before completing the final proof.

## 2026-12-01 — persist the multipart acknowledgment before visibility

- Record `multipartAcknowledged` in the existing pending marker after
  reading a complete successful multipart response and before looking
  up the file. The existing ownership receipt still governs release.
- Preserve the pending marker and response-stage diagnostic for an
  interrupted or malformed acknowledgment.

## 2026-12-01 — writer-free pending upload inspection

- Use the GET-only SDK transport for `sberdisk-rwinspect` and
  `sberdisk-rwreview`. Enforce their download cap against the exact
  marker used during review and reject a marker change after readback.

## 2026-12-01 — poll past inconsistent upload visibility pages

- After an acknowledged multipart response, restart a failed pagination
  observation at page one within the existing GET polling limit.
- Preserve the pending marker and pagination diagnostic if no valid
  observation arrives. Session and multipart dispatch stay single-attempt.

## 2026-12-01 — enforce GET at the transport for ChunkFUSE read-only roles

- Construct a verified-TLS read-only SDK client for observation, recovery
  and read-only mounts. Its API transport allows GET and its upload
  transport refuses every request.
- Refuse sandbox writer construction for that client before journal
  admission.

## 2026-12-01 — separate proof and deletion deadlines for large mounted GC

- Start the serial GC window after independent final and source proof.
- Stop before the next durable source intent when the serial window has
  under five minutes remaining. Preserve the existing transaction fence
  and GET-only recovery path.

## 2026-11-30 — check the budget before the first manual purge pass

- New metered manual purge executions check the minimum for both exact
  Trash observations, per-source attempts and confirmations, and the
  initial final and quota proofs. If the pass completes the transaction,
  admission includes the final and quota proofs that follow the purge.

## 2026-11-30 — check the budget before the first manual GC pass

- New metered manual GC executions check the minimum budget for both
  fresh proofs, the final read of each file being pruned, and the exact
  delete and confirmation operations scheduled for the first pass. A
  shortage leaves the ledger and cleanup transaction untouched.

## 2026-11-30 — count ranged final reads in the GC operation budget

- The GC planner accounts for every 8 MiB range and both ownership pins
  when the ledger streams a large published file. It shares the reader's
  route and retains the existing whole-read cost for small and legacy
  finals. Retry charging stays independent.

## 2026-11-30 — budget large GC reviews by actual proof route

- The read-only GC minimum-operation check now uses the proof's per-volume
  route. Each large provider source batch needs two logical listing
  operations and one content read per source. Small, offline and
  unsupported stores keep the individual proof cost. Retries keep their
  usual independent ledger charges.

## 2026-11-30 — batch metadata around large source content checks

- Large source proofs now take one parent snapshot before and one after
  the bounded parallel reads. Each read checks the fresh provider ID and
  size before downloading, then verifies the full SHA-256. Errors leave
  the candidate plan untouched.
- A loopback SDK fixture with 101 sources uses 103 logical operations
  instead of 303, with the same payload reservations. An ID change at
  either boundary rejects the observation.

## 2026-11-30 — one parent scan for large source receipt checks

- For more than 100 sources from one volume under the explicit large
  cleanup policy, the owner now resolves all source metadata in one
  paginated parent listing. It matches each returned ID, size and SHA-256
  receipt before admitting payload proof.
- The listing must be complete and consistent. Duplicate IDs, duplicate
  requested names and missing entries reject the batch. The shared network
  gate and cumulative transfer ledger still cover the metadata operation.
  The later content and transaction checks retain their own fresh proofs.

## 2026-11-30 — one Trash scan to confirm a purge

- After an acknowledged purge POST, the SDK's visibility poll now uses the
  GET-only recovery proof directly. A successful poll consumes one complete
  Trash scan and checks the original active parent before and after it.
- An exact ID that is still visible in Trash can use the existing bounded
  polling allowance. A failed listing, a restored ID or missing local
  evidence preserves quarantine. The attempt and absence receipts still
  control dispatch and settlement.

## 2026-11-30 — parallel read checks before large owned cleanup

- Mounted owners using the explicit large cleanup policy overlap source
  metadata and hash checks before admitting the transaction. They retain
  the existing source proof window and leave a network slot available for
  mounted IO when the limit permits it.
- Receipt checks still precede payload proof. A failed check cancels and
  joins the group before returning. The transaction keeps its existing
  authority, journal and ordered mutation checks.
- The race regression held two metadata reads, used the third network slot,
  then verified that one failed read canceled its peer before cleanup
  admission. The focused cleanup, recovery and stock Transmission suite
  passed with vet and the owner build.

## 2026-11-30 — reuse the staging verification buffer within each scan

- ChunkFS reuses one scratch buffer while checking staged records for a
  read, volume reopen or pending block review. Each record still requires
  the exact length and SHA-256 before its bytes can be used. The file probe
  remains limited to the declared length plus one byte.
- In a one-CPU Linux benchmark, a 16 KiB range from a 4 MiB block with 64
  staged records allocated 62 kB per read, down from 1.22 MB. This measures
  allocations in the block assembler.
- The Linux ChunkFS race suite passed. Kernel FUSE checks passed for staged
  read-only recovery, corrupt staging, three ENOSPC boundaries and stock
  Transmission SIGKILL/resume. Vet and the owner build passed.

## 2026-11-30 — reclaim more staging records per block upload

- At the staging record ceiling, ChunkFS flushes the block with the most
  records, breaking ties in journal order. Byte pressure still looks at the
  oldest eight blocks. Explicit flush and truncation retain journal order.
- A VPS journal snapshot had 6144 records across 165 blocks. The previous
  choice would release 64 records, while the new choice would release 128
  for the same size of upload. This was a comparison on a read-only snapshot.

## 2026-11-30 — retry a stalled signed source read before rewriting

- Staging flushes and truncation can retry a signed block GET once if its
  body stalls while the caller's context is still live. The retry reserves
  its own traffic. The original staged bytes and references are preserved
  if the second read fails or the transfer budget refuses it.
- The new write intent still requires a complete, SHA-verified source.
  The ordinary range-read policy and upload replay rules stay unchanged.

## 2026-11-30 — reuse staging record capacity during writes

- Adding a staged write reuses spare capacity in the in-memory record list.
  The durable manifest still advances only after the record is written and
  synced. Staging admission uses the committed byte count already maintained
  by the volume. On a rejected append the prior manifest, byte count and
  acknowledged data remain readable.

## 2026-11-30 — avoid full block copies on cached FUSE reads

- FUSE range reads from an immutable source block reuse its cached SHA-256
  and copy only the requested bytes. Each read still checks the expected size
  and digest from the manifest. Staging overlays and cache invalidation retain
  their existing behavior. Cache misses use the same metered Store and GET
  retry policy.
- In a local Linux benchmark, a warm 16 KiB read from a 4 MiB block allocated
  16 KiB instead of 4 MiB and took about 2–3 microseconds instead of 2
  milliseconds. These numbers measure the cache in isolation.

## 2026-11-29 — exact retained 1 GiB lifecycle continuation runner

- Added a one-use real-provider runner for the independently recovered 1 GiB
  checkpoint. It requires an exact hash-bound plan, a private copy bind-mounted
  at the original paths, the original registered job and Transmission resume,
  empty original cleanup admissions, and the cumulative 64 GB ledger.
- The continuation forces Transmission disk verification, proves every source
  object and owned receipt before publication, then admits only the original
  final, owned GC and selective purge. Full SDK and cold kernel reads plus
  EROFS and quota effects remain terminal requirements.
- A separate network-disabled checkpoint preflight and synthetic recovered
  checkpoint fixture pass under the race detector; go vet passes. No real
  writer continuation has been started by this code checkpoint.

## 2026-11-29 — recovered-copy claim and kernel read audit

- An independent nil-writer VPS audit verified all 43,312 Transmission
  claimed blocks (709,623,808 bytes) from the failed 1 GiB actor against
  the sealed torrent seed. A separate real kernel FUSE mount of the
  recovered copy returned three exact claimed ranges. The copy ledger
  reached 17,133,731,803 bytes / 6,900 operations without resetting.
- The failed original actor and ledger remain frozen. There was no new
  upload, stock restart, final publication, or cleanup in these audits.
  See docs/VPS_PENDING_RECOVERY_759EC306_20261129.md.

## 2026-11-29 — distinguish multipart trailer failures

- The SDK now reports a fixed producer stage for multipart header, source,
  local checksum persistence and trailer failures. A provider response that
  interrupts the trailing path field after all source bytes were read is
  classified as `multipart_trailer/write` and retains its HTTP status and
  uncertain upload marker; no POST is retried.
- The deterministic early-503/full-source race test and full SDK race pass.
  Root vet and production FUSE CLI build pass on a clean offline snapshot.
  The already running real 1 GiB VPS actor uses its earlier sealed binary;
  this diagnostic change does not alter or replay that actor.

## 2026-11-29 — reviewed VPS predecessor and copied-state rotation

- A bounded GET-only VPS pass verified the pending block's committed 4 MiB
  predecessor against its original SDK receipt, stable provider ID and full
  SHA. The proof is private and fsynced; cumulative ledger is now
  15669919707 / 64 GB / 6551 operations, with no POST or refund.
- An exact local copy of the failed actor passed the sealed CLI's pending
  block rotation offline. Only its manifest and plan changed. The copied
  manifest reserves a fresh generation and retains the old uncertain key and
  SDK marker as superseded. The original failed state and production RO mount
  stayed unchanged. No Transmission restart, final, GC or purge occurred.

## 2026-11-29 — preserve early multipart HTTP status beside source failure

- The fresh real one-owner 1 GiB VPS actor failed after 5577.29s at 63.3%.
  It retained 549 source receipts/refs, one pending 4 MiB upload with a
  complete source SHA, and 6144 locally SHA-verified staged records. No final,
  GC or purge exists; mount/cgroup are absent, OOM false and no POST was
  replayed. The original HTTP status and exact failure mechanism are unknown.
- When an upload response arrives before the multipart writer finishes, the
  SDK now retains a non-200 HTTP status together with the stream error. The
  upload stays quarantined with no retry. A deterministic full-source-read,
  early-503 race regression passes; full SDK race, root vet and CLI build pass.
  This diagnostic change does not reinterpret or replay the failed actor.
- A separate bounded GET-only audit of its pending 4 MiB source found the
  exact provider object, ID and full SHA with stable before/after identity.
  The original marker/manifest remain unchanged, no POST was repeated, and
  cumulative spend rose only by the reviewed 8 MiB/512-operation reservation.
  The failed actor remains failed; future recovery must use a reviewed copy.

## 2026-11-29 — disk-backed large lifecycle TLS emulator

- The opt-in large stock lifecycle mock streams its payloads to private disk
  files while preserving listing, Range, quota, Trash and selective purge
  behavior. Other V96 fixtures retain their in-memory mode; production code
  is unchanged.
- The 112 MiB one-owner race test now passes stock through final, 95-source
  GC/purge and cold full read in 953.65s under one CPU / 2 GiB. The last
  pre-cold cgroup peak was 640262144 bytes with zero memory events; the
  container exited 0 without OOM. The
  original RAM mock and 33 MiB disk-backed lifecycle race regressions, Linux
  build and vet pass. The earlier 2 GiB OOM fixture remains retained.
- The separate real 1 GiB VPS actor used its sealed earlier binary; this
  test-only improvement does not change its result or close v1 acceptance.

## 2026-11-29 — safe pagination failure category

- Invalid `/files` pagination now carries a typed SDK error. FUSE reports
  the fixed `pagination` cause for an undispatched upload preflight while
  retaining EIO and the original durable no-POST release/quarantine rules.
  Cloud paths and response text remain outside the provider log.
- The currently running real 1 GiB actor uses its sealed earlier binary;
  this diagnostic applies only to future builds and does not alter it.
- Malformed first/final pages, the bounded preflight retry, and FUSE log
  privacy passed focused race tests. Full root and rclone race suites,
  vet, CLI and FUSE builds passed from a clean source snapshot.

## 2026-11-29 — bounded upload target metadata recheck

- Before any upload POST, the writer may repeat a failed full-parent
  metadata lookup once while holding the same durable name reservation.
  This covers a truncated GET body or malformed listing. A fresh 404 is
  still required to proceed. Explicit HTTP errors, cancellation and
  existing names do not authorize a retry or mutation.
- A second lookup failure releases the provisional journal marker and
  reports that no upload was dispatched. Once any session POST may have
  been sent, the existing uncertainty fence still forbids replay.
- Malformed final/middle pages, cut GET bodies, changing presence and
  exhausted retries passed focused race tests. Full root and rclone race,
  vet/build, and a stock Transmission/FUSE/SDK kernel smoke test passed.
  Native VPS race passed in 2.129s under 1 CPU / 1 GiB with private network;
  the production read-only mount retained its PID and zero restarts.

## 2026-11-29 — full-list upload preflight rejects malformed pages

- The whole-parent `Find` now validates page number, last-page bound and a
  present data array before accepting even the final page. A broken page
  cannot become a false 404 and authorize an upload POST to an occupied
  name. The SDK still performs no retry of an uncertain mutation.
- Synthetic malformed first/final-page cases passed race testing. This
  hardening does not identify the cause of the retained real 1 GiB
  `upload_preflight` transport failure.

## 2026-11-29 — fragmented staging record headroom

- A 1 GiB file with a 192 MiB staging allowance previously reached its
  3072-record limit after only 48 MiB of 16 KiB stock writes, forcing an
  incomplete 4 MiB block upload. Admission now budgets one record per
  16 KiB while retaining the 6144-record absolute ceiling and existing
  staging byte limits.
- Durable 3072-record restart and readback, the hard tiny-record ceiling,
  and old-reader compatibility passed focused race tests. The full root
  module race suite and vet/build passed in a clean Linux source snapshot.
  The committed race binary passed the same three tests on the 1-CPU VPS
  under a private-network 1 GiB systemd limit in 24.043s; the production
  read-only mount retained its PID and zero restarts.
  This addresses one source of premature flushes; the cause of the retained
  failed real 1 GiB upload preflight remains unproven.

## 2026-11-29 — bounded sequential ordinary final payload windows

- Consecutive successful 16–128 KiB reads of files above 32 MiB can share
  a 1 MiB payload window inside the existing namespace RAM cache. Every hit
  still freshly checks provider ID/revision and the original ownership
  receipt. First/random reads keep exact ranges; unversioned data is not
  cached, and denied prefetch can fall back to the admitted exact read.
  Full window reservations and metadata operations are never refunded.
- SDK/TLS race proved five payload GETs for 32 consecutive 128 KiB reads;
  the original code made 32. Revision/ownership refusal, mixed concurrent
  windows, shared capacity and cumulative limits passed. Native isolated SDK
  race passed in 6.578s; root ChunkFS race in 59.649s, with vet/build.
- The revision-backed kernel stock/final/GC/purge/cold fixture passed race
  in 224.48s on Docker and 265.79s on the 1-vCPU / 2 GiB VPS. Cold full
  33554469-byte SHA/EROFS required 34 payload GETs, within the unchanged
  16 MiB cache. Native memory events were zero. Final full FUSE race passed
  in 1417.772s (270 top-level passes / 100 opt-in skips), vet/build passed.
- A separate actual-API read-only canary passed in 70.31s: 16 MiB plus
  two 32 KiB seed-verified ranges/EROFS, 111 real cache hits / 16 misses,
  peak 38006784 bytes and zero memory events. Original evidence except
  the cumulative ledger stayed exact; production RO was unchanged.
  This is sampled readback, not a full-file throughput comparison.
  The earlier real 1 GiB actor stayed on its sealed old binary and failed
  in upload preflight; this optimization does not turn it into acceptance.
  See [behavior, evidence and limits](docs/PUBLISHED_SEQUENTIAL_READS.md).

## 2026-11-29 — make interrupted GC negative approval test distinct

- The CLI-core negative test now supplies a guaranteed different well-formed
  digest. Replacing only the first nibble with `0` previously left an already
  zero-prefixed valid SHA unchanged and caused a spurious approval failure.
  Production approval checks are unchanged.
- The candidate full FUSE race retained its original FAIL in 1418.192s:
  269 top-level passes, 99 gated skips and this one test failure. The fixed
  test passed 64 race repetitions in 39.605s, including five zero-prefixed
  original hashes; vet passed. The subsequent full-suite rerun passed as
  recorded in the sequential publication window block above.

## 2026-11-28 — large stock lifecycle on one unchanged RW owner

- A new kernel/stock fixture holds the original callback for independent
  full source GET/SHA and kernel byte checks, then requires the same owner
  to publish, GC and selectively purge the exact original source set.
  It verifies exact quota, old FD, normal SDK full final SHA and a cold RO
  full kernel read with EROFS. External observations are prepaid once in
  the original cumulative ledger; unused allowance is never refunded.
- The streaming 33 MiB profile passed race in 242.77s with 13 sources; the
  explicit 112 MiB local TLS profile passed in 832.50s with 101 sources.
  Vet and ordinary small-file lifecycle regressions passed. The emulator's
  larger upload ceiling is opt-in; its legacy limit is unchanged.
- A separate fresh real 1 GiB profile has finite 1024-source / 4 GiB source
  and 64 GB payload caps. It is not yet run or accepted. See
  [fixture and limits](docs/LARGE_AUTOMATIC_LIFECYCLE.md).

## 2026-11-28 — explicit large owned source cleanup policies

- GC policy version 4 (`owned-soft-delete-scoped-large`) and separate purge
  policy version 2 (`owned-scoped-purge-large`) support concrete cumulative
  source-byte limits up to 16 GiB. Legacy formats retain their 1 GB cap;
  job/reference ceilings and all ownership, final SHA, live-reference,
  cumulative accounting and unknown-POST guards remain unchanged.
- Large normal and GET-recovered startup passes allow at most two hours;
  legacy passes retain ten minutes. No existing ledger is silently adopted.
  The explicit opt-in is needed by the fresh native 512 MiB fixture's
  507 sources (1063256064 bytes); real reclamation is a separate gate.
- Policy boundary, automatic local TLS lifecycle, foreign Trash preservation
  and nil-writer durable repeat passed race on Docker and the one-vCPU VPS.
  The old `70a012b` parser refused both new formats under race in 1.061s.
  Final full ChunkFUSE race passed in 1488.683s (269 top-level passes,
  97 opt-in skips); vet and owner build passed. Native focused unit passed
  in 6.690s with real credentials and external networking inaccessible.
  See [GC format](docs/TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md#explicit-large-source-policy-2026-11-28)
  and [purge format](docs/TORRENT_COMPLETION_OWNER_PURGE.md#explicit-large-source-policy-2026-11-28).

## 2026-11-28 — retire idle GET connections after transport timeout

- A real TLS/HTTP2 regression reproduced two header timeouts on the same
  still-live connection. The SDK now closes idle GET connections on a
  transport timeout while the caller context remains live, allowing its
  existing bounded retry to reconnect. Active bodies and the separate
  upload transport are unaffected; retry counts and POST policy are unchanged.
- Control failed with two requests / one connection. Fixed focused race
  passed in 1.955s: one stalled connection recovers on a second; two stalled
  connections stop after two GETs. Clean root race/vet passed (cached valid
  package results). The earlier VPS timeout mechanism remains unproven.

## 2026-11-28 — stop large stock acceptance on application write EIO

- The large-file stock controller inspects only the last 64 KiB of its
  owned client log and fails on Transmission's actual save/EIO diagnostic.
  The existing owned-child and mount teardown then runs, rather than
  waiting hours for a client that retries saves while shutting down.
  Client output is not copied into the diagnostic. Focused race passed in
  1.064s and FUSE vet passed; healthy kernel acceptance is checked separately.

## 2026-11-28 — retry one signed source GET timeout before response headers

- Normal immutable reads/rewrite preparation can retry one classified signed
  download timeout before headers. The retry uses the same allowance as EOF,
  DNS and signed 502, re-enters the Store and reserves its own payload.
  Source SHA checks still precede publication. Mutation requests are unchanged.
- TLS loopback covers recovery, repeated failure and denied retry admission;
  rewrite tests preserve acknowledged staging and start no PUT when the
  predecessor cannot be verified. Unsigned, metadata, body and cancelled
  standard timeout cases retain their prior behavior. Focused race passed
  in 5.748s, full ChunkFS race in 58.207s, vet and owner build passed.
  This change is not proof of the earlier VPS timeout mechanism.

## 2026-11-28 — retain failed VPS repair and classify source read failures

- The separately reviewed stock repair passed forced disk verification but
  stopped at 93.5% on repeated FUSE write timeouts. The owned stock process
  exited on TERM; the fixture failed in 1856.93s, with both test mounts absent.
  No final or pending marker exists. The 1127 original files, 432 old receipts
  and prior manifest/ledger stayed exact; 660 staged records passed local SHA.
  This consumed repair is retained and must not be replayed.
- Immutable source errors retain fixed `metadata`, `download_headers` or
  `download_body` labels through wrapping/retry and into sanitized FUSE EIO
  diagnostics. Errno, error identity, payload reservations and GET retry
  policy are unchanged. TLS loopback regressions cover all three phases.

## 2026-11-28 — stop immutable-source metadata scans on exact presence

- Added `FindFirst` for a fresh exact-name lookup that returns once the
  object is present. Missing objects still require all pages; broken
  pagination fails closed. The original whole-parent `Find` is unchanged.
- ChunkFS uses the bounded presence lookup for immutable source reads.
  Manifest SHA verification and mutation/publication preflights stay intact.
- Real VPS GET-only metadata canary passed in 3.20s: the same owned source
  ID and size required one page instead of six. All seven GETs used verified
  TLS; no file payload, writer, cloud mutation or live ledger access.
  Full root race/vet, focused SDK/FUSE integration and all six mandatory
  actual kernel FUSE/stock Transmission race checks passed. Offline kernel
  cgroup peak was 653729792 bytes with zero memory-limit or OOM events.
  The running stock repair uses its original sealed build.

## 2026-11-28 — prepare an exact checkpoint fork without key reuse or refund

- Added local SHA-pinned operations to advance a Volume's generation floor
  and carry conservative cumulative spend into its locked ledger. Neither
  calls the Store. Content, source references, scope and ceiling remain
  bound; pending uploads, live streams, stale proofs, refunds and consumed
  spend plans are refused.
- A new network-disabled VPS copy passed preparation and namespace/queue
  reopen. It carries 3856662528 bytes / 1839 operations under the same 12 GB
  ceiling, with sequence 5316 and next generation 5317. Both original actors
  stayed exact. This is preparation only; its known bad received data has
  not been repaired and no writer was started.

## 2026-11-28 — retain received-block failure and force stock recheck

- The corrected real pre-resume audit stopped at received block 11920,
  piece 745, offset 195297280 in 380.18s. All 1127 original checkpoint files
  stayed exact except the ledger, which recorded 94 GET reservations. This
  establishes that the received-claim mismatch preceded the continuation;
  the I/O mechanism behind the mismatch is still unknown.
- Retained stock launches now pass the stock `--verify` flag. The preflight
  remains strict and never starts a writer on an audit mismatch. Recovery
  of a known bad checkpoint still requires a separately reviewed plan.
- Native VPS stock race control passed in 6.88s: a matching-mtime stale
  resume without `--verify` reached callback with bad bytes; with `--verify`
  it fetched the damaged piece and matched the full original file. No
  provider requests were used. Focused retained race, vet and build passed.

## 2026-11-28 — audit received blocks before partial torrent resume

- Replaced the full-file pre-resume comparison with a check of every received
  16-KiB block, including partial pieces, against the independently
  torrent-verified fixture seed. Missing bytes are counted separately. The
  post-completion full-file gate remains strict.
- Added bounded Transmission 4.x resume parsing using the existing strict
  bencode parser. `progress.blocks` records received data; `progress.pieces`
  records checks and must not stand in for presence.
- Native VPS race passed for sparse partial files through read-only kernel
  FUSE, EROFS, and corruption of claimed bytes. The exact original resume
  showed 28175 received / 4593 missing blocks and no received block in piece
  57. The earlier conclusion of source corruption from piece 57 is withdrawn;
  the later post-completion piece 745 failure remains unresolved. No cloud
  requests or resumed writer were used for this correction.

## 2026-11-28 — verify predecessor GET and copied-state CLI rotation on VPS

- A one-use nil-writer observer verified the actual 2 MiB predecessor's
  original receipt ID, size and full SHA before supplying local recovery
  proof. It reserved one block on the existing ledger without resetting it.
- Current CLI plan/apply passed on an exact disposable copy with networking
  disabled. Only the copied manifest changed; all 945 original checkpoint
  files matched after unmount. The pending marker and unknown generation
  stayed retained; repeating the consumed plan was refused. No writer,
  Transmission restart or cloud mutation occurred.

## 2026-11-28 — rotate a pending rewrite with exact predecessor bytes

- Local pending-block planning/apply accepts an explicit private predecessor
  block. Both phases verify its full size/SHA against the manifest, overlay
  staged records and require the pending block SHA before reserving a new
  generation. Unknown intents and SDK markers stay retained; cleanup stays
  fenced. The CLI exposes `-pending-block-predecessor` without credentials
  or network access in that role.
- Full ChunkFS race passed in 63.360s. Native VPS race tests passed with
  networking disabled, covering two unknown rewrites, overlap/gaps, exact
  ledger preservation during rotation, stale/corrupt proofs, restart, and
  private proof-file guards. Vet and Linux owner build passed. No live
  rotation or resumption of a failed actor was performed.

## 2026-11-28 — retain original block failure on rejected writes

- A pending immutable block retains its original error chain in process
  memory, so subsequent write/fsync refusals report the original HTTP status
  and upload stage. Recovery clears that cause after a verified commit;
  reopening keeps quarantine without inventing a historical cause.
- Full ChunkFS race and vet passed. A native VPS kernel FUSE race regression
  verified three EIO writes, sanitized HTTP 500 multipart diagnostics, one
  upload attempt and an unchanged pending manifest. No real API was used.

## 2026-11-28 — pin exact GET-only review of an uncertain source upload

- A one-use nil-writer audit binds a pending 512 MiB source object to its
  manifest, marker and cumulative ledger, then permits one budgeted exact-key
  GET. A 404 is recorded as an absent completed object without clearing the
  marker or inferring the outcome of the original POST.
- The VPS lookup returned 404, preserved the checkpoint and advanced the
  existing ledger by one conservative 2 MiB reservation. The harness passed
  its offline skip check and `go vet`; no write, retry, cleanup or purge ran.

## 2026-11-25 — return committed size during cloud publication

- The Volume exposes its last committed manifest size without waiting
  for the upload lock. Kernel FUSE path lookup and open-descriptor stat
  both returned the exact size while a test held the final upload.
- Five focused race runs passed, including cold lookup and ENOSPC.
  ChunkFS race, vet and the Linux owner build also passed.

## 2026-11-25 — retain blocked publication evidence after cancellation

- A publication failure gets a bounded local queue commit even after the
  publication context expires. The commit compares the current job against
  the sealed job and preserves the original error if the local update fails.
- The two regressions passed five race runs. The focused kernel suite also
  passed stock finalization, six SIGKILL cuts and no-replay recovery. Vet
  and the owner build passed.

## 2026-11-25 — report multipart source read progress on failure

- The SDK retains observed source bytes, expected bytes, and a sanitized
  input failure category or HTTP status when multipart transport or input
  fails. FUSE includes these fields in its existing quarantine log. The
  byte count measures local reader progress.
- Tests distinguish a partially read source with an HTTP 502 from a
  fully read source with a lost response. Both retain the pending marker
  across reopen and issue one multipart POST. Full SDK and ChunkFS race,
  focused kernel FUSE/SIGKILL race, vet and the CLI build passed.

## 2026-11-25 — staged publication with 4 MiB source blocks

- Large-file verification and publication reuse the existing 8 MiB
  source window with two 4 MiB slots. The completion worker can seal
  acknowledged staging directly and retains its originals until the
  final is independently verified.
- The regression covers the exact ordered bytes and bounded slots,
  and a lost response with staged bytes retained through reopen and
  verified recovery. ChunkFS and SDK race, focused FUSE race, vet, and
  CLI and harness builds passed.

## 2026-11-25 — recover partial truncate after staging disk exhaustion

- Partial truncate and ordinary writes share the same durable staging
  commit. A definite pre-rename `ENOSPC` discards the unreferenced tail
  and preserves the original manifest. An uncertain manifest commit
  retains the staged record for recovery.
- The old code reproduced `EIO` and left one orphaned tail on both
  tmpfs and a disk-backed 16 MiB ext4 image. The kernel FUSE regressions
  now verify original bytes under pressure, a same-descriptor retry,
  and zero-filled bytes on reextension. ChunkFS race, vet and CLI build
  passed. The ext4 mount and loop device were released.

## 2026-11-25 — stop canceled writes after draining staged blocks

- `WriteAt` rechecks cancellation before journaling new bytes after a
  staging-pressure flush. The earlier acknowledged block still completes
  its single verified upload. The regression covers the original file
  size and content, zero new bytes, and a successful uncanceled write.
- Full ChunkFS race, vet, owner build, and focused loopback HTTPS and
  kernel FUSE race tests passed, including stock staging progress and
  staging `ENOSPC` recovery.

## 2026-11-25 — honor cancellation before truncate and block upload

- Truncate checks cancellation before committing a new size, including
  after reading a partial tail. A staged flush checks cancellation before
  persisting an upload intent. Already admitted uploads retain their
  completion and recovery behavior.
- The old code reproduced four canceled operations that changed state.
  The regressions verify byte-identical manifests, retained writes, and
  no new upload. Full ChunkFS and SDK race, focused kernel FUSE and TLS
  tests, vet and the owner build passed.

## 2026-11-25 — clear immutable read cache after overlapping removal

- The path-based and exact-ID removal wrappers invalidate cached bytes
  both before the request and when it returns. A GET that overlaps the
  provider removal can otherwise leave that object available from cache.
- The old code reproduced stale reads after both removal paths and after
  an applied removal with a lost response. The regressions now pass with
  race detection. Full ChunkFS and SDK race, focused kernel FUSE/HTTPS,
  vet and owner build also passed.

## 2026-11-25 — preserve cancellation at network accounting

- A canceled request that waited for the network budget lock now releases
  its permit before dispatch. The pacing gate checks cancellation before
  charging tokens and preserves it for zero-byte operations.
- The previous build reproduced both stale admissions. The fix passed
  the deterministic race tests, full ChunkFS and SDK race, focused
  kernel/HTTPS FUSE race, vet and owner build.

## 2026-11-25 — reproducible internal Linux RC archive

- Added ZIP packaging and verification for the sealed source, exact
  build runner and six audited Linux binaries. A repeated assembly
  matched SHA-256, and the unpacked ChunkFUSE CLI and rclone plugin loader
  passed with the network disabled. All 151 Python tests passed.
  [Build and verification](docs/OFFLINE_RC_BUILD.md#2026-11-25-internal-zip).

## 2026-11-24 — offline internal RC build and independent audit

- Added a credential-free, network-isolated Linux AMD64 build runner for
  auth, chunkmerge, ChunkFUSE, matching rclone host and separated RO /
  experimental RW plugins. The two builds produced byte-identical
  binaries in the same environment; the second passed all loading checks.
- Independent allowlist, SHA-256, ELF, buildinfo, dynamic dependency,
  provider isolation and cgroup evidence audit passed with 14 regression
  tests. RO registers only sberdisk; RW intentionally imports the RO
  implementation and registers both. Preserve the failed first assertion.
- SDK race regression: 520 PASS, 11 gated SKIP; vet PASS. rclone
  race: 27 PASS, 2 SKIP; tagged empty-directory test and vet PASS.
- See docs/OFFLINE_RC_BUILD.md for source and binary hashes and limitations.
  No production deployment, real-provider or public release acceptance.

## 2026-11-24 — reproducible offline VPS kernel preflight

- Added a disposable-container runner that verifies 2 vCPU / 2 GiB
  cgroup limits, loopback-only networking, no SberDisk environment
  settings, Go toolchain identity and the current CLI build hash.
- Requires explicit PASS for six kernel FUSE / stock Transmission
  scenarios: SIGKILL/restart, both pending cleanup fences, cold
  completion binding, ordinary single/multifile completion, and
  owned purge with cold final reads. Vet and Race Detector passed.
- Reference run against sealed source 193032d: six PASS, zero SKIP,
  Docker exit 0, memory peak 296480768 bytes, zero memory max/OOM
  events. Incorrect CPU limits and unexpected SBERDISK settings
  were rejected. Evidence: docs/VPS_KERNEL_PREFLIGHT.md.
- This is an offline deployment preflight, not actual VPS deployment
  or real-provider acceptance.

## 2026-11-24 — 172-source bounded SDK purge and lost-response recovery

- Added full 172-target TLS-emulator lifecycle with an exact 24-target
  pass ceiling and cold reopen between passes. The 145th permanent
  deletion is applied but its response is lost. Resume refuses the
  unresolved intent; independent writer-free GET recovery confirms
  the original ID, then untouched-only resume reaches exactly 172 POSTs.
- Verified three initial review batches (64/64/44), no replay, exact
  simulated quota restoration, protected final content and unrelated
  Trash preservation, terminal GET-only idempotence and fence release.
- Race Detector PASS, 118.32 s test / 119.371 s package. Source blocks
  are 4096-byte fixtures; no real 512 MiB provider purge was performed.

## 2026-11-24 — 608 MiB two-stock offline ext4 endurance PASS

- Archived source fa45442 passed the explicit 608 MiB shared staging
  fixture on real Linux FUSE and a bounded ext4 loop filesystem with
  two stock Transmission clients, 2 MiB chunks and 32 MiB shared payload.
  Both finals (637534196 bytes total), 1241 retained source objects,
  six cold ranges and EROFS were validated; ext4/loop released, exit 0.
- Peak physical staging 34508800 bytes, below the 48 MiB guard.
  Cgroup peak 2147741696 bytes under a nominal 2 GiB limit with substantial
  local emulator file-cache pressure. Late-phase sampled anonymous
  memory <=60874752 bytes; all observed OOM counters zero.
- Evidence hashes and sampling limitations are recorded in
  docs/SHARED_STAGING_ENDURANCE_OFFLINE.md. This is offline endurance
  acceptance only, not live-provider or production VPS acceptance.

## 2026-11-24 — canceled transfer-budget admission while waiting for ledger

- Recheck caller cancellation after acquiring the durable reservation
  mutex, before charging bytes or recording an attempted operation.
  Previously cancellation during lock contention could still commit
  a reservation and allow the underlying operation to run.
- Deterministic metadata and upload tests verify the canceled call
  returns context.Canceled, preserves the original ledger byte-for-byte,
  records zero payload and zero attempted operations, and creates no
  backend object. TransferBudget race regression and package vet PASS.
- Re-ran the completion purge race suite after the batch cancellation
  fix: 13 top-level tests PASS, 2 environment-gated SKIP, 124.145 s.
  Includes the 106-target five-pass SDK fixture and lost-response recovery.
  No live cloud operations were performed.

## 2026-11-24 — fail-closed cancellation across purge batch boundaries

- Check context before dispatching each untouched/confirmed Trash
  batch, after a successful response, and before returning the
  aggregate proof. A canceled last GET cannot yield an apparently
  successful 172-object proof, and a canceled earlier batch cannot
  dispatch subsequent metadata requests.
- Added 172-target regression: 28 untouched and 144 confirmed in
  batches of 28/64/64/16. Six cases cover success, cancellation
  before the confirmed group, during the group and at its last
  page, HTTP 502 in the second confirmed batch, and a truncated
  final page. Exact target identities and batch order checked.
- Focused race tests and Linux go vet: PASS. The test is hermetic;
  it does not authorize or perform real-provider purge operations.

## 2026-11-24 — 172-source interrupted GC multi-batch preflight

- Extended the eight-pass hermetic 172-source GC test with a cold
  144-confirmed / 28-active checkpoint. Exact GET-only proof must
  partition 144 original source identities into 64/64/16 targets.
- A synthetic HTTP 502 in batch two must return no partial review,
  perform no individual fallback or additional deletion, and retain
  the transaction receipt, fence and manifest byte-for-byte. After
  restoring the emulator, all three batch proofs succeed and the
  eight-pass GC completes with the original final SHA unchanged.
- Focused Linux Docker Race Detector run: PASS (13.866 s).
  This tests the large-inventory recovery path without any real
  provider calls; the actual 512 MiB cleanup remains pending.

## 2026-11-24 — propagate exact GC batch support across wrappers

- A Store exposing a batch method is not necessarily a capable
  provider. TransferBudget and NetworkStore now require the
  explicit capability and propagate an underlying refusal through
  either wrapper order. Direct calls on unsupported or nil wrappers
  fail closed before acquiring a permit or reserving a transfer op.
- Supported calls preserve exact ordered batch results and provider
  errors, count one attempted metadata operation / zero payload bytes,
  and release network admission on return.
- Added 10 wrapper combinations plus nil-wrapper tests;
  the targeted race suite and pkg/chunkfs vet pass. No real-provider
  calls or mutations were made by these regression tests.

## 2026-11-24 — real two-stock Transmission shared-stage acceptance

- Both independent **stock Transmission** clients wrote a total
  **243269620 bytes** through one actual kernel FUSE owner to a
  fresh real SberDisk scope with one **64 MiB** aggregate staged
  payload limit. Both completion callbacks fired, final publication
  verified both full SHA-256 values and 130 exact original
  source-object identities. Six cold kernel ranges matched,
  write attempts returned `EROFS`, and quota used rose by the
  exact expected **515899380 bytes**.
- The isolated disposable run recorded `passed=true`,
  `exit=0`, no OOM, clean unmount, helper termination and
  temporary JWT disposal. Stock test log explicitly ends PASS;
  later container exit 137 came after completed test teardown,
  not from an OOM or a failed assertion.
- Added `docs/SHARED_STAGING_TWO_STOCK_LIVE.md` with exact
  live result, bounded staging/physical-memory metrics,
  network spend and pinned SHA-256 of the three retained
  evidence files. No cloud cleanup of the 130 source objects
  is approved.

## 2026-11-24 — GC/purge read-preflight late cancellation guard

- Fixed `runCleanupChecks` to check the caller's context **after**
  the last successful read, including empty/serial and parallel
  proof paths. Previously a concurrent or single GET could finish
  successfully immediately after cancellation, causing the
  aggregate proof to report success. No mutation is performed by
  this utility; upstream GC and purge admission must now refuse
  that canceled preflight.
- Added `TestRunCleanupChecksRejectsCancellationAfterLastSuccessfulRead`
  and `TestRunCleanupChecksDoesNotMisclassifyCompleteProofOrOriginalError`.
  The tests require fail-closed behavior for zero, one, serial
  and four parallel checks, preserve original integrity failures,
  and avoid false refusals on complete uncanceled reads.
- Verified with Race Detector in a network-disabled Docker test
  environment. No ongoing live cloud actor or source journal was
  altered by this change.

## 2026-11-24 — independent 512 MiB / 172-source plan auditor

- Added `scripts/audit_512_gc_plan.py`, a token-free read-only
  cross-check of the exact retained 512 MiB real-provider plan
  and independent review. It checks the immutable SHA-256 of
  `canonical-plan.json`, original scope, one final identity and
  digest, all 172 distinct original source ID/size/path/SHA bindings,
  exact independent candidate equality, retained ledger metadata, and
  the eight `24+24+24+24+24+24+24+4` no-purge pass limits.
- On the original preserved 512 MiB evidence, the auditor returned
  `PASS`, `source_bytes=360710144`, `final_bytes=536870875`,
  `provider_calls=0`, `delete_authorized=false`, and
  `fresh_real_provider_review_required=true`. It does **not**
  certify current provider state, execute GC, or modify the
  existing ledger.
- Added `scripts/test_audit_512_gc_plan.py` with 10 tests
  covering the preserved real-plan fixture (where available) and
  tampered SHA, IDs, volume, digest, final, approvals,
  pagination-limit-like pass drift, and budget cases.
  Full Python regression suite: **132/132 PASS**.
  See `docs/GC_512_SOURCE_PLAN_AUDIT.md`.

## 2026-11-24 — full 172-source bounded GC offline regression

- Added `TestGCExecution172SourcesEightBoundedOfflinePasses` for the
  accepted 512 MiB provider inventory's **172 original chunk objects**.
  Its deterministic offline payload is deliberately small; this test
  validates GC **object count, receipt transaction semantics, protected
  final checksums and eight-pass control flow**, not cloud throughput.
- All eight bounded passes completed in order
  `24,24,24,24,24,24,24,4`; each of the first seven phases retained
  its GC fence, and each owner cold reopen reconstructed the durable
  manifest and queue. Distinct confirmed original source keys were
  deleted exactly once; a completed transaction refused to replay
  deletes. The final cold-read bytes and SHA-256 matched the approved
  final with no source references.
- Injected provider metadata HTTP 502 **after 96 confirmations**,
  before the fifth pass. The failed preflight left the previous
  transaction receipt byte-for-byte unchanged, dispatched no new
  deletion, and retained the GC fence. An independently resumed pass
  then completed successfully.
- Focused `go test -race -count=1 -run
  TestGCExecution172SourcesEightBoundedOfflinePasses` **PASS**.
  The full `TestGCExecution` race suite, `go vet`, and 122/122
  Python regressions also PASS. The existing real 512 MiB canonical
  plan SHA-256 is
  `73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb`;
  it binds 172 original objects (360710144 bytes) and one final
  (536870875 bytes) with `MutationAuthorized=false`.
  This adds no authorization to modify the real 512 MiB scope.
  The separate two-client 232 MiB shared-staging live test was
  already running and was not altered.

## 2026-11-24 — real 384 MiB two-file cleanup and quota recovery

- The live soft-delete continuation confirmed the remaining 58 owned
  objects after the earlier interruption. A fresh GET-only review proved
  all 106 exact Trash IDs and both protected final hashes.
- The purge preflight now batches full Trash scans for untouched target
  IDs. The scoped test confirmed 106 permanent deletes in five passes,
  reclaimed 222298112 bytes and preserved both finals. Independent GET
  and cold FUSE verified the receipt, six ranges and `EROFS`.
- The Python auditor binds the original inventory, all five pass
  receipts, quota, the carried-forward ledger and cold range hashes.
  Full Linux race and vet passed on `3b33047`. Focused Linux and 122
  Python tests covered the new evidence. See `docs/RELEASE_STATUS.md`.

## 2026-11-23 — batched GET-only exact-ID Trash proof for paused GC

- Added `Client.InspectOwnedSoftDeletes` with strict 64-object
  admission and **all durable .trash-owned receipts checked before
  the first GET**. For each approved source it binds the original
  scope/path, provider ID and exact size; missing or mismatched
  receipts and duplicate/foreign targets fail closed.
- Original active parents are grouped and checked **before and
  after** the full Trash pagination; the flattened Trash is read
  **once per batch** with invariant page/total and duplicate-ID
  checks. Each of the original IDs must be found with exact
  basename/size and without restoration to its active parent.
  A changed listing, unexpected ID, HTTP 502 or race cannot
  produce a valid review; no DELETE, purge or upload API exists
  on this path.
- Wired the optional `ExactGCBatchInspector` through SberDiskAdapter,
  TransferBudget and NetworkStore into
  `review-interrupted-completion-gc`. Offline stores continue
  to use exact single-ID checks; **a failing supported batch must
  never downgrade** to independent lookup. Batches over 64
  confirmations are processed in bounded separate groups.
- Real-sized synthetic case: **48** approved source IDs across
  **two active parents** and **two Trash pages** now needs
  4 parent-list GETs plus 2 Trash-page GETs, instead of
  re-scanning the Trash for each of 48 sources. **Full**
  `go test -race -count=1 ./pkg/sberdisk ./pkg/chunkfs`
  PASS; `go vet` on both packages PASS. The three Go
  integration race groups `TestInterruptedGCReview`,
  `TestGCExecution` and `TestCompletionGCPlan` PASS,
  and all 117 Python script tests PASS. Live provider
  verification remains outstanding; existing real actor
  receipts/fences are unchanged.

## 2026-11-23 — GET-only independent review of interrupted completion GC

- Added a separate `review-interrupted-completion-gc` CLI action,
  `completion_gc_interrupted_review.go`, and a full read-only
  provider-review test matrix. It accepts a SHA-bound original GC
  dry-run and an existing `paused`/`blocked` bounded transaction
  with **only confirmed** attempts and its matching active fence.
- Before accepting, it proves all protected finals and every unattempted
  chunk via original ID, full bytes/SHA and stable provider identity,
  and checks every confirmed source against its SDK pre-delete
  ownership receipt and exact original provider ID in Trash.
  Missing sources, reappearing soft-deleted IDs, HTTP 502, unknown POST
  attempts, changed transaction/fence/manifests or forged plan fail closed.
- It has a separate live CLI role without an SDK writer. Write,
  soft-delete and permanent-purge approval flags are refused by
  both live configuration validation and the actual offline CLI.
  The result explicitly says `cloud_mutations=0` and
  `resume_authorized=false`. Existing cumulative transfer accounting
  is preserved on an isolated native state copy; no credential is logged.
- **11 new Go race tests PASS** (including an actual offline CLI
  binary), `go vet .`, the `TestGCExecution` and
  `TestCompletionGCPlan` race suites PASS. Usage and exact 384 MiB
  fixture parameters are in `docs/GC_INTERRUPTED_GET_ONLY_REVIEW.md`.
- **Real provider execution remains OPEN**: no prepared private
  temporary authorization source was available to this run. The
  retained 48/106 real GC transaction remains blocked; this command
  never automatically resumes it.

## 2026-11-23 — 48/106 partial GC: SDK owned receipts and FUSE manifest parity

- Strengthened `scripts/audit_interrupted_multifile_gc.py` to check the
  exact SDK domain-separated SHA-256 path contract for every original
  source and protected final, including all **108 upload receipts**
  (106 source v1 and two final v2 owner-bound receipts).
- Each of the 48 confirmed soft-deletes must have its exact v1
  `.trash-owned` marker bound to the original provider ID/size/path
  digest. Unexpected additional Trash claims, missing ownership receipts,
  SDK pending markers, nonregular files and incorrect version/owner
  metadata fail closed. The auditor makes **no provider calls**.
- Both durable Volume v4 manifests are independently reconciled with
  the source plan and transaction: one file has zero source references
  and `GCDone=true`; the second has exactly **58** remaining original
  key/SHA references, `Pruning=true` and `GCDone=false`. No pending
  staged writes, retired references, source reappearances, premature
  completion or protected final metadata drift are accepted.
- All **117 Python script tests PASS**, including 17 newly introduced
  receipt/manifest tampering cases. Real retained snapshot audit PASS.
  This is a local integrity proof, not a current cloud Trash/quota
  proof or consent to resume/purge.

## 2026-11-23 — HTTP 502 metadata GC-resume replay prevention race test

- Added Linux `TestGCExecutionResumeHTTP502MetadataCannotReplayConfirmedDeletes`
  with an injected `HTTP 502` during read-only final identity preflight
  after two completed bounded cleanup passes (10 confirmed sources).
- A failed resume retains byte-identical durable transaction receipts,
  issues zero new source deletes, and holds the producer GC fence.
  With the artificial metadata outage removed, a controlled resume
  finishes only the remaining two sources; no duplicate delete occurs.
- The isolated `-race` test passed, with networking disabled. This tests
  local fail-closed behavior, not remote HTTP recovery, Trash status,
  provider quota recovery, or permission to resume the real 106-source GC.

## 2026-11-23 — interrupted real two-file 106-source GC ledger audit

- Added fail-closed, cloud-read-only `scripts/audit_interrupted_multifile_gc.py`.
  It independently binds the exact SHA-256 of the retained plan to the
  two protected finals, 106 uniquely owned 2 MiB sources, strict 24-object
  pass ceiling, both immutable checkpoint receipts and active GC fence.
- Original real-provider GC reached **24 then 48** confirmed soft-delete
  receipts before a third-pass HTTP 502 metadata failure. The retained
  transaction is `blocked`; no additional delete intent/confirmed entry
  was recorded and the third pass did not locally commit.
- The auditor reports `BLOCKED_REVIEW_REQUIRED`, **58 remaining**, and
  explicitly refuses to claim cloud Trash visibility, permanent deletion,
  provider quota reclamation or authorization to resume. No provider call
  or mutation is performed by the auditor.
- Twelve hermetic positive/negative tests prove fail-closed behavior for
  changed plan digest, source/final identity, missing fence, extra attempt,
  changed checkpoint, fabricated success, permission escalation and other
  integrity failures. The preserved real snapshot passed the audit using
  externally supplied canonical digest `3633b22b2f1421bf3dd58a01fab670bf18761eed9f4fc2715f1fd3a8ca7b2018`.

## 2026-11-23 — offline 106-source GC parity with two protected finals

- Added `TestGCExecution106SourcesTwoFinalsFiveBoundedOfflinePasses` to mirror
  the real 384 MiB stock Transmission tier's **34 + 72** source split across
  two separate ordinary finals. The synthetic files use 4 KiB blocks and
  an isolated `OfflineStore`; this is not a provider cleanup or quota claim.
- Completed both finals before planning GC, verified 106 unique source
  objects and two independent final digests, and executed five durable
  24+24+24+24+10 bounded passes with cold namespace reopen between passes.
- Checked both finals after each partial deletion; checked the durable
  fence, per-pass receipt counts, no duplicate deletes, all source objects
  removed, idempotent replay, and SHA-256 of both cold final readbacks.
- Both 106-object scenarios passed Linux `go test -race -count=1`
  without network access; the new two-file case took 7.12s.
- All 88 Python script unit tests passed. The real provider's 106 source
  objects and both protected finals remain unchanged.

## 2026-11-23 — 106-source bounded GC transaction offline regression

- Added `TestGCExecution106SourcesFiveBoundedOfflinePasses`
  to reproduce the **source-object count and five-pass allocation**
  of the accepted 384 MiB multifile provider tier. It uses an
  isolated local OfflineStore, one synthetic 434,159-byte final
  backed by **106** distinct 4 KiB sources, and no network/token.
- GC execution passed five strict **24+24+24+24+10** batches,
  reopening the namespace after each partial pass. The durable
  transaction retains its 24-source-per-pass limit and exact
  attempt counts; the cooperative GC fence remains active until
  all sources are confirmed.
- No source-delete key was dispatched twice. A repeated execution
  on the finished receipt was idempotent. Cold reopen proved
  `Final.GCDone=true`, no remaining source references and a
  byte-for-byte whole-final SHA-256 match.
- Linux `go test -race -count=1 -run
  TestGCExecution106SourcesFiveBoundedOfflinePasses` **PASS**
  (7.01s test, 8.040s package). The additional actual-kernel
  `TestGCExecutionPendingFenceAllowsOnlyROKernelMount` also
  **PASS** with `/dev/fuse` (not SKIP).
- This does **not** authorize real-provider deletion or claim
  reclaimed SberDisk quota. The real v148 original two finals
  remain protected.

## 2026-11-23 — current offline Linux GC race proof

- Re-ran `go vet .` and two non-networked Linux race suites against
  the current ChunkFUSE Go source: `go test -race -count=1
  -timeout=5m -run TestGCExecution -v .` **PASS (12.874s)**,
  and `-run TestCompletionGCPlan` **PASS (4.862s)**.
- The focused suites cover HTTPS SDK local proof, lost-response
  GET-only recovery and no replay, bounded resume, stale-plan
  refusal, exact hash/consent, offline CLI, multi-file finals,
  source pins, namespace/queue identity, concurrent source review,
  and SIGKILL between deletion and receipt.
- Live-provider tests explicitly gated behind environment approvals
  were **SKIP**. This is an offline/loopback regression, not a
  fresh real-provider GC or reclaimed-quota proof.
- The reviewed real v148 106-source plan remains `dry_run=true`
  and `cloud_mutations_authorized=false`; no cloud deletion was
  executed while the real v147 1 GiB upload remains active.

## 2026-11-23 — pinned 1 GiB / 4 MiB live acceptance monitor

- Add `scripts/monitor_live_1gib_4mib.py` with strict provenance
  for the one-use v147 live actor: exact c2516a2 source archive,
  owner/helper/wrapper hashes, unique namespace/volume, 4 MiB blocks,
  192 MiB staging, 196 MiB aggregate stage, 2 GiB RAM, 2 CPU
  and a 24 GB cumulative transfer admission budget.
- Enforce **IN_PROGRESS** until the original controller has exited
  and saved a complete provider final: automatic publication,
  independent whole-file SHA-256, three cold RO FUSE ranges,
  manifest v4, source proof/receipts, no SDK pending, drained queue,
  no OOM, clean helpers/unmount/JWT disposal, exact owner snapshot
  and acceptable peak resource use.
- Monitor performs only read-only Docker inspection and local
  evidence parsing; it cannot upload, purge, release quarantine
  or retry a POST. Five new tests cover wrong build/namespace,
  memory and quarantine bounds, and false terminal evidence.
- Live snapshot at ~11:47 (+04:00): 26.9% torrent progress,
  34 acknowledged uploads, one SDK pending, 347,619,328 bytes
  cgroup memory, no OOM. **Final 1 GiB acceptance remains open.**

## 2026-11-23 — offline, immutable 106-source multifile GC batching plan

- Added `scripts/prepare_multifile_gc_dryrun.py`, accepting only
  the fully sealed real v148 two-file provider success. It verifies
  106 scoped 2 MiB source keys, exact original SDK owned receipts
  (SHA-256, ID, path digest, length), and two protected finals.
- Generated a non-actionable **dry-run** inventory in five bounded
  passes of **24+24+24+24+10** objects (222,298,112 source bytes).
  The GC review's independent path-digest encoding is not confused
  with the SDK upload journal's domain-separated path digest.
- This planner has no cloud client, POST/DELETE/PURGE commands,
  credentials or ability to apply a pass. Fresh provider verification,
  transactional cleanup receipts and separate authorization are
  mandatory before deletion.
- Seven independent rejection tests PASS (duplicates, wrong source
  path/length/SHA, incomplete inventory, altered per-pass cap).
  All **83** Python script tests PASS.
- Live 1 GiB four-MiB-chunk trial remains separate and in progress.

## 2026-11-23 — start fresh real 1 GiB provider acceptance with 4 MiB chunks

- Built pinned test helper and native FUSE owner from the exact
  `c2516a2` archive used by the accepted offline 1 GiB / 4 MiB
  stock test (archive SHA-256 matched byte-for-byte).
- In the live-only test wrapper, reduced per-file staging to
  **192 MiB**, with total staging capped at **196 MiB**, to
  mitigate the almost-exhausted 2 GiB memory limit seen offline.
  Kept 4 MiB block size, ordinary final size 1,073,741,787 bytes,
  cumulative payload cap 24 GB, 2 CPU and 2 GiB cgroup.
- Started a fresh, unrelated real-provider stock Transmission trial:
  `go-sberdisk-fresh1024-0aba11e510ad4e94`, sandbox
  `/_go_sberdisk_rwtest_v147large_0aba11e510ad4e94`.
  It does not replay the old 1 GiB request whose outcome
  had previously been observed independently.
- Initial read-only observer: Transmission 8.5%, no receipts/pending,
  no OOM, 205,189,120 bytes cgroup memory.
  **IN PROGRESS, NOT 1 GiB provider PASS.** Original live test
  is pinned and never hot-swapped.

## 2026-11-23 — accept real multifile 384 MiB and offline 4 MiB-block 1 GiB

- Real two-file stock Transmission → native kernel FUSE → SberDisk
  PASS: 402,653,200 final bytes, two automatic published objects,
  independent full SHA, 106 original 2 MiB sources, six cold RO
  ranges, EROFS, no OOM; 624,951,312-byte exact used-quota delta.
  The complete 108-object receipt journal and dry-run GC review are
  preserved; no deletes were executed.
- Independent offline 1 GiB-minus-37-byte stock test with 4 MiB
  blocks PASS: whole SHA, 587 source objects, three cold reads,
  Docker exit 0 without OOM. The reported peak was 245,760 bytes
  above nominal 2 GiB, so production memory headroom remains open.
- Added read-only `audit_completed_large_tiers.py` binding original
  file ID, size, digest and scope to the SDK's own receipt format,
  distinct from GC-plan digest semantics. Negative tests fail closed
  for altered ID/SHA, missing provenance, incorrect resource budget
  or false cold evidence. Full Python regression: **76 PASS**.
- Uninterrupted 1 GiB on the **real provider** is still OPEN.

## 2026-11-23 — recognize the drained completion queue during cold review

- The real 384 MiB owner logged `CHUNKFS_COMPLETION_VERIFIED_FINALS
  files=2` and removed its one completion job while the stock
  harness was still independently validating the final files.
- The read-only observer now accepts queue count **0 or 1** while
  running, exposes `queue_drained`, and still requires an exited
  controller, exact SHA/cold-FUSE proof, zero pending and clean
  teardown before it can claim PASS. Two or more jobs remain invalid.
- Added a regression for this observed queued-to-drained transition.
  All 71 Python script tests PASS and the real live monitor PASSes
  without ever promoting the running test to final acceptance.
- No changes to the owner, in-flight cloud writes, journal or
  pinned real test binary.

## 2026-11-23 — fail-closed monitor for the live 384 MiB two-file tier

- Add `scripts/monitor_live_multifile_stock.py`: strictly read-only
  `docker inspect/exec` monitor for the original pinned v148
  stock Transmission multi-file trial. It refuses unknown namespace,
  nonce, Docker volume, build, target file sizes, RAM/staging/transfer
  budgets, or cleanup permissions.
- Reports durable owned-upload receipt count, SDK pending markers,
  completion queue count, cumulative transfer ledger, cgroup memory
  and callback observation. Torrent progress or callback alone
  never claims successful provider publication.
- Exited acceptance is rechecked against the retained controller,
  exactly two finals, six cold ranges, exact receipt count,
  zero pending markers, clean helpers/unmount/JWT teardown,
  no OOM and the 2 GiB memory ceiling.
- Live observation checked the still-running real v148 trial with
  107 owned receipts, one SDK pending, one completion job, no OOM.
  All 17 monitor regression tests and the complete 70-test Python
  script suite PASS. Original live container and credentials untouched.

## 2026-11-23 — bounded reads in the native read-only rclone backend

- Finite rclone reads send exact SDK ranges for both signed file URLs and
  downloads by ID. The SDK checks HTTP 206, the returned interval and the
  total file size. An expired signed URL is refreshed once for the same
  file ID and size. Whole-file and open-ended seek reads still stream.
- The complete rclone module passed Linux race tests and vet with the
  Go 1.26.10 host and dynamic plugin built together. The real read-only
  rclone check passed in 52.58s with three exact 32 KiB ranges from the
  accepted 512 MiB final. The original evidence and ledger matched.

## 2026-11-23 — isolated offline generation plan, new 512 MiB fresh-TLS trial

- A NO-NETWORK, NO-CREDENTIALS plan-only CLI on a cloned copy of
  the failed v145 volume successfully generated a reviewed local
  rotation for the exact uncertain block 126: old generation 5416,
  next generation 5417. The original old marker remains fenced;
  no plan was applied, no upload or delete issued. The first external
  review mistakenly compared raw bytes SHA with typed Go canonical
  manifest SHA and failed; a separate independent validator correctly
  checked the two distinct SHA contracts and PASSed, retaining the
  original failed review log. Confirmed tree, budget, marker, queue
  identity and unchanged cloned/original manifest.
- Rebuilt the exact committed fresh-upload-TLS source `98020da`
  in network-isolated Docker: separate pinned ChunkFUSE owner and
  stock Transmission test helper. Fresh scope
  `/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b`
  started a new 512 MiB-minus-37-byte stock torrent test with a
  12 GB cumulative admission cap and 2 GiB memory.
- This is a new sandbox, not a retry of the older uncertain POST.
  The old failed actor and its quarantine are retained. Initial
  monitor: 25.7% Transmission progress, no cloud upload receipt yet,
  0 pending SDK markers, no OOM. **No 512 MiB final PASS yet.**

## 2026-11-22 — retain 512 MiB failure, audit quarantined block, fresh TLS for POST

- The uninterrupted live v145 stock Transmission trial displayed 100%,
  then its last cloud write failed with `unexpected_eof` on a reused
  TLS connection while awaiting multipart response headers. Kernel
  FUSE returned EIO, Transmission paused; original controller FAIL.
  No 512 MiB provider final or complete SHA may be claimed.
- Preserved the complete actor's Docker volume and host snapshot.
  A standalone OFFLINE verifier PASS checked 1,997 staged records /
  201,211,904 local bytes against durable hashes and deterministic
  source, 166 matching owned-block receipts, and pending block 126's
  reconstructed full SHA. Original manifest and journal untouched.
- A sealed one-use GET-only real SberDisk audit PASS: four independent
  probes returned `not_visible` for the exact pending target; the
  original matching control block was downloaded and SHA-verified
  twice. No cloud POST, quarantine release, object deletion or repeat
  was performed. The observation does not authorize replay.
- For **future builds only**, SDK upload transport now disables
  keep-alive on non-replayable session and multipart POSTs, forcing a
  fresh verified TLS connection and avoiding stale idle upload
  sockets. POST uncertainty still quarantines; no retry was added.
  Focused Linux -race tests cover TLS freshness, slow handshakes,
  verification and lost multipart responses.
- The previously running 512 MiB test used an older pinned binary;
  this mitigation cannot retrospectively make that test pass.

## 2026-11-22 — strict exact-byte published reads, no unbounded remainder GET

- Real verified-TLS GET-only probe of the already published and preserved
  256 MiB final proved `DownloadURLRange` accepts 32 KiB exact ranges at
  offsets 0, midpoint and tail, returns the deterministic expected bytes,
  and does not alter the object identity.
- `SberDiskAdapter.ReadPublishedAt` now requests exactly the truncated
  caller buffer through `DownloadURLRange` (signed URL) or
  `DownloadRange` (ID fallback) instead of opening an unbounded
  offset-to-EOF download. The SDK fails closed for 200/full-body,
  incompatible Content-Range/size and redirect responses. Preserve
  publication receipt, original ID/revision pinning and post-GET recheck.
- Local TLS loopback tests assert exact headers including offset 0 and
  final tail; full-body downgrade refusal and fallback by ID.
  Full Linux ChunkFS and SDK packages PASS, full Linux -race PASS
  for both packages (48.075s / 30.139s), and `go vet` PASS.
  Additional Linux integrated SDK/network+GC and kernel FUSE
  read-only binding tests PASS (isolated, no provider requests).
  Windows full-package tests are not accepted because of
  Windows-only permissions/locking differences.
- This reduces transfer amplification per FUSE read. It **does not**
  eliminate the high **count** of HTTPS requests from 512-byte reads
  under `FOPEN_DIRECT_IO`; that performance issue remains open.
- The ongoing 512 MiB real stock Transmission container remains pinned
  to its previous build; no hot swap or competing cloud writes.

## 2026-11-22 — start guarded 512 MiB live stock tier and monitor its receipts

- A new one-use real-provider stock Transmission -> kernel FUSE
  512 MiB-minus-37-byte run was started only after the strict
  256 MiB source-purge, exact quota recovery and separate cold-FUSE
  acceptance had all passed. The new dedicated v145 sandbox has a
  12 GB cumulative payload budget, 2 GiB RAM and no GC/purge.
- Extended `scripts/monitor_live_large_stock.py` to accept exactly
  the v145 512 MiB scope, file-size and 12 GB transfer budget,
  in addition to existing 256 MiB and 1 GiB profiles.
  Wrong scope/nonce, limit or mutation policy is refused.
- Read-only monitoring confirmed stock Transmission had reached
  45.2% with 11 confirmed uploads and no OOM at checkpoint.
  The test remains IN PROGRESS: no automatic final or SHA pass
  has been established.
- Full Python regression suite: 63 PASS. No changes to running
  live binary or pending cloud operations were made.

## 2026-11-22 — accept composite real 256 MiB purge/quota/cold-FUSE proof

- Confirmed 69/69 exact permanent source deletes and 144,703,488
  bytes of released provider quota, preserving the final object.
- Root-caused the original controller's cold read timeout: default
  512-byte `dd` requests plus FUSE direct I/O amplify signed
  downloads. A separate, non-mutating 32 KiB FUSE test passed all
  three deterministic ranges, EROFS, unmount and no OOM.
- Extended local purge auditor with an optional separately retained
  cold-FUSE proof, strict identity and SHA checks and negative
  fixtures. Original controller's `passed=false` remains intact.
- 512 MiB live Transmission remains a distinct subsequent gate;
  small-read amplification is a performance follow-up.

## 2026-11-22 — require complete terminal proof before accepting live purge

- The local, non-mutating purge receipt auditor now accepts *only*
  JSON `null` and an empty array for a final-only Go source slice;
  it rejects empty maps, malformed types and nonempty source lists.
- Terminal acceptance also requires the same retained receipt after
  GET-only recovery, a successful snapshot copy and no live helper
  processes remaining. Missing or false gates block the next
  512 MiB live scenario.
- Added negative fixtures for malformed source representation and
  mismatched terminal receipt; full Python suite: 56 PASS.
  No provider mutation or active purge state was changed.

## 2026-11-22 — honor Go's nil source-list JSON in read-only purge audit

- The independent local purge receipt auditor accepts both JSON
  `null` (nil Go slice) and `[]` for an empty final-only
  `Sources` list. It still rejects any non-empty list, wrong
  final identity and unapproved mutation or replay.
- Added positive Go-nil and negative non-empty regression cases.
  Ten focused checks and the full 54-test Python suite PASS.
- This adjusts audit parsing only; it does not modify live purge,
  provider calls, deletion permissions or existing proofs.

## 2026-11-22 — audit exact bounded permanent-purge receipt chains

- Added `scripts/audit_purge_receipt_chain.py`, a read-only
  validator of the accepted 69-source GC result, signed purge plan,
  bounded 24+24+21 transaction receipts, identity/queue stability,
  provider-recorded quota delta and terminal cold-FUSE evidence.
  It never connects to the provider or authorizes cloud deletion.
- Eight new fail-closed synthetic tests passed; the complete Python
  suite now passes 52 tests. Targeted purge recovery and lost-POST
  checks passed with `go test -race`.
- A separate real permanent-purge trial was STARTED under explicit
  one-use approval. No success is claimed until all receipts, quota
  and cold FUSE are verified.

## 2026-11-22 — accept 69-source real soft-delete GC and retain audits

- Accepted the uninterrupted real 256 MiB-minus-37-byte final's
  69-source soft-delete transaction in bounded batches (24+24+21),
  followed by independent real-provider trash review. All 69
  source objects matched; the final remained verified. Permanent
  deletion was not yet attempted.
- Added read-only `scripts/audit_gc_receipt_chain.py` and eight
  fail-closed synthetic tests for immutable dry-run identity,
  strict pass caps, rollback detection and no purge consent.
  Full Python suite: 44 PASS.

## 2026-11-22 — verify rclone backend and dynamic Go plugin against SDK change

- `backend`, `backendrw`, `mockrw`: offline race and vet PASS.
- Matched Go 1.26.10 host/plugin build PASS. Strict loading
  confirms `sberdisk` appears only with the `.so` present;
  non-fatal rclone overview-metadata diagnostic remains.
- All checks used no network and no SberDisk credentials.
  This is ABI/backend evidence, not live torrent acceptance.

## 2026-11-22 — mitigate ambiguous session-header EOF on reused upload sockets

- The fresh 1 GiB stock Transmission live run stopped at 27.0% after
  a real `stage=session` upload POST returned
  `unexpected_eof phase=response_headers connection=reused`.
  The owner retained the exact pending/quarantine state, did not
  blindly replay a remote mutation, and had no OOM.
- Before each new session POST the SDK now evicts idle upload
  keep-alive connections. Two sequential TLS session POSTs are
  verified to use different sockets; the multipart path retains
  normal pooling. Existing fail-closed upload tests still require
  no automatic replay after uncertain server outcomes.
- Offline TLS regression and full SDK race tests PASS.
  A fresh real-provider acceptance using this changed SDK has
  **not** been executed or accepted. No existing cloud files
  were deleted, moved or adopted.

## 2026-11-22 — begin fresh sealed 1 GiB live stock run and add read-only monitor

- A fresh one-use 1 GiB-minus-37-byte Transmission -> ChunkFUSE ->
  real-SberDisk acceptance was started in a new v147 sandbox using
  binaries built offline from the pinned `fb68e46` Git archive.
  Verified-TLS profile preflight passed. Production-size 1 GiB and
  24 GB cumulative admission, 2 GiB cgroup, no source GC/purge.
  This test subsequently **FAILED at 27.0%**, as documented above;
  it was never accepted.
- Added `scripts/monitor_live_large_stock.py`, a fail-closed read-only
  Docker diagnostic for this fresh 1 GiB test. It validates the exact
  action scope and budget, reads Transmission progress, durable
  transfer ledger, upload receipt/pending counts and memory/OOM events.
  No token, provider API call or cloud mutation is performed by the
  monitor. Seven new focused Python tests PASS; all 34 Python
  regression tests PASS. Original Codex GET-only recovery changes
  were left untouched.

## 2026-11-22 — record 3 GiB offline Transmission acceptance

- A sealed offline 3 GiB-minus-37-byte stock Transmission plus FUSE
  prototype completed: automatic finalization, full final/source
  review, three cold FUSE ranges and no OOM kill. The retained manifest
  and queue history matched the review and there were no staged records.
- This experiment used 3 GiB/6144-record overrides, 768 MiB stage
  and roughly 2 GiB peak cgroup memory, and did not contact SberDisk.
  It does not lift normal production limits or satisfy live acceptance.

## 2026-11-22 — persist long offline review logs during execution

- The ordinary large-stock acceptance harness now streams
  `plan-completion-gc` output to a private exclusive log as it runs,
  with start/completion markers and a 30-second elapsed heartbeat.
  Failure and cancellation leave log evidence for opt-in durable
  workspaces, rather than losing diagnostics while `CombinedOutput`
  blocks. Focused race tests passed. This affects future tests only,
  not the already-running sealed 3 GiB experiment or any cloud behavior.

## 2026-11-22 — independently read and cold-mounted recovered 1 GiB real final

- A separate nil-writer, verified-TLS SberDisk audit read the whole
  1,073,741,787-byte recovered final in exact signed ranges; original
  SHA-256 matched, receipt unchanged, bounded transfer ledger and
  container cleanup PASS (566.88s). A separate newly mounted read-only
  kernel FUSE instance passed three original-seed ranges, EROFS, clean
  owner exit and unmount (36.72s).
- Both audits used fresh copies of the source volume and tmpfs-only
  credentials; no cloud writes/deletions or permanent purge were sent.
  The historical one-use publication-controller FAIL was preserved.
  Fresh uninterrupted 1 GiB torrent, large-object GC and production
  gates remain open. See `docs/ORDINARY_LARGE_FILE_TIER.md`.

## 2026-11-22 — independent local audit of recovered 1 GiB publication evidence

- Added a read-only evidence verifier for original and published manifests,
  the original torrent seal and completed queue history, exact old receipt
  hashes, one new final receipt, monotone cumulative transfer budgets and
  the retained independent unmount probe.
- The retained 1,073,741,787-byte publication evidence passed this verifier:
  862 old receipts unchanged, one added, verified final and completed queue,
  no staged records or SDK pending intents. The original controller FAIL is
  preserved and explicitly reported, not retroactively changed.
- Seven synthetic fail-closed tests plus the repository's full Python
  unit suite (27 PASS) passed. This is LOCAL EVIDENCE consistency only:
  independent real-provider final GET/cold mount and uninterrupted-from-empty
  Transmission acceptance are still open.

## 2026-11-22 — harden large-file unmount acceptance evidence

- Added a guarded Linux mountpoint-status classifier for acceptance
  controllers. An unmounted existing directory returns 32; a removed
  directory can return 1, which is accepted only when a second still-running
  container probe confirms the exact path is absent. Unknown failures and
  mounted directories remain refusal cases.
- Six Python tests and an isolated Linux/Docker command-level probe passed.
  The local ignored 1 GiB controller now records both raw probe exit codes
  for future runs; historical 'passed=false' evidence was not modified.
  No provider write/delete, old-scope replay or new 1 GiB acceptance claimed.

## 2026-11-22 — enforce formatting for ChunkFUSE testdata probes

- Formatted the three previously non-gofmt Go testdata probes without
  changing their operations. The ChunkFUSE CI formatting gate now checks
  both module sources and Go testdata helpers. Linux probe builds remain
  the separate local validation; no kernel FUSE or provider run implied.

## 2026-11-22 — add offline ChunkFUSE CI and pin Go toolchain

- GitHub Actions now includes a Linux ChunkFUSE job for formatting, race
  regression, vet and owner build. It explicitly verifies the new
  failure-artifact and source-manifest guards ran rather than silently
  skipping them. SDK, rclone and ChunkFUSE CI use Go 1.26.10.
  Checkout/setup-go use Node24-compatible v6; checkout credentials are
  not persisted and the workflow token is restricted to read-only content.
- The job is offline by default; /dev/fuse kernel, actual Transmission and
  real-provider acceptance remain independent release gates. No hosted GitHub
  Actions run has been observed yet.

## 2026-11-22 — bound source-manifest observation in large-stock tests

- The large single-file stock acceptance harness waits at most three seconds
  for one readable manifest after the completion hook and at final review.
  Only transient absence is retried; ambiguous manifests, malformed JSON,
  and expired deadlines still fail without changing the owner or cloud state.
  Focused Windows/Linux tests check delayed appearance, ambiguous sources,
  and bounded missing-manifest failure. Production behavior is unchanged.

## 2026-11-22 — retain failed large-stock offline diagnostics

- Single-file and multifile stock integration tests can opt into an existing
  private artifact parent via `SBERDISK_LARGE_STOCK_ARTIFACT_PARENT`.
  Failed runs retain their one-use state, queue, journal and logs; successful
  runs remove only their generated child. Four focused tests passed on
  Go 1.26.10/Linux and Go 1.27.4/Windows, including a deliberately
  failing child process whose retained log is checked by the parent.
  Full FUSE and live acceptance were not rerun. Live-provider scope and
  permissions are unchanged. This
  is a diagnostic safeguard, not large-file acceptance.

## 2026-11-21 — retry one interrupted immutable block read

- An interrupted provider lookup or download can repeat one GET of the
  same immutable block through the shared admission and ledger. The
  ordinary read path and independent source review use this rule.

## 2026-11-21 — add an explicit ordinary 1 GiB test tier

- Ordinary publication accepts an explicit 1 GiB file ceiling and a
  cumulative transfer plan up to 24 GB. The defaults remain 100 MB
  per file and 500 MB per ledger. Verified publication allows 30
  minutes per 128 MiB, up to four hours. The 1 GiB stock profile
  has an opt-in disk-backed offline test.

## 2026-11-21 — retry one direct upload TLS connection before HTTP

- A timed-out direct TLS handshake can open a second connection before
  the upload request is dispatched. Both attempts share a 75-second
  dial and handshake budget. A certificate failure, cancellation or
  an uncertain POST keeps its existing failure behavior.

## 2026-11-21 — allow more time for verified upload TLS handshakes

- The upload transport allows 30 seconds for TLS setup before handing
  the connection to an upload request. Certificate checks and the
  existing quarantine of uncertain POSTs still apply.

## 2026-11-21 — verify large ordinary SberDisk finals in metered ranges

- Whole-file verification and recovery above 128 MiB now use signed
  ranges of up to 8 MiB. Each request carries a durable reservation
  and checks the original object identity. HTTP requests specify both
  ends of each range, and verification requires the exact 206 range,
  EOF at each boundary and whole-file SHA-256.

## 2026-11-21 — size the ordinary publication deadline to the sealed payload

- Mounted ordinary publication gets 30 minutes per 128 MiB of sealed
  payload, capped at two hours. The torrent verification phase has its
  own 30-minute allowance. The large stock fixtures have room for these
  phases and the final readback.

## 2026-11-20 — limit final stream verification to the expected size

- Verification reads the declared bytes and checks for EOF with one byte.
  An oversized response returns corruption after that first excess byte.

## 2026-11-20 — retry one interrupted final read before source pruning

- Cleanup can reopen an interrupted final stream once through the same
  cumulative transfer ledger. The replacement stream must pass full size,
  SHA-256 and close-time identity verification before a delete intent.

## 2026-11-20 — bound parallel source checks in manual GC preflight

- Initial review for manual GC uses the same network gate and 8 MiB source
  window as the dry-run planner. A corrupt source cancels its peers and
  prevents admission. The separate pre-delete proof and address-bound
  operation journal still guard execution.

## 2026-11-20 — reproduce large stock publication with durable staging

- The existing stock fixtures have an opt-in staging profile for 112,
  256 and 512 MiB. It checks that publication keeps the original source
  objects, verifies the ordinary final and releases the stage.
- Real 112 MiB publication and cold kernel reads passed. The 512 MiB profile
  passed with the offline provider.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#real-staged-publication-at-112-mib).

## 2026-11-20 — return the durable file size on the first FUSE lookup

- The first lookup in a cold namespace now exposes the same logical file size
  as a later attribute request. The kernel regression covers a persisted
  sparse file before any cached attributes exist.

## 2026-11-20 — publish large ordinary finals from verified staging

- Large ordinary completions can stream the sealed local journal alongside
  their verified cloud blocks. A lost final response leaves staging readable.
  Successful readback commits the final and frees the acknowledged records.
  Sealed staging remains charged against the shared budget.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#publish-directly-from-verified-staging).

## 2026-11-20 — bound namespace tree loading and persistence

- Namespace mounts reject oversized tree files before reading their contents.
  Saves for queue-bound namespaces respect the existing completion reader
  limit, preserving the last durable tree when the next version exceeds it.

## 2026-11-20 — retry one failed upload connection before HTTP dispatch

- The SDK upload transport can retry a typed dial failure once before it
  obtains a connection, within the same deadline. FUSE reports a safe dial
  category. The single HTTP dispatch and existing upload journal rules apply.
- The 256 MiB resumed torrent reached the completion callback and stopped
  before publication on an HTTP 502. Cold read-only FUSE verified 694
  retained pieces and the blocked state.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#connection-failure-during-the-stock-resume).

## 2026-11-20 — rotate an unresolved immutable block to a new key locally

- The unmounted SberDisk namespace can prepare and apply a SHA-256-bound
  local plan for one pending block reconstructed from acknowledged staging.
  Manifest version 3 retains the old intent and marker fingerprint. The
  SDK marker remains in place and cleanup stays fenced. A later normal
  flush uses a new immutable key. Recovery also accepts a size-bound SDK
  marker from an early failure before the full source hash was recorded.
  A real-provider block flush and cold FUSE verification of 544 retained
  torrent pieces passed.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#local-rotation-of-an-unresolved-block-generation).

## 2026-11-20 — expose staged bytes after an absent pending upload

- A read-only SberDisk FUSE mount can expose acknowledged staging after
  the provider's exact lookup reports the pending block absent. It
  keeps the pending intent and uses the existing committed block and
  staging records as its read source.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#read-only-mount-with-an-absent-pending-block).

## 2026-11-20 — retry a timed-out signed GET when verifying a block

- Immutable block verification and read-only recovery may use one more
  signed GET when the download times out inside an active operation context.
  The same key, transfer ledger and size/SHA-256 checks apply to the retry.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#signed-download-timeouts-during-block-verification).

## 2026-11-20 — verify two stock clients on bounded disk staging

- A kernel FUSE integration test runs two stock Transmission clients on one
  16 MiB ext4 image with a shared staging cap. It checks overlapping
  progress, both final files, source proofs and a cold read-only remount.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#two-stock-clients-on-shared-ext4-staging).

## 2026-11-20 — test staging ENOSPC on a disk-backed ext4 image

- The kernel FUSE recovery test now also runs with a separate 16 MiB ext4
  image. It verifies the exact failed write, acknowledged bytes, retry on
  the same descriptor, and cumulative transfer accounting after reopen.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#enospc-on-a-disk-backed-ext4-image).

## 2026-11-20 — release global write admission during torrent verification

- The mounted completion worker reads torrent pieces while other files can
  write and sync. It checks the original file identities and clean source
  revisions again under the write lock before committing any completion seal.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#write-admission-during-piece-verification).

## 2026-11-20 — record the observed upload transport phase

- Upload session and multipart transport errors report a fixed phase when
  the transport observed one. The SDK keeps the existing reservation and
  quarantine rules for uncertain requests.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#upload-transport-phase-diagnostics).

## 2026-11-20 — classify read-only completion plan refusals

- The GC planning CLI logs the existing fixed review labels for refusals.
  They identify the failure class and object proof step when available.
  The CLI smoke check reported a missing namespace using only fixed labels.

## 2026-11-20 — let other writers advance between completion blocks

- A mounted staging pass checks the worker's 500 ms scheduling interval
  between verified blocks and releases namespace admission at that boundary.
  Existing block upload and recovery windows continue to govern in-flight IO.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#bounded-reads-for-torrent-piece-verification).

## 2026-11-19 — bounded staging passes for mounted completion

- The mounted completion worker can advance a staged job across multiple
  timed passes. It starts piece verification in a fresh pass once staging
  has finished. Each durable block receipt survives a pass boundary.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#bounded-reads-for-torrent-piece-verification).

## 2026-11-19 — recovery window for a confirmed pending block

- Namespace startup allows 60 seconds for the exact pending block's
  lookup and verified read. A paced 2 MiB regression reproduces the old
  20-second deadline and verifies recovery with the new window.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#32-mib-retained-stock-resume-and-shutdown-deadline).

## 2026-11-19 — known upload lookup refusal keeps staged data available

- After a failed target lookup before upload, the SDK reports a definite
  pre-session refusal only once it durably releases the attempt's private
  reservation. ChunkFS can then clear its own unsent intent and preserve the
  staged bytes or bound final route. The admitted budget stays spent.
  [Evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md#target-lookup-refusal-before-upload).

## 2026-11-19 — bounded retry for immutable source reads

- Block reads for FUSE, partial rewrites and both final source streams now
  share the one-retry signed-download HTTP 502 policy. The second GET uses
  the same block key and its own durable transfer reservation. A repeated
  error or exhausted budget leaves staged rewrites available for recovery.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#bounded-verification-retry).

## 2026-11-19 — explicit ordinary 512 MiB test tier

- The ordinary live layout supports an explicit 512 MiB per-file ceiling
  and a 12 GB durable payload ceiling. The CLI defaults are 100 MB and
  500 MB. Config guards, ledger rotation, stock and dry-run review passed
  offline. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#512-mib-stock-kernel-checkpoint).

## 2026-11-19 — 512 MiB stock kernel checkpoint

- The explicit offline Transmission and kernel FUSE race case verified
  the full 536870875-byte final, 649 source objects, cold range reads and
  EROFS. Sampled namespace state peaked at 68227072 bytes. Observed owner
  traffic and the independent review estimate total about 8.53 GB.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#512-mib-stock-kernel-checkpoint).

## 2026-11-19 — safe FUSE file I/O diagnostics

- A FUSE file error mapped to EIO logs its operation and a fixed cause
  label. The kernel test forced corrupt-stage write pressure and checked
  both the returned errno and the diagnostic. The ENOSPC, transport-privacy,
  and ordinary restart regressions passed. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#third-real-256-mib-attempt).

## 2026-11-19 — real first-byte crash proof and retained partial stock run

- At the first byte of the real multipart response, independent GET proved
  the exact final before SIGKILL. Nil-writer recovery verified the same
  provider ID, revision and 16507 bytes, restored readable FUSE sources and
  kept the original pending record and blocked job with zero new uploads.
  [Evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md#first-byte-of-the-multipart-response).
- The fresh continuous 256 MiB stock run stopped at 75.6% after EIO.
  The registered job, original client resume, 202 source receipts and 369
  SHA-verified staged records were retained. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#third-real-256-mib-attempt).

## 2026-11-19 — 512 MiB SDK stream over loopback

- The SDK streamed exactly 536870912 bytes in one multipart request with
  the correct Content-Length and SHA-256 after one create-only session.
  The 256 MiB and 512 MiB loopback race cases and SDK vet passed.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#512-mib-sdk-streaming-checkpoint).

## 2026-11-19 — first-byte multipart response crash checkpoint

- An independent test holds the final multipart response at its first byte
  and checks the applied object before sending SIGKILL. Nil-writer recovery
  retains the exact pending record, keeps the job blocked, verifies the
  original bytes and makes zero new final calls. The kernel test and adjacent
  crash regressions passed offline. [Evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md#first-byte-of-the-multipart-response).

## 2026-11-19 — read-ahead for torrent piece verification

- Completion uses ordered read-ahead for clean files above 32 MiB with
  blocks up to 2 MiB. Source blocks stay pinned and the shared RAM and GET
  limits apply. The verifier keeps underlying read and close errors for
  diagnostics. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#bounded-reads-for-torrent-piece-verification).

## 2026-11-19 — independent live proof of the retained 256 MiB final

- The read-only planner verified the full 268435419-byte final and all
  344 original source IDs, sizes and SHA-256 values in 928.11s. A fresh
  nil-writer FUSE mount passed cold range reads and EROFS. The accumulated
  spend was 4808769388/6 GB/2663 and the original non-budget evidence
  matched. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#independent-live-review-after-retained-publication).

## 2026-11-19 — bounded source proofs in the read-only cleanup planner

- The exclusive dry-run completion planner verifies source objects in
  parallel within the configured network gate and an 8 MiB block window.
  It preserves full SHA-256 and both identity checks per object. Failed
  proofs cancel and join all other readers before returning.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#bounded-read-only-review-of-large-source-sets).

## 2026-11-19 — separate completion deadlines

- The mounted queue seals verified torrent files before yielding to its
  next pass. Publication gets its own 30-minute deadline. The parent
  mount still cancels both stages on shutdown. Expired passes leave a
  deadline marker in the owner log. The completion regression, legacy
  and ordinary crash matrices and stock lifecycle race tests passed.
- A separate mounted continuation published the first 268435419-byte
  final from the retained verified job in 555.19s. All 344 existing source
  receipts matched and the ledger carried forward to 3351248822/6 GB/1348.
  The uninterrupted stock attempt retains its failed result.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#first-final-from-the-retained-verified-job).

## 2026-11-19 — real final admission and second 256 MiB attempt

- A separate 4096-byte Volume test passed in 81.78s on the real API with
  certificate verification. Payload exhaustion kept the final absent and
  preserved the source ID, receipt and manifest. An exact local ledger
  change from 16384 to 32768 bytes preserved prior spend and admitted the
  first final. Independent SHA-256 and provider identity passed. The
  ledger ended at 32768 bytes and 14 operations, with zero pending SDK
  records and no cleanup.
- The second real 256 MiB run failed after verifying the complete torrent.
  Its job blocked at the 30-minute worker boundary. All 344 block receipts
  were retained without a final intent. The log kept the blocked outcome
  without the exact error. [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#second-real-256-mib-attempt).

## 2026-11-19 — read-ahead for the final digest

- Large finalization uses the same ordered, bounded block reader for the
  independent pre-upload digest and the multipart source. The digest closes
  its workers before the multipart source starts. The aggregate final RAM
  and GET gates cover both phases. A mismatched digest fails before any
  final intent. Focused race tests, the ChunkFS suite, both kernel crash
  matrices, vet and CLI build passed.

## 2026-11-19 — final publication admission refusal before dispatch

- A definitive refusal by the network or payload gate clears the
  undispatched final intent after a durable manifest update. Ordinary and
  legacy tests reopen the same clean volume, preserve its bound route and
  spent payload, raise the reviewed ceiling and verify the first final.
  Errors from an upload after dispatch keep its intent.

## 2026-11-19 — immutable admission refusal before dispatch

- Network and durable payload gates identify a definitely undispatched
  immutable PUT. ChunkFS clears that temporary intent after a durable
  manifest update and preserves its dirty records. The same operation can
  proceed after resolving the admission failure. An ambiguous PUT or an
  uncertain intent update keeps the recovery fence. The regression exhausts
  the ledger, reopens the exact volume, raises the reviewed limit and verifies
  the first admitted PUT with the original counters included.

## 2026-11-19 — recoverable staging ENOSPC

- FUSE reports `ENOSPC` when the staging filesystem runs out of space.
  If creating the next manifest fails for lack of space before rename,
  ChunkFS keeps the authoritative manifest and removes the uncommitted
  record. A failure at or after the rename attempt stays quarantined.
- Kernel FUSE tests fill a private 32-page tmpfs before the record write
  and before the manifest write. Both check original bytes under pressure,
  same-descriptor retry, fsync, byte-exact reopen and cumulative accounting.
  The previous build reproduces `EIO` at both boundaries and blocks reads
  and retry after the manifest failure. ChunkFS race and vet, focused FUSE
  race, vet and CLI build, and the Windows ChunkFS cross-build passed.

## 2026-11-19 — separately admitted retry for signed block verification

- Independent verification of a pending block retries a signed download
  HTTP 502 once through the metered Store. The full size and digest are
  required for commit. Persistent failure and insufficient payload preserve
  the intent, staged writes and provider cause. Tests cover both retry
  outcomes, metadata failure, authorization failure and exact reservations.

## 2026-11-19 — first real 256 MiB attempt and GET-only recovery

- Stock Transmission stopped at 74.9% when independent block verification
  returned HTTP 502 after an SDK receipt. The 1717.97s run retained its failed
  result, sources, staged data and ledger. A separate read-only production
  CLI mount recovered the exact 2 MiB block in 40.05s with one accounted GET,
  matching SHA-256 and EROFS. The SDK journal and queue remained byte-identical.
  [Evidence](docs/ORDINARY_LARGE_FILE_TIER.md#first-real-256-mib-attempt).

## 2026-11-19 — bounded flush under shared staging pressure

- Shared staging pressure commits enough oldest dirty blocks from the
  most heavily staged file to admit the next write. Explicit fsync drains
  all remaining dirty blocks. The two-file regression reproduced the
  unnecessary full drain before the change and verifies the committed
  blocks, both byte streams and the full fsync after the change. ChunkFS
  race and vet passed, as did the focused kernel FUSE suite with two stock
  Transmission clients.

## 2026-11-19 — fragmented staging pressure

- A write can flush several dirty blocks when the first flush leaves too
  little space for the next write span. The fragmented-staging regression
  reproduced `ErrBudget` before the fix and verifies every byte after reopen.
  ChunkFS race and vet passed, along with focused namespace and kernel FUSE
  regressions. The existing uncertain-upload test still makes one PUT.

## 2026-11-19 — opt-in 256 MiB ordinary files

- Ordinary namespaces accept an explicit 256 MiB file limit and a 6 GB
  cumulative payload ledger. Default admission is 100 MB per file and
  500 MB total. The legacy file cap is 100 MB. A 268435419-byte offline
  test with stock Transmission, the production CLI and kernel FUSE passed
  with both 4 MiB and 2 MiB blocks. The 2 MiB configuration lowered owner
  application traffic from 5.06 GB to 3.74 GB and passed full independent
  final and source verification plus cold reads. The SDK loopback streamed
  one 256 MiB multipart body with exact length and digest.
  [Sizing and evidence](docs/ORDINARY_LARGE_FILE_TIER.md#second-tier).

## 2026-11-19 — resume ordinary publication with a confirmed journal receipt

- GET-only recovery clears the local residual pending marker when the exact
  original receipt, attempt, provider ID, full SHA-256 and post-read identity
  agree. The real SIGKILL test with a reconstructed journal image passed in
  130.72s. The original final and source reads passed after restart, with zero
  new uploads. Root and rclone race and vet passed. The focused kernel crash
  suite passed in 44.375s. [Evidence and limits](docs/ORDINARY_PUBLICATION_RECOVERY.md#resume-when-the-owner-receipt-is-already-durable).

## 2026-11-19 — real early upload interruptions

- Actual SIGKILL at session response and mid-multipart passed in two fresh
  scopes. The body cut recorded 32768 source bytes and 33215 acknowledged
  TCP bytes. Both fresh mounts recovered the original bytes, retained their
  pending intents and made zero new final uploads. A separate GET verified
  empty output directories. [Exact bounds and evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md).

## 2026-11-19 — guarded crash after successful ordinary multipart

- The real provider applied an ordinary final before the owned process was
  killed while awaiting visibility. Independent GET verified the same ID,
  revision and full bytes before and after restart. The fresh nil-writer
  mount read the preserved sources and retained the unresolved final intent
  without another upload. [Crash boundary and evidence](docs/ORDINARY_PUBLICATION_RECOVERY.md).

## 2026-11-19 — first ordinary large-file tier

- Ordinary publication accepts an explicit 128 MiB file cap. The legacy
  cap stays 100 MB. The durable cumulative ceiling is 2 GB with the same
  500 MB default. Stock Transmission plus the actual CLI and kernel FUSE
  passed offline and on the real provider with 117440549 bytes and a virtual
  webseed. Independent full final and 92-source GET review plus cold kernel
  range reads passed. Peak memory was about 148 MiB, sampled state about
  16 MiB and final reserved payload about 1.36 GB.
  [Tier and test evidence](docs/ORDINARY_LARGE_FILE_TIER.md).

## 2026-11-19 — real ordinary source cleanup and recovery

- Six actual ordinary-layout owner SIGKILL cuts passed on the real provider
  in 459.88s. Five jobs completed with original IDs and bytes, one blocked
  before upload without replay. Both layouts passed kernel race tests and vet.
- Exact approved mounted GC and permanent purge confirmed all four original
  sources in 235.03s and returned 262144 bytes of quota. Original final IDs,
  hashes and cold final-only RO reads passed for all three files. The four
  completed GET-only recovery actions passed in 118.41s with identical
  non-budget evidence and cumulative budget 4595323/20M/211.
  [Evidence and scope](docs/ORDINARY_PUBLICATION_RECOVERY.md).

## 2026-11-19 — default ordinary torrent namespace publication

- New CLI multi namespaces use namespace3/files, original torrent paths,
  manifest2 owner-bound routes and explicit queue publication capability.
  Old owners/producers refuse new metadata; existing legacy layouts remain.
  Whole-list GET collision preflight precedes final intent/upload, while
  scoped GC/purge and nil-writer review retain original owner/ID/SHA proof.
- Full root619/rclone57/chunkfuse356 race passes, all vet/build PASS; final
  stock full-lifecycle/preparation focused race24.455s PASS. Real actual CLI/
  Transmission preparation PASS225.82s: three ordinary finals/four sources
  retained, no deletion. Independent ordinary RO rclone listing/read184021
  bytes PASS54.28s. New ledger1784660/20M/48 plus external1M read admission;
  main39498671/75M/1479 unchanged. Exact four-source cleanup is prepared only,
  blocked by automatic review pending scoped consent. Full ordinary-layout
  real cleanup/fault/endurance/production acceptance remains open.
  [Implementation, upgrade and evidence](docs/ORDINARY_PUBLICATION_NAMESPACE.md).

## 2026-11-18 — immutable Volume ordinary publication routes

- Manifest2 binds one ordinary path before final intent. PublicationStore
  uses caller-bound SDK receipts for put/recovery/full/range/GC proof;
  readonly adapters take the journal explicitly, and close rechecks identity.
  Legacy formats/methods and source delete/purge gates remain strict.
- Shared payload/network/cache wrappers retain accounting/proof lifetime.
  Real two4096-byte Volume finals with equal basenames in separate folders
  PASS49.78s; separate nil-writer source/final ID/SHA/Range/tree review
  PASS23.45s, all original non-budget bytes unchanged. New ledger57378/1M/24;
  main39498671/75M/1479 unchanged, no deletion/purge. Actual old CLI refuses
  manifest2 before final intent. Full root619/rclone57 race/vet pass;
  final chunkfuse race339/51skips PASS620.343s, vet/current CLI build pass.
  [full evidence and remaining namespace/GC scope](docs/ORDINARY_PUBLICATION_VOLUME.md).

## 2026-11-18 — caller-bound SDK upload provenance

- New journaled `UploadOwnedFor` persists opaque caller SHA before POST
  (pending3) and in confirmed receipt2. Exact local `ReadSandboxOwnedUploadFor`
  refuses other callers/legacy adoption; unknown POSTs retain quarantine.
  Existing APIs/formats and production endpoints/TLS remain unchanged.
- Fresh real 4-KiB canary/ordinary SDK read PASS30.78s; two earlier test
  failures and separate GET-only reviews are retained. Main torrent volume
  and39,498,671/75M/1479 ledger unchanged. Full root601/rclone57 race/vet,
  final focused SDK race1.135s/vet pass. Final full chunkfuse race334/49skips
  PASS558.283s, vet/CLI build pass. Offline launcher terminal status now
  follows budget lock release. Volume/namespace ordinary publication
  integration remains next. [Evidence](docs/SDK_UPLOAD_OWNER_CONTEXT.md).

## 2026-11-18 — fresh uninterrupted retired-aware stock lifecycle

- Real production-CLI/Transmission full lifecycle PASS553.35s: file1048559,
  16logical blocks/17owned current+Retired sources,17confirmedGC+17purge,
  quota+1114112/net-1048559, nil-writer cold13/EROFS. Old data preserved;
  host69queue/69SDK/26state hashes match, pending0. No intermediate recovery.
- Exact75M local rotation preserves spend/history. Latest39498671/75M/1479,
  eight lifetime jobs spent. Optional source ceiling preserves old exact gates;
  focused race91.394s/vet/helper pass, production unchanged fromfull332baseline.
  Ordinary physical publication layout is the next implementation gap.
  [Evidence and limits](docs/TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md).

## 2026-11-18 — retained multi-chunk mounted owner cleanup

- Exact capacity rotation preserved old authority/spend; separate real actual
  CLI continuation PASS386.07s without Transmission/register/upload replay.
  Ten sources confirmed GC+purge, quota+655360, nil-writer cold12/EROFS.
- Independent host63queue/39SDK/26state hashes match; eleven finals/4Trash/
  2refs retained, pending0. Stop ledger20157073/25M/1048, caps spent without reset.
  Test expected-SHA overlap guard hardened; separate original protected final/
  source GET audit PASS46.81s, no writer replay. Latest20226705/25M/1054.
  Offline retired-version/rotation/owner/FD/cold final race13.853s/vet/helper pass;
  production unchanged from full332-test baseline. Original stock actor stays
  FAIL; fresh larger/fault/endurance/layout acceptance remains open.
  [Exact evidence and limits](docs/TORRENT_COMPLETION_RETAINED_CLEANUP.md).

## 2026-11-18 — explicit owned cleanup lifetime-capacity warning

- Capacity deferral now logs required/max lifetime jobs, source objects and
  bytes once per job/owner, without private identifiers. Limits, admission and
  no-replay behavior remain unchanged. Deterministic retired-reference and
  privacy/restart/three-dimension regressions pass; focused race77.869s/vet.
  Full chunkfuse race332passes/47 gated skips PASS711.023s, vet/CLI build pass.
- Real nil-writer diagnostic PASS28.06s with one16-required/15-max warning,
  no mutations and evidence unchanged except budget. Latest11838209/25M/765.
  Exact local capacity expansion is prepared only; cleanup remains pending.
  [Diagnostic contract and next review](docs/TORRENT_COMPLETION_CAPACITY_DIAGNOSTICS.md).

## 2026-11-18 — multi-chunk real capacity refusal retained

- Extended stock lifecycle acceptance to nine logical blocks/short tail;
  focused race69.805s, vet/build pass. Production code unchanged.
- Real524305-byte final completed, but nine current plus one Retired source
  exceeded the exact nine-source cleanup cap. No admission/delete/purge; full
  actor remains FAIL. Old61queue/29SDK/24state bytes preserved, pending0.
  Local25M rotation preserves spend/history; stop ledger10633968/713.
  Separate writer-free actualCLI GET ten-source/final review PASS49.83s;
  evidence unchanged except budget, latest11813633/25M/746, no reset.
  [Observed failure, shutdown limits and next review](docs/TORRENT_COMPLETION_MULTICHUNK_CAPACITY.md).

## 2026-11-18 — healthy real concurrent stock final/GC/purge/cold lifecycle

- Separate EOF-fixed actor PASS155.08s: B download/fsync/cloud SHA/callback
  before A's first purge intent, then both automatic finals/GC/purges and
  nil-writer cold11/EROFS. Exactly two64-KiB sources purged; old data retained.
- Host45 queue/21 SDK/20 state hashes unchanged, admissions/history preserved,
  SDKpending0. Ledger8,180,061/10M/654 operations, no reset; policies6 spent.
  Focused race55.277s/vet/helper pass, only test gate changed after full SDK
  baseline. Earlier failures retained; broader acceptance remains open.
  [Evidence and limits](docs/TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md).

## 2026-11-18 — bounded pre-response EOF retry for SDK GET

- A fresh real actor stopped before mutations on metadata transport EOF.
  GET now shares one bounded retry between EOF and timeout; returned bodies,
  POST uncertainty and verified TLS behavior remain unchanged.
- Root588/chunkfuse326/rclone57 named race tests, vet/build pass; chunkfuse
  626.614s. Separate synthetic EOF plus real GET-only canary PASS6.28s,
  readonly evidence/ledger unchanged. No production acceptance claim.
  [Exact failure, retry scope and evidence](docs/SDK_GET_EOF_RETRY.md).

## 2026-11-18 — retained real purge-stop evidence and safe final-proof diagnostics

- Real stock B progressed during A admitted purge before any permanent intent.
  Both new purge POSTs were confirmed, but whole actor failed at B terminal
  proof. Original cause unknown; no replay. Exact GET-only recovery PASS37.09s,
  independent nil-writer SDK/cold9 audit PASS56.56s preserved all original data.
- Purge owner loop now emits whitelisted cleanup failure classification; final
  proof retains result-stage/error chain. Forced post-confirmed EOF regression
  verifies privacy, confirmed receipts and separate recovery without POST.
  Full chunkfuse race/vet/build324 passes/43 gated skips PASS610.175s.
  Latest ledger6,996,616/10,000,000,483 attempts, policies spent without reset.
  Fresh healthy concurrent scope and broader acceptance remain open.
  [Exact scope and limitations](docs/TORRENT_COMPLETION_PURGE_STOCK_PROGRESS.md).

## 2026-11-18 — admitted scoped purge with a second stock client

- New scheduling-barrier acceptance proves a second stock torrent can register,
  download, fsync, prove cloud bytes/origin and enqueue while purge A has zero
  queue/SDK attempts, then both automatic finals/GC/purge/cold pass. Quota
  expectations account for the simultaneous source upload; no HTTP/TLS bypass.
- Offline race3 stock tests PASS39.938s (new scenario17.79s), vet/helper build
  pass. Actual CLI network-free second-rotation10M plan preserves original
  metadata/spend/attempts. Bounded real application/run still pending.
  [Contract and limits](docs/TORRENT_COMPLETION_PURGE_STOCK_PROGRESS.md).

## 2026-11-18 — real uninterrupted stock/final/GC/purge/quota/cold after rotation

- Approved local5M→6M rotation preserved original spend/attempts/admissions.
  Actual production CLI single-mount future stock lifecycle PASS140.29s:
  one64-KiB source permanently purged, quota+65536/net cycle-4096, cold7 and
  earlier5 finals/2 refs/4 old Trash preserved. Host23 old queue/9 SDK records
  byte-identical; original authority unchanged, no pending SDK operation.
- Independent fresh completed GC/purge GET-only CLI repeat PASS57.09s with
  all evidence unchanged. Latest ledger5,829,555/6,000,000,334 attempts without
  reset; both cumulative policies spent. All runtimes terminal/stopped/OOM=false,
  JWT discarded. User authorizes necessary future payload increases, retaining
  bounded reviews and cumulative spend. Broader fairness/fault/endurance and
  full production remain open. [Evidence](docs/TORRENT_COMPLETION_ROTATED_STOCK.md).

## 2026-11-18 — stock lifecycle acceptance after explicit rotation

- Shared single-mount stock/final/GC/purge/quota/completed-repeat/cold scenario
  passes offline after rotation, preserving original cumulative authority,
  receipts/manifests, earlier finals, active source and foreign Trash. Race
  PASS13.67s, vet/helper build pass. Separate live actual-CLI entry point built.
- Real normal-TLS readonly-volume actual-CLI auth/root/quota preflight passed
  with original metadata/spend/attempts unchanged. User authorizes necessary
  payload increases; exact bounded6M plan and one-use live runner prepared.
  Real uninterrupted cycle and production remain open.
  [Evidence and limits](docs/TORRENT_COMPLETION_ROTATED_STOCK.md).

## 2026-11-18 — explicit cumulative lifecycle policy rotation

- New unmounted local plan/apply/recover roles increase reviewed GC/purge caps
  and, with separate authority, the payload ceiling. Original admissions,
  spend/attempts and historical policy authority remain intact. Format2 history
  seals cumulative prefixes; strict capabilities fence older producers.
- Exact plan/evidence SHA, namespace/budget/queue locks, durable preparation
  and old-or-new-only local roll-forward preserve uncertain state. No SDK,
  credential or network-capable store is constructed by this role. Root race/
  vet581 named tests and full chunkfuse race/vet/build321 named tests pass
  (572.889s), including six owned SIGKILL/separate recovery and actual CLI/old
  producer/history/future job checks. Actual CLI plan on the retained volume
  with network off/no credentials leaves all original files byte-identical.
  Real expansion and uninterrupted new cloud cycle remain open.
  [Contract, validation and limits](docs/TORRENT_COMPLETION_POLICY_ROTATION.md).


## 2026-11-18 — scoped automatic permanent purge of owned sources

- Separate permanent-purge policy/ledger consumes only completed dynamically
  owned GC receipts. Lifetime caps persist before effects; scoped v2 purge
  permits disjoint writes/callbacks, retains unknown intents, and supports
  separate GET recovery/explicit untouched-only startup resume. New strict
  capability fences older producers; legacy/manual/foreign targets excluded.
- Full chunkfuse race/vet/build PASS480.250s, 292 named passes; same-mount stock
  future final/GC/purge/cold, kernel, old CLI and owned SIGKILL passed offline.
  Actual real production CLI mounted selective purge/independent final SHA/
  absence/+65536 quota/cold RO/nil-writer completed proof PASS106.14s. Four old
  Trash IDs/five finals/two unrelated refs retained. Policy consumed; original
  ledger4,911,612/5,000,000 without reset. Uninterrupted new real future cycle,
  real fault cuts/rotation/endurance/full production remain open.
  [Contract, evidence and limits](docs/TORRENT_COMPLETION_OWNER_PURGE.md).


## 2026-11-18 — bounded automatic owned-source GC for future jobs

- Version3 policy selects future completed jobs by durable UploadOwned origin,
  fresh final/source ID/SHA and namespace dependencies. Cumulative lifetime
  jobs/objects/bytes are reserved durably before tx/intents; no restart reset,
  historical adoption or unknown POST replay. GCProtocol3 plus a new strict
  capability fences old no-mount producers; existing exact policies persist.
- Full chunkfuse race/vet/build PASS329.036s (265 named passes); stock/kernel,
  old CLI controls and actual owned SIGKILL/GET recovery tested offline.
  Real stock/automatic final/one64-KiB source GC/cold6 files PASS53.74s;
  independent nil-writer repeat PASS12.46s, complete proof and host20 queue/
  7 journal files unchanged. Ledger4,743,676/5,000,000 without reset. One-job
  policy spent; no automatic purge/quota reclaim/rotation/production claim.
  [Contract, evidence and limits](docs/TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md).


## 2026-11-18 — durable origin for new immutable sources

- Source uploads now retain private ID/size/SHA provenance before pending
  release. Failed receipt persistence retains quarantine; legacy chunks are
  not adopted. Generic uploads/finals keep their previous behavior.
- Root/chunkfuse full race+vet PASS (574/233 named passes); focused kernel
  race PASS2.268s. Real SDK/FUSE/independent source SHA/cold nil-writer RO
  PASS26.82s; one new source retained, no deletions. Same ledger now
  4,068,135/5,000,000. Dynamic cleanup and production remain open.
  [Evidence, contract and limits](docs/TORRENT_OWNED_SOURCE_PROVENANCE.md).

## 2026-11-18 — approved real scoped progress and idempotent completion

- Explicit new-root four-ID consent executed once: real scoped admission +
  stock Transmission/FUSE download/fsync/read/producer callback before proof
  release, then four confirmed source soft-deletes and a new automatic final.
  Independent nil-writer original final-ID/SHA/new final/owned-Trash/cold RO
  PASS109.03s. Three old finals/new4-KiB final/new referenced source retained.
- Fresh nil-writer completed consumer PASS19.12s after unrelated namespace/
  queue changes; whole durable proof unchanged and host14 queue files match.
  Ledger3,805,991/5,000,000 without reset; both runtimes stopped/JWT discarded.
  No purge consent/execution, quota reclaim, real POST crash or full production
  claim. [Exact bounded acceptance](docs/TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md).

## 2026-11-18 — stock-client acceptance after scoped admission

- Added a test-only admitted pre-proof barrier and stock Transmission/FUSE/
  real producer callback scenario, followed by exact GC/new automatic final,
  fresh nil-writer original-ID/SHA/owned-Trash and cold kernel RO checks.
  Cleanup stop observation is atomic; cancellation retains zero-attempt
  evidence and joins the same owner before resource close.
- Scoped/preflight race PASS 80.753s; final stock/cancellation race 13.720s,
  vet/build PASS. Separate real GET-only auth/seven-object ID review PASS
  9.76s, no writer/payload/volume access. Exact new live scope/action is ready,
  but no new deletion consent or execution exists; production remains open.
  See [procedure and limits](docs/TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md).

## 2026-11-17 — opt-in scoped owner GC protocol

- Policy Version2 exact-owned-soft-delete-scoped binds GC tx v2 to immutable
  completed job/queue owner/seals, upgrades GCProtocol2 monotonically, and
  permits unrelated namespace writes/disjoint producers after admission.
  Recovery revalidates current persisted routes/manifests and exclusive source
  namespaces instead of requiring unrelated historical snapshots unchanged.
- Unknown source POSTs still require separate writer-free recovery/untouched
  resume; selected files remain sealed. Default v1, manual cleanup/purge fences,
  global SDK quarantine and separate real destructive consent remain strict.
- Full baseline chunkfuse race/vet PASS 312.099s (227 named pass/34 skips),
  final scoped-only physical guards race/kernel/SIGKILL PASS 45.847s + vet/build.
  Fresh real stock/SDK/FUSE/final/cold/GET-plan preparation PASS 124.14s, four
  sources/three finals retained, no deletion. Corrected host stop observation
  without replay; runtime stopped/JWT discarded. Real scoped concurrency,
  dynamic policies/purge automation/full production acceptance remain open.
  See [protocol and evidence](docs/TORRENT_COMPLETION_SCOPED_GC.md).

## 2026-11-17 — optimistic owner cleanup preflight

- Initial cloud proof for new owner jobs now releases namespace admission;
  whole-list revalidation and atomic queue checks defer changed snapshots
  before durable GC intent, with per-job nonblocking backoff (1s..1m).
  Executor/recovery proof and global admission after tx remain unchanged.
- Full chunkfuse race/vet PASS 274.210s, 209 named pass/34 gated skips; kernel
  write/fsync/read, producer callbacks, stale admission, cancellation, retry,
  unknown-delete/SIGKILL/recovery regressions pass.
- Real nil-writer optimistic GET review PASS 17.54s, original three final-ID/SHA,
  evidence unchanged, no mutations. Initial 5s helper readiness FAIL retained;
  live wait corrected in a separate immutable helper, vet/build passed.
  Ledger now 4,766,987/5,000,000, no reset; runtimes stopped/JWT discarded.
  Scoped fairness/dynamic policies/purge automation/production remain open.
  See [evidence and limits](docs/TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md).

## 2026-11-17 — explicit recovered startup and real owner cleanup continuation

- Added opt-in completion-cleanup-resume-recovered: exact same policy/admission,
  one separately GET-recovered transaction, no unresolved attempts/foreign
  fence/quarantine. Fresh proof and untouched-only resume complete before
  exposing FUSE; other jobs then use the normal mounted consumer. Default
  unfinished-state refusal remains, no automatic POST retry/recovery.
- Targeted SDK/kernel race/vet 29.739s (kernel 4.17s), full chunkfuse race/vet
  288.511s / 201 named pass / 31 skips passed. Actual CLI without policy/approvals
  refused before SDK, additional race 2.924s.
- Same approved four-ID root: actual startup multi GC + mounted single
  consumer/FD/EROFS PASS 83.44s; independent writer-free original finals IDs/SHA,
  exact owned Trash IDs and cold kernel RO PASS 23.34s. Completed nil-writer
  consumer repeat PASS 16.67s, unchanged durable proof bytes. Two complete GC
  txs/four confirmed attempts; SDK pending/fences=0, no purge. Original ledger
  4,582,966/5,000,000, all 3 runtimes stopped/OOM=false/JWT discarded.
  Earlier failed execute cause remains unknown; full dynamic lifecycle,
  fairness/purge automation and production remain open. See
  docs/TORRENT_COMPLETION_RECOVERED_STARTUP.md.

## 2026-11-17 — owned-worker SIGKILL proof and retained real failure

- Added actual owned worker SIGKILL at applied/unapplied held soft-delete
  response, verified-loopback SDK only. Fresh consumer refuses pending tx;
  separate GET-only recovery never posts, untouched resume and re-adoption
  retain final bytes/foreign trash. Focused race/vet 8.163s; final full chunkfuse
  race/vet 259.953s, 187 named pass/30 skips.
- Added allowlisted worker phase and object-review step/cause diagnostics,
  preserving error chains without raw errors/URLs/paths/secrets. Readiness
  helper now observes same PID longer and stops on explicit worker failure;
  prior failed logs are retained. No retry policy was relaxed.
- User approved the new exact four-source soft-delete scope. Actual live worker
  still FAILED: initial readiness 20.72s, old helper deadline 607.21s, diagnostic
  worker stop 70.86s. No deletion attempts/owned receipts; prepared tx retained.
  Independent nil-writer source ID/size/SHA audit PASS 16.51s; separate GET-only
  recovery PASS 15.33s leaves phase=recovered/attempts=0/fence retained. Original
  ledger 2,814,550/5,000,000; all runtimes terminal/stopped/OOM=false/JWT discarded.
  No live acceptance/root-cause claim. See
  docs/TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md.

## 2026-11-17 — opt-in owner-side exact-ID source cleanup

- Added private exact-ID policy/hash plus scoped chunk/live-cleanup mount
  admission. The completion loop consumes durable events in the existing
  namespace owner, reusing GC planner/executor without a second owner or
  recursive admission lock. Event/policy/GC intent precedes pruning/POST;
  complete manual GC/purge history is adopted without replay.
- Unknown deletes stop the consumer and freeze namespace mutations while
  retaining the queue snapshot/fence for separate unmounted recovery. Purge
  automation is absent. This first mode holds global mutation admission
  during review/GC; fairness and dynamic-ID policies are not accepted.
- Focused GC race/vet 13.493s, cleanup 27.014s, strengthened restart 15.934s;
  full chunkfuse race/vet 256.001s (183 named pass/26 skips) passed, including
  mounted worker/open-FD/EROFS/cold mock proof 4.01s. New real normal stock
  single/multi preparation PASS 134.88s / host 135.05s: four retained sources,
  three verified finals, exact private policy, ledger 1,784,660/5,000,000.
  No real deletion by this worker; separate new-root consent required.
  Runtime terminal/stopped/OOM=false/JWT discarded. See
  docs/TORRENT_COMPLETION_OWNER_CLEANUP.md.

## 2026-11-17 — durable completion-to-cleanup event outbox

- Completion emits immutable queue/job/seal-bound review events before
  archive. RW worker startup repairs completed/history gaps without another
  callback; duplicate delivery retains exact event bytes. Added local-only
  reconcile-cleanup-events and safe status counts; no SDK mutation authority.
- Bound events to 1088 records/4 MiB/16 KiB each; corruption/backpressure retain
  completed proof and stop worker retry storms. Bulk startup accounts capacity
  once; RO mounts do not backfill. Legacy status does not invent queue identity.
- Full chunkfuse race/vet PASS 295.663s (172 named passes/25 skips); additional
  targeted race/vet PASS 7.674s includes actual metadata-only owned SIGKILL,
  byte-cap backpressure and actual legacy CLI. Real current-CLI duplicate
  producer plus verified-TLS SDK metadata audit PASS 10.76s / host 11.19s:
  2 events, 3 original final identities, 4 owned-purge IDs absent, no payload
  or cloud mutation; original ledger unchanged 4,902,294/5,000,000. Runtime
  terminal/stopped/OOM=false/JWT discarded. Automatic cleanup consumer,
  ordinary final layout and production remain open. See
  docs/TORRENT_COMPLETION_CLEANUP_EVENTS.md.

## 2026-11-17 — approved real selective purge, quota and cold final-only proof

- Separate exact four-ID irreversible consent completed through the reviewed
  production CLI in 68.25s: four owned 64-KiB sources confirmed absent, SDK
  completion receipts retained, no pending/replay, quota available +262,144
  bytes / used -262,144. No other destructive scope is authorized by this.
- Writer-free independent original final IDs/SHA/seeds and all-three-file
  cold kernel RO/EROFS audit PASS 25.21s (host 25.62s). Completed production
  GET-only recovery PASS 33.06s, byte-identical tx. Original ledger retained
  at 4,902,294/5,000,000 without reset; all 3 runtimes terminal/stopped/OOM=false,
  tmpfs JWT discarded. No full-file scan fits remaining 97,706 bytes.
- Added five actual owned-child SIGKILL cuts on verified loopback SDK HTTPS:
  queue intent, unapplied/applied held response, SDK completion and queue
  complete. Fresh GET-only recovery never replays; untouched-only resume
  preserves foreign trash/finals. Crash race 24.48s / all-purge 65.095s and vet
  PASS. Initial harness mode/body-drain failures retained; production code
  unchanged. Pending-purge kernel RO guard PASS 4.28s; final full chunkfuse
  race/vet PASS 289.602s. See
  docs/TORRENT_COMPLETION_REAL_PURGE.md. Automatic cleanup/layout, real purge
  crash, large/endurance and production acceptance remain open.

## 2026-11-17 — reviewed whole-list completed-torrent purge actions

- Added unmounted plan/execute/recover/resume-completion-purge: exact retained
  owned IDs, private plan SHA, fresh uncached final/dependency review and
  persisted metadata/queue/history checks. Separate irreversible consent is
  required; GET-only roles have no writer. Durable queue intents/PurgeProtocol
  fence, SDK reconciliation and untouched-only resume retain unknown outcomes.
- Full root/chunkfuse/rclone race/vet passed; chunkfuse 237.263s, 154 named
  tests/subtests passed / 23 skips. Focused SDK HTTPS fault-state race passed
  30.753s. Fault states do not claim actual purge process-crash acceptance.
- Actual production GET-only planner exited 0 in 34.09s: four previously
  approved soft-deleted sources/262,144 bytes, three verified finals/184,021
  bytes, exact identity set unchanged. Ledger 3,982,189/5,000,000, no reset.
  Runtime terminal/stopped/OOM=false, tmpfs JWT discarded. No real permanent
  POST or quota reclamation; automatic cleanup remains open. See
  docs/TORRENT_COMPLETION_PURGE_ACTIONS.md.

## 2026-11-17 — durable single-ID owned purge SDK reconciliation

- PurgeTrashedOwned now persists exclusive attempted and observed-absent
  receipts around its one POST, rechecks active/trash identity and retires
  only its own pending marker after durable completion. New client-only
  InspectOwnedTrashPurge and RecoverOwnedTrashPurge use GET/local evidence;
  recovery commits locally, never resends POST or clears foreign quarantine.
- Fixed stale preflight across two owners after the winner retired its
  pending marker: immutable attempt creation must be exclusive. Red 0.055s
  → focused race PASS 1.207s; original missing-completion red 0.048s.
  Full root race/vet PASS (SDK 8.880s, ChunkFS 25.950s), chunkfuse 190.076s /
  144 pass / 23 skips, native rclone race/vet passed. Fault-state mocks are
  not real process-crash/permanent-delete acceptance.
- Real SDK inspector observation: four owned 64-KiB trash entries, 8 GETs,
  verified TLS, readonly original evidence unchanged; no writer, payload
  download, recovery commit or permanent POST. User pause interrupted tool
  output; retained completed observation validated without claiming an
  undelivered test exit/duration. Runtime terminal/stopped/OOM=false, JWT
  discarded. Whole-list purge CLI/fresh final review/scoped irreversible
  consent remain open. See docs/TORRENT_OWNED_PURGE_SDK_RECOVERY.md.

## 2026-11-17 — approved real source GC and independent final-only reads

- Under explicit four-ID soft-delete consent, actual production CLI completed
  multifile then single-file GC (two 64-KiB sources each). Refreshed second
  plan in 40.73s, preserving every approved source/final identity; execution
  47.33s. Two durable complete txs/four confirmed keys, no delete retry/purge.
- New writer-free verifier checked owned trash IDs/receipts, unchanged final
  IDs/SHA against originals, zero source refs and cold kernel RO/EROFS for
  all three finals/184,021 bytes: PASS 31.09s. Initial cold bootstrap hang
  preserved via SIGQUIT/own exact RO mount detach, then helper termination.
  Early test logger initialization preceded the successful same-fixture GET
  audit; no production bootstrap fix is claimed.
- Both actual completed-recovery CLIs passed writer-free in 56.89s. Original
  ledger retained through all audits at 3,798,168/5,000,000; no quota reclaimed.
  No permanent purge. Automatic GC/layout, purge reconciliation, real crash
  matrix and production remain open. See docs/TORRENT_COMPLETION_REAL_REVIEWED_GC.md.

## 2026-11-17 — normal stock-client cleanup fixture and private plans

- Added normal-transport single/multifile stock Transmission GC preparation,
  reusing existing kernel/automatic-final/FD/cold acceptance with a lower
  5-MB policy and GET-only profile/quota/upload-route checks before root
  creation. Actual live planner CLIs run after the original ledger closes;
  raw evidence stays unchanged. Worker failures now use the existing safe
  status/stage/cause formatter, without changing retry/quarantine policy.
- Offline focused race PASS 9.413s package; full chunkfuse race/vet PASS
  171.312s, 144 pass/22 gated skips. Real normal preparation PASS 131.69s:
  three verified ordinary finals/184,021 bytes, four retained 64-KiB sources,
  two private plans, SDK pending=0, cold remount, observed quota +446,165.
  Ledger 1,338,495→1,784,660/5,000,000, full runtime peak 35,901,440 bytes.
- Exact runtime stopped after terminal helpers/clients, tmpfs JWT discarded;
  private plans/evidence retained, no delete/purge. Separate scoped consent
  is still required; second-job plan must be refreshed and match the exact
  approved object set after first cleanup. See
  docs/TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md.

## 2026-11-17 — source snapshots retain GC dependencies and ownership

- External OpenStream pins now block GC/recovery before pruning; concurrent
  stream Close waits for an in-flight Read. Volume.Close defers kernel-lock
  release until the last stream closes, preserving old source generations
  across owner shutdown. Callers must close streams and keep the store alive.
- Behavioral red regression FAIL 0.305s; final targeted race PASS 1.540s with
  overwrite/retired sources, two readers, owner reopen and held-GET Close.
  Full root race/vet PASS (ChunkFS 24.318s, SDK 8.573s); dependent chunkfuse
  race/vet PASS 153.174s, 143 pass/20 skips, actual kernel/stock-client tests.
- Real GET-only independent-copy snapshot/owner-close/lock/whole-SHA PASS
  11.94s: 32,771 bytes, one 64-KiB GET, copy ledger 163,843→229,379/5,000,000,
  original readonly and raw evidence unchanged. Writer absent, no cloud
  mutation/recovery/GC; peak 19,668,992 bytes, runtime stopped after terminal
  helper. Automatic cleanup and real destructive gates remain open. See
  docs/TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md.

## 2026-11-17 — explicit reviewed completed-torrent source cleanup

- Added unmounted execute/recover/resume-completion-gc with exact private
  plan SHA, fresh whole-plan review, expected provider ID/size, durable
  per-key intents, owned pre-delete receipts and GET-only trash-ID proof.
  Recovery has no SDK writer; resume sends only untouched operations.
  Uncertain POSTs are not replayed; completed repeats verify final bytes.
- Queue GCProtocol=1 rejects old strict decoders; mount and producer CLI
  upgrade together. Durable fence blocks RW/queue changes until completion,
  permits RO final reads and survives a missing active marker through tx
  evidence. Retained receipts are bounded to 64 / 64 MiB; no evidence purge.
- Full root race/vet PASS (ChunkFS 26.273s, SDK 8.428s), chunkfuse race/vet
  157.391s / 141 pass / 17 skips, then final focused executor race 7.488s
  including actual CLI consent, verified-CA SDK lost-response recovery and
  owned-process offline unlink/SIGKILL. Native rclone regression race/vet
  passed. These are offline proofs, not real destructive acceptance.
- Real preparation failed at quota GET before cloud root creation (46.70s).
  Separate writer-free GET audit verified profile/quota and root HTTP 404,
  zero journal files/no tree on the retained readonly volume. New independent
  5-MB-policy preparation FAIL 206.45s before final-response boundary; sealed
  source and uncertain final retained. Separate readonly-volume final audit
  FAIL 5.64s on metadata HTTP 404 with unchanged SDK marker; no POST replay,
  deletion or purge. See docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md.

## 2026-11-17 — observation-only completed-torrent GC planning

- Added plan-completion-gc for unmounted, original-queue-bound completed
  torrents, without mutation approvals or an SDK writer. Detached reference
  snapshots include retired and live/tombstoned dependencies. Uncached final/
  source size/SHA and positive provider ID observations, metadata recheck,
  duplicated identities, stale queue/identity and quarantine guards precede
  exclusive private plan publication. No executor consumes the plan.
- Added early review-only admission: existing private manifests, no pending
  source recovery/recreation, 1024 volumes, 16 MiB total manifest metadata,
  4096 refs, 128 selected files and 4-MiB output. Shared metadata-op/network/
  transfer budgets remain; normal mounts/rclone behavior is unchanged.
- Rebuilt absent local test image from public Ubuntu 24.04 / Go 1.26.10 /
  FUSE3 / stock Transmission inputs; evidence/cache volumes retained. Fixed
  shell regex quoting and explicitly private test output fixture. Full root
  race/vet passed (ChunkFS 27.089s; SDK 9.116s). Final chunkfuse race/vet
  155.900s, 131 passed / 16 gated skips, including actual offline stock
  automatic completion, pending sealed-fsync progress and client crash/resume.
- Real actual-CLI GET-only canary PASS 57.31s on an independent local copy:
  two plans, two 64-KiB sources and 81,928 final bytes independently verified;
  raw namespace/manifests/queue/journal unchanged. Current bounded CLI fresh
  review PASS 51.05s on the same copy, every field except time matching.
  Audit ledger 557,072→770,072→983,072/5,000,000 without reset; original ledger
  unchanged. Runtime peaks 32,714,752 and 17,612,800 bytes under 2 CPU/2 GiB,
  OOM=false. Terminal processes/idle inventories verified before exact stops
  discarded tmpfs JWT. Sources/finals/private plans retained; no cloud write,
  deletion, purge or expanded tier. P0-03 execution/receipts and destructive
  approval remain open. See docs/TORRENT_COMPLETION_GC_PLAN_ACCEPTANCE.md.

## 2026-11-17 — pending sealed fsync no longer stops another torrent

- namespace.Sync releases global admission for a durably clean sealed
  Volume, retaining its own final/poison/closed/cancellation checks. Unsealed
  fsync remains exclusive. Red regression PASS after fix (1.540s package;
  before fix FAIL 2.517s); kernel stock clients also prove pending sealed
  fsync alongside B download/fsync/cloud read and both final/cold results.
- Initial strengthened offline harness stalled in pre-exec/fuse_flush.
  Corrected client launch/webseed gating without bypassing the fsync check.
  Preserved stacks; exact own-connection abort after owner SIGQUIT released
  all tasks. The older wrong-root mock residual was similarly cleaned.
  Both containers removed; no other service, daemon restart or real API.
- Final full chunkfuse race/vet PASS 148.368s: 110 passed/15 gated skips,
  including explicit stock Transmission crash/recheck/resume. Corrected
  focused kernel test PASS 8.295s package; current immutable artifacts built.
- Strengthened real-provider PASS 422.75s with verified TLS: B cloud progress
  in 89,489ms while A response and descriptor fsync remain pending, then
  both automatic finals/EROFS/cold bytes. SDK pending=0, two sources retained,
  quota +213,000 bytes, ledger 557,072/5,000,000 plus independent 147,464 GET
  bytes, cgroup peak 34,377,728 bytes at 2 CPU/2 GiB. Idle runtime naturally
  exited 0/OOM=false and discarded JWT; credential-free network-none RO-volume
  audit independently confirmed both complete jobs/seals/retained blocks.
- P0-03 read-only GC planning is next; destructive/expanded live gates,
  scale/endurance and full v1 remain open. See
  docs/TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md.

## 2026-11-17 — unrelated torrent progress during final publication

- Completion now releases global mutation admission only after original
  verification and both durable seal commits. Stage scans omit validated
  clean sealed sources instead of waiting on their HTTP-held Volume mutex.
  Dirty/pending seals fail admission and cold open before accounting/recovery.
- Added red/green verification/seal/progress tests and actual two-stock-client
  SDK HTTPS/kernel acceptance. Missing offline CLI now builds current source
  instead of silently skipping; live still requires an immutable artifact.
  Duplicate-event checks safely read active or archived full proofs.
- Full chunkfuse race/vet PASS 120.326s, 109 passed/16 gated skips; both exact
  completion stock tests ran. No-CLI-override test PASS 10.084s package;
  explicit offline Transmission SIGKILL/recheck/resume PASS 29.219s package.
  Prior history/binding broad suite descriptions are clarified accordingly.
- Real verified-TLS two-client acceptance PASS 446.24s: B downloaded,
  fsynced and independently cloud-read while A's final response was held
  (75,482ms), then both automatic finals/EROFS/cold bytes passed. SDK pending
  zero; two source blocks retained. Quota +213,000 bytes matches both sources
  and finals; ledger 557,072/5,000,000, independent GETs 147,464 bytes, cgroup
  peak 34,725,888 bytes under 2 CPU/2 GiB, OOM=false. Terminal clients/owner
  and mount absence checked before idle stop discarded tmpfs JWT.
- An initial wrong-root mock failed before the boundary; Docker retained its
  isolated network-none stale entry and refused stop/removal with missing
  exit-event errors. No real credentials/data or daemon restart. Sealed-FD
  fsync/global admission, wider fairness/endurance, GC/purge and full v1 remain
  open. See docs/TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md.

## 2026-10-30 — pre-v1 read-only candidate

- Expanded existing Go SDK: paginated listing, parent-based lookup, stream
  downloads, guarded Range resume, typed HTTP errors, bounded GET retry,
  cancellation and 401 token-source refresh hook.
- Added AuthManager with five-day pre-expiry trigger, atomically swapped
  token store, concurrency control and action_required fallback.
- Added private overlay mTLS auth-agent and remote JWT pull CLI.
- Added a native rclone fs.Fs/fs.Object backend with explicitly disabled
  writes; custom rclone build targets rclone v1.75.2 and Go 1.26.
- Added mocked SDK tests, auth manager tests, docs, sample systemd units and CI.

### Not implemented / blocked

- Interactive Sber ID chromedp bootstrap and unattended local/remote login.
- Write API payload contracts: upload sessions, mkdir, rename, move, delete.
- Live SberDisk rclone lsf/copy/mount/Range verification and FUSE smoke test.
- Public repository module path (starter uses example.com/go-sberdisk).
- Formal release v1 acceptance criteria.

## 2026-10-30 — dynamic rclone module integration test

- Added the Ubuntu 24.04 container build/test harness.
- Built a rclone v1.75.2 host WITHOUT linking the SberDisk backend;
  compiled the Go backend as a separate dynamically loaded .so module.
- Verified plugin absent without `RCLONE_PLUGIN_PATH` and present with it.
- Verified `lsf`, `copy`, FUSE `mount` and read-only enforcement
  through a local HTTPS test double, not the live cloud.
- Captured the Ubuntu-matched rclone host and plugin in `dist/rclone-ubuntu24.04`.

## Native rclone plugin release hardening

- Fixed live SberDisk signed downloads through the pinned download host.
- Verified real FUSE reads at offsets zero and four MiB.
- Added signed URL refresh-on-401/403, with single retry and file ID checks.
- Created immutable plugin upgrade and read-only remount helpers.
- Added CI validation for a separately loaded Go plugin.
- Created local Git history and ignored secrets/binaries.

## Browser SSO source and long-running mount improvements

- Promoted verified v5 native Go plugin with controlled unmount, immutable
  deployment and read-only remount; live FUSE reads passed after promotion.
- Verified complete 5,307,106-byte file read via the real FUSE mount.
- Implemented experimental chromedp browser-login/browser-renew with a
  dedicated Chrome/Edge profile and normal Sber ID flow.
- Browser retrieves only the scoped SberDisk Authorization cookie and checks
  GET /profile before saving the JWT; MFA is never bypassed.
- Added trusted-Windows-PC bootstrap, headless renewal, protected JWT sync
  and read-only recovery scripts; offline checks passed.
- Updated systemd template to use a separate native Go .so plugin with
  Type=simple instead of a standalone embedded-rclone binary.
- Actual attended Sber ID login and unattended token refresh not yet
  verified; writes remain disabled.

## v6 native plugin and operational smoke checks

- Promoted v6 into the clean Ubuntu container with immutable deployment.
- Revalidated real SberDisk FUSE mount, 4 KiB start read, 4 MiB random
  offset read, and full 5,307,106-byte read without storing contents.
- Implemented non-destructive rclone health probe and systemd service/timer
  templates for future VPS monitoring.
- Improved relative path validation, preserving filenames with `..`
  inside a segment while blocking parent-directory traversal.

## Browser renewal correction

- Browser renewal now begins at the official SberDisk auth/login page.
- Removes only the scoped SberDisk Authorization cookie from a dedicated
  Chrome profile while preserving all Sber ID SSO cookies.
- Does not accept an old JWT as proof of renewal; validates the new
  token against the server before atomic replacement.
- Adds a bounded, DOM-validated attempt to activate only SberDisk's
  visible Sber ID sign-in button; MFA/OTP/identity confirmation remain manual.
- Headless auth returns action_required when only an old token survives
  an unsuccessful refresh, rather than falsely reporting success.

## Playwright-equivalent known-account button handling

- The headless Go/chromedp renewal now locates exactly one HTTPS
  id.sber.ru or online.sberbank.ru browser tab.
- It clicks a unique visible Continue/Yes control ONLY if the page
  explicitly describes a recognised-account confirmation, with two
  bounded attempts and a cooldown. Other confirmations and MFA remain
  manual.
- Added strict host/target-selection tests and a ForceRenew switch
  to exercise the site flow even when the current JWT has not expired.
- Live Sber ID browser automation remains unverified until first
  attended login in the separate Chrome profile.

## Fix nested PowerShell switch arguments

- Correct `renew-and-sync.ps1` to use named hashtable splatting, not
  positional array splatting for `-Renew`, `-Force` and TLS options.
- Add `-CheckOnly` dry-run proving browser-renew is selected without
  launching Chrome or reading any token; verified on Windows PowerShell.
- Reject unexpected positional arguments and provide safe SSO button
  click diagnostics without exposing credentials.
- Stage a versioned Windows helper binary to avoid replacing a still
  running executable.

## 2-vCPU/2-GiB Docker FUSE load acceptance (real cloud, read-only)

- Enforced cgroup v2 limits: CPU 200000/100000, RAM 2,147,483,648
  bytes, swap=0; load-tested real FUSE with 1/2/4/8 parallel readers.
- 96/96 reads succeeded (~212.5 MiB), including random offsets,
  whole-file reads and 1280-MiB synthetic RAM pressure.
- No cgroup OOM, no CPU throttling; 2–4 readers did better than 8
  in the measured scenarios; transient cloud speed is a constraint.
- Second tuned read-only FUSE mount lowered RX bytes on a bounded
  12-MiB random-read workload from ~159.5 MB to ~66.8 MB, but was
  somewhat slower. The extra mount has been removed.
- Added a reproducible bounded Go load generator, sanitized JSONL
  measurements, and a detailed performance report.
- Added fail-closed write-method coverage, explicitly gating VPS
  migration on successful Docker RW integration first.
- Docker Engine did not remove limits when requested with zero; the
  live container deliberately remains at 2 vCPU/2 GiB, unchanged
  primary read-only FUSE and JWT in tmpfs.

## 2026-10-31 — isolated write-path FUSE validation

- Recorded confirmed SberDisk POST routes and success statuses
  without inventing JSON payload contracts or enabling cloud writes.
- Built offline-only `sberdisk_mockrw` backend in its own separate
  dynamically loaded Go plugin; no SberDisk backend is linked in it.
- Docker Ubuntu with --network none, 2 vCPU, 2 GiB RAM, swap=0:
  actual RW FUSE create/read/rename/overwrite/remove/rmdir tests,
  32 MiB file, 4 concurrent 8 MiB files, persistence/cleanup passed.
- Verified 8 MiB binary survived FUSE unmount and remount intact;
  no OOM or network access and no real JWT in test container.
- Added SDK mutation endpoint/status metadata and strict route tests.
- Added offline HAR write-schema redactor with privacy regression tests.
- Production SberDisk backend stays read-only until body/response
  schema and real isolated Docker RW tests are completed. VPS unchanged.

## 31.10.2026 — HTTP mutation schemas from additional HAR

- Confirmed JSON field types for rename, move, copy, delete.
- Added Go request builders and local HTTP fixture integration tests.
- Production SberDisk remains read-only; create and upload are pending.

## 31 October 2026 — SberDisk sandbox cloud FUSE RW

- Analyzed HAR with actual folder/create, upload session,
  multipart binary upload (upload.sberdisk.ru), and download.
- Implemented validated SDK protocol builders and streaming multipart,
  exact-session correlation, custom upload response header timeout.
- Introduced explicit `SandboxWriter`, refusing to operate outside
  uniquely prefixed root-level test namespace; overwrites fail closed.
- Built separately registered `sberdisk_rw_test` rclone Go plugin
  and isolated cloud smoke command with explicit write approval.
- Real Docker tests (2 CPU, 2 GiB RAM, 0 swap) passed create,
  upload/download integrity, delete, parallel 2x4 MiB file tests,
  and a 32 MiB file. Independent process readback successful.
- Updated HAR redactor to distinguish apigw host from separate
  upload host; original HAR and credentials not stored.
- Main production v6 read-only mount unchanged; TLS chain failures,
  write-conflict handling and interrupted/resumable upload still block VPS.

- Staged sandbox RW plugin v3 separately; added a dedicated longer
  upload response-header timeout and repeated an independent cloud
  FUSE write/readback/delete smoke test successfully after remount.

## 2026-10-31 — large HAR upload replay, multipart length hardening

- Analyzed real browser upload of 469,287,776 bytes: one multipart
  POST (Content-Length 469,288,069), browser request id=2;
  no observed chunked/resumable multipart protocol.
- SDK sandbox writer now sends a known multipart Content-Length,
  computed using a counting-only header/boundary serializer;
  file bytes are still streamed via io.Pipe.
- Upload client correlation IDs increment atomically rather
  than being fixed at 1. Added race tests for the id=2 case
  and exact HTTP Content-Length without chunked encoding.
- Built separate experimental rclone plugin v4 and repeated
  Docker RW FUSE test on the same 469,287,776-byte file at
  2 CPU / 2 GiB, swap=0.
- Local FUSE copy succeeded but file did not appear in independent
  cloud listing within ~594s: **large FUSE test NOT PASSED**.
- Direct SDK v4 16-KiB cloud upload/download/verify/delete PASSED.
- Experimental v4 mount was unmounted after failure.
  Production v6 read-only mount remains active.
- See docs/HAR_447MB_RW_V4.md for measured behavior, isolated
  test folder names, caveats and pending cleanup.

## 2026-10-31 — 447.55 MiB upload failure diagnosis

- Resumed the cached 469,287,776-byte test file with VFS cache
  increased from 256 MiB to 2 GiB and isolated INFO-level logs.
- Identified the blocking server response: upload session `filePath`
  has the same parent but a different basename, 4 characters longer.
  This is consistent with an autoRename collision after earlier
  incomplete sessions; the code still refuses to misplace the file.
- Added privacy-safe, field-by-field upload session diagnostics and
  a regression test that rejects server-side auto-renaming before
  any multipart bytes are sent.
- Added `copyto` and `deletefile` to experimental rclone host.
- Direct 4-MiB cloud upload, independent readback, byte comparison
  and deletion passed with a fresh filename.
- Direct 447.55-MiB upload started but measured ~345 KiB/s early
  and fell to ~29 KiB/s; deliberately terminated without claiming
  success. Docker memory ~542 MiB, no OOM. No VPS deployment.
- Detailed report: `docs/RW_447MB_DIAGNOSTICS_20261031.md`.

## 2026-10-31 — one-shot 64 MiB FUSE RW over mobile connection

- Honored maximum 100 MB per test file.
- Avoided replay of cached 447.55 MiB historical upload by using
  a separate experimental VFS cache directory.
- One 64 MiB random fixture successfully written through FUSE,
  observed in cloud independently, downloaded and byte-compared.
- Verified removal of temporary file and folder, exit 0;
  total upload/readback/cleanup cycle 285 seconds, OOM=0.
- Unmounted experimental RW; production RO passed health check.
- Added explicit opt-in guards to historical >100 MB scripts.
- Further large tests deferred until mobile-data constraints end.

## 2026-10-31 — mobile-safe strict-name RW sandbox plugin v8

- Experimental `SandboxWriter.Upload` now enforces a 100,000,000
  byte size cap **before** any network request.
- Requested upload-session `autoRename=false` for exact FUSE
  filename semantics. Cloud API accepted this for a 16 KiB
  direct SDK smoke: upload/download SHA-256/delete PASS.
- Separate real rclone FUSE v8 smoke with a 1 MiB binary:
  independent cloud readback and byte comparison, cleanup PASS.
- A 409 conflict produces no multipart POST or blind retry.
- Test corpus includes early cap validation, strict request JSON
  and fail-closed validation of server-side renames.
- Main production RO plugin unchanged; experimental mount
  unmounted after validation. OOM=0. No VPS deployment.
- See `docs/STRICT_NAME_RW_V8_ACCEPTANCE_20261031.md`.

## 2026-10-31 — concurrent and interrupted sandbox uploads (offline)

- Protected in-flight upload paths within one `SandboxWriter`
  by a mutex-guarded map, rejecting duplicate same-name uploads
  before listing or creating a second session; deferred unlock
  on every normal/error return.
- Added localhost-only reliability tests for concurrent upload
  races, cancellation during streaming, 503 after multipart,
  truncated source, pre-cancelled context, and existing-file
  overwrite denial without reading source bytes.
- A tenfold `-race` run exposed a mock-server teardown hang;
  fixed its cancellation wait and verified a successful repeat.
- No cloud upload, user data, or VPS use in this round.
- See `docs/RW_UPLOAD_FAILURE_SAFETY_20261031.md`.

## 2026-10-31 — experimental RW v10: unknown upload outcome quarantine

- Added in-memory quarantine for cloud paths after ambiguous
  upload session creation or failure after session acceptance.
- A repeated upload to a quarantined path is rejected before
  any network call. Only manually chosen new paths can proceed.
- New read-only `InspectUncertainUpload` distinguishes absent,
  matching-size and mismatched cloud metadata but **never**
  clears quarantine or claims checksum verification.
- Preserved HTTP status and cancellation errors with error
  wrapping; sanitized sensitive session URLs on transport errors.
- Tested TCP response loss at both session creation and
  multipart stages, HTTP 503, cancellation and 10x race stress.
- All tests localhost-only. Production RO unaffected; no VPS.
- See `docs/RW_UNCERTAIN_UPLOAD_QUARANTINE_V10.md`.

## 2026-10-31 — v11 durable experimental upload journal

- Legacy SDK `NewSandboxWriter.Upload` now fails closed unless a
  durable journal was configured (offline mock tests excepted).
- Added opt-in SDK `NewSandboxWriterWithJournal`: durable, fsynced,
  O_EXCL write-ahead hashed-path reservations before session creation.
- Experimental rclone `sberdisk_rw_test` now requires `journal_dir`;
  isolated smoke-test CLI requires `-journal-dir`.
- Restarted/new writer instances cannot retry pending same-path uploads
  when all use the same persistent private journal directory.
- Read-only reconciliation recognizes persistent pending markers;
  deletion of an uncertain file or a folder with pending uploads denied.
- Only verified completed upload or definitive session 409 releases
  the marker; 408/429/5xx and interrupted network remain quarantined.
- Added offline tests for 503, restart, crash-before-POST, conflict,
  successful upload, cross-instance concurrency, invalid permissions
  and folder-delete guard. No cloud tests or production mount changes.
- Still **NOT** an exactly-once upload guarantee; no resumable
  sessions or safe overwrite semantics. Documentation:
  `docs/RW_DURABLE_UPLOAD_JOURNAL_V11.md`.

## 2026-10-31 — v12 read-only upload recovery

- Extended fsynced write-ahead markers with size, UTC timestamp and
  optional source SHA-256, never storing raw cloud paths or secrets.
- Added atomic checksum persistence after the complete streaming source
  was consumed; preserved old v11 markers and fail-closed corrupt files.
- Added read-only bounded cloud readback verification by exact size
  and SHA-256, with explicit statuses for mismatches and missing digest.
- Added `sberdisk-rwinspect` offline journal inventory and opt-in
  cloud GET verification (default 4 MiB maximum downloaded).
- Verified HTTP 503 / restart / no repeated POST, corrupted journal,
  legacy markers, changed or truncated cloud bytes with local mock.
- No automatic retry, session cancellation, marker clearing or
  overwrites. No cloud writes or VPS deployment in v12.

## 2026-10-31 — experimental RW v13 (offline crash and recovery)

- Added a genuine subprocess/SIGKILL fault test while a local mock
  withholds the session-creation HTTP response for a 1 MiB upload.
- Verified preserved journal, no second GET/POST on new SDK instance,
  and read-only reconciliation that never clears quarantine.
- Added post-download object identity/revision revalidation to the
  bounded, read-only recovery SHA-256 workflow.
- Added deterministic tests of changed ID, changed revision, missing
  object and stable contents; expanded race and vet regression tests.
- Built a separate pinned rclone host and RW plugin; staged in the
  Docker live test container and ran **read-only lsf only**.
- An attempted RW FUSE mount was blocked by the execution environment.
  No new v13 cloud writes, session expiry experiments or deletions.
- Production read-only mount unchanged; no VPS modifications.

## 2026-10-31 — experimental RW v14 (persistent-storage gate)

- Refuse starting the experimental Linux RW backend on overlayfs,
  tmpfs, or ramfs journal storage before any cloud lookup.
- Add offline-only `sberdisk-rwpreflight` to inspect journal/VFS
  cache storage, privacy, overlap, and pending markers.
- Add Linux race tests for storage types, symlinks, permissions,
  overlapping paths and fail-closed backend initialization.
- Successfully run local preflight against a Docker-backed volume.
- All Go test/vet regression checks passed. No cloud write, FUSE
  remount, production mount change, or VPS deployment.

## 2026-10-31 — experimental RW v15 (container recreation)

- Added offline-gated two-phase SDK test persisting upload journal
  reservations and 1 MiB VFS-cache placeholder across two separate
  Docker containers sharing named volumes.
- Added fail-closed test of another SDK instance after container
  deletion/recreation: no extra HTTP GET/POST and intact quarantine.
- Added reproducible Windows PowerShell Docker acceptance script;
  network disabled, 2 vCPU/2 GiB and no SberDisk credentials.
- Ran a third container with read-only preflight on retained volumes:
  observed exactly one pending marker.
- Clarified preflight JSON names to describe filesystem allowance,
  not to claim guaranteed host power-loss durability.
- No live cloud write, real FUSE writeback replay, VPS modification
  or read-only production mount change.

## 2026-10-31 — experimental RW v16 (real rclone VFS cache replay offline)

- Added actual rclone v1.75.2 VFS cached-writeback acceptance
  using its `vfs` package and `CacheModeWrites`, not inert placeholders.
- Prepare container writes 1 MiB through VFS handle, checks it is not
  yet in the mock backend, and exits without `VFS.Shutdown()`.
- New Docker container reuses the real rclone disk cache volume,
  automatically replays the queued file into the isolated mock
  backing store and verifies exact size and SHA-256 independently.
- Added a no-network PowerShell Docker script with unique named
  volumes, 2-vCPU/2-GiB limits and explicit offline gates.
- No FUSE kernel mount, cloud POST, JWT, production RO mount change
  or VPS deployment. SDK journal + actual VFS replay integrated
  with one mock SberDisk API remains to be validated.

## 2026-10-31 — experimental RW v17 (integrated offline VFS + SDK quarantine)

- Integrated native rclone VFS disk-cache recovery with the actual
  experimental backendrw.Fs.Put and SDK SandboxWriter.Upload.
- Exercised both HTTP 503 and TCP disconnect after first session POST
  on a loopback-only mock; original session POST count=1 per run.
- Removed and recreated containers sharing separate durable journal,
  VFS-cache and mock volumes; VFS automatically retried at least
  three times after restart, but SDK prevented all new GET/POST.
- Isolated all mock-only endpoint injection behind
  `sberdisk_offline_lab` build tag and explicit runtime gates.
- Added fail-closed tests for forbidden external endpoint URLs and
  missing journal directory. Production read-only backend untouched.
- No real SberDisk traffic, no kernel FUSE mount, no VPS changes.

## 2026-10-31 — experimental RW v18 (actual Linux kernel FUSE failure acceptance)

- Added a build-tag-only local HTTP mock backend and a dedicated
  rclone Linux FUSE executable using actual `backendrw.Fs.Put`
  and SDK pending upload journals, with no cloud credentials.
- Ran separate fresh Docker FUSE mount/write/crash/recreate scenarios
  for HTTP 503 and dropped session-creation TCP response.
- With 5s VFS writeback delay, recovered 1 MiB cache bytes and
  two additional blocked SDK uploads, with exactly one original
  session POST and no new GET/POST/multipart after restart.
- Found a real limitation with `--vfs-write-back=0s`:
  `failed to reload item` during recovery. Preserve this finding;
  immediate writeback mode does NOT pass v18 acceptance.
- All test containers had `--network none`; no SberDisk writes,
  changes to production read-only mount, or VPS deployment.

## 2026-10-31 — experimental RW v19 (read-only candidate reconciliation)

- Added bounded SHA-256 evidence comparison between a local rclone
  VFS cache candidate and read-only remote GET/download response.
  No automatic journal marker release, POST, retry or mutation.
- Explicitly distinguishes matching local candidate content from
  proof of the original upload bytes; provenance remains unverified
  when the journal lacks a source checksum.
- Added operator CLI `sberdisk-rwreview` with opt-in cloud reads,
  strict candidate path validation and 4 MiB default readback cap.
- Added offline-only v19 test harness using retained actual v18
  Linux FUSE cache and journal in Docker read-only named volumes.
- Verified remote match, absence, byte mismatch and object revision
  change with zero HTTP POST and byte-identical persistent marker.
- Added SDK fail-closed tests for short/long candidate, journal
  digest conflict, and legacy unknown-size marker.
- Production RO mount/VPS untouched; no live SberDisk writes.

## 2026-10-31 — v20 (fail closed on ambiguous HTTP 409 upload-session response)

- HTTP 409 from upload-session creation no longer releases its
  persistent `.pending` marker; all non-200 responses are
  conservatively classified as uncertain until provider semantics
  are verified.
- Test matrix: 14 HTTP statuses and three new SDK writers per
  status; no duplicate GET/POST after the first response.
- Verified a 2019-dated journal still blocks new sessions in
  2026: age is not upload-session expiration evidence.
- Existing confirmed-success upload completion still releases
  its marker; production read-only backend untouched.

## 2026-10-31 — v21 (read-only quarantine health and Prometheus metrics)

- Added aggregate local journal health inventory: pending entries,
  known queued bytes, legacy v1, missing source hashes, future/old
  timestamps and manual alert status.
- Added `sberdisk-rwhealth` standalone JSON/Prometheus command
  with optional nonzero exit on alert. No tokens or network access.
- Tests fail closed on corrupted marker and verify old/future clock
  conditions; no marker deletion or session-retry features.
- Audited actual retained v22 FUSE 409 journal via read-only Docker
  volume, confirming pendingTotal=1 and bytesKnown=1048576.

## 2026-10-31 — v22 (actual kernel FUSE recovery after ambiguous 409)

- Extended build-tag-gated offline Linux FUSE mock with HTTP 409
  for `POST /upload/multisessions`.
- Repeated the isolated two-container FUSE crash/recreation
  acceptance with a 1 MiB file and 5-second VFS writeback.
- Exactly one original session POST, three SDK Put attempts total;
  all after-restart attempts rejected before HTTP, marker intact.
- Cache SHA-256 verified and dedicated evidence volumes retained.
- Production read-only mount, JWT and VPS untouched.

## 2026-11-01 — v24 (upload-session protocol evidence audit)

- Added a reproducible, read-only auditor of 8 confirmed redacted
  HAR routes and 6 explicitly UNVERIFIED session capabilities.
- Rejects non-redacted input, forged host or guessed session API.
- Distinguished unrelated Sber Business Fintech Files status API
  from consumer SberDisk upload session endpoints.
- No cloud reads or writes; 4 independent auditor tests passed.

## 2026-11-01 — v25 (persistent VFS cache startup guard)

- Experimental RW backend now REQUIRES private persistent
  `vfs_cache_dir`, alongside distinct persistent `journal_dir`.
- Runs full local storage preflight before cloud client construction;
  rejects missing, overlapping, symlinked or ephemeral paths.
- Verifies actual rclone `config.GetCacheDir` matches declared
  `vfs_cache_dir`; prevents accidental use of overlayfs cache.
- Adds regression tests; default production backend unchanged.

## 2026-11-01 — v26 (read-only WebDAV service, staged only)

- Added a dedicated native Go+rclone `sberdisk-ro-webdav`
  binary excluding the experimental RW backend.
- Added Compose/Dockerfile/entrypoint with mandatory htpasswd,
  loopback-only host port, read-only filesystem, minimal capabilities,
  1.5 CPU/1200 MiB limits and secret-excluding Docker build context.
- Real rclone WebDAV tested OFFLINE in network-disabled Docker:
  Basic auth, GET, PROPFIND 207, denied PUT/DELETE.
- No VPS deployment, SberDisk JWT use or cloud mutation.

## 2026-11-01 — v27 (read-only live metadata healthcheck)

- New `sberdisk-rocheck` CLI requires explicit `-read-cloud`
  and absolute token file, uses strict TLS, and sends only profile
  and 1-entry root list GET calls; output is boolean health only.
- Staged RO WebDAV Compose now runs this healthcheck every 5 minutes
  instead of checking only the executable's version.
- No insecure TLS override, mutation endpoint or token logging.
- Local fail-closed CLI tests and build pass. Actual SberDisk
  GET was NOT executed; VPS remains untouched.

## 2026-11-01 — v28 (rootless production image + read-only Compose)

- Built the actual staged WebDAV image using Go rclone and Ubuntu
  24.04 runtime with CA bundle and both compiled Go binaries.
- Changed to UID/GID 65532, read-only rootfs, dropped caps,
  non-writable secret/config bind mounts and local-only port.
- Changed Docker Compose mounts to fail closed on missing files;
  documented required 0640/GID 65532 host secret permissions.
- Validated real image rootless boot, absent-secret failure,
  unauthorised probe failure and exact Compose security settings.
- No credentials, cloud traffic, VPS or live mount changes.

## 2026-11-01 — v29 (production WebDAV acceptance)

- Authenticated GET 200, anonymous GET 401, PROPFIND 207,
  denied PUT/DELETE and unchanged backing file proven in the
  actual production image under --network none and read-only rootfs.
- Test fixtures are read-only mounted; no cloud, no FUSE, no JWT.

## 2026-11-01 — v30 (strict public-only Media Station X demo)

- Added standalone local Go generator for official MSX Start and
  Content JSON and one HTTPS video action.
- Requires explicit public-only approval; rejects SberDisk
  domains, signed URLs, credentials, insecure/cross-origin links,
  mutable or symlinked output and overwrites.
- Example fixtures use .example.test and contain no real media.
- Not a private media streaming gateway.

## 2026-11-01 — v31 (sanitized healthcheck response)

- Restricted healthcheck access to profile/list-only interface.
- Mock tests verify call order and no provider fields or
  sensitive error contents are emitted to the caller.

## 2026-11-01 — v32 (media Range/HEAD acceptance)

- Actual production image passed authenticated HTTP Range GET
  with 206 and exact bytes/Content-Range and HEAD 200.
- Reconfirmed 401/GET/PROPFIND and denied PUT/DELETE.

## 2026-11-01 — v33 (HTTP-level GET-only contract)

- Added loopback HTTP tests of exact profile/root-list read-only
  requests and strict refusal to follow auth-bearing redirects.
- All tests remain offline; production backend unchanged.

## 2026-11-01 — v34/v35 staged RO deployment hardening

- v34 verified a fresh Go compilation with `RUN --network=none`,
  `GOPROXY=off` while retaining a cached public dependency layer.
- v35 added an offline Compose/entrypoint/config hardening audit,
  detecting public ports, missing auth, root/privileged modes,
  writable secrets, missing resource limits and insecure TLS.
- Eleven injected configuration regressions are rejected.
- No production SberDisk API or VPS changes.

## 2026-11-01 — v34 cached dependencies and offline compilation acceptance

- Docker build uses a stable public dependency layer, while every
  new source-only compilation runs with BuildKit `--network=none`
  plus `GOPROXY=off GOSUMDB=off`.
- Genuine recompile with a fresh nonsecret build nonce passed;
  the public `go mod download` layer remained CACHED.
- Existing v28/v29 runtime image checks passed again.

## 2026-11-01 — v35 pinned rootless WebDAV startup configuration gate

- Added a standalone binary that refuses unknown backend config,
  alternate token locations, insecure TLS or duplicate keys.
- Rejects unsafe JWT/htpasswd filesystem permissions, symbolic links,
  non-bcrypt or expensive/weak hashes, and duplicate accounts.
- No JWT bytes, usernames, hashes, paths or API responses logged.
- Actual rootless immutable production image accepted synthetic
  safe config and rejected unsafe config before listener startup.
- All tests offline, no cloud/VPS write or read.

## 2026-11-01 — v36 (offline prebuilt rootless gateway image export)

- Added non-overwriting `docker save` exporter for tested
  linux/amd64 UID/GID 65532 image, with exact SHA-256, checksum
  sidecar and JSON metadata describing revision at export time.
- Image-root contents checked under rootless immutable container
  without network: three RO binaries, CA bundle, no bundled JWT
  or htpasswd. No registry push or VPS transfer is performed.
- Enables shipping prebuilt image to constrained 2 GiB VPS without
  running the Go compiler on the VPS.

## 2026-11-01 — v37 (prebuilt Compose without Go build or image pull)

- Added a complete prebuilt-only Compose template with exact RO
  image tag and `pull_policy: never`; no Go build on small VPS.
- Validated service configuration against hardened build template
  using real Docker Compose JSON rendering and existing v35 gate.
- Ten deliberate insecure mutation cases are rejected by offline
  static test suite. Production RO mount and VPS untouched.

## 2026-11-01 — v38 (full offline Docker/OCI image integrity validation)

- Added standalone Python verifier of exported image outer SHA-256,
  sidecar, metadata, exact tag/arch/non-root user, Docker manifest,
  OCI index and every content-addressed layer/config blob.
- Detects mismatched image ID, truncated tar, dangerous tar entries,
  duplicate entries and broken internal blob digests.
- Tests successfully reject altered checksum and modified OCI blob
  even when an attacker/test recomputes the outer release SHA.
- No cloud, VPS, Docker import or real token use.

## 2026-11-01 — v39/v40 real-image streaming and live RO mount smoke

- v39: tested 8 MiB independent SHA-256 full download, six
  precisely checked 206 byte ranges, eight concurrent seek reads,
  416 past EOF, six denied WebDAV mutations and byte-unchanged
  fixture against the ACTUAL rootless production image.
  Test container had no external network, no cloud credentials.
- v40: existing `go-sberdisk-live` proved `fuse.rclone ro`,
  three bounded root listings without exposing names, zero
  cgroup OOM kills, and RO mount still unchanged afterward.
- No new cloud writes or VPS deployment. Real MSX Basic auth
  forwarding and future gateway remote connectivity unverified.

## 2026-11-01 — v41 unattended pre-VPS automated release gate

- Single command verifies pinned local Docker image ID matches
  v36 exported image manifest before any other acceptance step.
- Rechecks redacted protocol evidence, fail-closed Compose, pinned
  no-pull Compose, full OCI image blob integrity, real rootless
  8 MiB HTTP streaming, and optionally the existing live RO FUSE.
- All stages passed without a user-supplied token, cloud write
  or VPS deployment. Manual HTTPS/proxy and MSX device testing
  remain out of scope.

## 2026-11-01 — v42 removal of the artificial 100 MB RW ceiling

- Removed 100,000,000-byte upload ceiling from experimental
  SDK Upload, quarantine journal/readback, and optional
  read-only review size checks.
- Preflight now validates exact multipart Content-Length
  overflow before any HTTP or source reads, and reuses the
  same multipart boundary for actual streaming upload.
- Offline HTTP server received 128 MiB of generated data
  in one multipart POST, independently hash-verified with
  no local file or full-size buffer.
- 256 MiB mock upload-session metadata is accepted while
  HTTP 409 quarantine remains mandatory; 8 GiB journal
  metadata round-trips and remains fail-closed.
- CLI readback defaults remain a conservative 4 MiB but
  higher values are configurable. No real large cloud test
  or VPS change.
- Added documented rclone upstream/open-source readiness
  review and outstanding integration requirements.

## 2026-11-01 — v43 experimental rclone rename/copy/move

- Implemented sandbox-only SDK rename via observed
  `POST /files/rename/{id}`; transfer via observed
  `POST /files/copy` and `POST /files/move`.
- Experimental rclone backend now advertises fs.Copier and
  fs.Mover, supporting same-directory rename and same-name
  cross-directory copy/move, while refusing overwrites.
- Retains durable source/destination quarantine on unknown
  mutation outcome; never automatically retries failed POST.
- Offline mock end-to-end rename, copy, move, delete and
  injected HTTP 503 quarantine tests PASS.
- Built and dynamically registered matching Go .so plugin.
- A real-cloud test container was staged without credentials,
  but credential transfer was blocked by the execution security
  boundary; no real SberDisk writes happened in this iteration.
  An explicit manual, isolated live acceptance runner is ready.

## 2026-11-02 — v44 Windows bind credential permission fix

- v43 live cloud test stopped safely at credential preflight:
  Windows-mounted token was not 0600 inside Linux.
- Moved the operator-selected read-only token mount to a
  source path and created an ephemeral 1 MiB Linux tmpfs
  copy with enforced 0600 before any provider request.
- Added a no-network, synthetic-token Windows Docker Desktop
  regression: V44_WINDOWS_BIND_TO_TMPFS_0600_TOKEN_OFFLINE_PASS.
- The old failed-run evidence volumes contain zero files.
  No cloud mutation in the failed run; live v43 cycle still
  requires an explicit operator-approved retry.

## 2026-11-02 — v45 missing rclone commands, safe sandbox resumption

- The latest operator cloud smoke passed real SDK create/upload/SHA256
  readback/delete, then exposed a missing `rclone mkdir` CLI command.
- The custom rclone host now imports the missing `mkdir`, `moveto`
  and `rmdir` registrations. A test and GitHub CI gate now require
  every verb used by the live RW acceptance shell script.
- Added explicit `-ResumeExistingSandbox` that checks an existing
  sandbox is completely empty before plugin-only tests, without
  repeating the SDK cloud upload.
- The old a2 evidence volumes both contain zero files; production
  FUSE remains read-only. Real cloud plugin rename/copy/move still
  require the operator-run a3 acceptance.

## 2026-11-02 — v46 fix rclone sandbox mkdir/rmdir

- Operator a3 verified empty sandbox; rclone mkdir emitted warning and
  mistakenly did nothing; upload failed /files HTTP 422.
- The experimental RW backend now advertises
  `CanHaveEmptyDirectories:true`, resolves `Mkdir(ctx,"")`
  and `Rmdir(ctx,"")` against the actual nested Fs root, and
  forbids deleting the sandbox root.
- SDK `EnsureDirectory` preserves idempotent mkdir and refuses
  out-of-sandbox or implicit sandbox creation.
- Before upload, the live acceptance independently lists both
  new cloud folders and fails if either is absent.
- Added an offline HTTP protocol test to the CI gate; default and
  tagged race tests, vet, plugin build pass.
- No real cloud write was performed in this development step.

## 2026-11-02 — v47 mitigate idempotent GET HTTP/2 header timeouts

- Actual a4 live sandbox plugin test passed real mkdir, 256 KiB
  upload+readback SHA256, same-directory rename+readback.
- The next copyto failed on a read-only `GET /files` metadata
  timeout awaiting HTTP/2 response headers: server copy
  outcome is unverified. No move/delete test was reached.
- SDK metadata GET now retries one timed-out transport GET;
  overall metadata budget is 70 s for two 30 s attempts.
  SDK write POSTs remain strictly no-retry on uncertainty.
- Private GET URLs are stripped from nested net/http error
  wrappers to avoid exposing user folder names in logs.
- a4 durable journal/cache volumes had zero files and the
  RO FUSE showed renamed source only; a4 root is nonempty
  and must not be automatically resumed.
- Offline race, vet, and timeout/privacy tests pass.

## 2026-11-02 — v48 full live experimental rclone RW acceptance PASS

- Operator a5 run against a fresh unique SberDisk sandbox
  completed SDK create/upload/SHA-256/delete and the native
  rclone plugin's complete create/rename/copy/move/delete cycle.
- Random 256 KiB fixture was independently downloaded and
  byte-compared after upload, rename, copy and move.
- Read-only post-run inspection: sandbox root exists but empty;
  both retained a5 journal and cache volumes contain no files.
- Production FUSE remains `ro`. No general-purpose production
  RW readiness is implied. See `docs/RW_V48_LIVE_RCLONE_RW_FULL_PASS.md`.

## 2026-11-02 — v49/v50 isolated kernel-FUSE checks and streaming chunk compaction

- Real kernel FUSE with the strict local mock backend passed
  mkdir, cp of 8 MiB, rename, independent byte compare, rm,
  rmdir and backing-store visibility; NO cloud credentials or
  real provider writes were used in this test.
- Added `pkg/chunkmerge`: verified adjacent part planning,
  bounded-memory Go streaming merger (one source open at a time),
  SHA-256 validation of each input and independent output
  readback via Store.Verify. No automatic original-object deletion.
- Added separate sandbox-only `SberDiskStore` streaming adapter,
  local atomic 0600 JSON manifest and an opt-in CLI
  `cmd/sberdisk-chunkmerge` with plan/compact/final modes.
- Verified 128 MiB local streaming merge, two-pass merge of
  100 chunks, corrupted source rejection, simulated upload
  disconnect retaining all inputs, and manifest restart safety.
- Production FUSE stays read-only. Real cloud >100 MB,
  real RW FUSE and live chunk compaction are NOT yet verified.

## 2026-11-02 — v51 robust chunk compaction, intent journal & HTTP integration

- Added fsynced, exclusive 0600 `<manifest>.pending` before any
  cloud compaction POST. Crash/timeout leaves pending marker and
  blocks re-upload; no source chunk deletion or automatic retry.
- Added `-mode recover-committed` for LOCAL-ONLY cleanup after
  a verified manifest was durably saved but the process ended
  before the intent marker was removed.
- Hardened manifest and intent symlink checks, stale input groups,
  duplicate source IDs, and bounded planner allocations.
- Added one-pass versus two-pass network traffic estimator
  including SHA-256 readback: 80 GiB initial chunks costs
  ~320 GiB direct final or ~560 GiB via 8 aggregates.
- New tagged loopback HTTP integration verifies actual SDK
  session creation, multipart streaming of 3×4 MiB, full
  independent output download, SHA256 and no network secrets.
- Race tests verify immediate upload refusal does not
  deadlock io.Pipe, simulated disconnect keeps original
  chunks, and separate-process restart remains fail-closed.
- Not a real SberDisk cloud acceptance; production FUSE RO.

## 2026-11-02 — v52 read-only verification and crash recovery

- Added ReconcilePending to recover a cloud upload accepted before a
  crash without new cloud writes. Reconstructs SHA256 from independently
  verified source chunks and verifies the output by a separate read.
- Added a writer-less SberDiskStore constructor and new sandbox-only
  CLI `-mode reconcile` with a default 100 MiB traffic guard.
- Failure, cancellation, stale manifest, corrupt or missing output
  preserve the durable .pending barrier and all cloud source objects.
- Added local unit tests and tagged real-SDK loopback HTTP integration
  asserting recovery makes no additional upload/session POST requests.
- This is offline validation ONLY; production FUSE remains read-only.

## 2026-11-02 — v53 single-host concurrency guard and failure tests

- Added stable manifest .guard OS advisory lock (flock on Linux,
  LockFileEx on Windows). Cooperative CLI compact/final operations
  hold the guard across the entire upload and atomic local commit.
- Read-only reconciliation and metadata-only committed recovery
  also serialize on the guard and refuse to operate when busy.
- BeginIntent checks the supplied manifest SHA256 against the
  current disk snapshot before writing its create-only intent.
- Added process-crash/lock-contention, stale-manifest, bounded
  cloud-read budget, and interrupted-source-stream tests.
- Windows native lock tests pass; NTFS ACL validation and full
  Windows write workflow are NOT accepted.
- Fixed HTTP mock lock contention during multi-MiB streamed GET
  responses; three race-instrumented replays of the v51 test passed.
  Offline-only SDK timeout increased from 5 s to 15 s as a safeguard.
- CI cross-compiles the Windows chunkmerge binary and test package.
- No real cloud writes; production remains RO.

## 2026-11-02 — v54 restart-safe verified cloud chunk ingestion

- Added metadata-only `init` and read-only cloud `ingest` CLI modes.
  The latter registers a previously uploaded immutable cloud chunk
  only after independent full-object SHA256 and length verification.
- Added `IngestVerifiedChunk` with v53 OS guard, strict range/ID
  collision rejection, compaction pending barrier, bounded network
  verification and atomic, fsynced, out-of-order manifest updates.
- Added `Manifest.Progress` for sparse local coverage and plan
  output supporting empty jobs and incremental progress.
- Duplicate verified records are idempotent without additional GET;
  OS process exit and restart preserve every committed chunk.
- Tagged SDK loopback integration confirms exactly three independent
  cloud-like downloads and no POST/upload sessions during registration.
- No actual cloud operations were executed; production mount remains RO.

## 2026-11-02 — v55 bounded crash-durable fragment staging

- Added sequential local chunk spool with 64 MiB default per-stage
  capacity and 1 MiB maximum in-memory fragment.
- Prefix SHA256 is rechecked on each append. Data fsync precedes the
  atomic journal update, allowing recovery of uncommitted crash tails.
- Added CLI stage-init, stage-append, stage-status and stage-register.
- Completed chunks are independently validated on the local file and
  existing cloud copy through v54 read-only SDK; never uploaded by this
  adapter. Ambiguous cloud uploads remain quarantined.
- Added crash/restart, corrupt-prefix, bad digest, idempotence, bounds,
  symlink, concurrent guard, and tagged actual-SDK loopback tests.
- No live cloud uploads; production remains read-only.

## 2026-11-02 — v56 out-of-order crash-durable sparse staging

- Added separate fixed-slot sparse staging with independent committed
  local block files, deterministic temporary, fsync/atomic rename,
  OS manifest guard and explicit exact missing block indexes.
- Added `sparse-init`, `sparse-put`, `sparse-status` and
  `sparse-register` CLI modes. Block size 4 KiB..1 MiB;
  64 MiB default per-stage budget, hard 256 MiB ceiling.
- Accepts out-of-order blocks; identical duplicate is idempotent,
  conflicting duplicate is rejected. Complete content must match
  a trusted whole-chunk SHA256 before ready/registration.
- After crash, orphan temp is not counted, and can be discarded
  under the lock on subsequent valid writes.
- v54 read-only SDK registration checks local assembled bytes and
  independently downloads/validates cloud object; no provider POST.
- Added 16 MiB reverse-order spool stress, forced process exit and
  mock-SDK HTTP/no-mutations regression tests.
- Production SberDisk FUSE unchanged and read-only.

## 2026-11-02 — v57 verified streaming reader for random-order chunks

- Added `OpenSparseVerifiedReader` for an existing completed v56
  stage: verifies full local SHA256 before exposing any bytes and
  rehashes all bytes as they are streamed.
- Holds the OS stage guard until Close and reads only one block at a
  time, without writing a second full-size file.
- Fails closed on incomplete stage, context cancellation, changed
  source bytes, premature Close or concurrent staging.
- Added offline-only actual SDK HTTP integration streaming to the
  preexisting journaled SandboxWriter against 127.0.0.1; byte-compare,
  one upload session and independent cloud-like GET/SHA256 passed.
- No live SberDisk uploads and no production FUSE mode changes.

## 2026-11-02 — v58 journaled verified sparse upload bridge

- Added `UploadSparseStage`: holds cooperating manifest/stage locks and
  saves a durable create-only `stage-upload` intent before invoking
  the already journaled SDK SandboxWriter. One upload per invocation.
- The verified streaming stage reader sends exact bytes without
  assembling a second full file on SSD. Successful upload alone does
  not commit metadata: independent remote SHA256 readback is mandatory.
- Added `ReconcileSparseUploadPending`: read-only recovery of cloud
  objects accepted before a timeout or process crash. No duplicate
  POSTs; local pending stays intact on missing/bad cloud results.
- Existing `recover-committed` handles crash after atomic manifest
  commit, while general compaction reconcile rejects stage-upload mode.
- Added explicit CLI `sparse-upload` approval/journal requirements
  and read-only `sparse-reconcile` plus pending warning for empty plan.
- Tested with hard process termination, false response loss over actual
  SDK loopback HTTP, independent GET and full race regression.
- No real SberDisk cloud operations and no production writable mount.

## 2026-11-02 — v59 local dual-journal pipeline diagnostics

- Added `InspectSparsePipelineStatus` combining verified local
  manifest coverage, bounded sparse staging and aggregate SDK
  SandboxWriter quarantine health without network calls.
- New `pipeline-status` CLI requires only private local paths and
  sandbox name: no token, approval flag or provider access.
- Application `.pending` and SDK quarantine are reported separately;
  SDK pending records remain visible even if application intent clears.
- Reports no sensitive cloud path, token, signed URL or session ID.
  Empty local journals never authorize an automatic upload retry.
- Corrupt journal metadata fails closed; OS locks guard cooperative
  manifest and stage reads. New offline unit and Linux CLI tests.
- No production FUSE changes or live SberDisk operations.

## 2026-11-02 — v60 read-only cross-journal quarantine review

- Added `ReviewSparseUploadQuarantine` and CLI `sparse-review`:
  correlate the exact application stage-upload intent with the SDK
  pending marker and independently verify the local stage and cloud
  bytes through a ReadOnlyStore.
- Reports matching, conflicting, missing and digest-unknown SDK
  markers without exposing private paths, credentials or session IDs.
- A contradictory or malformed SDK journal fails closed; no cloud
  GET is performed on conflict or corrupt/incomplete local stage.
- Holds manifest and stage OS guards through independent cloud
  readback and journal rechecks. Never releases quarantine or
  authorizes a retry, even if remote hash matches.
- Added race tests and actual-SDK loopback GET integration proving
  no new upload sessions/POSTs or journal deletion.
- No real cloud traffic, no production FUSE changes.

## 2026-11-02 — v61 conservative stage-space reclamation

- Added `CheckSparsePruneEligible` and opt-in
  `PruneVerifiedSparseStage`, exposed by `sparse-prune-plan`
  (read-only) and `sparse-prune -approve-local-prune`.
- Refuses local block deletion unless a complete stage exactly matches
  a verified level-zero part in the durable manifest, both application
  and SDK journals have no pending operations, and an independent cloud
  GET verifies the same size and SHA256.
- Requires private Linux directories, cooperating OS guards, strict
  stage directory contents and configurable readback traffic budget.
- Approved cleanup unlinks only stage block files and descriptor,
  fsyncs the directory and retains stable guard/cloud manifest.
- Crash/interruption leaves local cleanup to manual review;
  no automatic cloud upload or remote deletion is possible.
- Added negative safety tests and actual SDK loopback GET-only
  integration. No live SberDisk cloud operations or production RW.

## 2026-11-02 — v62 quota-root logical sparse admission

- Added `InitializeSparseStageWithQuota` and `InspectSparseRootQuota`
  for private Linux quota roots with a durable OS admission guard.
- New CLI `quota-init` atomically reserves the *whole* expected
  chunk size before any out-of-order sparse block arrives; the
  `quota-status` mode reports active/pruned stages, used and free
  **logical reserved** bytes with an 8 GiB default budget.
- A stage is initialized privately and atomically renamed into the
  admission root, without overwriting existing paths.
- Unsafe names, unknown files, symlinks, malformed blocks, exceeded
  quota, orphan temporary directory and concurrent guard contention
  fail closed. Guard-only stages after v61 prune free their reservation.
- Added crash persistence, negative-path, and Docker Ubuntu CLI
  smoke tests. No cloud network, deletion, or changes to FUSE RO.
- Limitation: cooperative logical reservation, not an OS-level disk
  quota; external files and physical filesystem overhead excluded.

## 2026-11-02 — v63 physical filesystem headroom gate

- Extended v62 Linux quota admission with `statfs` free-block
  sampling and an overflow-safe, conservative projected-space
  calculation before a local stage directory is created.
- `quota-init` now defaults to at least 2 GiB filesystem free
  space through configurable `-min-free-bytes`; `quota-status`
  includes the current available-byte snapshot.
- The check includes full existing active stage reservations, new
  chunk size and speculative block/metadata overhead.
- Out-of-space estimates fail closed without cloud access or local
  stage creation. This is NOT a kernel quota or a guarantee against
  writes by non-cooperating processes.
- Added Linux real statfs integration and pure overflow/boundary
  tests; Windows cross-build uses a rejecting stub.
- No real SberDisk provider traffic and no production FUSE changes.

## 2026-11-02 — v64 offline single-file BitTorrent v1 validation

- Added strict bounded canonical bencode parsing and SHA1 of raw
  torrent info dictionary, with safe single-file v1 metadata only.
- Added bounded streaming SHA1 verification of individual pieces
  and complete on-disk files, including final short piece.
- Added `torrent-info`, `torrent-verify` and
  `torrent-verify-stage` CLI modes without manifest, cloud token,
  or provider access.
- A completed existing v56 sparse stage may be verified against one
  exactly aligned torrent piece, preserving its independent SHA256
  and checking torrent SHA1 separately.
- Rejected v2/hybrid, multifile, unsafe names, malformed metadata,
  incorrect piece count, corrupt data, symlinks and wrong sizes.
- Tests include corruption, bounds, cancellation, local CLI, and
  independently verified sparse stages; no torrent network or live
  SberDisk cloud requests.
- SHA1 is a legacy BitTorrent v1 integrity check, not a substitute
  for the project's trusted SHA256 of every cloud object.

## 2026-11-02 — v65 offline BitTorrent v1 multi-file piece verification

- Added strict bounded BEP3 multi-file v1 metadata parser, with
  canonical infohash, safe path components, duplicate/ancestor-path
  rejection, 2048-file and 2 MiB metadata caps.
- Added local-only `torrent-multi-info` and
  `torrent-multi-verify -torrent-root` CLI commands with no token,
  cloud access or writable manifest.
- Multi-file reader maps global piece offsets to listed local files,
  reopens only the needed file with symlink and size checks, and
  hashes across file boundaries without a concatenated disk spool.
- Empty files are recognized and verified for presence/size; v2
  hybrid, mismatched counts, unsafe path segments and symlinked
  directories fail closed.
- Added unit and CLI tests for two cross-file pieces, corruption,
  missing files, bad metadata, cancellation and safe path handling.
- No peer protocol, BitTorrent networking, or SberDisk cloud traffic.

## 2026-11-02 — v66 torrent v1 piece reception into local sparse stages

- Added `PutTorrentV1SinglePieceBlock` and
  `PutTorrentV1MultiPieceBlock` for out-of-order, fixed-size,
  create-only sparse slots matching exactly one BEP3 torrent piece.
- Existing v56 `PutSparseBlock` contract remains unchanged;
  its internal guarded writer now accepts an optional torrent
  SHA-1 precommit check.
- The final missing slot is published only if **both** the trusted
  independent whole-chunk SHA-256 and expected v1 piece SHA-1 match.
  Incorrect hashes cannot commit a completed stage.
- Added `torrent-stage-put` and `torrent-multi-stage-put`
  CLI modes using bounded regular input fragment files, without
  manifest credentials, tokens, network access or cloud mutation.
- New race, crash/restart and CLI tests cover out-of-order blocks,
  conflicting/identical replay, crossing multi-file boundaries,
  short final pieces, wrong SHA-1/SHA-256 and stage misalignment.
- No torrent-specific durable receipt, peer client, tracker
  networking or live provider writes are implemented.

## 2026-11-02 — v67 private durable torrent verification receipts

- Added `TorrentPieceReceipt`, Linux-only create-only durable
  attestation and independent re-verification for single-file and
  multi-file v1 torrent pieces.
- Records original canonical infohash, piece index, logical range,
  torrent SHA1 and separately trusted stage SHA256 outside the
  v56 sparse-stage directory and v62 quota root.
- Creates receipts only after a full local readback under the
  existing sparse OS guard; receipt is private 0600, fsynced and
  atomically hard-linked into place without replacing an existing
  record. Conflicting/invalid records fail closed.
- Added `torrent-proof-create`, `torrent-proof-verify`,
  `torrent-multi-proof-create` and
  `torrent-multi-proof-verify` CLI commands, without tokens,
  provider SDK or network access.
- Addressed crash/restart, idempotent creation, malicious metadata,
  symlinks, altered local stage and incomplete stages in race tests.
- Receipts alone do NOT authorize an upload, cloud cleanup or claim
  that a pruned local stage still exists. No real cloud operations.

## 2026-11-02 — v68 read-only local torrent piece gap planning

- Added `PlanTorrentV1SinglePiece` and
  `PlanTorrentV1MultiPiece` to plan missing fixed sparse blocks
  for an exact globally indexed BitTorrent v1 piece.
- Added `torrent-piece-plan` and `torrent-multi-piece-plan`
  CLI modes, fully local and credential-free, with a maximum
  of 64 displayed missing indexes and explicit total/truncation.
- The stage OS guard is held during metadata, block and hash checks.
  Full stages require both trusted whole SHA256 and torrent SHA1
  before `ready=true`; incomplete bytes are never called verified.
- Tested exact gaps, partial progress, completed pieces, wrong
  metadata, multi-file boundaries, corrupted files, cancellation,
  locked stage and real CLI behavior under -race.
- No torrent peer scheduling, tracker/network access, cloud mutations,
  automated upload or production writable FUSE.

## 2026-11-02 — v69 bounded torrent peer-wire request planning

- Added local-only `PlanTorrentV1SinglePeerRequests` and
  `PlanTorrentV1MultiPeerRequests`: convert v68 missing sparse
  slots into exact 1..16-KiB BitTorrent v1 piece-relative ranges.
- Added canonical 17-byte BEP3 request frame encoder.
- Requests carry local slot index and byte offset for later
  bounded sub-slot reassembly; already committed slots skipped.
- Added `torrent-peer-plan` and `torrent-multi-peer-plan` CLI
  modes. Queue cap 1024, default 32; output reports total
  pending count and displays at most first 32 requests.
- Tested offset/length bounds, truncation, short final piece,
  cross-file logical piece, stage locking, cancellation, corruption
  and no requests after the complete piece is doubly verified.
- No peer connection, tracker traffic, actual download, cloud
  mutation or production FUSE RW.

## 2026-11-02 — v70 crash-durable local peer subslot assembly

- Added `TorrentSubslotSpec`, bounded private subslot spool
  initialization, `InspectTorrentSubslot` and create-only
  per-fragment reception for single/multi-file BitTorrent v1.
- Maps exact piece-relative peer requests from v69 to immutable
  fixed fragment filenames; rejects conflicting replay, overlaps,
  malformed/unsafe files, changed metadata and wrong length.
- Every fragment is fsynced then atomically renamed. Crash-left
  speculative data are uncommitted and safely cleared on retry.
- Assembles no more than 1 MiB in memory once all fragments exist,
  then delegates to the existing v66 trusted SHA256 + v1 SHA1
  sparse-stage writer. Explicit promote is safe to retry after
  process restart, without cloud upload or deletion.
- Added `torrent-subslot-init/put/promote/status` CLI and
  `torrent-multi-subslot-init/put/promote` modes, plus crash,
  corrupted fragment, invalid range, hash mismatch and real
  multi-process CLI tests under race detection.
- Separate spool requires independently planned SSD headroom:
  v62 logical quota does not count those temporary fragment files.
- No peer socket or tracker protocol, no live provider traffic.

## 2026-11-02 — v71 bounded torrent v1 peer-wire adapter

- Added canonical 68-byte v1 handshake encoder/decoder, an outgoing
  17-byte BEP3 request writer and a strict bounded ID 7 piece
  response decoder for externally provided `net.Conn`.
- Validates expected torrent infohash, piece index, request begin
  and exact response length; rejects unsolicited peer frames,
  oversized prefix, wrong offsets, choke and unexpected protocol IDs.
- Bounded read/write deadlines with context cancellation and maximum
  16 KiB payload; untrusted network bytes are never considered
  verified until v70/v66 trusted SHA256 and torrent SHA1 checks.
- Added `ReceiveTorrentV1SinglePeerPiece` and
  `ReceiveTorrentV1MultiPeerPiece`, wiring an existing peer
  connection to the durable fragment spool without cloud mutation.
- In-memory `net.Pipe` E2E tests cover handshake/request/response
  transport, single-file and cross-file pieces, malicious frames
  and canceled connections, with no external network dial.
- No tracker, magnet, swarm discovery, remote TCP, live cloud
  traffic or production FUSE RW.

## 2026-11-02 — v72 bounded resume-aware torrent peer sessions

- Added `RunTorrentV1SinglePeerSession` and
  `RunTorrentV1MultiPeerSession` for caller-provided `net.Conn`.
- Require complete v1 handshake, interested, positive piece
  availability via HAVE/bitfield and unchoke before any request;
  bound control frames and reject malformed bitfields.
- Snapshot v70 spool under OS guard and request only genuinely
  missing peer fragments. Up to 64 sequential requests per session.
- Interrupted sessions resume from durable existing fragments;
  complete spools may be re-promoted with no socket required.
- Ephemeral 127.0.0.1 TCP E2E tests cover single/multi-file pieces,
  bounded continuation, corrupted/absent availability and cancellation.
- No remote TCP dialing, public trackers, torrent swarm, provider
  cloud mutation or production writable FUSE.

## 2026-11-02 — v73 explicitly authorized pinned torrent TCP peer

- Added one-shot `DialAuthorizedTorrentPeer` with explicit approval,
  literal IP:port destination and an exactly matching IP pin.
  DNS, CIDR wildcards, mapped/scoped IPv6, unspecified, multicast,
  broadcast and link-local addresses are rejected before dial.
- Added `ConnectTorrentV1SinglePeer` and
  `ConnectTorrentV1MultiPeer`: bounded 64-request/1-MiB session
  wrapping v72 peer exchange and v70 durable local fragment spool.
- Verified completed spools use local re-promotion without opening
  any TCP socket, even when an authorized endpoint was specified.
- Added `torrent-peer-run` / `torrent-multi-peer-run` CLI modes
  requiring separate `-approve-peer-network`, exact
  `-peer-address` and `-peer-allow-ip`. This does not approve
  SberDisk provider writes or access provider credentials.
- Race and real CLI tests use only ephemeral 127.0.0.1 TCP,
  verify v66 SHA256/SHA1 completion, deny unapproved peer targets,
  and ensure no unnecessary network for already completed pieces.
- No tracker/DHT, public swarm tests, provider cloud writes or
  production FUSE RW.

## 2026-11-02 — v74 restartable bounded whole-piece torrent batches

- Added `RunTorrentV1SinglePinnedBatch` and
  `RunTorrentV1MultiPinnedBatch` to sequentially process missing
  sparse slots of one BitTorrent v1 piece via v73 pinned sessions.
- Create private per-slot v70 spools under a validated 0700 batch
  root; a batch OS guard prevents concurrent cooperating runners.
- Explicit per-run received-payload budget up to 1 MiB, bounded
  request count and at most 32 peer sessions. Resumed runs avoid
  retransmitting already present verified stage slots and
  durably recorded peer fragments.
- Added `torrent-peer-batch` and `torrent-multi-peer-batch` CLI
  modes requiring independent `-approve-peer-network`, exact
  `-peer-address` and `-peer-allow-ip`.
- Added unit and real CLI localhost TCP tests for two consecutive
  8 KiB runs producing one independently SHA1/SHA256-verified
  16 KiB piece, both single-file and multi-file.
- No public torrent peers, discovery, trackers, DHT, real cloud
  writes or production writable FUSE.

## 2026-11-02 — v75 read-only whole-piece torrent batch status

- Added `InspectTorrentV1SingleBatch` and
  `InspectTorrentV1MultiBatch`, binding existing private
  per-slot spools to trusted v56 sparse-stage and torrent
  piece metadata without contacting peers or the cloud.
- Reports exact missing useful peer payload and absent fixed
  requests, while distinguishing locally received fragments
  from fully committed and SHA1/SHA256-verified sparse slots.
- Added `torrent-peer-batch-status` and
  `torrent-multi-peer-batch-status` CLI modes. Output is bounded
  to 32 detailed slots; Go API returns the complete bounded list.
- Fails on foreign/invalid spool metadata, unexpectedly named
  directories, changed fragment sizes, wrong request units,
  locked root and cancellation. No automatic repair/deletion.
- Race and CLI tests cover multi-file boundaries, out-of-order
  partial reception, full slot promotion and complete pieces.
- No public peers, tracker/DHT, live SberDisk cloud operations,
  or production writable FUSE.

## 2026-11-02 — v76 recover complete peer fragment spools offline

- Added `RecoverTorrentV1SingleBatch` and
  `RecoverTorrentV1MultiBatch` to promote already fully
  received v70 per-slot spools into existing trusted sparse
  stages after crash/restart.
- Batch/slot OS guards protect cooperating recovery operations;
  all spools are strictly checked against original torrent
  infohash, global piece range and trusted SHA256 stage.
- Never invent missing peer fragments, re-download bytes,
  delete unverified data, or bypass v66 SHA256/SHA1 checks.
  Completed recovery is idempotent.
- Added `torrent-peer-batch-recover` and
  `torrent-multi-peer-batch-recover` CLI commands requiring
  only local metadata/stage/spool inputs, with no network dial.
- Tests cover crash-before-promotion, corruption, incomplete
  spools, multi-file boundary, cancelled/locked roots, and
  CLI processes with idempotent retries.
- No public BitTorrent peers, provider cloud traffic or
  production writable FUSE.

## 2026-11-02 — v77 exact short torrent peer payload budgeting

- Changed v74 batch scheduling to count the exact lengths of
  pending fixed peer response fragments, including a short final
  BitTorrent piece, rather than dividing budget by the configured
  maximum request unit.
- Useful-body budget is now 1..1048576 bytes; request sizes remain
  separately bounded at 1..16 KiB in 1 KiB increments.
- Stop before dial if the next complete response cannot fit;
  no partial peer response is requested merely to fill budget.
- Detect an already complete crash spool and promote it locally
  even when the remaining payload budget is below request size.
  Only actual peer responses count as TCP download sessions.
- Race tests verify an 83-byte final piece with exactly 83 bytes
  of budget, insufficient budget without a dial, offline
  promotion with a one-byte budget, and cancellation.
- No public peer connection, SberDisk cloud operations,
  provider token use or production writable FUSE.

## 2026-11-02 — v78 offline torrent peer batch budget preview

- Added `PreviewTorrentV1SingleBudget` and
  `PreviewTorrentV1MultiBudget` to simulate v77's bounded
  missing-fragment scheduling with exact expected response sizes.
- Returns proposed useful bytes, unused budget, requests,
  estimated sessions, missing requests, and locally complete
  spools eligible for network-free promotion.
- Revalidates existing v75 local batch and v70 spool state;
  preview creates no fragment/spool files and opens no socket.
- Added `torrent-peer-batch-preview` and
  `torrent-multi-peer-batch-preview` CLI modes, with a bounded
  first-32 per-slot display and no network/cloud approval.
- Race tests include 83-byte final torrent piece at 82/83-byte
  budgets, partial out-of-order spool, complete crash spool,
  multi-file boundaries, cancellation and real CLI invocations.
- No public torrent peers, SberDisk cloud writes, or production
  writable FUSE.

## 2026-11-02 — v79 observed BitTorrent peer socket byte accounting

- Added private atomic byte-accounting `net.Conn` adapter for
  handshake, peer control, request and response frames.
- `TorrentPeerSessionResult` reports actual socket RX/TX bytes
  separately from accepted useful piece payload bytes; a
  failed session retains its measured traffic in the result.
- `TorrentPinnedBatchProgress` now aggregates socket traffic
  across peer connections, including partial successful
  fragment reception before a peer error.
- Existing peer run and batch CLI outputs include
  `wire_rx_bytes` and `wire_tx_bytes`, without exposing
  credentials, private peer IDs or cloud URLs.
- Offline race tests cover exact handshake/framing totals,
  bad-infohash rejection, 4-connection batch aggregation,
  network-free promotion, and interrupted peer sessions.
- The counters are socket-level observability, NOT an ISP
  traffic quota and NOT full IP/TCP retransmission accounting.
- No live SberDisk, public torrent peer or production FUSE RW.

## 2026-11-02 — v80 enforce a bounded userspace torrent TCP RX budget

- Extended v79's metered net.Conn wrapper to clamp every socket
  Read to a positive remaining received-byte allowance and
  return `ErrTorrentWireReadLimit` when exhausted.
- Added optional `MaxWireReadBytes` to peer session Go config and
  cumulative `MaxWireReceivedBytes` to pinned batch config;
  legacy Go zero means unspecified/unbounded for compatibility.
- Network CLI modes now always apply a positive
  `-peer-wire-rx-limit` (default 2 MiB, range 1 B–16 MiB).
  This cap is separate from v77's useful-piece byte budget.
- Aggregate RX cap persists across all TCP sessions of a batch,
  including protocol framing, handshakes and incoming control.
  With fewer than 68 bytes remaining the batch will not dial a
  new peer; complete local spools still promote without network.
- Byte-accurate loopback race tests cover handshake truncation
  at 67 bytes, preservation of a valid first fragment, two
  sessions consuming a shared cap, no dial under the handshake
  threshold and invalid CLI/API limits.
- Socket RX is NOT a strict ISP accounting/quota mechanism:
  TCP/IP headers, retransmissions and connection attempts are
  not counted. No cloud write or production FUSE RW.

## 2026-11-02 — v81 minimum peer-wire preflight for bounded batches

- Added an exact, metadata-aware minimum RX budget calculation
  before initiating a new v74 pinned peer session. It includes
  a 68-byte handshake, mandatory unchoke and minimal HAVE/bitfield,
  a 13-byte response header per request and each response's exact
  expected useful payload size.
- The scheduler now chooses a request prefix that fits both
  v77's useful-payload limit and v80's remaining aggregate
  userspace socket-RX budget; sockets are not opened when even
  the smallest complete exchange cannot fit.
- Fully received local spool re-promotion remains network-free.
  The minimum-cost preflight does NOT replace the v80 hard
  receive limiter when peers send additional control frames.
- Local TCP race tests verify the 4187/4188-byte threshold for
  a 4096-byte piece response and 174/175-byte threshold for
  a short final 83-byte torrent piece.
- No public peers, tracker/DHT, provider cloud writes or
  production writable FUSE.

## 2026-11-02 — v82 minimum-wire-aware offline batch budget preview

- Extended the read-only torrent batch budget preview to model
  v81's minimum inbound TCP protocol bytes alongside the
  existing v77 useful piece payload budget.
- Added wire-budget-aware single/multi-file Go preview APIs
  preserving historical useful-only APIs for compatibility.
- `torrent-peer-batch-preview` and its multi-file variant now
  honor `-peer-wire-rx-limit` and show `wire_rx_budget`,
  `min_wire_rx_bytes` and `unused_wire_rx_at_minimum`.
- Deterministic local tests cover 4187/4188-byte 4-KiB
  response thresholds, an 8297-byte two-response batch,
  the 174/175-byte short final piece boundary, multi-file
  metadata and invalid input rejection.
- All preview calls remain local-only without TCP dial,
  tracker, cloud authorization or production FUSE RW.

## 2026-11-02 — v83 hard userspace torrent peer TCP TX cap

- Added `ErrTorrentWireWriteLimit` and a positive optional
  `maxWrite` budget in the existing v79 socket byte-meter.
  Over-budget `Write` calls are rejected entirely without
  transmitting a partial peer-wire frame.
- Added `MaxWireWriteBytes` to peer sessions and aggregate
  `MaxWireWrittenBytes` to whole-piece batches, preserving
  zero-as-unspecified Go compatibility.
- All peer network CLI modes enforce positive
  `-peer-wire-tx-limit` (default 2 MiB, maximum 16 MiB)
  independently of RX and useful piece payload budgets.
- Batch preflight requires 68 handshake + 5 interested +
  17 bytes per planned request to fit remaining TX allowance;
  cumulative TX caps persist across successive connections.
- Offline and local TCP race tests verify no partial writes,
  the 67/68-byte handshake boundary, the 89/90-byte
  connection threshold, cumulative two-session accounting,
  invalid input rejection and offline-only spool promotion.
- No public peers, tracker/DHT, provider cloud writes or
  production writable FUSE.

## 2026-11-02 — v84 offline torrent triple-budget preview

- Extended v82's minimum socket RX preview with v83's
  independent cumulative socket TX admission budget.
- Added `PreviewTorrentV1SingleBudgetWithWireLimits` and
  `PreviewTorrentV1MultiBudgetWithWireLimits`, preserving
  historical v78/v82 Go API variants.
- The read-only batch preview CLI now accepts and validates
  `-peer-wire-tx-limit`, reporting minimum TX socket bytes
  and unused TX allowance alongside useful/RX budgets.
- Calculations include 68-byte handshake, 5-byte interested
  and a 17-byte peer REQUEST per fragment, resetting the
  handshake cost when a new peer session is required.
- Local Go/CLI tests cover the 89/90 and 106/107-byte TX
  thresholds, two-session TX accumulation, an 83-byte final
  piece and invalid budgets.
- No live peers, provider cloud operations or production RW.

## 2026-11-02 — v85 preserve CLI traffic diagnostics on peer failures

- Four network-capable torrent CLI modes now print structured
  `status=success|failed` summaries after attempted sessions,
  including partial accepted piece payload and actual
  userspace socket RX/TX bytes even on peer disconnect.
- Preserve the nonzero exit status and original error on
  failure. Early validation failures still block all dialing.
- A failed batch reports `slots_remaining=unknown` rather
  than misrepresenting the uncomputed final stage status.
- Local TCP CLI subprocess race tests cover deliberate
  disconnect after a valid 4-KiB fragment, for both
  single/multi-file session and batch modes. Existing
  success-path CLI tests remain unchanged.
- No public peers, provider cloud mutations or FUSE RW.

## 2026-11-02 — v86 direct single/multi-peer minimum wire preflight

- Extended v81-style minimum complete RX/TX exchange validation
  to the direct `ConnectTorrentV1SinglePeer` and
  `ConnectTorrentV1MultiPeer` adapters, before their
  explicitly approved pinned-IP TCP dial.
- On a missing fragment, require enough configured socket
  RX allowance for v1 handshake, shortest piece availability
  proof, unchoke, frame header and first full payload; also
  require at least 90 outgoing bytes for handshake,
  interested and REQUEST.
- Introduced `ErrTorrentPeerWirePreflight` for a rejected
  low-budget dial. Already complete spools still promote
  offline with zero network bytes.
- Race tests cover the 4187/4188 RX, 89/90 TX thresholds,
  loopback no-dial assertion and multi-file adapter behavior.
- RX/TX limits remain enforced at the socket layer, and
  no cloud write or production FUSE RW was enabled.

## 2026-11-02 — v87 direct peer graceful multi-request budget trimming

- Extended v86 direct single/multi-file peer preflight to
  select a bounded prefix of complete PIECE response frames
  that simultaneously fits both configured minimum socket
  RX and TX budgets.
- Direct sessions now reduce their actual request count
  before dialing: one admissible response completes cleanly
  instead of forcing a second request that is guaranteed to
  exceed the configured allowance.
- Preserved exact IP pinning, explicit network approval,
  durable per-fragment spools, separate v80/v83 hard caps
  and independent full-piece SHA256/SHA1 verification.
- Loopback race tests cover one or two of four requests under
  asymmetric RX/TX allowances; real single/multi-file CLI
  tests verify partial success and correct remaining slots.
- No cloud writes, peer discovery or production FUSE RW.

## 2026-11-02 — v88 local direct peer RX/TX budget preview

- Added offline `PreviewTorrentV1SingleDirect` and
  `PreviewTorrentV1MultiDirect` APIs to calculate v87's
  ordered missing-fragment request prefix under independently
  configured socket RX and TX allowances.
- Added `torrent-peer-preview` and
  `torrent-multi-peer-preview` CLI commands, requiring
  private torrent/stage/spool inputs but no authorized
  peer address or TCP permission.
- Reports pending fragments, admitted requests/useful bytes,
  remaining fragments, minimum wire RX/TX costs and
  offline-only spool promotion eligibility.
- Tests verify zero/one/two fragment budgets, partially
  persisted spools, multi-file pieces, invalid limits and
  CLI subprocess behavior without network or cloud writes.
- No real SberDisk cloud traffic or production FUSE RW.

## 2026-11-02 — v89 offline kernel FUSE random-offset torrent I/O feasibility

- Added a real kernel FUSE mockrw experiment: 64 shuffled 128-KiB positional writes into an 8-MiB logical file.
- Demonstrated that VFS `off` rejects this random-write workload; `minimal` (O_RDWR), `writes` and `full` all succeed, each using 8,216 KiB of local cache while the file stays open and no remote file has yet been published.
- Confirmed independent whole-file byte comparison after close/writeback and exactly one mock remote file without residual pieces.
- Documented requirement for a chunk-aware FUSE write path (not a custom BitTorrent client), durable extent journaling, bounded staging and later verified streaming compaction.
- No cloud requests, production RW mount, public torrent traffic or credentials used.

## 2026-11-02 — public SberDisk frontend JS API reconnaissance (read-only)

- Collected 16 unauthenticated public frontend JS/config assets (~2 MiB), pinned a runtime bundle snapshot and detected 69 explicit HTTP method + route pairs through static call sites.
- Documented upload/session, upload/multisessions, upload/file/{sessionId}, file operations, share/trash APIs, selected request bodies and GET pagination options.
- Added reusable read-only frontend scanner and source-context inspection utilities. No JWT, user data, production modifications or live API calls used.
- API routes are client-side evidence only; backend semantics, giant uploads, server-side compose and allowed options require separate controlled verification.

## 2026-11-02 — public frontend API audit v2 and authenticated read-only verification

- Refined JS scan to 74 request-helper call sites (69 explicit method/route pairs; 5 dynamic URLs) plus XHR and fetch calls.
- Identified browser upload ceiling 10,485,760,000 bytes (~9.77 GiB), per-file upload session creation, multi-file session batching, and whole-File Blob upload rather than slice upload.
- Confirmed 200 responses for 6 real SberDisk read-only GET routes using the operator's existing local token and proper browser Language/Origin headers. Only status and JSON key names were logged; no cookies or private file metadata values were retained.
- Documented response pagination, quota and file-object field schemas. Added an optional fixed-allowlist read-only live probe and expanded static call-site scanner.
- No provider write, deletion, upload, torrent transfer or production FUSE RW test performed.

## 2026-11-03 — v90 cloud-backed positional write foundation (offline)

- New `pkg/chunkfs`: durable WriteAt/ReadAt for arbitrary out-of-order ranges, sparse holes and overwrites; bounded dirty staging, per-volume unique object namespace, verified immutable remote block publication, crash-safe pending/quarantine and read-only reconciliation, durable superseded-object references, single-block verified streaming reader.
- New offline-only `integrations/chunkfuse` Linux FUSE proof with independent go-fuse module. A real kernel mount accepts one created regular file, dispatches positional I/O to chunkfs, and fsyncs data to the offline immutable object emulator. Rename/truncate/delete/multifile operations are intentionally unsupported.
- Demonstrated 8 MiB of 64 shuffled 128-KiB writes through actual kernel FUSE with 1 MiB local dirty payload budget, resulting in 32 verified 256-KiB immutable test objects; exact readback survived unmount/restart. Forced SIGKILL with dirty bytes (without fsync) then restarted and recovered/read/fsynced them.
- Race tests, root-module regressions, Go vet, Windows cross-compilation of the portable chunkfs tests, offline nested FUSE build and kernel FUSE smoke passed. No actual SberDisk writes or token use.
- Full delivery stages and explicit gating documented in `docs/RW_V90_CHUNKFS_PLAN_AND_OFFLINE_FUSE.md`. Production SberDisk FUSE remains read-only; real torrent application, multifile POSIX, cloud adapter, final publication and safe GC are pending.

## 2026-11-03 — v91 multi-file offline FUSE and aggregate staging cap

- Implemented durable namespace tree (nested directories, multi-file operations, rename/replace, unlink tombstones), cross-process namespace exclusive lock and aggregate dirty staging backpressure.
- Implemented crash-safe chunkfs shrink/extend Truncate with explicit retired immutable block generations and zeroed reextended regions.
- Verified real kernel FUSE offline regression with multiple out-of-order files, cross-directory rename, directory rename, deletion, shrink/reextend, SIGKILL/restart and durable dirty data readback.
- Added tests for namespace replacement/cycles/duplicate lock, cloud ref retention, aggregate budget across multiple active/tombstoned volumes, and clean restart.
- No real SberDisk mutation, custom BitTorrent client, streaming final object or cloud object deletion in this step. See docs/RW_V91_MULTIFILE_FUSE_OFFLINE.md.

## 2026-11-03 — v92 offline whole-file streaming publication and safe source cleanup

- Implemented `chunkfs.FinalStore` known-length streaming output, `Volume.Finalize` with independent trusted SHA256/size preflight, durable non-retriable final upload intent and independent post-upload readback.
- Added read-only `RecoverFinal` for lost upload responses, publication sealing, and final-object range serving after chunk deletion.
- Implemented per-chunk write-ahead deletion intents, explicit `GarbageCollect` and read-only `RecoverGC` for uncertain delete receipts; old object versions are retained until final publication is verified.
- Added separate offline-only FUSE CLI actions requiring explicit client-complete and cleanup approvals, and a real kernel FUSE end-to-end regression: 2 MiB random-write file -> ONE final streamed regular object -> zero original chunks for that file -> byte-exact readback after remount.
- No real cloud writes/deletes; server-side object limit, genuine torrent app and production upload adapter remain pending. See docs/RW_V92_STREAM_FINALIZE_AND_SAFE_GC_OFFLINE.md.

## 2026-11-03 — v93 SberDisk SDK adapter staged, network mutations disabled

- Implemented `pkg/chunkfs.SberDiskAdapter` against the existing SDK sandbox writer and reader: bounded immutable chunks, exact known-length final streaming upload, independently readable final file ranges, and journal-guarded chunk removal.
- Explicitly validates unique sandbox roots, volume-relative keys, object size limits (<=16 MiB per chunk, <=100 MiB per final test object), and refuses writes/deletion without the SDK sandbox writer.
- Unit tests confirm bad root/path refusal and zero-network fail-closed defaults.
- This adapter is NOT yet connected to the FUSE command, and NO live cloud uploads/deletions were executed; production SberDisk FUSE remains RO. See docs/RW_V93_SBERDISK_SDK_ADAPTER_STAGED.md.

## 2026-11-03 — v94 loopback SDK acceptance and guarded live FUSE backend

- Added full HTTPS loopback protocol exercise of the actual SberDisk SDK through a pinned, test-only TLS dialer: 15 immutable/whole-file uploads, 14 scoped deletes, one SHA-256-verified 49,169-byte final file, post-GC restart/range readback and empty SDK upload journal.
- Fixed local mock streaming deadlock by allowing concurrent GETs of source chunks during final multipart POST.
- Enabled `integrations/chunkfuse -backend sberdisk` only behind dedicated sandbox, private token and journal, explicit write/delete approvals, existing-root verification and a hard 100,000,000-byte logical file cap. Default remains offline-only.
- Durable namespace backend/scope binding prevents accidental offline-to-cloud or cross-sandbox state reuse; local staging reserves 2 GiB real free-space headroom for live test mode.
- Implemented FUSE statfs capacity reporting instead of the previous zero-free-space default.
- No real SberDisk mutation or real torrent-client session was executed. Details: docs/RW_V94_SDK_LOOPBACK_AND_LIVE_GATES.md.

## 2026-11-03 — v95 real Transmission torrent client to offline chunk-aware FUSE

- Installed `transmission-cli` 4.0.5 only inside the Ubuntu development Docker container (~3.2 MB package download); no production configuration changed.
- Added a minimal loopback-only Go BitTorrent HTTP tracker and optional localhost HTTP Range webseed fixture. Both are test infrastructure, not a new torrent client, and the private torrent cannot contact public trackers.
- Stock Transmission wrote a real private v1 multifile torrent totaling 10 MiB (6+4 MiB) to actual Linux kernel FUSE with 256 KiB block size, 1 MiB per-file and 2 MiB aggregate local dirty staging budget; independent SHA256 comparisons succeeded.
- Both files were finalized into separate whole normal objects in the offline cloud emulator, independently hashed, and their source chunks cleared after verified publication; no real SberDisk mutation occurred.
- Fault-injection script waited for at least two actual immutable cloud-emulator chunks, SIGKILLed downloader and FUSE, remounted existing journal and resumed stock Transmission with verification; full download, finalization and source cleanup succeeded.
- The peer-only local transmission test passed once but proved flaky on repeated Docker same-host peer discovery; deterministic localhost HTTP webseed is now default, with optional V95_PEER_ONLY=1.
- Reproduction and explicit unverified real-cloud limits: docs/RW_V95_REAL_TRANSMISSION_FUSE_OFFLINE.md.

## 2026-11-03 — v96 kernel FUSE + production SDK + isolated HTTPS emulator

- Added a fully integrated Linux kernel FUSE → chunkfs → real SDK/SDK writer → pinned localhost HTTPS mock test with no external access.
- Through ordinary POSIX calls, wrote a 98,421-byte file in out-of-order 4 KiB blocks, fsynced it, finalized it through SDK multipart streaming, independently verified and deleted old objects, remounted, and read the final object using the SDK's HTTP Range handling.
- Verified 26 SDK uploads, 25 SDK delete calls, exactly one final normal object and an empty SDK upload-session journal; race detection passed.
- Corrected FUSE fsName / mount-ready logging to distinguish guarded SberDisk test backend from offline emulator, and added test cleanup for unexpected test failures.
- No real SberDisk requests were issued. See docs/RW_V96_KERNEL_FUSE_SDK_HTTPS_LOOPBACK.md.

## 2026-11-03 — v97 stock Transmission through actual kernel FUSE and SDK HTTPS loopback

- Completed the full offline acceptance chain with stock Transmission 4.0.5: private local multi-file torrent via loopback webseed -> Linux kernel FUSE -> chunkfs -> production SberDisk SDK -> pinned TLS mock with official API schemas.
- Two independent source files (1,310,720 bytes total) published into the emulator with 24 SDK uploads; two SHA256-verified final normal objects remained after 22 journaled immutable-chunk deletions.
- Verified torrent completion hook, byte-for-byte data through live FUSE, finalization only after unmounting, post-GC FUSE remount/readback, exact two-final-object inventory and empty SDK upload-session journal.
- Repeated the test three times with Go race detection and passed all three runs. No real account token or cloud API call was made.
- Details: docs/RW_V97_REAL_TRANSMISSION_SDK_FUSE_LOOPBACK.md.

## 2026-11-03 — v98 bounded immutable-block cache and read-only cloud preflight

- Added `chunkfs.ReadCache`, a shared 16-MiB bounded per-mount in-memory LRU for immutable block GETs, including epoch-based concurrent mutation invalidation and post-unmount hit/miss/eviction metrics. Stock Transmission + FUSE + HTTPS SDK loopback observed 35 cache hits and 18 misses.
- Added `SberDiskAdapter.ReadQuota` via existing authorized GET /quote and strict numeric validation, plus cloud `-action preflight` that performs DNS/folder/quota GETs without write or delete approval.
- Cloud backend now fails closed before reading tokens when official DNS resolves to private/loopback IPs; offline SDK mock remains available.
- Host Windows read-only real API audit returned 6/6 HTTP 200. Ubuntu preflight was correctly blocked because apigw.sberdisk.ru resolved to 127.0.0.1 in its container. Temporary mode-0600 tmpfs token was erased; no real mutations.
- Tests cover bounded shared cache, concurrent stale-get/delete, quota schema, DNS misresolution, real FUSE and Transmission regressions. See docs/RW_V98_CACHE_AND_READONLY_LIVE_PREFLIGHT.md.

## 2026-11-03 — v99 durable cloud payload admission ledger

- Added `chunkfs.TransferBudget` with a persistent, sandbox-pinned, exclusive-lock journal, atomic fsync reservations before remote PUT/GET/final streaming/range reads, and no budget refund on ambiguous failures.
- Guarded cloud CLI adds `-max-live-transfer-bytes` default 500,000,000 decimal bytes (max 1,000,000,000); the existing 100 MB per-file limit remains separate. Refuses lost/removed ledgers, changed sandbox/cap, concurrent writer and spent quota.
- Full object verification reserves exact metadata-confirmed length rather than the upper file-size cap. Configured cloud block sizes now match SDK maximum chunk download size.
- Confirmed stock Transmission -> kernel FUSE -> real SDK TLS mock with the durable budget: 9,240,576 pessimistic payload bytes reserved, 121 attempts, 24 uploads, 22 chunk deletes and two final verified objects, under a 40,000,000-byte fixture cap.
- Tests cover concurrent admission, crash/reopen persistence, immutable upload conflict/no refund, range/full-file streaming, single-instance lock and fail-closed constraints. Real cloud API remains unmodified. See docs/RW_V99_DURABLE_TRANSFER_BUDGET.md.

## 2026-11-03 — v100 read-only host canary and isolated network probe

- Added generic read-only Windows host script `scripts/v100_readonly_sandbox_preflight.py`: TLS-verified /quote and root /files GETs only, checks a named sandbox and quota/trash metadata without exposing account filenames or credentials.
- Authorized host read-only probe found an existing test sandbox, reported 1,090,055,924,210 free bytes and 114,907,857 trash-category bytes at the time of the check. Neither is evidence of future quota reclamation.
- A separate restricted 2-vCPU/2-GiB Ubuntu container built the guarded FUSE CLI with correct public DNS; credential transfer was blocked by the host security system, so no real cloud mutation or bypass occurred. The temporary container and volume were removed.
- Existing v99 complete local Transmission/FUSE/SDK acceptance remains valid; real cloud streaming and trash cleanup remain unverified. See docs/RW_V100_HOST_READONLY_PREFLIGHT.md.

## 2026-11-03 — v101 isolated SberDisk canary (staged, real cloud not mutated)

- Added guarded `-action canary-write` to the Linux chunkfuse CLI: one-off strictly validated test ID, 1..8 MiB deterministic non-sensitive fixture, scrambled positional writes and an overwritten generation, full SHA-256 readback, streamed ordinary final object, and independent verified publication.
- Temporary immutable chunks are deliberately retained after `canary-write`. `canary-check` verifies final cloud object and POSIX-style logical readback; only separately approved `canary-cleanup` can delete this canary's source chunks. Added read-only `canary-recover-final` and `canary-recover-cleanup` for uncertain provider receipts.
- One-off canary state directory and receipt are durable before first cloud PUT, with exclusive volume locks and existing v99 persistent per-sandbox transfer accounting. A repeated test ID fails closed; no duplicate automatic POST/DELETE.
- Local HTTPS test using real SDK: one 2,097,152-byte final object, 34 uploads, 33 source deletes, 35,848,192 reserved payload bytes; no pending SDK sessions, full final readback after cleanup.
- Injected lost final POST and source DELETE responses: confirmed read-only recovery with no repeat mutation; exhausted transfer budget quarantines the pending attempt and persists across restart.
- Real SberDisk mutation NOT executed: authentication transfer into the separate public-DNS container was previously blocked by the security boundary; no bypass attempted. See docs/RW_V101_ISOLATED_LIVE_CANARY.md.

## 2026-11-03 — v102 read-only uncertain chunk reconciliation and safe canary resume

- Added `canary-recover-block`, a strictly read-only cloud reconciliation for an uncertain immutable PUT: verifies the exact object before committing local metadata, never retries an unknown POST.
- Added `canary-resume`, requiring cloud-write approval: reopens an existing canary journal, independently compares and writes only missing/different block spans, supports partial initial truncate recovery, fsyncs and independently publishes one normal final object. Refuses unresolved PUTs or any final upload already attempted.
- Prevents reinitialization with a different VolumeID after local journal loss by requiring an existing private regular manifest for every non-new canary action.
- Race tests simulate committed-but-lost and never-committed immutable POST receipts, repeated recovery checks, missing local state, sealed final objects and partial sparse truncate. No real provider mutations in this stage.
- Details: docs/RW_V102_CANARY_SAFE_RESUME.md.

## 2026-11-03 — v103 concurrent stock Transmission in one bounded cloud-backed FUSE mount

- Added real 2-process Transmission 4.0.5 integration test: two simultaneous private webseed torrents, four files in one kernel FUSE mount, production Go SDK routed to localhost HTTPS, shared bounded read cache and durable cross-file transfer budget. Webseed barrier proves concurrent requests, not sequential torrent runs.
- All four files byte-compare against independent seed data before and after streamed finalization, explicit cloud source-chunk cleanup and remount. Final cloud mock has exactly four ordinary objects, no source chunks or pending SDK sessions.
- Restricted Docker acceptance under 2 vCPU / 2 GiB and --network none passed: 1,835,008 final bytes, 36 uploads, 32 deletes, 13,172,736 reserved payload bytes and 179 budgeted operations; cgroup memory peak 112,844,800 bytes for that run.
- Added reproducible Dockerfile and Windows CMD test runner; rejects skipped tests, verifies cgroup caps, and never mounts real cloud credentials. Actual SberDisk mutations remain unverified; see docs/RW_V103_CONCURRENT_TRANSMISSION_FUSE_OFFLINE.md.

- v103 crash-regression hardening: once an immutable PUT intent is durable, complete its single upload and verification under an independently bounded context despite transient FUSE request cancellation; check cancellation BEFORE publishing the intent. Never retry an unknown cloud POST.
- On FUSE namespace reopen, independently reconcile already-committed uncertain cloud blocks by read-only GET/SHA-256; missing or corrupt objects still refuse mount, with no blind retry. Added three namespace fault tests plus two context-cancellation tests.
- Clarified v95 deterministic crash test: SIGSTOP stock Transmission to quiesce in-flight puts, then SIGKILL both torrent client and FUSE without graceful close/unmount. Fixed failure cleanup of stopped child processes. Four consecutive post-fix v95 crash-resume tests passed.

## 2026-11-03 — v104 real SberDisk SDK write/read/GC acceptance and quota audit

- First actual live SberDisk backend contract test via a Windows-native Go SDK canary; token read from existing Windows private file without moving it to Docker, with verified TLS and a unique dedicated test-sandbox subtree.
- Eight 128-KiB immutable remote chunks (1 MiB) independently uploaded/read/byte-compared. Explicit parent mkdir fixed HTTP 422 on absent nested directories. Safe read-only inventory/resume refused duplicate existing chunk uploads.
- Streaming final upload that concurrently fetched remote source chunks returned HTTP 502; original upload session quarantined and never retried. A NEW 1-MiB buffered-from-cloud ordinary final was successfully uploaded and independently verified by whole-file SHA-256 and HTTP Range.
- Real SDK soft-deleted all 8 source chunks after independent final verification; exactly one ordinary final file remains active in the test's path. Trash grew exactly 1,048,576 bytes; quota USED and AVAILABLE did not change after soft-delete, proving deletion does not reclaim quota immediately.
- Public frontend JS showed TrashPage uses GET /files with `filesGroups[]=Trash`. API read-only trash inventory worked (40 items). Do not infer original ownership from flattened names. Real permanent-delete call was blocked by safety systems and NOT executed or retried.
- Added SDK durable pre-soft-delete receipts of original cloud IDs/sizes, sandbox-bound exact-ID eligibility checks and quarantine-preserving selective trash purge API; full offline tests exercise its exact-name/ID/size/permission/one-shot constraints. Legacy v104 deleted chunks lack original-ID receipts and are ineligible for automatic permanent purge.
- See docs/RW_V104_REAL_PROVIDER_WRITE_AND_TRASH_AUDIT.md. Real streaming finalization, trash quota reclamation and Linux FUSE-on-provider remain to be verified.

## 2026-11-03 — v105 bounded cloud chunk prefetch before streamed final publication

- Added `pkg/chunkfs/prefetch.go`: a fixed 8-MiB queued source window plus one 256-KiB in-flight packet. Memory stays bounded for large final objects; Warm validates the initial window BEFORE any final multipart POST or final-intent journal write.
- Integrated prefetch into production `Volume.Finalize` following trusted full-source SHA-256 verification. A child context allows aborting cloud GET workers when final upload fails; unknown final POST responses remain quarantined, never silently retried.
- Added five -race-ready tests: bounded window, exact long stream, truncated source failure, cancellation, delayed cloud GET multipart first-byte admission, and failure during warm leaves no final intent or POST. Simulated slow-provider first-byte deadline passed with ~11 microsecond first Read after prefetch.
- Added SDK-only canary actions `write-chunks`, `prefetch-final`, `verify-prefetch` and `cleanup-prefetch` for separate names in an isolated real provider sandbox.
- Actual SberDisk: 8 immutable 128-KiB v105 canary source chunks uploaded and independently read back (1 MiB total), and account used bytes increased by exactly 1 MiB. The subsequent v105 final POST was BLOCKED before execution by tool security; not retried, not published, not cleaned up. v104 ambiguous final upload marker remains untouched. See docs/RW_V105_BOUNDED_PREFETCH_AND_LIVE_GATE.md.

## 2026-11-03 — v106 private bounded spool for latency-independent final multipart bodies

- Integrated private anonymous-on-Linux scratch-file spooling into production `Volume.Finalize` for files >8 to 32 MiB. Entire remote source independently hashes and lands on a fixed-size SSD spool BEFORE a durable final upload intent and multipart POST. For >32 MiB the existing constant-memory 8-MiB prefetch is retained.
- Fixed prefetch shutdown deadlock safely: cancel context, explicitly unblock only `*io.PipeReader`, and let the producer exclusively close ordinary `chunkfs.Stream` objects. Full -race regression exposed and eliminated a concurrent Stream.Close race.
- Race tests inject latency and failure on remote immutable GET; verified no provider GET during spool-backed multipart, first-byte latency around 35 microseconds, byte-exact final SHA-256, GC and cleanup, no POST or intent on a failed prefetch, no spool file leak, hard 32-MiB bound.
- SDK HTTPS loopback integration exercised 9,437,283-byte final with actual SDK sessions: 11 uploads, 10 deletes, exactly one final object, no pending sessions, correct post-GC read after volume restart.
- Real SberDisk untouched in v106. v105 provider finalization was previously blocked before execution and remains unverified; no security boundary bypass was attempted. See docs/RW_V106_BOUNDED_DISK_SPOOL_FINALIZER.md.
- Full v106 race/vet/FUSE/real Transmission crash regression passed; reproduced the 9-MiB real Go SDK HTTPS-local integration in a strictly offline 2-vCPU/2-GiB container, with cgroup peak 280,563,712 bytes. Added scripts/test_v106_spool_limited.cmd with cgroup and no-skip assertions.

## 2026-11-03 — v107 aggregate final-object scratch SSD admission

- Added a per-namespace shared, concurrency-safe SSD spool budget: 64 MiB in total across FUSE file volumes, 32 MiB per finalization, plus 2 GiB actual Linux filesystem free-space headroom for live SberDisk mounts. Admission failure returns ErrBudget BEFORE durable final upload intent and cloud POST.
- Added injected `Options.SpoolBudget` to every new/reopened/tombstoned namespace file volume. Isolated standalone volumes default to 32-MiB local scratch admission; no implicit unbounded spools.
- Added -race tests for 16 concurrent reservations, physical free-space guard, fail-closed pre-intent rejection and retry after release, release on cloud GET failure, and two independent real namespace files (18 MiB each) proving shared cap under a blocked multipart uploader.
- No real SberDisk mutations were performed in this v107 implementation. The existing v104/v105 real API uncertainty and Trash quota limitations remain. See docs/RW_V107_SHARED_NAMESPACE_SSD_ADMISSION.md.
- Full offline root/module race-vet/build/kernel-FUSE/stock Transmission crash regression passed. The reproducible 2-vCPU/2-GiB offline container acceptance passed both SDK HTTPS 9-MiB final+GC and 2-file shared SSD-budget tests (peak cgroup memory 749,559,808 bytes).
- Real SberDisk READ-ONLY preflight and inventory: all eight existing 128-KiB v105 chunks remained byte-exact, no v105 final object existed, and quota/trash counts were unchanged. No real provider mutations or unapproved retries.

## 2026-11-03 — v108 ordered parallel remote-chunk prefetch for >32-MiB final files

- Confirmed from the public SberDisk frontend that /upload/multisessions creates independent **whole-file** sessions; no observed server-side byte-offset resume, Content-Range, compose or append. No unverified mutable endpoint was invented.
- Added a bounded four-worker concurrent immutable GET source with <=8 MiB admitted reordering payload, per-block SHA-256, exact logical order, sparse zero-fill, last-block trimming, cancellation and sticky corruption failures. For blocks >2 MiB, continue using sequential remote reads.
- Integrated v108 reader only for finals >32 MiB, with the existing 8-MiB pre-POST warm window and a race-safe atomic source-byte counter. All previous <=32-MiB RAM/disk strategies remain.
- Added early source corruption and late multipart failure tests enforcing no pre-intent POST and no blind retry of ambiguous final names. Direct reader tests cover 36 blocks, ordered output, four simultaneous GETs, bounded admission and cancellation.
- Actual production Go SDK + local TLS emulator integration passed on a 35,651,707-byte normal final: 36 uploads, 35 source deletions, four overlapping GETs, post-GC whole-file byte verification and no pending upload sessions.
- No real SberDisk writes or permanent trash deletion in v108; prior blocked real-provider final publication was not retried. See docs/RW_V108_ORDERED_PARALLEL_PROVIDER_READS.md.
- Full root/integrations -race, vet, Windows cross-compile, kernel FUSE v90-v92, stock Transmission crash/restart v95 passed; 2-vCPU/2-GiB strictly network-off SDK 34-MiB acceptance passed with cgroup peak 1,119,313,920 bytes. Added scripts/test_v108_parallel_limited.cmd with fail-closed markers and cgroup assertions.
- v108 four-worker memory and request concurrency bounds are per finalization, not a global 2-GiB mount guarantee. Future work: aggregate RAM/parallel GET admission across concurrent finals, and supported real-provider final upload acceptance.

## 2026-11-03 — v109 namespace-global RAM and immutable GET admission for multi-torrent finals

- Added concurrency-safe shared `FinalRAMBudget`: total 64 MiB admitted fixed-buffer reservation and at most eight simultaneous immutable source GETs during finalization across all volumes of one FUSE namespace.
- Per-mode accounting: 12 MiB small final, 8 MiB SSD-spooled, 24 MiB parallel large, 40 MiB large sequential. These are admission estimates for finalizer-owned buffers, not a system RSS cap.
- Integrated the same pointer into new, restored, and tombstoned namespace volumes. Every cloud source GET for final trusted-hash verification, spool and multipart producer acquires/relinquishes a global permit. Cancellation checked both before and after permit acquisition.
- Resource refusal returns ErrBudget BEFORE the first source GET or durable final POST intent; failures and uncertain POST outcomes always release RAM/GET permits without clearing quarantine or allowing blind re-POST.
- New -race tests: 25 simultaneous reservations with two admissible, 16 provider GETs with 3 permitted, cancellation, late error release and one-post guarantee, and two independent namespace files demonstrating safe rejection/retry with a shared RAM cap.
- Existing SDK HTTPS loopback 34-MiB final/GC and full FUSE/Transmission regressions passed. Reproducible 2-vCPU/2-GiB network-disabled acceptance observed peak 1,169,342,464 bytes. See docs/RW_V109_SHARED_FINAL_RAM_GET_BUDGET.md.
- Real SberDisk not mutated in v109; prior blocked provider final POST and unresolved cloud session were not retried.

## 2026-11-03 — v110 mount-wide backend concurrency and bandwidth admission

- Added shared, cancellable `NetworkBudget` and `NetworkStore`: all file volumes in one FUSE namespace share at most eight concurrent logical backend operations and 16 MiB/s of paced application payload by default. Capped token bucket uses 64-KiB chunks; actual HTTP/TLS network bytes and internal SDK subrequests are NOT precisely metered.
- Covers new immutable chunk GET/PUT, whole normal-file multipart uploads, full-file verification streams, range reads, metadata FinalSize, existence and GC deletion; read stream permits are held through Close and returned once. No provider POST retry behavior was changed.
- Cache sits above the network wrapper, so warm immutable chunk reads do not consume extra network admission. Transfers remain subject to the pre-existing durable per-account live payload ledger and upload-session quarantine.
- Added CLI `-network-max-requests` (1..64) and `-network-rate-mibps` (1..1024), mount/unmount policy diagnostics and fail-closed validation. TransferBudget.FinalSize now records a zero-byte metadata operation.
- Offline -race tests cover global mixed GET+GC permits, streaming final Close, aggregate pacing of two concurrent uploads, cancellation before provider POST, final upload/Range/size routing and invalid config.
- Production SDK HTTPS-loopback persistent namespace end-to-end passed: 5 uploads, 4 deletes, byte-exact final, fresh and cached FUSE reads, one ordinary final and no extra cloud chunks. Full SDK/FUSE/stock Transmission crash regression passed.
- Isolated 2 vCPU/2 GiB network-off container passed v110 and existing v108 34-MiB SDK acceptance; peak cgroup memory 1,119,711,232 bytes. Real SberDisk untouched in v110. See docs/RW_V110_MOUNT_NETWORK_ADMISSION.md.

## 2026-11-15 — v111 bounded spool and real-provider host canary

- Fixed production spool input admission: faulty/unbounded sources are read at most declared size+1 bytes, rejected and cleaned instead of filling disk before size validation. The same exported helper serves production finalization and the new host canary.
- Added a fixed 9-MiB+99-byte Windows SDK canary with unique sandbox scope, private exclusive receipts, shared network admission, independent block/SHA-256/Range verification and one-use final upload intent. Read-only inspection preserves all uncertain-upload state; no deletion action exists.
- New race tests cover oversized/corrupt sources, source failure before POST, lost-final-response no-retry, receipt binding and sanitized status diagnostics. Root and integration test/race/vet/build checks and actual kernel FUSE/stock Transmission loopback regression passed.
- Existing real JWT and verified TLS worked. Created one new isolated test root and its child directories; first 1-MiB upload had an uncertain outcome, so no final upload was attempted. Independent read-only inventory found zero visible chunks, no final, one preserved pending marker and unchanged reported quota/trash. No upload retry or cloud deletion.
- Updated stale maintainer/README/architecture/plan status. Real spool publication and full v1 remain unverified. See docs/RW_V111_REAL_SPOOL_CANARY.md.

## 2026-11-15 — v112 real FUSE parent fix, spool and stock Transmission

- Reproduced actual FUSE fsync EIO: real GET /files rejects a nonexistent volume parent with HTTP 422 before an upload session can honor createsFolders. The SDK adapter now creates scoped ancestors in order, serializing/caching confirmed parent setup for immutable and final uploads.
- Made both HTTPS emulators strict about missing parents and added an explicit regression assertion; full SDK/FUSE/Transmission offline race/vet regression passes.
- Added redacted transport/protocol diagnostics and a single pinned GET upload probe. Host canary supports setup and guarded resume: verify all existing chunks first, refuse pending sessions/final intents, upload only missing names.
- Actual verified-TLS provider: 9-MiB+99-byte bounded spool ordinary final and independent full SHA-256/Range pass; separate new-process readback passes. Old v111 pending upload remains untouched.
- Actual Linux FUSE under 2 CPU/2 GiB: exclusive 64-KiB create/fsync, positional overwrite, sparse expansion to 132 KiB, namespace move and fresh-process cloud comparison pass; production Linux ordinary-final publication and independent readback pass.
- Added opt-in real-provider stock Transmission script. Own private localhost torrent 256 KiB completed into real SberDisk FUSE, explicit fsync/byte comparison and fresh-process cloud comparison passed; its ordinary final was independently verified too. Live cgroup peak 30,093,312 bytes for these small fixtures; reserved payload ledger 2,760,704/40,000,000 bytes.
- Read-only quota delta equals retained fixture payload (19,730,630 bytes), Trash unchanged. Prepared exact-ID plan for three 64-KiB temporary blocks and requested explicit approval; no cloud soft/permanent deletion performed. Full v1 and abrupt real-provider crash recovery remain incomplete. See docs/RW_V112_REAL_FUSE_AND_TRANSMISSION.md.

## 2026-11-15 — v113 real acknowledged-dirty SIGKILL recovery

- Added Linux-only guarded crash-probe client: independently fsynced 192-KiB source/receipt, one real 64-KiB source fsync, then 128 KiB acknowledged but not remotely flushed. Crash-point guards reject pending operations, incomplete/overlapping ranges, wrong indices and integer-overflow offsets.
- Actual provider FUSE process was SIGKILLed after exact PID/exe/sandbox/state verification and a one-use receipt. No graceful FUSE close preceded the kill. The same named-volume namespace and unchanged 40-MB ledger reopened; all 192 KiB matched the independent fixture with dirty records intact.
- Recovery fsync uploaded only two new blocks. Original source unchanged; independent provider listing had exactly three source objects. A fresh process cold-read all remote bytes; ordinary 192-KiB final publication and independent SHA-256 readback passed.
- Root test/race/vet and focused safety-guard tests/build passed. Live runtime remained 2 CPU/2 GiB/zero swap; peak 24,985,600 bytes for the small fixture. Ledger progressed to 4,005,888 reserved bytes/49 operations without reset; quota grew exactly 393,216 bytes, Trash unchanged, no cloud deletion.
- In-flight uncertain POST crash/reconciliation, real Transmission crash/resume and larger actual streamed finals remain unverified. See docs/RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md.

## 2026-11-16 — v114 real >32-MiB parallel final and provider diagnostics

- Preserved typed provider causes through chunkfs pending errors. Added fixed-whitelist FUSE status/stage/cause diagnostics without raw error/URL/session leakage; uncertainty retains EIO precedence over wrapped cancellation or budget errors.
- Added negative race tests for error chains, redaction, quarantine/no second POST, and read-only verification recovery. Full offline root/chunkfuse race/vet and kernel FUSE/stock Transmission regression passed.
- Added explicitly gated one-use real-provider large test. Actual 33-MiB+99-byte FUSE write/fsync, cold full read, production four-worker >32-MiB final stream, independent full SHA-256 and three Range comparisons passed in 1,059.87 seconds with verified TLS.
- Runtime: 2 CPU/2 GiB/zero swap, measured cgroup peak 119,848,960 bytes. Persistent ledger ended at 282,069,388/350,000,000 payload bytes and 176 logical operations; peak logical network admission five of eight. These are not exact wire/request measurements.
- Preserved 34 padded source objects plus the ordinary final; no pending/dirty state. Actual quota delta exactly 70,254,691 bytes, Trash unchanged. Stopped dedicated runtime after completion to discard tmpfs JWT; named data volume retained. No cloud deletion.
- Multi-GB/concurrent live finals, real in-flight upload crash/reconciliation, final-only FUSE after pruning, SSO/NAT and ordinary rclone RW acceptance remain open. See docs/RW_V114_REAL_LARGE_PARALLEL_FINAL.md.

## 2026-11-16 — v115 durable source digest before receipt and real SIGKILL recovery

- Moved source SHA-256 journal fsync into the multipart producer before trailing fields/boundary. A killed process awaiting a receipt retains proof of complete declared source input; remote success/quarantine semantics remain separate.
- Actual 256-KiB SDK upload received a verified-TLS provider HTTP 200. A guarded test-only transport fsynced an exclusive boundary receipt and SIGKILLed its own helper before returning that receipt to Upload. Exactly one session and one multipart POST were sent.
- The first fresh-process verifier exposed a real defect: listing filePath is the parent, unlike full-path upload-session responses. Fixed initial/refresh/post-read metadata checks while retaining exact basename, ID, size and revision checks. Added negative initial/changed-parent cases.
- Without replaying upload or SIGKILL, the corrected verifier read the SAME object in a fresh process: remote SHA-256 matched original journal and independent fixture, six GETs, zero upload requests, marker unchanged byte-for-byte; duplicate Upload remained blocked. The initial combined parent run failed; the resumed verify phase passed. See docs/RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md.
- Added receipt-wait, short-source and failed-checksum-durability regressions. Root race/vet/Windows build, chunkfuse kernel-FUSE/Transmission regression and rclone backend race/vet passed.
- Retained one 262,144-byte cloud object and the pending marker. Quota delta exactly 262,144, Trash unchanged; 2 CPU/2 GiB/zero swap, measured live peak 23,494,656 bytes. Stopped runtime after verification to discard tmpfs credential; named data volume retained. No cloud deletion.
- Mid-body/session-creation crashes, pending-FUSE recovery, actual Transmission crash/resume and full v1 remain open; content verification never automatically clears a server-session quarantine.

## 2026-11-16 — v116 real stock Transmission SIGKILL/recheck/resume

- Added explicit opt-in offline/live crash harness using stock Transmission, a private loopback webseed torrent, kernel FUSE and an independent random source. Own-client SIGSTOP/quiescent checks and fsynced exclusive receipt precede one verified SIGKILL. FUSE has a graceful remount lifecycle; no provider POST is killed or replayed.
- Diagnosed original 1-MiB harness deadlock: its aggregate half-file gate prevented Transmission from finishing the HTTP response and publishing fetched blocks. The 8-MiB fixture allows a complete 4-MiB batch before gating; backend blocks/torrent pieces are 256 KiB. Production provider code was unchanged.
- Corrected offline focused race test, reproducible 2-CPU/2-GiB/no-network CMD acceptance and full module race/vet/build/gofmt checks passed. Offline script peak 164,696,064 bytes; full module race run 78.302 seconds.
- Sole real-provider run passed in 455.21 seconds with verified TLS: 10 committed source pieces plus 49 dirty records before client kill; fresh namespace/cache verified all 10 pieces. Same torrent/config/data recheck fetched 4,980,736 additional webseed bytes; old verified source keys/hashes stayed unchanged. Explicit fsync, cold whole-file SHA-256 and production ordinary-final verification passed.
- Persistent ledger ended at 52,953,088/150,000,000 reserved payload bytes and 140 operations. Final state: 32 source refs, zero retired/dirty/pending state, final verified, no SDK pending files. Live 2 CPU/2 GiB/zero swap peak 54,837,248 bytes for this small case.
- Actual quota delta exactly 16,777,216 bytes (8-MiB sources plus 8-MiB ordinary final), Trash unchanged. No cloud deletion, source reset or uncertain upload replay. Stopped dedicated runtime after terminal/mount checks; named data volume retained. See docs/RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md.
- Simultaneous client/FUSE hard crash, mid-body/session-creation recovery, multi-GB/concurrent traffic, SSO/NAT and ordinary rclone RW remain open. Full v1 is incomplete.

## 2026-11-16 — v117 real headless SSO and bounded automatic refresh

- Reproduced automatic 401 refresh storms (32 failed concurrent renewals, 10 missing-store attempts, six mixed preemptive/401 attempts). AuthManager now shares cooldown by failed credential fingerprint across these paths; external token generations recover immediately and discard obsolete failure status. Explicit operator force still works.
- Returning the unchanged JWT no longer counts as successful renewal. Invalid/partially decoded stores retain one missing-store failure generation. Added concurrent, cooldown/recovery, preemptive, unchanged-token and external-replacement tests.
- Hardened account-confirmation DOM selection against visible credential entry and QR/CAPTCHA prompts. Nine actual Chrome DOM fixture cases passed in a fresh empty headless profile on Windows, without contacting Sber ID.
- Existing dedicated Windows Chrome 157.0.8103.78 profile completed two real headless renewals to a protected candidate, issuing distinct server-validated JWTs. Updated versioned standard wrapper then renewed the working token store; a separate doctor returned HTTP 200. TLS validation and browser sandbox remained enabled; no MFA input or SSO/profile transfer.
- Actual provider 401 → one production loopback mTLS agent pull → authorized retry → real v116 final tail 206 passed with the same SDK object. Exactly one refresh/pull; 16 late old-token notifications did not renew again. No provider file mutations; quota/Trash unchanged. Runtime stopped, tmpfs credentials/test keys discarded, non-secret result volume retained.
- Full root race/vet, focused auth race/vet after final corrections, native Windows auth/DOM tests and rclone backend race/vet passed. Current versioned Windows helper built and used. See docs/RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md.
- Fresh-profile attended bootstrap, real confirmation/MFA/expiry cycles, persistent agent scheduling, real outbound-only NAT and ordinary rclone RW remain open. Full v1 is incomplete.

## 2026-11-16 — v118 kernel RO mode and Windows-agent mounted JWT rotation

- Added `-read-only` multi-file FUSE mode: kernel ro option, no live SDK writer, mutation approvals/actions rejected. Offline actual-kernel race tests require EROFS for six mutation classes and unchanged data manifest; existing RW mode preserved.
- Native Windows production mTLS-agent on localhost served a separate Linux consumer through Docker Desktop's private host gateway. Wrong server identity rejected; only consumer test PKI was provisioned, JWTs arrived over mTLS. No firewall/system-CA/service changes.
- Real RO FUSE read succeeded, an invalid local consumer credential caused uncached HTTP 401/EIO, Windows headless SSO renewed the working JWT, and a second pull restored that same block on the same kernel mount/open descriptor. Consumer PASS 139.49 seconds; native agent independently recorded two authenticated requests and clean shutdown.
- Auto-review rejected a writable attachment of the old fixture. Safer approved runtime attached it readonly and used a separate exact audit state/ledger copy. Original tree/manifest and 52,953,088-byte/140-op budget unchanged; audit reads advanced to 53,739,520 bytes under the copied 150-MB cap. No cloud file mutation or budget baseline reset.
- Full module race/vet (52.054s), kernel RO tests, auth compatibility and current CLI build passed. Linux live peak 28,807,168 bytes under 2 CPU/2 GiB/zero swap. Quota/Trash unchanged; consumer runtime stopped after terminal checks, source volume preserved. See docs/RW_V118_WINDOWS_AGENT_MOUNT_ROTATION.md.
- This proves controlled Docker Desktop cross-OS pull/hot reload, not Internet dual-NAT/mesh, unattended scheduling, fresh bootstrap or perpetual SSO. Ordinary rclone RW and full v1 remain incomplete.

## 2026-11-16 — v119 background agent renewal and periodic consumer sync

- Added optional browser worker to `auth-agent serve` and production `auth remote-watch`, with serial bounded attempts, backoff, cancellation and redacted status. The agent serves FileSource independently of browser activity. Watcher verifies changed candidates against the provider before atomic replacement; unchanged credentials are not rewritten and failures preserve the current file.
- Real native Windows background SSO → production Linux mTLS watcher recovered an actual uncached 401/EIO on the same RO FUSE mount/open FD, without manual renewal or a second pull. Coordinated consumer PASS 103.85s, native host PASS 148.85s; one background renewal, two authenticated requests. Only a separate test candidate was moved; working secrets untouched. No provider file writes/deletes.
- Earlier consumer PASS 215.94s had a host deadline failure because its stop receipt was not delivered. Preserved that run and corrected test lifecycle with authenticated automatic completion; no production completion route was added.
- Original v116 volume readonly, separate audit ledger 52,953,088 → 53,739,520 / 150,000,000 bytes; original tree unchanged. Linux peak 38,838,272 bytes, no OOM. Both tests returned 0 before idle runtime stop discarded tmpfs credentials.
- Added continuous-pull systemd template and operations guide. Full root/chunkfuse race/vet passed; Linux/Windows production auth CLIs rebuilt. Fresh bootstrap, expiry/MFA soak, installed scheduling, actual Internet NAT and ordinary rclone RW remain open. See docs/RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md.

## 2026-11-16 — v120 server-authoritative background renewal

- Browser-enabled agent now checks the current token using real profile GET. Actual 401 triggers one generation-aware refresh and one replacement check; TLS/network errors and 403/429/503 preserve credentials and back off without browser login. Usable fallback does not hide failed preemptive renewal.
- Real future-expiry synthetic Windows candidate → profile 401 → one background headless SSO → Linux periodic mTLS watcher → same RO mount/FD read recovery passed. Consumer 117.64s, native host 164.13s; exactly one observed profile 401, one browser renewal, two authenticated pulls. Working JWT untouched; this was not actual account-wide revocation.
- No provider file writes/deletes. Original fixture readonly, tree/manifest identical; audit ledger 52,953,088 → 53,739,520 / 150,000,000. Linux peak 38,060,032 bytes; tests exited 0, tmpfs credentials discarded after runtime stop, no OOM.
- Focused auth/CLI race/vet and concurrency/cooldown/fallback/failure classification tests passed; current Linux/Windows CLIs built. Persistent deployment, real SSO expiry/MFA, Internet NAT and full v1 remain open. See docs/RW_V120_SERVER_AUTHORITY_RENEWAL.md.

## 2026-11-16 — v121 bounded multi-file final publication

- Added `finalize-batch` with private completed-file/size/SHA manifest, whole-list preflight, clean-source requirement, at most two jobs and existing shared RAM/source-GET/network limits. Groups that cannot fit run singly. Cancellation is confined to batch commands; per-file durable results survive partial failure and uncertain POSTs are never replayed.
- Real production CLI published 33 MiB + 99 and 33 MiB + 4,195 bytes concurrently; fresh RO-adapter whole SHA-256 and three Range comparisons per final passed in 648.68s. All 68 immutable sources retained; no deletion. Observed reservation peak 48 MiB / 64 MiB and eight source GET permits; actual cgroup peak 239,046,656 bytes.
- Ledger 492,845,848 / 850,000,000 reserved bytes, 284 operations. Available quota decreased exactly 140,513,478 bytes (68 padded source blocks plus both finals). Test/CLI exited 0 before idle runtime stop discarded tmpfs token; no OOM.
- Preserved initial pre-upload SDK writer-classification failure and its local intents. Shared action classification now controls both upload approval and writer construction; regression test covers the mismatch. Service quota rejection occurred before the corrected test began; the same unstarted scope was verified before use.
- Unit/race tests cover preflight, key limits, simultaneous reservations, serialized larger reservations, partial failure, idempotence and no re-POST. Ordinary rclone RW, multi-GB files and full v1 remain open. See docs/RW_V121_BATCH_PUBLICATION.md.

## 2026-11-16 — v122 public-client overwrite contract observation

- Added explicitly gated native Windows read-only public-JS probe. Normal dedicated Chrome loaded 17 assets / 2,042,623 bytes in 7.07s; asset fetches omit credentials and reject redirects. No API bodies, DOM listings, cookies, headers or SSO URLs are persisted. Raw assets remain outside Git/releases.
- Current captured main upload functions use autoRename=true; no dedicated overwrite flow was identified in this snapshot. No new mutation contract or provider-wide absence is claimed. Ordinary rclone Update remains disabled while client-managed replacement/recovery is designed. No cloud file mutations. See docs/RW_V122_PUBLIC_CLIENT_CONTRACT.md.

## 2026-11-16 — v123 SDK client-managed replacement with retained backup

- Added journal-gated ReplaceWithBackup: expected-ID/original hash preflight, create-only candidate plus independent digest verification, three durable path reservations, two observed rename calls and independent target/backup verification. Completion archives support later independent generations. This is non-atomic, retains old content and never deletes/rolls back/replays uncertain POSTs.
- GET-only InspectReplacement reports proof flags without paths/secrets and never changes markers. Malformed/active transactions block restart. Stale expected IDs preserve completed receipts. Same-writer Remove now participates in the path claim, blocking deletion during replacement preparation.
- Real 65,549-byte → 131,109-byte replacement passed in 50.05s; fresh POST-forbidden client independently compared both versions. Exactly two session/file upload POSTs and two renames, zero deletion; no pending markers. Quota decrease 196,658 bytes equals both versions; runtime peak 18,812,928 bytes. Test exited 0, tmpfs credentials discarded, both cloud versions retained.
- SDK race/vet passed (8.231s), including both applied-then-503 rename outcomes, fresh-writer no-replay inspection, candidate corruption, history, stale IDs and Remove concurrency. Actual crash/recovery, large files and rclone Update integration remain open. See docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md.
- Complete root, chunkfuse (55.895s) and both rclone backend race/vet regressions passed; the v123 mocks also passed natively on Windows, covering receipt replacement/history filesystem behavior.

## 2026-11-16 — v124 experimental native rclone Update

- Added explicit replace_with_backup=false-by-default option to sberdisk_rw_test. Enabled Object.Update/Put(existing) uses the SDK's non-atomic retained-backup protocol. Stable provider IDs guard stale updates; fresh matching metadata atomically replaces the wrapper's delegate for concurrent readers. Uncertain writes expose high/low-level no-retry interfaces.
- Real paired Go plugin/host copyto replaced a 65,549-byte original with 131,109 bytes. Initial harness exited 1 on a listing assertion because nonfatal overview warnings were merged into stdout. No update was replayed: a fresh ordinary RO-backend verifier listed/downloaded both versions and compared exact bytes, exiting 0. Scripts now separate stderr. Full corrected writer script was not rerun.
- SDK Remove now blocks incomplete/corrupt replacement plans before path reservations exist, preventing failed-write cleanup from deleting the original. Fresh-writer corruption regression verifies zero deletion POSTs; committed separately as c725160.
- SDK and backend race/vet, Update contract/concurrency tests and shell syntax checks passed. Runtime peak 48,242,688 bytes under 2 CPU/2 GiB; no pending markers/deletion stages. Runtime stopped and tmpfs JWT discarded. Both cloud versions retained. Live FUSE Update, actual replacement crash/recovery and full v1 remain open. See docs/RW_V124_RCLONE_UPDATE.md.

## 2026-11-16 — v125 healthy native FUSE Update proof

- Added opt-in real native FUSE truncate/writeback/cold-RO test with authenticated loopback VFS statistics. The writer queue drained and SDK replacement completed; fresh cache-off RO mount verified both independent versions and EROFS.
- Initial harness exited 1 on an invalid assumption that kernel mount IDs cannot be reused. Preserved that attempt and corrected lifetime proof; a GET-only verifier completed the same RO mount in 18.09s without replaying writes. Original writer was reaped, RO process terminal before runtime stop.
- Stored 131,083-byte old backup and 98,333-byte new target; measured quota delta 229,416 bytes, no deletion. Runtime peak 72,921,088 bytes under 2 CPU/2 GiB, no OOM. Tmpfs JWT/RC credentials discarded. Production/failure recovery remains incomplete; see docs/RW_V125_FUSE_UPDATE.md.

## 2026-11-16 — v1.0 Torrent Storage backlog audit

- Added TODO.md and detailed torrent/release backlogs with the requested stable IDs: five P0, five P1 and two P2 tasks. Implementation, offline/live evidence and production acceptance are recorded separately; no full lifecycle task is declared complete from a historical subtest.
- Confirmed the existing SDK/ChunkFS/Transmission/finalizer/budgets/GC/auth foundations. The next independent P0 is automatic completion verification and finalization, using stock clients and the existing finalizer. Native FUSE Update already has bounded healthy-path evidence in v125.
- Recorded actual soft-delete quota behavior, unaccepted selective permanent purge, the still-active ChunkFS/ledger test caps, and separate approval gates for destructive and expanded live tests. Historical reports remain evidence of their exact scope, not current blanket readiness claims.

## 2026-11-16 — automatic registered-torrent completion and publication (P0-02)

- Added private durable completion queue and local-only register/enqueue/retry/status CLI. Stock Transmission download-done hooks reference pre-registered v1 metainfo; duplicate events cannot reset blocked/completed jobs. The owner namespace verifies every torrent piece across file boundaries, derives file SHA256 and persists seals before invoking the existing bounded batch finalizer. Open readers remain valid; writes/truncate/rename/unlink of sealed data are rejected, including after remount.
- Added bounded job/file/metadata/attempt limits, local flock/atomic fsync commits and generic-client producer support. Unknown final outcomes retain durable intents; explicit recovery uses GET-only RecoverFinal and never replays an uncertain POST. Sources and completed history are retained; no automatic GC or purge.
- Focused race/fault tests cover false/unregistered/duplicate events, corruption, queue limits, restart seals, concurrent mutation and applied/absent lost final receipts. New actual kernel FUSE + stock client + production CLI + SDK HTTPS mock passed with verified test CA (7.94s). Real single/multifile auto-finalization passed in 65.38s with independent ordinary-final bytes, existing FD read/EROFS and cold remount. Three finals total 184,021 bytes; quota delta 446,165 equals finals plus four retained 64-KiB source blocks. Runtime peak 31,137,792 bytes, 2 CPU/2 GiB, OOM=false; tmpfs JWT discarded after terminal processes/unmount.
- Fresh full root and chunkfuse race/vet and rclone backend/mockrw race/vet passed. Root's first run hit uncommitted draft Go files in ignored dist; nested-module isolation fixed traversal before the successful rerun. Final name preflight was added/tested offline after live, without replaying writes. Existing unformatted testdata probes are tracked in P1-05. P0-02 stays IN_PROGRESS for actual queue process-crash/shutdown acceptance; full v1 remains open. See docs/TORRENT_COMPLETION_ACCEPTANCE.md.
- Final review moved completed-file fsync under the Volume lock so it cannot hide poisoned/closed/cancelled state. A new regression passed with full chunkfs race/vet (27.264s) and repeated dependent chunkfuse race/vet (64.571s); production CLI rebuilt. The final kernel completion test checked fsync on its existing FD after final verification (8.04s). Changed source formatting and hook shell syntax passed. No live write replay was performed for these post-run hardening changes.

## 2026-11-16 — completion queue SIGKILL boundaries and blocked-job diagnostics

- Added test-only observers and actual owned-process SIGKILL at pending, sealed, final-intent, SDK-return, Volume-verified and queue-complete boundaries. Each fresh process restores the same namespace/queue/SDK journal/ledger, mounts real FUSE, compares independent source bytes and rejects writes with EROFS. Five cases complete; an unproven final intent remains safely blocked. No production fault switch, TLS bypass, source deletion or uncertain POST retry.
- Final offline six-case race matrix passed (16.622s package duration), full chunkfuse race/vet passed (81.003s). One real-provider matrix passed in 505.02s: zero recovery final calls after a prior intent, one first final call for each pre-intent cut. All five ordinary finals independently matched. Quota delta 205,415 bytes equals 30 retained padded source blocks plus five finals; reserved payload 718,645/30,000,000 bytes. Cgroup peak 28,499,968 bytes, 2 CPU/2 GiB, OOM=false. All helpers were terminal and six mounts absent before runtime stop discarded tmpfs JWT.
- completion-status now accepts an explicit registered infohash to return local state/counts/review flag without paths/metainfo/hashes/provider URLs or a worker/cloud-liveness claim. A redaction/no-retry/no-rewrite regression passed; the actual blocked queue was also inspected using the new CLI in an offline credential-free container with original evidence mounted read-only.
- Added a concrete blocked recovery runbook and updated the backlog. The SDK-return cut is after SDK success, distinct from v115 before SDK observation and from multipart/session-creation failure. P0-02 remains IN_PROGRESS for unknown-HTTP shutdown/quarantine; full v1 is not accepted. See docs/TORRENT_COMPLETION_CRASH_ACCEPTANCE.md.
- Final complete chunkfuse race/vet passed again after selected-status (82.947s), with the fresh CLI used by stock-client acceptance; changed Go formatting is clean.

## 2026-11-16 — unknown-response shutdown and fail-closed source GC

- Reproduced unsafe mock GC after GET-only final recovery with an SDK upload still quarantined: all five source blocks were deleted. Added local SandboxWriter cleanup admission and forwarded it through ChunkFS wrappers; GC now refuses before pruning/delete intent and the adapter checks again before removal. Any pending marker in the shared journal conservatively blocks cleanup. No marker is cleared; this is point-in-time admission under exclusive cooperating ownership.
- Added actual kernel FUSE shutdown tests withholding a verified-TLS final response after durable source checksum. Normal unmount cancels the worker; cold mount verifies source bytes/EROFS. Explicit GET-only retry completes an applied final or retains an absent one, without another upload connection or SDK marker changes. The applied mock proves zero source deletions. Worker shutdown now precedes final resource statistics.
- Full root, chunkfuse (82.624s), and rclone backend/backendrw/mockrw race/vet passed. Refined focused shutdown race test passed (4.221s; shutdown 8ms each). First live attempt failed before the boundary during first-source preparation (57.25s). GET-only postmortem (68.34s) found root present, missing source parents and an empty SDK journal; local pending intent and all evidence remain. Its runtime was stopped only after terminal test/audit and idle-process verification; tmpfs JWT discarded, no cloud cleanup/replay. Exact source failure remains undetermined; live shutdown is not accepted. See docs/TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md.
- A second independent bounded preparation failed at source verification (183.80s), preserving one committed block, a pending second source, staged records and empty SDK journal. Both exact 4-KiB cloud objects exist. Corrected test-only readback to use the metadata signed URL via the existing SDK whitelist; pending-source SHA-256 then passed GET-only through ordinary (34.10s) and unarmed gate (33.34s) transports. No source intent was cleared and no upload repeated. Extended fixed-label diagnostics to generic quarantined verification errors, with secret-bearing URL/redaction and EIO regression tests. Exact original failure remains unknown.
- Full chunkfuse race/vet after diagnostics/verifier changes passed (76.051s); focused redaction race (1.019s) and kernel shutdown race (4.019s) passed. Second runtime peak 25,575,424 bytes, OOM=false; terminal auditors and idle-process state were checked before stop discarded tmpfs credentials. All cloud objects and evidence volumes remain.

## 2026-11-16 — real held-response shutdown and writer-free cold completion

- Third independent bounded v128 fixture committed five 4-KiB sources, independently proved the applied 16,507-byte ordinary final, then normally unmounted while its SDK response was withheld after durable source SHA. Guarded owner-exit/reader-exit, blocked seal and retained SDK marker checks passed. The original writer test exited 1 at a later cold-source HTTP 502 (381.38s); this remains a failed writer-script result, not a green rerun.
- Added same-fixture GET-only follow-up with nil SDK writer, shared with both mock shutdown outcomes. Cold FUSE compared every byte and restored EROFS; explicit production RecoverFinal completed the queue without any available upload/delete capability, leaving the SDK marker byte-identical. Live follow-up PASS 21.79s. Bounded test-only retries apply only to unavailable reads/GET reconciliation; a successful byte mismatch fails immediately. Production retry policy is unchanged.
- Preserved all five source refs, final Verified=true, Pruning=false and one SDK pending marker. Reserved payload 98,550/5,000,000 bytes, cgroup peak 26,316,800 bytes under 2 CPU/2 GiB, OOM=false. No quota delta is claimed because the writer failed before saving its baseline/result. No real GC, purge, upload replay or expanded workload.
- Focused kernel race PASS 4.461s and complete chunkfuse race/vet PASS 92.907s. Idle runtime naturally exited 0 after its one-hour sleep, after both helpers were terminal; tmpfs JWT discarded. Credential-free network-none RO-volume audit independently confirmed complete queue/verified final, retained SDK pending and sources. General HTTP/2/session/mid-body crashes, retention/fairness, GC/purge and full v1 remain open. See docs/TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md.

## 2026-11-16 — bounded full completion history and active capacity

- Completed jobs no longer permanently consume all 64 active slots. The owner and full registration move only complete jobs into private bounded history, preserving full metainfo/seals byte-for-byte. Limits are 1024 receipts, 8192 file seals and 64 MiB serialized history; saturation retains active evidence and applies backpressure. No TTL/deletion, cloud cleanup or SDK quarantine release.
- Added durable version-2 binding before active-link retirement, exclusive hard-link/history fsync/active unlink/queue fsync, identical duplicate recovery and fail-closed conflict/corruption/symlink handling. Mount restores active and historical seals. Older queue-enabled owners refuse v2; upgrade owner and producer CLI together. Status exposes local archive/capacity counters. Worker avoids another idle metainfo parse and repeated full-history rescans.
- Focused history race PASS 40.400s; full chunkfuse kernel FUSE/stock Transmission/crash/shutdown race/vet PASS 135.609s initially and 99.363s after the processing-result optimization. Actual own-child SIGKILL after history link fsync/before active unlink, PID/terminal-exit verification and same-queue proof-preserving recovery passed under race (1.144s). Full metadata-only fixtures verify every history limit; this is not large provider-data acceptance.
- Real GET-only canary on a new local copy of v128 evidence PASS 17.02s: archived 473-byte proof unchanged, cold FUSE compared all 16,507 bytes and EROFS, 64 new local registrations fit and the 65th was rejected. SDK adapter had no writer; SDK marker unchanged, no cloud uploads/deletes. Production CLI aggregate/selected status passed. Copy ledger advanced by 20,480 GET bytes to 119,030/5,000,000, peak RAM 20,459,520 bytes under 2 CPU/2 GiB, OOM=false. Original volume RO audit confirmed old binding/no history unchanged. Terminal helpers/mount absence/idle state verified before stop discarded tmpfs JWT; evidence copy retained.
- Mandatory queue identity when opening namespace, unrelated-writer progress during final publication, long-term capacity retirement, live GC/purge and full v1 remain open. See docs/TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md.

## 2026-11-16 — namespace-enforced queue identity and durable seals

- Closed queue omission/replacement bypass. Namespace format v2 persists exact original queue path/random 128-bit ID and compact file ID/size/SHA seals before final POST. Loaded bound namespaces keep mutation admission closed until full queue attestation; create/write/truncate/fsync/rename/unlink and manual finalize/cleanup cannot bypass it. Missing identity is never regenerated; lost history or conflicting seals fail closed. Old format-1 owners refuse the guarded namespace even without queue flags.
- Added queue-bound kernel RO mounts that restore seals without starting a worker. Legacy namespaces migrate with the original queue; unbound/manual format-1 namespaces remain supported. Namespace saves retain guard fields/seals. Failed guard commit poisons the owner. This is not a security boundary against an operator rewriting private state.
- Focused completion race PASS 52.304s; full kernel FUSE/stock Transmission/history/SIGKILL/shutdown race/vet PASS 136.787s. Earlier fault setups now attest the reopened queue before processing; uncertain-outcome/no-second-POST assertions remain unchanged. Root SDK/ChunkFS/rclone source unchanged.
- Real independent-copy v128 canary PASS 30.61s: RO read without worker, queue omission in RO/RW refused, missing ID refused without recreation, correct RW remount restored EROFS and all 16,507 bytes. Full proof/SDK marker/namespace guard unchanged. SDK had no writer; cloud mutations 0. Copy ledger 98,550→139,510, precisely 40,960 source GET bytes; canary-recorded cgroup peak 27,234,304 bytes under 2 CPU/2 GiB.
- Actual old CLI mounted the legacy copy and exited 0 after normal unmount, then refused migrated state with invalid namespace. New CLI refused missing queue and mounted correctly in RO with original queue; normal exit 0, no extra source payload. All owned handles terminal before replacements; original v128 RO audit remained unmigrated/unchanged. Idle runtime stop discarded tmpfs JWT, OOM=false; no GC/purge, new cloud object or upload replay. Mutation fairness, long-term retirement and broader production gates remain open. See docs/TORRENT_COMPLETION_BINDING_ACCEPTANCE.md.

## 2026-11-20 — staged source verification groundwork

- Shared block snapshot helper now verifies immutable source hashes, overlays SHA-checked acknowledged stage records in write order, and preserves sparse zeros for sequential/parallel source streams and ordinary ReadAt.
- Added opt-in staged verification stream and revision guard; clean-only completion and normal final publication remain unchanged. Stream owner pins, read-ahead limits and namespace GET/RAM reservations retained.
- Real local disk staging, restart, overlapping writes, sparse reads, record corruption rejection and revision invalidation pass under race detector; full ChunkFS race suite passed. Validation and unverified live-provider limits: docs/STAGED_VERIFICATION_SNAPSHOT.md.

## 2026-11-20 — early staged completion integrity preflight

- Completion worker validates bounded pending torrents (aggregate <=4 MiB) using SHA-checked staging overlays before completion-driven cloud uploads, rejecting incorrect torrent callback data without consuming cloud mutation attempts. Larger jobs retain unchanged incremental flush/clean-read behavior.
- Keeps authoritative journaled staged upload, cloud verification, clean verification, durable seal, final upload and cleanup sequencing. No new POST retries or independent mutation endpoints.
- Added real-local-disk negative-case three-attempt proof of invalid staged torrent refusal with no source PUT, no stage pruning and a blocked queue. Focused race regression covers staged checkpoint/resume and cross-file complete/final. See docs/STAGED_COMPLETION_PREFLIGHT.md.

## 2026-11-20 — staged-completion full SDK/FUSE and bounded live acceptance review

- Full completion-family `-race` (241.993s) and vet passed. Stock Transmission, production SDK HTTPS loopback, actual kernel FUSE, final/GC/purge and cold reads passed for three files/two jobs/four source objects.
- One fresh, separately bounded live SberDisk staging-progress actor failed during local manifest observation after 131072 bytes of reserved payload and two attempts. Original local evidence and cloud scope retained, no replay or deletion; genuine live acceptance NOT claimed. The later fresh Linux volume invocation was policy-blocked before a run and its unused volume was removed. Temporary copied token deleted. Details: docs/STAGED_VERIFICATION_LIVE_ACCEPTANCE_2026-11-20.md.

## 2026-11-20 — explicit no-PUT staged verification regression

- Added a standalone real-disk staged completion piece reader with a counted immutable Store wrapper: correct cross-piece staged bytes verify SHA-256; altered metainfo fails `ErrCorrupt`; **zero** `PutOnce` invocations in both cases. The production namespace identity gate was intentionally not widened to accept arbitrary Store wrappers. Queue-level three-attempt no-final/no-stage-prune test remains. Both focused `-race` tests and integration-module `go vet` pass.

## 2026-11-20 — bounded staged overlay rejects invalid ranges

- A large (>32 MiB) four-worker staged-snapshot race test exposed a missing range guard: a malformed journal descriptor crossing the immutable block boundary panicked during overlay. The shared overlay now returns ErrCorrupt before reading/writing bytes on negative, zero or out-of-bounds ranges. Validated on real local disk with 34 ordered 1-MiB blocks, overlapping local stage writes, tamper detection and repeated corruption refusal, without exposing unverified bytes.
- The retained failed real-provider staging scope was inspected read-only: one pending and one registered job, 131072/20000000 bytes reserved for two attempts, 34 staged records, one remote block reference and no final. No provider mutation/replay/cleanup. Full local race and FUSE integration checks recorded separately.

## 2026-11-20 — limit damaged staging file reads to declared length

- Shared overlay reads at most the acknowledged record length plus one byte, instead of loading arbitrary on-disk file sizes into memory before validation. Exact SHA-256 and size checks remain mandatory. A real disk test grows a three-byte acknowledged record into a 128-MiB sparse file and verifies ErrCorrupt without exposing its bytes; the complete ChunkFS race suite and vet pass.

## 2026-11-20 — staged snapshots fail closed after journal flush

- Regression test proves an open staged-verification snapshot refuses stale local records with ErrCorrupt after a concurrent Sync makes a new verified immutable block and prunes its acknowledged staging payload. The caller-visible revision changes, the stale stream yields zero unchecked bytes, and a newly opened clean stream verifies exact original bytes. Full ChunkFS -race and vet pass. No provider mutation needed for this real-disk proof.

## 2026-11-20 — bounded staging validation on volume reopen

- The same size-limited SHA-256-checked staged record reader now serves both snapshot overlays and volume manifest validation at startup. A real-disk test truncates the acknowledged four-byte record to a 128-MiB sparse file, closes the original owner and verifies reopening rejects the corrupted record with ErrCorrupt while preserving all on-disk evidence. Full ChunkFS race suite and vet pass.

## 2026-11-20 — bounded journal integrity validation at volume reopen

- Reused the exactly-sized, SHA-256-verified staging record reader when opening a persisted volume, so startup validation cannot load an arbitrarily enlarged stage file into memory. A real on-disk test reopens a volume after a 3-byte journal record is expanded to a 128-MiB sparse file; reopen fails with ErrCorrupt and preserves the original file for review. Full ChunkFS `go test -race -count=1` and `go vet` pass.

## 2026-11-20 — fresh post-hardening stock/kernel acceptance

- After bounded staging and reopen validation changes, repeated real Linux kernel FUSE + stock Transmission + production SDK HTTPS loopback full lifecycle under -race: PASS 20.39s; three ordinary final files, two jobs, four owned source objects, verified automatic soft-delete/purge and fresh cold read-only range. The completion staged preflight race check and FUSE module go vet also pass. This is local API emulation, NOT a new real-provider run. The previous live scope and ledger remain untouched.

## 2026-11-20 — cancellation-safe completion error classification

- A real-local-disk completion fixture with an immutable source GET interrupted mid-read reproduced incorrect `ErrCorrupt` wrapping for both `context.Canceled` and `context.DeadlineExceeded`. Completion verification now returns the interruption and closes the source stream without falsely asserting a SHA/piece mismatch. Actual corrupt pieces and short files remain fail-closed. No PUT, retry, durable journal or publication behavior changed.
- Both explicit interruption tests pass with `-race`; the full `TestCompletion*` race suite passes (236.211s), as do integration `go vet` and an independent production SDK + HTTPS-loopback + kernel FUSE + Transmission/GC/purge/cold lifecycle under `-race` (18.89s; three files, two jobs, four source objects). This is offline SDK acceptance, not a live SberDisk mutation.

## 2026-11-20 — distinguish transient provider GET from actual torrent corruption

- Clean and staged completion verification previously wrapped any failed source read in `ErrCorrupt`, even when a transport layer reported temporary unavailability. An on-disk committed-block fixture with a deterministic failing GET reproduced the false corruption flag in both modes. The piece verifier now preserves provider/transport/cancellation errors without attaching `ErrCorrupt` unless the stream or piece SHA check itself detected corruption (or the reader failed to progress/returned the wrong length).
- No cloud PUT, final publication, or cleanup is attempted by this change. Both new transient-GET and prior cancellation/deadline regression tests pass with `-race`; integration `go vet` passes. The full completion-family `go test -race -count=1 -run TestCompletion` suite passed in 249.991s. The separate staged cross-file first-byte integrity regression is committed as `3fd6ddc`.

## 2026-11-20 — bounded durable volume manifest I/O

- Volume open and recovery now reject manifest files larger than 64 MiB before loading their bodies. A common bounded durable JSON helper also rejects non-regular or concurrently changed files rather than accepting torn state. Manifest persistence uses the same size bound, so successful writes remain reopenable; a pre-rename manifest-budget refusal preserves the healthy old manifest rather than poisoning the owner.
- Real local disk proof: an existing volume with acknowledged staged bytes refuses a 64-MiB-plus-one sparse manifest without losing its files or resetting state; restoring the original manifest reopens and reads exact bytes. Tests also prove writer-side serialization respects the reader's bound. Full ChunkFS race suite and `go vet` pass; staged completion FUSE regression and integration `go vet` pass. No actual provider POST or deletion was executed.

## 2026-11-20 — bounded transfer admission ledger on restart

- The 4096-byte limit already used by explicit transfer-budget increases now applies to initial ledger reopening and to atomic journal persistence. A damaged or non-regular transfer-budget.json fails closed without allocating its entire on-disk content or silently resetting prior cloud payload reservations. A too-long scope cannot create a ledger that later cannot be reopened.
- Real disk tests preserve a checkpoint with 4096 reserved bytes and one durable attempt, reject an enlarged 128-MiB sparse journal, then explicitly restore the saved JSON and verify exact unchanged budget/attempts. Full ChunkFS `-race` and vet, staged completion integration `-race` and integration vet passed. No provider POST or deletion was made.
