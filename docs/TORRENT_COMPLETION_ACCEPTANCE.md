# Автоматическая финализация завершённых торрентов

Дата: 16.11.2026. Backlog [P0-02](TODO_TORRENT_PIPELINE.md#p0-02).
Штатный single/multifile путь проверен на реальном SberDisk за **65,38 с**.
Это экспериментальный этап, не полная Torrent Storage v1 или production.
Sources сохранены: GC и permanent purge в этом тесте отсутствуют.

## Реализация

- [Queue](../integrations/chunkfuse/completion_queue.go): private 0700
  directory, atomic 0600 job + file/directory fsync, стабильный flock только
  на локальное чтение/изменение. Queue неизменно привязана к namespace,
  backend, cloud scope и mountpoint. Максимум 64 активных jobs,
  2 МиБ исходного metainfo/job и 128 файлов/job; неизвестные поля/небезопасные
  paths/повреждённые jobs отклоняются. Completed receipts теперь сохраняются
  отдельно с полными metainfo/seals: до 1024 jobs, 8192 seal entries и 64 МиБ
  history bytes. Удаления истории нет; заполнение возвращает backpressure.
  [Новая приёмка и binding v2](TORRENT_COMPLETION_HISTORY_ACCEPTANCE.md).
- [Producer CLI](../integrations/chunkfuse/completion_cli.go): регистрация
  исходного доверенного `.torrent` перед загрузкой; completion event лишь
  переводит зарегистрированный infohash в pending. Producer не получает
  credentials, не создаёт SDK writer и не открывает namespace повторно.
  Повторное событие не сбрасывает blocked/verified/complete state.
- [Worker](../integrations/chunkfuse/completion_worker.go): работает внутри
  владельца FUSE namespace. Самостоятельно fsync-ит ACK-данные и проверяет
  каждый BEP3 piece, в том числе на границе файлов, затем получает SHA-256
  каждого файла. Один 128-КиБ буфер плюс ограниченный block stream; whole-file
  RAM/SSD copy не создаётся. SHA-1 metainfo проверяет протокол и не заменяет
  доверенность исходного torrent или collision-resistant подпись.
- Durable verified job содержит ID/size/SHA каждого файла **до первого
  final POST**. На рестарте эти seals загружаются до экспонирования mount.
  Write/Truncate/Rename/Unlink сериализованы с seal; mutation файла или его
  родительского каталога запрещена. Уже открытый FD читает; запись после
  seal возвращает EROFS. Завершённый fsync остаётся успешным.
- Используется существующий [finalizeBatch](../integrations/chunkfuse/finalize_batch.go):
  до двух finals, общие RAM/GET/network/transfer budgets и per-file intents.
  Callback не считается доказательством целостности. Finalizer повторно
  проверяет source SHA и независимо читает обычный final перед Verified.
- Очередь обрабатывает один торрент за раз. Все namespace mutations ждут
  на время проверки/публикации; чтения идут через обычные Volume locks.
  Это консервативный backpressure, не принятая fairness больших торрентов.
  Рабочая попытка ограничена 30 минутами. До seal максимум три попытки с
  backoff; uncertain upload/verified failure остаётся blocked.
- `retry-completion` — явное согласование сохранённого задания. При
  существующем unverified final оно сначала вызывает GET-only RecoverFinal.
  Отсутствующий final не вызывает второй POST. Успешный lost receipt может
  завершиться локально. Удаление marker/сброс ledger для retry недопустимы.

State: `registered → pending → verified → complete`, при ошибке `blocked`.

Namespace format v2 сохраняет обязательную queue identity и compact seals.
После миграции запуск без исходной очереди отклоняется. `-read-only` с той
же очередью восстанавливает seals без worker; старый owner не открывает
новый namespace. [Приёмка привязки](TORRENT_COMPLETION_BINDING_ACCEPTANCE.md).
Потерянный local completion commit оставляет verified и допускает только
проверку существующих durable final intents. Один `.tree-lock` сохраняется;
второй finalizer процесс поверх живого namespace не запускается.

## Использование в экспериментальном стенде

Существующий multi RW mount запускается с прежними sandbox/token/journal/
resource flags и дополнительным `-completion-queue /persistent/completion`.
Queue должна быть заранее создана mode 0700, отдельно от state, mountpoint,
SDK journal и credentials. Read-only mount эту опцию не принимает.

Перед добавлением оригинального `.torrent` в Transmission зарегистрировать
его без ручного ввода size/SHA каждого файла:

```sh
chmod 600 /private/source.torrent
sberdisk-chunkfuse -action register-completion \
  -completion-queue /persistent/completion \
  -completion-torrent /private/source.torrent
```

Установить [completion hook](../deploy/transmission/sberdisk-complete.sh)
для штатного download-done callback; задать в окружении Transmission
`SBERDISK_COMPLETION_QUEUE` и, при нестандартном пути,
`SBERDISK_CHUNKFUSE_BIN`. Transmission 4.0.5 передаёт infohash и destination
через TR_TORRENT_HASH/TR_TORRENT_DIR — это подтверждено
[официальной документацией](https://github.com/transmission/transmission/blob/4.0.5/docs/Scripts.md)
и [pinned source](https://github.com/transmission/transmission/blob/4.0.5/libtransmission/torrent.cc).
Не вычислять shell-команды из TR_TORRENT_NAME. Download-dir должен совпадать
с корнем этого mount; renamed/selected-files/incomplete-dir layouts и
v2/hybrid metadata сейчас требуют отдельной поддержки и не обещаются.

Generic producer другого клиента может вызвать enqueue с зарегистрированным
infohash. Повторная выдача completion безопасна:

```sh
sberdisk-chunkfuse -action completion-status -completion-queue /persistent/completion
sberdisk-chunkfuse -action enqueue-completion \
  -completion-queue /persistent/completion -completion-infohash REGISTERED_V1_INFOHASH
# Только после анализа blocked job и сохранённых SDK/Volume intents:
sberdisk-chunkfuse -action retry-completion \
  -completion-queue /persistent/completion -completion-infohash REGISTERED_V1_INFOHASH
```

Status по умолчанию выводит только количества состояний. С явным
`-completion-infohash` доступна безопасная диагностика одного задания:
state, количества files/seals, attempts и needs_review. Это только local
state, не доказательство живого worker или remote Verified.
[Crash/recovery runbook](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md#operator-runbook-blocked-completion).
Jobs/metainfo содержат private
paths/trackers и остаются в private runtime state; не включать их в Git/ZIP.
Queue нельзя заново инициализировать поверх другой namespace или терять
при рестарте. Службы ещё не установлены; qBittorrent отдельно не проверялся.

## Реальный тест

[Тест](../integrations/chunkfuse/completion_client_test.go) использовал новый
уникальный v126 sandbox и одноразовый persistent volume. Stock Transmission
4.0.5 качал собственные random fixtures от loopback private tracker/webseed,
без внешних peers/DHT/PEX/LPD. Все облачные операции выполнялись production
SDK через реальный SberDisk с обычной проверкой TLS. На Linux передан только
service JWT через stdin в private tmpfs, не SSO/profile.

Один живой FUSE mount с queue принял последовательно:

- single-file: 70 001 байт;
- multi-file: 49 003 и 65 017 байт, 16-КиБ pieces пересекают границу файлов.

Исходный metainfo зарегистрирован production CLI. Настоящий completion
callback вызвал production enqueue CLI; тест не вызывал finalize/size/SHA
вручную. Test-only hook gate позволил открыть один O_RDWR FD **до** enqueue:
после автоматической публикации он побайтово прочитал expected source,
а WriteAt вернул kernel EROFS. Дублирующий event не изменил completed receipt.

После остановки клиентов и unmount отдельное чтение трёх ordinary finals
побайтово совпало с независимыми originals. Новая namespace/cache и mount
повторно прочитали весь logical layout из облака. Все SDK pending markers
отсутствовали; GC не выполнялся, поэтому cold logical read ещё использует
сохранённые источники. Final-only cold mount — P0-03/P0-01, не этот PASS.

```text
COMPLETION_STOCK_CLIENT_AUTOMATIC_FINAL_PASS layout=0 files=1 open_fd_read=true write_erofs=true
COMPLETION_STOCK_CLIENT_AUTOMATIC_FINAL_PASS layout=1 files=2 open_fd_read=true write_erofs=true
COMPLETION_SINGLE_MULTI_STOCK_TRANSMISSION_AUTOMATIC_SDK_FUSE_FINAL_COLD_PASS_SOURCES_RETAINED
--- PASS: TestCompletionRealProviderStockTransmission (65.38s)
```

Квота available: **1 086 988 497 719 → 1 086 988 051 554** байт.
Разница **446 165** = 4 padded блока ×65 536 + 184 021 байт finals.
Ledger: 1 338 495 / 40 000 000 reserved application payload bytes.
Это не measured WAN traffic. RAM cgroup peak **31 137 792** байта при
2 CPU / 2 ГиБ / no additional swap / read-only root.
Перед stop в runtime оставался только idle sleep; mount отсутствовал.
Stop дал exit 137, OOMKilled=false и удалил tmpfs JWT; cloud versions,
private fixtures/journals/results сохранены. Никаких удалений/Trash purge.

Первый вызов test binary был отклонён flag parser из-за PowerShell quoting
до запуска теста. Отсутствие `/data/completion` было проверено; исправленный
вызов использовал тот же ещё не начатый fixture. Cloud write не повторялся.

## Offline проверки и пределы

Focused race tests: single/multi/empty files и cross-file pieces,
independent per-file SHA, stale/unregistered/wrong-destination events,
corruption, bounded queue, duplicate events, durable seals after reopen,
seal против waiting Write/Rename, unknown final response с applied/absent
объектом, read-only recovery без второго POST. До seal проверяется допустимость
всех final names. После live также fsync finalized FD перенесён под Volume
lock с проверкой poison/closed/cancellation, вместо отдельного snapshot
в namespace. Проверка имён и эта коррекция покрыты offline регрессией;
реальные записи ради них не повторялись. Новый kernel test проверяет и
fsync того же открытого FD после verified publication.

Kernel/stock-client/production-CLI/SDK HTTPS loopback test прошёл под race
за **7,94 с**. В новом mock transport собственный CA и hostname проверяются;
внешние SDK destinations запрещены, Internet отключён. Полная chunkfuse
race/vet регрессия прошла за **60,207 с**, включая новый kernel test.
Обычный и experimental rclone backends/mockrw прошли свежие race/vet.

Первый root-module regression подхватил отложенные `.go` из ignored dist
и завершился build failure; черновик изолирован nested go.mod. Это local
artifact ошибка; production source не менялся для её обхода. Повторный
полный root race/vet завершился 0 и записан в журнале backlog. После финальной
коррекции fsync повторно прошли полные chunkfs race/vet (27,264 с) и
chunkfuse race/vet (64,571 с); другие production packages не менялись.
Финальный focused kernel test с fsync того же открытого FD прошёл за 8,04 с;
изменённые sources gofmt чистые, hook прошёл sh -n.

Последующая [crash приёмка](TORRENT_COMPLETION_CRASH_ACCEPTANCE.md) проверила
шесть конкретных queue/FUSE SIGKILL границ на реальном API за 505,02 с:
5 complete и 1 safely blocked, без uncertain POST replay. Recovery runbook
и selected local status добавлены. Открыты cancellable shutdown под
неизвестным HTTP, fairness, notification и persistent history retention.
P0-02 остаётся IN_PROGRESS до shutdown/quarantine приёмки. Полный автоматический
GC/purge, layout обычных finals, >100 МБ, endurance, SSO expiry/NAT и v1.0
по-прежнему не приняты. Нельзя удалять источники по одному callback.
