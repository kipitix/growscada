# Действия пользователей и подсветка объектов: правила на сервере, вживую и в History
Status: ready-for-agent
Priority: 3

Слой D.

- **Правила подсветки живут на сервере**, а не в клиенте: какой объект подсвечивается, при каком действии пользователя, кому и как показывать. Клиент не решает сам, что и когда подсвечивать.
- **Действия пользователей видны всем вживую**: остальные клиенты видят, что коллега наводит, выбирает или открывает объект, в том же виде, в каком это определено правилами сервера.
- **Те же действия воспроизводятся в History** для работавшей Deployment, с её сохранённым состоянием: историю действий видят все, а не только автор.
- Важен не сам факт наведения мыши, а согласованные серверные правила и их трансляция: записывать стоит то, что правила сочли значимым (объект, действие, пользователь, время), а не каждый `mousemove` — частоту и слияние движений определяют правила ниже.
- Связано с задачей 49: у действия есть автор (пользователь); пока агрегата User нет, автор — строка, как у saved state.

## Спецификация (дизайн-сессия 2026-12-14)

Решения приняты в гриллинге (один вопрос за ход, правило 7; аудит против DDD пройден, правило 8). Архитектурное решение — `docs/adr/0030-activity-is-a-record-beside-the-journal.md`, с amendment 2026-12-14: Presence едет в живом потоке Journal, а не в отдельном SSE. Задача 47 вливается первой; задача 46 (PlaybackFile) после неё получает activity-часть (ADR 0029, amendment; `todo/backlog/46_playbackfile/spec.md`).

### Термины

- **Activity** — неизменяемая запись одного действия человека на работающей Deployment: `hover_enter`/`hover_leave`, `select`/`deselect`, `open_scene`; с автором, временем, позицией Journal и целью (Scene, Widget). Это операционная запись рядом с Journal, а не изменение состояния.
- **Presence** — живое, эфемерное состояние: кто в проекте наведён, что выбрал и какую Scene открыл. Одна запись на presence-сессию; её держит Runtime node и рассылает клиентам Operation этого Project по живому потоку. Это не контент, не запись и не восстанавливается после рестарта.
- **Presence session** — непрозрачный идентификатор одного подключения к живому потоку Project, открытому с `presence=1`, который выдаёт Runtime node. По нему сервер группирует и чистит живое Presence; в Activity он не пишется. Это соединение, не User; к записям Draft оно не применяется (ADR 0022).
- **Живой поток** — SSE Project'а в Runtime node: `GET /api/v0/projects/{id}/journal/events?from=<seq>`; записи Journal идут по позициям, а если соединение попросило `presence=1` — ещё и именованные presence-сообщения. Это транспорт, а не запись: History открывает его без presence.

### Действия v1

- В v1 входят три вида: **наведение** (`hover_enter`/`hover_leave`), **выбор Widget** (`select`/`deselect`) и **открытие Scene** (`open_scene`). Цель — Scene или Widget; Tag целью не бывает.
- **Hover шлётся только при смене объекта**: клиент отправляет `hover_enter`, когда указатель входит в другой Widget/Scene, и `hover_leave`, когда уходит; `mousemove` внутри одного объекта не шлётся. Сервер пишет и транслирует каждый переход сразу, без dwell-порога.
- **Не входят в v1**: изменение фильтра, панорама/зум, нажатия кнопок Widget'ов как отдельные действия. Нажатие внутри Widget может одновременно выбрать его, но отдельного типа «нажал кнопку» нет.
- **Длительность**: live — пока сессия жива и действие не сменено. History — `hover` до `hover_leave`/смены объекта, `select` до `deselect`/следующего `select`, `open_scene` до следующего `open_scene`; в History потерянный конец (обрыв, старый клиент) ограничен капом: hover 10 с, select/scene 5 мин. Новый `hover_enter`/`select`/`open_scene` неявно закрывает прежнее состояние и в live, и при воспроизведении.

### Запись

- **Журнал переходов**, отдельная строка на действие: `recordv0.Activity` с полями `seq` (общая последовательность активности), `at_position` (позиция Journal на момент действия), `timestamp` (RFC 3339), `project_id`, `actor` (строка), `action`, `scene_id`, `widget_id?`.
- Сессия в Activity **не сохраняется**: в History остаётся автор, а не соединение. Две вкладки одного автора в History — один автор; live-присутствие различает их по `session_id` и показывает стек имён.
- Автор — непустая строка из страницы `Misc · User name`; пустая отклоняется 400, UI просит задать имя и до этого не открывает presence. После задачи 49/50 автор станет ссылкой на User отдельным MINOR-полем; строковый `actor` остаётся для старых записей.
- **Никакого Journal-входа**: Journal остаётся записью изменений операционного состояния (ADR 0019); Activity — отдельная таблица `runtime.activities` и отдельная последовательность, не агрегат, без Version, DraftChange и outbox.
- **Граница Deployment**: состояние Presence и активное состояние в History начинаются заново после последней `deployment`-записи Journal. Activity до неё не переживает смену Deployment; live-сервер чистит присутствие и шлёт `reset`.

### Хранение и retention

- Миграция в `runtime`: `runtime.activities(seq BIGSERIAL PK, project_id UUID NOT NULL ... ON DELETE CASCADE, at_position BIGINT NOT NULL, timestamp TIMESTAMPTZ NOT NULL, actor TEXT NOT NULL, action TEXT NOT NULL, scene_id UUID NOT NULL, widget_id UUID NULL)`, индексы под `(project_id, at_position, seq)` и `(project_id, timestamp, seq)`. Только `runtime.*` и `public.projects` в SQL (ADR 0011).
- Жизненный цикл — как у Journal: строки живут с Project, удаляются вместе с ним, PlaybackFile архивирует периоды; отдельного TTL/trimming в v1 нет. Будущая retention-задача применит политику к обоим.

### Live Presence и серверные правила

- **Presence едет в живом потоке Project, а не в отдельном SSE.** Operation открывает `GET /api/v0/projects/{id}/journal/events?from=<seq>&presence=1`. Записи Journal идут как раньше: безымянные сообщения с `id: <seq>`. Presence-сообщения — именованные (`session`, `snapshot`, `activity`, `reset`, `session_end`) и **без `id`**, поэтому не сдвигают `Last-Event-ID` и не мешают resume по позиции. History открывает тот же поток без `presence=1` и presence-сообщений не получает. На подключении с presence сервер создаёт сессию; после начального catch-up журнала отдаёт `session` с `session_id`, затем `snapshot` — текущие активные подсветки всех сессий проекта; дальше идут `activity`, `reset` и `session_end`. Переподключение даёт новый `session` и свежий `snapshot`, без воспроизведения пропущенных presence-событий. `text/event-stream`, `: connected`, heartbeat; ошибка presence не рвёт журнальный поток.
- **Сервер — единственный источник подсветки**: действие рассылается всем сессиям проекта, включая отправителя; клиент не рисует своё наведение/выбор сам, а применяет события. Правила не дублируются на клиенте. Отправитель получает своё событие после commit.
- Сервер держит по сессии `author`, `scene_id`, `hover`, `selection` и правила состояний:
  - `hover_enter` заменяет прежний hover (явный `hover_leave` для прежнего не пишется);
  - `select` заменяет прежний выбор;
  - `open_scene` меняет Scene и чистит hover и selection;
  - `hover_leave`/`deselect` чистят только совпадающую текущую цель; несовпавшая цель — no-op;
  - повторный `hover_enter`/`select`/`open_scene` на ту же цель — no-op, без записи.
- **Проверка действия**: сессия жива и принадлежит проекту; автор непустой; у проекта есть Deployment; `scene_id` существует в Deployment на позиции действия; `widget_id` принадлежит этой Scene; для hover/select Scene действия совпадает с текущей Scene сессии. Устаревшая цель после Deploy — 409 и resync.
- **Смена Deployment**: composition root подписывает `deployment_created` на `ActivityService.Reset(projectID)`; сервер чистит live-присутствие всех сессий проекта и шлёт `reset` тем же живым потоком. Записи Activity в History остаются, но read model начинает состояние заново с границы Deployment. `deployment`-запись Journal и `reset` могут прийти в любом порядке: клиент применяет `reset` идемпотентно, а устаревшая цель даёт 409 `stale_target` или лечится свежим `snapshot` при переподключении; запись и History от порядка не зависят.
- **Пока живой поток с presence открыт, TTL нет**; disconnect или закрытие потока чистит сессию и рассылает `session_end` остальным. Медленный клиент отключается, как в `eventHub`; heartbeat-комментарий держит соединение и обнаруживает обрыв. Поток, открытый без presence, сессии не создаёт.
- Несколько сессий на одном объекте хранятся отдельно; клиент показывает до трёх имён и «+N» (см. History/UI). Один автор в двух вкладках — два live-состояния, но в стеке имя одно со счётчиком; в History — один автор.
- Operation открывает живой поток с `presence=1` только для выбранного Project и только при наличии Deployment; History открывает тот же поток без presence, а запись читает.
- **Закрытие потока — конец presence.** Operation закрывает поток при скрытии режима или вкладки; на возврате делает `Resync` (`GET …/operation`) и открывает поток с presence заново. Значения Tag, пока Operation скрыт, не обновляются — это осознанная цена одного соединения вместо трёх на вкладку. History свой поток не закрывает, но presence не запрашивает.

### API и контракты

- `contract/record/v0` **0.7 → 0.8** (MINOR): `Activity`, `ActivityAction` (`hover_enter`, `hover_leave`, `select`, `deselect`, `open_scene`), `ActivityState` (позиция Journal + активные авторы: Scene, hover, selection) и `ActivityTarget`; `TestSchemaIsCommitted` получает корень `Activity`/`ActivityState`; `make schemas` пишет `schemas/record/0.8.json`.
- `contract/api/v0` **0.50 → 0.51** (MINOR): параметр `presence` живого потока, пути, DTO и ошибки activity; `make schemas` пишет `schemas/api/0.51.json`.
- Маршруты (все под Project, Runtime node; ответы несут `GrowSCADA-Schema-Version`):
  - `GET /api/v0/projects/{id}/journal/events?from=<seq>&presence=1` — существующий живой поток Journal (task 42); с `presence=1` он же несёт presence: журнальные записи — безымянные с `id: <seq>`, presence — именованные без `id`; без параметра — прежний журнальный поток; значение, отличное от `1`, — 400 `invalid_input`; Project не live — 404 до открытия, как сейчас.
  - `POST /api/v0/projects/{id}/activity` — тело `{session_id, author, action, scene_id, widget_id?}`; 201 `recordv0.Activity` для записанного действия, 204 для no-op; 400 `invalid_input`, 404 `project_not_found`, 409 `presence_session_expired`/`project_not_deployed`/`stale_target`.
  - `GET …/activity?at=<journal_position>` — 200 `recordv0.ActivityState`; `at` клампится к текущей позиции, отрицательный — 400.
  - `GET …/activity?from=<RFC3339>&to=<RFC3339>&limit=<n>` — 200 `{activities: [recordv0.Activity]}`; `from` обязателен, `to` по умолчанию сейчас, `limit` 100/1000; `from ≥ to` или будущий `from` — 400 `invalid_period`; `at` и `from`/`to` взаимоисключающи.
- `apiclient`: `ReportActivity`, `ActivityStateAt`, `ActivityPage`; `JournalEventsURL(from, presence bool)`; `ParsePresenceEvent` для именованных сообщений; `ParseEntry` не меняется; типы — из `apiv0`/`recordv0`.
- Bruno: `POST` (успех проверяется Go-тестом с живой сессией; Bruno проверяет отказ по неживой сессии и покрывает маршрут), `GET at`, `GET from/to`; маршрут живого потока уже покрыт `get_journal_events` (manual), к нему добавляется вариант с `presence=1`, проверяющий именованные события и отсутствие `id` у них; отдельного `activity/events` нет; `requestBodies` получает тело `POST`.

### History

- **Наложение на сцену**: канвас воспроизводит hover/select для текущей Scene на позиции курсора; hover — тонкая обводка, select — заметная; у одного объекта до трёх подписей авторов и «+N»; подписи гаснут по leave. Цвет автора стабилен (производный от имени).
- **Две ленты**: переключатель `Both` / `Journal` / `Actions` в правой панели. `Both` — общая хронология Journal и Activity с фильтрами по типу, автору, Scene; `Journal` — сегодняшняя лента; `Actions` — только Activity. Фильтр по автору/типу/Scene действует на загруженное окно; клик по строке перематывает.
- **Scene-табы**: бейдж с числом/именами тех, кто открыл Scene на позиции курсора; клик по `open_scene` в ленте может переключить Scene зрителя на записанную (если она есть в Deployment на этой позиции).
- **Чтение**: при перемотке History берёт `GET …/activity?at=<position>` (активное состояние на позицию); ленту — страницей по видимому временному окну `GET …/activity?from=&to=`. Внутри загруженного окна клиент может применять Activity локально; серверный `at` — источник при переходе за окно.
- History живого Project не запрашивает presence: его живой поток открыт без `presence=1`; на живом краю History перечитывает Activity по уведомлениям Journal-позиции и коротким опросом (2 с), потому что Activity не пишет Journal-позицию; страница до now применяется локально, `at` — для перемотки в прошлое. Кап длительности (hover 10 с, select/scene 5 мин) применяется к записям без явного конца.
- **Touch (Operation и History)**: hover недоступен; tap выбирает Widget/открывает Scene; на узком экране стек показывает счётчик, имена — в раскрытии.

### PlaybackFile (задача 46)

- Задача 46 после 47 добавляет в архив `activities.jsonl` (по `recordv0.Activity` на строку) и манифест `activity{start_seq, end_seq, state}`; `state` — `recordv0.ActivityState` на `from`, синтезированный по Activity до `from` после границы Deployment, с теми же капами (hover 10 с, select/scene 5 мин).
- `record/v0` 0.8 → 0.9 и `api/v0` 0.51 → 0.52 — бампы задачи 46; 47 остаётся на 0.8/0.51. 46 blocked by 47; её тикеты обновлены.
- Экспорт: фиксирует `end_activity_seq` в начале запроса, пишет Activity с `from ≤ timestamp ≤ to`, state на `from`. Импорт: строгая валидация `activities.jsonl`, `seq` строго растёт, `timestamp` в периоде, цели существуют в Deployment на `at_position`; read-маршрут `…/playback-files/{id}/activity?at=&from=&to=&limit=`.
- History playback-источника использует те же наложение и ленту; live-SSE у файла нет.

### Слои и роли

- Всё новое — Runtime node: `application/runtime.ActivityService` (правила, state machine, in-memory presence), `internal/server/infrastructure/postgres/runtime` (таблица, кодек, вставка/страницы/state); presence встраивается в существующий `JournalHandlers` (interface, роль-нейтральный `restapi`); новых пакетов нет, файлы лежат в существующих `application/runtime` и `postgres/runtime`, `roles_test.go` остаётся зелёным.
- Engineering node не импортируется; `RuntimeNode`-порт не расширяется; SQL нового кода называет только `runtime.*` и `public.projects`.
- Activity — не агрегат: нет Version, DraftChange, outbox, политики; вставка одной строки, live-состояние в памяти. Проверка цели читает Deployment и Journal, не пишет их.
- Реализация обновляет `docs/architecture/application.md` (ActivityService, read model, in-memory presence), `docs/architecture/interface.md` (живой поток Journal с presence, маршруты activity, Operation/History UI) и `CHANGELOG.md`; ADR 0019/0029/0030 (с amendment 2026-12-14) и `GLOSSARY.md` обновлены.
- Тесты: unit-тесты state machine (enter/leave/select/deselect/open, no-op, капы, граница Deployment), валидации сессии/автора/цели, кодека и read model; серверный тест живого потока с presence: журнальные записи с `id`, presence-события без `id`, `Last-Event-ID` не сбивается, `session`/`snapshot`/`activity`/`reset`/`session_end`, поток без presence сессии не создаёт; UI-тесты Operation/History; Bruno.

### UI-механика

- Widget'ы Operation/History — sandboxed iframe. В iframe добавляется bridge: `mouseenter`/`mouseleave`/`click` на документе шлют `{type:"presence", action, widget_id}` в родителя; `mousemove` не шлётся. Родитель (`widgetFrame`/`livescene.View`) маппит это в Activity и рисует обводку/подписи слоем с `pointer-events:none`, не блокируя кнопки Widget'а.
- Клиент разбирает живой поток по имени события: `onmessage` — записи Journal (как сейчас), `addEventListener` на `session`/`snapshot`/`activity`/`reset`/`session_end` — presence; History на именованные события не подписывается.
- Operation при подключении и смене Scene шлёт `open_scene`; после `reset`/reconnect заново сообщает текущую Scene, hover и selection. History bridge не включает и действий не шлёт.
- Presence только пока Operation показан и вкладка видима: скрытие режима/вкладки закрывает живой поток (сессия кончается), возврат делает `Resync` и открывает поток с presence заново; так коллеги не видят ушедшего.
- Пустое имя: UI показывает ссылку на `Misc · User name` и не открывает поток с presence до установки имени. Ошибка presence не блокирует Operation: журнальный поток продолжает нести значения Tag, Presence скрывается. Ошибка журнального потока — это disconnected Operation, переподключение с backoff.

## Приёмка

- Activity пишется в `runtime.activities` на каждое значимое действие; Journal, Checkpoints и Draft не меняются; Operation получает presence, History — запись; удаление Project удаляет Activity.
- Live: две вкладки Operation видят hover/select/open_scene друг друга (включая собственные события), стек имён и Scene-бейджи; каждая вкладка держит два SSE (Bar и живой поток Project); disconnect/Deploy/повторное подключение дают корректный snapshot/reset; пустое имя не открывает presence.
- History: наложение и обе ленты работают на живом Project и на PlaybackFile (после 46); фильтры, перемотка, Scene-бейджи и `open_scene`-переход; капы длительности; presence не запрашивает, журнальный поток без `presence=1`.
- Контракты: `record/v0` 0.8 и `api/v0` 0.51, `make schemas`, схемы закоммичены; Bruno покрывает маршруты (SSE — `manual`), `requestBodies` не сломан.
- `roles_test` зелёный; `make build`, `make test`, `make bruno_test` и ручной проход в браузере (Operation + History, desktop/mobile) проходят.

## Связанное

- Задача 46 — PlaybackFile; blocked by 47, получает activity-часть (`activities.jsonl`, состояние на `from`, read-маршрут, History playback).
- Задачи 43/44/45 — Player, Checkpoints и History; не меняются, кроме нового источника Activity.
- Задачи 49/50 — User и права; автор пока строка, будущая ссылка на User — отдельный MINOR.
- ADR 0019 (Journal не получает Activity; presence едет в его живом потоке), ADR 0029 (PlaybackFile с Activity), ADR 0030 с amendment 2026-12-14 (Activity рядом с Journal; Presence — в живом потоке Project), `GLOSSARY.md`.

## Comments

- 2026-11-15: сверено с кодом: реализации нет. Уточнено по ответу заказчика: задача не про запись каждого наведения, а про серверные правила подсветки и про то, что действия пользователей видны всем — вживую и в History. Поэтому источник и формат записи — открытый вопрос, статус `needs-info`.
- 2026-12-14: дизайн-сессия проведена. Ключевые решения: Activity — отдельная запись рядом с Journal, не Journal-вход; live Presence — stateful, серверная presence-сессия, отдельный SSE со snapshot; действия hover/select/open_scene, hover только вход/выход без mousemove; сервер — единственный источник; серверный read model `at` + страницы; History с наложением и двумя лентами; PlaybackFile 46 получает activity-часть; 47 вливается первой (record/v0 0.8, api/v0 0.51), 46 — после (0.9/0.52). Аудит DDD пройден: Activity не агрегат, Journal чист, Runtime node, Engineering не импортируется, контракты MINOR. Задача готова к `/kx_code`.
- 2026-12-14 (правка до реализации): отдельный `GET …/activity/events` убран; Presence едет в живом потоке Project — `GET …/journal/events?from=<seq>&presence=1`, журнальные записи безымянные с `id: <seq>`, presence-сообщения именованные без `id` (ADR 0030 amendment, ADR 0019 amendment). Причина — бюджет соединений: три SSE на вкладку Operation и две вкладки упираются в шесть HTTP/1.1 соединений на origin API, `POST …/activity` и остальной REST встают в очередь; журнальный поток уже имеет нужные lifetime/reconnect/position semantics, а команды (53) не добавят четвёртое соединение. Запись Activity, read model, History и PlaybackFile не меняются; Operation закрывает поток при скрытии режима/вкладки и на возврате делает `Resync`; History открывает поток без presence. `api/v0` остаётся 0.51.
