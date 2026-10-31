# План реализации полноценной v1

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

## Обязательный порядок этапов (после read-only stress-test)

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

В настоящий момент условие пункта 3 **не выполнено**:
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
  Доступ к VPS по-прежнему запрещён этим планом.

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
