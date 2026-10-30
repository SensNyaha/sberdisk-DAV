# Подтверждённые наблюдения API (без секретов)

Источник: наблюдения в предоставленных пользователем HAR и успешные проверки API непосредственно с VPS. В архив **не включены** HAR, cookie, JWT, OIDC code/state или персональные сведения.

Базовый адрес: `https://apigw.sberdisk.ru`.

| Действие | Наблюдённый HTTP-запрос | Статус знаний |
|---|---|---|
| Профиль | `GET /profile` | успешно проверен JWT на VPS, HTTP 200 |
| Список файлов | `GET /files?parent=%2F&page=1&cnt=50&sort=date&direction=desc` | HTTP 200, JSON `data[]`, `meta` |
| Квота | `GET /quote` | наблюдался HTTP 200; схема не зафиксирована |
| Создать папку | `POST /files/create` | успешный HTTP 201 подтверждён; тело запроса/ответа ещё не получено |
| Переименовать | `POST /files/rename/{id}` | успешный HTTP 200 подтверждён; тело запроса/ответа ещё не получено |
| Удалить | `POST /files/delete` | успешный HTTP 200 подтверждён; тело запроса/ответа ещё не получено |
| Создать загрузочную сессию | `POST /upload/multisessions` | успешный HTTP 200 подтверждён; тело запроса/ответа ещё не получено |
| Передать файл | `POST /upload/file/{sessionId}` | успешный HTTP 200 подтверждён; MIME, multipart, чанки и ответ ещё не подтверждены |
| Скачать | `GET /download/file/{id}` и поле `downloadUrl` | наблюдалось; проверить Range 206, редиректы и ACL |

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
