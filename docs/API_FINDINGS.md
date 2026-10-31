# Подтверждённые наблюдения API (без секретов)

Источник: наблюдения в предоставленных пользователем HAR и успешные проверки API непосредственно с VPS. В архив **не включены** HAR, cookie, JWT, OIDC code/state или персональные сведения.

Базовый адрес метаданных: `https://apigw.sberdisk.ru`. Запись содержимого файлов: `https://upload.sberdisk.ru`; скачивание: `https://download.sberdisk.ru`.

| Действие | Наблюдённый HTTP-запрос | Статус знаний |
|---|---|---|
| Профиль | `GET /profile` | успешно проверен JWT на VPS, HTTP 200 |
| Список файлов | `GET /files?parent=%2F&page=1&cnt=50&sort=date&direction=desc` | HTTP 200, JSON `data[]`, `meta` |
| Квота | `GET /quote` | наблюдался HTTP 200; схема не зафиксирована |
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
