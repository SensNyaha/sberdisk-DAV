# go-sberdisk — неофициальный Go backend для rclone

Для установки на Ubuntu используйте [операционное руководство](docs/RUNBOOK.md).
Оно проверено на изолированном VPS-сценарии без передачи токена и не заменяет
полную production-приёмку.

**Статус: pre-v1. Основной rclone backend — только чтение;
запись — экспериментальные SDK/chunkfuse и `sberdisk_rw_test`.** Это неофициальная интеграция
с недокументированным API СберДиска. Основной способ использования —
**динамический Go-плагин rclone** (Linux `.so`, `-buildmode=plugin`),
а не отдельное файловое приложение.

Текущие задачи и критерии v1.0: [общий backlog](TODO.md),
[Torrent Storage](docs/TODO_TORRENT_PIPELINE.md),
[авторизация и выпуск](docs/TODO_RELEASE.md). Проверенные сценарии и открытые
условия выпуска собраны в [статусе релиза](docs/RELEASE_STATUS.md).

Внутренний Linux/amd64 RC строится из запечатанного Git-коммита; manifest
связывает архив с исходниками, а аудит проверяет шесть бинарников и пару
повторных ZIP-сборок. Проверки офлайн-артефакта не заменяют hosted CI,
real-API gates и production-приёмку.
[Сборка и ограничения RC](docs/OFFLINE_RC_BUILD.md).

API СберДиска неофициальный и не документирован как публичная интеграция.
Условия сервиса ограничивают массовый файлообмен; провайдер не подтверждал,
что этот торрент-сценарий одобрен. Перед использованием проверьте актуальные
[условия сервиса](https://www.sberdisk.ru/sberdisk/web/topics/legal_terms-of-use.html)
и [заметки по правовым ограничениям](docs/OSS_RCLONE_READINESS_REVIEW.md).

Windows/amd64 ZIP из `7df4d17` содержит rclone для чтения, CLI для
авторизации и инструмент проверки торрентов. Архив воспроизведён,
три инструмента проверены после распаковки на Windows.
[Проверка Windows](docs/OFFLINE_RC_BUILD.md#2026-12-04-windows-tools-from-7df4d17).

На VPS с 1 vCPU и лимитом 2 ГиБ два Transmission опубликовали 608 МиБ.
Независимый аудит подтвердил полный SHA-256 обоих файлов после
холодного монтирования, EROFS и точный прирост занятой квоты. Отдельный
непрерывный цикл 1 ГиБ прошёл публикацию, очистку 554 исходных чанков
и возврат квоты. Полный SHA-256 совпал после холодного монтирования
и отдельного чтения штатным rclone.
[608 МиБ](docs/SHARED_STAGING_TWO_STOCK_LIVE.md#native-608-mib-two-client-publication-and-cold-read-acceptance) ·
[Непрерывный цикл 1 ГиБ](docs/ORDINARY_LARGE_FILE_TIER.md#uninterrupted-native-1-gib-lifecycle-passed).

В отдельном офлайн-тесте qBittorrent 4.6.3 скачал два файла через
ChunkFUSE, восстановил прогресс после перезапуска и обнаружил
повреждённый кусок при Force Recheck. Для этой версии на ChunkFUSE
проверен режим **POSIX-compliant**.
[Настройка и условия теста](docs/TODO_TORRENT_PIPELINE.md#p0-01).

New CLI `-multi` namespaces publish completed torrents under `files/` with
their original paths and require a separate private `-completion-queue`.
Namespace3/manifest2 and queue publication fences protect owner-aware finals,
whole-list collision preflight and GC/purge provenance. Existing namespaces
keep their layout; `-legacy-publication` selects fresh legacy experiments.
Real stock single/multifile automatic finals and an independent ordinary RO
rclone listing/read passed. The separately approved real owner cleanup
purged four source chunks and returned 256 KiB of quota. All three original
finals passed cold readback. Production acceptance remains open.
[Upgrade, validation and limits](docs/ORDINARY_PUBLICATION_NAMESPACE.md).

SDK uploads can now bind durable provenance to a caller context before POST;
a fresh verified-TLS 4-KiB canary and independent ordinary SDK read passed.
Ordinary namespace/completion integration is recorded above; broader acceptance remains open.
[Protocol, validation and retained failures](docs/SDK_UPLOAD_OWNER_CONTEXT.md).

The retired-source lifecycle passed in 553.35s with stock Transmission
and the production CLI. It published 1048559 bytes, confirmed GC and
purge of 17 owned sources, and cold-read the final. The test used the
legacy layout. [Exact evidence](docs/TORRENT_COMPLETION_RETIRED_AWARE_STOCK.md).

Separate retained multi-chunk owner cleanup passed386.07s: ten source GC/purge
receipts, quota+655360, original finals/data preserved and nil-writer cold12.
Original stock failure stays retained; no client/upload replay. Fresh larger
uninterrupted lifecycle and production acceptance remain open.
[Exact retained-job evidence](docs/TORRENT_COMPLETION_RETAINED_CLEANUP.md).

When owned cleanup exceeds its lifetime limits, the owner emits
`CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED` with aggregate required/max counts
once per job. A separate real nil-writer check passed; automatic limit
expansion is not enabled. [Diagnostic contract](docs/TORRENT_COMPLETION_CAPACITY_DIAGNOSTICS.md).

Larger524305-byte stock final passed, but one Retired version made ten source
objects for nine logical blocks. The exact nine-source cleanup cap safely
refused admission; the full actor remains failed. Separate GET-only review
verified the final/all ten sources. Capacity review and separate retained
cleanup subsequently passed; a fresh healthy larger lifecycle remains open.
[Exact evidence](docs/TORRENT_COMPLETION_MULTICHUNK_CAPACITY.md).

Separate real two-client admitted-purge progress/full automatic lifecycle and
cold11 passed155.08s with old data preserved; broader fault/endurance and full
production acceptance remain open.
[Exact healthy concurrent scope](docs/TORRENT_COMPLETION_PURGE_PROGRESS_HEALTHY.md).

SDK GET retries one pre-response EOF within its existing timeout retry budget.
Full root/chunkfuse/rclone race/vet and a synthetic EOF plus real verified-TLS
GET-only canary passed.
[Exact retry scope and retained live failure](docs/SDK_GET_EOF_RETRY.md).

New immutable chunk uploads retain private origin receipts before pending
release. Opt-in bounded policies now drive automatic source GC and selective
permanent purge of dynamically owned completed torrents. Full race/vet and
offline stock full lifecycle passed. Real actual-CLI uninterrupted future
stock/final/GC/purge/quota/cold7 now passed after explicit cumulative rotation;
fresh completed GET-only CLIs preserve all evidence. Historical chunks are
not adopted. Rotation preserves original admissions/spend/attempts/authority;
each actual run uses a reviewed bounded plan. User-authorized payload increases
do not reset spend. Broader fairness, real fault/endurance and full production
remain open. A later real admitted-purge test proved concurrent stock progress,
then stopped after a confirmed POST; exact GET-only recovery and fresh cold
audit preserved all data. Its cause is unknown; safer diagnostics and offline
regression are added. A subsequent separate healthy concurrent run passed;
the historical failure remains retained with unknown cause.
[Real lifecycle evidence](docs/TORRENT_COMPLETION_ROTATED_STOCK.md) ·
[Concurrent progress/failure/recovery](docs/TORRENT_COMPLETION_PURGE_STOCK_PROGRESS.md) ·
[Rotation contract and validation](docs/TORRENT_COMPLETION_POLICY_ROTATION.md).

GC теперь блокируется при незавершённой SDK-загрузке. На реальном API
проверены потерянный ответ финала, штатная остановка и холодное GET-only
восстановление с сохранённым quarantine. Исходный writer-тест завершился
на HTTP 502 чтения; отдельное продолжение на том же fixture прошло без
SDK writer. Полная production-приёмка открыта:
[отчёт](docs/TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md).

Очередь теперь имеет 64 active slots и отдельную историю полных completed
receipts с seals: до 1024 записей / 8192 файлов / 64 МиБ. Заполнение даёт
backpressure, история не удаляется. Binding очереди — v2: mount и producer
CLI обновляются вместе. Namespace format v2 хранит queue ID и seals:
после миграции отсутствие/замена очереди отклоняется; при каждом mount
нужно указывать ту же `-completion-queue`. Она поддерживается также с
`-read-only`, где worker не запускается. [Проверка привязки и миграция](docs/TORRENT_COMPLETION_BINDING_ACCEPTANCE.md) ·
[Проверка истории](docs/TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md).

Публикация sealed финала теперь освобождает общий lock записи. На реальном
API второй stock Transmission скачал и сохранил свой файл, пока ответ на
публикацию первого удерживался; затем оба automatic finals и cold remount
прошли. Лимиты сохранены, GC не запускался.
Ожидающий fsync sealed FD теперь также освобождает общий lock, сохраняя
проверки Volume. Усиленный real-provider сценарий с двумя клиентами и
холодным чтением прошёл за 422,75 с. Общая production-приёмка открыта:
[progress](docs/TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md) ·
[sealed fsync](docs/TORRENT_COMPLETION_SEALED_FSYNC_ACCEPTANCE.md).

Добавлен `-action plan-completion-gc`: приватный dry-run завершённого
задания с повторной проверкой ID/размеров/SHA финала и блоков и всех ссылок.
Требуются unmounted namespace и исходная очередь. Команда ничего не удаляет;
реальный GET-only production CLI прошёл на отдельной audit-копии, без SDK
writer и сброса ledger. [Проверка и ограничения](docs/TORRENT_COMPLETION_GC_PLAN_ACCEPTANCE.md).

Для аудита крупных заданий `-action plan-completion-gc -gc-extended-review`
создаёт отчёт версии 2 и проверяет до 8 192 активных и исторических ссылок
в исходном namespace. Исполнение GC принимает только планы версии 1
с прежним пределом 4 096 ссылок. Бюджет трафика учитывается в обоих режимах.

Добавлены явные unmounted `execute-completion-gc`, `recover-completion-gc`
и `resume-completion-gc`: точный SHA плана, повторный review, ID/size,
durable intent и GET-only recovery без writer. Исполнение требует отдельных
delete approvals; recovery их запрещает. Offline race/SDK/kernel/SIGKILL
проверки прошли; ограниченный real four-source GC принят отдельно,
автоматический GC и общий RW production ещё не приняты.
Первый запуск обновляет binding до GCProtocol=1: mount и producer CLI
обновляются вместе. [Команды, доказательства и ограничения](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md).

Для ручной очистки `-gc-max-source-deletes=N` задаёт предел от 1 до 64
удалений за проход. После подтверждённых удалений промежуточный проход
возвращает `phase=paused`. `resume-completion-gc` использует сохранённый
предел и тот же SHA плана. Неопределённый ответ требует отдельного
GET-only восстановления перед продолжением. Каждый проход повторно
проверяет финалы и оставшиеся источники, поэтому лимит удалений следует
учитывать отдельно от бюджета чтения.
[Проверка двух проходов на реальном API](docs/TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md#real-provider-cleanup-across-limited-passes).

Открытые source snapshots теперь удерживают старые поколения блоков и
блокируют GC до закрытия потока, включая закрытие владельца тома. Offline
регрессии и real GET-only проверка на независимой локальной копии прошли;
автоматическая очистка ещё не включена. [Приёмка](docs/TORRENT_COMPLETION_READER_PINS_ACCEPTANCE.md).

Новая обычная stock Transmission подготовка single/multifile прошла на
реальном API. После отдельного согласия четыре sources перемещены в корзину;
три verified finals сохранили IDs/SHA и читаются через cold kernel RO mount.
Сам soft-delete квоту не освободил; последующая отдельная purge-приёмка
описана ниже. Production не принят.
[Подготовка](docs/TORRENT_COMPLETION_GC_NORMAL_PREPARATION.md) ·
[GC и ограничения](docs/TORRENT_COMPLETION_REAL_REVIEWED_GC.md).

SDK адресного purge теперь сохраняет durable attempt/completion и согласует
потерянный ответ только GET-проверками, без повторения POST. Offline tests и
реальная GET-only инспекция четырёх owned trash IDs выполнены.
[SDK recovery и ограничения](docs/TORRENT_OWNED_PURGE_SDK_RECOVERY.md).

Добавлены unmounted `plan/execute/recover/resume-completion-purge` с exact
owned IDs, fresh final/dependency review и отдельным необратимым согласием.
Offline HTTPS/race проверки прошли; actual CLI planner проверил те же четыре
trash ID и три finals за 34,09 с без удаления. Последующая live purge-приёмка
описана ниже. Первый execution добавляет
`PurgeProtocol=1`: mount и producer обновляются вместе.
[Команды, восстановление и пределы](docs/TORRENT_COMPLETION_PURGE_ACTIONS.md).

Для ручного purge `-purge-max-source-deletes=N` ограничивает проход
1–64 попытками адресного удаления. `resume-completion-purge` сохраняет
исходный предел и использует тот же план. Между проходами `phase=paused`
удерживает fence. Квота сверяется по завершении всего цикла.

В текущих исходниках команда `completion-cleanup-status` показывает
состояние локальных журналов soft-delete и purge, включая подтверждённые
операции и записанные намерения. Она работает с очередью в read-only
режиме без доступа к СберДиску.
[Команда и поля вывода](docs/TORRENT_COMPLETION_PURGE_ACTIONS.md#inspect-cleanup-from-the-local-queue).

После отдельного согласия эти четыре источника адресно удалены из корзины:
реальный CLI PASS 68,25 с, квота освободилась на 262 144 байта. Независимые
original final ID/SHA и cold kernel RO/EROFS для всех трёх файлов прошли;
повторный GET-only CLI не изменил complete receipt. Это ограниченная ручная
приёмка: automatic cleanup и production ещё открыты.
[Purge, квота и crash-проверки](docs/TORRENT_COMPLETION_REAL_PURGE.md).

Completion теперь сохраняет durable-событие готовности к проверке очистки;
RW worker восстанавливает пропущенные события из completed history без
нового callback. Локальные `reconcile-cleanup-events` и `completion-status`
проверены на реальном retained fixture без скачивания данных или удаления.
Событие не разрешает удалять файлы.
[Протокол и пределы](docs/TORRENT_COMPLETION_CLEANUP_EVENTS.md).

Экспериментальный owner-side GC worker теперь подключается явной private
exact-ID политикой и отдельными cleanup approvals. Offline SDK/kernel/race
проверки прошли; новый real stock-client fixture подготовлен без удаления.
Ограниченная real-проверка продолжения после GET-recovery теперь прошла,
общая production-приёмка открыта. Worker пока удерживает общий допуск
изменений namespace, поэтому другие записи могут ждать; dynamic scope и
автоматический purge остаются открыты.
[Режим и ограничения](docs/TORRENT_COMPLETION_OWNER_CLEANUP.md).

Первые live-попытки worker остановились до удаления; FAIL и независимые GET
наблюдения сохранены. Их исходная причина пока не установлена.
[FAIL, crash-проверки и продолжение](docs/TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md).

Явный `-completion-cleanup-resume-recovered` продолжил ту же разрешённую
транзакцию до открытия FUSE; затем mounted worker очистил второе задание.
Все четыре точных чанка теперь в корзине, три исходных финала прошли независимые
ID/SHA/cold RO проверки и повтор без SDK writer. Это режим exact-ID policy,
не готовая динамическая автоматическая очистка.
[Команды и границы приёмки](docs/TORRENT_COMPLETION_RECOVERED_STARTUP.md).

Начальный независимый GET-аудит нового задания cleanup теперь освобождает
общий lock для записи других файлов. Изменившийся снимок откладывается до
создания GC intent, с backoff 1 с..1 мин. Сама GC-транзакция пока держит общий
lock; [границы и проверки](docs/TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md).

Отдельный opt-in [scoped GC protocol](docs/TORRENT_COMPLETION_SCOPED_GC.md)
теперь допускает несвязанные записи и callbacks после создания транзакции.
Version2 policy требует обновить owner/producer вместе; обычный Version1 режим
остаётся строгим. Kernel/SIGKILL/recovery проверены offline. Новый real stock
проход после admission, exact GC, новый automatic final и fresh nil-writer cold
прошёл за 109,03 с; completed worker после изменения namespace — 19,12 с без
новых облачных изменений. [Пределы приёмки](docs/TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md).
Общая fairness/production-приёмка открыта; SDK quarantine остаётся глобальным.

Контрольная точка: **17.11.2026, после scoped source GC/purge/quota**. В `pkg/chunkfs` и
`integrations/chunkfuse` реализованы запись блоками, восстановление,
сборка обычного итогового файла и общие лимиты RAM/SSD/сети.
Обозначения v125 и подобные — номера этапов разработки, не готовые версии продукта.
На реальном API прошли обычный итоговый файл 9 МиБ, Linux FUSE
с записью/частичной перезаписью/sparse gap/перемонтированием и настоящий
Transmission с собственным private torrent 256 КиБ. Исправлено создание
отсутствующих каталогов блоков (реальный HTTP 422); TLS проверялся.
Дополнительно прошёл реальный `SIGKILL` FUSE с 128 КиБ подтверждённых
dirty-записей: восстановление журнала, публикация блоков, чтение после
нового запуска и обычный итоговый файл 192 КиБ с проверкой SHA-256.
Также прошёл реальный файл **33 МиБ + 99 байт**: запись/fsync через FUSE,
полное чтение после нового монтирования и параллельная потоковая сборка
обычного файла по production-пути для размеров свыше 32 МиБ. SHA-256 и
три Range-проверки совпали; пик памяти отдельного live-контейнера —
119 848 960 байт. Исходные блоки сохранены, полная v1 ещё не принята.
v115 исправил сохранение SHA-256 до завершения multipart и проверку
`filePath` при восстановлении. Реальный SIGKILL после ответа сервера,
до его обработки SDK, оставил журнал; новый процесс подтвердил файл
256 КиБ только чтением. Повторная загрузка осталась запрещена.
v116 подтвердил настоящий `SIGKILL` Transmission во время скачивания
private torrent 8 МиБ на реальный FUSE. Новый клиент использовал 10
сохранённых облачных частей и докачал 4,75 МиБ. Fsync, полное чтение после
нового монтирования и обычный итоговый файл прошли SHA-256. Исходные блоки
сохранены; FUSE в этом сценарии перемонтировался штатно.
v117 подтвердил headless-обновление JWT через существующий выделенный
профиль Windows Chrome, включая штатную запись в рабочий token-файл.
Исправлены повторные неудачные попытки обновления при параллельных 401.
Реальный 401 → локальный mTLS-agent → новый JWT → чтение HTTP 206 прошёл.
Первичный bootstrap, истечение SSO/MFA и настоящая NAT-топология ещё не приняты.
v118 добавил `-read-only` в экспериментальный multi-file FUSE. Реальный
Windows-agent передал JWT в Linux по mTLS; после нового SSO renewal чтение
восстановилось на том же mount и открытом файле. Исходный тестовый том
подключался только для чтения; работала отдельная audit-копия журнала.
v119 добавил фоновое обновление токена в auth-agent и `auth remote-watch`.
Реальный Windows SSO → mTLS → Linux watcher восстановил uncached-чтение
на том же FUSE mount/дескрипторе без ручного renewal или второго pull.
Проверена потеря отдельной тестовой копии токена; рабочий token-файл не менялся.
v120 добавил серверную проверку текущего JWT в фоновом агенте. Реальный 401
для синтетического тестового токена с будущим expiry вызвал одно обновление;
watcher восстановил чтение на том же mount без ручных команд. Рабочие секреты
не менялись, облачных записей/удалений не было.
v121 добавил `finalize-batch` для списка завершённых файлов: до двух сборок
с общими лимитами памяти и сети. Production CLI создал два обычных файла
чуть больше 33 МиБ на реальном API; независимые SHA-256/Range совпали.
Все 68 исходных блоков сохранены, пик контейнера — 239 046 656 байт.
v123 добавил SDK `ReplaceWithBackup`: проверенный новый файл заменяет имя
старого через два rename, старая версия сохраняется. Реальный тест 64/128 КиБ
и независимая проверка обеих версий прошли. Замена не атомарна;
настоящее crash-восстановление ещё не принято.
v124 подключил SDK-замену к native `rclone Update` при явном
`replace_with_backup=true` в `sberdisk_rw_test`. Реальный `copyto` заменил
файл, а основной RO backend независимо проверил новый target и старый backup.
Первый harness завершился ошибкой подсчёта stdout/stderr; завершена только
read-only проверка того же fixture, без повтора записи. В v125 отдельно
прошли штатный FUSE Update и cold RO проверка обеих версий.
Новый completion-hook штатного Transmission автоматически финализирует
single/multifile торрент по зарегистрированному исходному `.torrent`, без
ручных size/SHA каждого файла. Малый live тест и cold remount прошли;
источники сохранены. Шесть реальных SIGKILL границ очереди проверены:
5 complete, 1 безопасный blocked без повторного POST. Дополнительно
подтверждены bounded потеря ответа и GET-only восстановление на том же
fixture; общий аварийный DoD и автоматический GC ещё не приняты.
[Восстановление очереди и диагностика blocked](docs/TORRENT_COMPLETION_CRASH_ACCEPTANCE.md) ·
[Автоматическая финализация: проверка и использование](docs/TORRENT_COMPLETION_ACCEPTANCE.md) ·
[Rclone Update v124](docs/RW_V124_RCLONE_UPDATE.md) ·
[SDK-замена v123](docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md) ·
[Наблюдения клиента v122](docs/RW_V122_PUBLIC_CLIENT_CONTRACT.md) ·
[Результаты и команда v121](docs/RW_V121_BATCH_PUBLICATION.md) ·
[Результаты и ограничения v120](docs/RW_V120_SERVER_AUTHORITY_RENEWAL.md) ·
[Результаты и ограничения v119](docs/RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md) ·
[Результаты и ограничения v118](docs/RW_V118_WINDOWS_AGENT_MOUNT_ROTATION.md) ·
[Результаты и ограничения v117](docs/RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md) ·
[Результаты и ограничения v116](docs/RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md) ·
[Результаты и ограничения v115](docs/RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md) ·
[Результаты и ограничения v114](docs/RW_V114_REAL_LARGE_PARALLEL_FINAL.md) ·
[Результаты и ограничения v113](docs/RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md) ·
[Реальные FUSE/Transmission проверки v112](docs/RW_V112_REAL_FUSE_AND_TRANSMISSION.md).
Ниже сохранены исторические проверки; они не подтверждают полноценную v1.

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

Для Linux VPS доступна [установка read-only пары из проверенного ZIP](docs/OFFLINE_RC_BUILD.md#stage-the-read-only-pair-on-linux).
Команда `stage-ro` размещает rclone и плагин в каталоге версии,
который выбирается при установке [сервиса systemd](docs/OFFLINE_RC_BUILD.md#install-the-native-read-only-service).
В native-сервисе JWT лежит в закрытом tmpfs-файле и перечитывается backend
при каждом запросе: атомарное обновление токена сохраняет работающий FUSE
mount и его PID. Обновление самого бинарника выполняется в отдельное окно
обслуживания с перезапуском сервиса.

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

Следующий список описывает историческое окружение read-only этапа.
В актуальных проверках v112–v118 использовались отдельные контейнеры
с включённой проверкой TLS; их результаты приведены в отчётах выше.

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

Существующий выделенный Chrome-профиль прошёл реальное headless-обновление
в v117–v119. В v119 обновление и доставка JWT выполнялись фоновыми процессами.
Первый вход с чистым профилем и восстановление после истечения основной
сессии Сбер ID/MFA пока не приняты; постоянные службы не установлены.

Документация:
[Браузерная авторизация](docs/BROWSER_AUTH.md),
[Docker/FUSE](deploy/docker/ubuntu-rclone-test/README.md),
[Удалённый mTLS агент](docs/REMOTE_AUTH.md),
[API](docs/API_FINDINGS.md),
[Безопасность](SECURITY.md),
[Этапы](docs/IMPLEMENTATION_PLAN.md).

## Проверки и CI

Корневые проверки используют явные каталоги исходников, чтобы не захватывать приватные копии в `dist/`. Вложенные модули проверяются отдельно.

```bash
go test -race ./cmd/... ./internal/... ./pkg/...
go vet ./cmd/... ./internal/... ./pkg/...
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

- Запись в основном rclone backend. SDK/chunkfuse уже прошли реальные
  изолированные RW-тесты; это пока отдельный экспериментальный путь.
- Первый bootstrap, полный цикл истечения SSO/MFA и постоянная эксплуатация
  фонового обновления; v119 проверяет controlled missing-candidate recovery.
- Устойчивость к массовым запросам и долгим сетевым обрывам.
- Реальный VPS/private-overlay сценарий mTLS и watchdog.
- Публикация текущей ветки в настроенный GitHub origin; изменения пока
  остаются локальными и не опубликованы.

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

## Строгие имена файлов в тестовом RW (v8)

Экспериментальный backend использует `autoRename=false` для
upload-сессий и проверяет, что сервер возвращает строго
ожидаемый путь. Это подтверждено на реальном СберДиске:
прямая загрузка 16 КиБ и FUSE-запись 1 МиБ, независимая
проверка содержимого и удаление — **PASS**.

На этапе v8 действовал программный лимит
**100 000 000 байт на файл**. **Начиная с v42, ограничение снято:**
объём определяется форматом HTTP, серверными ограничениями и
доступными ресурсами. Локальный mock-тест подтвердил потоковую
передачу 128 МиБ без промежуточного файла. Большие файлы в
реальном СберДиске пока не испытаны. Перезапись существующих
объектов не разрешена, production остаётся RO.
[Исторический отчёт v8](docs/STRICT_NAME_RW_V8_ACCEPTANCE_20261031.md).
[Изменение v42](docs/RW_V42_UNCAPPED_STREAMING_UPLOAD.md).

### Защита RW от параллельных и оборванных загрузок

В экспериментальном `SandboxWriter` добавлена блокировка
одновременных загрузок **одного и того же пути в рамках экземпляра
SDK**. Отмена операции, HTTP 503, неполные данные и отказ
перезаписать существующий объект покрыты локальными Go-тестами.
Слепых повторов POST нет. Это ещё не распределённая блокировка
и не возобновляемая загрузка после обрыва сети.
[Подробности](docs/RW_UPLOAD_FAILURE_SAFETY_20261031.md).

### Неопределённый результат upload (v10)

Если ответ на создание сессии потерян либо после принятия
сессии загрузка завершилась ошибкой, SDK блокирует повторную
запись **того же пути в текущем экземпляре**. Проверка
`InspectUncertainUpload` читает метаданные СберДиска и
различает отсутствие файла, совпадение размера (содержимое
не проверено) и несовпадение данных, но не снимает блокировку.
Это защита от случайного повторного POST, а не полноценное
возобновление загрузки: при перезапуске процесса память
о неопределённых операциях теряется.

Все проверки v10 — локальные, без мобильного трафика.
[Подробный отчёт](docs/RW_UNCERTAIN_UPLOAD_QUARANTINE_V10.md).

### Устойчивый журнал upload (экспериментальный RW v11)

В v11 для `sberdisk_rw_test` добавлен обязательный **локальный
постоянный журнал загрузок**. Перед отправкой запроса создания
upload-сессии SDK атомарно резервирует имя файла и синхронизирует
маркер на диске. После перезапуска новый экземпляр SDK обнаруживает
маркер и блокирует повторную загрузку этого пути **до сети**.

Также SDK запрещает реальные `Upload` через старый конструктор
`NewSandboxWriter` без журнала (ошибка
`ErrSandboxUploadJournalRequired`).

В конфигурации экспериментального rclone теперь обязателен
`journal_dir` — заранее созданный каталог `0700` на постоянном
томе Docker-host, общий для всех процессов данного sandbox.
Отсутствие каталога не позволяет запустить экспериментальный RW
backend. Не использовать `/tmp`, эфемерный слой контейнера или
VFS-кеш как место хранения журнала.

После подтверждённой загрузки и проверки серверных метаданных
маркер снимается; после сомнительного исхода сохраняется до
ручного разбора ситуации. Автоматического resume, проверки
SHA-256 содержимого на этапе recovery и безопасной перезаписи
по-прежнему нет. Production `sberdisk` неизменен и работает RO.

Всё тестирование v11 выполнялось локально, без новых облачных
загрузок. [Технический отчёт](docs/RW_DURABLE_UPLOAD_JOURNAL_V11.md).

### Диагностика незавершённых загрузок (экспериментальный RW v12)

Журнал загрузок теперь сохраняет ожидаемый размер и, когда исходный
поток полностью прочитан, SHA-256 файла. Исходные имена и облачные
пути в журнал не записываются. Маркеры старого формата v11
поддерживаются, но не содержат данных для проверки контрольной суммы.

Добавлена отдельная команда `sberdisk-rwinspect`: без дополнительных
параметров облака перечисляет локальные маркеры, с `-path` —
находит один заданный путь, а только с явным `-read-cloud` —
выполняет GET и ограниченное скачивание для сравнения SHA-256.
По умолчанию максимальное скачивание для CLI — 4 МиБ. Команда не
умеет снимать карантин, загружать, перезаписывать или удалять файлы.

Проверки v12 — исключительно локальные mock-тесты, без расхода
мобильного трафика. [Отчёт и примеры](docs/RW_RECOVERY_READONLY_V12.md).

### v13 — аварийное завершение процесса и подтверждение чтения

Добавлен тест настоящего `SIGKILL` отдельного Go-процесса при
создании upload-сессии. Новый SDK writer обнаруживает постоянный
маркер и отказывается повторять POST до обращения к сети.
Read-only сверка SHA-256 теперь дополнительно перепроверяет
идентичность и ревизию облачного объекта после скачивания.

Экспериментальный Go rclone plugin v13 собран и прошёл
read-only `lsf` настоящей тестовой папки. Новое RW FUSE
монтирование заблокировало окружение, поэтому реальных
облачных записей в v13 не было. Основной mount остался RO.
[Отчёт v13](docs/RW_V13_REAL_PROCESS_CRASH_AND_RECOVERY.md).

### v14 — проверка постоянных журналов и VFS-кеша

Экспериментальный RW backend теперь отказывается запускаться,
если `journal_dir` расположен на Docker overlayfs, tmpfs или ramfs.
Это исключает заведомо временный журнал, который мог бы исчезнуть
при пересоздании контейнера.

Добавлена команда `sberdisk-rwpreflight` для локальной проверки
права доступа, расположения и файловой системы журнала и VFS-кеша
и числа незавершённых загрузок. Команда не использует JWT и сеть.
Выполнены локальные race/mock-тесты и проверка на Docker volume.
Это **не гарантия** сохранности данных на любом хосте; реальная
приёмка повторного монтирования ещё нужна.
См. [отчёт v14](docs/RW_V14_PERSISTENT_STORAGE_GATE.md).

### v15 — проверено пересоздание Docker-контейнера

Экспериментальный RW journal и отдельный VFS cache проверены на
двух Docker named volumes. Первый изолированный контейнер создал
маркер незавершённой сессии и 1 МиБ тестовых данных; после его
удаления второй контейнер успешно проверил оба SHA-256 и отклонил
повторный POST до обращения к локальному mock API. Третий
контейнер независимо обнаружил `pendingUploads: 1` через CLI.
Все контейнеры были созданы с `--network none`, без токена.

Сценарий доступен в `scripts/test_v15_docker_recreate.ps1`,
отчёт — `docs/RW_V15_CONTAINER_RECREATION_ACCEPTANCE.md`.
Это не тест реального rclone FUSE или облачного восстановления.

### v16 — подтверждён replay настоящего rclone VFS writeback

Две новые офлайн-команды/сценария: CLI
`integrations/rclone/cmd/sberdisk-v16-vfs-lab` и автоматизация
`scripts/test_v16_rclone_vfs_recovery.ps1`. Они проверяют настоящий
`vfs-cache-mode=writes` rclone v1.75.2 между двумя Docker-контейнерами,
разделяющими постоянные Docker volumes. Первый принимает 1 МиБ
в дисковый кеш без загрузки и завершается без `VFS.Shutdown()`.
После удаления контейнера второй rclone VFS самостоятельно
загружает кешированные байты в изолированный mock backend, с
проверкой SHA-256 в независимом backing store. Данные СберДиска
и основной read-only mount не используются и не меняются.
Полный отчёт: `docs/RW_V16_NATIVE_VFS_CACHE_RECOVERY.md`.

### v17 — восстановление VFS + реальный SDK SandboxWriter

В двух независимых офлайн-прогонах (HTTP 503 и внезапное закрытие
TCP без ответа) rclone VFS восстановил незавершённую 1-МиБ запись
после удаления контейнера и автоматически повторил её трижды.
Настоящий экспериментальный `backendrw.Fs.Put` и SDK
`SandboxWriter.Upload` на каждом повторе обнаруживали постоянный
журнал и блокировали загрузку без нового GET или POST. Тестовая
подмена конечной точки API доступна **только** с build tag
`sberdisk_offline_lab` и loopback HTTP. В обычной сборке её нет.
Никаких облачных запросов, JWT или реального FUSE-mount не было.
Подробности: `docs/RW_V17_VFS_SDK_QUARANTINE_INTEGRATION.md`.

### v18 — настоящий Linux FUSE и карантин upload-сессий (офлайн)

Собран отдельный mock-only Linux FUSE backend под build tag
`sberdisk_offline_lab`. Два изолированных Docker-контейнера с
`--network none`, ограничениями 2 CPU / 2 ГиБ и отдельными
постоянными volumes проверяют полный путь FUSE → rclone VFS →
`backendrw.Fs.Put` → SDK `SandboxWriter` → HTTP mock.

После HTTP 503 или потери TCP-ответа при создании upload-сессии
следующий контейнер восстанавливает VFS-кеш, но SDK блокирует
повторные запросы до HTTP. Файл объёмом 1 МиБ в кеше проверен
по SHA-256. **`--vfs-write-back=5s` прошёл**, а
`--vfs-write-back=0s` выявил `failed to reload item` и
не прошёл приёмку — нулевую задержку не использовать.

Детали: `docs/RW_V18_ACTUAL_LINUX_FUSE_QUARANTINE.md`.
Сценарий: `scripts/test_v18_fuse_sdk_quarantine.ps1`.
Production read-only mount и VPS не изменялись.

### v19 — безопасная read-only сверка зависшей upload-сессии

Добавлена `SandboxWriter.InspectUncertainUploadWithCandidate`: она
сравнивает SHA-256 локального файла из VFS-кеша с ограниченным по
объёму GET/readback удалённого объекта. Это закрывает диагностический
пробел, когда сбой произошёл ещё на `/upload/multisessions` и
`sourceSha256` не был записан в журнал. Результат **никогда**
автоматически не удаляет `.pending`, не создаёт новую сессию и
отмечает отсутствие подтверждения происхождения файла-кандидата.

Инструмент `integrations/rclone/cmd/sberdisk-rwreview` требует
явного `-read-cloud` и реального файла строго внутри VFS data cache.
Он ограничивает загрузку 4 МиБ по умолчанию. Тестовый вариант
`sberdisk-v19-review-lab` подтвердил совпадение, отсутствие,
несовпадение и изменение объекта на **сохранённом настоящем
FUSE-кеше v18**, смонтированном исключительно для чтения,
без JWT и облачных запросов. Подробности:
`docs/RW_V19_CANDIDATE_RECONCILIATION.md`.

### v20 — HTTP 409 больше не снимает карантин

Исправлена опасная неподтверждённая гипотеза о жизненном цикле
upload-сессии: HTTP 409 при `POST /upload/multisessions` не
доказывает, что предыдущая сессия отменена или истекла. Теперь
любые не-200 ответы этого эндпоинта сохраняют постоянный маркер
`.pending` и не допускают повторную отправку. Проверена
матрица 14 HTTP-статусов и старые маркеры после имитации
перезапуска SDK: без дополнительных GET/POST.
Документ: `docs/RW_V20_UNKNOWN_SESSION_CONFLICT_FAIL_CLOSED.md`.

### v21 — локальные метрики и сигналы для журнала карантина

Новый SDK API `InspectSandboxQuarantineHealth` и CLI
`integrations/rclone/cmd/sberdisk-rwhealth` выводят сводные
JSON/Prometheus-метрики: число ожидающих загрузок, известный
объём, отсутствие SHA-256, старые/устаревшие маркеры и сигнал
для ручной проверки. Утилита не читает JWT и не обращается к
СберДиску. Превышение возраста — **не признак истечения сессии**.
Контроль на реальном сохранённом 1-МиБ FUSE-журнале v22 прошёл
в контейнере с `--network none` и read-only volume.
Документ: `docs/RW_V21_QUARANTINE_HEALTH_METRICS.md`.

### v22 — настоящий Linux FUSE: HTTP 409 и восстановление после сбоя

Повторно проверен полный путь ядро Linux FUSE → rclone VFS →
экспериментальный `backendrw.Fs.Put` → SDK → локальный HTTP mock.
Теперь mock умеет отдавать HTTP 409. Первый контейнер создал
одну сессию, был аварийно завершён и удалён. Второй контейнер
восстановил очередь; ещё два вызова SDK заблокированы постоянным
журналом **до HTTP**, без повторного POST. Сохранность 1 МиБ
VFS-кеша проверена SHA-256. Использованы новые volumes,
`--network none`, `--vfs-write-back=5s`; данные СберДиска
и production RO mount не затрагивались.
Отчёт: `docs/RW_V22_REAL_FUSE_HTTP409_REPLAY.md`.

### v24–v26: проверка протокола, постоянный VFS-кеш и RO WebDAV

**v24:** реализован локальный проверяемый аудит обезличенных схем
HAR: 8 подтверждённых маршрутов, 6 неподтверждённых свойств
upload-сессий. Отделены SberDisk и посторонний Sber Business
Fintech Files API — его метод статуса загрузки не является
доказательством метода СберДиска. См.
`docs/RW_V24_PROTOCOL_EVIDENCE_AUDIT.md`.

**v25:** экспериментальный `sberdisk_rw_test` теперь отказывается
инициализироваться без двух независимых непересекающихся
постоянных каталогов журнала и VFS-кеша; объявленный
`vfs_cache_dir` должен совпадать с фактическим
`--cache-dir` rclone. Экспериментальная запись остаётся
запрещённой вне отдельной песочницы. См.
`docs/RW_V25_STARTUP_CACHE_GATE.md`.

**v26:** собран отдельный strictly read-only `sberdisk-ro-webdav`
сервис. Подготовлен закрытый по умолчанию Compose-шаблон с
локальным портом 127.0.0.1, обязательным htpasswd, секретами
вне Git и без FUSE. Настоящий rclone WebDAV офлайн проверен:
GET и PROPFIND работают с авторизацией, PUT и DELETE
отклоняются. VPS не изменялась, пользовательская учётная запись
СберДиска не использовалась. См.
`docs/RW_V26_READONLY_WEBDAV_GATEWAY.md`.

### v27 — проверка живого RO API без опасных HTTP-методов

Добавлен CLI `sberdisk-rocheck`: с явным `-read-cloud`
выполняет **только два GET** (`/profile` и первую страницу
`/files`, без имён/путей в выводе) с проверкой TLS по умолчанию.
Compose-шаблон v26 теперь использует этот CLI для реального
healthcheck каждые 5 минут, вместо бессодержательной проверки
версии бинарника. Мутации, JWT-логирование и отключение TLS
не предусмотрены. Инструмент собран, офлайн-проверки защиты
пройдены; с реальным СберДиском ещё не запускался.
См. `docs/RW_V27_READONLY_LIVE_HEALTHCHECK.md`.

### v28–v33 — образ WebDAV, проверки доступа и Media Station X

**v28:** реально собран production Docker-образ read-only WebDAV.
Сервис запускается от UID/GID 65532, с read-only rootfs, без
Linux capabilities, только с локальным портом на VPS и
обязательным htpasswd. Проверено, что отсутствие секретов
приводит к отказу, а отсутствующие host-files не создаются
Docker автоматически. Для теста облачные токены не использовались.
Документ: `docs/RW_V28_ROOTLESS_PRODUCTION_IMAGE.md`.

**v29:** изолированно проверен сам production Docker-образ,
а не бинарник из dev-контейнера. HTTP Basic, GET/PROPFIND,
блокировка PUT/DELETE работают в rootless-контейнере с
`--network none`. Документ:
`docs/RW_V29_PRODUCTION_IMAGE_WEBDAV_ACCEPTANCE.md`.

**v30:** подтверждена структура Media Station X Start/Content JSON.
Создан fail-closed генератор **публичного демо**, не принимающий
токены, signed-URL СберДиска, HTTP или чужие origins. Это ещё
не потоковый прокси приватного хранилища. См.
`docs/RW_V30_MSX_PUBLIC_DEMO_MANIFESTS.md`.

**v31:** healthcheck проверен на точный порядок двух GET,
минимальную выдачу и отсутствие утечек чужих метаданных
или ошибок с секретами. См.
`docs/RW_V31_ROCHECK_SANITIZED_METADATA_TESTS.md`.

**v32:** в настоящем production-образе подтверждены
авторизованные `HEAD 200` и `Range GET 206` для seekable
воспроизведения. Это ещё не гарантия совместимости MSX.
См. `docs/RW_V32_WEBDAV_RANGE_STREAMING_OFFLINE.md`.

**v33:** SDK дополнительно проверен HTTP mock-тестами:
только два GET, узкая выборка, отказ следовать перенаправлению
и отсутствие отправки Authorization на чужой хост. См.
`docs/RW_V33_METADATA_HEALTH_HTTP_SAFETY.md`.

Production `/mnt/sberdisk` остаётся `ro`. VPS не изменена;
облачные записи и отмена upload-сессий не выполнялись.

### v35 — проверка безопасности развёртывания

`scripts/check_v35_ro_deploy.py` проверяет Compose/entrypoint
без запуска контейнеров и доступа к токену. В частности,
отклоняет публичный порт, root/privileged, изменяемые секреты,
отсутствие авторизации, неограниченные ресурсы и RW-конфигурацию.
`scripts/test_v35_ro_deploy.py` проверяет 11 искусственно
испорченных конфигураций. Приёмка прошла. См.
`docs/RW_V35_DEPLOYMENT_STATIC_SECURITY_GATE.md`.

### v34–v35 — повторяемая офлайн-сборка и строгая проверка конфигурации RO

**v34** успешно проверена: повторная сборка Go-бинарников выполняется
с `RUN --network=none` за счёт отдельного кешированного слоя публичных
модулей. Реальный rootless образ прошёл v28/v29 WebDAV regression.
Подробнее: `docs/RW_V34_BUILD_CACHE_OFFLINE_REBUILD.md`.

**v35**: отдельный `sberdisk-roconfig-check` проверяет только безопасный
тип backend, точные параметры TLS/файла токена, права приватных файлов
и bcrypt htpasswd перед запуском WebDAV. Небезопасная конфигурация
прерывает запуск ещё до открытия HTTP-порта. Проверено на настоящем
rootless образе и полностью синтетических offline Docker volumes.
Подробнее: `docs/RW_V35_ROOTLESS_STARTUP_CONFIG_GATE.md`.

### v36 — подготовленный Docker-образ для VPS без компиляции на сервере

Добавлен безопасный офлайн-экспорт уже собранного rootless RO WebDAV
образа в `dist/*.tar` через `docker save`, с контрольной суммой
SHA-256 и машинным manifest-файлом. Проверяются платформа,
UID/GID 65532, наличие RO исполняемых файлов, отсутствие токена
и htpasswd внутри образа. Экспорт **не** запускает VPS и не
обращается к облаку. Документ:
`docs/RW_V36_PREBUILT_ROOTLESS_IMAGE_EXPORT.md`.

### v37 — отдельный Compose для готового образа, без сборки на VPS

Добавлен `deploy/ro-webdav/compose.prebuilt.yaml` с точным
образом `sberdisk-ro-webdav:v35-config-verified`,
`pull_policy: never` и без `build:`. Проверка через настоящий
Docker Compose сравнивает все настройки безопасности с
проверенной конфигурацией и отклоняет 10 опасных модификаций.
VPS не изменялась; требуется отдельное разрешение на деплой.
См. `docs/RW_V37_PREBUILT_COMPOSE_PINNED_DEPLOYMENT.md`.

### v38 — полная офлайн-проверка OCI-образа перед переносом

Добавлен независимый Python-проверяющий `verify_v38_image_export.py`:
он сверяет внешний SHA-256 образа, sidecar и release-manifest,
затем проверяет все 13 внутренних OCI blob SHA-256 и rootless
конфигурацию без распаковки архива, Docker и облачного доступа.
Контроль с модифицированным blob тоже проходит как ожидаемый
отказ. См. `docs/RW_V38_FULL_OFFLINE_OCI_INTEGRITY_VERIFIER.md`.

### v39–v40 — реальная проверка streaming и текущего RO-mount

В v39 настоящий rootless WebDAV Docker-образ прошёл офлайн-проверку
8 МиБ видео-подобного содержимого: независимая SHA-256, точные HTTP
Range 206, параллельные seek, 416 за EOF и запрет шести методов записи.
В v40 проверен существующий `go-sberdisk-live`: три успешных
ограниченных по времени листинга корня, `fuse.rclone ro` до и
после, ноль OOM kill. Никаких имён файлов и JWT не выводилось.

Детали: `docs/RW_V39_ACTUAL_IMAGE_VIDEO_STREAMING.md` и
`docs/RW_V40_BOUNDED_LIVE_FUSE_RO_SMOKE.md`.
Проверка не является доказательством совместимости с реальным MSX
или успешного развёртывания на будущей VPS.

### v41 — непрерывная автоматическая приёмка перед VPS

`scripts/test_v41_release_gate.ps1 -CheckExistingLiveMount`
проверяет SHA-256/OCI образа, закреплённый Docker image ID,
Compose и варианты небезопасных настроек, диапазонные HTTP
запросы к настоящему read-only WebDAV, а также уже работающий
read-only FUSE. На локальном компьютере все этапы **PASS**.
Не устанавливает ПО на VPS и не использует учётные данные
СберДиска. Подробности:
`docs/RW_V41_PRE_VPS_AUTOMATED_ACCEPTANCE.md`.

### v42 — размер файла в SDK больше не ограничен 100 МБ

Убрана искусственная граница 100 000 000 байт в
экспериментальном Upload и в журнале карантина. В локальном
HTTP mock успешно переданы потоково 128 МиБ, а журнал принял
размер 8 ГиБ без выделения такого объёма памяти. Ограничения
реального upload API для больших файлов пока не установлены.
Средства инспекции сохраняют собственный безопасный лимит
скачивания 4 МиБ по умолчанию с ручной настройкой.
[Тесты](docs/RW_V42_UNCAPPED_STREAMING_UPLOAD.md) ·
[Оценка совместимости с сообществом rclone](docs/OSS_RCLONE_READINESS_REVIEW.md).

### v43 — экспериментальный RW: rename / copy / move

Реализованы вызовы API переименования, серверного копирования
и перемещения **только внутри уникального тестового каталога**.
Встроенный адаптер rclone объявляет `Copy` и `Move`; обновление
существующего файла намеренно запрещено. Сохраняется журнал
карантина обеих затронутых сторон при неопределённом ответе.

Офлайн-тесты с HTTP-эмулятором и регистрация настоящего .so
плагина прошли. **Реальные облачные испытания этой версии ещё
не выполнены**: передача действующего токена в изолированный
контейнер заблокирована средой выполнения. Для безопасного
ручного запуска подготовлен
`scripts/test_v43_live_plugin_rw_manual.ps1`, принимающий
только путь к локальному токену и уникальный sandbox, а не
содержимое секретов. Отчёт:
`docs/RW_V43_FILE_MUTATIONS_EXPERIMENTAL.md`.

### v45 — исправлена сборка rclone-host и безопасное продолжение RW-теста

После успешной реальной SDK-загрузки, SHA-256 и удаления
скрипт v43 остановился на отсутствующей команде `rclone mkdir`.
Добавлены `mkdir`, `moveto` и `rmdir`, проверен собранный
rclone и добавлен автоматический тест в CI.
Для повторного запуска с **тем же пустым sandbox** предусмотрен
`-ResumeExistingSandbox` с новым `-TestId`. Это пропускает
повторную SDK-запись, проверяет пустоту каталога и затем тестирует
плагин. Реальные rename/copy/move ещё не подтверждены.
Инструкция: `docs/RW_V45_RCLONE_HOST_RESUME_FIX.md`.

### v46 — rclone mkdir теперь создаёт реальные каталоги

При живом тесте a3 `rclone mkdir` не создал папки из-за
необъявленного `CanHaveEmptyDirectories` и ошибочной трактовки
`Mkdir(ctx,"")` как no-op. Исправлены `mkdir` и `rmdir`,
добавлен независимый контроль появления каталогов **до**
начала upload, а также офлайн-тест в CI. Реальные тесты
rename/copy/move ещё не завершены. См.
`docs/RW_V46_MKDIR_RMDIR_REAL_SEMANTICS.md`.

### v48 — полный живой RW-тест через rclone пройден

В отдельном тестовом каталоге настоящего СберДиска успешно
прошли `mkdir`, загрузка 256 КиБ, обратное скачивание и
побайтовое сравнение, переименование, копирование,
перемещение, `deletefile` и `rmdir` **через наш
`sberdisk_rw_test` плагин**. Отдельный SDK-тест подтвердил
загрузку и SHA-256. Журнал и cache тома пусты, оставленный
sandbox после теста пуст, production по-прежнему RO.
Эти результаты не означают проверку произвольной POSIX-записи
или готовности производственного RW.
Подробности: `docs/RW_V48_LIVE_RCLONE_RW_FULL_PASS.md`.

### v49–v50 — FUSE и Streaming Chunk Merger

В локальном Docker FUSE-контуре пройдены настоящие
Linux-команды `cp`, `mv`, `rm`, `rmdir` с независимой
проверкой байтов и без сетевого доступа. Добавлены
`pkg/chunkmerge` и `cmd/sberdisk-chunkmerge`:
планирование последовательных чанков, 1–2 прохода
склеивания, потоковый перенос с буфером 128 КиБ,
проверка SHA-256 исходников и независимо загруженного
объекта, атомарный манифест без удаления исходных чанков.
Проверено 128 МиБ и моделирование обрыва загрузки.
**На настоящем СберДиске крупные файлы и склеивание
ещё не испытаны; production по-прежнему RO.**
Отчёт: `docs/RW_V49_V50_FUSE_AND_CHUNKMERGE.md`.

### v51 — безопасное восстановление Streaming Chunk Merger

Перед сетевой склейкой теперь создаётся подтверждённая
через `fsync` запись `<manifest>.pending`. После сбоя
невозможно незаметно повторить большой upload, а уже
сохранённый в манифест результат можно восстановить
локально через `-mode recover-committed`. Добавлен расчёт
сетевого трафика, в том числе проверки SHA-256 результата.
Проверено реальное Go SDK ↔ локальное HTTP multipart API
для склейки трёх объектов по 4 МиБ, а также сохранность
исходных частей при обрыве и защита от зависания pipe.
**Реальный СберДиск в v51 не использовался.** См.
`docs/RW_V51_CHUNKMERGE_RECOVERY_HTTP.md`.
