# Подтверждённые наблюдения API (без секретов)

18.11.2026: отдельно разрешённый [real scoped stock-progress](TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md)
PASS109,03 с: stock/FUSE/fsync/read/callback после admission до source POST,
затем4 confirmed selective soft-deletes и new automatic final. Fresh nil-writer
original final-ID/SHA/new-final/owned-Trash/cold RO прошёл; completed repeat
PASS19,12 с с неизменным state/queue/journal. Ledger3 805 991/5 000 000, четыре
old sources в Trash, три old finals/new final/new source сохранены. No purge,
нового mutation schema или объяснения старого failed execute cause нет.

18.11.2026: [scoped stock-progress preflight](TORRENT_COMPLETION_SCOPED_STOCK_PROGRESS.md)
прошёл только GET: действующая авторизация и исходные ID/size четырёх источников
и трёх финалов нового root подтверждены за 9,76 с, verified TLS. Writer,
payload downloads, исходный том и ledger не открывались. Это metadata/auth
проверка, не повтор SHA содержимого и не live GC; удаления не разрешены.

17.11.2026: финальный бинарник с opt-in [scoped GC](TORRENT_COMPLETION_SCOPED_GC.md)
прошёл новый write-only stock/SDK/FUSE/automatic-final/cold/GET-plan fixture
за 124,14 с. Три финала и четыре source сохранены, verified TLS, no deletion.
Ledger нового root 1 784 660/5 000 000, точная private policy прошла local decoder.
Это не live scoped-GC/concurrency приёмка и не новый provider mutation contract.

17.11.2026: новый [optimistic preflight](TORRENT_COMPLETION_OPTIMISTIC_PREFLIGHT.md)
прошёл writer-free GET-аудит трёх сохранённых finals: original ID/size/SHA,
evidence unchanged, payload 184 021 байт, verified TLS. Исторический первый
5s helper-barrier FAIL сохранён; минутный live wait исправляет тестовый порог,
не устанавливает причину provider/auth/TLS ошибки. Нет новых file mutations,
delete/purge или нового API-контракта. Ledger 4 766 987/5 000 000 без reset.

17.11.2026: [explicit recovered startup/owner continuation](TORRENT_COMPLETION_RECOVERED_STARTUP.md)
на том же разрешённом four-ID scope прошёл: два sources удалены при startup,
два normal mounted consumer; original finals ID/SHA/cold RO и exact owned
TrashID proof прошли независимо, completed repeat без writer не изменил evidence.
No purge, нового API-контракта нет; исходный failed execute cause не объяснён.

17.11.2026: новый [owner-worker live scope](TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md)
разрешён, но actual worker остановился до удаления. Независимый verified-TLS
GET-only аудит четырёх source ID/size/SHA PASS 16,51 с; zero-attempt GC recovery
без writer PASS 15,33 с оставил recovered/fence. Нового mutation контракта или
подтверждённой причины исходного execute error нет; FAIL сохранён.

17.11.2026: новая [owner-cleanup подготовка](TORRENT_COMPLETION_OWNER_CLEANUP.md)
повторила stock single/multifile → actual SDK/FUSE → automatic final/cold и
GET-only private plans на новом scope. PASS 134,88 с, четыре источника сохранены,
три verified finals, без delete/purge. Это не live acceptance нового consumer
и не новый API-контракт; exact-ID worker пока проверен только offline.

17.11.2026: [cleanup-event outbox](TORRENT_COMPLETION_CLEANUP_EVENTS.md) проверен
actual local CLI на retained queue и verified-TLS metadata GETs трёх final
ID/size и четырёх completed-purge IDs. PASS 10,76 с, без payload/cloud mutation,
ledger unchanged. Whole-file SHA заново не читался; новых API-контрактов нет.

17.11.2026: отдельно разрешённый [адресный permanent purge](TORRENT_COMPLETION_REAL_PURGE.md)
четырёх owned ID прошёл на реальном API: production CLI exit0 / 68,25 с,
`POST /trash/files/delete` с одним `fileIds` на вызов, GET-observed absence и
durable completion. Used уменьшился / available увеличился на 262 144 байта,
total unchanged; independent writer-free audit подтвердил те же original
final IDs/SHA, отсутствие exact sources и cold kernel RO/EROFS трёх файлов.
Completed GET-only CLI repeat exit0 / 33,06 с без повторения POST. Это малый
scope, не account-wide purge, серверный CAS или гарантия quota timing.

17.11.2026: production [whole-list purge planner](TORRENT_COMPLETION_PURGE_ACTIONS.md)
прошёл GET-only на тех же четырёх owned trash IDs и независимо проверил
ID/size/SHA трёх finals. Exit 0, 34,09 с; TLS verified, без writer и mutation
approval. Нового permanent-delete контракта это не подтверждает:
`/trash/files/delete` на реальном provider ещё не вызывался.

17.11.2026: [owned purge SDK inspection/recovery](TORRENT_OWNED_PURGE_SDK_RECOVERY.md)
добавлены без нового live mutation контракта. Новый GET-only inspector наблюдал
те же четыре owned trash ID, original evidence readonly/unchanged. Реальный
`/trash/files/delete` не вызывался; durable recovery проверен offline.

17.11.2026: [approved exact-ID source GC](TORRENT_COMPLETION_REAL_REVIEWED_GC.md)
на новом single/multifile fixture подтвердил четыре soft-delete и GET-only
наблюдение тех же original ID/имён/размеров в Trash с pre-delete owned receipts.
Три ordinary finals сохранили IDs/SHA, source refs=0, cold kernel RO reads
прошли. Квота не освободилась; `/trash/files/delete` здесь не вызывался.
Это ограниченное наблюдение, не серверный CAS/атомарность или общий trash контракт.

Текущая проверка 16.11.2026: [automatic completion](TORRENT_COMPLETION_ACCEPTANCE.md)
штатного Transmission single/multifile прошёл через реальный SDK/FUSE,
independent ordinary finals и cold remount; sources сохранены. Новых API
контрактов это не добавляет. [v125](RW_V125_FUSE_UPDATE.md) уже подтвердил
штатный native FUSE Update; отрицания этого в старых отчётах исторические.
Текущие blockers и зависимости ведутся в [TODO](../TODO.md).

Интеграция 16.11.2026: [v124](RW_V124_RCLONE_UPDATE.md) — native plugin
`rclone copyto` использовал SDK non-atomic replacement с backup, а отдельный
обычный RO backend побайтово проверил обе версии. Новых API-контрактов нет.
Первый harness имел exit 1 на смешанном stdout/stderr; повторялась только
read-only проверка, не запись. FUSE Update проверен последующим v125.

SDK-проверка 16.11.2026: [v123](RW_V123_CLIENT_MANAGED_REPLACEMENT.md) —
create-only кандидат и два подтверждённых rename заменили имя тестового
файла с сохранением старой версии. Обе версии независимо совпали с исходными
байтами; в этом тесте rename сохранил IDs. Это клиентский неатомарный протокол,
не новый серверный overwrite/CAS endpoint; rclone Update ещё отключён.

Дополнение 16.11.2026: [v122](RW_V122_PUBLIC_CLIENT_CONTRACT.md) — 17 публичных
JS-ресурсов текущего клиента получены обычным Chrome без экспорта API/SSO.
Найденные upload-функции используют autoRename=true; отдельный overwrite
contract не подтверждён. Новые endpoint/параметры по одному JS не включаются.

Актуальная проверка 16.11.2026: [v121](RW_V121_BATCH_PUBLICATION.md) —
production batch создал два ordinary final >33 МиБ с общим RAM/GET/network
budget; независимые SHA/Range совпали. 68 исходных блоков сохранены;
прирост занятой квоты 140 513 478 байт равен источникам и финалам. Новых
схем mutation API или server-side overwrite этот тест не подтверждает.
Предыдущая проверка: [v120](RW_V120_SERVER_AUTHORITY_RENEWAL.md) —
реальный `GET /profile` вернул 401 для синтетического JWT с будущим expiry.
Одно фоновое SSO renewal и Linux mTLS watcher восстановили то же FUSE чтение.
Рабочий JWT не менялся; настоящий отзыв серверной сессии не выполнялся.
[v119](RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md) подтвердил автоматическое
восстановление при потере отдельного кандидата. Новых mutation-схем нет.
Предыдущая проверка: [v118](RW_V118_WINDOWS_AGENT_MOUNT_ROTATION.md) —
новый JWT от native Windows mTLS-agent восстановил некэшированное чтение
на том же Linux FUSE mount после реального 401. Запись в облако не выполнялась.
Предыдущая проверка: [v117](RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md) —
headless SSO выдало новые JWT, проверенные `GET /profile`; реальный 401,
единственный локальный mTLS pull и HTTP 206 чтение тестового файла прошли.
Новых файловых mutation-схем это не добавляет; TLS validation включена.
Предыдущая проверка: [v116](RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md) —
реальный stock Transmission SIGKILL/recheck/resume, 8 МиБ на kernel FUSE,
полное cold SHA-256 чтение и обычный final. TLS проверялся, блоки сохранены.
Предыдущая проверка: [v115](RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md) —
реальный потерянный успешный upload receipt/SIGKILL и readonly SHA-256
проверка без повторного POST. В `GET /files` поле `filePath` содержит
**каталог**, имя — отдельное поле `name`; не путать с полным `filePath`
в ответе создания upload session. Исправлена проверка восстановления.
Предыдущая проверка: [v114](RW_V114_REAL_LARGE_PARALLEL_FINAL.md) —
реальный final 33 МиБ + 99 байт через параллельный потоковый production-путь,
полный SHA-256 и Range; TLS validation включена.
Предыдущая проверка 15.11.2026: [v112](RW_V112_REAL_FUSE_AND_TRANSMISSION.md).
Реальный `GET /files` с несуществующим parent вернул **422**, а не пустой
список; перед session upload адаптер теперь создаёт служебных родителей
в порядке от предка к потомку. Реально проверены 9-МиБ обычный final,
Linux FUSE с частичной записью/sparse/remount и собственный private torrent
через stock Transmission. Проверка сертификатов оставалась включена.

Источник: наблюдения в предоставленных пользователем HAR и успешные проверки API непосредственно с VPS. В архив **не включены** HAR, cookie, JWT, OIDC code/state или персональные сведения.

Базовый адрес метаданных: `https://apigw.sberdisk.ru`. Запись содержимого файлов: `https://upload.sberdisk.ru`; скачивание: `https://download.sberdisk.ru`.

| Действие | Наблюдённый HTTP-запрос | Статус знаний |
|---|---|---|
| Профиль | `GET /profile` | успешно проверен JWT на VPS, HTTP 200 |
| Список файлов | `GET /files?parent=%2F&page=1&cnt=50&sort=date&direction=desc` | HTTP 200, JSON `data[]`, `meta` |
| Квота | `GET /quote` | HTTP 200; `all.bytes`, `used.bytes`, `categories.trash.bytes`; available = all - used, повторно проверено v112–v117 |
| Создать папку | `POST /files/create` | подтверждён HTTP 201; JSON `filePath`, `fileName`, `autoRename`; ответ `operationId`, `payload.message`. Реальный Docker smoke PASS |
| Переименовать | `POST /files/rename/{id}` | HTTP 200, JSON `fileName:string`, `autoRename:boolean`; ответ `operationId`, `payload.message` |
| Удалить | `POST /files/delete` | HTTP 200, JSON `fileIds:string[]`; ответ `operationId`, `payload.message` |
| Переместить | `POST /files/move` | HTTP 200, JSON `files:[{fromPath:string,toPath:string}]`, `autoRename:boolean` |
| Копировать | `POST /files/copy` | HTTP 200, та же структура JSON, что у перемещения |
| Создать загрузочную сессию | `POST upload.sberdisk.ru/upload/multisessions` | HTTP 200; JSON `files[]` с `id,autoRename,category,createsFolders,filePath,fileType,size`; ответ `sessions[]` |
| Передать файл | `POST upload.sberdisk.ru/upload/file/{sessionId}` | HTTP 200; multipart `file` (filename `blob`), `path` (каталог назначения); ответ `message` |
| Скачать | `GET download.sberdisk.ru/download/file/{id}` и поле `downloadUrl` | HTTP 200 подтверждён; отдельный FUSE тест скачивания 32 МиБ и SHA256 PASS; Range 206 ранее проверялся |

В `GET /files` наблюдались ключи `id` (number), `name`, `filePath`, `isFolder`, `bytes`, `mimeType`, `downloadUrl`, `createdAt`, `lastChangeAt` и пагинация `meta.current_page`, `last_page`, `total`, `per_page`.

Авторизация: cookie `Authorization` содержит JWT СберДиска, иногда присутствует `api_session`. На VPS `GET /profile` и `GET /files` дали HTTP 200 с полученными пользователем cookies. Срок по JWT `createdAt/expiredAt`: 30 суток; JWT может быть отозван раньше. После повторного входа через Сбер ID выдаётся новый JWT.

Работающий в браузере поток: `id.sber.ru` OIDC -> `files.sberdisk.ru/auth/login?code=...&state=...` -> `apigw.sberdisk.ru/auth/login` -> новая сессия СберДиска.

Фронтенд SDK вызывает `online.sberbank.ru/CSAFront/oidc/authorizelowJson.do` для `cookie2autoupdate`; в проверках JSON был `success:false` и `error:invalid_request`. Не путать его с перевыпуском JWT СберДиска.

**Правило разработки:** если схема тела запроса/ответа не подтверждена, не придумывать её. Добавлять код после создания обезличенного тестового fixture и проверки на собственном тестовом аккаунте. При необходимости попросить пользователя только о редактированном примере без токенов.


## Подтверждения от оператора (31.10.2026)

Оператор передал наблюдаемые в HAR сочетания HTTP-метод + endpoint +
успешный статус для пяти write-операций в таблице выше. Эти наблюдения
зафиксированы в `pkg/sberdisk/mutation_contract.go` и проходят unit-тесты.

**Нельзя заключить из одного статуса HTTP 200/201, какие JSON-ключи
обязательны или как устроена загрузочная сессия.** Следовательно,
SDK ещё не выполняет POST-запросов в реальное облако.

Вместо необезличенного HAR используется локальный анализатор:

```powershell
python .\scripts\extract_write_har_schema.py "C:\private\write-ops.har" --out "$env:TEMP\sberdisk-write-schema.json"
```

Анализатор не выводит значения JSON, cookie, JWT, имена загружаемых
файлов, ID из URL, токены, параметры URL или HTTP-заголовки;
только метод, шаблон пути, статус, MIME и типы полей.
Выходной JSON необходимо визуально проверить перед передачей.
Оригинал HAR и профиль браузера остаются локальными и не попадают в Git.

## Новый HAR от 31.10.2026 — подтверждённые mutation payload

Из предоставленного browser HAR (83 записи) извлечены 5 POST-запросов
реального API `apigw.sberdisk.ru`: rename ×1, move ×2, copy ×1,
delete ×1. Все 5 вернули HTTP 200; MIME `application/json`.

Схемы подтверждаются непосредственно текстами запросов и ответов
(персональные значения, ID, имена, пути и cookie не сохранялись).
Обезличенная машинная схема:
`docs/perf/sberdisk-observed-write-schema-redacted.json`.

- Rename: `{"fileName": "<string>", "autoRename": false}`.
- Move/Copy: `{"files":[{"fromPath":"<string>","toPath":"<string>"}],"autoRename":false}`.
  `files` может содержать несколько элементов; в HAR встречаются
  и true, и false у `autoRename`.
- Delete: `{"fileIds":["<id-as-string>"]}`. Именно JSON-строки,
  а не числа.
- Общий шаблон ответа: `{"operationId":"<string>","payload":{"message":"<string>"}}`.

`operationId` означает, что нельзя считать HTTP 200 окончательной
гарантией завершения или консистентности файловой операции.
Для будущего реального RW нужны проверка результата через `GET /files`,
обработка конфликтов и уточнение семантики удаления/перезаписи.

В Go: `BuildRenameMutation`, `BuildTransferMutation`,
`BuildDeleteMutation` создают документированные JSON-пакеты.
`ExecuteObservedMutationOffline` осуществляет ровно один HTTP POST,
но **только для явно разрешённого localhost test server**;
запросы в настоящий apigw запрещены. Проверяется отсутствие повторов
при HTTP 503, отказ на неверных путях/ID и отсутствие утечек ответа.

**В этом HAR не оказалось** `POST /files/create`,
`POST /upload/multisessions` или `POST /upload/file/{sessionId}`.
Для настоящей RW-загрузки эти контракты ещё необходимо подтвердить.

## Актуальный статус протокола записи — 31.10.2026

В новом пользовательском HAR (119 сетевых записей) появились все
необходимые для простого create-only сценария операции:
`POST /files/create` на apigw, `POST /upload/multisessions` и
`POST /upload/file/{sessionId}` на **отдельном** upload.sberdisk.ru,
а также GET-скачивание на download.sberdisk.ru.

Проверены фактические JSON-типы, связь запроса и сессии,
multipart-поля, Content-Type, размер файла, путь родительского
каталога и ответ сервера. Обезличенная схема:
`docs/perf/sberdisk-upload-schema-redacted.json`.

**Реальные cloud-операции уже выполнены**: создание папки,
загрузка/скачивание/хеш-сверка и удаление в уникальном тестовом
каталоге. Через настоящий Docker rclone FUSE выполнены:
малый файл, параллельные 2×4 МиБ и 32 МиБ с отдельной
загрузкой обратно и побайтовой проверкой; OOM=0. Подробности:
`docs/REAL_RW_DOCKER_ACCEPTANCE.md`.

Всё это реализовано только в экспериментальном sandbox backend.
Обычный продовый `sberdisk` остаётся строго read-only. Не готовы:
перезапись существующего файла, resumable/chunk uploads при сбоях,
сертификация TLS цепочек, стабильность длительных операций.
Перенос на VPS пока запрещён.
