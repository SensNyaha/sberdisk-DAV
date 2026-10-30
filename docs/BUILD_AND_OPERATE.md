# Сборка, установка и эксплуатация (pre-v1, read-only)

## Сборка через Docker Desktop

Для SDK и авторизации используйте Go 1.26.x; для динамического
Go-плагина rclone также необходим GCC и согласованные версии зависимостей.

Текущий проект уже собран на Ubuntu 24.04.5 в контейнере
`go-sberdisk-ubuntu`:

```powershell
docker exec go-sberdisk-ubuntu sh -c "cd /project && go test -race ./... && go vet ./..."
docker exec go-sberdisk-ubuntu sh -c "cd /project/integrations/rclone && go test -race ./backend && go vet ./backend"
```

Сборка парного rclone-хоста и настоящего Go-плагина:

```bash
cd integrations/rclone
CGO_ENABLED=1 go build -o /opt/sberdisk-release/rclone ./cmd/rclone-host
CGO_ENABLED=1 go build -buildmode=plugin \
    -o /opt/sberdisk-release/librcloneplugin_backend_sberdisk.so ./plugin
```

Внутри хоста SberDisk backend НЕ импортируется напрямую. Он
регистрируется только после динамической загрузки `.so` из
`RCLONE_PLUGIN_PATH`. Нужны идентичные компилятор Go и версии модулей.

## Развёртывание Linux VPS: rclone как основной процесс

1. Создайте отдельного непривилегированного пользователя `sberdisk`.
2. Установите FUSE3, создайте каталог `/mnt/sberdisk`, настройте права.
3. Установите совпадающие хост и плагин в отдельный каталог, например
   `/opt/sberdisk-plugin-v5/`.
4. Создайте симлинк `/opt/sberdisk-plugin-current` на активную версию.
5. Разместите `~sberdisk/.config/rclone/rclone.conf` без JWT внутри,
   с `token_file=/home/sberdisk/.config/go-sberdisk/token.json`.
6. Получайте новый JWT на доверенном ПК через обычный Сбер ID;
   передавайте только JWT с помощью `mTLS auth-agent` по приватной сети.
7. Используйте `deploy/systemd/sberdisk-mount.service` как шаблон,
   не отключая ограничения только для повторения Docker тестов.

systemd запускает **рclone с внешним Go-плагином** и сохраняет процесс
на переднем плане (`Type=simple`, без `--daemon`). Для FUSE3 под
непривилегированным пользователем может понадобиться setuid
`fusermount3`; `NoNewPrivileges=yes` может мешать запуску.
Не переносите `--privileged` из Docker тестов в систему.

Для запуска установленного сервиса:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now sberdisk-mount.service
sudo systemctl status sberdisk-mount.service
findmnt /mnt/sberdisk
```

Ещё не проверено на реальном VPS с systemd: это шаблон сервиса,
не обещание успешного запуска в произвольном окружении.

## Доверенный Windows ПК — браузерный AuthManager

```powershell
.\deploy\docker\ubuntu-rclone-test\browser-auth-windows.ps1 -CheckOnly
.\deploy\docker\ubuntu-rclone-test\browser-auth-windows.ps1 -InsecureSkipVerify
.\deploy\docker\ubuntu-rclone-test\sync-browser-token.ps1
.\deploy\docker\ubuntu-rclone-test\mount-live.ps1
```

После одного входа в отдельный профиль Chrome можно настроить
периодический `renew-and-sync.ps1 -InsecureSkipVerify`. Задача
в планировщике пока НЕ зарегистрирована; реальный SSO flow также
остаётся непроверенным. В случае MFA требуется действие пользователя.

Подробнее: `docs/BROWSER_AUTH.md` и `docs/REMOTE_AUTH.md`.

## Мониторинг и восстановление

- `rclone lsf sber:` с выводом в `/dev/null` проверяет API.
- `findmnt /mnt/sberdisk` подтверждает FUSE, но не его доступность.
- Проверяйте журнал `journalctl -u sberdisk-mount.service`.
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

## Периодический контроль (только VPS с systemd)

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
`RCLONE_CONFIG`. Само расписание на VPS не создавалось.

### Проверка шаблонов systemd

`systemd-analyze verify` в Ubuntu 24.04 разобрал шаблоны без ошибок
синтаксиса. В тестовом Docker-окружении получены ожидаемые
предупреждения о том, что абсолютные пути будущих VPS-бинарников
не существуют. Сервисы на реальной машине ещё не запускались.

При копировании файлов на VPS задайте права `0644` для
`*.service` и `*.timer`, `0755` для исполняемого
`sberdisk-healthcheck.sh`; Docker Desktop может показывать
неподходящие права для примонтированных Windows-файлов.
