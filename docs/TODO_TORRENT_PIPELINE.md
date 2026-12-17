# Torrent Storage: подробные задачи
P0-02, 2026-12-09 follow-up. Actual-provider session-creation and multipart
body request cuts both passed in separate fresh scopes with verified TLS,
`-race`, and kernel FUSE. SIGKILL recovery retained the original pending
markers, blocked each job, kept final directories empty, returned EROFS and
made zero final replays. The body cut observed a 32768-byte prefix and 34100
TCP-ACKed bytes. Each scope retained its 5 MB ledger and all source/evidence;
no GC/delete/purge ran. Cgroup peaks were 180240384 and 314429440 bytes,
with zero swap/OOM events. Test details and the wrapper's post-PASS `df`
CRLF error are recorded in `TORRENT_COMPLETION_CRASH_ACCEPTANCE.md`.
The SDK multipart-cancellation regression now runs over both HTTP/1.1 and
verified loopback TLS HTTP/2. It requires the HTTP/2 protocol, returns the
canceled caller without a second session or file POST, and keeps the path
quarantined in the durable journal after reopening a fresh writer. Five focused
local iterations passed; Linux CI repeats both modes five times under `-race`
with ten explicit PASS lines required. This is a loopback SDK transport check,
not provider-side or mounted FUSE cancellation acceptance.
Graceful worker cancellation during a blocked read-only source GET also passed
on the VPS under `PrivateNetwork`, CPU 20%, RAM 768 MiB and no swap. It exited
0 in 47.27s, left the job pending at attempt 0 with no seal, and made no API
request; the exact temporary binary was removed. Linux CI now repeats both
cancel/deadline classification and graceful worker-shutdown cases five times
under `-race`, requiring five PASS lines for each test. This CI gate is added
but has not run on the hosted runner yet. Provider request-cut
acceptance is now covered; hosted CI and cancellation at other mutation
phases, live simultaneous client/FUSE crash, metadata-corruption and power-loss
boundaries remain open.
The mounted unknown-final shutdown fixture now also has applied/absent cases
for a verified TLS HTTP/2 upload stream. Its Linux test binary cross-compiles;
execution still requires Linux kernel FUSE and race CI, so this extension is
not counted as a pass yet.
Linux CI also repeats completion queue corruption/rebinding/overflow and
unsafe/corrupt history refusal five times under `-race`, requiring explicit
PASS markers. This checks only local state and does not issue provider calls;
hosted execution is pending.

P1-01, 2026-12-08 follow-up. The required stock Transmission / owner-write
SIGKILL CI selection passed twice under `-race` on the target VPS (65.51s and
65.11s per cycle). Both cycles recovered acknowledged staged bytes with zero
replay POSTs, resumed the stock client, and verified the complete 8 MiB final
SHA-256 `9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262`.
Invocation `fd3a71af85324c9eba8157c4aff33c56`, binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`. The
systemd unit was bounded to 50% CPU and 512 MiB RAM, used no swap, and reported
333.9 MiB peak. Test process/mounts were gone at exit; production RO stayed on
PID 2123201 with zero restarts and zero service OOM events. SSD used bytes
increased 94208 (free 6942224384 -> 6942130176); host available RAM changed
2574561280 -> 2545295360 bytes. Hosted CI and real-provider crash acceptance
remain open.

P0-02, 2026-12-08 follow-up. `TestOrdinaryCompletionInterruptedRequestKernel`
passed its session-creation and multipart-body cuts on the target VPS under
`-race` in 7.54s. At the body cut, 32768 payload bytes were read and 33630
TCP bytes ACKed. Both processes were killed; fresh recovery left the jobs
blocked with zero new final calls or replay. Invocation
`0748ef6f6910497fbef8b266ebce2d36`, binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`; loopback
only, no provider credentials/API. Hosted CI and real-provider request-cut
acceptance remain open.

P0-02, 2026-12-08 follow-up. The required Ubuntu kernel-FUSE CI selection
`TestCompletionShutdownDuringUnknownHTTP` passed on the target VPS under
`-race` in 4.66s. Both `applied` and `absent` unknown-response cases emitted
PASS markers, reopened cold read-only FUSE, rejected writes with EROFS and
never replayed the request. The fixture used loopback only, without SberDisk
credentials/API. It ran under a 50% CPU / 512 MiB / no-swap systemd limit and
teardown left no test mount/cgroup; production RO stayed on PID 2123201 with
zero restarts and zero service OOM events. Invocation
`0d404aba920544f99cced81ec434415f`, race binary SHA-256
`315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a`. Hosted
GitHub CI and provider-side crash acceptance remain open.

P0-04 follow-up, 2026-12-08. The original fresh live 4 GiB actor completed
automatic publication and independent GET-only final/source review, then hit
Go's 8-hour test timeout during its full cold FUSE SHA read. That actor remains
failed and was not replayed. A separately authorized GET-only audit of the
retained final then passed using the original cumulative ledger and a
mutation-blocked SDK client: all 4,294,967,259 bytes matched SHA-256
`8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b`, three
cold ranges and EROFS passed, and queue/namespace digests were unchanged. The
ledger advanced from 50,247,139,217/96,000,000,000 bytes and 14,096 operations
to 54,542,204,780 bytes and 18,195 operations, without reset or refund. The
read-only mount and cgroup were absent after exit; production RO stayed
unchanged. The later audit closes the cold-read gap for that retained 4 GiB
final, but does not turn the timed-out writer actor into a pass or close fresh
uninterrupted large-tier acceptance. See `docs/ORDINARY_LARGE_FILE_TIER.md`.

P0-02 checkpoint, 2026-12-08. The FUSE-required Ubuntu CI job now includes
`TestOrdinaryCompletionInterruptedRequestKernel` under `-race`. It requires
explicit PASS records and the boundary evidence marker for both session
creation and a multipart body prefix acknowledged by TCP before the owner is
SIGKILLed. The fresh-process recovery must retain the blocked job/pending
marker, issue no new final call, and show no output object. This is offline
loopback crash coverage; hosted Linux FUSE execution and live-provider crash
acceptance remain open.

P0-02 checkpoint, 2026-12-08. Definitive completion verification errors
(`ErrCorrupt`, `ErrInvalid`, `ErrPending`, and missing namespace entries) now
persist `blocked` on the first failure. Transport/resource errors and
concurrent source changes retain bounded retry. The false-completion test
asserts one attempt, no seal/final and duplicate events cannot unblock it;
CI repeats this case five times. Final Linux-target build, `go vet` and
test-binary compilation passed. The Linux runtime/race regression has not run
in this environment; hosted CI remains required. Fixed privacy-safe log labels
distinguish corruption, missing entries, source changes and network admission;
the redaction regression is included in the same repeated CI selection. Failed
durable writes for a failed pass, verified seal or terminal complete state now
return an explicit unavailable sentinel and stop the worker. Read-only queue
regressions confirm pending state remains unchanged and no final intent appears.
Runtime/race execution remains for hosted Linux CI.

P0-05 bounded admission checkpoint, 2026-12-08. `NetworkBudget.acquire` now
admits requests FIFO with at most four queued callers per permit; overload
returns `ErrNetworkBusy` before dispatch, mapped to FUSE `EBUSY`. Cancellation
removes a queued caller or returns a raced grant exactly once. A definitely
pre-dispatch `ErrNetworkBusy` during automatic finalization now records a
bounded durable retry/backoff; a wrapped `ErrPending` remains blocked. Its
regression now closes and reopens the namespace/queue after the refusal, checks
that the exact `NotBefore` and attempt count survive, and then proves publication
after the fixture advances past backoff. The
queue and completion-backpressure Linux regressions passed five repetitions
each under `PrivateNetwork`, 5% CPU,
256 MiB and a 180-second systemd limit; ChunkFUSE errno/diagnostic regression
also passed five repetitions under the same limits. `go vet ./pkg/chunkfs`,
Linux test-binary cross-compilation and formatting checks passed. This closes
only bounded request admission and safe congestion retry: P0-05's sustained
mixed-load, per-torrent progress, bounded disk/RSS, ENOSPC and endurance
acceptance remain open. The
4 GiB live actor had already exited with status 1 at 2026-12-07 22:11:39
UTC (0 restarts; systemd peak 961 MiB); its failed scope was preserved and not
restarted. Hosted Linux CI is still required.

P0-03/P0-04 VPS checkpoint, 2026-12-06: the shared purge transaction reached
terminal `complete` with 1,235 confirmed targets, one unknown request retained,
and no unattempted targets. A post-purge cold FUSE read and normal rclone
readback matched both final files' sizes and full SHA-256; FUSE writes returned
EROFS. This is acceptance for that exact scope, not the broader fault and
endurance gates below. A separate 3 GiB lifecycle and an uninterrupted 1 GiB
lifecycle also passed. Keep P0-03/P0-04 in progress for fault recovery and
sustained mixed workloads.

P0-03/P0-04 status on 2026-12-06. The independent native 3 GiB audit
passed publication, full cold SHA-256, EROFS, the exact quota delta and
clean termination with one vCPU and a 2 GiB limit. The later post-purge
cold-read successor passed all 3221225435 bytes with the pinned SHA-256,
EROFS, zero provider mutations and 66764800-byte peak memory. The separately
scoped combined purge for two jobs reached terminal `complete`: 1235 sources
confirmed purged, one unknown prior request retained, no unattempted IDs.
The actor was not replayed. Post-purge cold FUSE and independent normal rclone
readbacks matched both final files' expected sizes and full SHA-256 values;
FUSE writes returned EROFS. The later fresh-TLS preference and the wider
fault/endurance matrix remain open. The complete 1 GiB cycle separately
passed GC, purge and ordinary rclone readback.
[Native 3 GiB acceptance](ORDINARY_LARGE_FILE_TIER.md#signed-422-during-the-post-purge-3-gib-cold-read).

P0-04 implementation checkpoint, 2026-12-06. Added a separate opt-in 4 GiB
ordinary-publication tier using 4 MiB blocks and the existing 96 GB large-file
payload-ledger ceiling. Default per-file and cumulative limits are unchanged;
existing 3 GiB scopes remain within their prior ledger bounds. The native VPS
stock/FUSE offline run passed automatic publication, independent full SHA,
cold full read/ranges and EROFS in 2h56m33s with 1.7 GiB peak memory and no
swap. The full native `pkg/chunkfs` suite and focused 4 GiB ledger/volume tests
also passed. The run did not access SberDisk; stdout was lost with the SSH
connection, so only systemd exit status and resource evidence remain. Live 4 GiB
provider publication, cleanup, quota and resource acceptance remain open. See
[the large-file tier report](ORDINARY_LARGE_FILE_TIER.md#2026-12-06--opt-in-4-gib-stockfuse-acceptance-on-the-vps).

P0-04 live checkpoint, 2026-12-07. The fresh 4 GiB real-provider actor failed
at 89.5% after 14,349.60s when a pressure-assembly metadata GET timed out and
the stock client received EIO. Preserve the scope: 769 current + 489 retired
source objects, 6,119 staged records, 1,258 matching durable owned receipts,
no upload-pending marker, no volume pending intent and no final. Ledger
12,629,049,344/96,000,000,000 bytes, 3,011 ops; do not reset or replay. The
service exited, test mount disappeared, peak memory 951.6 MiB, swap 0, and the
read-only production rclone mount/PID remained unchanged. Immutable metadata
GETs now allow one extra retry only after two consecutive timeouts. Full SDK
and ChunkFS unit suites passed on the VPS with the change. A new live scope is
still required to prove the fix; exact cleanup of the failed scope is open. See
[the failure and retry record](ORDINARY_LARGE_FILE_TIER.md#2026-12-07--live-4-gib-attempt-stopped-on-metadata-timeout).

P0-01 layout checkpoint (2026-11-19): new CLI namespaces default to namespace3/
files with original torrent paths and queue publication fences. Whole-list
collision preflight and owner-context GC/purge proof implemented. Full root619/
rclone57/chunkfuse356 race passes; all vet/CLI builds PASS. Final focused stock
full-lifecycle + retained preparation race24.455s PASS. Real actual-CLI stock
preparation PASS225.82s, three finals/four retained sources; independent normal
RO rclone listing/all184021 bytes PASS54.28s. Ledger1784660/20M/48 plus separate
external read reservation1M; main39498671/75M/1479 unchanged. No live delete/
purge; exact four-source continuation prepared, auto-review requires scoped
consent. New-layout real cleanup/fault/endurance and full production remain
open. [Contract/evidence/upgrade](ORDINARY_PUBLICATION_NAMESPACE.md).

Earlier P0-01 foundation (2026-11-18): immutable Volume manifest2 route and
owner-aware SDK full/range/recovery/pruning contract implemented. Fresh real
two4096-byte/same-basename finals PASS49.78s, separate nil-writer original ID/
SHA/source/Range/tree proof PASS23.45s; old main volume/ledger unchanged.
[Evidence and limits](ORDINARY_PUBLICATION_VOLUME.md). Namespace3/layout and
producer fences, sealed original torrent routes, whole-list collisions,
completion/GC integration and fresh stock/FUSE/normal-reader acceptance remain
next. This foundation is not completed P0-01/default production layout.

Earlier P0-01 prerequisite (2026-11-18): caller-bound SDK pending3/receipt2
is implemented with exact local context checks and no legacy adoption/replay.
Fresh real 4-KiB upload/ordinary SDK read PASS30.78s; main volume/ledger
unchanged. Previous test failures and independent GET-only proofs retained.
[Protocol and validation](SDK_UPLOAD_OWNER_CONTEXT.md). Immutable Volume
route, adapter ownership, namespace layout/producer fences, completion/GC
integration and fresh real ordinary output acceptance remain the next block.
This primitive does not complete P0-01 or production acceptance.

Earlier P0-03 checkpoint (2026-11-18): fresh retired-aware actualCLI/stock full
lifecycle PASS553.35s, file1048559/16logical/17owned sources, all17GC+purge
confirmed, quota+1114112/net-1048559, nilwriter/cold13/EROFS. Elevenoldfinals/
4Trash/2refs preserved; host69queue/69SDK/26state byte-identical, pending0.
No intermediate recovery/replay; original failures retained. Exact25→75M
local rotation preserves spend/oldauthority; actualsources33/80, jobs8spent,
sixhistory. Latest39498671/75M/1479,noreset. Runtimeexited/mountabsent/JWT
discarded. Focusedrace91.394s/vet/helper pass; production unchanged sincefull332.
Next P0 code: ordinary physical publication per
[route/format/fencing contract](ORDINARY_PUBLICATION_PLAN.md), then wider
multifile/size/fault/endurance gates. Full P0-01/03 and production remain open.
[Real scope and limits](TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md).

Earlier P0-03 checkpoint (2026-11-18): exact local capacity rotation preserved
old authority/spend; real production-CLI retained completed-job owner GC/purge/
FD/nil-writer/cold12/EROFS PASS386.07s. Ten confirmed source GC+purges,
quota+655360, elevenfinals/4oldTrash/2refs retained, pending0. Host63queue/
39SDK/26nonselectedstate hashes match, oldprefix/fivehistory preserved, no
new source uploads. Samehelper/CLIterminal,mountabsent,runtimeexited/OOMfalse/
JWTdiscarded. Original stock actor remainsFAIL. Test originalSHA overlap guard
hardened; separate original protectedfinal/source GET audit PASS46.81s without
writer replay. Latest20226705/25M/1054,noreset; jobs7/sources16 caps spent.
Finalfocusedrace13.853s/vet/helper pass; production unchanged fromfull332
baseline. Next fresh bounded retired-aware larger/multifile lifecycle,
ordinary layout and broader fault/endurance; P0-03/production remain open.
[Evidence and limits](TORRENT_COMPLETION_RETAINED_CLEANUP.md).

Earlier P0-03 checkpoint (2026-11-18): source-GC over-capacity now emits one
aggregate required/max warning per job/owner, without private paths/IDs.
Deterministic current+Retired/refusal/no-traffic/restart/privacy race checks
PASS77.869s+vet; full chunkfuse race332passes/47skips PASS711.023s, vet/build.
Real old-policy nil-writer diagnostic PASS28.06s; sixadmissions
and evidence preserved, no mutation. Latest11838209/25M/765. Exact local
nextplan keepsjobs7/25M, sources15→16, currentledger/history bound; PREPARED
ONLY, NOT APPLIED. Next separate retained-job owner cleanup, then fresh bounded
retired-aware healthy lifecycle. Production/full P0-03 remain open.
[Evidence and limits](TORRENT_COMPLETION_CAPACITY_DIAGNOSTICS.md).

Earlier P0-03 checkpoint (2026-11-18): new524305-byte/nine-block real stock
production-CLI final completed, but nine current+one Retired source exceeded
exact nine-source cleanup cap. Safe refusal: no new admission/GC/purge attempt;
full actor FAIL523.20s after controlled own-client stop. Old61queue/29SDK/
24state bytes unchanged. Runtime expired/OOMfalse/JWTdiscarded, pre-exit
mountabsence unproven. Separate writer-free actualCLI GET ten-source/final
review PASS49.83s, evidenceexceptbudget identical. Latest11813633/25M/746,
no reset; policies7jobs/15sources have6admissions, current job needs10sources.
Next exact local capacity review + retained cleanup, then fresh bounded
retired-aware full lifecycle and clear capacity-refusal diagnostics. Focused
offline race69.805s/vet/helper pass; production unchanged. P0-03 remains open.
[Evidence and limits](TORRENT_COMPLETION_MULTICHUNK_CAPACITY.md).

Earlier P0-03 checkpoint (2026-11-18): separate EOF-fixed real stock A/B
admitted-purge progress/full automatic final/GC/purge/nil-writer cold11/EROFS
PASS155.08s. Two new64-KiB sources confirmed GC+purge; eight old finals/4Trash/
2refs preserved. Independent host45 queue/21 SDK/20 state byte-identical;
old admissions/history preserved, policies6 spent, SDKpending0. Latest ledger
8,180,061/10M/654 operations without reset. Runtime exited/OOM=false/JWT
discarded. Only test gate changed after full SDK baseline; focused race55.277s,
vet/helper pass. Previous failures retained. Next bounded multi-job/size/fault/
endurance gates; P0-03 and production remain open.
[Evidence and limits](TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md).

Earlier P0-03 checkpoint (2026-11-18): real stock B download/fsync/cloud SHA/
origin/callback during A admitted purge with zero attempts PASS. Whole actor
FAILED133.73s after both new purge POSTs were confirmed; B terminal final/quota
proof stopped, original cause unknown (missing non-provider diagnostic).
Separate exact GET-only recovery PASS37.09s, then independent nil-writer
SDK/cold9/old6 finals/4Trash/2refs audit PASS56.56s; all evidence unchanged.
Host31 old queue/13 SDK/16 state hashes match. Latest ledger6,996,616/10,000,000,
483 attempts, no reset; four-job policies spent, all new sources purge-complete.
Safe classification/result-stage logging and synthetic post-confirmed EOF/
no-replay recovery regression pass; full chunkfuse race/vet/build324 named tests
PASS610.175s. Original failure stays retained; fresh healthy concurrent scope,
broader fairness/fault/endurance/production remain open.
[Evidence and limits](TORRENT_COMPLETION_PURGE_STOCK_PROGRESS.md).

Earlier P0-03 checkpoint (2026-11-18): approved cumulative rotation applied
locally without resetting4,911,612 bytes/239 attempts. Real normal-TLS actual
production CLI uninterrupted future stock/final/GC/permanent-purge/quota/cold7
PASS140.29s. Exactly one new64-KiB source purged; available+65536 during purge,
net cycle-4096 for the new ordinary final. Six finals/two active refs/four old
Trash retained. Host23 old queue/9 SDK records byte-identical. Separate fresh
completed GC/purge GET-only CLI repeat PASS57.09s, all evidence unchanged.
Latest ledger5,829,555/6,000,000,334 attempts; policies spent at2 lifetime jobs,
no reset/replay. All runtimes terminal/exited/OOM=false/JWT discarded. User
authorizes necessary payload increases without repeated consent. Broader
purge/client fairness, real fault/endurance and production remain open.
[Evidence and limits](TORRENT_COMPLETION_ROTATED_STOCK.md).

Earlier P0-03 checkpoint (2026-11-18): separate bounded scoped owner purge
policy/ledger now follows completed dynamically owned GC, with durable lifetime
limits and no unknown POST replay. Full chunkfuse race/vet PASS292 named tests;
offline future stock/final/GC/purge/cold plus actual owned SIGKILL passed.
Real actual production CLI mounted purge/independent final-ID/SHA/absence/
+65536-byte quota/cold RO/completed nil-writer proof PASS106.14s. One purge
policy consumed; four old Trash IDs, five finals and two active refs retained.
Latest root26cb ledger4,911,612/5,000,000 (88,388 left), no reset. Next:
uninterrupted new real future lifecycle, policy rotation, broader fairness/
endurance/fault acceptance; P0-03 remains IN_PROGRESS, production unaccepted.
[Contract/evidence](TORRENT_COMPLETION_OWNER_PURGE.md).


Earlier P0-03 checkpoint (2026-11-18): bounded version3 automatic soft-delete
now handles future completed jobs with durable upload provenance, fresh exact
ID/SHA/dependency proofs and persistent cumulative admission limits. Full
chunkfuse race/vet PASS265 named tests; real stock/final/one64-KiB GC/cold6
files PASS53.74s, independent nil-writer completed repeat PASS12.46s, whole
proof unchanged. One-job policy is spent; latest original root26cb ledger
4,743,676/5,000,000 (256,324 left), no reset. Next: automatic owned purge,
lifetime policy rotation and broader fairness/endurance; P0-03 remains
IN_PROGRESS and production is unaccepted. [Contract/evidence](TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md).


Earlier P0-03 checkpoint (2026-11-18): new immutable source uploads persist
private ID/size/SHA origin before pending release; historical chunks remain
unowned. Full root/chunkfuse race+vet and real SDK/kernel/source-SHA/cold RO
canary PASS26.82s. Same root26cb ledger4,068,135/5,000,000, no reset.
This is the prerequisite for bounded dynamic cleanup, not its implementation;
next: consume these receipts with bounded persisted policy/admission and retain
all existing final/reference/quarantine proofs. Automatic purge and production
remain open. [Contract/evidence](TORRENT_OWNED_SOURCE_PROVENANCE.md).


[Общий backlog и правила доказательств](../TODO.md). Цель — существующий
Transmission, затем отдельная совместимость qBittorrent. Собственный
торрент-клиент не разрабатывается; исторические peer-wire эксперименты
в chunkmerge не являются целевой реализацией.

## P0-01

**Полный жизненный цикл. Приоритет P0; статус IN_PROGRESS.**

- Отдельная проверка qBittorrent 4.6.3 с libtorrent 2.0.10 на Linux
  через настоящий FUSE. Настройки клиента по умолчанию воспроизвели
  `file_mmap: No such device` на первом файле. Для проверенной версии
  выберите **Advanced → Disk IO type → POSIX-compliant** и перезапустите
  клиент. В Web API 4.6.3 этому соответствует `disk_io_type=2`.
  [Версия интерфейса и настройка](https://github.com/qbittorrent/qBittorrent/blob/release-4.6.3/src/gui/advancedsettings.cpp).
  [Реализация Web API](https://github.com/qbittorrent/qBittorrent/blob/release-4.6.3/src/webui/api/appcontroller.cpp).
  В этом режиме два штатных клиента скачали через loopback два файла
  на 7 340 078 байт. После перезапуска клиента и монтирования сохранились
  114 688 байт подтверждённого прогресса. Force Recheck обнаружил
  намеренно повреждённый кусок 65 536 байт, а повторное подключение
  сидера восстановило его. Полные SHA-256 обоих файлов совпали в
  холодном read-only монтировании с `EROFS`. Прогон занял 74 секунды,
  пик памяти 74 854 400 байт при лимитах 1 CPU и 2 ГиБ. События OOM
  отсутствовали. Первый POSIX-прогон сохранил оба файла, но истёк на
  восстановлении куска без перезапуска сидера. Облачная публикация
  из qBittorrent остаётся отдельной проверкой.

- Результат: single/multifile торрент автоматически проходит Transmission →
  ChunkFS → immutable blocks → completed verification → final publication →
  independent readback → GC → cold remount, без ручных size/SHA на каждый файл.
- Реализовано: [FUSE](../integrations/chunkfuse/tree_fuse.go),
  [namespace](../integrations/chunkfuse/namespace.go),
  [final/GC](../pkg/chunkfs/finalize.go),
  [SDK adapter](../pkg/chunkfs/sberdisk_adapter.go).
  `IMPLEMENTED/OFFLINE_TESTED/LIVE_TESTED` — частично;
  `PRODUCTION_ACCEPTED` — нет.
- Доказательства: [v112](RW_V112_REAL_FUSE_AND_TRANSMISSION.md),
  [v116](RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md),
  [v121](RW_V121_BATCH_PUBLICATION.md),
  [offline full chain](../integrations/chunkfuse/backend_transmission_sdk_integration_test.go).
  Исторический v97 вручную вызывает final/GC; это не automatic live pipeline.
  Новый [approved manual GC + final-only cold](TORRENT_COMPLETION_REAL_REVIEWED_GC.md)
  прошёл на real stock single/multi, source refs=0 и exact owned trash proof.
  Более поздний [bounded automatic stock/final/GC/purge/cold13](TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md)
  прошёл без промежуточного maintenance/recovery, включая Retired sources.
- [Обычная физическая публикация](ORDINARY_PUBLICATION_NAMESPACE.md) теперь
  реализована по умолчанию для новых namespace3: исходные logical paths,
  отдельный `files/`, stock automatic finals и обычный RO rclone проверены
  на real API. Legacy namespace1/2 сохраняют старый final layout.
- Отдельно согласованный real mounted GC/purge того же теста прошёл для
  четырёх чанков. Вернулось 256 КиБ квоты, все три исходных ID/SHA финалов
  и cold final-only read подтверждены. Шесть real SIGKILL границ нового
  layout прошли, пять заданий восстановились, одно заблокировано до POST. См.
  [cleanup and recovery evidence](ORDINARY_PUBLICATION_RECOVERY.md).
- Осталось подтвердить более крупные торренты, длительную работу и recovery
  после обрыва реального HTTP-запроса в новом layout.
- qBittorrent completion wrapper реализован отдельно от Transmission hook:
  зарегистрированный v1 infohash передаётся через аргумент `%I`, wrapper
  проверяет ровно 40 hex-символов и вызывает только локальный
  `enqueue-completion`. Linux gate дополнительно гоняет stock multi-file
  торрент через kernel ChunkFUSE, production wrapper и настоящий offline
  completion queue/worker; сверяет финальные размеры/SHA, запрещает запись
  через FUSE и после холодного read-only remount читает только готовые finals.
- 08.12.2026: добавлен отдельный Linux CI gate на штатном Ubuntu 24.04
  qBittorrent 4.6.3/libtorrent 2.0.10. Он проверяет сохранённый и активный
  `DiskIOType=Posix`, локальный private multi-file webseed, загрузку в реальный
  kernel ChunkFUSE, точные байты/SHA и однократный вызов production wrapper с
  фактическим `%I` без SberDisk API. Test-binary cross-compile и vet прошли;
  hosted runtime пока не подтверждён. Offline completion/final и cold read
  покрыты; live SberDisk publication и GC/purge для qBittorrent остаются
  открытыми.
- 08.12.2026 follow-up: qBittorrent FUSE gate теперь требует успешного SIGINT
  и нулевого exit code клиента, а не только успешной загрузки и callback.
  Linux/amd64 test-binary cross-compile и go vet прошли. Hosted kernel runtime
  и live cloud publication остаются открытыми.
- 08.12.2026 follow-up: gate теперь использует production `register-completion`
  и `enqueue-completion` CLI, доводит задание до `complete` через настоящий
  offline worker, проверяет сохранённые final receipts, EROFS и холодное
  read-only чтение finals. Linux/amd64 cross-compile и vet прошли; исполнение
  на hosted kernel CI и live SberDisk publication остаются открытыми.
- 08.12.2026 follow-up: добавлен отдельный opt-in
  `TestQBittorrentPOSIXKernelFUSERealSberDisk`. Он требует отдельный уникальный
  root, verified TLS/auth и quota preflight; durable plan фиксирует исходные
  файлы/SHA, infohash и лимит 8 МиБ. Сценарий сохраняет исходные чанки и два
  финала, записывает provider-ID receipts и проверяет холодное чтение новым
  read-only SDK-клиентом; GC, soft-delete и purge отсутствуют. План создаётся
  отдельным `SBERDISK_LIVE_QBITTORRENT_PREPARE_ONLY=1` запуском без облачных
  изменений; writer требует точный `SBERDISK_LIVE_QBITTORRENT_PLAN_SHA256`, а
  durable consumed marker запрещает replay после начала writer. Добавлены
  безсетевые Linux unit cases детерминированности плана, лимитов, точного SHA
  и отказа при изменении плана; они входят в `chunkfuse-core` CI. Linux/amd64
  test-binary cross-compile and ChunkFUSE vet passed. The first live actor
  passed on the target Ubuntu 24.04 VPS but used namespace2; production mount
  review found only legacy `chunkfs/` and `final/` entries, so it does not
  establish the planned ordinary namespace. It remains a valid legacy-path
  callback/cold-read test and must not be replayed.
- 08.12.2026 follow-up: the qBittorrent real-provider harness now passes the
  completion queue as the immutable publication binding on both writer and
  cold RO mounts, and asserts namespace version3, `files/` prefix and exact
  queue binding before starting the torrent. The previous live scope remains
  consumed; a new unique PREPARE_ONLY plan and fresh ordinary-layout live run
  are required. No test result is claimed for this harness change until its
  Linux kernel-FUSE and real-provider runs complete.
- 08.12.2026 follow-up: the corrected harness passed on the Ubuntu 24.04 VPS
  under `-race` in 43.22s. Fresh scope
  `/_go_sberdisk_rwtest_v153qbittorrent_a4dc1f85b96e3c72`, infohash
  `44c76dfba73a6acf328abd79e03888ab46bc85f0`, plan SHA-256
  `be0ff326cfeb13cba1b97d68402046e75895bd9228178c03bc82393b4f9e53a4`.
  qBittorrent 4.6.3 downloaded both files through kernel FUSE; the queue
  worker completed two namespace3 finals. Cold RO FUSE verified both full
  sizes/SHA, returned EROFS for writes, and the continuous production RO
  rclone mount read both `files/Release/...` paths with matching full SHA.
  The ledger ended at 2037812/8388608 bytes and 29 ops without reset; no
  source cleanup or purge ran. The scope remains consumed and its sources,
  finals and evidence stay retained. Test mount/client/processes were absent;
  production RO PID 2123201 remained active with zero restarts. At teardown
  VPS disk use was 84% with 6,942,318,592 bytes free; available RAM was
  2,567,303,168 bytes, swap 0. Production-service cgroup memory events were
  all zero. Race binary SHA-256
  `315d97588e826696d09aa0f53a1152e666f7125982173abf592ac1fb2a0116a5`;
  saved final-receipt SHA-256 `4aebec1fa714ce23ba1ccaa08b0e316986dd92c7135017ce9fa056887c3b5410`,
  cold-audit SHA-256 `709a2eae9b6e3cdce1e21cd6933d56cbe3c05fb43e2eaeedd2bfc6d135a460bb`.
  This closes the namespace3 live two-file qBittorrent path check only;
  hosted CI, larger workloads and live fault/restart/endurance remain open.
- Historical namespace2 qBittorrent live run used plan SHA
  `d824b68e529ac07736339c8aedd86e38f0f29d14ad7ed1758a55f1699aa45a21` and root
  `/_go_sberdisk_rwtest_v153qbittorrent_9ed13986f1604a47`. It downloaded two
  files (330778 B total), the production callback registered both, the queue
  worker published two finals, and cold legacy FUSE verified their full
  size/SHA; writes returned EROFS. Receipts: `Release/alpha/a.bin`,
  196625 B, SHA-256 `f1157f3aad4bdd0d4185a25d35a06514e6b5df2bfb81c400bbdf5ac9e723c92e`,
  provider ID `93b5781c03743c9d4a068dd4393bc0fa`; `Release/beta/b.bin`,
  134153 B, SHA-256 `24040bd90d17e9f6161a7080437844eb0b8e3753799405244997161ff0964b39`,
  provider ID `b4eb47ce93f57d953081434cefef4fa1`. The ledger ended at
  2037812/8388608 bytes and 25 ops (1699584 B application traffic;
  458752 B cold-read traffic). Sources and finals remain; this test performed
  no GC, soft-delete, or purge. The durable consumed marker forbids replay.
  Teardown confirmed qBittorrent/test mount absent and production RO PID
  2123201 unchanged. The production mount exposed neither planned ordinary
  file; probing it returned ENOENT. Its ledger/receipts are historical and
  its plan is consumed. Hosted CI, namespace3 live acceptance, larger workloads
  and live fault/endurance remain open.
- DoD: оба layout проходят полный цикл автоматически и повторно после
  restart; final bytes независимы; повторный completion не создаёт копий;
  только finals видны пользователю; manifests/receipts/ledger сохранены.
- Тесты: unit path mapping/idempotence; kernel FUSE + stock Transmission;
  fault между каждым durable stage; live single и multi, затем cold remount
  и GET-only inventory. Для очистки в одноразовом sandbox зафиксировать
  точные ID, размеры, хеши, принадлежность и сохранённые ссылки.
- Зависимости: P0-02/03/04/05, P1-01; P1-04 для production endurance.
- Риски: публикация нескольких файлов не атомарна; callback/100% клиента
  сами по себе не доказывают содержимое; разрыв журнала нельзя скрывать.

## P0-02

**Автоматическая финализация. Приоритет P0; статус IN_PROGRESS.**

- Результат: completion hook лишь ставит bounded durable задание; независимая
  проверка исходного `.torrent` и текущих данных автоматически получает
  size/SHA-256, запускает существующий finalizer и фиксирует результат.
- Код: [batch CLI](../integrations/chunkfuse/finalize_batch.go),
  [manual action](../integrations/chunkfuse/finalize_cli.go),
  [Volume.Finalize](../pkg/chunkfs/finalize.go),
  [single parser](../pkg/chunkmerge/torrent_v1.go),
  [multi parser](../pkg/chunkmerge/torrent_v1_multi.go),
  [tree IO](../integrations/chunkfuse/namespace_io.go).
- Уже есть: clean-source preflight всего batch, ≤2 finalizers, общий RAM/GET
  budget, durable final intent, GET-only RecoverFinal, запрет повторного POST.
  Для непроверенного ordinary intent recovery снимает локальный `pending3`
  после сверки полной SHA-256, ID, доступной ревизии и исходной квитанции
  этой попытки. [Границы восстановления](ORDINARY_PUBLICATION_RECOVERY.md#resume-when-the-owner-receipt-is-already-durable).
  `IMPLEMENTED` — ручной путь; `OFFLINE_TESTED/LIVE_TESTED` —
  [v121](RW_V121_BATCH_PUBLICATION.md),
  [batch regression](../integrations/chunkfuse/finalize_batch_test.go).
  Добавлены [queue](../integrations/chunkfuse/completion_queue.go),
  [worker/seal](../integrations/chunkfuse/completion_worker.go),
  [producer CLI](../integrations/chunkfuse/completion_cli.go),
  [stock hook](../deploy/transmission/sberdisk-complete.sh).
  Новый [отчёт](TORRENT_COMPLETION_ACCEPTANCE.md) и
  [тесты](../integrations/chunkfuse/completion_test.go) подтверждают
  `IMPLEMENTED`, focused fault/race и SDK HTTPS kernel `OFFLINE_TESTED`,
  single/multifile automatic `LIVE_TESTED` (65,38 с).
  Open FD read/EROFS, duplicate event, independent finals и cold remount
  прошли. [Шесть SIGKILL границ](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md)
  теперь тоже прошли offline и live (505,02 с): 5 complete и 1 safely blocked,
  fresh FUSE bytes/EROFS, zero uncertain final replay. `PRODUCTION_ACCEPTED`
  — нет. Bounded held-response shutdown и отдельный GET-only cold recovery
  на том же реальном fixture подтверждены: [отчёт](TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md).
  Writer-script сохранил FAIL на cold GET HTTP 502; follow-up PASS 21,79 с
  без SDK writer, с complete queue и неизменным SDK marker. Первые две
  source preparations и все их intents сохранены; upload replay не было.
- Действия: зарегистрировать immutable metainfo/infohash до получения события;
  принять проверенный Transmission hook; сохранять queue intent до ACK;
  самостоятельно проверить все torrent pieces (включая пересечение файлов),
  затем SHA-256 каждого файла ограниченным буфером. Владелец namespace должен
  сериализовать seal с Write/Truncate/Rename/Unlink; не открывать второй writer
  поверх `.tree-lock`. Открытый FD должен читать, но не менять sealed data.
  Обрабатывать повторные события, restart, backoff до первого POST и quarantine
  после неизвестного POST. Сохранять worker state и ограничить queue/parallelism.
- Выполнено в текущем проходе: описанный producer/verification/seal/bounded
  worker путь; 64 active jobs/128 файлов, ≤2 finals; unknown final applied/absent
  mock и explicit GET-only recovery без нового POST. Оставшиеся действия:
  wider fault acceptance и полный учёт ресурсов. Глобальный mutation lock теперь
  освобождается после durable seals до remote final; stage scan не ждёт
  Volume lock проверенного clean sealed файла. Реальный второй stock клиент
  прошёл download/fsync/independent cloud read при удержанном ответе первого
  финала; оба automatic finals/cold remount PASS 446,24 с, sources retained:
  [отчёт и пределы](TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md).
  Синхронизация самого sealed FD также освобождает global admission и
  сохраняет Volume checks: red/green + kernel/offline race/vet + усиленный
  real pending-fsync/two-client/final/cold PASS 422,75 с,
  [отчёт](TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md). Обязательная original queue
  identity и compact seals теперь сохраняются в namespace format v2;
  omission/identity replacement/lost seal proof отклоняются до mount.
  [Kernel/offline/live old-new CLI proof](TORRENT_COMPLETION_BINDING_ACCEPTANCE.md).
  RO queue-bound mount восстанавливает seals без worker. Bounded history
  реализована: 1024 full receipts/8192 seals/64 МиБ, no evidence deletion;
  [offline/SIGKILL/live GET-only proof](TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md).
  На отдельной local copy оригинального real fixture восстановлен archived
  seal и освобождены 64 active slots без SDK writer. Binding v2 защищает
  только queue-enabled старые mounts; новый namespace v2 закрывает также
  omission и отвергается предыдущим owner даже без queue flag.
  Bounded normal unmount during an unknown final response is live-tested with
  same-fixture GET-only recovery. Real session-creation and multipart-body
  SIGKILL cuts also pass separately. Graceful cancel during a blocked
  read-only source GET preserves attempt=0 and no seal (2026-12-09 offline
  VPS regression). General HTTP/2 cancellation and live simultaneous
  client/FUSE-owner crash remain open. Не повторять уже реализованную очередь заново.
  Actual SIGKILL до/после seal, final intent, SDK return, Volume Verified и
  queue complete проверены; recovery runbook и selected local status доступны.
  Обработчик читает задание и публикует событие уже завершённого задания
  вне общего замка записи. Проверка источника и фиксация seal выполняются
  под прежней защитой. На `9429f76` удержание замка очереди задержало запись
  в независимый файл. С исправлением запись подтвердилась при занятой
  очереди, а после её освобождения исходное задание опубликовало три файла.
  После публикации байты независимой записи совпали. Прошли 16 повторов
  этой регрессии с `-race` и семь смежных проверок ChunkFUSE за 260,669 с,
  включая два параллельных Transmission, SIGKILL и холодное чтение. Vet и
  сборка CLI прошли на одном CPU с лимитом 2 ГиБ и без событий памяти.
- DoD: пользователь не вводит hashes/sizes; premature/spoofed/duplicate events
  не публикуют повреждённые данные; single/multi проходят callback → verified
  finals на том же живом mount; открытые FD безопасны; restart не повторяет POST.
- Тесты: unit metainfo/paths/piece verification/dedup/limits/cancellation;
  race seal против writers/rename; durable queue fault at persist/dispatch/
  commit; offline stock Transmission hook; малый live недеструктивный тест
  с independent fixture. Сохранить sources до отдельного GC-согласия.
- Зависимости: существующие parsers/FinalRAMBudget/Finalize; P0-05 limits.
  Не ждать GC, больших live-нагрузок или VPS, чтобы реализовать этот этап.
- Риски: SHA-1 v1 — проверка протокола, не криптографическая доверенность
  metainfo; не брать ожидаемый hash из непроверенного облачного объекта.
  v2/hybrid, renaming в клиенте, incomplete-dir и selected-files требуют
  явной поддержки либо отказа, а не ложного completion.

## P0-03

**Owned GC, selective purge и квота. Приоритет P0; статус IN_PROGRESS; bounded automatic real lifecycle PASS; wider fairness/fault/endurance open.**

- [Непрерывный actual-CLI stock lifecycle после cumulative rotation](TORRENT_COMPLETION_ROTATED_STOCK.md)
  PASS140,29с на реальном API: one64-КиБ source purged, quota+65536/net-4096,
  cold7/nil-writer completed proof. Отдельные fresh completed GC/purge CLI
  PASS57,09с; metadata/old receipts неизменны, ledger без reset. История двух
  lifetime jobs сохранена; broader purge/client fairness, fault/endurance и
  `PRODUCTION_ACCEPTED` остаются открыты.


- [Scoped owner transactions](TORRENT_COMPLETION_SCOPED_GC.md): opt-in policy/tx
  Version2 и GCProtocol2, disjoint writes/producers после admission, durable
  job/seals/ownership/physical-metadata recovery после unrelated changes.
  Default v1 и SDK quarantine остаются глобальными. Kernel/unknown/SIGKILL
  offline proof прошёл. [Отдельно разрешённый real stock/admitted-GC/cold](TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md)
  PASS109,03 с и nil-writer completed repeat PASS19,12 с с неизменным evidence.
  Все4 разрешённых источника в Trash; новый source и4 finals сохранены.
  Dynamic lifecycle/purge automation/общая fairness/production ещё открыты.

- [Optimistic owner preflight](TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md)
  освобождает namespace mutation lock только для начального uncached GET proof.
  Whole-list revalidation и atomic queue admission откладывают stale snapshot
  до durable intent, с per-job backoff 1 с..1 мин. Admitted GC/recovery/fences
  остаются глобальными; динамические policies/fairness/purge automation открыты.

- Результат: удаляются только точные временные объекты без активных ссылок,
  после свежего независимого подтверждения final; dry-run и durable audit;
  адресный purge освобождает измеренную квоту либо остаётся BLOCKED.
- Реализовано: [GC/RecoverGC](../pkg/chunkfs/finalize.go),
  [owned receipt](../pkg/sberdisk/sandbox_trash_receipt.go),
  [purge](../pkg/sberdisk/trash_purge.go),
  [adapter](../pkg/chunkfs/sberdisk_adapter.go).
  Исправлен admission до Pruning/delete intent: любой pending SDK upload
  блокирует GC через все wrappers. Kernel mock воспроизвёл прежнее удаление
  пяти sources после GET-only final recovery и подтвердил запрет после fix.
  [Подробности](TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md); реальный GC
  для этого воспроизведения не вызывался.
  `IMPLEMENTED/OFFLINE_TESTED` — основные примитивы;
  `LIVE_TESTED` — scoped exact-ID GC, owned-trash/final-only cold и completed recovery;
  `PRODUCTION_ACCEPTED` — нет.
- Добавлен [read-only plan](../integrations/chunkfuse/completion_gc_plan.go)
  и [detached references/metadata admission](../pkg/chunkfs/cleanup_review.go):
  original completed queue, все live/tombstoned refs, early metadata ceiling,
  uncached whole-file/block SHA + exact current provider ID/size, stale proof,
  alias и quarantine refusal. Output 0600/exclusive под 0700, без SDK writer
  в planner. [Offline и real actual-CLI GET-only proof](TORRENT_COMPLETION_GC_PLAN_ACCEPTANCE.md):
  57,31 с initial и 51,05 с current bounded CLI, тот же audit ledger без reset,
  sources/namespace/manifests/queue/journal unchanged. Это не GC acceptance.
- Evidence: [v104 audit](RW_V104_REAL_PROVIDER_WRITE_AND_TRASH_AUDIT.md),
  [finalize tests](../pkg/chunkfs/finalize_test.go),
  [SDK purge tests](../pkg/sberdisk/sandbox_trash_receipt_test.go),
  [HTTPS final/GC](../integrations/chunkfuse/backend_network_budget_sdk_integration_test.go).
  v104: Trash +1 МиБ, used unchanged. У старых v104 объектов нет нового
  pre-delete ownership receipt: не считать их пригодными для autopurge.
- [Explicit unmounted executor](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md)
  повторяет whole-plan review, связывает exact ID/size с одним POST,
  сохраняет intent/owned receipt до отправки и требует exact-ID trash proof
  до commit. Durable queue fence/GCProtocol=1 блокируют RW и старые producer
  CLI; RO чтение final доступно. GET-only recovery без writer и resume только
  untouched keys прошли race/verified-CA SDK/actual offline SIGKILL/kernel/CLI
  проверки. Исходная offline контрольная точка: full chunkfuse race/vet
  157,391 с, final focused 7,488 с. Новая live приёмка записана ниже.
- [Новая approved GC приёмка](TORRENT_COMPLETION_REAL_REVIEWED_GC.md): четыре
  точных 64-КиБ источника soft-deleted, два complete tx; fresh второй план
  совпал с approved identity set. Writer-free final-ID/SHA/owned-trash и
  kernel final-only cold/EROFS PASS 31,09 с, completed recovery CLI 56,89 с.
  Ledger 3 798 168/5 000 000 без reset. Квота не освобождена; purge не разрешён.
  Первый cold helper bootstrap hang сохранён: logger/time.Local stack;
  поздний helper с ранним логом не доказывает production bootstrap fix.
- [SDK purge recovery](TORRENT_OWNED_PURGE_SDK_RECOVERY.md) добавил durable
  exclusive attempted/completed receipts, GET-only inspection/recovery без
  writer, foreign quarantine и completed-idempotence guards. Stale-owner
  replay red/green и full root/chunkfuse/rclone race/vet прошли. Real inspector
  дал 4 owned candidates / 8 GET / verified TLS на readonly source volume;
  original test exit потерян при pause, observation file сохранён. Это не
    permanent-delete или quota acceptance; следующий CLI блок описан ниже.
  - [Whole-list purge actions](TORRENT_COMPLETION_PURGE_ACTIONS.md) теперь
    реализованы: exact-plan SHA, fresh uncached final/dependency/persisted
    metadata review, queue/SDK intents, PurgeProtocol=1 fence, GET-only recovery
    без writer и untouched-only resume. Full root/chunkfuse/rclone race/vet
    PASS; SDK HTTPS lost-response/foreign-quarantine/stale-evidence guards
    PASS. Actual production GET-only planner PASS 34,09 с, 4 owned trash IDs /
    262 144 bytes, 3 finals / 184 021 bytes; ledger 3 982 189/5 000 000 без reset.
    Последующая отдельно разрешённая live приёмка записана ниже. План сам
    по себе не является согласием на удаление.
  - [Approved real purge/quota/cold](TORRENT_COMPLETION_REAL_PURGE.md): четыре
    exact owned ID / 262 144 bytes, actual production CLI exit0 / 68,25 с,
    measured available +262 144 / used -262 144. Независимый writer-free
    original-final-ID/SHA/cold kernel RO/EROFS PASS 25,21 с; completed GET-only
    CLI repeat PASS 33,06 с, tx bytes unchanged. Ledger 4 902 294/5 000 000,
    все runtimes terminal/stopped/OOM=false/JWT discarded. Пять actual SIGKILL
    cuts прошли OFFLINE на verified loopback SDK HTTPS, не real-provider.
    Automatic cleanup/layout и production не приняты.
  - [Durable cleanup events](TORRENT_COMPLETION_CLEANUP_EVENTS.md) реализованы:
    completion сохраняет queue/job/seal-bound immutable event до archive;
    RW startup восстанавливает gaps из completed/history без callback.
    Local reconcile/status, bounds 1088/4 MiB, corruption/backpressure и actual
    local outbox SIGKILL проверены. Full chunkfuse race/vet 295,663 с; real
    duplicate current-CLI producer + metadata-only SDK audit PASS 10,76 с,
    ledger 4 902 294/5 000 000 без payload/mutations. Это не cleanup authority;
    последующий exact-ID consumer описан ниже; wider admission остаётся.
  - [Owner-side GC consumer](TORRENT_COMPLETION_OWNER_CLEANUP.md) теперь
    реализован с exact-ID private policy/hash и separate cleanup approvals,
    fresh final/dependency review внутри единственного mount owner, durable
    event/policy/GC intent и no-replay stop/freeze при pending. Completed manual
    GC/purge history adopted без POST. Full chunkfuse race/vet 256,001 с,
    183 named pass/26 skips; kernel open-FD/EROFS/cold 4,01 с. Это global
    admission lock во время cleanup, не general fairness/dynamic automation.
    Новый real stock-client fixture PASS 134,88 с без удаления, четыре sources/
    три finals retained, ledger 1 784 660/5 000 000. Worker live gate требует
    отдельного exact scope; он впоследствии разрешён, но live попытки FAILED
    до удаления. [Crash proof и retained live failure](TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md):
    offline actual worker SIGKILL/GET recovery/untouched resume PASS 8,163 с;
    real source ID/SHA GET PASS 16,51 с, zero-attempt GET-only recovery PASS 15,33 с.
    Current recovered tx/attempts=0/fence retained, ledger 2 814 550/5 000 000;
    не сбрасывать/не replay/не запрашивать заново то же согласие.
    Автоматический purge не подключён.
  - [Explicit recovered startup](TORRENT_COMPLETION_RECOVERED_STARTUP.md) теперь
    проверяет одну exact-policy GET-recovered tx до mount, отказывает при
    unconfirmed/foreign/quarantine и продолжает только untouched IDs.
    Full chunkfuse race/vet 288,511 с, 201 named pass / 31 skips; targeted 29,739 с.
    Real same-scope startup multi + mounted single consumer PASS 83,44 с,
    четыре confirmed source soft-deletes; independent writer-free original
    final-ID/SHA/owned-Trash/cold RO PASS 23,34 с и completed repeat PASS 16,67 с,
    proof bytes unchanged. Ledger 4 582 966/5 000 000; прежние FAIL сохранены,
    исходная execute cause неизвестна. Динамическая policy/fairness/purge
    automation и production открыты; нового purge-согласия для root нет.
  - Действия: scoped owner live acceptance, finer admission/fairness/dynamic
    policies/purge consumer, wider fault acceptance,
  отдельное согласие на новый необратимый purge scope. Предшествующая
  [новая normal-path подготовка](TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md)
  PASS 131,69 с: stock single/multi, три finals/четыре sources, два private
  actual-CLI плана. Ledger 1 338 495→1 784 660/5 000 000; SDK pending 0;
  originals/finals/sources retained на этапе подготовки; последующий scoped
  GC/cold принят отдельно выше. [Source snapshot pins](TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md)
  уже защищают старые поколения и ownership lock до stream Close; red/green,
  full race/vet и real GET-only copy canary PASS 11,94 с. Для automatic GC
  нужны finer admission/fairness и wider consumer acceptance; manual executor
  остаётся unmounted, первый owner mode описан выше. Real source read не
  заменяет delete/trash acceptance.
  Остальные real-provider unsent/mid-request crash cuts требуют новых
  отдельных scoped fixtures/согласий. Для любых новых purge scopes использовать
  только owned candidates с receipt **до** soft-delete, fresh exact plan и
  отдельное irreversible согласие; текущие четыре ID уже completed/purged,
  не использовать их как свежие targets и не повторять POST.
- DoD: чужие/активные/непроверенные объекты никогда не удаляются; неизвестный
  ответ не повторяется; restart завершает local commit по GET proof;
  final-only cold read совпадает; measured quota/trash и точный scope в отчёте.
- Тесты: unit ref-count/ownership/stale-plan/dry-run/no POST; fault applied
  delete + lost response, corrupted receipt и missing final; integration
  GC с открытыми final readers; только отдельно разрешённый bounded live
  soft-delete/purge. Account-wide `/trash/delete` запрещён без исключений.
- Зависимости: P0-02 seal; P1-01 reconciliation. Live gate: новое явное
  согласие на конкретный destructive plan и подтверждённый selective contract.
  Независимые offline dry-run/ref checks доступны без этого согласия.
- Риски: flattened trash path и basename недостаточны; soft-delete не
  освобождает квоту; расход sources+final+trash входит в quota preflight.

## P0-04

**Файлы существенно >100 МБ. Приоритет P0. Статус IN_PROGRESS.**

- ChunkFUSE проверяет весь диапазон записи до допуска в staging.
  Контроль через ядро FUSE воспроизвёл отклонённую запись с принятым
  префиксом в один байт и расход 16 384 байт за четыре операции после
  группы ошибочных запросов. Теперь запись за лимитом и отрицательный
  truncate сохраняют оба manifest и нулевой расход. Запись последнего
  разрешённого байта по-прежнему проходит. Проверка повторена 32 раза
  с `-race` на одном CPU и с лимитом 2 ГиБ. На VPS прошли ещё восемь
  повторов с лимитами 25% одного CPU и 512 МиБ, без сети и доступа к JWT.
  [Отчёт VPS](VPS_KERNEL_PREFLIGHT.md#2026-12-04--chunkfuse-range-admission-on-the-vps).
- При настроенном лимите файла `statfs` округляет виртуальную ёмкость
  вверх до целого блока. Контроль через ядро FUSE показывал 99 999 744
  байта при лимите 100 000 000. Исправление показывает весь лимит,
  допускает запись последнего разрешённого байта и отклоняет следующий.
  Прошли 32 повтора с `-race`, четыре смежные проверки FUSE за 184,155 с,
  включая параллельные Transmission. Vet и сборка CLI прошли. Контейнер с
  одним CPU и 2 ГиБ завершился без событий памяти.
- Непрерывный прогон 1 ГиБ прошёл на целевом VPS с одним vCPU и лимитом
  2 ГиБ. Подтверждены публикация, GC и purge 554 исходных чанков,
  возврат 2 323 644 416 байт квоты, полный SHA-256 после холодного
  монтирования и отдельное чтение обычным rclone.
  [Терминальный аудит](ORDINARY_LARGE_FILE_TIER.md#uninterrupted-native-1-gib-lifecycle-passed).
- Результат: streaming финализация 100 МБ → 256/512 МБ → 1 ГБ → несколько
  ГБ и большие multi-file без RAM/SSD полного размера, с budget/quota audit.
- Код: [live cap](../integrations/chunkfuse/backend_live.go),
  [adapter cap](../pkg/chunkfs/sberdisk_adapter.go),
  [ledger](../pkg/chunkfs/transfer_budget.go),
  [parallel final](../pkg/chunkfs/parallel_source.go),
  [spool](../pkg/chunkfs/final_spool.go), [SDK upload](../pkg/sberdisk/sandbox_writer.go).
- Для ordinary layout CLI поддерживает явный потолок 3 ГиБ на файл.
  Выше 1 ГиБ требуется блок от 2 МиБ и доступен накопительный ledger до
  96 ГБ. По умолчанию действуют 100 МБ на файл и 500 МБ на ledger.
  Штатный Transmission на VPS опубликовал 3 221 225 435 байт в реальный
  СберДиск. Холодное чтение с полным SHA-256 и EROFS прошло. Отдельная
  очистка 925 исходных чанков и последующее чтение обычным rclone ещё
  проходят приёмку.
  [Отчёт 3 ГиБ](ORDINARY_LARGE_FILE_TIER.md#native-3-gib-publication-and-cold-read-passed).
  Непрерывный live-прогон `b551737` со штатным Transmission и kernel FUSE
  завершился за 1746,09 с. Итоговый файл 268 435 419 байт прошёл независимую
  сверку полного SHA-256, сверены 69 исходных объектов, cold RO и EROFS.
  Пик RAM составил 297 992 192 байта, пик namespace 135 802 880 байт.
  Ledger достиг 1 680 479 744 байт в 629 операциях из 6 ГБ.
  [Отчёт 256 МиБ](ORDINARY_LARGE_FILE_TIER.md#2026-11-22--uninterrupted-256-mib-stock-transmission-on-real-sberdisk).
  Следующий непрерывный live-прогон `98020da` опубликовал 536 870 875 байт
  за 4192,95 с. Независимо сверены полный SHA-256, 172 исходных объекта,
  три cold-диапазона и EROFS. Пик RAM составил 374 329 344 байта,
  ledger достиг 3 818 550 999 байт в 1534 операциях из 12 ГБ.
  [Отчёт 512 МиБ](ORDINARY_LARGE_FILE_TIER.md#2026-11-23--uninterrupted-512-mib-transmission-on-real-sberdisk).
  Сценарий 512 МиБ прошёл офлайн со штатным Transmission и kernel FUSE
  за 1194,71 с, включая полный SHA финала, 649 объектов и cold RO. Оценка
  payload 8527085495 байт. Актуальный live-результат приведён выше.
  SDK передал локальному HTTP-серверу 1 ГиБ и 4 ГиБ + 37 байт с точными
  Content-Length и SHA-256. Обе проверки прошли под race. Приёмка
  этих размеров через FUSE и реальный SberDisk впереди.
  [Результаты SDK](ORDINARY_LARGE_FILE_TIER.md#gib-multipart-streaming).
  Отдельный дисковый офлайн-прототип 1 ГиБ прошёл stock/FUSE, полный
  SHA-256 финала, 853 исходных объекта и cold RO за 1939,54 с.
  Оценка payload составляет 13482590099 байт. Она выше 12 ГБ,
  отведённых предыдущему профилю 512 МиБ.
  [Профиль 1 ГиБ](ORDINARY_LARGE_FILE_TIER.md#first-1-gib-stock-and-kernel-prototype).
  Два файла одного торрента 384 МиБ прошли весь офлайн-цикл stock/FUSE
  с куском на границе файлов, полными SHA-256, 113 источниками и
  холодным чтением обоих файлов. Пик namespace составил 203403264 байта.
  [Многофайловый профиль](ORDINARY_LARGE_FILE_TIER.md#disk-backed-384-mib-multifile-stock-profile).
  Первый live-прогон 512 МиБ остановился при upload session EOF на 20,4%.
  GET-only сверка подтвердила контрольный блок и отсутствие точного ожидающего
  имени в листинге. Неопределённый исход session сохранён вместе с маркерами.
  На другой области свежий профиль Transmission с полной проверкой
  восстановил прерванный торрент 512 МиБ. ChunkFS опубликовал и сверил
  все 536870875 байт, 312 исходных объектов сохранены. Непрерывная
  приёмка из пустой области остаётся открытой.
  [Отчёт о восстановлении](ORDINARY_LARGE_FILE_TIER.md#full-transmission-recheck-publishes-the-retained-512-mib-final).
  Файл 117440549 байт прошёл stock/kernel цикл офлайн и на реальном API.
  Полный независимый SHA, 92 исходных ID и cold RO ranges подтверждены.
  Реальный прогон занял 1193,26 с, пик RAM 154816512 байт,
  sampled state 16883712 байт, ledger 1358954607/2 ГБ/671.
  Повторный непрерывный live-прогон 112 МиБ с прямой публикацией из
  staging завершился за 1744,98 с. Проверены полный SHA-256, десять
  исходных объектов, три cold-диапазона и EROFS. Пик RAM 299868160 байт,
  sampled state 101187584 байт, ledger 448888943/2 ГБ/76.
  [Отчёт](ORDINARY_LARGE_FILE_TIER.md#real-staged-publication-at-112-mib).
  Следующий файл 268435419 байт прошёл офлайн за 689,37 с с блоками 2 МиБ.
  Проверены полный SHA, 417 исходных объектов и cold RO. Peak sampled
  state 34131968 байт, application payload записи и публикации 3739287516
  байт. Первый live-прогон остановился на 74,9% после HTTP 502 при проверке
  загруженного блока. Отдельный штатный RO mount подтвердил исходную SHA-256
  и восстановил один блок 2 МиБ за 40,05 с с одним учтённым GET.
  Для HTTP 502 от signed download проверка pending-блока допускает один
  повтор GET с отдельным резервированием, полной сверкой размера и SHA.
  Регрессия проверяет исходы при повторном 502, лимите и отказе авторизации.
  Второй live-прогон проверил весь торрент и сохранил 344 исходных блока.
  Очередь заблокировалась через 30 минут после callback при пустом staging,
  без намерения финала и без pending SDK. Журнал сохранил итоговый статус,
  точная причина не установлена. Ledger 2277507072/6 ГБ/1088, пик RAM
  172183552 байта. Отдельное продолжение с тем же журналом и параллельным
  SHA-чтением опубликовало первый финал за 555,19 с, сохранив 344 квитанции.
  Ledger 3351248822/6 ГБ/1348, peak RAM 87969792 байта. Очередь теперь
  разделяет верификацию и публикацию отдельными проходами с deadline 30
  минут каждый. Проверенный файл запечатан до первого POST. Race 63,362 с
  с матрицами SIGKILL и stock lifecycle, vet и CLI build PASS.
  Независимый live-аудит с ограниченным параллельным GET проверил полный
  SHA и ID финала и 344 исходных объектов за 928,11 с. Холодный kernel RO
  прошёл три диапазона и EROFS. Вместе с предыдущим остановленным
  последовательным аудитом ledger 4808769388/6 ГБ/2663. Изначальный
  непрерывный stock-прогон сохранил статус FAIL.
  Новый прогон 256 МиБ с буфером 64 МиБ остановился на 75,7%.
  GET-only проверка и FUSE на отдельной копии подтвердили 2 МиБ
  ожидающего блока по исходной квитанции. Прогон сохранил статус FAIL.
  [Отчёт о восстановлении](ORDINARY_LARGE_FILE_TIER.md#stock-kernel-checkpoint-with-a-64-mib-staging-budget).
  Прогон 256 МиБ с буфером 128 МиБ остановился на 65,6% после HTTP 502
  в multipart POST. Сверены 1304 записи и точный SHA ожидающего блока.
  Независимый GET увидел отсутствие имени в листинге. Маркеры и ledger
  сохранились, исход POST остаётся неопределённым.
  [Отчёт](ORDINARY_LARGE_FILE_TIER.md#128-mib-staging-checkpoint-with-signed-get-retry).
  [Размерные пороги](ORDINARY_LARGE_FILE_TIER.md).
  `IMPLEMENTED/OFFLINE_TESTED` — streaming; `LIVE_TESTED` —
  [v114](RW_V114_REAL_LARGE_PARALLEL_FINAL.md)/[v121](RW_V121_BATCH_PUBLICATION.md);
  `PRODUCTION_ACCEPTED` — нет.
- Действия: разнести policy и provider capability; рассчитать upload+source
  prepass+readback+resume worst-case traffic; int64/overflow/metadata count
  audit; configurable opt-in tiers без изменения старого ledger/cap; сперва
  offline большие streams и failures, затем live с рассчитанным бюджетом
  и отдельным одноразовым scope для каждого tier.
- DoD: каждый tier имеет exact bytes/hash, RSS/cgroup/SSD/traffic/quota,
  interruption/restart evidence; multi-file не требует локального места
  полного торрента; неподтверждённый provider session resume не выдуман.
- Тесты: unit overflow/ceilings/huge logical sparse; integration 128/512 МБ
  и GiB streamed mock без huge buffers; fault slow GET/multipart/session;
  staged live в отдельных тестовых областях с накопительным учётом.
  Историческая остановленная ~447 МиБ
  передача не PASS и не доказательство серверного лимита.
- Зависимости: P0-05/P1-01. Для каждого live tier фиксируются точный scope
  и совокупный бюджет. Пользователь разрешил необходимые объёмы payload.
- Риски: streaming session может быть одноразовой; после неизвестного POST
  большой файл остаётся quarantined, а не перезапускается за счёт quota.

## P0-05

**Глобальные ресурсы. Приоритет P0. Статус IN_PROGRESS.**

- Карантинный файл сохраняет свой расход общего staging. Если места можно
  освободить достаточно, ChunkFUSE сбрасывает данные исправного файла для
  записи соседа. При недостатке доступных данных запрос завершается до
  сброса. Отказ новой загрузки сразу останавливает запрос. В kernel FUSE
  контроле старый код блокировал соседа после потери ответа PUT. Исправление
  сохранило pending и исходные байты, разрешило соседнюю запись после
  одного штатного PUT и проверочного GET и оставило общий лимит в силе.
  Запись и truncate карантинного файла не вытесняют чужой staging. Прошли
  32 проверки с `-race`, 14 смежных проверок ChunkFUSE и 384 проверки ChunkFS.
  На VPS прошли ещё восемь повторов под `-race` через kernel FUSE, без сети.
  [Отчёт VPS](VPS_KERNEL_PREFLIGHT.md#2026-12-04--quarantined-staging-pressure-on-the-vps).
- Запись, truncate и `fsync` могут выйти из очереди общего staging при
  отмене контекста. Контроль воспроизвёл ожидание записи после истечения
  дедлайна, пока другой файл держал `fsync`. Исправление прошло 32 повтора
  с `-race`. Каждая из трёх операций вернула ошибку контекста при удержанном
  `fsync`, подтверждённые байты второго файла сохранились. Исходный `fsync`
  завершился после снятия задержки, а новый запрос получил допуск.
  Прошли 27 смежных проверок за 116,592 с, включая kernel FUSE ENOSPC,
  штатный Transmission после SIGKILL и параллельную очистку. Vet и сборка
  CLI прошли на одном CPU с лимитом 2 ГиБ и без событий памяти.
  На VPS прошли восемь повторов отмены и восемь проверок границ файла
  через FUSE. Служба использовала лимиты 25% одного CPU и 512 МиБ.
  [Отчёт VPS](VPS_KERNEL_PREFLIGHT.md#2026-12-04--cancelled-staging-admission-on-the-vps).
- При создании файла ChunkFUSE синхронизирует каталог томов до фиксации
  дерева. При подтверждённом отказе до фиксации удаляется только каталог,
  созданный для этой попытки. При неопределённом исходе фиксации том
  сохраняется. Контроль `c08d3d1` воспроизвёл лишний том после отказа
  `rename`. Исправление прошло 32 повтора с `-race` и шесть проверок
  ChunkFUSE за 30,561 с. После повторного открытия дерева новый файл
  сохранил свой ID, а ранее подтверждённые байты совпали.
  Прошли также реальный FUSE ENOSPC, два Transmission, восстановление
  SIGKILL, vet и сборка CLI. Контейнер с одним CPU и 2 ГиБ завершился
  без событий памяти и оставшихся FUSE-монтирований.
- Результат: 2 vCPU / 2 ГиБ / около 40 ГБ SSD / 1 ТБ cloud; bounded RAM,
  dirty stage/cache/spool/journals, shared upload/GET/pacing и backpressure.
- Код: [namespace IO](../integrations/chunkfuse/namespace_io.go),
  [RAM](../pkg/chunkfs/final_ram_budget.go), [SSD](../pkg/chunkfs/spool_budget.go),
  [network](../pkg/chunkfs/network_budget.go), [ledger](../pkg/chunkfs/transfer_budget.go).
- Уже есть: общий stage, 2-ГиБ free reserve live, bounded cache/spool,
  shared admission, ≤2 batch jobs. `IMPLEMENTED/OFFLINE_TESTED` — частично;
  `LIVE_TESTED` — [v114](RW_V114_REAL_LARGE_PARALLEL_FINAL.md),
  [v121](RW_V121_BATCH_PUBLICATION.md) под cgroup; `PRODUCTION_ACCEPTED` — нет.
  Mounted worker проверяет интервал планирования 500 мс между
  подтверждёнными блоками staging и уступает общий допуск после текущего
  блока. Офлайн-регрессия подтвердила запись и `fsync` другого файла при
  оставшемся staging первого задания. Focused race 46,644 с, vet и сборка
  прошли. [Отчёт](ORDINARY_LARGE_FILE_TIER.md#bounded-reads-for-torrent-piece-verification).
  В отдельном live-сценарии два stock Transmission работали через один
  текущий FUSE mount. Второй файл прошёл запись, `fsync` и readback при
  20 оставшихся staged-записях первого. После автоматической публикации
  независимые GET и cold RO подтвердили три финала и девять источников.
  Исходный отказ второго планировщика сохранён, отдельная проверка прошла.
  [2-client test](../integrations/chunkfuse/backend_two_torrents_sdk_integration_test.go)
  offline, не доказательство fairness/гигабайтного live.
  При фрагментации staging `WriteAt` сбрасывает старые блоки до освобождения
  места для записи. [Регрессия](../pkg/chunkfs/volume_test.go) воспроизвела
  ложный `ErrBudget` до исправления и проверила все байты после reopen.
  ChunkFS race PASS 27,714 с и vet. Focused namespace/SDK kernel/stock/recovery
  race PASS 18,305 с и vet.
  При давлении общего staging сбрасываются старые блоки самого заполненного
  файла до освобождения нужного места. Явный `fsync` сбрасывает все блоки.
  Регрессия на двух файлах подтверждает точное число committed blocks,
  содержимое обоих файлов и полный `fsync`. ChunkFS race PASS 27,744 с.
  Включающие два stock Transmission тесты namespace и kernel FUSE прошли
  race за 27,165 с. Vet прошёл для обоих модулей.
  Повтор 256 МиБ после обоих исправлений прошёл офлайн за 618,58 с.
  В этом прогоне запись и публикация потребовали 3,33 ГБ application payload,
  исходных объектов 353. [Сравнение](ORDINARY_LARGE_FILE_TIER.md#shared-staging-comparison).
  Kernel FUSE проверен при двух реальных ENOSPC в отдельном tmpfs на 32
  страницы. При отказе записи record и отказе записи manifest до rename
  исходные ACK bytes читаются, тот же FD принимает повтор после освобождения
  места, `fsync` и reopen сохраняют байты и учёт. Отказы сохраняют manifest и
  расход 0. После успешного повтора на два блока ledger учитывает два PUT
  и два проверочных GET. [Тест](../integrations/chunkfuse/staging_disk_full_test.go).
  Старые исходники воспроизвели `EIO` через Go overlay. Новый focused race
  PASS 4,093 с, ChunkFS race PASS 32,149 с, vet и сборка PASS. Tmpfs проверяет
  фактический ENOSPC ядра. Длительная работа на ограниченном SSD остаётся
  отдельным критерием приёмки.
  На отдельном дисковом ext4-образе 16 МиБ оба случая прошли в шести
  последовательных race-прогонах. Проверены точный файл отказа, errno
  через FUSE, принятые байты, повтор через тот же дескриптор, fsync и
  переоткрытие с исходным учётом. [Отчёт](ORDINARY_LARGE_FILE_TIER.md#enospc-on-a-disk-backed-ext4-image).
  На отдельном ext4-образе с реальным API проверен порог свободного
  места 2 ГиБ. FUSE вернул `ENOSPC`, сохранил уже подтверждённые байты
  и принял запись через тот же дескриптор после освобождения места.
  Холодное чтение подтвердило три диапазона и `EROFS` с одним GET 64 КиБ.
  [Отчёт](ORDINARY_LARGE_FILE_TIER.md#2026-11-26--live-fuse-staging-at-the-2-gib-disk-reserve).
  Два штатных Transmission одновременно прошли через один kernel FUSE
  с общим staging 6 МиБ на отдельном ext4-образе 16 МиБ. Подтверждены
  прогресс обоих клиентов до callback, два полных SHA, 234 источника и
  cold RO. [Отчёт](ORDINARY_LARGE_FILE_TIER.md#two-stock-clients-on-shared-ext4-staging).
  Расширение до 280 МиБ прошло под race на ext4-образе 64 МиБ с общим
  staging 24 МиБ. Подтверждены 461 исходный объект, оба полных SHA,
  cold RO и отсутствие OOM при 2 ГиБ. Пик ext4 составил 25 731 072 байта.
  Профиль `shared-stock-endurance` прошёл под race за 1877,58 с.
  Два штатных Transmission обработали суммарно 637 534 196 байт через
  один FUSE на ext4-образе 96 МиБ. Оба финала и 1220 источников проверены,
  cold RO и EROFS прошли. Пик ext4 34 508 800 байт при общем staging
  32 МиБ. При лимитах 2 CPU / 2 ГиБ зарегистрировано 0 OOM. Приёмка
  длительной параллельной нагрузки на реальном SberDisk остаётся открытой.
  Новый парный профиль штатных Transmission с общим staging 64 МиБ
  проверен на отдельном нативном Docker-томе. Два финала суммарно
  243 269 620 байт, 113 сохранённых исходных объектов, шесть холодных
  диапазонов и EROFS прошли под race за 303,16 с. Вторая регрессия ext4
  прошла за 196,57 с. Реальный профиль готов к отдельному запуску.
  Отказ network admission или transfer ledger до вызова Store.PutOnce
  позволяет снять локальное намерение immutable PUT. Для этого требуется
  долговечная запись manifest. При отказе обновления manifest или ошибке
  после допуска карантин сохраняется. Регрессия проверяет известный отказ,
  холодное открытие, сохранение ACK bytes и счётчиков, повышение лимита
  по SHA-256 журнала и первый фактический PUT.
  Focused race 2,091 с, ChunkFS race 28,716 с, namespace/SDK/FUSE race
  14,924 с, vet и CLI build PASS.
  Такой же доказуемый отказ до отправки финала снимает только его
  намерение. Регрессии ordinary и legacy подтвердили отсутствие объекта,
  неизменный manifest, сохранение маршрута и расхода, reopen и первую
  проверенную публикацию после увеличения лимита. Расход ранних GET
  сохраняется. Ошибка после допуска финала оставляет его намерение.
  Focused race 1,818 с, ChunkFS race 29,601 с, kernel FUSE race 46,904 с
  с матрицами SIGKILL ordinary и legacy, vet и CLI build PASS.
  Прежний canary-тест ожидал `ErrPending` после доказанного локального
  отказа. Тест теперь проверяет `ErrBudget`, сохранённые staged records,
  восемь проверенных блоков и точные 1 МиБ/16 операций. Дубликат
  `canary-write` отклоняется. Canary/namespace race PASS 13,218 с и vet.
  После обновления ожидания полная офлайн-регрессия прошла. Root 640/10,
  rclone 57/2 и chunkfuse 365/66 passed/skipped. ChunkFUSE race занял
  907,787 с. Vet и сборка текущего CLI прошли. Первый запуск включил
  частные `.go` снимки старой версии из `dist`. Снимки сохранены с
  расширением `.snapshot`, результат первого запуска сохранён.
  Отдельный [live helper](../integrations/chunkfuse/publication_volume_live_test.go)
  готов к проверке финала 4 КиБ с лимитом 16→32 КиБ, сохранением маршрута,
  исходной квитанции и счётчиков. Offline SDK race PASS 8,171 с, vet и
  сборка helper PASS. Реальный тест PASS 81,78 с в отдельном scope, 47
  TLS-соединений с проверкой сертификата. При 16384/16384 байтах и пяти
  операциях финал отсутствовал по независимому GET, manifest и исходная
  квитанция сохранились. После изменения лимита по точному SHA журнала
  первый финал 4096 байт прошёл независимую сверку ID и SHA. Итоговый
  ledger 32768/32768/14, две квитанции, pending 0, без GC и purge.
  Runtime завершился без OOM, временный JWT удалён вместе с tmpfs.
  Отмена во время ожидания внутреннего замка сетевого бюджета теперь
  проверяется до допуска запроса и списания токенов. Старый код допускал
  оба случая. Регрессия подтверждает ноль отправок, нулевой расход сетевого
  бюджета и возврат permit. ChunkFS race 46,974 с, SDK 30,827 с, focused
  kernel FUSE/SDK 15,139 с, vet и сборка owner прошли.
  Общий бюджет временных файлов финализации учитывает активные резервы
  при проверке физического запаса SSD. На ext4 исходный код принимал два
  резерва по 32 МиБ при 48 МиБ сверх минимального запаса. Исправление
  отклоняет второй резерв и допускает его после освобождения первого.
  ChunkFS race 44,987 с, два смежных теста namespace/SDK race 7,929 с,
  vet и сборка CLI прошли. Пока резерв активен, проверка учитывает его
  полностью, в том числе если временный файл уже занял часть места.
  Тот же физический резерв теперь учитывает запись и уменьшение файла
  через staging. При 48 МиБ свободного места сверх минимального запаса
  операции staging и финализации по 32 МиБ допускаются по очереди в обоих
  порядках. Резерв staging действует до возврата операции, включая ошибки.
  Лимит 64 МиБ для временных файлов финализации и минимальный запас SSD
  2 ГиБ сохраняются.
  Обе последовательности допуска прошли 32 повтора с `-race`. Все 180
  тестов ChunkFS прошли за 144,012 с, восемь проверок ChunkFUSE за 224,184 с.
  Среди них реальный отказ ENOSPC на изолированном tmpfs с сохранением
  подтверждённых записей и полный цикл stock Transmission через FUSE и
  локальный TLS. Цикл подтвердил публикацию 33 554 469 байт, GC и purge
  14 чанков, холодное чтение с полным SHA-256 и EROFS. Vet и сборка CLI
  прошли. Контейнер с одним CPU, 2 ГиБ и отключённой сетью завершился
  без событий памяти и оставшихся FUSE-монтирований. Пик составил
  1 310 171 136 байт.
  Сетевой ограничитель даёт накопить токены ожидающей операции на одну
  порцию до 64 КиБ. Короткий запрос ждёт своей очереди при нехватке токенов
  на предыдущую порцию. После допуска порции следующая операция может
  получить токены, пока первая выполняет сетевой запрос. При отмене
  ожидания очередь продвигается, а уже списанные токены учитываются.
  Контроль на `eb2b28e` воспроизвёл преждевременный допуск короткого запроса.
  Исправление прошло 32 повтора с `-race`, все 181 тест ChunkFS за 150,214 с
  и четыре проверки ChunkFUSE за 220,557 с. Два параллельных Transmission
  прошли общую запись через FUSE. Цикл с локальным TLS подтвердил публикацию
  33 554 469 байт, GC, purge 14 чанков и полный холодный readback. Vet и
  сборка прошли в контейнере с одним CPU, 2 ГиБ и отключённой сетью.
  Пик составил 1 030 205 440 байт, без событий памяти и оставшихся
  FUSE-монтирований.
  ChunkFS учитывает фактический размер сериализованного манифеста в
  общем физическом резерве. Проверка выполняется до создания временной
  копии рядом с текущим манифестом. На `41da745` запись подтверждала
  512 байт при недостижимом тестовом пороге свободного места. Исправление
  возвращает отказ до подтверждения записи, сохраняет манифест и старые
  байты и допускает запись после восстановления резерва. Прошли 32 повтора
  с `-race`, 182 теста ChunkFS за 214,518 с и шесть проверок ChunkFUSE за 249,222 с.
  Среди них локальная TLS-публикация 33 554 469 байт, очистка 16 чанков,
  холодное чтение и реальный ENOSPC на FUSE. Vet и сборка CLI прошли
  на одном CPU с лимитом 2 ГиБ и без событий памяти.
  Для небольших файлов финализатор теперь учитывает полный исходный блок с
  паддингом. При смене блока резерв учитывает одновременное удержание
  двух блоков, а также буфер чтения или подготовки multipart. На ext4
  прежний код публиковал файл 2 МиБ с блоком 16 МиБ при лимите RAM 16 МиБ.
  Исправленная версия отказала до первого GET, сохранила состояние и
  опубликовала точный файл с одной загрузкой после допуска достаточной RAM.
  ChunkFS race 45,590 с, смежные тесты общего бюджета, batch и ENOSPC
  race 15,572 с, vet и сборка CLI прошли.
- На целевом VPS два Transmission опубликовали суммарно 608 МиБ
  через общий staging с лимитом payload 32 МиБ. Пик выделенных
  байт staging составил 34476032, пик RAM 175329280 при 1 CPU
  и лимите 2 ГиБ. Оба клиента продвинулись до завершения любого
  из них. Полное холодное чтение, EROFS и точная квота подтверждены.
  [Терминальный аудит](SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance).
- Действия: учесть metadata/retired blocks/queue, RSS вне reservations,
  число file volumes и освобождение журналов; bounded waiter queues и
  справедливость между торрентами; reproducible disk-full тесты в отдельной
  ограниченной FS. Не заполнять пользовательский SSD для такого теста.
- DoD: длительная смешанная нагрузка при cap SSD существенно меньше общего
  размера, zero OOM, bounded disk/RSS, progress каждого торрента; ENOSPC
  замедляет/возвращает безопасную ошибку без потери ACK writes; ledger не reset.
- Тесты: unit budget/overflow/release/cancel/fairness; race resource pressure;
  kernel multi-file integration; fault ENOSPC/quota/slow remote; metered
  live small concurrency, затем согласованные tiers P0-04 и soak P1-04.
- Зависимости: нет для аудита/инструментов; совместно P0-02 и P0-04 для DoD.
- Риски: application admitted bytes ≠ WAN traffic; reservation ≠ RSS;
  измерение одного small fixture не гарантирует произвольную нагрузку.

## P1-01

**Crash recovery. Priority P1; status IN_PROGRESS.**
- 2026-12-06: recovery now covers a truncated HTTP/1 JSON response, an aborted
  HTTP/2 TLS response stream, a lost multipart response, and a TCP reset after
  the provider reads 32 KiB of a 4 MiB multipart part. Every dispatched POST
  remains quarantined and is not replayed. Six focused race tests passed in
  Docker and on VPS with `PrivateNetwork`, without credentials or provider API
  access. The complete SDK race suite and vet passed in Docker. A reset does
  not prove remote cleanup. The existing active-write simultaneous
  Transmission/FUSE-owner SIGKILL test also passed on the native VPS kernel
  under `PrivateNetwork`: GET-only recovery retained staged data, stock
  Transmission resumed, and the final 8 MiB SHA matched. The same dual-kill
  case then passed against the actual SberDisk API: fresh read-only recovery
  verified eight committed blocks and 48 staged records, enforced EROFS, and
  the resumed final matched the independent 8 MiB seed SHA. Its exact scope,
  plan digest, quota delta and retained receipts are in the
  [live dual-crash report](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md#2026-12-08--live-transmission-and-fuse-owner-dual-sigkill).
  The wider restart matrix remains open. See
  [upload-cut VPS evidence](VPS_UPLOAD_SESSION_RESPONSE_CUT.md) and
  [dual-crash evidence](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md#2026-12-06--current-checkout-native-vps-dual-sigkill-rerun).
- Результат: durable known/uncertain state переживает crash клиента/FUSE/
  VPS и сети, не повторяет потенциально выполненный POST и не теряет ACK bytes.
- Код: [records/recovery](../pkg/chunkfs/volume_io.go),
  [final/GC recovery](../pkg/chunkfs/finalize.go),
  [SDK recovery](../pkg/sberdisk/sandbox_upload_recovery.go),
  [pending namespace](../integrations/chunkfuse/namespace_pending_recovery_test.go).
- Уже: `IMPLEMENTED/OFFLINE_TESTED/LIVE_TESTED` частично;
  [v113](RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md) dirty quiescent kill,
  [v115](RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md) successful receipt loss,
  [v116](RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md) client-only kill.
  Не объявлять эти закрытые подслучаи отсутствующими. `PRODUCTION_ACCEPTED` нет.
  Также приняты шесть completion-queue cuts в
  [новом отчёте](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md); SDK-return cut не
  равен v115 before-SDK-observation или mid-body/session-creation crash.
  Для ordinary layout подтверждён SIGKILL во время первого visibility GET
  после успешного multipart. Независимое чтение до и после сохранило ID,
  ревизию и SHA, а FUSE сохранил чтение исходных чанков и blocked intent.
  Два последующих real SIGKILL прошли на ответе создания сессии и во время
  тела multipart. Источник восстановился в обоих, pending3 сохранился,
  выходные каталоги пусты, повторов POST не было.
  [Отчёт с точной границей](ORDINARY_PUBLICATION_RECOVERY.md).
  Офлайн-тест завершил stock Transmission и отдельный FUSE owner через
  SIGKILL во время активного `pressure_verify`. Свежий GET-only mount
  сверил три исходных куска и staged-записи. Повторный запуск stock
  опубликовал итоговый файл 8 МиБ с независимым SHA и cold read.
  Счётчики подтвердили отсутствие повтора session и multipart исходного
  блока. Два race-повтора и два client-only контрола прошли.
  [Отчёт](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md#2026-12-03--transmission-and-fuse-owner-sigkill-during-an-active-write).
  Первая новая post-GC cold RO проверка зависла в kernel/FUSE; сохранены
  SIGQUIT/logger-time.Local frames и exact own-mount cleanup. Поздний helper
  с ранним logger init прошёл. В отдельном нативном тесте чистый процесс
  production CLI прочитал весь финал 512 МиБ после purge, вернул EROFS
  и завершился после размонтирования. Причина первого зависания неизвестна.
  [Сверка границ](TORRENT_COMPLETION_REAL_REVIEWED_GC.md#retained-first-cold-bootstrap-failure).
- Действия: remaining matrix multipart mid-body/session creation/finalization
  lost responses; stage publish→GC crash; disk reboot emulation;
  missing/corrupt journal. Live active-write simultaneous Transmission/FUSE
  owner SIGKILL уже пройден на реальном API. Реализовать explicit
  reconciliation только при independent proof, retained quarantine иначе.
- DoD: на каждой границе новый процесс открывает тот же ledger/journal;
  ACK bytes восстановлены либо точный недоказанный state блокирует запись;
  нет duplicate POST/data loss. Missing source нельзя объявить recovered.
- Тесты: fault unit/integration 401/403/409/429/5xx, cancellation/network
  loss, corrupted manifest/records; actual owned process SIGKILL; bounded
  live матрица с independent sources и exact signal wait status.
- Зависимости: P0-02 durable queue/ownership; P1-02 для replacement части.
- Риски: успешный GET не доказывает истечение всех upload sessions;
  timeout наблюдения процесса не повод его перезапускать.

## P1-04

17.12.2026 — [живой перезапуск двух загрузок](RELEASE_STATUS.md#live-two-client-recovery-on-the-vps)
прошёл на границе между подтверждёнными записями. Оба файла проверены
независимо через rclone, 45 уникальных подтверждений, pending 0. Потеря
ответа на отправленный POST в этом сценарии не моделировалась.

**Endurance/несколько торрентов. Приоритет P1. Статус IN_PROGRESS.**

- 17.12.2026: re-audited the retained real two-Transmission shared-staging
  endurance actor. It passed for 40,269.87 seconds (11h11m10s), produced two
  finals totaling 637,534,196 bytes, automatically GCed and purged all 1,178
  exact owned sources, and returned exactly 2,470,445,056 provider quota
  bytes. Post-purge cold SHA and EROFS passed for both finals. Peak memory
  155,971,584 bytes, OOM=0, actor exit 0/restarts 0. Its ChunkFUSE binary
  SHA matches the current RC and the relevant runtime/test sources are
  unchanged. The final cumulative ledger snapshot is unavailable. This closes
  uninterrupted endurance, while restart-under-load and injected mixed-workload
  fault recovery remain open. See [the release audit](RELEASE_STATUS.md#endurance-evidence-recheck--2026-12-17)
  and ignored `dist/endurance-052ec61-next/live-snapshot-20261214/`.

- Результат: одновременно несколько stock clients, files, final jobs и GC
  с bounded ресурсами, перезапуском и медленным/недоступным provider.
- Код: [2-client test](../integrations/chunkfuse/backend_two_torrents_sdk_integration_test.go),
  [batch](../integrations/chunkfuse/finalize_batch.go), [network](../pkg/chunkfs/network_budget.go).
- `LIVE_TESTED` для двух Transmission и 608 МиБ суммарно. Оба файла
  прошли проверку полного SHA-256 после холодного монтирования.
  Сохранены 1236 исходных чанков, их размер точно совпал с приростом
  квоты за вычетом финалов. Для production остаётся проверить
  повторную смешанную нагрузку с GC, сбоями и перезапуском.
  [Терминальный аудит](SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance).
- Действия: bounded-duration workload/stop rules, quota/traffic forecast,
  RSS/SSD/queue metrics, stable fixture IDs и error budgets; run short
  offline stress → approved metered live soak → restart under load.
- DoD: нет голодания, повреждения/роста RAM/журнала без bound, корректные
  hashes после cold restart и GC; все процессы терминальны после shutdown.
- Тесты: unit scheduling/cancel; mixed integration with paused/slow provider;
  fault auth/network/GC interruption; live несколько торрентов; qBittorrent
  отдельный compatibility run без обещания по одному Transmission PASS.
- Зависимости: P0-01..05, P1-01, P1-03. Для длительного live-прогона
  предусмотреть бюджет трафика и длительности, а для очистки перечислить
  точные принадлежащие тесту объекты.
- Риски: tiny repeated files не заменяют large-file sustained workload.
