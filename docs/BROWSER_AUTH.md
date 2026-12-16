# Браузерная авторизация SberDisk для rclone (экспериментальная)

Историческая проверка 16.11.2026 доказала headless renewal в выделенном
Windows Chrome профиле. Текущий статус ниже: периодическая доставка валидного
токена на VPS проходит, но renewal после expiry и recovery всё ещё не закрыты.

Этот механизм **не заменяет rclone**. Он обновляет единственный JWT
`Authorization` в защищённом файле, который динамический Go-плагин
rclone перечитывает при HTTP-запросах. Никакие SSO-cookie или пароли
в контейнер либо на VPS не передаются.

## Подготовка (Windows, доверенный ПК)

Требуется Go toolchain, Chrome/Edge и
`dist/sberdisk-auth-v118-windows-amd64.exe`. Собрать helper из корня проекта:

```powershell
$env:GOOS = 'windows'
$env:CGO_ENABLED = '0'
go build -trimpath -o .\dist\sberdisk-auth-v118-windows-amd64.exe .\cmd\sberdisk
```

Также нужен
отдельный каталог профиля и обычный интерактивный вход в Сбер ID.
Скрипт настраивает ACL только для каталогов в
`%LOCALAPPDATA%\go-sberdisk` и не изменяет системные корневые CA.

Из корня проекта в PowerShell:

```powershell
.\deploy\docker\ubuntu-rclone-test\browser-auth-windows.ps1 -CheckOnly
.\deploy\docker\ubuntu-rclone-test\browser-auth-windows.ps1
```

Второй вызов открывает **отдельное окно Chrome** с чистым профилем.
Нужно войти обычным способом и, если требуется, подтвердить вход
в Сбер ID. Пароль или коды не вводятся в терминал.

Программа запрашивает у Chrome только cookie `Authorization`,
принадлежащую `apigw.sberdisk.ru` или `.sberdisk.ru`,
и проверяет её через `GET /profile` перед сохранением. Содержимое
JWT, телефон и другие данные профиля не выводятся.

При успехе файл находится по пути
`%LOCALAPPDATA%\go-sberdisk\secrets\token.json`.
Первичный интерактивный bootstrap из нового выделенного профиля с MFA
подтверждён 10.12.2026; см. текущий статус ниже. Это не доказывает
автоматическое продление или передачу JWT на VPS.

## Передача JWT в Docker с внешним rclone-плагином

Только после успешного браузерного входа:

```powershell
.\deploy\docker\ubuntu-rclone-test\sync-browser-token.ps1
.\deploy\docker\ubuntu-rclone-test\mount-live.ps1
```

Синхронизация переносит только JWT через stdin в `tmpfs`
контейнера `go-sberdisk-live`, с правами `0600`. JWT не
передаётся аргументом процесса и не сохраняется в Git. Монтирование
происходит через действующую сборку **Go-плагина rclone**.

После однократного входа для периодического обновления можно запускать:

```powershell
.\deploy\docker\ubuntu-rclone-test\renew-and-sync.ps1
```

Скрипт использует `auth browser-renew` в headless-режиме.
Если JWT ещё имеет достаточный срок действия, программа повторно
использует его. За 5 дней до указанного в JWT срока истечения
запускается попытка штатного браузерного обновления. Если Сбер ID
потребует личного действия, вернётся `action_required`:
никаких обходов MFA и автоматического ввода кодов нет.

**Планировщик Windows:** текущая задача доставки уже установлена и запускается
при входе пользователя и периодически, пока его интерактивная сессия активна.
Не создавайте вторую задачу для того же Chrome-профиля/токен-файла. Точные
результаты и ограничения описаны в [RELEASE_STATUS.md](RELEASE_STATUS.md).

## Безопасность

- `-InsecureSkipVerify` влияет **только на SDK-запрос проверки
  `GET /profile`** и требует явного включения. Используйте лишь
  если обычная проверка TLS в вашей сети не проходит. Это снижает
  защиту от подмены сервера.
- Chrome использует системную проверку сертификатов Windows.
  Никакие корневые сертификаты Минцифры здесь не устанавливаются.
- Отдельный браузерный профиль хранит SSO-состояние на доверенном ПК,
  а не на VPS. Не указывайте основной пользовательский Chrome-профиль.
- Не передавайте токены и browser-profile в репозиторий или архивы.
- При 401, истечении SSO, новых требованиях Сбер ID или MFA требуется
  повторный интерактивный вход.
- Токен в Docker расположен в tmpfs, поэтому исчезнет при пересоздании
  контейнера. Восстановите его защищённой синхронизацией.
- На реальном VPS используйте защищённый mTLS auth-agent и private overlay
  вместо прямого доступа к пользовательским каталогам Windows.

## Текущий статус

Сборка Go для Windows/Linux, focused unit tests и синтаксис скриптов
проверены. Режимы `-CheckOnly` на Windows прошли.

Attended `browser-login` из отдельного Chrome-профиля и ручное MFA
подтверждены. Verified-TLS `GET /profile` прошёл, защищённая передача
актуального токена на VPS прошла с хранением в tmpfs. Значения токена,
его fingerprint, локальные timestamps, точные runtime-пути и process IDs
здесь не записываются.

Headless `browser-renew` безопасно возвращает `action_required`, когда Сбер ID
требует участия пользователя; обход MFA не выполняется. На 16.12.2026
установленный Scheduler worker несколько раз передал текущий валидный токен
через ограниченный SSH forced-command; VPS проверил его через TLS `GET /profile`.
Это подтверждает периодическую доставку, но не refresh после expiry. Восстановление
после внешней остановки теперь использует резервный часовой trigger: его
поведение прошло изолированную проверку после принудительной остановки тестовой
задачи, а переустановленная auth-задача снова доставила проверенный токен.
Саму auth-задачу принудительно не останавливали после изменения. Refresh после
expiry, reboot, reconnect и production rotation остаются открытыми. См.
[RELEASE_STATUS.md](RELEASE_STATUS.md).


## Исправленная последовательность перевыпуска JWT

Перед переходом в штатный интерфейс входа программа проверяет
лишь cookie, применимые к `apigw.sberdisk.ru`, и удаляет в
**выделенном** Chrome-профиле только `Authorization` на доменах
СберДиска. Cookie Сбер ID, пароли и MFA-состояние не извлекаются
и не удаляются.

Далее открывается `https://files.sberdisk.ru/auth/login`.
При headless-обновлении программа повторяет два безопасно распознаваемых
шага из прежнего Playwright-теста:

1. Нажимает единственную видимую и активную кнопку в
   `#SberIDButton` на сайте СберДиска (не более трёх попыток).
2. Ищет одну вкладку `id.sber.ru` или `online.sberbank.ru`.
   Только если её содержимое однозначно означает подтверждение уже
   распознанного аккаунта («Это вы?» и аналогичные формулировки),
   нажимает единственную доступную кнопку «Продолжить» или «Да»
   (не более двух нажатий).

Неоднозначные экраны, несколько вкладок, формы пароля, телефон, QR,
MFA и произвольные кнопки подтверждения не обрабатываются автоматически.
В этих случаях нужен обычный интерактивный вход.

Новый JWT обязан отличаться от предыдущего и получить ответ
успеха при проверке `GET /profile`. Если вход требует личного
подтверждения, возвращается `action_required`, а ранее
сохранённый JWT не перезаписывается. Если `AuthManager`
оставил предыдущий JWT после ошибки обновления, фоновая
команда всё равно завершится с ошибкой, а не ложным успехом.

Эта логика проверена компиляцией и unit-тестами. Ручной вход в выделенном
профиле с MFA прошёл 10.12.2026, но автоматический refresh из этого профиля
завершился timeout и пока не принят end-to-end.

### Принудительная проверка автопродления

Обычный `renew-and-sync.ps1` работает по расписанию: если
существующий JWT ещё достаточно долго действует, он не открывает
браузер и не нажимает кнопки. Чтобы именно проверить прохождение
сайта Сбер ID через автоматические нажатия, **после первоначального
интерактивного входа в отдельный профиль** выполните:

```powershell
.\deploy\docker\ubuntu-rclone-test\renew-and-sync.ps1 -InsecureSkipVerify -ForceRenew
```

Параметр `-ForceRenew` запускает браузерный сценарий независимо
от оставшегося срока JWT. Он может завершиться `action_required`,
если сайт запрашивает пароль, подтверждение телефона или MFA.
Существующий JWT-файл в Windows и работающий FUSE-mount при этом
не удаляются. На настоящем Сбер ID этот режим пока не проверен.

## Исправление передачи параметров PowerShell (31.10.2026)

В `renew-and-sync.ps1` нельзя передавать массив строк
`@('-Renew','-Force','-InsecureSkipVerify')` как аргументы
другого `.ps1` — такая форма не привязывает именованные
switch-параметры. Это приводило к запуску видимого
`browser-login` вместо фонового `browser-renew`.

Исправлено через именованное хеш-сплатирование:
`@{Renew=$true; Force=[bool]$ForceRenew; InsecureSkipVerify=...}`.
У браузерного скрипта добавлена проверка неожиданных позиционных
аргументов. Фоновый Go-процесс теперь журналирует только этапы
нажатий кнопок, без JWT, cookie и персональных данных.

Без открытия Chrome и чтения JWT проверьте, что режим выбран верно:

```powershell
.\deploy\docker\ubuntu-rclone-test\renew-and-sync.ps1 -CheckOnly -ForceRenew -InsecureSkipVerify
```

Ожидается `mode=browser-renew force=True insecure_tls=True`.
После этого можно запустить тот же вызов **без** `-CheckOnly`
для реального headless-перевыпуска. При изменениях интерфейса
Сбер ID некоторые кнопки могут оказаться внутри iframe;
сам проход авторизации и нажатия в настоящем браузере
по-прежнему требуют проверки на живом аккаунте.

## Исправление запуска из PowerShell (31.10.2026)

Причина открытия видимого Chrome по команде
`renew-and-sync.ps1 -InsecureSkipVerify -ForceRenew` —
передача именованных переключателей как массива строк:
`@('-Renew', '-Force', '-InsecureSkipVerify')`.
В Windows PowerShell 5.1 это **не** привязывало параметры
к вызываемому `.ps1`. Режим оставался `browser-login`.

Исправлено передачей таблицы именованных параметров,
проверкой лишних позиционных аргументов и отдельным
`-CheckOnly` на командном скрипте:

```powershell
.\deploy\docker\ubuntu-rclone-test\renew-and-sync.ps1 -CheckOnly -InsecureSkipVerify -ForceRenew
```

Должна отображаться строка:
`CHECK_ONLY: mode=browser-renew force=True insecure_tls=True`.

Когда старый браузерный процесс закончен (`Ctrl+C` в прежней
консоли и закрытие его Chrome), запускайте команду без
`-CheckOnly`. Новая версия Windows-помощника установлена под
отдельным именем, чтобы не перезаписывать работающий `.exe`.

Для headless-режима добавлены безопасные диагностические строки:
`SSO: SberDisk login button clicked`,
`SSO: SberDisk login button not found or not clickable`,
`SSO: recognized-account confirmation clicked`.
В этих сообщениях нет JWT, cookie, имён пользователя или URL-токенов.

Исправление способа вызова PowerShell подтверждено тестом на
текущем Windows-компьютере. Полный браузерный вход в реальный
Сбер ID пока не протестирован.

## 2026-12-11 authentication checkpoint

Attended Sber ID/MFA login was completed in a dedicated browser profile.
The helper verified the current token with verified-TLS `GET /profile`.
A protected one-time handoff to VPS tmpfs and a follow-up profile check also
succeeded; the production mount stayed read-only.

Headless renewal still returns `action_required` when Sber ID requires user
participation. Automated refresh, reconnect, expiry/reboot recovery and
production credential rotation remain open. Exact runtime paths, token metadata,
process identifiers and private evidence remain outside tracked documentation.
