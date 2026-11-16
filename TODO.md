# Backlog v1.0 — Torrent Storage и общая интеграция

Аудит: 16.11.2026, исходная проверенная контрольная точка `0d644fb`
(после v125). v124 из задания — предыдущий этап; v125 уже подтвердил
штатную native FUSE замену и cold RO чтение обеих версий. Это номера
экспериментов, **не версии продукта**. Проект остаётся experimental pre-v1.
Действующих TODO/backlog-файлов в tracked source до этого аудита не найдено;
исторический IMPLEMENTATION_PLAN сохраняется и не становится новым backlog.

Приоритеты и ID из задания сохранены: **5 P0, 5 P1, 2 P2**.
Составные задачи не закрываются по одному успешному подэтапу.

## Правила доказательств

- `IMPLEMENTED`: возможность существует в указанном исходнике.
- `OFFLINE_TESTED`: конкретный тест прошёл; mock не считается облаком.
- `LIVE_TESTED`: конкретный ограниченный сценарий прошёл на реальном API.
- `PRODUCTION_ACCEPTED`: выполнен весь DoD задачи и эксплуатационная приёмка.
  Сейчас ни одна из 12 составных задач этого уровня не достигла.
- `TODO`, `IN_PROGRESS`, `BLOCKED`, `DONE` — состояние работы, отдельное
  от уровня доказательств. `partial` в таблице не означает общий PASS.
- Старые отчёты — исторические доказательства строго своего сценария.
  Новые изменения требуют новых регрессий и соответствующей live-проверки.

## Что уже работает и чего не хватает

Доказаны: произвольные блочные записи/sparse/truncate, ограниченный stage,
повторное чтение, отдельные реальные FUSE/Transmission сценарии, SIGKILL
клиента с recheck/resume 8 МиБ, независимая публикация >33 МиБ, batch из
двух финалов, JWT renewal через существующий Windows SSO и mTLS watcher.
SDK и основной rclone RO backend работоспособны; opt-in native Update
с backup прошёл CLI и штатный FUSE путь. Это не означает общей RW готовности.

P0 blockers: нет автоматического полного completion pipeline; нет нового
real-provider цикла с GC и final-only cold remount; soft-delete **не
освобождает квоту**; selective permanent purge не принят; live ChunkFS
ограничен 100 000 000 байт/файл и 1 000 000 000 байт ledger; нет приёмки
гигабайтных/длительных нагрузок на целевом VPS.

Реализовано, но не принято полностью: GC/RecoverGC, streaming finalizer,
resource budgets, browser bootstrap/MFA fallback, selective trash purge,
systemd/CI/packaging. Не реализованы: автоматическая очередь completion,
проверенная работа с открытыми клиентом файлами при публикации, полный
цикл нескольких крупных торрентов. Необходимые детали ниже по ID.

Следующая доступная задача без участия пользователя: **P0-02** — проверка
completion по исходному `.torrent`, durable queue и обработчик в процессе
владельца namespace. P0-01 зависит от неё. Обычные недеструктивные small
live-тесты разрешены в уникальных sandbox. Новое задание отдельно требует
согласовать реальные удаления и расширение live-лимитов; эти gates не
считаются разрешёнными прежним общим RW-согласием.

## Сводная таблица

| ID | Задача | Приоритет | Статус | Offline | Live | Blocker | Evidence |
|---|---|---|---|---|---|---|---|
| P0-01 | Полный Torrent Storage lifecycle | P0 | TODO | partial | partial | P0-02/03/04/05 | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-01) |
| P0-02 | Автоматическая проверка и финализация | P0 | TODO | manual batch | manual batch | отсутствует completion queue | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-02) |
| P0-03 | GC, owned purge и квота | P0 | BLOCKED | GC/purge mocks | soft-delete only | destructive approval; real selective purge | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-03) |
| P0-04 | Файлы существенно >100 МБ | P0 | TODO | bounded stream | >33 МиБ | staged live approval; caps | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-04) |
| P0-05 | Ресурсы 2 CPU / 2 ГиБ / 40 ГБ | P0 | TODO | partial | bounded fixtures | scale/fairness/ENOSPC soak | [детали](docs/TODO_TORRENT_PIPELINE.md#p0-05) |
| P1-01 | Аварии и согласование неизвестных исходов | P1 | TODO | partial | v113–116 partial | active HTTP / dual crash | [детали](docs/TODO_TORRENT_PIPELINE.md#p1-01) |
| P1-02 | Безопасная замена с backup | P1 | TODO | partial | CLI + healthy FUSE | no explicit recovery yet | [детали](docs/TODO_RELEASE.md#p1-02) |
| P1-03 | Авторизация и службы | P1 | TODO | partial | existing Windows SSO | fresh/MFA/expiry/real NAT | [детали](docs/TODO_RELEASE.md#p1-03) |
| P1-04 | Endurance и несколько торрентов | P1 | TODO | two clients | two finals | concurrent live soak | [детали](docs/TODO_TORRENT_PIPELINE.md#p1-04) |
| P1-05 | Воспроизводимый релиз | P1 | TODO | partial | not deployed | A/B gates; module URL | [детали](docs/TODO_RELEASE.md#p1-05) |
| P2-01 | Наблюдаемость | P2 | TODO | partial | limited counters | pipeline/GC statuses | [детали](docs/TODO_RELEASE.md#p2-01) |
| P2-02 | Руководство Ubuntu/Transmission | P2 | TODO | templates | no user install | accepted pipeline | [детали](docs/TODO_RELEASE.md#p2-02) |

## Принятые основы: не создавать заново

| Уже существующая основа | Код / тест | Доказательство и предел |
|---|---|---|
| SDK list/download/observed mutations, durable quarantine | [SDK](pkg/sberdisk), [receipt test](pkg/sberdisk/sandbox_receipt_crash_live_test.go) | [v115](docs/RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md); потерян успешный receipt, не mid-body recovery |
| WriteAt/sparse/truncate/dirty restart | [Volume](pkg/chunkfs/volume_io.go), [тесты](pkg/chunkfs/volume_test.go) | [v113](docs/RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md); quiescent dirty kill |
| Stock Transmission → реальный FUSE → recheck/resume | [тест](integrations/chunkfuse/backend_transmission_crash_live_test.go) | [v116](docs/RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md); 8 МиБ, без hard kill FUSE/GC |
| Bounded spool/parallel final и batch | [finalizer](pkg/chunkfs/finalize.go), [batch](integrations/chunkfuse/finalize_batch.go) | [v114](docs/RW_V114_REAL_LARGE_PARALLEL_FINAL.md), [v121](docs/RW_V121_BATCH_PUBLICATION.md); ручные size/SHA, sources retained |
| Shared budgets и 2 stock клиента offline | [namespace](integrations/chunkfuse/namespace.go), [test](integrations/chunkfuse/backend_two_torrents_sdk_integration_test.go) | [v110](docs/RW_V110_MOUNT_NETWORK_ADMISSION.md); mock не заменяет live endurance |
| Agent/401 renewal/watcher без remount | [auth](internal/auth), [watch](cmd/sberdisk/watch.go) | [v117](docs/RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md), [v119](docs/RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md), [v120](docs/RW_V120_SERVER_AUTHORITY_RENEWAL.md); не expired SSO/NAT |
| SDK retained-backup replacement / rclone Update | [SDK](pkg/sberdisk/sandbox_replace.go), [backend](integrations/rclone/backendrw/backendrw.go) | [v123](docs/RW_V123_CLIENT_MANAGED_REPLACEMENT.md), [v124](docs/RW_V124_RCLONE_UPDATE.md), [v125](docs/RW_V125_FUSE_UPDATE.md); неатомарно, recovery не принят |

## Независимые release gates

**A — Torrent Storage v1:** реальный single/multifile Transmission →
произвольные записи/чтение → restart/resume → автоматическая независимая
проверка completion → verified ordinary finals → безопасный owned GC →
cold remount без временных объектов в пользовательской директории.
Подтверждены >100 МБ, bounded SSD/RAM, аварии; квота реально освобождается
либо невозможность адресного purge явно ограничивает продукт, не скрывается.
Сейчас **не принят**: P0-01..05, P1-01/04.

**B — общая production readiness:** воспроизводимые host/plugin/CLI,
CI/test/race/vet/gofmt и RO регрессия; штатные bootstrap/renew/recovery,
реальный outbound-only overlay, защищённые операции, актуальная эксплуатация,
длительная параллельная приёмка и release archive без secrets.
Сейчас **не принят**: P1-02..05, P2-01/02.

Общую v1.0 нельзя выпускать, пока A не принят. Выведение ограничения из
scope требует явного решения пользователя; backlog не переопределяет цель.

## Журнал актуализации

- 16.11.2026: создан полный backlog по текущему коду, а не по устаревшим
  отрицаниям старых отчётов. Новый P1 recovery draft сохранён локально в
  ignored dist и не включён в реализацию: сначала P0 по новому заданию.
  Никакие облачные удаления или увеличенные live-тесты в ходе аудита не выполнялись.
