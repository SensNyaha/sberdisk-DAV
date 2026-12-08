# Maintainer notes — pre-v1, read-only rclone and experimental chunkfs

This repository originated from the supplied, verified Go starter. Do NOT
overwrite the working source or mistake it for an empty skeleton.

Read in order:
1. PROMPT_FOR_CODING_MODEL.md (target full v1 acceptance contract)
2. docs/API_FINDINGS.md (observed endpoints and unknown mutation schemas)
3. docs/ARCHITECTURE.md
4. docs/IMPLEMENTATION_PLAN.md
5. SECURITY.md
6. README.md and CHANGELOG.md (current implementation, tests and gaps)

Maintainer workflow:
- Continue real-API development within independent disposable scopes;
  preserve uncertain-operation evidence. On 2026-11-18 the user expanded the
  active goal: "разрешаю полный read-write при работе с реальным API" and
  "удаляй всё, что требуется по логике проверок". This authorizes necessary
  cleanup/deletion/purge of our owned disposable test objects without another
  per-target consent question. Prepare exact bounded target/ID/hash plans,
  verify finals/live references/ownership, and never replay unknown POSTs.
  On 2026-11-18 the user additionally authorized payload as large as needed;
  do not ask again about test payload increases. Keep each actual run bounded
  by a concrete reviewed plan, persist cumulative spend/attempts without reset,
  and respect technical/object safety ceilings until explicitly changed in code.
  Do not repurpose/replay an already consumed action or touch unrelated data.
- Follow TODO.md priority/dependency order: P0 torrent storage first, then
  P1/P2. Use stock Transmission; do not build a new torrent client.
- Commit each reviewed block of changes promptly, including its validation
  and material limits. Never include private runtime data or credentials.

Latest 2026-12-08 P0-04 follow-up: the live 4 GiB actor published its final and
passed independent GET-only final/source review, then timed out during the full
cold FUSE SHA. Do not replay the actor. A separate opt-in GET-only audit is now
bound to its retained plan SHA, exact final ID/size/SHA, and queue/namespace
digests; it uses the original cumulative ledger and a mutation-blocked SDK
client, then requires cold range/full-SHA, EROFS and unchanged queue/namespace.
Read-only FUSE opens the completion queue in review-only mode. The authorized
tmpfs token was verified present with mode 0600. First live reader used small
`cat` reads and was stopped after 64,094,208 bytes in 4m; preserve ledger
spend. The v3 1 MiB-block reader then stopped at its 90-minute read deadline
after 4,233,101,312 / 4,294,967,259 bytes. Partial SHA was
`d577940af430a32823f6253ab0bb61014ac86bd2a240027f789aa2d6e496e87f`; full SHA
and EROFS were not proven. Its original 96 GB ledger is preserved at
50,247,139,217 bytes / 14,096 ops (no reset/refund); the exact test mount and
scope/cgroup are gone. Production `/mnt/sberdisk` remains the original
read-only `sber: fuse.rclone` mount. A permission-denied pre-exec attempt did
not start the test or change the ledger. The GET-only v4b continuation passed
in 4868.77s: all 4,294,967,259 cold bytes matched SHA-256
`8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`, three
ranges passed, and EROFS held. Exact plan SHA, final ID/size/SHA, queue digest,
and namespace digest matched; the SDK rejected mutations. The ledger advanced
without reset/refund from 50,247,139,217/96,000,000,000 bytes and 14,096 ops to
54,542,204,780 bytes and 18,195 ops. Independent teardown found the scope and
cgroup inactive/absent, test mount absent, and the same production RO PID
2123201 and `/mnt/sberdisk` mount. Invocation `e1bbc5784cf9444183f85364d50a15dc`,
binary SHA-256 `6f5e69c3ee492f49bce86a95777fa90931a34d49d9e289ae3e4f2a44c81b899f`.
Never restart the writer actor. See docs/ORDINARY_LARGE_FILE_TIER.md.
The FUSE-required Ubuntu CI job also repeats the queue-bound read-only mount
regression five times under `-race` and requires explicit PASS lines; it checks
the exact queue and namespace digests before and after the mount.

Latest VPS checkpoint (2026-11-28): fresh native 512 MiB stock on `70a012b`
PASS4498.73s, full final/all507 source ID/SHA, cold RO/EROFS, peak206229504B.
Separate normal rclone full536870875B/SHA PASS61s; ledger7419821932/12GB/3669,
no reset. Actor terminal, production RO PID2123201 unchanged. Explicit large
GCv4/purgev2 modes support reviewed caps up to16GiB, legacy limits unchanged.
Full ChunkFUSE race269pass/97opt-in skips PASS1488.683s/vet/build, native
focused unit PASS6.690s, old70a parser refusal racePASS1.061s. Normal and
GET-recovered startup windows2h for large modes/10m legacy. Separate original
retained consumer cace7de544d6463e9f74994e3277c00b confirmed507GC+507purge,
quota+1063256064, oldFD/fullcold536870875B/SHA/EROFS, receipts508exact,
no refs/records/pending, bothowners exit0/mountabsent/OOM0/peak66347008.
Whole actor remains FAIL: controller used unregistered rclone cat. Never
rerun it. Separate fresh GET-only copyto241bc84af4b645c1a13e27672b242629
PASS61.74s, same finalID1513647636/fullSHA, all2046files exceptbudget exact.
Latest ledger14393159199/20GB/15306, both reservations retained. New local
one-owner lifecycle1373ac6 passes33MiB race242.77s/112MiB832.50s/vet;
native offline race256.16s,1CPU/2GiB,peak777957376/events0,credentials hidden.
Fresh real1GiB started19:48:45UTC and FAILED2904.52s at27.5%, unit
sberdav-one-owner-live1g-b98a4623c0668c95.service / invocation
a805268248954b70a3b7a4d85aa73213 / initialPID2424194. Scopev151lifecycle_b98…,
one originalRWowner,4MiBblocks/192MiBstage,1job/1024sources/4GiBsourcecap,
64GB cumulativeledger,prepaid9663676379B/4099ops (no refund),1CPU/2GiB.
Failure20:37:04UTC: upload_preflight/http0/uncertainfalse/cause transport;
exact underlying type unknown. SDK no-dispatch marker released correctly;
jobregistered/no final/GC/purge,375refs/375matchingreceipts, pending0.
Independent root local audit:3424files,3037stagedSHA/49741825bytes,
ledger13572767707/64GB/5031 incl9663676379/4099unusedobserverprepay,
no refund/reset, mount/cgroup absent/allhelpers terminal,peak174264320/events0.
ProductionRO unchanged. Preserve this failed actor; never replay/restart it.
Observer: /var/lib/sberdav-v1-lifecycle1g-b98a4623c0668c95-live/observe.py.
Preserve prior failures. See docs/VPS_KERNEL_PREFLIGHT.md.

New 2026-11-29 candidate: sequential publication reads >32MiB now use
bounded1MiB windows after successful adjacent16–128KiB reads; every hit
fresh ID/revision/originalreceipt, sharedRAM16MiB default unchanged, no disk
cache/provenanceTTL or mutationretry. SDK/TLS negativecontrol old32GETvsnew5;
native SDK race6.578s/peak559255552/events0. Actual revision-backed kernel
stock→final→GC/purge→cold Docker224.48s, native265.79s/inv270b94f385604040a994c28b16addcc6,
cold33554469B/fullSHA/EROFS/34GET,peak773169152/events0/mountsabsent.
Final root ChunkFS race59.649s; final FUSE fullrace1417.772s/270pass100skip,
vet/buildPASS. Firstfull1418.192s had one flaky negativeSHAfixture ("0"+sha[1:]
can be unchanged); test-only2a61986 fixesit,64race39.605s/fivezero-prefixcases.
All original FAILs retained. Candidateowner SHA fb6948c25427e7bfc4f567ec6d7cbd8bdfa60ce5d7086f750f5488b9c2d18f21.
Separate actualAPI nilwriter kernel prefix canary PASS70.31s/inv277adb602872451e9019b8f958cb9d00:
16MiB+2x32KiB/seedSHA/EROFS,111hits16misses,16973824payloadB/162ops,
peak38006784/events0/ownerexit0/mount+cgroupabsent/all2046filesexceptbudgetexact.
Old512 scope latestledger14410133023/20GB/15468, no reset/refund; productionRO
unchanged. Not full512 recheck or before/after speedup proof; failed1GiB untouched.
All runtimes terminal, actions consumed. Private artifacts dist/published-sequential-window-wip/;
next separately review fragmented-stage headroom and
upload-preflight diagnostics/resilience. See docs/PUBLISHED_SEQUENTIAL_READS.md.

Implemented (updated 2026-11-20; historical notes below are not the current API inventory):
- Real two-stock staging fairness on c27cb19: write/fsync/read of the second
  file with20 staged records on the first, three automatic finals. Initial
  second planner refusal retained (771.42s). Independent nil-writer review
  PASS195.81s: nine sources, three final IDs/full507249B/cold RO/EROFS,
  original evidence except ledger exact, ledger3930046/20M/77. Both runtimes
  exited/mount absent/OOMfalse/JWT discarded. Full baseline race373/69skip
  PASS953.595s/vet/build. See docs/ORDINARY_LARGE_FILE_TIER.md.
- Split-pass real256MiB owner confirmed20 more sources, then session timeout
  FAIL1653.38s. Job blocked/attempts3/no final, 288 receipts, 166 staged
  records/17825755 bytes/25 blocks, Volume and SDK pending1. GET-only audit
  PASS72.97s: predecessor provider ID/size/SHA and exact pending SHA from
  three staged records, target absent in parent listing. Keep unknown POST
  and both markers. Ledger1889533952/6GB/901, all other evidence exact,
  runtimes exited/mount absent/OOMfalse/JWT discarded. See large-file report.
- Retained256MiB resumed with64MiB stage to100% and normal callback, seed
  21757915/73662427 bytes. Old worker hit combined pass deadline in1839.33s,
  job pending/attempts2/no final, 268 exact receipts/Volume+SDKpending0,
  403 staged records/41664475 bytes/45 blocks, ledger1780482048/6GB/849.
  Same helpers exit0, mount absent/OOMfalse/JWT discarded. The split-pass
  build recovered a paced deadline offline, focused race48.666s, stock256
  fullSHA/254 sources/cold/EROFS PASS520.90s, full race373/69 gated skips
  PASS923.811s/vet/build. See docs/ORDINARY_LARGE_FILE_TIER.md.
- Retained 256MiB stock with32MiB stage reached92.0%. Close drained beyond
  the controller deadline, engine exited/OOMfalse, pre-exit unmount unproven.
  Ledger1648361472/6GB/786, 248 exact receipts/SDKpending0, Volume pending1,
  registered/no final, 346 SHA-verified staged records. Nil-writer startup
  with 20s window hit signed GET deadline, original state preserved. New
  bounded60s window passed paced2MiB race31.23s, focused32.751s/vet/build,
  and real exact GET+FUSE/EROFS PASS52.56s. Exact reconciliation, 9 records
  pruned, SDK/queue/resume bytes exact, ledger1652555776/6GB/788, mount
  absent/runtime exited/OOMfalse/JWT discarded. Keep the failed writer.
- Third 256MiB retained nil-writer kernel piece audit PASS1702.95s,
  775/1024 pieces/203161600 bytes verified, 65273819 bytes missing and
  EROFS. Ledger1361051648/6GB/649 after107 reads, all other original bytes
  exact, mount absent/runtime exited/OOMfalse/JWT discarded. Original actor
  remains failed. See docs/ORDINARY_LARGE_FILE_TIER.md.
- Immutable FUSE/rewrite/serial and read-ahead source GETs now share the
  budgeted one-retry signed502 policy. Prior clean full FUSE baseline371
  named pass/69 gated skips/race1075.157s, vet/build. New code ChunkFS and
  SDK race49.679s/23.022s, focused FUSE/stock/crash race30.416s/vet/build.
- First 512MiB live stock run stopped at20.4% with session unexpected_eof
  and FUSE EIO. Nine owned blocks,717 staged records/67092480 bytes, pending
  Volume block and SDK v2 without source SHA retained, registered/no final.
  GET-only audit PASS35.86s: staged digest/seed and pending reconstruction,
  one verified control and pending name absent in parent listing. Ledger
  39845888/12GB/19 to44040192/12GB/21, all other bytes exact. Both runtimes
  exited/no OOM/mount absent/JWT discarded. Prior session remains unresolved.
  Current CLI nil-writer startup then refused exact pending404, PASS39.67s,
  ledger46137344/12GB/22 with all other evidence byte-identical. No mount,
  stopped runtime/OOMfalse/JWT discarded; no upload replay.
- Explicit 512MiB ordinary/12GB cumulative test tier. SDK loopback
  512MiB PASS3.80s and stock/kernel independent536870875-byte final/649
  sources/cold RO offline PASS1194.71s, sampled namespace68227072 bytes,
  estimated payload8527085495. Focused 512 guards/rotation/stock/plan race
  140.706s with ChunkFS49.364s/SDK23.403s, vet/CLI/helper pass. Final live
  tier acceptance remains open. See docs/ORDINARY_LARGE_FILE_TIER.md.
- FUSE EIO logging identifies operation and fixed cause without private
  values. Actual kernel corrupt-stage pressure reproduces write/EIO and
  unchanged manifest, focused race32.749s plus vet/CLI. Third 256MiB
  retained scope serial cold read stopped645.36s at29 current block
  reads on projected deadline overrun. Ledger1136656384/6GB/542, all
  other evidence byte-identical, helpers/runtime exited/no mount/OOMfalse/
  JWT discarded. Full cold piece audit needs a longer pass.
- Real multipart first-byte cut PASS131.87s/host138.55s with independent
  same ID/revision/full16507 bytes before and after actual SIGKILL. Fresh
  nil-writer FUSE original bytes/EROFS, pending3 unchanged/job blocked,
  zero new final calls. Ledger114934/5M/24 plus33016 observer reservation,
  used quota+36987, five source receipts, peak29421568, mounts absent/same
  helpers terminal/runtime exited/OOM=false/JWT discarded. Retain scope.
- Third real 256MiB stock attempt FAIL1994.70s/host1994.88s at75.6% on
  application EIO, exact cause unknown. Job registered, manifest pending0/
  final0, 107 current/95 retired and 202 matching receipts/pending0. Host
  verified 369 staged records/32882688 bytes against digest and seed.
  Resume retained, ledger1075838976/6GB/513, peak167895040, no mount,
  helpers terminal/runtime exited/OOM=false/JWT discarded. Any later
  continuation retains the failed actor and exact evidence without reset.
- Exact multipart first-byte test checkpoint offline PASS3.19s. Holds
  the verified TLS callback until independent provider ID/revision/full
  SHA proof, actual SIGKILL, then nil-writer FUSE original bytes/EROFS and
  exact pending3/blocked/no new final calls. Adjacent crash race54.582s,
  vet/helper build PASS. Fresh live observer has 24 metadata visibility
  probes and separate33016-byte payload reservation. Prior real FAIL404
  retained. See docs/ORDINARY_PUBLICATION_RECOVERY.md.
- Large clean torrent piece verification now uses ordered block read-ahead
  above32MiB with blocks<=2MiB. Reserve24MiB shared RAM, same GET gate, source
  pin until workers finish, preserve read/close errors. ChunkFS race34.258s,
  focused FUSE race669.491s, offline 256MiB stock/full SHA/335 sources/cold
  PASS605.69s, vet/CLI build PASS. The current real 256MiB actor started
  from the earlier sealed build. See docs/ORDINARY_LARGE_FILE_TIER.md.
- Independent real parallel GET audit of the retained 256 MiB final and
  all344 current/retired sources PASS928.11s. Provider IDs, sizes and SHA
  match original receipts. Cold nil-writer kernel three32KiB ranges and
  EROFS PASS, full audit979.52s, non-budget evidence byte-identical,
  ledger4808769388/6GB/2663, peak40230912, mount absent/helper terminal/
  runtime exited/OOM=false/JWT discarded. Original stock actor remains
  failed. Fresh uninterrupted real acceptance remains open. See
  docs/ORDINARY_LARGE_FILE_TIER.md.
- The exclusive dry-run GC planner now performs up to four source proofs
  within the network gate and an 8 MiB block window. Observe before/after
  ID/size and full SHA for each. On error cancel/join peers, no partial
  plan. Race148.112s with
  GC/purge/stock, vet/CLI/helper PASS. Prior real serial audit stopped at
  875.42s on projected deadline overrun, ledger3810525073/6GB/1624 and
  non-budget proof exact, runtime exited/no OOM/no mount/JWT discarded.
  Offline 256MiB stock/kernel/full SHA/335 sources/cold PASS601.31s.
  Separate parallel real audit retains this ledger. See
  docs/ORDINARY_LARGE_FILE_TIER.md.
- Separate continuation of the retained 256 MiB verified job published
  the first final in 555.19s with bounded read-ahead, 344 old receipt bytes
  unchanged and one final receipt. Ledger3351248822/6GB/1348, pending0,
  peak87969792, owner terminal/mount absent/runtime exited/OOM=false/JWT
  discarded. No Transmission/replayed POST/cleanup. The mounted queue now
  gives verification and publication independent 30m passes with durable
  seals and deadline logging. Focused race63.362s, vet and build PASS.
  Separate independent GET/cold review and healthy live tier remain open.
- Real 4 KiB final admission PASS81.78s, 47 verified TLS connections.
  Exhausted ledger16384/16384/5 preserved manifest/source ID and receipt;
  independent GET found no final. Exact local increase to32768 preserved
  spend and admitted the first final. Independent ID/SHA and ledger
  32768/32768/14 passed, SDK receipts2/pending0, no cleanup. Runtime
  exited/OOM=false/JWT discarded. See docs/TODO_TORRENT_PIPELINE.md P0-05.
- Second 256 MiB stock actor failed after verification in 4702.22s. The
  original sealed job blocked exactly at the 30-minute callback boundary;
  no exact cause logged. Staging empty, 344 owner receipts, no SDK pending
  or final intent. Ledger2277507072/6GB/1088, peak172183552, helpers exited,
  mount absent/OOM=false/JWT discarded. Retain the actor and continue
  from the exact reviewed verified job only. Full live tier remains open.
- Kernel staging ENOSPC on a private 32-page tmpfs verified before record
  and before manifest write/rename. Original ACK bytes remain readable,
  same FD retries after release, fsync/reopen and cumulative ledger pass.
  Zero Store attempts during failure. Only definite pre-rename ENOSPC
  permits immediate retry. Old build reproduces both EIO cases via overlay.
  Focused kernel race 4.093s and ChunkFS race 32.149s, vet, CLI build and
  Windows cross-build passed. Live SSD/endurance criteria remain open.
- First fresh real 256 MiB stock actor `2cc032e` failed at 74.9%/1717.97s
  on HTTP502 after matching 2-MiB SDK receipt. State pending, 203 receipts,
  SDKpending0, 99 current+103 retired, 280 staged records, job registered and
  no final. Original ledger 1065353216/6GB/508. Separate actual CLI nil-writer
  RO mount recovered exactly the pending block and EROFS/SHA in 40.05s,
  one GET. SDK/queue byte-identical, latest ledger 1067450368/6GB/509.
  Both runtimes exited, mounts absent, OOM=false, JWT discarded. Preserve
  the failed writer, never replay it. Full fresh real acceptance still open.
  Staging fixes 65e5967/b29bb8c reduce offline owner traffic to 3334537180
  and sources to 353 in 618.58s. See docs/ORDINARY_LARGE_FILE_TIER.md.
- Ordinary explicit cap 256 MiB and cumulative ledger up to 6 GB. The
  268435419-byte stock/currentCLI/kernel case passed offline with 2 MiB
  blocks in 689.37s, full independent SHA/417 source objects/cold RO/EROFS,
  owner application bytes 3739287516 and peak sampled state 34131968. The
  alternate 4 MiB block case also passed but spent 5058396124 bytes before
  review. It served only as an offline comparison. Loopback SDK streamed
  exact 256 MiB and full SHA in 2.01s. New scoped real acceptance follows.
  See docs/ORDINARY_LARGE_FILE_TIER.md.
- Unverified ordinary final recovery settles residual pending3 only after
  exact original receipt2/attempt/owner/ID/size/SHA and fresh full GET plus
  close identity proof. Real v141 test reconstructed the pending marker from
  the actual upload, SIGKILLed before Volume verification and passed read-only
  restart in 130.72s. Same final and 16507 bytes, five sources, six receipts,
  zero pending and no new uploads; ledger 131441/5M/29, used quota +36987.
  Mount absent, helpers terminal, runtime exited/OOM=false/JWT discarded.
  Original harness read failure preserved; both scopes consumed. Root and
  rclone race/vet, focused kernel race44.375s and vet/build PASS. Exact SDK
  unlink cut and unconfirmed outcomes remain open. See
  docs/ORDINARY_PUBLICATION_RECOVERY.md.
- Real ordinary early request SIGKILL in two independent v140 scopes. The
  session response cut passed in 124.20s. The multipart body cut passed in
  181.34s with source prefix32768/65573 and TCP ACK delta33215. Fresh
  nil-writer kernel FUSE recovered all source bytes and denied writes. Both
  unverified intents and pending3 markers stayed blocked, no new POST, and
  independent GET found empty output directories. Session ledger114934/5M/24,
  quota used +20480. Body ledger409674/5M/72, quota used +69632. Retain both
  scopes and do not replay. Mounts absent, runtimes exited/OOM=false/JWT
  discarded. Offline kernel regression and both new cuts PASS47.683s, vet.
  See docs/ORDINARY_PUBLICATION_RECOVERY.md for limits of TCP evidence.
- Real ordinary SIGKILL after successful multipart and before durable owner
  receipt PASS98.14s, fresh v139 scope. Independent GET before/after verified
  same provider ID/revision and all 16507 bytes. Nil-writer FUSE reopened the
  original sources, EROFS enforced, pending3/unverified intent stayed intact,
  job blocked with zero new uploads. Ledger114934/5M/24 plus 33016 observer
  reservation, five sources and final retained, quota used +36987. Original
  v138 first-byte trial failed on 404, later read-only rclone matched original
  bytes, with the failure retained. Both runtimes exited, no mount, temporary
  JWTs discarded. Final offline kernel race matrices and new cut PASS35.498s,
  vet PASS. The subsequent real session/mid-body acceptance is above. The
  pre-SDK applied response cut still needs exact acceptance. See
  docs/ORDINARY_PUBLICATION_RECOVERY.md.
- Ordinary file test cap up to 128 MiB and explicit cumulative ledger up to
  2 GB. Defaults remain 100 MB/file and 500 MB/ledger. Real stock/actual CLI/
  kernel FUSE with virtual seed published 117440549 bytes and passed full
  independent SHA/92 source IDs/cold ranges in 1193.26s. 57 current and 35
  intermediate blocks retained. Measured quota used delta 310378533, peak RAM
  154816512, sampled state peak 16883712, ledger 1358954607/2GB/671. SDK pending
  zero, same helpers terminal, mount absent, runtime exited/OOM=false/JWT
  discarded. Do not replay the fixture; private plans remain ignored in dist.
  Offline stock kernel PASS195.00s. Larger tiers, transfer interruptions and
  endurance remain open. See docs/ORDINARY_LARGE_FILE_TIER.md.
- Ordinary-layout real completion matrix passed six actual FUSE-owner SIGKILL
  boundaries in 459.88s. Five jobs complete with original provider ID/receipt
  and bytes, one safely blocked before the upload. Two initial uploads during
  early recovery, zero late replays. Sources retained, no delete/purge for
  crash fixture. 735152/30M aggregate reserved, 159 attempts. Same helpers
  terminal, mounts absent, runtime exited/OOM=false/JWT discarded. Legacy and
  ordinary loopback kernel race matrices PASS32.556s, vet/build pass. Real
  mid-session/mid-body/lost-reply ordinary recovery and large/endurance remain
  open. See docs/ORDINARY_PUBLICATION_RECOVERY.md.
- User approved the exact four-source ordinary test cleanup in review
  205271c1... . Real current-CLI mounted automatic GC/purge passed in 235.03s.
  Exactly four original chunks were purged, with 262144 bytes returned by
  provider quota evidence. All three original final IDs/SHA and cold
  final-only RO/EROFS passed with zero source refs. A separate nil-writer
  run of all four completed recovery CLIs passed in 118.41s. Non-budget
  evidence stayed byte-identical and the cumulative ledger is now
  4595323/20M/211. All runtimes exited/OOM=false/JWT discarded. This review
  is consumed. See docs/ORDINARY_PUBLICATION_RECOVERY.md.
- New CLI multi namespaces default to namespace3/files with a separate original
  completion queue, explicit publication binding capability and sealed original
  torrent paths. Whole-list target GET preflight precedes first final intent;
  GC/purge plans/execution bind owner context. Old binaries refuse, legacy
  namespaces unchanged; no implicit migration. Full root619/rclone57/chunkfuse356
  race passes, all vet/build PASS; final two stock focused race24.455s PASS.
  Real stock/current-CLI preparation PASS225.82s, root v135ordinary_0e10c668c1d64cbe,
  three finals/four retained64-KiB sources. Ordinary RO rclone tree/all184021
  bytes PASS54.28s; nil-writer final bytes/cold RO/EROFS, SDKpending0, no GC/purge
  tx. Ledger1784660/20M/48 plus separate external1M read reservation; main
  39498671/75M/1479 byte-identical. Same helpers/clients/CLI terminal, mounts
  absent, runtimes exited/OOMfalse/JWT discarded. Do not replay preparation.
  Automatic review twice rejected new-root live GC/purge before execution,
  requiring scoped consent despite broad active goal. Safe preparation only
  was executed; no deletion policies/flags. Exact four-source262144-byte
  continuation was subsequently approved and consumed as recorded above.
  See docs/ORDINARY_PUBLICATION_NAMESPACE.md for the preparation checkpoint.
- Immutable ordinary Volume foundation: BindPublication persists manifest2
  route before final intent; Publication owner domain binds VolumeID/key/size/
  SHA. Explicit publication SDK adapter uses journaled UploadOwnedFor and exact
  receipt2/ID/size/SHA for full/range/recovery/pruning; close rechecks fresh ID/
  available revision and preserves close errors. Nil writer requires explicit
  local journal, no legacy adoption. Budget/network/cache wrappers retain
  reservations/stream permits and never cache provenance. Legacy manifest1
  encoding/final methods and all chunk-only delete/purge guards stay strict.
  Actual oldCLI0d57-era binary refuses pre-final manifest2 without queue flag;
  original state/cloud hashes unchanged, newowner reopen pass. Focused core
  race1.592s/SDKbinding1.021s/integration5.546s+vet/helper pass; first test-only
  pacing/evidence-setup failures retained. Full root619/10skip+rclone57/2
  race/vet pass; final chunkfuse race339/51skips PASS620.343s/host627.27s,
  vet/currentCLI build pass. docs/ORDINARY_PUBLICATION_VOLUME.md.
  Fresh real two4096-byte Volume finals at files/torrent/{alpha,beta}/same.bin
  PASS49.78s/host49.95s,64verified-TLS connections; two source objects retained,
  SDKpending0, no delete/purge. Separate nil-writer cold manifests/final+source
  original IDs/SHA/receipt/foreign refusal/206Range/normalSDK exact output-tree
  review PASS23.45s/host30s,26connections, all original non-budget bytes exact.
  New ledger32768/1M/12 ->57378/1M/24 without reset; old main volume and
  39498671/75M/1479 unchanged. Both helpers terminal/runtimesexited/OOMfalse/
  JWTdiscarded. Exact private scope/evidence ignored dist/publication-volume-*.
  NEXT: namespace3/layout + producer binding fence, sealed original routes,
  whole-list collision preflight, completion/GC proof integration and fresh
  stock/FUSE/ordinary-reader output acceptance. API/route primitive alone is
  NOT completed P0-01/default production layout; don't migrate old main root.
- SDK UploadOwnedFor persists caller SHA in pending3 before POST and receipt2
  before success/release; local ReadSandboxOwnedUploadFor rejects foreign/
  legacy/mixed proof. Old APIs remain pending2/receipt1; no POST retry/adoption.
  Fresh real4KiB uninterrupted canary PASS30.78s/host30.95s, fourPOSTs/normalTLS,
  ordinary SDK whole read/foreign refusal/pending0, main volume+ledger unchanged
  39498671/75M/1479. Two prior test failures remainFAIL: wrong host guard before
  session delegation (pending3 retained; separate GET-only PASS6.67s), then
  test ID-download422 after confirmed upload (separate GET-only PASS13.08s).
  All runtimes terminal/exited/OOMfalse/JWTdiscarded; no deletion/purge/replay.
  Root601/8skip+rclone57/2 race/vet PASS; subsequent test-only guards/reviews/
  lost-response no-replay final focusedrace1.135s/vet. Initial chunkfuse full
  FAIL333passes/49skips after test launcher published terminal before deferred
  TransferBudget.Close; both offline launchers now close before signal, focused
  three stock scenarios PASS40.819s. Final full chunkfuse race334/49skips
  PASS558.283s/host560.69s, vet/currentCLI build PASS. Exact scope/limits in
  docs/SDK_UPLOAD_OWNER_CONTEXT.md; private dist/upload-owner-* retained.
  NEXT: immutable Volume route/manifest fence, adapter owner proofs, namespace
  layout/producer fence, completion+GC sealed routes and fresh ordinary output
  acceptance. This SDK primitive is not P0-01/production or namespace-layout
  acceptance; do not weaken legacy validFinalKey or migrate consumed main root.
- Fresh actualCLI/stock retired-aware full lifecycle PASS553.35s/host553.61s:
  1048559bytes/64pieces/16logical64-KiB blocks produced17ownedsources; all17
  confirmedGC+17purge, quota+1114112/net-1048559, nilwriter/cold13/EROFS.
  No intermediate maintenance/recovery/replay; originalfailuresretained.
  Locald3036d7f rotation25→75M preserves20226705/1054+sevenadmissions, raises
  jobs8/sources80(16old+max64new)/bytes5242880; history6. Actualsources33/80,
  jobs8spent. Latest39498671/75M/1479ops,noreset. Twelvefinals/4oldTrash/2refs
  retained; host69queue/69SDK/26oldstate byte-identical,17neworigins/pending0.
  Helper/CLI/clientterminal,mountabsent,runtimeexited/OOMfalse,peak51802112/
  JWTdiscarded. Focusedrace91.394s/vet/helper; onlytests sincefull332baseline.
  New source ceiling opt-in preserves old exact-count gates; final quota/each
  attempt uses actual current+Retired count. Generic harness teardown now
  closes/unmounts before launchctxcancel and preserves original expectedSHA.
  docs/TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md, ignored dist/retired-aware-stock-*.
  NEXT P0 implementation: ordinary publication, per docs/ORDINARY_PUBLICATION_PLAN.md.
  Current validFinalKey/manifest1/SDKadapter/batch/GC still require legacy
  hashed final paths; do not merely weaken key validation or migrate this
  consumed root implicitly. Fresh ordinary-layout namespace needs immutable
  route+format/owner/producer fencing and independent normalSDK/rclone output.
  Larger/multifile/fault/endurance/fullv1 remainopen; neverreplay consumedactor.
- Exact retired-capacity plan81e1c92c applied locally (jobs7/sources16/bytes
  1048576, payload25M): oldsix admissions/history/spend11838209/765 preserved.
  Separate real actual-CLI retainedjob owner GC/purge/FD/nilwriter/cold12/EROFS
  PASS386.07s/host386.38s, exactly10confirmedGC+10confirmedpurge, quota+655360.
  No Transmission/registration/upload replay; originalstockactor remainsFAIL.
  Host63oldqueue/39SDK/26nonselectedstate byte-identical, oldprefixes/fivehistory
  preserved, sourceorigins unchanged/pending0. Elevenfinals/4oldTrash/2refs
  retained. Stop20157073/25M/1048ops,noreset; jobs7/sources16 caps spent.
  Helper/CLIterminal,mountabsent,runtimeexited/OOMfalse,peak44965888/JWTdiscarded.
  Offline current+Retired refusal→rotation→owner/FD/cold PASS9.08s, focusedrace
  PASS13.617s/vet/helper build. Subsequent test-only originalSHA overlap guard
  hardened; original livewriter notrerun. Separate nilwriter actualCLI original
  protectedfinal/source SHA audit PASS46.81s/evidenceexceptbudget identical,
  runtimeexited/JWTdiscarded. Finalfocusedrace13.853s/vet/helperpass; latest
  ledger20226705/25M/1054,noreset. Onlytests changed afterfull332/711.023s baseline.
  Newharness closesFD/unmounts before launchctxcancel; arbitrary unknownHTTP
  shutdown remainsopen. docs/TORRENT_COMPLETION_RETAINED_CLEANUP.md.
  Next fresh bounded retired-aware larger/multifile lifecycle, ordinarylayout,
  broaderfault/endurance. Neverreplay consumedactor/POSTs orresetledger.
- Source-GC capacity deferral now emits one private aggregate warning per
  job/owner (required/max lifetime jobs,objects,bytes); errors.Is contract,
  admission/POST/limits unchanged, no auto-expansion. Deterministic current+
  Retired fixture preserves selected manifest/refs/final and does no retry
  traffic/tx/deletion; three dimensions/privacy/restart covered. Focused race
  PASS77.869s+vet; full chunkfuse race332pass/47skips PASS711.023s,
  vet/currentCLI build PASS. Real exact old-policy nil-SDK-writer consumer
  diagnostic PASS28.06s/host29.64s, one16-required/15-max warning, sixadmissions,
  no cloudmutation; evidenceexceptbudget identical. Runtime exited/OOMfalse,
  peak21958656/JWTdiscarded. Latest11838209/25M/765, noreset. Actual network-
  free local nextplan81e1c92c keepsjobs7/25M, sources15→16/bytes1048576,
  sixadmissions/fourhistory/currentledger exact, 11final/4Trash/2refs preserved;
  Was PREPARED ONLY at that checkpoint; applied/consumed by the successful
  separate retainedjob continuation above. Fresh retired-aware full lifecycle
  remainsopen. docs/TORRENT_COMPLETION_CAPACITY_DIAGNOSTICS.md.
- New multi-chunk production-CLI/stock test covers524305-byte varied payload,
  33pieces/nine64-KiB blocks. Focused offline race69.805s, new scenario18.29s,
  original13.46s/concurrent regressions/vet/helper pass; production unchanged.
  Local rotation10→25M/jobs7/sources15 preserves8180061/654 andsix admissions.
  Real actor FAIL523.20s controlled stop: final/jobcomplete, ninecurrent+one
  Retired source exceeds nine-new-source cap. No new GC/purge tx/admission/
  attempt, SDKpending0, allten sources retained. Host61queue/29SDK/24oldstate
  byte-identical; ledger10633968/25M/713 atstop, noreset. Initialownunmount
  busy(testFD); exactownedclientTERM then samehelper/CLIterminal, mountassert
  failed. Container later exited at sleep1500 deadline/OOMfalse/JWTdiscarded;
  pre-exit mountabsence andpeak UNPROVEN, no daemonrestart/actorreplay.
  Separate writer-free actualCLI GET ten-source/final review PASS49.83s,
  655360sourcebytes/524305finalbytes, evidenceexceptbudget identical; runtime
  exited/OOMfalse/JWTdiscarded. Latest ledger11813633/25M/746, noreset.
  Next explicit local capacity review and separate retained cleanup; fresh
  healthy multichunk stillopen. See
  docs/TORRENT_COMPLETION_MULTICHUNK_CAPACITY.md and ignored dist/multichunk-*.
- Separate EOF-fixed real stock A/B admitted-purge progress/full automatic
  final/GC/purge/nil-writer/cold11/EROFS PASS155.08s, no fault/recovery/replay.
  Exactly two new64-KiB sources confirmed GC+purge; eight old finals/4Trash/
  2refs preserved. Independent host45 queue/21 SDK/20 state byte-identical;
  old admissions/history retained, policies6 now spent, SDKpending=0.
  Latest ledger8,180,061/10M,654 operations, no reset. Runtime exited/OOM=false,
  peak37,298,176 bytes/JWT discarded. Only test gate changed after full
  SDK EOF baseline; focused race55.277s+vet/helper pass. Prior failures/cause
  unknown retained. docs/TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md.
  Next broader bounded multi-job/size/fault/endurance, ordinary layout, v1.
- Fresh-name actor FAILED28.75s before mounting/clients/cloud mutation on
  observed `/files GET transport: unexpected EOF`. Applied policy6 retains
  four reservations/two unused slots. Host47 queue/21 SDK/21 old state hashes
  unchanged except budgetOps483→494, reserved6,996,616/10,000,000 unchanged.
  Runtime exited/OOM=false/JWT discarded. No new upload/delete/purge; actor
  consumed, do not replay. SDK now retries one pre-response EOF sharing timeout
  budget, still GET only; EOF/body/POST scope distinctions retained. Focused
  race PASS2.261s; root588/rclone57 full race/vet pass; chunkfuse full race
  PASS626.614s,326 named passes/44 gated skips, vet/CLI/helper build PASS.
  Separate bounded synthetic pre-request EOF + real normal-TLS root/profile
  GET-only canary PASS6.28s/host12.36s, two real GETs/zero mutation/file payload;
  readonly volume and all bytes/ledger unchanged, runtime exited/JWT discarded.
  docs/SDK_GET_EOF_RETRY.md. Previous post-confirmed stop cause remains unknown.
- New fresh-name admitted-purge scope prepared without replaying the consumed
  actor: separate work directory/absent route names, eight old finals/4Trash/
  2refs preserved. Offline original/fresh name stock variants PASS18.31s/17.99s;
  focused race/no-replay/lifecycle package PASS55.816s, vet/helper build PASS.
  No production edits after full610.175s baseline. Actual CLI local plan keeps
  ceiling10M/spend6,996,616/483 attempts, expands cumulative jobs/sources4→6,
  bytes393216; old admissions/history unchanged, no network/credentials.
  That private dist/purge-progress-fresh-* plan was applied; its new actor
  subsequently stopped during metadata preflight as recorded above.
  Old real failure/cause-unknown/recovery/cold evidence remains as below.
- New test-only admitted-purge barrier proves stock B registration/download/
  fsync/cloud full source SHA/origin/callback while A tx remains prepared with
  zero queue/SDK attempts; then both automatic finals/GC/purge and nil-writer
  cold/idempotence pass. Normal TLS/HTTP unchanged, not a fault injector.
  Offline PASS17.79s, focused3 stock race tests PASS39.938s, vet/helper build
  PASS; no production edits. Initial missing-mountpoint fixture failure retained.
  Exact local second10M rotation applied without resetting5,829,555/334.
  Real admitted-purge B stock/fsync/cloud-SHA/origin/callback before any POST
  PASS, but whole actor FAILED133.73s: A complete, B blocked AFTER its one
  confirmed permanent POST, SDK pending0. Original cause unknown because the
  loop omitted non-provider classification. DO NOT REPLAY that consumed actor.
  Separate actual CLI GET-only recovery PASS37.09s, confirmed attempts/SDK
  bytes unchanged; only B tx/fence changed. Host31 old queue/13 SDK/16 state
  files byte-identical. Latest ledger6,501,299/10,000,000,431 attempts; four-job
  policies SPENT, all new sources purged, both runtimes exited/OOM=false/JWT
  discarded. Diagnostic change logs safe cleanup cause/result stage; forced
  post-confirmed EOF/no-replay/nil-writer recovery focused race PASS14.939s.
  Full chunkfuse race/vet/build PASS610.175s,324 named passes/43 gated skips.
  Independent fresh real nil-writer SDK/cold9/old6 finals/4Trash/2refs audit
  PASS56.56s/host63.59s; all original evidence except ledger unchanged. Latest
  root26cb6,996,616/10,000,000,483 attempts, no reset; eight finals/two active
  refs/four old Trash retained; all four dynamic sources purge-complete.
  Cold runtime exited/OOM=false/JWT discarded; peak24,084,480 bytes. Quota-8192
  uses retained last complete pre-run snapshot, not the lost in-memory initial
  value. Real actor stays FAIL/cause unknown. Next fresh healthy concurrent
  scope with new diagnostics, broader fairness/endurance/fault. User payload
  grant persists. docs/TORRENT_COMPLETION_PURGE_STOCK_PROGRESS.md.
- A new shared stock lifecycle acceptance covers explicit rotation, one future
  torrent on one production mount, automatic final/GC/permanent purge, exact
  per-purge and whole-cycle quota deltas, old FD/seal, writer-free completed
  repeat and cold kernel RO. Offline verified-TLS production mount entry point
  PASS13.67s/race14.703s, vet/helper build PASS; two old finals/one live source/
  foreign Trash and original receipts/manifests preserved. Same-byte completed
  job archival is allowed; initial overstrict path assertion FAIL is retained.
  Real normal-TLS GET-only preflight PASS23.84s; then approved local rotation
  applied6M without resetting4,911,612 bytes/239 attempts. Actual production
  CLI uninterrupted future stock/final/GC/purge/quota/cold7 PASS140.29s; one
  new64-KiB source permanently gone, quota purge+65536/net cycle-4096, six
  finals/two active refs/four OLD Trash retained. Host23 original queue/9 SDK
  records byte-identical; prior admissions/history unchanged. Fresh separate
  completed GC/purge GET-only CLIs PASS57.09s, all evidence unchanged except
  ledger. Latest root26cb5,829,555/6,000,000,334 attempts, no reset; both
  policies now SPENT at2jobs/2sources/131072 bytes, do not replay actors.
  All runtimes terminal/exited/OOM=false/JWT discarded; actual live peak
  45,916,160 bytes. User authorizes necessary future payload increases;
  next broader scoped purge/client progress/fairness/endurance/fault proof.
  See docs/TORRENT_COMPLETION_ROTATED_STOCK.md. Production remains open.
- Explicit unmounted local lifecycle plan/apply/recover increases cumulative
  owned GC/purge policy caps and separately approved payload ceiling WITHOUT
  resetting admissions/spend/attempts. Format2 histories seal original admission
  prefixes and preserve old tx authority; corresponding strict capability2
  fences old producers. Exact SHA/evidence CAS, prepared receipts/active marker,
  original namespace/budget/queue locks and old-or-new-only local roll-forward
  reject stale/unknown state. No SDK/network-capable store/credentials exist
  in this role. Six actual owned local SIGKILL + separate recovery, future GC/
  purge, repeated/purge-only rotation, actual CLI/old positive control/refusal,
  history tamper pass offline. Full chunkfuse race/vet/build PASS572.889s,
  321 named pass/40 gated skips; root race/vet581 named pass/6 skips. Actual
  CLI observation-only plan on original retained volume PASS with network off,
  no credentials and all original files byte-identical; planning runtime
  exited/OOM=false. That private dist/lifecycle-rotation-* plan was later
  explicitly authorized/applied with spend/attempts preserved, followed by the
  real uninterrupted cycle above. User subsequently authorized payload as
  large as needed; keep reviewed bounded plans without repeated consent.
  Checkpoint: docs/TORRENT_COMPLETION_POLICY_ROTATION.md.
- New opt-in owner permanent-purge policy binds the exact persisted version3
  GC policy, completed dynamic GC/result/origin proof and separate cumulative
  4-MiB purge ledger. PurgeProtocol2/OwnedPurgeProtocol1 fence old producers;
  version2 purge txs bind source-GC receipt/policy and permit disjoint producer/
  write/fsync progress after admission. Unknown POST stops without replay;
  separate unmounted GET recovery + explicit same-policy recovered startup
  resume untouched sources only. Missing/changed/corrupt authority fails closed;
  legacy GC/foreign Trash are excluded. Source policy/ledgers are not reset.
  Full chunkfuse race/vet/build PASS480.250s, 292 named passes/39 gated skips;
  stock full future final/GC/purge/cold, production kernel/FD/EROFS, old CLI,
  applied/unapplied real owned SIGKILL + unrelated durable progress/recovery
  covered OFFLINE. Test-helper-only fence-wait vet/build followed; no prod edits.
  Real ACTUAL production CLI mounted purge/independent selected final-ID/SHA/
  owned absence/+65536 quota/cold RO/nil-writer completed proof PASS106.14s.
  One exact64-KiB source permanently gone; five finals/two active source refs/
  four OLD Trash IDs retained. New purge policy is CONSUMED, no replay/reset.
  Source GC remains spent. Latest root26cb ledger4,911,612/5,000,000 (88,388
  left), no reset; same CLI/helper terminal, mount absent, exact runtime stopped/
  OOM=false/JWT discarded. Host19 original queue and7 SDK records byte-identical;
  only old binding changed, two queue/two SDK records added. Private evidence
  dist/owner-purge-live-*. Real full future lifecycle was composed across the
  previous GC and new purge remount; uninterrupted new real cycle, real fault
  cuts, lifetime rotation/fairness/endurance/production remain open. See
  docs/TORRENT_COMPLETION_OWNER_PURGE.md.
- Version3 owned-soft-delete-scoped accepts future completed jobs only with
  SDK UploadOwned provenance and fresh final/source/dependency proofs. A private
  4-MiB ledger reserves cumulative jobs/objects/bytes BEFORE tx/intents; restart
  never resets it, changed/lost policy fails closed. GCProtocol3 plus strict
  OwnedCleanupProtocol1 fences old no-mount producers too (numeric cap alone
  failed and was corrected). Scoped txs bind OwnedPolicySHA256 and recheck
  policy/origin before each exact delete intent. Legacy origins are not adopted.
  Full chunkfuse race/vet/build PASS329.036s, 265 named passes/38 gated skips;
  actual old-CLI controls, kernel, stock future job, applied/unapplied SIGKILL
  and separate GET recovery/untouched resume covered OFFLINE. No production
  edits followed full PASS; later GET-only helper vet/build/repeat passed.
  Real stock future4-KiB torrent/automatic final/one64-KiB source GC/cold6 files/
  four original final-ID+SHA/two retained unrelated sources PASS53.74s. Policy
  a94c1956... one-job cap is CONSUMED; no replay/reset/rotation. New source is
  in owned Trash; five ordinary finals and two active source refs retained;
  no purge/quota claim. Independent nil-writer completed repeat PASS12.46s,
  whole proof unchanged; host20 queue/7 journal files identical. Latest root26cb
  ledger4,743,676/5,000,000 (256,324 left), no reset. Both exact runtimes stopped/
  OOM=false/mount absent (live)/JWT discarded. Private dist/owned-policy-live-*
  and owned-completed-repeat-* preserve evidence. Next P0-03 automatic owned
  purge/lifetime rotation/fairness/endurance/production remain open. See
  docs/TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md.
- New immutable chunk uploads use SDK UploadOwned: exclusive private ID/size/
  source-SHA receipt is durable before pending release; failure retains pending
  quarantine. Legacy chunks are not adopted. Dynamic policy is NOT implemented.
  Full root/chunkfuse race+vet PASS574/233 named tests; later focused actual
  kernel race PASS2.268s. Real SDK/FUSE/source-ID/SHA/cold nil-writer RO
  PASS26.82s: one new4-KiB file/64-KiB source retained, no delete/purge/final.
  Latest root26cb ledger4,068,135/5,000,000 (931,865 left), no reset. Exact
  runtime stopped/OOM=false/mount absent/JWT discarded; ignored evidence
  dist/owned-source-canary-*. See docs/TORRENT_OWNED_SOURCE_PROVENANCE.md.
- The latest expanded goal authorization above supersedes the earlier
  per-test deletion-consent workflow for logically necessary owned test
  cleanup. Historical "no purge consent" notes describe their completed
  action/checkpoint; future purge must use a new concrete bounded plan under
  current authority. No permanent purge of root26cb... has been performed yet.
- User explicitly approved new-root26cb... action8c4bb731... / policyddfd55b6...
  for max4 exact old soft-deletes/262144 bytes, no purge; that action is now
  CONSUMED, do not ask again or replay. Real admitted scoped GC + stock/kernel
  download/fsync/read/producer callback before release + automatic new final +
  independent old final-ID/SHA/new-final/owned-Trash/cold RO PASS109.03s.
  Two complete scoped txs/four confirmed intents/two owner results, no active
  fence or SDK pending. Four old sources now in Trash; three old finals plus
  new4096-byte final and one new referenced source retained. NO purge consent
  for this root/new source. Separate nil-writer completed worker PASS19.12s,
  entire state/queue/journal proof unchanged; host14 queue files identical.
  Current original ledger3,805,991/5,000,000 (1,194,009 left), no reset; both
  runtimes stopped/OOM=false/JWT discarded. Exact private run/result/evidence
  maps: dist/scoped-stock-progress-live-* / dist/scoped-completed-repeat-*.
  See docs/TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md. Dynamic lifecycle,
  global SDK quarantine, automatic purge/quota and production remain open.
- Scoped core is committed as 2ac6375. A stock-client acceptance helper now
  holds the fresh admitted pre-proof phase (no pending POST), proves actual
  Transmission/kernel fsync/read/producer callback progress, then exact GC/
  new automatic final/original IDs+SHA/owned-Trash/fresh nil-writer cold RO.
  Offline scoped/preflight race PASS 80.753s; final stock+cancellation race
  PASS 13.720s + vet/build. Stop observation is atomic; teardown cancels/joins
  the same worker before namespace close. Real GET-only auth/seven original
  IDs PASS 9.76s, payload0/no writer/no original volume mounted, runtime stopped/
  JWT discarded. At that preparation checkpoint root26cb... ledger was
  1,784,660/5,000,000 with no deletion consent/execution. Private action review
  SHA8c4bb731... pins ready artifacts,
  original policy ddfd55b6..., max4 old soft-deletes/no purge, adds a separate
  4096-byte torrent retaining its source. See
  docs/TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md. Its subsequent separately
  approved bounded real result is above; do not reuse other-scope approvals.
- Opt-in policy Version2 exact-owned-soft-delete-scoped creates GC tx v2 /
  GCProtocol2, binds completed job/queue ownership/seals, releases ioMu only
  after admission/dependency proof, permits disjoint producers and preserves
  GET-only recovery after unrelated durable changes. Default v1 stays global;
  SDK quarantine stays global/conservative, no automatic purge/dynamic policy.
  Full chunkfuse race/vet PASS 312.099s, 227 named pass/34 skips BEFORE final
  scoped-only persisted route/all-manifest hardening; entire final scoped race/
  kernel/actual SIGKILL set PASS 45.847s, vet/build PASS. See
  docs/TORRENT_COMPLETION_SCOPED_GC.md for precise scope/compatibility/limits.
  Fresh real stock/SDK/FUSE/automatic-final/cold/GET-plan preparation PASS
  124.14s, root v131gcprepare_26cb2a53056d4055, ledger 1,784,660/5,000,000.
  At that preparation checkpoint four sources/three finals remained without
  delete/purge approval; the later approved soft-deletes are recorded above.
  Purge remains unapproved for this root.
  Private Version2 policy ddfd55b6... passes production local decoder; all exact
  IDs/plans/run maps remain ignored dist/owner-scoped-*. Initial host stop
  assertion was wrong about mountpoint exit32; same helper/client terminal,
  no mount confirmed, exact idle runtime stopped/OOM=false/JWT discarded.
  Next: real admitted scoped-GC/client progress, separate fresh deletion gate.
- New owner jobs use optimistic initial GET preflight without ioMu; whole
  namespace/queue/manifest revalidation and atomic queue admission defer stale
  snapshots before any tx/intent, with per-job backoff 1s..1m. Admitted GC and
  recovered/complete paths still retain global admission; scoped fairness is
  NOT accepted. Full chunkfuse race/vet PASS 274.210s, 209 named pass/34 skips,
  kernel write/fsync/read and producer progress while proof paused covered.
  Real nil-writer retained-final optimistic review PASS 17.54s after preserving
  an initial 5s test-barrier FAIL (no payload used). Three original final-ID/SHA
  proofs and unchanged evidence, exact 184,021-byte read; original ledger now
  4,766,987/5,000,000 (233,013 left), no reset. Both runtimes stopped/OOM=false/
  JWT discarded. Four approved sources remain in Trash; no purge consent here.
  See docs/TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md for evidence and limits.
- Explicit completion-cleanup-resume-recovered now validates one exact-policy
  GET-recovered tx before FUSE exposure, refuses unresolved/foreign intents,
  and resumes untouched sources only. Full chunkfuse race/vet PASS 288.511s,
  201 named pass / 31 skips; focused 29.739s includes kernel 4.17s. Same already
  approved new-root four-ID scope then completed: real startup multi GC +
  mounted single consumer/FD/EROFS PASS 83.44s, independent nil-writer original
  final-ID/SHA/owned-Trash/cold RO PASS 23.34s, completed consumer repeat PASS 16.67s
  with unchanged proof bytes. Ledger at that checkpoint 4,582,966/5,000,000, all runtimes
  stopped/OOM=false/JWT discarded. Four sources now in Trash; NO purge approval
  for this root, do not replay soft-deletes. Earlier failed execute cause stays
  unknown. Dynamic policy/finer admission/fairness/automatic purge/production
  remain open. See docs/TORRENT_COMPLETION_RECOVERED_STARTUP.md.
- User explicitly approved the new owner-cleanup policy f20efef2... for the
  four sources in the retained 5bc37d45054149c8 root, max 4 soft-delete POSTs,
  no purge. Do NOT ask for the same approval again. Actual mounted-worker live
  attempts initially FAILED before deletion; its tx became recovered,
  attempts=0 after separate writer-free GET recovery PASS 15.33s. Fence/source
  refs stayed at that checkpoint; ledger then 2,814,550/5,000,000, all runtimes terminal/
  stopped/OOM=false/JWT discarded. Independent original-source ID/size/SHA
  GET audit PASS 16.51s. Do not clear/replay pending state or treat this as live
  acceptance for those failed runs. The later successful continuation is above.
  Actual worker SIGKILL + separate recovery/resume passed OFFLINE;
  safe stage/object review diagnostics preserve causes/privacy. Full chunkfuse
  race/vet 259.953s, 187 named pass/30 skips. Current evidence/next action:
  docs/TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md.
- Experimental owner-side source-GC consumer now accepts a private exact-ID
  policy plus separate chunk/live-cleanup approvals; it reuses planner/executor
  inside the mounted namespace owner, persists event/policy/GC admission and
  freezes mutations on pending tx instead of replaying POST. Full chunkfuse
  race/vet PASS 256.001s (183 named pass/26 skips), kernel open-FD/EROFS/cold
  and writer-free completed/purged-history adoption passed OFFLINE. It holds
  global mutation admission during cleanup; fairness/dynamic scopes/purge
  automation remain open. New real stock single/multi preparation PASS 134.88s,
  four sources/three finals retained, initial ledger 1,784,660/5,000,000. Later
  approval, retained live failures and successful recovered continuation are
  recorded above; exact private
  policy SHA/scope documented in docs/TORRENT_COMPLETION_OWNER_CLEANUP.md.
- Completion now publishes immutable queue-bound cleanup review events before
  archive; RW worker startup repairs completed/history gaps without callbacks.
  Local reconcile-cleanup-events/status commands, 1088-event/4-MiB bounds,
  corruption/backpressure and actual local outbox SIGKILL tests pass. Full
  chunkfuse race/vet PASS 295.663s; real current-CLI replay plus metadata-only
  provider audit PASS 10.76s, ledger unchanged 4,902,294/5,000,000. An event is
  never deletion authority; initial consumer and wider gaps are recorded above.
  See docs/TORRENT_COMPLETION_CLEANUP_EVENTS.md.
- Separate explicit four-ID purge consent was executed by the reviewed CLI:
  healthy real exact-owned selective purge PASS 68.25s, measured quota
  +262,144 bytes, all completion receipts retained/pending=0. Independent
  writer-free original-final-ID/SHA/cold kernel RO/EROFS audit PASS 25.21s;
  completed GET-only CLI repeat PASS 33.06s, same tx bytes. Ledger remains
  4,902,294/5,000,000 without reset; new payload beyond remaining allowance
  needs separate approval. Five actual owned SIGKILL cuts passed OFFLINE
  with verified loopback TLS; this is not real-provider purge crash proof.
  Automatic cleanup/ordinary final layout and production remain open.
  See docs/TORRENT_COMPLETION_REAL_PURGE.md.
- Whole-list unmounted completed-torrent purge actions now bind exact owned
  source-GC IDs, fresh independent final/dependency review, private plan SHA,
  durable queue/SDK intents and GET-only recovery. PurgeProtocol=1 fences old
  strict owners/producers; no uncertain POST replay. Full root/chunkfuse/rclone
  race/vet passed; actual production planner PASS 34.09s with four owned
  trash sources/three verified finals, initial ledger 3,982,189/5,000,000.
  Later scoped purge/quota/crash observations are recorded above; automatic
  cleanup and broader real-provider fault acceptance remain open.
  See docs/TORRENT_COMPLETION_PURGE_ACTIONS.md.
- SDK selective purge now retains exclusive attempted/completed receipts,
  supports writer-free GET inspection/recovery and completed idempotence;
  stale-owner/lost-response/no-replay/foreign-marker regressions pass.
  Full root/chunkfuse/rclone race/vet passed; new inspector observed 4 real
  owned trash IDs using 8 GETs on readonly evidence. That initial SDK report
  predates the separately approved four-ID real purge above; other scopes
  still require approval/fresh review. See docs/TORRENT_OWNED_PURGE_SDK_RECOVERY.md.
- User-approved real unmounted GC retired exactly four 64-KiB sources from
  stock single/multifile jobs. Both txs complete; second plan freshly reviewed
  with unchanged approved identities. Writer-free exact owned-trash/final-ID/
  SHA and kernel final-only cold/EROFS audit PASS 31.09s, completed recovery
  CLIs PASS 56.89s; ledger then 3,798,168/5,000,000. Soft-delete alone reclaimed
  no quota; subsequent purge is recorded above. A prior cold bootstrap hang/
  Go stack is retained; early
  test logging is not production bootstrap acceptance. Other destructive
  scopes still need separate approval.
  See docs/TORRENT_COMPLETION_REAL_REVIEWED_GC.md.
- A new normal-transport stock single/multifile fixture and actual CLI GC
  plans passed on the real provider (131.69s): 3 finals/4 retained sources,
  5-MB policy, no pending SDK operation. Full chunkfuse race/vet 171.312s,
  144 pass/22 gated skips. Its exact four-source soft-delete scope was later
  separately approved and completed; no purge/quota claim. Old uncertain scopes remain.
  See docs/TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md.
- Explicit unmounted completed-torrent GC execution now has exact plan-SHA/
  fresh review, expected provider IDs, durable per-delete intent/owned receipt,
  writer-free GET recovery and untouched-only resume. Offline race, SDK HTTPS,
  kernel RO/fence, actual CLI and owned-process SIGKILL tests pass; bounded
  real four-source acceptance is recorded above. New destructive scopes stay gated. First execution adds
  GCProtocol=1 to queue binding: upgrade mount and producer CLI together.
  External OpenStream source pins now block GC and retain a closed Volume's
  owner lock until the last stream closes. Full root/chunkfuse race/vet and
  real writer-free source-snapshot canary passed; automatic GC admission/
  completion-event integration remains open. No selective purge/quota claim.
  See docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md.
  See docs/TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md for stream lifetime.
- Go SDK: pagination, parent-based stat, stream download, 206/Range guard,
  typed errors, GET retries, cancellation, 401 refresh-source hook.
- AuthManager and manual token store, remote pull + mTLS auth-agent.
- Native out-of-tree rclone backend (read-only); custom linux/amd64 binary
  built against rclone v1.75.2 / Go 1.26.10.
- Mocked SDK tests, mTLS test, backend mock tests and CI/config/systemd docs.
- Observed mkdir/upload/rename/move/copy/delete schemas and a sandbox-bound
  SDK writer with durable uncertain-upload quarantine. Never blindly retry POST.
- Experimental `pkg/chunkfs` and `integrations/chunkfuse`: immutable blocks,
  random writes, restart/reconciliation, normal final publication, and shared
  RAM/SSD/network budgets. The ordinary rclone backend remains read-only.
- Browser login/renew code exists; automatic real SSO acceptance is incomplete.
- Real SDK and FUSE read/write observations are recorded in dated reports;
  distinguish historical TLS bypass tests from current verified-TLS tests.
- v111 adds a Windows-host 9-MiB spool canary and a strict read bound for
  the production spool helper. See docs/RW_V111_REAL_SPOOL_CANARY.md.
- v112 fixes missing-parent HTTP 422 before SDK uploads, adds redacted
  transport/protocol diagnostics and verifies actual 9-MiB spool publication,
  Linux FUSE writes/sparse/clean restart and stock Transmission on the real
  provider with verified TLS. See docs/RW_V112_REAL_FUSE_AND_TRANSMISSION.md.
- v113 proves a controlled real FUSE SIGKILL with one committed 64-KiB
  source and 128 KiB acknowledged in the durable journal: reopen, full
  comparison, recovery fsync, cold cloud readback and ordinary final pass.
  No pending HTTP operation was killed. See docs/RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md.
- v114 proves actual 33-MiB+99-byte FUSE write/cold read and production
  >32-MiB parallel final publication with independent SHA-256/Range checks.
  Provider error chains and redacted FUSE diagnostics retain uncertainty.
  Sources are retained. See docs/RW_V114_REAL_LARGE_PARALLEL_FINAL.md.
- v115 persists source SHA-256 before multipart completion and fixes
  recovery metadata checks for actual parent-style filePath. Real own
  helper SIGKILL after provider 200 but before SDK receipt observation:
  fresh-process read-only SHA verification passes; pending marker retained.
  See docs/RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md for the initial failure/fix.
- v116 proves actual stock Transmission SIGKILL/recheck/resume on an 8-MiB
  private torrent through real SberDisk FUSE: cold partial reuse, unchanged
  old source refs, completion fsync, cold whole-file SHA and ordinary final.
  FUSE itself remounts gracefully; no mid-POST kill. See
  docs/RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md. Sources remain intact.
- v117 fixes failed-refresh storms, unchanged-JWT false success and stale
  credential-generation status. Real Windows headless SSO renewal passed
  twice to a private candidate and then through the standard working-store
  wrapper. Local mTLS 401 handoff and real-file 206 Range passed; no file writes.
  See docs/RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md for topology/bootstrap limits.
- v118 adds kernel `-read-only` multi-file FUSE mounts without an SDK writer.
  Native localhost Windows agent → Docker Linux mTLS pulls, real SSO renewal,
  uncached 401/EIO and recovery on the same kernel mount/open descriptor passed.
  Original v116 volume is readonly; only a separate audit ledger copy advances.
  See docs/RW_V118_WINDOWS_AGENT_MOUNT_ROTATION.md. No scheduler/NAT-mesh claim.

- v119 adds background agent renewal and production `auth remote-watch`.
  Real missing-test-candidate → Windows headless SSO → Linux mTLS watcher →
  same kernel mount/FD read recovery passed without manual renewal/second pull.
  Working token untouched; no cloud file writes. Both coordinated processes
  exited cleanly after a test-only completion protocol corrected an earlier
  host deadline failure. See docs/RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md.

- v120 makes the browser-enabled background agent verify server authority.
  Actual profile 401 for a synthetic future-expiry candidate caused one
  SSO renewal and watcher recovery on the same real RO mount/FD. Working
  token untouched; no actual server-session revocation or file mutations.
  Network errors/403/429/503 do not launch the browser. See
  docs/RW_V120_SERVER_AUTHORITY_RENEWAL.md.

- v121 adds production `finalize-batch` for clean completed-file manifests,
  with whole-list preflight, at most two finals and shared RAM/GET/network
  budgets. Real two-file >33-MiB ordinary publication and independent RO
  SHA/Range passed in 648.68s; all 68 sources retained. First writer-action
  classification failure was preserved, fixed and regression-tested; no
  pending POST replay. See docs/RW_V121_BATCH_PUBLICATION.md.

- v122 observed public client assets without exporting API/SSO data; no
  server overwrite contract was inferred from an auto-rename upload flow.
- v123 adds SDK ReplaceWithBackup and GET-only InspectReplacement. Real
  64/128-KiB client-managed non-atomic replacement retained both versions
  with independent byte checks; exactly two uploads/two renames/no deletion.
  Applied-then-503 mocks preserve all reservations across writer restart.
  Same-writer Remove now shares the path claim. See
  docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md.
- v124 wires SDK replacement into experimental native rclone Update/Put(existing)
  only with replace_with_backup=true; default false and ordinary sberdisk RO
  remain. Real plugin copyto succeeded; initial harness failed on merged
  stderr/listing count, then a GET-only RO-backend verifier proved both versions
  on the same fixture without replay. SDK Remove also blocks unresolved plans
  before path markers exist. See docs/RW_V124_RCLONE_UPDATE.md. Actual
  replacement crash/recovery acceptance remains open.
- v125 proves healthy native FUSE truncate/writeback and same-fixture cold
  ordinary RO readback of new target/old backup. Initial harness failed on
  reused kernel mount ID; GET-only completion passed without write replay.
  See docs/RW_V125_FUSE_UPDATE.md. This is not production/failure acceptance.
- Automatic completion queue/worker now verifies registered original torrent
  pieces, persists file seals, derives per-file SHA256 and calls the existing
  bounded batch finalizer in the owner namespace. Stock Transmission single/
  multifile live PASS includes open-FD reading/EROFS and cold remount; sources
  retained. See docs/TORRENT_COMPLETION_ACCEPTANCE.md. Six controlled real
  queue/FUSE SIGKILL boundaries now prove five completed recoveries and one
  safely blocked intent without uncertain POST replay. See
  docs/TORRENT_COMPLETION_CRASH_ACCEPTANCE.md for the exact cuts/runbook.
  Unknown-HTTP shutdown, automatic GC/purge and large/endurance acceptance
  remain open (P0-02/03).
- Unknown-response kernel shutdown mocks now preserve SDK quarantine after
  GET-only final recovery. Fixed GC admission: any pending SDK upload blocks
  source pruning before a delete intent. Two real v128 preparations failed;
  a third proved held-response shutdown but exited on cold-source HTTP 502.
  Same-fixture GET-only cold recovery then passed with no SDK writer: complete
  queue, unchanged SDK marker, all five source refs retained. Full writer
  harness was not rerun. See docs/TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md.
- Completion now retains full completed records in bounded local history
  outside 64 active slots; seals restore from both locations. Queue binding
  v2 rejects older queue-enabled owners. Real GET-only canary on an independent
  v128 evidence copy passed archived-seal cold FUSE/EROFS and 64 registrations;
  original source volume remained unchanged. History-link owned SIGKILL passed.
  Mandatory queue-on-namespace enforcement was added subsequently; fairness remains open. See
  docs/TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md; never delete history to regain capacity.
- Namespace format v2 now persists queue path/random ID and compact seals.
  Missing/replaced queue/identity or lost seal proof refuses mount/mutations;
  older owners reject the namespace even without queue flags. Queue-bound
  kernel RO mounts restore seals without running a worker. Real independent
  v128 copy passed RO/RW remount, omission/identity-loss and old/new CLI controls
  with writer-free SDK; original volume unchanged. See
  docs/TORRENT_COMPLETION_BINDING_ACCEPTANCE.md. No full production claim.

- Final publication now releases namespace mutation admission after durable
  seals; stage accounting skips only validated clean sealed sources. Real
  two-stock-client test passed B download/fsync/cloud read while A's actual
  final response was held, then both automatic finals/cold bytes/EROFS.
  See docs/TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md. Sealed-FD fsync now
  also releases global admission while retaining Volume state checks. A
  strengthened real two-client/fsync/held-response/final/cold test passed
  in 422.75s. See docs/TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md; this is
  not general fairness/endurance acceptance. Both failed offline containers
  were cleaned by exact own-connection FUSE abort, without daemon restart.
  Offline completion CLI tests now build current CLI instead of silently
  skipping when its path is absent; prior history/binding coverage clarified.

- `plan-completion-gc` now produces a private observation-only plan from an
  unmounted, attested completed queue. Fresh uncached final/block SHA and
  provider ID/size proofs, live/tombstoned dependencies, alias/quarantine and
  stale-proof refusal passed offline and actual-CLI GET-only real acceptance.
  Metadata/volume ceilings are admitted before Volume opens; lost manifests
  and pending sources are not repaired by review. No SDK writer/apply/delete
  executor. See docs/TORRENT_COMPLETION_GC_PLAN_ACCEPTANCE.md. Next P0-03:
  offline exact-ID execution/receipts; destructive live approval remains scoped.

Not implemented or not verified:
- Fresh-profile attended bootstrap, real MFA/account-confirmation fallback,
  expired/revoked SSO and non-Windows browser acceptance.
- Persistent auth-agent scheduling and actual outbound-only overlay topology.
- General-purpose production RW acceptance, multi-GB real-provider workloads,
  permanent-trash quota reclamation and full NAT topology tests. v121 covers
  two simultaneous finals around 33 MiB each, not arbitrary-scale concurrency.
- Real mid-body/session-creation crash recovery, pending-FUSE reconciliation
  and simultaneous client/FUSE hard-crash recovery (v116 covers client-only
  SIGKILL/recheck, v115 lost successful SDK receipt, v113 quiescent dirty FUSE).
- The Go module path follows the configured GitHub origin. Module-path
  publication does not mean the current local commits have been pushed or that
  any v1 production-acceptance gate has passed.

Security:
- No real cookies, JWT, HAR, OIDC state, mTLS private key or browser profile
  may be committed or included in the release ZIP.
- No TLS or Chromium sandbox bypass, no attempts to circumvent MFA.
- No write/delete tests outside an explicit disposable directory.
- Never claim the requested full v1 acceptance criteria have passed.
