# Эксплуатация на Ubuntu 24.04

Штатный сервис rclone монтирует СберДиск для чтения. Экспериментальная
запись Transmission работает через отдельный ChunkFUSE mount и выделенный
тестовый каталог в облаке. [Текущая приёмка и открытые условия](RELEASE_STATUS.md).

## Установка и первое чтение

На новой Ubuntu 24.04 amd64 установите `fuse3`, `unzip` и `python3`.
Сверьте ZIP с точным commit и SHA-256 из релизного объявления. Старые
примеры и хеши из истории `OFFLINE_RC_BUILD.md` не подходят для нового
кандидата. Для изолированной репетиции укажите абсолютный путь к внутреннему
архиву в `archive`, его SHA-256 в `expected` и полный Git SHA в `commit`.
Сверяйте хеш самого ZIP внутри артефакта Actions. Внешний архив имеет
собственную контрольную сумму.

```bash
[[ "$archive" = /* && "$expected" =~ ^[0-9a-f]{64}$ && "$commit" =~ ^[0-9a-f]{40}$ ]] || exit 1
printf '%s  %s\n' "$expected" "$archive" | sha256sum --strict -c - || exit 1
umask 077
work=$(mktemp -d)
unzip -q "$archive" -d "$work" || exit 1
mkdir "$work/source"
tar -xf "$work/source.tar" -C "$work/source" || exit 1
cd "$work/source"
set -o pipefail
python3 scripts/package_offline_rc.py verify "$archive" | python3 -c 'import json,sys; sys.exit(json.load(sys.stdin)["manifest"]["source_commit"] != sys.argv[1])' "$commit" || exit 1
release="/opt/sberdav/releases/$commit"
```

Подготовьте пару rclone и плагина с `stage-ro`, затем установите
`sberdav-mount.service` и `sberdav-mount.path` для нового пустого
`/mnt/sberdisk`. Команды используют каталог исходников и переменные
`archive`, `expected` и `release` из примера. В инструкции установки
передайте `expected_sha256="$expected"` и `commit=${release##*/}`.
[Установка и откат](OFFLINE_RC_BUILD.md#stage-the-read-only-pair-on-linux).

Установите CLI авторизации из проверенного архива. Для первого импорта
получите JWT на доверенном компьютере через штатный вход в Сбер ID и
передайте его только через защищённый stdin/file descriptor; не помещайте
его в командную строку, конфигурацию или журнал. Путь к закрытому исходному
файлу задаёт `protected_input`. Импорт выполняется под пользователем сервиса.

```bash
sudo install -m 0755 "$work/bin/sberdisk-auth" /usr/local/bin/sberdisk-auth
sudo install -d -m 0700 -o sberdav -g sberdav /run/sberdav-credentials
sudo -u sberdav sberdisk-auth token import \
  --verify --file /run/sberdav-credentials/token.json < "$protected_input" || exit 1
sudo -u sberdav sberdisk-auth doctor --token-file /run/sberdav-credentials/token.json
systemctl is-active sberdav-mount.service
findmnt --mountpoint /mnt/sberdisk -o TARGET,FSTYPE,OPTIONS
```

Ожидайте `HTTP 200 (authorized)` и монтирование `fuse.rclone` с `ro`.
Прочитайте известный файл от имени `sberdav`. Для текущей публичной VPS
используется разовая доставка через ограниченный SSH forced command.
**Auth за NAT через частную сеть не проверен и исключён из v1.**
Не добавляйте listener или SSH forwarding.

## Разовая доставка с доверенного ПК Windows

На настроенном ПК запустите в PowerShell уже установленную задачу без
триггеров. Выполняйте это после потери tmpfs при перезагрузке VPS или
для обновления доступа. Не используйте `-InstallScheduledTask` и `-RunLoop`.

```powershell
$name = 'SberDAV JWT renewal and VPS delivery'
$task = Get-ScheduledTask -TaskName $name -ErrorAction Stop
if ($task.Triggers -or $task.Actions.Arguments -match 'RunLoop' -or $task.State -ne 'Ready') {
    throw 'Проверьте режим задачи и дождитесь завершения активного запуска'
}
Start-ScheduledTask -TaskName $name
Get-ScheduledTaskInfo -TaskName $name | Select-Object LastRunTime, LastTaskResult
```

Дождитесь возврата в Ready. Проверьте свежую отметку в закрытом файле
`%LOCALAPPDATA%\go-sberdisk\state\auth-renewal-status.log`. Код выхода 0
возможен и при запросе ручного входа. Успешный импорт отмечен
`delivery=provider-verified`. При `manual-login-required` или `action_required`
выполните штатный вход в том же выделенном профиле, пройдите MFA сами и
после успешного завершения повторите разовую доставку.

```powershell
$root = Join-Path $env:LOCALAPPDATA 'go-sberdisk'
& "$root\bin\sberdisk-auth.exe" auth browser-login --browser-path "$env:ProgramFiles\Google\Chrome\Application\chrome.exe" --profile-dir "$root\dedicated-chrome-profile" --token-file "$root\secrets\token.json"
if ($LASTEXITCODE -ne 0) { throw 'Вход не подтверждён' }
```

После доставки повторите проверку `doctor` на VPS. Под пользователем
`sberdav` прочитайте через mount ранее не кэшированный контрольный файл
и сравните размер и SHA-256 с эталоном. Если mount уже работал, сравните
`systemctl show sberdav-mount -p MainPID` до и после. Для приёмки
восстановления нужны реальный запрос входа, доставка и чтение потребителем.

## Отдельная проверка Transmission

Установите `transmission-cli` из Ubuntu. Выберите один тестовый v1-торрент
с доступным вам сидером и итоговым файлом до 8 МиБ. Облачный каталог,
лимиты и разрешённые эффекты задаются до запуска. В примере диапазон
по размеру нужен для первого ограниченного прогона. Для проверенных
более крупных сценариев смотрите [прогоны по размерам](ORDINARY_LARGE_FILE_TIER.md).

```bash
tag="guide_$(date -u +%Y%m%d_%H%M%S)"
scope="/_go_sberdisk_rwtest_$tag"
printf '%s\n' "${scope#/}"
```

Создайте в СберДиске новый пустой каталог с напечатанным именем.
ChunkFUSE проверяет его существование через GET. Используйте отдельный
локальный каталог на диске под журналы и состояние этого запуска.

```bash
base="/var/lib/sberdav/validation/$tag"
mnt="$base/mnt"
owner=/opt/sberdav/validation/bin/sberdisk-chunkfuse
hook=/opt/sberdav/validation/bin/sberdisk-complete
token_file=/run/sberdav-credentials/token.json
sudo install -d -m 0755 /opt/sberdav/validation/bin
sudo install -m 0755 "$work/bin/sberdisk-chunkfuse" "$owner"
sudo install -m 0755 deploy/transmission/sberdisk-complete.sh "$hook"
sudo install -d -m 0700 -o sberdav -g sberdav \
  "$base" "$mnt" "$base/state" "$base/queue" "$base/journal" "$base/transmission"
backend=( -backend=sberdisk "-sandbox-root=$scope" "-token-file=$token_file"
  "-state=$base/state" "-sdk-journal-dir=$base/journal" -block-bytes=65536
  -stage-max-bytes=524288 -total-stage-max-bytes=2097152
  -max-live-file-bytes=8388608 -max-live-transfer-bytes=500000000
  -network-max-requests=2 -network-rate-mibps=2 )
mount_args=( "${backend[@]}" -multi "-completion-queue=$base/queue" "-mountpoint=$mnt" )
profile="$work/chunkfuse-session.sh"
declare -p scope base mnt owner hook token_file backend mount_args release > "$profile"
printf '%s\n' "$profile"
sudo -u sberdav "$owner" -action=preflight -multi "${backend[@]}" || exit 1
sudo -u sberdav "$owner" -action=mount "${mount_args[@]}" -approve-live-writes
```

Оставьте владельца FUSE в его терминале и дождитесь монтирования. В новом
сеансе Bash выполните `source` с путём, который напечатал предыдущий блок.
Этот файл содержит аргументы и пути, а JWT хранится отдельно в tmpfs.
Перенесите оригинальный `.torrent`
из выбранного локального файла `torrent_input` в каталог с правами `0600`.
Регистрация метаданных выполняется до старта Transmission. Hook ставит
задание в очередь, проверка содержимого и публикация идут в ChunkFUSE.

```bash
findmnt --mountpoint "$mnt" || exit 1
sudo install -m 0600 -o sberdav -g sberdav "$torrent_input" "$base/input.torrent"
sudo -u sberdav "$owner" -action=register-completion \
  -completion-queue "$base/queue" -completion-torrent "$base/input.torrent" || exit 1
sudo -u sberdav env SBERDISK_CHUNKFUSE_BIN="$owner" SBERDISK_COMPLETION_QUEUE="$base/queue" \
  transmission-cli -M -g "$base/transmission" -w "$mnt" -f "$hook" "$base/input.torrent"
```

Команды клиента используют фактические параметры stock Transmission 4.0.5.
Настройки qBittorrent проверяются отдельно. [Совместимость](TODO_TORRENT_PIPELINE.md#p0-01).
В отдельном терминале `completion-status` читает очередь без сетевой
операции. Подтвердите публикацию через штатный rclone в `files/` тестового
облачного каталога. Скачайте итоговый файл в отдельный локальный путь и
сравните размер и SHA-256 с исходным файлом сидера. Сохраните конфигурацию
Transmission и текущие аргументы владельца до следующего запуска.

```bash
sudo -u sberdav "$owner" -action=completion-status -completion-queue "$base/queue"
```

Для qBittorrent 4.6.3 сначала выберите в **Tools → Options → Advanced → Disk
IO type** значение **POSIX-compliant** и перезапустите клиент. В Web API 4.6.3
это `disk_io_type=2`. Сохраните исходный `.torrent` в закрытом каталоге и
зарегистрируйте его в той же очереди до добавления торрента — команда выше
остаётся такой же. В **Options → Downloads → Run external program on torrent
completion** задайте:

```text
/usr/local/bin/sberdisk-qbittorrent-complete %I
```

Установите `deploy/qbittorrent/sberdisk-complete.sh` как
`/usr/local/bin/sberdisk-qbittorrent-complete` с режимом `0755`, а процессу
qBittorrent передайте `SBERDISK_COMPLETION_QUEUE` и при необходимости
`SBERDISK_CHUNKFUSE_BIN` через его service environment. qBittorrent 4.6.3
[подставляет `%I` как v1 infohash, а при его отсутствии — `-`](https://github.com/qbittorrent/qBittorrent/blob/release-4.6.3/src/app/application.cpp#L469-L500); wrapper принимает ровно один 40-значный
hex-аргумент и передаёт его в локальный `enqueue-completion` без shell eval.
Для v2-only torrent `%I` раскрывается в `-` и wrapper отказывает. Hybrid
может предоставить v1 hash, но строгая регистрация исходного metainfo
отклоняет поле `meta version`, поэтому задание не создаётся. Сейчас очередь
принимает только чистый BitTorrent v1. Хук только ставит локальное
durable-задание: независимая проверка metainfo и содержимого выполняется
владельцем ChunkFUSE.

Пример для отдельного systemd unit `qbittorrent-nox.service` (подставьте
реальные пути и имя unit; qBittorrent и владелец очереди должны иметь доступ
к одному и тому же private queue):

```bash
sudo install -m 0755 deploy/qbittorrent/sberdisk-complete.sh \
  /usr/local/bin/sberdisk-qbittorrent-complete
sudo systemctl edit qbittorrent-nox.service
```

Добавьте в открывшийся drop-in:

```ini
[Service]
Environment="SBERDISK_COMPLETION_QUEUE=/var/lib/sberdav/validation/REPLACE_TAG/queue"
Environment="SBERDISK_CHUNKFUSE_BIN=/opt/sberdav/validation/bin/sberdisk-chunkfuse"
```

Перезапустите qBittorrent unit, задайте торренту save path `$mnt`, включите
completion command из блока выше, затем проверьте `completion-status` и
независимое чтение финала. Не запускайте Transmission и qBittorrent одновременно
на одном торренте или одном скачиваемом каталоге.

[Живой прогон через WebUI](RELEASE_STATUS.md#webui-43e020f) подтвердил один
однофайловый торрент. Он не проверял перезапуск, несколько файлов или
предельную скорость. Доступ к WebUI оставляйте закрытым.

Задайте `final_name` как исходный относительный путь файла внутри `files/`,
а `seed_file` как путь к эталону. Эти команды читают пульт `sber:` через
установленный read-only плагин. Используйте `lsf` и `copyto` из штатной
сборки. Скачивайте в новый путь, чтобы исключить пропуск имеющейся копии.

```bash
final_remote="sber:${scope#/}/files"
sudo -u sberdav test ! -e "$base/verified-final" || exit 1
sudo -u sberdav env RCLONE_PLUGIN_PATH="$release/plugins-ro" "$release/bin/rclone" \
  --config /etc/sberdav/rclone.conf lsf --recursive "$final_remote"
sudo -u sberdav env RCLONE_PLUGIN_PATH="$release/plugins-ro" "$release/bin/rclone" \
  --config /etc/sberdav/rclone.conf copyto "$final_remote/$final_name" "$base/verified-final" || exit 1
stat -c %s "$seed_file"
sudo -u sberdav stat -c %s "$base/verified-final"
sha256sum "$seed_file"
sudo -u sberdav sha256sum "$base/verified-final"
```

## Очистка, квота и холодное чтение

Первый запуск выше публикует финал и сохраняет исходные чанки. Для
автоматического soft-delete привяжите [политику](TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md)
к созданной очереди, namespace и тестовому каталогу. Задайте проверенный
файл `gc_policy`, его `gc_sha` и конкретные накопительные пределы числа
заданий, объектов и байтов. После допуска этой очистки запустите владельца
с теми же аргументами до старта Transmission.

```bash
sudo -u sberdav "$owner" -action=mount "${mount_args[@]}" -approve-live-writes \
  -completion-cleanup-policy "$gc_policy" -completion-cleanup-policy-sha256 "$gc_sha" \
  -approve-chunk-delete -approve-live-cleanup
```

Автоматический возврат квоты требует [отдельной политики purge](TORRENT_COMPLETION_OWNER_PURGE.md)
на ту же очередь и исходную GC-политику. После допуска необратимого
удаления добавьте к запуску `-completion-purge-policy`,
`-completion-purge-policy-sha256` и `-approve-trash-purge`.

Для ручной проверки остановите сначала клиент, затем владельца FUSE.
Дождитесь размонтирования и сформируйте read-only план исходных чанков
по сохранённым данным. `infohash` берут из проверенного v1-торрента.

```bash
sudo -u sberdav "$owner" -action=plan-completion-gc "${mount_args[@]}" \
  -completion-infohash "$infohash" -gc-plan-output "$base/gc-plan.json"
```

План содержит точные ID и SHA-256 финала и исходных чанков. После
проверки целей и разрешения на их очистку используйте [адресный GC](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md)
и, при отдельном необратимом допуске, [адресный purge](TORRENT_COMPLETION_PURGE_ACTIONS.md).
Утверждённые лимиты политики и накопительный журнал сохраняются между
запусками.

Soft-delete переносит данные в корзину. Возврат квоты подтверждает отдельное
наблюдение после purge. Запишите показатель доступных байтов до и после
цикла с теми же backend-аргументами и учтите другие операции на аккаунте.
После завершения очистки можно открыть тот же том с `-read-only` и без
флагов записи. Сверьте полный SHA-256 итогового файла после холодного
монтирования и проверьте дерево через обычный rclone.

```bash
sudo -u sberdav "$owner" -action=preflight -multi "${backend[@]}"
sudo -u sberdav "$owner" -action=mount "${mount_args[@]}" -read-only
```

## Сеть, перезапуск и диагностика

- При остановке передачи сохраните `state`, `queue`, SDK-журнал и
  каталог конфигурации Transmission. Эти файлы необходимы для
  продолжения с тем же торрентом и накопленным расходом.
- После перезагрузки восстановите JWT в `/run/sberdav-credentials` через
  разовый запуск на Windows. Служба чтения стартует через `.path`.
  Для тестовой записи поднимите тот же том с исходными аргументами и
  политиками, проверьте `findmnt`, затем запустите тот же Transmission
  с исходным торрентом и `--verify` для проверки сохранённых кусков.
- При ошибке авторизации сверьте ответ `doctor`. Обновите JWT через
  доверенный браузер. Для недоступного mTLS-агента проверьте частный
  маршрут, срок сертификата и имя сервера. Сохраняйте проверку TLS.
- При неясном результате запроса сохраните журнал и остановите владельца.
  `completion-status` показывает задание и его локальную фазу. В
  версиях с `completion-cleanup-status` локальные журналы также показывают
  число подтверждений, намерений и нетронутых чанков. [Поля статуса](TORRENT_COMPLETION_PURGE_ACTIONS.md#inspect-cleanup-from-the-local-queue).
  Не удаляйте маркеры и не повторяйте неизвестный POST. Используйте
  исходный план и [GET-only восстановление](TORRENT_COMPLETION_PURGE_ACTIONS.md#actions-and-recovery).
