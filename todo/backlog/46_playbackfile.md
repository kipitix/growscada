# PlaybackFile
Status: ready-for-agent
Priority: 3
Blocked by: 47
Parts: 46_1_record_contract, 46_2_export, 46_3_import_sessions, 46_4_history_ui

Слой D. Термин — `GLOSSARY.md` (PlaybackFile).

- Выгрузка за период: Deployments, действовавшие в период (с номерами `saved_state_number`), записи Journal и необходимые Checkpoints.
- Загрузка на сервер открывает файл в History как отдельный источник воспроизведения — только просмотр, без смешивания с собственным Journal и без влияния на Operation.
- Восстановление сервера после аварии — не задача этого файла (бэкап БД).

## Спецификация (дизайн-сессия 2026-12-08)

Решения ниже приняты в гриллинге (один вопрос за ход, правило 7; аудит против DDD пройден, правило 8). Архитектурное решение — `docs/adr/0029-playback-file-is-a-portable-archive.md`.

### Файл

- **Один Project на файл.** `project_id` и имя Project — в манифесте; History открывает файл как отдельную запись, живого Project для него не нужно. Совпадение `project_id` с локальным Project ничего не смешивает.
- **Контейнер — ZIP** с расширением `.gscplayback`, `Content-Type: application/zip`; файл самодостаточен и читается после удаления Project, его Deployments и журнала.
- **Состав архива:**
  - `manifest.json` — корневой документ `recordv0.PlaybackFile`: `schema_version`, `project{id,name}`, `period{from,to,start_seq,end_seq}`, вложенный стартовый `Checkpoint`, `activity{start_seq,end_seq,state}` (см. amendment 2026-12-14), `deployments[]` (номера лежащих рядом документов), `created_at`, `generator`.
  - `journal.jsonl` — по строке `recordv0.Entry` на запись, в порядке `seq`.
  - `activities.jsonl` — по строке `recordv0.Activity` на действие периода, в порядке `seq` (см. amendment 2026-12-14).
  - `deployments/<number>.json` — `projectv0.ProjectFile` каждого Deployment, на который ссылаются стартовый Checkpoint, записи периода или Activity; дедупликация по номеру.
- **Стартовое состояние синтезируется на `from`.** Экспорт дочитывает Journal от ближайшего Checkpoint ≤ `from` (не дальше `CheckpointEveryEntries` записей, ADR 0023), вычисляет состояние на момент `from` и пишет в манифест синтезированный Checkpoint с `seq` последней записи строго до `from` (или 0). В `journal.jsonl` попадают только записи после этого `seq` и не позже `to`. Скрытых записей до `from` в файле нет.
- **Конфигурация едет вместе с записью.** Запись Journal `deployment` по-прежнему адресует документ номером, а не несёт его (ADR 0019); самодостаточность даёт отдельный файл `deployments/<n>.json`, а не раздутая запись.
- **Не входят:** Draft и его Version, Labels, Organization, Device Tokens, Tag states вне Checkpoint'а, сохранённые состояния сверх `saved_state_number` в записях, live Presence. Всё это — не операционная запись или не контент (ADR 0016, ADR 0025). Activity периода входит: это часть операционного прошлого (ADR 0030).

### Экспорт

- Маршрут: `GET /api/v0/projects/{project_id}/playback-file?from=<RFC3339>&to=<RFC3339>`; `to` необязателен и по умолчанию равен моменту запроса.
- В начале запроса сервер фиксирует `end_seq` — последнюю позицию Journal Project'а, и `end_activity_seq` — последнюю последовательность Activity; дальше только потоковая запись ZIP. Журнал append-only, Activity append-only, Deployment'ы неизменяемы, поэтому одна транзакция на весь экспорт не нужна.
- **Activity периода.** `state` на `from` синтезируется по записям Activity с `timestamp < from` после последней границы `deployment`, с теми же капами (hover 10 с, select/scene 5 мин); `activities.jsonl` получает записи с `from ≤ timestamp ≤ to` и `start_activity_seq < seq ≤ end_activity_seq` в порядке `seq`; `start_activity_seq` — последняя Activity до `from` (0, если нет). Документы, на которые ссылаются Activity, входят в `deployments[]` наравне с Journal. Live Presence в файл не попадает.
- `from` обязателен; `from ≥ to` или `from` в будущем — 400 `invalid_period`; неизвестный или удалённый Project — 404. Пустой период — валидный файл: стартовый Checkpoint (или пустое состояние) и ни одной записи.
- Имя вложения: `playback-<project>-<from>-<to>.gscplayback`; не-ASCII и пробелы имени Project санитизируются.
- В UI — кнопка «Выгрузить PlaybackFile» в History: два поля «с … по …» (локальное время) и пресеты «час / 24 ч / 7 дней / видимый диапазон шкалы»; по умолчанию видимый диапазон, иначе последние 24 ч.

### Загрузка и временные сессии

- `POST /api/v0/playback-files` — сырое тело `application/zip` (как ProjectFile, без multipart), потоком в temp-каталог; `http.MaxBytesReader` на 256 МиБ сжатых и 1 ГиБ распакованных; превышение или битый поток — 400 problem.
- **Строгая валидация при загрузке**, по образцу `Open ProjectFile` (ADR 0018): same MAJOR, MINOR не новее серверного; строгий JSON (неизвестное поле — ошибка); ровно `manifest.json`, `journal.jsonl`, `activities.jsonl`, `deployments/<n>.json`; `seq` строго возрастает, `project_id` один и совпадает с манифестом, все названные документы на месте, записей вне `(start_seq, end_seq]` нет, Activity вне `(activity.start_seq, activity.end_seq]` и вне периода нет, её `at_position` в `[activity.state.position, end_seq]`, `activity.state.position` равен стартовой позиции Checkpoint'а, цели Activity и состояния существуют в Deployment на своём `at_position`; защита от zip-slip. Отказ — 400 `application/problem+json` с `file_issues`.
- Встроенные ProjectFile проверяются легко, в Runtime node: версия, `project_id`, уникальность ID, ссылки Tag → Device, нужные Player'у. Draft-эквивалентность и проверку библиотек (`application/project_file_validator`, Engineering) не применяем: копии WidgetTypes в документе самодостаточны, а библиотека могла быть удалена (ADR 0007).
- Сессия: temp-каталог на запуск сервера, метаданные в памяти; фиксированный TTL 24 ч от загрузки; явный `DELETE`; перезапуск очищает; список общий (аутентификации в системе пока нет); повторная загрузка того же файла — новая сессия; истёкшая или удалённая — 404.
- Маршруты чтения — зеркало проектных:
  - `GET /api/v0/playback-files` — список активных сессий (id, Project, период, `uploaded_at`, `expires_at`, число записей, Activity и документов);
  - `GET /api/v0/playback-files/{id}` — метаданные одной;
  - `DELETE /api/v0/playback-files/{id}` — закрыть;
  - `GET /api/v0/playback-files/{id}/operation?at=<seq>` — стартовое состояние и конфигурация;
  - `GET /api/v0/playback-files/{id}/journal?from=<seq>&limit=<n>` — страница записей;
  - `GET /api/v0/playback-files/{id}/activity?at=<seq>` — активное состояние Activity на позицию из файла;
  - `GET /api/v0/playback-files/{id}/activity?from=<RFC3339>&to=<RFC3339>&limit=<n>` — страница Activity периода из файла.
- `at` клампится к `[start_seq, end_seq]` (как `GetAt` за концом Journal); отрицательное значение — invalid input; страница Journal за концом — пустая; страница Activity вне периода — пустая; на стартовой позиции состояние берётся из `activity.state`.
- Сессия — не агрегат и не контент: Journal не пишется, outbox не участвует, Version не поднимается (ADR 0008, ADR 0011).

### History

- Загрузка — пункт «Открыть PlaybackFile…» в меню проектов History; после загрузки History сразу переходит на новую запись. Работает и когда локальных Project'ов нет.
- Загруженный файл — отдельная запись меню «Playback: <имя> · <период>»; у записи видны время загрузки и «удалится в …», × закрывает с подтверждением.
- Воспроизведение — тот же экран History и тот же Player, другой источник данных: шкала ограничена `[from, to]`, правый край подписан «конец файла», SSE и живой край отключены, курсор стартует на конце, лента Journal и перемотка работают как в живой History.
- **Activity.** Наложение на сцену, обе ленты (`Both`/`Journal`/`Actions`), фильтры, Scene-бейджи и клик по `open_scene` работают как в живой History, но источник — `activity` файла и `…/playback-files/{id}/activity`; live-SSE не открывается, капы длительности те же (hover 10 с, select/scene 5 мин).
- Если сессия истекла или удалена во время просмотра, первый ответ 404 возвращает History в меню с сообщением «Файл закрыт или истёк»; на живой Project не переключаем.
- Playback-источник не появляется в Operation и не влияет на неё; экспорт из playback-источника не предлагается.

### Роли и слои

- Всё новое — Runtime node: сервисы экспорта и сессий в `internal/server/application/runtime`, хранилище сессий в `internal/server/infrastructure/playback` (temp-файлы, новый пакет в списке runtime-роли `roles_test.go`), handlers — в interface (роль-нейтральный).
- Engineering node не импортируется и не читает runtime-схемы; `RuntimeNode`-порт не расширяется. SQL нового кода называет только `runtime.*`.

### Контракты и документация

- `contract/record/v0` **0.8 → 0.9** (MINOR): корневой `PlaybackFile` и его части, включая `activity{start_seq,end_seq,state}` (типы `Activity`/`ActivityState` уже в 0.8 из задачи 47); `make schemas`, корни схемы в `TestSchemaIsCommitted`.
- `contract/api/v0` **0.51 → 0.52** (MINOR): DTO сессии и ответов чтения, новые маршруты, включая `…/playback-files/{id}/activity`; `make schemas`.
- ADR 0029 и его amendment 2026-12-14, ADR 0030, `docs/architecture/interface.md`, `GLOSSARY.md` (PlaybackFile, Activity, «Playback source», «Open a PlaybackFile»), `CHANGELOG.md`, Bruno-коллекция.

### Тикеты

- `46_1_record_contract.md` — контракт `record/v0` 0.8 → 0.9 (PlaybackFile и activity-часть) и DTO `api/v0` 0.51 → 0.52, схемы.
- `46_2_export.md` — сервис экспорта Runtime node, activity state/records и маршрут выгрузки.
- `46_3_import_sessions.md` — загрузка, валидация `activities.jsonl`, сессии, маршруты чтения Journal и Activity.
- `46_4_history_ui.md` — диалог периода, меню PlaybackFile, воспроизведение в History с наложением и лентой Activity.

Все четыре тикета `Blocked by: 47`: 47 добавляет `Activity`/`ActivityState` в `record/v0` 0.8 и сервис/read model, на которые опирается архив.

### Мелкие решения по умолчанию

- Правый край шкалы — запрошенный `to`, даже если последняя запись раньше.
- TTL — константа 24 ч в коде, без настройки; id сессии — UUID.
- `growctl` в этой задаче не участвует.
- Поле `generator` манифеста — строка `growscada` (версии сборки сервер не публикует).

## Amendment 2026-12-14: Activity в архиве (задача 47)

Задача 47 вливается первой: она добавляет `recordv0.Activity`/`ActivityState` (record/v0 0.7 → 0.8) и activity-сервис/read model; эта задача затем поднимает record/v0 0.8 → 0.9 и api/v0 0.51 → 0.52. Все четыре тикета — `Blocked by: 47`.

- **Состав.** `activities.jsonl` — по `recordv0.Activity` на строку; манифест `activity{start_seq, end_seq, state}`, где `state` — `recordv0.ActivityState` на `from`. `deployments[]` включает документы, на которые ссылаются Activity, наравне с Journal.
- **Экспорт.** В начале запроса фиксируется `end_activity_seq`; `state` на `from` синтезируется по Activity с `timestamp < from` после последней границы `deployment` с теми же капами; в `activities.jsonl` идут записи `from ≤ timestamp ≤ to` с `start_seq < seq ≤ end_seq`; порядок — `seq`.
- **Валидация.** `activities.jsonl` — строгий JSON; `seq` строго растёт; `timestamp` в периоде; `activity.state.position` — стартовая позиция Checkpoint'а; цели состояния и каждой Activity существуют в Deployment на соответствующем `at_position`; лишних документов/полей нет; zip-slip защищён.
- **Чтение.** `GET /api/v0/playback-files/{id}/activity?at=<seq>` — состояние на позицию; `?from=<RFC3339>&to=<RFC3339>&limit=<n>` — страница Activity периода. `at` клампится к `[start_seq, end_seq]`; страница вне периода пуста; на стартовой позиции состояние берётся из `activity.state`.
- **History.** Playback-источник использует те же наложение, обе ленты, фильтры, Scene-бейджи и `open_scene`-переход, что и живая History; live-SSE нет; капы длительности — как в 47 (hover 10 с, select/scene 5 мин). Live Presence в файл не попадает и из файла не восстанавливается.
- **API.** `PlaybackFileInfo` получает счётчик `activities`; `api/v0` DTO/маршруты — в тикете 01/03; Bruno получает чтение Activity из фикстуры.

## Comments

- 2026-10-04: бывший тикет 11 задачи 36. Решения Q23–Q25: PlaybackFile (Deployments + Journal + Checkpoints за период) на сервере открывается только для просмотра в History.
- 2026-11-15: сверено с кодом. `contract/record/v0` описывает Journal и Checkpoint (MINOR 0.6, с `commit_number`), PlaybackFile пока только назван в комментарии пакета и `GLOSSARY.md` — формат не смоделирован.
- 2026-12-08: дизайн-сессия проведена, спецификация выше. Ключевые решения: самодостаточный ZIP с документами Deployments; синтезированный стартовый Checkpoint на `from`; временные сессии с TTL 24 ч; отдельный ресурс `/playback-files`; лёгкая валидация ProjectFile в Runtime node. Аудит по DDD (правило 8) пройден: сессии и файл — не агрегаты, Journal не пишется, граница Engineering/Runtime соблюдена. Задача разбита на четыре тикета.
- 2026-12-14: amendment после гриллинга задачи 47: в архив входит Activity — `activities.jsonl` и `activity{start_seq,end_seq,state}`; 47 вливается первой (record/v0 0.8, api/v0 0.51), эта задача — после (0.9/0.52). Все тикеты blocked by 47; Activity-часть добавлена в экспорт, импорт, чтение и History (ADR 0029 amendment, ADR 0030).
