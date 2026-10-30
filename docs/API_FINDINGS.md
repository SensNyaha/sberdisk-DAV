# Подтверждённые наблюдения API (без секретов)

Источник: наблюдения в предоставленных пользователем HAR и успешные проверки API непосредственно с VPS. В архив **не включены** HAR, cookie, JWT, OIDC code/state или персональные сведения.

Базовый адрес: `https://apigw.sberdisk.ru`.

| Действие | Наблюдённый HTTP-запрос | Статус знаний |
|---|---|---|
| Профиль | `GET /profile` | успешно проверен JWT на VPS, HTTP 200 |
| Список файлов | `GET /files?parent=%2F&page=1&cnt=50&sort=date&direction=desc` | HTTP 200, JSON `data[]`, `meta` |
| Квота | `GET /quote` | наблюдался HTTP 200; схема не зафиксирована |
| Создать папку | `POST /files/create` | запрос наблюдался; уточнить полную схему |
| Переименовать | `POST /files/rename/{id}` | запрос наблюдался; уточнить схему |
| Удалить | `POST /files/delete` | запрос наблюдался; уточнить безопасность удаления |
| Создать загрузочную сессию | `POST /upload/multisessions` | наблюдался; уточнить обязательные поля |
| Передать файл | `POST /upload/file/{sessionId}` | наблюдался; проверить размер/чанки/ошибки |
| Скачать | `GET /download/file/{id}` и поле `downloadUrl` | наблюдалось; проверить Range 206, редиректы и ACL |

В `GET /files` наблюдались ключи `id` (number), `name`, `filePath`, `isFolder`, `bytes`, `mimeType`, `downloadUrl`, `createdAt`, `lastChangeAt` и пагинация `meta.current_page`, `last_page`, `total`, `per_page`.

Авторизация: cookie `Authorization` содержит JWT СберДиска, иногда присутствует `api_session`. На VPS `GET /profile` и `GET /files` дали HTTP 200 с полученными пользователем cookies. Срок по JWT `createdAt/expiredAt`: 30 суток; JWT может быть отозван раньше. После повторного входа через Сбер ID выдаётся новый JWT.

Работающий в браузере поток: `id.sber.ru` OIDC -> `files.sberdisk.ru/auth/login?code=...&state=...` -> `apigw.sberdisk.ru/auth/login` -> новая сессия СберДиска.

Фронтенд SDK вызывает `online.sberbank.ru/CSAFront/oidc/authorizelowJson.do` для `cookie2autoupdate`; в проверках JSON был `success:false` и `error:invalid_request`. Не путать его с перевыпуском JWT СберДиска.

**Правило разработки:** если схема тела запроса/ответа не подтверждена, не придумывать её. Добавлять код после создания обезличенного тестового fixture и проверки на собственном тестовом аккаунте. При необходимости попросить пользователя только о редактированном примере без токенов.
