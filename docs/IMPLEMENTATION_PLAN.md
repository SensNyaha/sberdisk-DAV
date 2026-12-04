# План реализации полноценной v1

## Текущая приёмка на 04.12.2026

После завершения раздачи в штатном Transmission FUSE публикует файлы по
исходным путям в `files/`. Изолированные RW-тесты подтвердили работу SDK
и FUSE, автоматическую финализацию, адресную очистку собственных чанков
и read-only проверку итоговых файлов. Четыре purge на VPS вернули 262 144 байта
квоты и сохранили три проверенных итоговых файла.
[Формат новых томов](ORDINARY_PUBLICATION_NAMESPACE.md) ·
[Приёмка очистки на VPS](ORDINARY_PUBLICATION_RECOVERY.md#four-source-vps-deployment-cleanup).

Два Transmission опубликовали 608 МиБ на целевом VPS с одним vCPU
и лимитом 2 ГиБ. Независимый аудит подтвердил полный SHA-256 обоих
файлов после холодного монтирования, EROFS, 1236 исходных чанков
и точный прирост занятой квоты. Сценарий сохранил исходные чанки.
[Две раздачи на VPS](SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance).

Непрерывный прогон 1 ГиБ прошёл публикацию, GC и purge 554 чанков,
возврат квоты и холодное чтение. Отдельный штатный rclone подтвердил
полный SHA-256 и ID финала. Длительная нагрузка с очисткой остаётся
отдельным этапом приёмки.
[Терминальный аудит 1 ГиБ](ORDINARY_LARGE_FILE_TIER.md#uninterrupted-native-1-gib-lifecycle-passed).

Новый прогон 3 ГиБ опубликовал итоговый файл. Отдельная проверка СберДиска
подтвердила его ID, размер и полный SHA-256, а также все 925 исходных
чанков. Полное холодное чтение, EROFS и сверка занятой квоты прошли.
Офлайн-проверка на VPS подтвердила повышение лимита по точному SHA-256
журнала с сохранением накопленных байтов и попыток. Для исходного прогона
зафиксирован итоговый журнал с лимитом 64 ГБ. Очистка его исходных
чанков требует отдельного прогона.
[Терминальный аудит 3 ГиБ](ORDINARY_LARGE_FILE_TIER.md#native-3-gib-publication-and-cold-read-passed).

В предыдущих прогонах восстановленный файл 1 ГиБ прошёл отдельные GC и purge с возвратом
квоты, полное чтение обычным rclone и холодное чтение через FUSE.
Другой тест 1 ГиБ опубликовал финал. rclone подтвердил весь файл по
ID и SHA-256. Очистка остановилась после 492 удалений, а отдельный GET
нашёл объект с незакрытой попыткой в корзине. Отдельный тест 3 ГиБ
остановился после успешного ответа multipart на ожидании видимости.
Последующий GET подтвердил полный SHA-256 блока. В копии журнала
восстановлена его квитанция, а отдельная сверка подтвердила 246 сохранённых
чанков и точный расход квоты. Ещё один прогон 1 ГиБ остановился
на 59,6% по таймауту отправки multipart. Сохранились исходные квитанции
и ожидающий блок.
[Восстановленный 1 ГиБ](VPS_PENDING_RECOVERY_759EC306_20261129.md#permanent-purge-and-quota-return-confirmed) ·
[Чтение свежего финала 1 ГиБ](LARGE_AUTOMATIC_LIFECYCLE.md#full-rclone-read-of-the-retained-1-gib-publication) ·
[Терминальный отчёт 3 ГиБ](ORDINARY_LARGE_FILE_TIER.md#terminal-3-gib-visibility-failure-and-exact-block-readback).

Полная офлайн-регрессия Linux-кандидата `c2642da` прошла с 624
проверками ChunkFUSE. Шесть бинарников в ZIP совпали со сборкой,
а обе пары rclone и плагина проверены после распаковки.
[Отчёт о кандидате](OFFLINE_RC_BUILD.md#2026-12-04-linux-candidate-from-c2642da).

Очередь работ и условия выпуска A/B ведутся в [TODO.md](../TODO.md#независимые-release-gates).
Там учтены [Torrent Storage](TODO_TORRENT_PIPELINE.md) и
[авторизация, развёртывание и выпуск](TODO_RELEASE.md).

## Исходный план и исторические отчёты

Состояние на 16.11.2026.
Основной rclone backend остаётся RO; экспериментальная запись находится
в SDK/chunkfuse. Последний этап и фактические проверки:
[RW_V124_RCLONE_UPDATE.md](RW_V124_RCLONE_UPDATE.md).
v124: opt-in native rclone Update и Put(existing) через SDK ReplaceWithBackup.
CLI copyto заменил тестовый файл; GET-only verifier основного RO backend
подтвердил обе версии после ошибки harness на stdout/stderr. Запись не
повторялась. Штатный FUSE Update принят отдельно в v125; настоящий
replacement crash/recovery ещё впереди.
v123: SDK ReplaceWithBackup + read-only Inspector; реальная неатомарная
замена 64/128 КиБ сохранила старый backup и новый target с побайтовой проверкой.
Потерянные ответы rename моделируются без повторов и с сохранением журналов.
Rclone Update подключён в v124; настоящий mid-rename crash и resume ещё не приняты.
v121: production `finalize-batch`, до двух финалов с общими RAM/GET/network
лимитами, полный preflight списка и сохранение per-file результатов/intent.
Два real-provider файла >33 МиБ прошли независимые SHA/Range; 68 источников
сохранены, peak 239 046 656 байт. Исходный сбой SDK writer gate сохранён,
исправлен и покрыт тестом; неизвестные POST не повторялись.
v120 подтвердил actual profile 401 для future-expiry синтетического кандидата
агента → одно фоновое SSO renewal → watcher → восстановление того же FD/mount.
JWT claims больше не заменяют серверную проверку в фоновом агенте; сетевые
ошибки и 403/429/503 не запускают браузер. Настоящий отзыв JWT не выполнялся.
v119 добавил periodic renewal в agent и production `auth remote-watch`;
реальный controlled missing-candidate сценарий восстановил тот же RO mount
через фоновый SSO/mTLS/watcher без ручного renewal/второго pull. Службы не
установлены, expiry soak не выполнен; первый запуск имел host deadline,
после исправления завершения оба согласованных процесса прошли.
v118 подтвердил native Windows-agent → Linux mTLS pull и восстановление
реального чтения на том же kernel RO mount/дескрипторе после ротации JWT.
Исходный v116 том защищён readonly; счётчик менялся в audit-копии состояния.
v117 подтвердил headless SSO через существующий Windows профиль, штатное
обновление рабочего token store и локальный mTLS/401/206 handoff. Fresh-profile
bootstrap, expired SSO/MFA и настоящая outbound-only NAT-топология ещё открыты.
v116 подтвердил SIGKILL/recheck/resume stock Transmission на реальном
8-МиБ FUSE-файле, cold SHA-256 и обычный final без удаления блоков.
v115 подтвердил потерю успешного upload receipt/SIGKILL и readonly
восстановление с сохранением quarantine; v114 — реальный final 33 МиБ +
99 байт через параллельный production-путь; v113 — SIGKILL с durable dirty.
Полная v1, unattended SSO expiry cycles, mid-body/session-creation crash recovery, pending-FUSE
reconciliation, simultaneous client/FUSE hard crash и освобождение квоты корзины
не считаются принятыми.

Исправленный 8-МиБ offline-сценарий, воспроизводимый CMD-запуск и полная
race/vet-регрессия прошли. Единственный real API запуск завершился PASS за
455,21 с; квота выросла ровно на 16 МиБ (блоки + final), корзина не изменилась.

## P0 — API контракт и тесты
1. Проверить компиляцию/тесты каркаса; сохранить модульную структуру и чистую git-историю.
2. Из HAR извлекать ТОЛЬКО обезличенные схемы; fixtures без cookies, JWT, code/state, phone/email, SID. Разделять наблюдение и предположение.
3. Расширить SDK: все страницы списка, stat по подтверждённым endpoint, папки, перемещения, переименование, удаление, потоковое скачивание через ограниченный allowlist доменов, Range/206 тесты, загрузка через сессии, таймауты и cancel по context.
4. Запись разрешать только после интеграционных тестов на тестовой папке. Защищать root и подтверждение удаления. Проверить идемпотентность операций, 401/403/404/409/429/5xx, частичные файлы, перезапись, пагинацию.

## P1 — Go AuthManager
1. Ввести CredentialSource и TokenStore, atomic write+read, file permissions, never log secrets.
2. Подтвердить обновление через штатный OIDC браузерный login, не пытаться подделывать JWT или эксплуатировать `cookie2autoupdate`.
3. `local`: chromedp persistent profile, explicit 2-step flow (`Войти через Сбер ID` -> confirmation screen `Да`/`Продолжить`) with DOM-validated selectors, timeouts, MFA/user-action fallback, headless and graphical bootstrap tests. SSO expiry is not known: handle expiry gracefully.
4. `remote`: separate auth-agent with local SSO browser, TLS authenticated endpoint, mutually authenticated pair (mTLS or pinned cert + pairing key); VPS pulls token outbound. Prefer private WireGuard/Tailscale network, no own public relay in v1. No global clipboard or public `/token` URL.
5. `manual`: secure stdin import. Always distinguish JWT validity (server truth) from parsed expiry (unverified metadata).

## P2 — rclone native backend
1. Read official rclone guidance for out-of-tree backends. Pin exact rclone Go dependency and toolchain; do not claim generic `.so` works across versions.
2. Implement fs.Fs and fs.Object, List/Open/Put/Update/Remove/Mkdir/Rmdir/Move only if supported by proven API; expose backend capabilities accurately.
3. Produce buildable linux/amd64 `librcloneplugin_backend_sberdisk.so` or custom rclone binary if plugin ABI mismatch; document `RCLONE_PLUGIN_PATH`, `rclone config`, `rclone lsf`, `rclone copy`, `rclone mount`.
4. Test mount RO initially, and RW only against dedicated test directory after verification. Include mount recovery and atomic JWT swap.

## P3 — CLI + deployment
1. CLI `sberdisk auth login|renew|status|import`, `sberdisk doctor`, `sberdisk ls`; `sberdisk auth-agent serve` for remote mode. No secrets in command line options.
2. systemd services for Linux and Windows Task Scheduler guide for remote auth agent. All processes non-root; browser sandbox enabled; VNC binds localhost and is available only via SSH tunnel for initial bootstrap.
3. Provide `local`, `remote`, and `manual` sample config without secrets. NAT-only VPS scenario documented and tested with outgoing Tailnet connection.

## P4 — release gate
- `go test ./...`, `go test -race ./...`, `go vet ./...`, gofmt; no network needed for unit tests.
- Mock server fixtures with all file operations; optional live tests only with explicit `SBERDISK_INTEGRATION_TEST=1` and disposable directory.
- No secrets in source, git, CI logs, docs, tests, HAR fixtures, binary embeds.
- README install + operations + security + license review for reverse engineering/TOS.
- `v1` is only complete when headless auto-renew works at least in controlled SSO cases, remote mode works through outbound-only networking, and rclone RO/RW tests pass. Document server-imposed reauth as an unavoidable fallback.

## Исходный порядок этапов после read-only stress-test

1. Read-only нагрузка Docker с ограничениями 2 vCPU / 2 ГиБ:
   выполнена, подробности в `docs/LOAD_TEST_2CPU_2G.md`.
2. Подтвердить mutation HTTP API по обезличенным реальным запросам.
   Ни одно тело `POST` не конструировать методом догадки.
3. Включить RW только в отдельном тестовом Docker rclone backend
   и испытать полный цикл создания, загрузки, дозаписи/перезаписи,
   переименования, перемещения, удаления, а также ошибки сервера.
4. Отдельная изолированная папка в реальном СберДиске: подтверждение
   RW в Docker при 2 vCPU / 2 ГиБ с проверкой read-after-write,
   целостности, восстановления и отсутствия затронутых личных файлов.
5. Только после пунктов 2–4 обсуждать установку на VPS.

На момент составления плана условие пункта 3 ещё не было выполнено:
`Put/Mkdir/Rmdir/Update/Remove/SetModTime` возвращают
`ErrReadOnly`. Это подтверждено unit-тестом.

## Выполнено в новом экспериментальном RW-этапе (31.10.2026)

- Подтверждены пять POST-роутов и статусы 201/200 от оператора;
  Go-реестр содержит только наблюдаемые endpoint и HTTP-коды.
- Создан безопасный HAR-анализатор, оставляющий только схему типов.
- Собран отдельный `plugin-mockrw` — production-плагин СберДиска
  не содержит тестовый RW backend.
- Нативный RW FUSE проверен в изолированном безсетевом контейнере
  с 2 vCPU/2 ГиБ: mkdir/create/read/rename/overwrite/delete,
  32 МиБ, 4×8 МиБ и сравнение с локальным backing store.
- Размонтирование, повторное монтирование и проверка 8 МиБ
  случайного содержимого: PASS. OOM=0.
- **Не выполнено:** подтверждение полей POST, реальный SDK upload,
  реальный RW mount СберДиска, тесты сбоев реального API.
  На этом этапе проверки выполнялись только локально.

Полный отчёт: `docs/RW_DOCKER_ACCEPTANCE.md`.

### HAR milestone: write payload schemas

Rename, move, copy and delete payloads are verified and implemented
as SDK builders. Real cloud modification is still disabled.
Create-folder and upload-session request/response formats are
not available in the supplied capture and must be captured separately.

## Docker real RW successfully validated (31.10.2026)

SDK sandbox create/upload/download/delete and native cloud FUSE
create/write/delete tests have passed with 2 CPU/2 GiB RAM,
including parallel 2x4 MiB and one 32 MiB file. Details in
`docs/REAL_RW_DOCKER_ACCEPTANCE.md`.

Remaining work, in order: determine real-cloud overwrite and conflict
semantics; protect partial writes and retry/resume; stabilize correct
TLS certificate-chain trust without `insecure_skip_verify`;
test sustained RW traffic, multi-GB files, simultaneous clients,
network dropouts and token refresh; only THEN discuss VPS.
