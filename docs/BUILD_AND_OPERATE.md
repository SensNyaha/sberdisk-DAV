# Сборка, установка и эксплуатация SberDAV (pre-v1)

**Релиз не принят для production.** Основной rclone backend работает только
на чтение. Запись через SDK/ChunkFUSE остаётся экспериментальной и должна
использовать отдельный тестовый каталог, лимиты и локальные журналы.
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

Production mount должен оставаться `fuse.rclone` с `ro`. Для первой авторизации
получите JWT штатным входом Сбер ID на доверенном ПК; импортируйте его через
stdin в файл `/run/sberdav-credentials/token.json` с правами `0600`. Не
отключайте TLS-проверку, не кладите JWT в argv, конфигурацию, Git или журналы.
Пошаговая авторизация: [BROWSER_AUTH.md](BROWSER_AUTH.md) и
[REMOTE_AUTH.md](REMOTE_AUTH.md).

## Развёртывание и авторизация

Не устанавливайте сервис по старым примерам ниже или по шаблону systemd
в обход проверенной процедуры. Для текущей VPS используйте пошаговый
[RUNBOOK.md](RUNBOOK.md) и точный release record из
[RELEASE_STATUS.md](RELEASE_STATUS.md). Текущий production mount — прежний
read-only `sberdav-mount.service`; кандидатный mount не включён и production
не переключён. Автоматический rollback helper готов, но не установлен и не
armed до точного hosted CI и reviewed switch sequence. Не меняйте production
unit вручную.

Периодическая доставка JWT настроена через Windows Task Scheduler и
ограниченный SSH forced-command на VPS. Она использует проверку TLS и
сохраняет токен в tmpfs. Работа планировщика и несколько доставок проверены,
а для восстановления после внешней остановки добавлен резервный часовой
trigger. Его поведение проверено на изолированной задаче, и обновлённая
конфигурация auth-задачи снова выполнила проверенную доставку. Forced refresh,
пороговый путь обновления и автоматический mount после token delivery при
перезагрузке подтверждены. Фактическое ожидание истечения текущего JWT не
проводилось. Не используйте устаревшие mTLS-команды,
`-InsecureSkipVerify` или примеры прямой установки ниже как рабочую процедуру.
Текущие ограничения и точные этапы: [BROWSER_AUTH.md](BROWSER_AUTH.md),
[REMOTE_AUTH.md](REMOTE_AUTH.md), [RELEASE_STATUS.md](RELEASE_STATUS.md).

## Подготовленный rollback для v1 rollout

Это процедура только для финального review-плана; сейчас units не установлены,
timer не запущен, production не переключён. Сначала установите helper и два
unit-файла из проверенного кандидата, затем проверьте точные backup hashes из
release record. Непосредственно перед остановкой incumbent mount создайте
root-only marker и запустите one-shot timer:

```bash
sudo install -o root -g root -m 0755 deploy/systemd/sberdav-v1-rollback.sh /usr/local/libexec/sberdav-v1-rollback
sudo install -o root -g root -m 0644 deploy/systemd/sberdav-v1-rollback.service deploy/systemd/sberdav-v1-rollback.timer /etc/systemd/system/
sudo systemd-analyze verify /etc/systemd/system/sberdav-v1-rollback.service /etc/systemd/system/sberdav-v1-rollback.timer
sudo systemctl daemon-reload
sudo install -o root -g root -m 0600 /dev/null /run/sberdav-v1-rollout.armed
sudo systemctl start sberdav-v1-rollback.timer
```

Окно проверки — 180 секунд. На здоровом кандидате удалите marker и остановите
timer только после API listing, sentinel size/full-SHA, `fuse.rclone ro` и
`EROFS`:

```bash
sudo rm -f /run/sberdav-v1-rollout.armed
sudo systemctl stop sberdav-v1-rollback.timer
```

Если проверка не завершена вовремя, watchdog отключит candidate path,
восстановит hash-verified incumbent unit/config, перемонтирует старый
`d4a45c9` rclone и проверит read-only API listing. Смотрите фиксированный
результат в `journalctl -u sberdav-v1-rollback.service`. Не удаляйте marker
после ошибки; оставьте его для диагностики и ручного восстановления.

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
