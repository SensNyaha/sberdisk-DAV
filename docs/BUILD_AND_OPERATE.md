# Сборка, установка и эксплуатация SberDAV (pre-v1)

**v1.0 ещё не опубликована.** Production SberDisk mount переведён на
проверенный кандидат `70401a9` и работает read-only. Запись через SDK/ChunkFUSE
остаётся ограниченным torrent-storage путём; используйте только отдельный
тестовый scope, его лимиты и локальные журналы. Auth за NAT не проверен и
исключён из v1. На публичной VPS используется ограниченный SSH push.
[Текущий статус и blockers](RELEASE_STATUS.md).

## Сборка и артефакт

Не собирайте host/plugin отдельно: dynamic plugin должен точно совпадать с
rclone host и toolchain. Используйте запечатанный source commit, pinned offline
builder, A/B package verification и SHA-256 по процедуре в
[OFFLINE_RC_BUILD.md](OFFLINE_RC_BUILD.md#reproduction-linux-docker). Hosted CI и
манифест артефакта должны относиться к тому же commit. Текущий локальный
кандидат не следует считать production release, пока `production_accepted`
остаётся `false`.

## Установка read-only mount

На Ubuntu 24.04 amd64 используйте только проверенный Linux/amd64 ZIP из
текущего release record. До распаковки сверьте архив с доверенным `SHA256SUMS`,
затем выполните встроенный package verifier. Устанавливайте rclone и
read-only plugin как неизменяемую пару в versioned directory; не перезаписывайте
загруженный `.so` на месте. Полная команда staging, unit files и первый импорт
защищённого JWT описаны в [RUNBOOK.md](RUNBOOK.md) и разделе
[Native read-only service](OFFLINE_RC_BUILD.md#install-the-native-read-only-service).

Production mount работает как `fuse.rclone` с `ro`. Переключение кандидата,
проверка API, двух sentinel SHA, EROFS и restart recovery пройдены под
180-секундным rollback watchdog. Сервис сейчас активен, а rollback timer
разоружён. Периодическая доставка JWT и восстановление mount после reboot уже
проверялись; если renewal запросит `action_required`, завершите штатный вход
Сбер ID на доверенном ПК и вручную запустите разовую доставку JWT в
`/run/sberdav-credentials/token.json` (права `0600`). Не
отключайте TLS-проверку, не кладите JWT в argv, конфигурацию, Git или журналы.
Пошаговая авторизация: [BROWSER_AUTH.md](BROWSER_AUTH.md) и
[REMOTE_AUTH.md](REMOTE_AUTH.md).

## Развёртывание и авторизация

Не устанавливайте сервис по старым примерам ниже или по шаблону systemd
в обход проверенной процедуры. Для текущей VPS используйте пошаговый
[RUNBOOK.md](RUNBOOK.md) и точный release record из
[RELEASE_STATUS.md](RELEASE_STATUS.md). Candidate path watcher и read-only
mount unit установлены и активны. Rollback helper/timer установлены; marker
отсутствует, timer остановлен. Production unit вручную не меняйте. v1.0
пока не опубликована, а приватный overlay для VPS behind NAT остаётся
непроверенным.

Windows Task Scheduler запускает доставку только вручную, без триггеров.
После перезагрузки VPS повторите [разовую доставку](RUNBOOK.md#разовая-доставка-с-доверенного-пк-windows).
Импорт проверяет токен через TLS и сохраняет его в tmpfs. Forced refresh,
пороговый путь обновления и автоматический mount после token delivery при
перезагрузке подтверждены. Фактическое ожидание истечения текущего JWT не
проводилось. Не используйте устаревшие mTLS-команды,
`-InsecureSkipVerify` или примеры прямой установки ниже как рабочую процедуру.
Текущие ограничения и точные этапы: [BROWSER_AUTH.md](BROWSER_AUTH.md),
[REMOTE_AUTH.md](REMOTE_AUTH.md), [RELEASE_STATUS.md](RELEASE_STATUS.md).

## План отката при следующем обновлении

**Не активируйте старый watchdog.** Скрипт `sberdav-v1-rollback.sh`
восстанавливает `d4a45c9` и отключает path unit. При прошлом переключении
таймер остановили после проверки чтения. Фактический откат не выполнялся.
17.12.2026 действующая пара rclone и RO-плагина находится в
`/opt/sberdav/releases/bcafe382aaec994fbee7c21eb092ebb5b14df156`.

1. До отдельно согласованного переключения зафиксируйте фактическую цель
   `readlink -e /opt/sberdav/current`, SHA-256 обоих файлов, helper, service,
   path unit и конфигурации, права и режим запуска служб. Сохраните локально
   на сервере защищённые копии конфигурации и unit-файлов. JWT остаётся в tmpfs.
2. Установите новую пару через [stage-ro](OFFLINE_RC_BUILD.md#stage-the-read-only-pair-on-linux)
   в новый каталог. Проверьте её от имени `sberdav` на отдельном mount.
   Подготовьте и отрепетируйте возврат к зафиксированной паре на этом mount.
   До успешной репетиции оставьте `current` без изменений.
3. При отказе API, неверном размере или SHA, потере режима RO, ошибке
   перезапуска либо превышении согласованного окна отмените переключение.
   Остановите path unit, затем mount service. Убедитесь, что mount снят.
   При занятом mount выявите держателей без принудительного отключения.
   Сверьте резервные копии и восстановите изменённые файлы и права.
   Переключите ссылку `current` атомарно на прежнюю пару, выполните
   `systemctl daemon-reload` и восстановите режим запуска обеих служб.
4. Проверьте наличие JWT в tmpfs и при необходимости выполните разовую
   доставку. Запустите path unit и mount service. Повторите `doctor`,
   listing, проверку `fuse.rclone ro`, полного SHA-256 и размера контрольных
   файлов от имени `sberdav`. Проверьте нулевое число новых перезапусков.
   Сохраните результат и обе версии до завершения приёмки.

## Мониторинг и восстановление

- `rclone lsf sber:` с выводом в `/dev/null` проверяет API.
- `findmnt /mnt/sberdisk` подтверждает FUSE, но не его доступность.
- Проверяйте журнал `journalctl -u sberdav-mount.service`.
- Если JWT был отклонён с HTTP 401, повторно войдите на доверенном ПК.
- Если ссылка скачивания вернула 401/403, backend один раз
  обновляет `downloadUrl` через `GET /files`; это не обход
  требования повторной аутентификации.
- Проверка Ranges требует фактического HTTP 206 с корректным
  Content-Range.
- Возобновление работы после обновления Go-плагина: остановить
  FUSE, разместить новый набор хост+.so в НОВОЙ папке, проверить
  регистрацию и перемонтировать. Старую `.so` нельзя перезаписывать.
- Исключительно read-only: создание, переименование и удаление файлов
  на облаке остаются выключенными.

## Безопасность

JWT не помещать в аргументы процесса, журнал или Git. Файл JWT должен
иметь разрешения `0600` на Linux и ограниченные NTFS ACL на Windows.
Браузерный профиль с SSO хранить только на доверенном ПК.
Параметр `insecure_skip_verify` относится лишь к SberDisk backend
и небезопасен: без проверки подлинности сервера возможен перехват JWT.

## Периодический контроль (шаблон, не текущая production-конфигурация)

Файлы `deploy/systemd/sberdisk-healthcheck.sh`,
`sberdisk-healthcheck.service`, `sberdisk-healthcheck.timer`
образуют отдельный пассивный health-check. Установите скрипт в
`/usr/local/libexec/sberdisk-healthcheck.sh` с правом выполнения;
systemd-юниты — в `/etc/systemd/system`. После настройки:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now sberdisk-healthcheck.timer
sudo systemctl start sberdisk-healthcheck.service
sudo journalctl -u sberdisk-healthcheck.service -n 30
```

Проверка раз в 15 минут убеждается, что `/mnt/sberdisk` —
`fuse.rclone`, и выполняет read-only `rclone lsf` без вывода
имён файлов. При ошибке выдаёт ненулевой exit code для мониторинга.
**Автоматически останавливать/перемонтировать диск по одной ошибке
не будет**, чтобы кратковременный сетевой сбой не приводил к флаппингу.
В Docker без systemd проверяйте скрипт напрямую с правильным
`RCLONE_CONFIG`. Этот примерный timer не установлен на текущей VPS.

### Проверка шаблонов systemd

`systemd-analyze verify` в Ubuntu 24.04 разобрал шаблоны без ошибок
синтаксиса. Проверка шаблона не подтверждает пригодность для текущего VPS;
для production используйте только точные unit-файлы из release record.

При копировании файлов на VPS задайте права `0644` для
`*.service` и `*.timer`, `0755` для исполняемого
`sberdisk-healthcheck.sh`; Docker Desktop может показывать
неподходящие права для примонтированных Windows-файлов.
