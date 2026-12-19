# Общая интеграция и release backlog

[Общий backlog / gates A и B](../TODO.md).

## P1-02

**Retained-backup replacement. Приоритет P1. Статус IN_PROGRESS.**

- Результат: проверенная неатомарная замена с explicit recovery каждой
  стадии, защитой конфликтов и безопасным учётом backups.
- Код: [SDK](../pkg/sberdisk/sandbox_replace.go),
  [rclone](../integrations/rclone/backendrw/backendrw.go),
  [CLI harness](../scripts/test_v124_real_rclone_update.sh).
- Уже `IMPLEMENTED/OFFLINE_TESTED/LIVE_TESTED` частично:
  [v123](RW_V123_CLIENT_MANAGED_REPLACEMENT.md),
  [v124](RW_V124_RCLONE_UPDATE.md), [v125](RW_V125_FUSE_UPDATE.md).
  Applied-then-503 mocks сохраняют markers; initial harness failures
  сохранены, same-fixture RO verification прошла без replay.
  v124 stdout/stderr исправлен; v125 live FUSE Update доказан штатно.
  Не требовать заново «добавить Update». `PRODUCTION_ACCEPTED` нет.
- Журнал v2 фиксирует отдельное намерение перед каждым rename и связывает
  три резервации путей с ID транзакции. Race-тесты двух applied-then-503
  границ подтверждают сохранение evidence и отсутствие повторных POST.
- Процессы замены с общим локальным журналом используют один OS-lock
  целевого пути до первого запроса. Linux и Windows проверены.
- `RecoverPublishedReplacement` закрывает журнал v2 по точному transaction
  ID после полного GET-доказательства обоих объектов и итогового каталога.
  Команды `sberdisk replacement inspect|recover` используют исходный журнал
  и выполняют полную сверку без повторного POST.
- `sberdisk replacement resume` публикует проверенный candidate из v2,
  когда первый rename доказан, целевой путь свободен, а второго intent
  ещё нет. Offline fault-тесты проверяют отказ в повторной отправке.
- На VPS принят SIGKILL после второго ответа rename. Независимый GET-only
  observer доказал оба объекта целиком и завершил исходную транзакцию.
- Независимый SIGKILL после первого ответа тоже принят. Продолжение
  отправило только одну подтверждённо новую публикацию и сверило оба объекта.
- До первого rename `replacement resume` сверяет обе версии и свободное
  имя backup. Для стадии подготовки требуется подтверждённая квитанция
  кандидата, связанная с исходной транзакцией. Linux loopback SIGKILL после
  записи этой квитанции пройден. [Проверки ранних стадий](RW_V123_CLIENT_MANAGED_REPLACEMENT.md#resume-before-the-first-rename).
- Подготовлен реальный сценарий обрыва после квитанции кандидата.
  Проверки на VPS прошли в loopback. Его облачный запуск ждёт окна
  после текущей приёмки. [План](RW_V123_CLIENT_MANAGED_REPLACEMENT.md#prepare-the-real-provider-candidate-receipt-cut).
- Действия: provider crash acceptance на оставшихся границах.
  Исследовать server rename/move
  гарантии только по primary/real evidence; документировать gap отсутствия
  имени. Backup lifecycle/dry-run отдельно от удаления, stale generations
  и independent-client races должны блокировать изменение.
- DoD: crash на всех стадиях либо безопасно продолжен, либо блокирован с
  воспроизводимым recovery; оригинал/новая версия сохранены; uncertain VFS
  retry не удаляет старое; same/wider-process conflicts проверены.
- Тесты: unit phase/legacy/corrupt/stale/locking; fault каждой dispatch/
  commit границы; kernel VFS uncertainty; live controlled mid-rename
  helper kill и independent readback. Не rerun old writes ради green.
- Зависимости: P0 приоритетнее. P1-01 добавляет общие crash guards.
- Риски: provider CAS/atomic overwrite не подтверждены; local lock не
  защищает от независимого веб-клиента; backups видны и расходуют квоту.
- 08.12.2026: Windows CI selection дважды воспроизвёл нестабильный teardown
  `t.TempDir` в journal-сценариях с атомарной заменой marker-файлов. Для трёх
  затронутых тестов добавлен собственный cleanup: полный `RemoveAll` остаётся
  обязательным, временные отказы повторяются не дольше 2 секунд, постоянная
  ошибка тест проваливает. Persistent-handle regression прошёл 100 повторов;
  Windows recovery selections и полный SDK suite прошли, vet прошёл. Это
  устраняет флейк тестовой среды и не меняет durability contract.

## P1-03

**Auth/JWT/services. Priority P1, v1 manual delivery verified.**

Current v1 scope supersedes historical topology requirements below.
Private-network delivery to an outbound-only VPS behind NAT is untested
and excluded from v1 by operator decision. Keep Windows delivery manual
and one-shot. [Attended sign-in after a real challenge and a full mount read](RELEASE_STATUS.md#attended-recovery-and-first-mount-read-2026-12-17)
passed using a fresh dedicated profile. Expiry of the existing SSO was not
observed. Earlier open items below reflect previous checkpoints.

- Latest 2026-12-16 boot-path result: `d3b8598` adds an immediate
  `PathExists` trigger while retaining `PathChanged`. A targeted guard passed;
  an isolated live shadow mount passed 146-entry listing and `EROFS` both with
  a present token and after an actual VPS reboot. After the hourly worker
  delivered the tmpfs token, the enabled path watcher started the candidate
  shadow mount automatically. The incumbent production mount was restored and
  verified; temporary units were removed. Exact logs/resources and the one
  non-fatal backend startup error are recorded in [release status](RELEASE_STATUS.md#current-checkpoint--2026-12-16).
- The natural renewal threshold path, forced refresh, forced-worker recovery
  on the next hourly trigger, and synthetic manual-login/SSH-failure handling
  are already verified. A previous real delivery failure was followed by a
  provider-verified delivery on the next hourly cycle; its transport cause is
  unknown. No expired SSO session was deliberately created.
  This 16.12 status was superseded by the 17.12 exact-head rollout below.
  The historical quota variance is accepted as a documented limitation
  under the user's updated criterion.
- 17.12.2026: exact-head CI run `49886530235` passed 8/8 on `70401a9`, and
  the reviewed read-only candidate was installed in production under the
  180-second rollback watchdog. Candidate API listing, both exact sentinel
  SHA/size checks, EROFS, and the same checks after a service restart passed.
  Production is now `fuse.rclone ro`, PID 22454, restarts 0; path watcher is
  active and watchdog is disarmed. The old production unit/config backups
  remain hash-verified. See [the current checkpoint](RELEASE_STATUS.md#current-checkpoint--2026-12-17).
- The current authentication route is restricted PC-to-public-VPS SSH push.
  The private Tailscale/WireGuard outbound-only route for a VPS behind NAT is
  intentionally untested, optional and excluded from v1; it is not a release
  gate. Do not claim this topology is tested. A future live `action_required`
  recovery also remains untested. The hourly
  provider-verified delivery and real candidate mount recovery after reboot
  have passed; no new attended login was attempted.
- 16.12.2026 21:18 UTC isolated network recovery: a shadow read-only FUSE unit
  in its own mount namespace passed a full alpha SHA, then `IPAddressDeny=any`
  blocked only that unit's DNS/network egress. The cold beta read failed with
  the expected transport/I/O error. Restoring egress let the same FUSE PID
  read beta with the original full SHA. Production PID `22454` and its RO
  mount stayed unchanged; the unit, mount namespace and cgroup were removed.
  This verifies recovery after controlled egress loss, not an external carrier
  outage and not outbound-only/NAT overlay. Full private evidence is in
  `dist/auth-connection-recovery-20261216/`.
- The 180-second rollback watchdog is now an executable root-only helper and
  systemd timer. A mocked target-Linux run passed restore, no-marker and
  backup-integrity cases; temporary equivalent unit definitions passed
  `systemd-analyze verify`, and static guards cover the exact units. The exact
  units were installed for the reviewed rollout; the one-shot timer passed its
  guarded window and is now inactive with the marker absent after all checks
  succeeded. It did not invoke rollback.

- 16.12.2026 current checkpoint: hosted CI run `49676620294` passed 8/8 on
  `dfecd69`; hosted artifact digest is
  `f193d5ce5f1219397d010c08789413824dc45cabbe90bd474504e83b9a059c05`.
  The A/B-reproducible product package is from `bcafe38`; the only source
  changes through `6a3eff1` are docs/backlog updates. Exact binary checksums,
  stage receipt and VPS baseline are recorded in [release status](RELEASE_STATUS.md).
- The candidate is staged under a versioned path. The current selector points
  to it solely for the forced auth importer; the active production mount is
  still the original direct `d4a45c9` unit. One manual headless task call and
  one Scheduler run both delivered a provider-verified token. Four
  consecutive 60-minute cycles passed at 21:41:15, 22:41:16, 23:41:18 and
  2026-12-16 00:41:21 UTC with `renewal=ok-or-not-due`; this proves periodic delivery but not renewal
  at JWT expiry. Token field matched
  locally and on VPS in memory; VPS tmpfs ACL is `0600 sberdav:sberdav`. No
  SSO/MFA challenge was required.
- Local follow-up: the repository renewal runner now exits on
  `manual-login-required`, records `delivery=not-attempted`, and leaves the
  existing VPS token in place. PowerShell syntax passed; the pinned,
  networkless Docker static guard passed 5/5. The installed task copy was
  replaced with the hash-matched repository runner and its live delivery path
  passed at 04:03 UTC.
- 16.12.2026 final local candidate `7ed619ef5b17a52c65590d19d0e1a4d5bbe2b43e`:
  the Windows Python CI suite passed 382 tests with 4 expected platform skips;
  `go test -race ./internal/auth ./cmd/sberdisk` passed offline. PowerShell 5.1
  synthetic runtime checks passed both manual-login stop and successful
  stdin-only delivery branches. Two network-disabled Docker builds matched all
  six binary hashes and two verified RC ZIPs byte-for-byte; OOM events were
  zero. ZIP SHA-256 is
  `40375221e9e6d22434a04608ad4572e9846fd7788c4f562c23f4a4a42e57c5fa`.
  Full evidence is retained under ignored
  `dist/rc-current-7ed619e-20261216-055327/`. This source has not been pushed;
  hosted CI for the local candidate is still pending.
  A fresh read-only SSH preflight to the VPS was denied before any command ran;
  no VPS state changed.
- Candidate read-only API listing, isolated FUSE listing/EROFS, explicit
  shadow-service restart, and token-arrival `PathChanged` boot simulation all
  passed. The real production service was not restarted. Whole-VPS reboot is
  untested and not authorized as part of this acceptance.
- 16.12.2026: a PowerShell 5.1 runtime smoke exposed that native CLI stderr
  becomes a terminating `NativeCommandError` with `$ErrorActionPreference=Stop`,
  before `action_required` was classified or logged. The renewal runner now
  captures stdout/stderr with `System.Diagnostics.Process`, enforces a 60s
  deadline, and safely stops child processes after exceptions. Isolated
  synthetic runs passed both branches: manual login wrote both stop statuses,
  exited 1, preserved the previous token and never called SSH; successful
  renewal replaced the test token and delivered its exact value only through
  SSH stdin, recorded `provider-verified`, and exited 0. No token appeared in
  output. The five static auth checks and PowerShell parser pass. These do not
  prove live JWT rotation or replace the already installed scheduled-task copy.
- 16.12.2026 live follow-up: one verified-TLS read-only `GET /profile` using
  the current protected token returned HTTP 200; no profile fields or JWT
  data were retained. At that checkpoint, the Scheduler task remained running.
  Its status log shows four consecutive verified deliveries, then
  `delivery=failed` at 01:43 UTC;
  the installed runner did not capture the reason. A no-payload SSH probe with
  the pinned host and delivery key confirmed that the forced-command guard
  rejects a supplied `true` before token import. The repository runner now
  maps fixed SSH error classes to enum-only status reasons without logging raw
  stderr. Synthetic timeout and forced-command rejection smokes passed; the
  active Scheduler copy was not replaced or restarted at this checkpoint; it
  was subsequently installed and restarted as recorded in
  [release status](RELEASE_STATUS.md#current-checkpoint--2026-12-16).
- 16.12.2026 latest recovery: a read-only check later found the interactive
  worker stopped with Task Scheduler result `0xC000013A`; the cause is unknown.
  The nine required local paths, private token/key ACLs, exact installed-runner
  hash, pinned host key and verified-TLS `/profile` all passed preflight. A
  no-payload SSH probe returned the expected fixed forced-command rejection.
  The existing task was restarted and immediately delivered a
  provider-verified token at 15:56 UTC; it is running now. This restores
  periodic delivery but does not prove expiry rotation or VPS service/reboot
  recovery. See [release status](RELEASE_STATUS.md#current-checkpoint--2026-12-16).
- Follow-up resilience fix: the installed task now retries unexpected
  nonzero exits up to three times, two minutes apart. The expected
  `manual-login-required` path records its status and exits successfully to
  avoid retrying unattended login. A second hourly time trigger now recovers
  externally terminated workers while the interactive session is active.
  An isolated scheduled action was forcibly terminated and restarted on its
  next one-minute trigger. The actual auth task was re-registered with both
  triggers, its runner hash was checked, and provider-verified delivery passed.
  The auth worker itself was later force-killed once; recovery via the hourly
  trigger is recorded below.
- 16.12.2026 forced renewal check: `sberdisk-auth auth browser-renew --force`
  ran once under the real interactive account and dedicated profile, passed
  provider `/profile` verification, and changed the protected local token
  file. No JWT or hash was recorded. This exercises forced refresh, while the
  natural five-day threshold remains untested because the old token had about
  29 days remaining. The actual worker was then forcibly terminated; the
  two-minute `RestartOnFailure` did not recover it, but the hourly trigger
  restarted it at 18:05 UTC and logged `delivery=provider-verified`. The VPS
  kept its RO mount active and the service-user API listing passed with the
  refreshed token. This proves actual worker recovery, with up to one-hour
  latency.
- Still open: exercise a future real `action_required` state; validate
  external-carrier/NAT overlay behavior; prove automatic mount start after token delivery
  on reboot using the candidate path unit; complete mixed endurance/fault
  recovery; then run production switch/rollback and final acceptance. The
  2026-12-16 VPS reboot itself succeeded, but the incumbent legacy mount was
  skipped before token delivery and required one manual start afterward. Its
  read-only API check passed; see [the exact boot result](RELEASE_STATUS.md#current-checkpoint--2026-12-16).
  The historical 8,537,580-byte 4-GiB quota variance is documented but no longer
  blocks release under the user's updated criterion: a later isolated write
  scope's `UsedBytes` increase exactly matched all uploaded sources and finals
  (3,198,156,788 bytes). See `docs/RELEASE_STATUS.md` and
  `docs/SHARED_STAGING_TWO_STOCK_LIVE.md`.
- Exact unit/config rollback copies were created root-only under
  `/var/lib/sberdav-maintenance/` and SHA-match the prior active baseline. The
  production switch/rollback order, including a 180-second timer-based rollback
  and read/full-SHA/EROFS checks, is prepared in ignored
  `dist/production-rollout-review-6a3eff1.json` (SHA-256
  `9b1b3b0675503778a47ea94e7309b8b59f87058bd5e2f5484601f3a728be6c04`). It is
  intentionally not armed or executed before the remaining acceptance gates
  and approved rollout window.

- 15.12.2026 final-acceptance preflight, before any recovery test: the local
  auth/token/profile/key/host-pin/executable paths exist, but read-only VPS
  inspection found the dedicated delivery key absent from `authorized_keys`,
  no forced command in effective sshd config, and the pinned importer missing.
  The existing production mount remains untouched at PID 2123201. Its config
  token path is `0600 root:root` and unreadable by the `sberdav` service user;
  an API listing using the exact mount binary/plugin/config therefore failed
  before provider access with `cannot read token`. Do not start reconnect,
  restart, expiry or unattended-delivery acceptance until the installed unit
  points at an owner-accessible staged credential and the forced-command path
  is installed. No provider object was changed in this preflight.
  A second isolated preflight used a temporary `0600 sberdav:sberdav` copy in
  tmpfs and passed one read-only listing with the exact production
  binary/plugin/config as `sberdav`; names were discarded and the temporary
  file removed. The existing configured path remains wrong. The local forced
  importer now runs the installed token-owner helper before the verified import
  so it can safely handle a root-owned current token; its offline static guard
  and sealed-image shell syntax check both passed before SSH/key installation.
  The static auth service guard passed (5 tests, 1 platform skip), and the
  modified forced-command shell script passed `sh -n` in the sealed Docker
  builder. Source fix is commit `45a8901`; deployment/key authorization and a
  periodic delivery run have not yet been performed.
  The current `/opt/sberdav/current` CLI is an older `052ec614` release and
  rejects `token import --verify`; therefore the forced importer/key must wait
  until the compatible verified CLI from a hosted RC is staged in a separate
  release directory. No import attempt was made.

- 15.12.2026: supersedes the older `action_required` checkpoint below:
  attended Sber ID/MFA and one forced headless renewal from the dedicated
  Chrome profile succeeded with verified-TLS `/profile`; the renewed token
  passed a one-byte read and `EROFS` on the isolated candidate shadow mount.
  Production remained PID 2123201/restart 0. Added verified token import,
  atomic no-op for identical valid credentials, and source templates for a
  restricted existing-SSH push plus Windows logon/hourly task. Go tests/vet,
  Windows/Linux CLI builds, PowerShell parse and static guards passed. The
  one-shot SSH forced-command delivery subsequently passed using a temporary
  `restrict` key and an isolated token path. Remote verified-TLS `/profile`
  returned 200; token mode/owner was `0600 sberdav:sberdav`. The candidate
  FUSE service passed read and `EROFS`, then restarted and repeated both checks
  successfully with zero restarts. The key, token, helper and candidate binary
  were removed; `authorized_keys` returned to its original SHA-256. A Windows
  Task Scheduler run was then exercised in isolation. It failed first because
  the forced helper was missing at its pinned path, then because the `sberdav`
  user could not traverse the root-only test-binary directory. After fixing
  that path permission, a direct provider-verified import timed out at 45s;
  the Scheduler run was not repeated. The task/process were removed and the
  original authorization state restored. The scheduled delivery gate remains
  open, as do reconnect, expiry and reboot. The existing VPS mTLS overlay
  remains unavailable; production is unchanged at PID 2123201/restart 0.

- 15.12.2026 follow-up after the user's fresh login: the project logon/hourly
  Task Scheduler entry installed successfully and its first run found no
  renewal due, but protected delivery failed. A read-only SSH probe showed
  `sshd` rejected the dedicated `vps-token-push` public key. The loop was
  stopped and task removed; no automatic retries remain active. No token was
  logged, and production mount/token state was not intentionally changed by
  this diagnostic. The earlier one-shot forced-command handoff and shadow
  read/EROFS remain valid; unattended scheduled delivery still needs the
  restricted key provisioned on the VPS.

- 14.12.2026: в candidate source исправлено противоречие контракту v1:
  `LoadCredential` snapshot плюс refresh unit перемонтировали FUSE при ротации
  JWT. Теперь mount читает защищённый файл в tmpfs на каждом запросе, а path
  unit запускает только отсутствующий mount. Изолированный native systemd
  probe прошёл первый старт по появлению synthetic token и увидел новую версию
  после atomic rename при том же PID/нуле рестартов. Реальный JWT, production
  mount, overlay и reboot не проверены этой пробой; текущий actor не менялся.
  Evidence: `dist/auth-same-mount-vps-20261214/` (ignored).
- Attended Sber ID/MFA and verified-TLS `GET /profile` are confirmed. A protected
  current-token handoff to VPS tmpfs also passed. Headless renewal still returns
  `action_required`; reconnect, expiry/reboot recovery and unattended rotation
  remain open. No production service restart was needed.
- 13.12.2026 read-only VPS audit: `sberdav-mount.service` runs as `sberdav` and
  its redacted rclone config references `/run/sberdav-credentials/token.json`.
  The file is `0600 root:root` inside a `0700 sberdav:sberdav` tmpfs directory;
  `sberdav` cannot read that source path directly. A one-shot `LoadCredential`
  API probe found systemd's service ACL mode is rejected by the backend's strict
  token-file guard. A private copy on `/run`, owned by `sberdav` with mode 0600,
  then passed a real read-only rclone listing of three entries in an owned test
  scope. The local unit now stages that copy in a dedicated `RuntimeDirectory`
  and removes it when the service stops; focused unit checks pass. The candidate
  a temporary unit mounted only that owned scope, opened the first byte of all
  three files and confirmed kernel `EROFS`; it was stopped and removed. The
  production unit is not installed, and no production credential, service,
  network or mount was changed. `sberdav-auth-watch.service` is not installed/loaded; VPS
  has no Tailscale/WireGuard interface and sshd disables TCP forwarding. Fresh
  production mount, unattended refresh, reconnect, expiry/reboot recovery and
  credential rotation remain open.
- 13.12.2026 auth follow-up: source review found `sberdav-mount.path` only
  activated the already-running mount unit; that does not reload its
  `LoadCredential` snapshot after atomic token rotation. Added a dedicated
  restart unit and bound the path trigger to it. An isolated Ubuntu systemd 255
  transient probe atomically replaced the watched file and observed the dummy
  mount service PID change; its units/tmpfs state were removed. The production
  read-only mount stayed at PID 2123201 with zero restarts. This validates the
  trigger mechanics only: the candidate unit is still not installed, and actual
  unattended renewal and live mount rotation remain open.
- 05.12.2026: исправлены два дополнительных нарушения deadline периодической
  авторизации: ожидание статуса за блокировкой конкурирующего обновления
  и ложный updated после истечения контекста попытки. Отрицательный
  контроль воспроизвёл оба дефекта; 16 race-повторов каждого нового теста
  прошли, Linux Auth/CLI 48 PASS / 2 SKIP и Windows 48 PASS / 5 SKIP,
  vet и контроль OOM прошли. Исходный credential при отказе сохранён.
  Код `8f95bb1`; fresh interactive SSO, MFA и реальный overlay остаются
  открытыми критериями, без попыток обхода интерактивного входа.
- Запросы чтения credentials, принудительного обновления и обновления
  после `401` возвращают ошибку своего контекста, если срок ожидания
  другого обновления JWT истёк. Регрессия со специально задержанным
  источником подтвердила, что отменённые запросы оставили исходный
  файл до завершения одного активного обновления. Старый код задерживал
  запрос после его дедлайна. Прошли 32 повтора с `-race`, 230 тестов
  Auth/CLI/SDK на Linux, `vet`, сборка CLI и 35 тестов Auth/CLI на Windows.
- Результат: штатный bootstrap, bounded renewal, action_required при MFA/
  expired SSO, same-mount credential swap, восстановление служб и разовая
  доставка по ограниченному SSH.
- Код: [auth](../internal/auth), [browser CLI](../cmd/sberdisk/browser.go),
  [watch](../cmd/sberdisk/watch.go), [units](../deploy/systemd).
- Уже: `IMPLEMENTED/OFFLINE_TESTED` основные механизмы;
  `LIVE_TESTED` — [v117](RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md),
  [v119](RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md),
  [v120](RW_V120_SERVER_AUTHORITY_RENEWAL.md) с существующим Windows SSO,
  Docker gateway и реальным 401 synthetic token. `PRODUCTION_ACCEPTED` нет.
- Действия: чистый профиль с attended bootstrap; настоящие MFA/account
  confirmation и expired SSO fallback; non-Windows browser; installation/
  restart/cooldown/notify tests. NAT вне v1.
- DoD: fresh login и documented user action, reauth не петляет; сеть/403/
  429/5xx не запускают лишний browser; mount читает после rotation; service
  reboot и доставка по SSH доказаны без SSO на VPS.
- 27.11.2026: на VPS проверен запуск временного read-only сервиса после
  появления синтетического файла готовности в tmpfs, замена файла без
  перезапуска и повторный запуск после удаления файла. Три чтения с
  реальным API прошли по SHA-256 и `EROFS` с исходным credential.
  Настоящая перезагрузка и перевыпуск JWT по overlay остаются открыты.
  [Инструкции](OFFLINE_RC_BUILD.md#start-when-the-tmpfs-credential-arrives).
- 27.11.2026: native `sberdav-auth-watch.service` восстанавливает файл в
  tmpfs, использует systemd `LoadCredential` и сверяет каждый JWT через
  `/profile`. На VPS в loopback-стенде пройдены первый импорт по mTLS,
  `current` без перезаписи, 401 с `action_required`, 503 с `retry` и
  атомарная ротация с тем же PID. Реальный overlay остаётся открытым.
  [Настройка](OFFLINE_RC_BUILD.md#restore-the-credential-from-the-trusted-agent).
- Тесты: auth/DOM/mTLS unit/race, service integration, injected transport/
  wrong TLS identity, live renewed JWT/revoked/expired cases и NAT; долгий
  expiry soak. Не запрашивать OTP/SSO cookie в чате.
- Зависимости: P1-05 packaging; пользователь нужен для fresh attended login,
  реального VPS/overlay доступа и штатной MFA, когда наступит этот этап.
- Риски: внешний provider требует reauth; автоматика не гарантирует
  вечный login. MFA/CAPTCHA/TLS/Chromium sandbox bypass запрещены.

## P1-05

**Полноценный воспроизводимый релиз. Приоритет P1; статус IN_PROGRESS.**

- 17.12.2026 current checkpoint: exact source `70401a99baaab48bb10abdc9c8ef63c1f11d1d14`
  passed hosted CI run `49886530235` (8/8), including the offline RC package
  verifier. The 960-file sealed source archive is A/B-identical (SHA-256
  `689b0ea6dcf11d9544c328adff70df204699888e250bc68a92c5ad58b6476962`);
  current-source package reassembly is A/B-identical and verifier-clean
  (SHA-256 `29af07f19d7ba9a64681a4d9f0da71cc47ff8d81a51400a020fc1868c49f7b1f`).
  A fresh offline compile of documentation head `bcd873e03ca5d51ddbbcd3032cad74c742b7a446`
  then passed twice on the VPS using separate empty caches, no network,
  1 CPU and 2 GiB memory/swap. Both six-file SHA256SUMS sets are identical
  and match the verified RC manifest; OOM counters are zero, with peaks
  957,018,112 and 833,003,520 bytes. The two build evidence bundles are in
  ignored `dist/rc-current-bcd873e-20261217/fresh-vps/`. The prior local
  Docker Engine remains unavailable, while the exact-source hosted offline
  package job passed on `70401a9`. The reviewed candidate was switched to the
  production read-only mount under the 180-second rollback watchdog. API list,
  both bound sentinels before and after restart, EROFS, service recovery,
  and resource checks passed. Candidate PID `22454`, restart count `0`; the
  watchdog is disarmed after success. The package manifest remains
  `production_accepted=false`, and v1.0 is not published. Open release items:
  exact-head hosted CI for the latest docs commit, live private-overlay/NAT
  validation and a future live `action_required` attended-recovery case.
  Exact records are in
  [RELEASE_STATUS.md](RELEASE_STATUS.md#current-checkpoint--2026-12-17).

- 17.12.2026 continuation, exact local commit `ef6154914dd2d59076cf4a53927432d0e5d49a83`:
  added a bounded two-Transmission shared-staging owner SIGKILL/restart and
  `--verify` recovery case. Linux/amd64 test-package cross-compilation and
  `go vet` passed; the case was not executed natively. The exact source RC was
  assembled twice from the unchanged, independently audited production
  binaries: A/B ZIPs are byte-identical (59,481,658 bytes,
  SHA-256 `69a9114af2d011db246b0108eaa02c6e37a9f18d3af59cce3ed7572a91ae07f8`);
  source tar SHA-256 `981e2d357d99251ea11735f64254fdfd99be8b797fee694da1d6fc2969e5633f`.
  Both package verifiers passed. Evidence is under
  `dist/rc-current-ef61549-20261217/`; manifest remains
  `production_accepted=false`. Current session has neither Docker Engine nor
  SSH-agent access; therefore native restart acceptance and exact-head hosted
  CI remain open, along with private-overlay/NAT and future `action_required`
  recovery. Do not treat package reassembly or cross-compilation as runtime
  acceptance.

- 16.12.2026 current source package: exact source `b198ec19623c48c17fac34d73eae3573c7c1d132`, 957 files, A/B ZIPs byte-identical, both independent package verifies passed. ZIP SHA-256 `b8a90c8bcd91eeeb56d0b71615b4a9bf861bac0122944d038b4fe6bcb36376c`; source archive SHA-256 `3e7354249960abd246b9a099bccfa8c4671b909a3337f24145397894c45c2f8e`. The six Linux binaries were reused from the independently A/B-verified `604cdf9` package because the diff since binary build `9798357` contains no Go, module or offline build script changes. Docker Desktop's engine pipe is absent and the current permission profile cannot start `com.docker.service`, so this did not recompile the binaries. The manifest remains `production_accepted=false`. Exact-source hosted CI remains pending push authorization.

- 16.12.2026 follow-up: hosted run `49647066601` on `d7c4790` failed before
  the qBittorrent/FUSE test, in the apt dependency-install step (exit 100);
  the exact same pinned package set installed successfully in a clean local
  Ubuntu 24.04 Docker container. GitHub exposes the exit result but requires
  repository-admin access to download full job logs. Added three bounded APT
  transport retries without changing package versions. Hosted run
  `49648562269` on `b10ab98` then passed all eight jobs, including that gate
  and the long ChunkFUSE core suite. Artifact SHA-256 is
  `55cb79428051cf476eef1d239b7891a3c4cd93f3f3e955e8630d72d43f5bbebc`.

- 15.12.2026 18:12 UTC: hosted run `49609690744` for exact source
  `13bf25a30894ce867c69d826d052c334700704b1` completed successfully 8/8.
  The `offline-rc-package` job succeeded and GitHub listed artifact `16912283013`,
  `sberdav-internal-rc-13bf25a30894ce867c69d826d052c334700704b1`, 59,445,293
  bytes, not expired. The downloaded outer artifact is 59,445,293 bytes,
  SHA-256 `032c73eee71687efcfc1dffdea1e1d84fe4d193467183681552969684199d5f2`;
  its three-entry inventory and both checksum rows match. The contained RC ZIP
  is 59,443,428 bytes, SHA-256
  `ac2e335c229deda573140697d9b5853c9cc0d6ef4c9630d957cf5f02200edc63`.
  `scripts/package_offline_rc.py verify` passed for the exact 957-file source,
  all six binary/plugin hashes, ELF64 linux/amd64 types, Go 1.26.11 build info,
  plugin isolation and source privacy scan. The hosted job itself completes two
  builds and byte-compares them before upload. Manifest explicitly retains
  `production_accepted=false`; deployment/rollback and final acceptance remain
  open. Local files are ignored under `dist/ci-offline-rc-github-49609690744/`.

- 15.12.2026: a local Docker A/B build of exact `13bf25a` passed for both
  builds and matched all six hosted binary/plugin SHA-256 values, but the final
  local ZIP differed because Windows Git `core.autocrlf=true` converted 109
  embedded source files. Tar metadata was unchanged. A source-archive probe
  using `git -c core.autocrlf=false archive` matched the hosted source SHA
  exactly (`1693931037a6b489e7fb805e7941f853b4c1e49d30912d6130e853d11eb57286`).
  `scripts/ci_offline_rc_package.sh` now pins `core.autocrlf=false` for archive
  creation. The diagnostic Windows ZIP is retained only under ignored `dist/`;
  the corrected local A/B build is complete below.

- 15.12.2026 follow-up: corrected Docker A/B build passed for exact commit
  `5d72ad2` (957 source files). Both packages match byte-for-byte; the verified
  RC ZIP SHA-256 is
  `902c3c6af87a4670779e5444d9991d23b14c21aba42bdcd5eedc67aaf83d4843`.
  Package verification passed; six binary/plugin hashes match the hosted
  `13bf25a` artifact. Peak memory was 770,248,704 and 588,271,616 bytes, with
  zero OOM events. Fresh hosted CI for the fix commit remains pending, and this
  package still has `production_accepted=false`.

- 15.12.2026 documentation-only exact-HEAD follow-up: commit
  `a037b7163b116a1c98aaa9efeffbe7be07c4c86a` passed the full local Docker A/B
  workflow and independent package verification. Package SHA-256
  `426f9b748bd81c95c1a53d40ab0e74eef3c5c800ebfce8f22352039cb4f6d4d4`;
  memory peaks 586,915,840 / 569,618,432 bytes, zero OOM events. Hosted run
  `49626951231` then passed 7/8 jobs; only `chunkfuse-core` failed during
  `TestV118KernelReadOnlyMountBlocksMutations` teardown. Its read/EROFS checks
  completed; ordinary unmount left the test server active past 10 seconds, and
  `TempDir` cleanup found the still-mounted read-only fixture. The test now logs
  unmount errors and attempts `fusermount3 -uz` if the mount remains. Fresh
  hosted CI is required to verify the teardown fix.

- 15.12.2026 candidate `bcafe382aaec994fbee7c21eb092ebb5b14df156` passed the
  full local Docker A/B RC workflow and independent package verify. ZIP SHA-256
  `d08fda6703922a19d60567c6b5772e42d2a098b304d1d008dfb76e50ea0c6d87`; source
  archive SHA-256 `fcedcd685dfdc4b9746d51c713e83080b59a964bf8de4d84cfbda892121fecb2`.
  Peaks 587,182,080 / 558,096,384 bytes; OOM counters zero. Linux/amd64
  compile-only ChunkFUSE test build passed. Hosted rerun remains required.

- 15.12.2026 current source checkpoint `ca5d48a092141f03dcc9d30af1e48fe0f2233c22`
  passed another full local Docker A/B package and independent verify. ZIP
  SHA-256 `ad70673e7b3c3948f8f5b1d36f32ce009a11aa0b8cf31497bf6dd816a8471b08`;
  peaks 584,323,072 / 568,066,048 bytes, all OOM counters zero. Six
  binary/plugin hashes match the green hosted `13bf25a` run. Hosted CI for this
  current range is not yet run; `production_accepted=false`.

- 15.12.2026 final candidate: exact source `45a890154b0929f086b21d252d9b261a9c0561d2`
  passed the corrected Docker A/B package workflow. Both Linux/amd64 builds
  matched byte-for-byte, all six binary/plugin hashes matched the prior hosted
  artifact, and verification passed. Package SHA-256
  `562d37b21c23b00219dee2cc5daa7117eb6c4dd374a935aefb5021b5b49a2c94`;
  source archive SHA-256
  `d42249820cb9013ef74cf22326776a8c424ae356d7060324dbbfbf9a66092616`.
  Memory peaks were 576,278,528 / 564,707,328 bytes, with zero OOM events.
  Hosted CI is pending for this commit; `production_accepted=false` remains.

- 14.12.2026: hosted run [49212665711](https://github.com/SensNyaha/sberdisk-DAV/actions/runs/49212665711)
  succeeded for exact source commit `723f380c454100f9e71413312ebe5e54ac075a16`.
  All eight jobs passed, including actual Ubuntu kernel FUSE, stock crash,
  qBittorrent, Windows journal and reproducible RC packaging. The public jobs
  response is preserved in ignored `dist/postpurge-shared-c2f4920f-20261214/`.
  Historical pending-hosted notes below are superseded for that source commit.
  Deployment/rollback and production acceptance remain open.

- 15.12.2026: hosted run `49354391866` passed 8/8 on `bbc853e`. It predates
  the current verified-import/SSH task source changes; fresh hosted CI is
  required before the new candidate can be considered reproducible.

- 14.12.2026: the actual original production pair `d4a45c9` passed an
  unprivileged scoped fresh-start proof with systemd credential staging,
  loaded-plugin mapping, exact two final names/sizes, first-byte reads,
  EROFS and teardown. No production service was switched. All 4,903
  protected files and production hashes/PID were unchanged; memory events
  were zero. Original ledger retained conservative external-reader
  prepayments (637,534,212 bytes / 48 ops), with no refund/reset; these are
  not observed wire traffic. Evidence: ignored `dist/rollback-d4-20261214/`.
  This closes the old-pair fresh-start prerequisite; actual production
  rollout/rollback, reboot and unattended authorization remain open.

- Результат: проверенные linux/amd64 CLI и парные host/plugin, текущие
  source/CI/docs/units, installation/update/recovery и чистый release ZIP.
- Код: [go.mod](../go.mod), [rclone module](../integrations/rclone/go.mod),
  [CI](../.github/workflows/ci.yml), [integration docs](../integrations/rclone/README.md),
  [systemd](../deploy/systemd), [SECURITY](../SECURITY.md).
- Уже `IMPLEMENTED/OFFLINE_TESTED` — build/test/race/vet и ABI pairing
  в отчётах; `LIVE_TESTED` — отдельные binaries, без deployment;
  `PRODUCTION_ACCEPTED` нет. Исторически CI использовал floating 1.26.x,
  без отдельного ChunkFUSE job; это исправлено в YAML 22.11.2026.
  Подтверждения запуска на hosted runner пока нет.
- 22.11.2026: добавлен отдельный offline ChunkFUSE CI job (gofmt, race,
  vet, Linux owner build и явная проверка обязательных новых тестов);
  все три CI jobs закреплены на Go 1.26.10 вместо floating 1.26.x.
  GitHub Actions checkout/setup-go обновлены до Node24-совместимых v6,
  checkout не сохраняет credentials, workflow-token ограничен `contents: read`.
  Локальная проверка ChunkFUSE race/vet прошла, но GitHub Actions run и
  kernel FUSE/live в CI ещё не подтверждены. Остальные части P1-05 остаются
  открытыми.
- Действия: проверить exact toolchain/build flags/dependencies/ABI manifests;
  CI для всех modules и actual FUSE gates с skip detection; config failures,
  test rootless/least privilege; installation/update rollback. ZIP allowlist,
  secret/private-state scan и licensing/TOS review.
- 08.12.2026: P1-05 переведён в `IN_PROGRESS`: CI теперь включает архивный
  приватный сканер, воспроизводимую offline RC упаковку и отдельный Linux
  stock Transmission/FUSE crash gate с запретом засчитывать skip. Source
  архив commit `704f839` прошёл сканер. Hosted run, полная A/B проверка и
  installation/recovery acceptance остаются незакрытыми.
- 08.12.2026: добавлен ещё один Ubuntu kernel-FUSE gate для qBittorrent
  4.6.3-1build2/libtorrent 2.0.10-1.1build2 с точной фиксацией apt версий,
  проверкой реального `DiskIOType=Posix`, локальной многофайловой загрузки и
  однократного production wrapper callback с qBittorrent `%I`. Linux/amd64
  compile и vet прошли. Source archive commit `3dd2c06` прошёл приватный
  сканер: 949 файлов, 9 082 880 байт, SHA-256
  `82a28b9c8ab9bf4db793f209859d317e463b801c3e6d5b9d517ee2671d18e00b`.
  Hosted runtime ещё не запускался.
- 08.12.2026: live qBittorrent real-provider kernel-FUSE прогон прошёл, но
  production-mount review выявил использование legacy namespace2 вместо
  обычного `files/` layout. Harness исправлен с namespace3 guard; новый live
  scoped run ещё требуется. Hosted GitHub CI, offline RC A/B и deployment/
  rollback acceptance остаются открытыми.
- 08.12.2026: CI и активные Docker toolchains обновлены с Go 1.26.10 до
  security patch 1.26.11; образ сборки релизного ZIP и активные rclone/RO
  WebDAV builders закреплены на одном linux/amd64 Trixie manifest digest.
  RC auditor, упаковщик и fixtures обновлены согласованно. Image build и
  hosted CI ещё не проверены в этом изменении.
- 09.12.2026: на Ubuntu 24.04 VPS прошли полный ChunkFUSE core race suite
  (858,688 с), все обязательные repeat/marker gates, vet, format, owner
  build и `go mod verify` на запечатанном source commit `8022b53` и Go
  1.26.11. Контейнер ограничен 0.75 CPU/1.5 GiB RAM; OOM и перезапусков нет.
  Предыдущие timeout/stale-assertion попытки сохранены как неудачные, затем
  обе регрессии исправлены и подтверждены. Hosted GitHub run, deployment,
  A/B и production acceptance остаются открытыми.
  [Отчёт](RELEASE_STATUS.md#2026-12-09--complete-chunkfuse-core-ci-selection-on-the-vps).
- 13.12.2026: текущий committed HEAD `53a8e47c08858a25cba87cb71a9221b1d5a78a4d`
  прошёл локальный sealed source audit и existing offline RC package workflow
  на pinned Go 1.26.11/linux-amd64 Docker builder. Две независимые сборки
  совпали по всем шести SHA-256; два ZIP (59,394,951 bytes) совпали, SHA-256
  `115f9817538c10642056e8fec95d0c29b20f3039fcbf2eb12560bd2e7fcebb22`.
  OOM counters zero, build peaks 698,273,792/566,304,768 bytes. Artifact
  manifest остаётся `production_accepted=false`; hosted CI для текущего HEAD,
  публикация и deployment/rollback acceptance остаются открытыми.
- 13.12.2026: следующий HEAD `4edb11c1a6f0c86b14b61bb983f0708c2c298bb2`
  также прошёл sealed audit (953 файла, 9 175 040 байт) и две независимые
  pinned Go 1.26.11/linux/amd64 сборки. Все шесть бинарников/plugin hashes и
  две ZIP-сборки (59 395 095 байт, SHA-256
  `fce5da4d322399317dbbe74902b5c582c0addf41788ac4a4f67ec1e3e1f5b774`)
  совпали; OOM=0. Это закрывает локальный RC subgate для credential-staging
  изменений. HEAD на четыре commit впереди `origin/main`; hosted CI для него,
  публикация и deployment/rollback acceptance всё ещё требуют завершения.
- 22.11.2026: три ранее неотформатированных `testdata/*.go` приведены
  к gofmt, CI formatting gate охватывает root `*.go` и `testdata/*.go`.
  Это закрывает известный gap форматирования ChunkFUSE, но не все остальные
  требования воспроизводимой сборки и hosted CI.
- 25.11.2026: внутренний Linux/amd64 ZIP собран из зафиксированных исходников
  и шести проверенных бинарников. Повторная упаковка дала тот же SHA-256,
  распаковка и загрузка rclone-плагинов прошли в Linux Docker без сети.
  [Сборка и проверка](OFFLINE_RC_BUILD.md#2026-11-25-internal-zip).
- 27.11.2026: `stage-ro` атомарно размещает проверенную read-only пару
  в каталоге версии. На VPS прошли staging, загрузка плагина и три
  временных FUSE-монта со старым путём, новым путём и возвратом к старому.
  Проверено полное чтение контрольного файла и `EROFS` в каждом прогоне.
  Развёртывание с перезапуском штатной службы и восстановление после
  перезагрузки VPS остаются отдельными проверками.
  [Инструкции](OFFLINE_RC_BUILD.md#stage-the-read-only-pair-on-linux).
- 03.12.2026 UTC: нативные `.service` и `.path` с общим каталогом версии
  проверены на VPS с локальным FUSE. Пройдены запуск после появления
  файла готовности, переключение пары и откат, полное чтение с SHA-256
  и EROFS. Рабочий сервис сохранил свой PID.
  [Шаблон и проверка](OFFLINE_RC_BUILD.md#native-service-template-rehearsal).
- 13.12.2026: reviewed the current official SberDisk terms. They do not
  explicitly approve the observed unofficial web API; restrictions on mass
  file exchange and provider-controlled limits/stability are now documented.
  The fit of this torrent-storage use case and formal dependency/license
  clearance remain unresolved; see
  [the terms snapshot](OSS_RCLONE_READINESS_REVIEW.md).
- DoD: fresh checkout воспроизводит artifacts; missing plugin/ABI mismatch
  fail closed; go test/race/vet/gofmt во всех modules, RO регрессия; CI run
  и source archive audited; A и B приняты, recovery instructions выполнены.
- Тесты: unit config; integration install/upgrade/rollback; fault corrupt
  config/plugin/credentials; live authorized deployment только после Docker
  gates, без самовольного VPS доступа; secret negative fixtures.
- Зависимости: все P0, P1-01..04, P2 docs/metrics; URL/account topology
  задаётся утверждённым окружением. Канонический module path выведен из
  настроенного GitHub origin; локальные изменения ещё не опубликованы.
- Риски: Go plugin ABI version-sensitive; CI green/ZIP сам по себе не v1.

## P2-01

**Наблюдаемость. Приоритет P2; статус TODO.**

- Результат: active/sealed/finalizing/verified/GC/quarantine состояния,
  source counts, RAM/SSD budgets и measured usage, queue progress, auth/
  last success/error counts; безопасный operator status.
- Код: [provider diagnostics](../integrations/chunkfuse/provider_diagnostics.go),
  [quarantine](../pkg/sberdisk/sandbox_quarantine_health.go),
  [network](../pkg/chunkfs/network_budget.go), [auth watch](../cmd/sberdisk/watch.go).
- Уже `IMPLEMENTED/OFFLINE_TESTED` — whitelisted errors/counters;
  `LIVE_TESTED` — отдельные показатели [v121](RW_V121_BATCH_PUBLICATION.md)
  и [v125](RW_V125_FUSE_UPDATE.md); `PRODUCTION_ACCEPTED` нет.
- В рамках P0-02 добавлен selected local status для registered infohash:
  state/files/seals/attempts/needs_review без private metadata и без вывода
  worker/cloud liveness. [Regression](../integrations/chunkfuse/completion_test.go)
  и [проверка actual blocked queue](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md)
  есть; это не закрывает общую observability P2-01.
- Журнал крупного purge показывает планирование, проверку, исполнение
  и финальную сверку. Счётчик подтверждений меняется после записи
  квитанций на диск и ограничен первым действием, шагом в 32 объекта
  и последним подтверждением.
  [Проверка фаз и неизвестных исходов](ORDINARY_LARGE_FILE_TIER.md#independent-phase-limits-for-large-mounted-purge).
- Ручной GC для планов свыше 100 источников показывает планирование,
  сверку, исполнение и число сохранённых подтверждений. В прогонах с
  лимитом отчёт начинается с первого нового подтверждения. Проверка
  на 172 источниках покрывает продолжение, остановку на HTTP 502 и
  повторное чтение завершённой операции.
- Локальная команда `completion-cleanup-status` возвращает фазы
  soft-delete и purge, число подтверждений, записанных намерений и
  оставшихся объектов. Она читает существующий журнал под блокировкой
  без токена и не выводит ID или пути.
  [Команда и значения полей](TORRENT_COMPLETION_PURGE_ACTIONS.md#inspect-cleanup-from-the-local-queue).
- Действия: snapshot API и CLI, bounded labels, pipeline/GC queue states,
  resource admission vs actual usage, operator alerts без private paths;
  корреляция безопасным transaction/path digest, не signed URL.
- DoD: pending reason и безопасное следующее действие видимы; unhealthy
  state не выглядит ready; JWT/cookie/phone/email/OIDC/private URL никогда
  не попадают в logs/metrics; status чтение не запускает mutation/renewal.
- Тесты: unit hostile secret strings/redaction, race snapshots; integration
  queue transitions/pressure; fault stale/corrupt journal; live aggregate
  status на bounded pipeline. Зависимости P0-02/03, P1-03.
- Риски: unlimited path labels утекут данными/памятью; counters ≠ wire bytes.

## P2-02

Текущий статус уточнён: `RUNBOOK.md` добавлен, а его десять bash-фрагментов,
SHA-проверка архива и read-only `stage-ro` прошли изолированную VPS-репетицию
без credentials и без изменения production mount. Полная live-установка и
пользовательская приёмка остаются открытыми.

**Руководство пользователя. Приоритет P2; статус TODO.**

- Результат: Ubuntu 24.04 → install → auth → mount → Transmission destination
  → automatic final/GC/quota → network failure → VPS reboot → pending diagnosis.
- Код/основа: [README](../README.md), [architecture](ARCHITECTURE.md),
  [units](../deploy/systemd), [security](../SECURITY.md), [release status](RELEASE_STATUS.md).
- Уже `IMPLEMENTED` — частичные инструкции/примеры; `OFFLINE_TESTED` —
  отдельные templates; `LIVE_TESTED` — пользовательский full install нет;
  `PRODUCTION_ACCEPTED` нет.
- Действия: короткий happy path с точными artifacts/options и recovery
  runbook; qBittorrent отдельный status; согласованный private auth topology;
  показать ограничения quotas/trash и experimental status; исторические
  отрицания пометить датами/ссылкой на текущий backlog, не переписывать PASS.
- DoD: fresh Ubuntu operator выполняет весь сценарий без reverse engineering
  docs и ручных SHA/size; после аварии state не сбрасывает; ясно, какой
  endpoint/operation запрещён или требует нового согласия.
- Тесты: docs links/commands/config consistency; scripted install on clean
  offline fixture; fault runbook rehearsal; authorized live user acceptance.
- Зависимости P0-01..05/P1-01/03/05; риски: документировать ещё не принятое
  как обычный production flow недопустимо.
