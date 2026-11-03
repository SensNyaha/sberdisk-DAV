# v103 — two simultaneous stock Transmission torrents on one cloud-backed FUSE mount

Date: 2026-11-03. **Offline SDK HTTPS integration, not a real provider upload.**

## Purpose

Previously v97 validated one stock Transmission 4.0.5 torrent containing
two files through a real Linux kernel FUSE mount to the production
SberDisk SDK with a strictly local HTTPS server. v103 validates the next
important concurrency property: **two separate Transmission processes
download two separate multi-file torrents at the same time**, both
addressing one mounted directory and the same chunkfs persistent
namespace, shared 16-MiB read cache and durable global v99
TransferBudget journal. No custom torrent client was written.

## Test

`TestV103TwoConcurrentStockTransmissionTorrentsSDKKernelFUSE` is in
`integrations/chunkfuse/backend_two_torrents_sdk_integration_test.go`.

- Two different private .torrent files with local HTTP tracker and
  webseed. The tracker advertises zero peers; both torrents are private.
  External proxy environment variables are cleared.
- One local HTTP webseed server has an explicit barrier. It does NOT
  serve file payload until a request from **each** independent torrent
  arrives. This rejects a merely sequential execution.
- The torrents contain four independently generated binary files:
  `Alpha/alpha-a.bin` (524,288 B), `Alpha/alpha-b.bin`
  (393,216 B), `Beta/beta-a.bin` (655,360 B) and
  `Beta/beta-b.bin` (262,144 B).
- Each Transmission process has a different client-config directory,
  TCP listener port and completion hook. Both use exactly the
  **same FUSE mountpoint** for destination files.
- A single shared 100,000,000-byte persistent transfer admission
  budget protects the whole mount. Each cloud chunk is 65,536 bytes;
  per-file maximum remains 100,000,000 bytes.
- The production SDK transport routes **only** official SberDisk
  hosts to a local `httptest.NewTLSServer` emulator.
  Unexpected external destinations are rejected. The test-only TLS
  override never changes production TLS verification.
- After both torrents complete, independent byte-for-byte SHA-256
  comparison against the original local seed data runs through FUSE.
- The torrent clients stop before the mount unmounts.
  Each file is independently finalized with a streamed normal cloud
  object and SHA-256 readback; then each historical source chunk is
  explicitly deleted and independently checked absent in the emulator.
- FUSE remount and byte-exact readback run for all four final files
  **after** cleanup.
- Final cloud inventory must contain exactly four ordinary files
  under `final/`, with no source `chunkfs/` object. SDK pending
  upload-session journal must be empty.
- No credentials or SberDisk account writes are used or needed.

## Reproducible 2-vCPU/2-GiB container test

From the authorized Windows development computer:

```bat
call scripts\test_v103_concurrent_limited.cmd
```

The script builds a disposable local Docker image with stock
`transmission-cli` (package download may be required during the
initial image BUILD only). The Docker **runtime** then uses:

```
--network none --cpus=2 --memory=2g --memory-swap=2g
--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined
```

The source directory is mounted read-only, while Go build/module
caches use existing local volumes; no SberDisk token is mounted or
copied. The script refuses a Go `SKIP`: it requires the actual
`V103_TWO_CONCURRENT_REAL_TRANSMISSION_SDK_FUSE_PASS` marker,
an exact cgroup memory limit of 2,147,483,648 bytes, the expected
2-vCPU quota and a zero exit status.

## Observations

One real run of the restricted 2-vCPU/2-GiB, network-disabled
container reported:

```
V103_TWO_CONCURRENT_REAL_TRANSMISSION_SDK_FUSE_PASS
torrents=2 final_files=4 final_bytes=1835008
uploads=36 deletes=32
reserved_payload_bytes=13172736 requests=179
V103_CGROUP_MEMORY_PEAK_BYTES
112844800
V103_ISOLATED_2CPU_2G_RAM_ZERO_EXTERNAL_NETWORK_EXECUTED_PASS
```

Here the cgroup peak is approximately 107.6 MiB, including the test
processes and memory charged to the cgroup. It is **not** a
steady-state production memory benchmark or a forecast for large
torrents. The transfer count is the conservative application payload
admission sum, not a measured provider-side WAN billing figure.
Request counts can differ between successful runs.

The first attempt using the base Ubuntu image **skipped** because
`transmission-cli` was absent. That run does not count.
The reproducible v103 image and command wrapper solve this and
explicitly verify that the test was actually executed.

## Remaining production risks

- The real SberDisk API has not yet been tested with v101-v103 cloud
  writes; credential transport into the separate network-enabled
  Linux environment was previously restricted, so no bypass was used.
- Real SberDisk deletion may move chunks to a trash folder and may
  not reclaim quota immediately; the emulator tests active inventory.
- Simultaneous multi-torrent correctness at 1.8 MiB does NOT prove
  long-running 50-100 GB transfers, real bandwidth, failure recovery,
  upload session/size limits, or trash capacity.
- For torrents that continue seeding, chunkfs must keep completed
  ordinary file data readable through FUSE after GC; the v103
  remount test confirms post-GC reads but not multi-day seeding.
- The eventual 40 GB SSD and 1 TB cloud deployment needs prolonged
  staging, metadata and trash/GC monitoring at production sizes.

See also `RW_V95_REAL_TRANSMISSION_FUSE_OFFLINE.md` for SIGKILL
recovery of one torrent, `RW_V99_DURABLE_TRANSFER_BUDGET.md`
for global payload admission and `RW_V102_CANARY_SAFE_RESUME.md`
for safe uncertain-upload reconciliation.

## v103 — устранение отмены после write-ahead намерения и проверка crash-теста

При повторных испытаниях обнаружена гонка: FUSE-запрос мог отмениться
после долговременной фиксации намерения на immutable PUT, но до
завершения самого PUT. Это оставляло объект отсутствующим, а локальный
журнал — ожидающим подтверждения. Для провайдера такая ситуация
неоднозначна, поэтому повторять исходный POST автоматически нельзя.

В `pkg/chunkfs/volume_io.go` исправлено: **до** фиксации намерения
проверяется отмена исходного запроса; **после** фиксации уже начатый
однократный PUT и его независимая проверка завершаются с отдельным
ограниченным контекстом (максимум 10 минут). Это не повторная загрузка.
В случае реальной сетевой ошибки намерение по-прежнему остаётся
в карантине без повторного POST.

При открытии namespace теперь выполняется только чтение
`Volume.Recover` для ранее неопределённого чанка: если точный
объект найден и его SHA-256 совпадает, монтирование разрешено.
Если объект отсутствует или повреждён, монтирование блокируется.

Отдельные race-тесты проверяют успешную read-only сверку, отказ при
отсутствующем/повреждённом чанке и отмену клиентского контекста до
или после фиксации намерения.

Реальный Transmission после описанной координированной остановки
клиента и аварийного завершения FUSE **прошёл четыре последовательных
прогона**, сохранив побайтовое соответствие итоговых файлов. Это
не означает, что любое одновременное отключение питания во время
незавершённого POST можно безопасно возобновить автоматически —
неподтверждённые операции по-прежнему требуют сверки.
