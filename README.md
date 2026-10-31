# go-sberdisk — неофициальный Go backend для rclone

**Статус: pre-v1, только чтение.** Это неофициальная интеграция
с недокументированным API СберДиска. Основной способ использования —
**динамический Go-плагин rclone** (Linux `.so`, `-buildmode=plugin`),
а не отдельное файловое приложение.

## Подтверждённые возможности

- Листинг каталогов и пагинация `GET /files`, метаданные объектов.
- Скачивание через `downloadUrl` с точным allowlist
  `download.sberdisk.ru` и scoped-cookie `Authorization`.
- Потоковое чтение, HTTP Range/206, отбрасывание небезопасных редиректов,
  повторное получение истёкшей ссылки на скачивание по HTTP 401/403.
- Read-only FUSE mount, `rclone lsf` и `rclone copy`.
- JWT-файл `0600`, перечитываемый на каждый HTTP-запрос.
- Параметр `insecure_skip_verify` **только для SberDisk**,
  по умолчанию отключён. При включении подлинность TLS-сервера
  **не проверяется**.
- AuthManager с заблаговременным обновлением JWT, mTLS auth-agent
  для приватной сети и экспериментальный Chrome/Edge
  `browser-login` / `browser-renew` через штатный Сбер ID.

**Фактические проверки 30.10.2026:** Ubuntu 24.04.5, Go 1.26.10,
rclone v1.75.2, настоящий аккаунт СберДиска. Через загруженный
Go-плагин и FUSE прошли листинг, чтение первых 4 КиБ,
произвольное чтение с позиции 4 МиБ и полное последовательное
чтение файла 5 307 106 байт. Файлы не изменялись.
Подробно: [LIVE_ACCEPTANCE.md](docs/LIVE_ACCEPTANCE.md).

## Как собрать настоящий Go-плагин rclone

Требуются Go 1.26.x, GCC, Linux amd64 и исходники проекта.

```bash
cd integrations/rclone
mkdir -p ../../dist/plugin
CGO_ENABLED=1 go build -o ../../dist/plugin/rclone ./cmd/rclone-host
CGO_ENABLED=1 go build -buildmode=plugin \
  -o ../../dist/plugin/librcloneplugin_backend_sberdisk.so ./plugin
RCLONE_PLUGIN_PATH=../../dist/plugin ../../dist/plugin/rclone config providers
```

Это **Go-плагин формата `.so`**, а не плагин C ABI.
Его нельзя гарантированно загрузить в произвольный готовый
rclone: хост и модуль должны быть собраны совместимым Go-компилятором
с одним набором версий зависимостей. Не перезаписывайте
уже загруженный `.so`: используйте отдельную папку версии,
остановите FUSE, установите новую версию и перемонтируйте.

Пример rclone-конфигурации **без JWT внутри**:

```ini
[sber]
type = sberdisk
token_file = /run/sberdisk/token.json
insecure_skip_verify = false
```

```bash
export RCLONE_PLUGIN_PATH=/opt/sberdisk-plugin-current
export RCLONE_CONFIG=/run/sberdisk/rclone.conf
/opt/sberdisk-plugin-current/rclone lsf sber:
mkdir -p /mnt/sberdisk
/opt/sberdisk-plugin-current/rclone mount sber: /mnt/sberdisk \
  --read-only --vfs-cache-mode=off
```

Указанный JWT-файл создаётся доверенным auth-агентом или
защищённой локальной передачей. Без JWT к чужому облаку доступа нет.

## Проверенное Ubuntu-окружение в Docker Desktop

- `go-sberdisk-ubuntu`: изолированный mock для тестов.
- `go-sberdisk-live`: контейнер с настоящим API и FUSE.
- Активный плагин: `/opt/sberdisk-plugin-v6`.
- Диск: `/mnt/sberdisk` внутри Ubuntu, **не** сетевой диск Windows.
- `/run/sberdisk/token.json` хранится в tmpfs (0600).
- Для текущей сети включено только локальное для backend
  `insecure_skip_verify = true` — небезопасный режим, без
  установки дополнительных центров сертификации в Windows.

Проверка:

```powershell
docker exec go-sberdisk-live findmnt -T /mnt/sberdisk
docker exec go-sberdisk-live bash /tmp/live-read-smoke.sh
docker exec go-sberdisk-live bash /tmp/live-full-read-smoke.sh
```

## Нагрузочные испытания Docker на 2 vCPU / 2 ГиБ

Проведена серия реальных read-only FUSE-тестов с cgroup-лимитами
2 vCPU, 2048 МиБ RAM, swap=0: 96/96 чтений успешно, около
212,5 МиБ полезных данных, ошибок и OOM нет. Для текущего соединения
2–4 читателя оказались эффективнее 8. Случайные чтения создавали
заметный дополнительный сетевой трафик; уменьшенный VFS-буфер
сократил его примерно на 58% при небольшом снижении скорости.

**Полный отчёт и обезличенный JSONL:**
[docs/LOAD_TEST_2CPU_2G.md](docs/LOAD_TEST_2CPU_2G.md).

**Проверка RW в Docker пройдена** для create-only сценариев и
реальных файлов до 32 МиБ. Блокирующие условия перед VPS:
перезапись, восстановление после сетевого обрыва, TLS-сертификаты
и более длительная нагрузка. Production backend `sberdisk`
по-прежнему возвращает `ErrReadOnly`.

## RW-испытания в изолированном Docker

Создан отдельный **тестовый** backend `sberdisk_mockrw` в собственном
нативном Go-плагине. Его хранилище — только локальный каталог внутри
контейнера без сети и без JWT; к реальному СберДиску он не обращается.

На Docker Ubuntu с лимитами 2 CPU / 2 ГиБ прошли:
создание, перезапись, переименование и удаление файлов и каталогов,
32-МиБ файл, 4 параллельные записи по 8 МиБ, сравнение с реальным
локальным хранилищем, сохранность 8-МиБ файла после размонтирования
и повторного монтирования FUSE. OOM=0.

Этот первоначальный **локальный mock** не подтверждал реальное
облачное API. Позднее полный цикл создания/загрузки/скачивания/удаления
был восстановлен и проверен на отдельном облачном тестовом каталоге.
Production backend `sberdisk` по-прежнему только для чтения.
На VPS ничего не переносится.

[Отчёт о Docker RW](docs/RW_DOCKER_ACCEPTANCE.md) ·
[Подтверждённые HTTP-операции](docs/API_FINDINGS.md).

HAR подтвердил JSON-формы переименования, перемещения, копирования
и удаления; следующий HAR дополнительно подтвердил создание папок,
загрузочные сессии и multipart-передачу файла.
[Обезличенная схема](docs/perf/sberdisk-observed-write-schema-redacted.json).


## Реальный RW FUSE в Docker (экспериментальный backend)

На Docker Ubuntu с cgroup 2 vCPU / 2 ГиБ RAM / без swap протестирован
отдельный нативный Go plugin `sberdisk_rw_test`. Он ограничивает все
записи уникальным каталогом `/_go_sberdisk_rwtest_...`.

- Создание каталогов и загрузка 16 КиБ через SDK; независимая
  загрузка обратно, сверка SHA-256, удаление: успешно.
- FUSE create/write/read/delete: успешно.
- Два параллельных файла по 4 МиБ и отдельная побайтовая сверка
  из облака: успешно (около 13 секунд на цикл).
- Файл 32 МиБ, независимая побайтовая сверка и удаление: успешно
  (около 23 секунд). OOM=0.

Основная версия `/mnt/sberdisk` остаётся `ro`.
Экспериментальная точка монтирования в Docker:
`/mnt/sberdisk-rw-test` (`rw`), с VFS write cache.

**Ограничения:** перезапись существующих файлов запрещена,
обработка сбоев и resumable upload не готовы; TLS-цепочки
на разных запросах проверяются нестабильно. На VPS переносить
пока нельзя.

[Подробный отчёт](docs/REAL_RW_DOCKER_ACCEPTANCE.md) ·
[Обезличенная схема upload API](docs/perf/sberdisk-upload-schema-redacted.json).

## Обновление JWT через браузер на Windows

Основное приложение остаётся **rclone**. CLI `sberdisk`
используется исключительно как помощник авторизации.

```powershell
.\deploy\docker\ubuntu-rclone-test\browser-auth-windows.ps1 -CheckOnly
.\deploy\docker\ubuntu-rclone-test\browser-auth-windows.ps1 -InsecureSkipVerify
.\deploy\docker\ubuntu-rclone-test\sync-browser-token.ps1
.\deploy\docker\ubuntu-rclone-test\mount-live.ps1
```

При первом входе откроется **отдельный** профиль Chrome. Нужно
самостоятельно пройти Сбер ID и подтвердить вход, если запрошено.
Ни пароли, ни MFA/SSO-cookie не экспортируются. В последующем
`browser-renew` может переиспользовать этот профиль в headless-режиме.
Если потребовалось человеческое действие, будет `action_required`.

**Важно:** реальный Chrome SSO и последующее автоматическое обновление
через профиль ещё не прошли end-to-end проверку. Программа
собирается, unit-тесты проходят, но нельзя обещать автологин
после истечения основной сессии Сбер ID.

Документация:
[Браузерная авторизация](docs/BROWSER_AUTH.md),
[Docker/FUSE](deploy/docker/ubuntu-rclone-test/README.md),
[Удалённый mTLS агент](docs/REMOTE_AUTH.md),
[API](docs/API_FINDINGS.md),
[Безопасность](SECURITY.md),
[Этапы](docs/IMPLEMENTATION_PLAN.md).

## Проверки и CI

```bash
go test -race ./...
go vet ./...
cd integrations/rclone
go test -race ./backend
go vet ./backend
```

GitHub Actions дополнительно собирает хост и внешний
Go-плагин, проверяет регистрацию `sberdisk` только
при указанном `RCLONE_PLUGIN_PATH`. Git-история и
локальный bare backup присутствуют; удалённый GitHub
`origin` ещё не настроен.

## Что не закончено

- Достоверная схема API записи, загрузки, перемещения и удаления;
  **запись отключена** и не тестировалась на реальном облаке.
- Подтверждение автоматического SSO-renew на реальном аккаунте.
- Устойчивость к массовым запросам и долгим сетевым обрывам.
- Реальный VPS/private-overlay сценарий mTLS и watchdog.
- Публикация в GitHub и замена временного Go module path
  `example.com/go-sberdisk`.

Никаких JWT, ключей или профилей браузера в Git быть не должно.

## Проверка крупной загрузки (447,55 МиБ)

По HAR подтвержден один POST для файла 469 287 776 байт с
известным Content-Length. В SDK добавлена потоковая передача с
точной HTTP-длиной и динамическими ID upload-запросов.
Тесты Go с -race прошли, прямой SDK upload на реальном облаке
также прошёл.

**Большая загрузка через FUSE v4 ещё НЕ прошла:** после
записи в локальный VFS-кеш файл не появился в облаке при
независимом листинге за ~594 с. Экспериментальное монтирование
остановлено; production `/mnt/sberdisk` остался `ro`.
Возможны остаточные тестовые данные в локальном кеше и две
выделенные тестовые папки в облаке; их состояние зафиксировано
в [отчёте](docs/HAR_447MB_RW_V4.md). На VPS не переносить.

**Уточнение по 447,55 МиБ:** подробное логирование установило
ошибку `upload session correlation mismatch: filePath` — API
возвращает другое имя файла в том же каталоге (на 4 символа длиннее).
Вероятная причина — `autoRename` после незавершённых upload-сессий.
Увеличение VFS-кеша до 2 ГиБ не решило конфликт. Прямая запись
нового файла 4 МиБ через rclone полностью прошла; прямая запись
447,55 МиБ ограничена крайне нестабильной скоростью и остановлена
без объявления успеха. Подробнее:
[отчёт по диагностике](docs/RW_447MB_DIAGNOSTICS_20261031.md).

**Мобильный интернет (31.10.2026):** тестовые файлы ограничены
100 МБ. Выполнен один тест **64 МиБ**: FUSE-загрузка, подтверждение
файла в СберДиске, независимое скачивание, побайтовая сверка
и удаление — **PASS**, 285 секунд, OOM=0.
Экспериментальный RW mount после теста размонтирован,
основной RO работает. [Отчёт](docs/MOBILE_NETWORK_RW_LIMIT_20261031.md).
