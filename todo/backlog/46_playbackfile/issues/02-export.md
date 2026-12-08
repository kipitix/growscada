# Экспорт PlaybackFile

Type: task
Blocked by: 01

Серверная сторона выгрузки. Спецификация — `../spec.md` (разделы «Файл» и «Экспорт»).

- Сервис в `internal/server/application/runtime` (Runtime node, Engineering не импортируется): `Export(ctx, projectID, from, to)`, где `to` пустой — «сейчас».
- В начале запроса фиксируется `end_seq` (последняя позиция Journal Project'а), затем ZIP пишется потоком в `http.ResponseWriter`; без транзакции на весь экспорт.
- Стартовое состояние: `CheckpointRepository.Nearest(projectID, from)`; если он раньше `from`, Journal дочитывается до последней записи строго до `from` (не дальше `CheckpointEveryEntries` от ближайшего Checkpoint'а) и синтезируется Checkpoint с этим `seq`; иначе — пустое состояние с `seq` 0. В файл идут записи `(start_seq, end_seq]` с временем ≤ `to`.
- Документы: `DeploymentService.FindDeployment` для стартового Deployment и каждого `deployment`-entry периода; дедупликация по номеру; `projectv0.ProjectFile` пишется в `deployments/<n>.json` как есть.
- Манифест — `recordv0.PlaybackFile`: `project{id,name}`, `period`, синтезированный Checkpoint, номера документов, `created_at`, `generator: "growscada"`. Имя Project'а Runtime не хранит: его читает handler в interface у Engineering-сервиса Project'ов и передаёт в `Export` строкой — границу ролей это не нарушает (interface роль-нейтрален).
- Маршрут `GET /api/v0/projects/{project_id}/playback-file?from=&to=` в interface: 200 `application/zip` + `Content-Disposition: attachment; filename="playback-<project>-<from>-<to>.gscplayback"` (имя санитизировано); `from` обязателен, `from ≥ to` или `from` в будущем — 400 `invalid_period`; неизвестный/удалённый Project — 404; пустой период — валидный файл.
- Тесты: unit-тесты синтеза Checkpoint'а (записи до `from` учитываются, после — нет), состава архива, дедупликации документов, границ и ошибок; `restapi`-тест распаковывает ответ и проверяет манифест/журнал/документы. Bruno: запрос на маршрут с проверкой статуса, `Content-Type`, `Content-Disposition` и непустого тела.
- `docs/architecture/interface.md` — маршрут экспорта и формат файла.
