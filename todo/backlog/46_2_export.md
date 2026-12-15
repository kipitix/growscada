# Экспорт PlaybackFile
Status: ready-for-agent
Priority: 3
Blocked by: 46_1, 47
Parent: 46_playbackfile
Part: 2/4

Серверная сторона выгрузки. Спецификация — `46_playbackfile.md` (разделы «Файл» и «Экспорт», amendment 2026-12-14).

- Сервис в `internal/server/application/runtime` (Runtime node, Engineering не импортируется): `Export(ctx, projectID, from, to)`, где `to` пустой — «сейчас».
- В начале запроса фиксируется `end_seq` (последняя позиция Journal Project'а) и `end_activity_seq` (последняя последовательность Activity), затем ZIP пишется потоком в `http.ResponseWriter`; без транзакции на весь экспорт.
- Стартовое состояние: `CheckpointRepository.Nearest(projectID, from)`; если он раньше `from`, Journal дочитывается до последней записи строго до `from` (не дальше `CheckpointEveryEntries` от ближайшего Checkpoint'а) и синтезируется Checkpoint с этим `seq`; иначе — пустое состояние с `seq` 0. В файл идут записи `(start_seq, end_seq]` с временем ≤ `to`.
- Документы: `DeploymentService.FindDeployment` для стартового Deployment и каждого `deployment`-entry периода; дедупликация по номеру; `projectv0.ProjectFile` пишется в `deployments/<n>.json` как есть. Документы, на которые ссылаются Activity периода или `activity.state`, добавляются в `deployments[]` наравне с Journal.
- **Activity.** `activity.state` на `from` синтезируется по Activity с `timestamp < from` после последней границы `deployment` (тот же read model, что `ActivityStateAt`, с теми же капами); `activities.jsonl` получает записи с `from ≤ timestamp ≤ to` и `start_activity_seq < seq ≤ end_activity_seq` в порядке `seq`; `start_activity_seq` — последняя Activity до `from` (0, если нет). Live Presence в файл не пишется.
- Манифест — `recordv0.PlaybackFile`: `project{id,name}`, `period`, синтезированный Checkpoint, `activity{start_seq,end_seq,state}`, номера документов, `created_at`, `generator: "growscada"`. Имя Project'а Runtime не хранит: его читает handler в interface у Engineering-сервиса Project'ов и передаёт в `Export` строкой — границу ролей это не нарушает (interface роль-нейтрален).
- Маршрут `GET /api/v0/projects/{project_id}/playback-file?from=&to=` в interface: 200 `application/zip` + `Content-Disposition: attachment; filename="playback-<project>-<from>-<to>.gscplayback"` (имя санитизировано); `from` обязателен, `from ≥ to` или `from` в будущем — 400 `invalid_period`; неизвестный/удалённый Project — 404; пустой период — валидный файл.
- Тесты: unit-тесты синтеза Checkpoint'а (записи до `from` учитываются, после — нет), синтеза `activity.state` (Activity до `from` после границы Deployment, live Presence не попадает), состава архива (`activities.jsonl`, границы `seq`), дедупликации документов, границ и ошибок; `restapi`-тест распаковывает ответ и проверяет манифест/журнал/activity/документы. Bruno: запрос на маршрут с проверкой статуса, `Content-Type`, `Content-Disposition` и непустого тела.
- `docs/architecture/interface.md` — маршрут экспорта, формат файла и activity-часть.
