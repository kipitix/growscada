# 66, часть 1: список токенов проекта и операции клиента
Status: ready-for-agent
Priority: 1
Parent: 66_ui_devices_environments_tokens
Part: 1/3

Спецификация — `todo/backlog/66_ui_devices_environments_tokens.md`, решение 2. Сервер и клиент без UI: страницы частей 2 и 3 ходят через эти операции, их же переиспользует задача 67.

## Маршрут списка токенов

- Контракт `contract/api/v0`: новый `GetDeviceTokensResponse` с полем `tokens []DeviceTokenMetadataResponse`; `DeviceTokenMetadataResponse` (`device_id`, `fingerprint`, `issued_at`) используется без изменений. `SchemaVersion()` API поднимается с 0.49 до 0.50, затем `make schemas` (ADR 0005, правило 4 `AGENTS.md`).
- `devicetoken.Repository` получает `ListByProject` по ID проекта. Реализация в `internal/server/infrastructure/postgres/runtime`: `SELECT device_id, project_id, fingerprint, issued_at FROM runtime.device_tokens WHERE project_id = $1 ORDER BY issued_at, device_id`. Миграции нет: колонка `project_id` есть с миграции `20261103000000_device_tokens_project.sql`.
- `runtimeapp.DeviceTokenService` получает `ListTokens` по ID проекта. Это чтение без проверки Device в черновике: токен Device, которого там нет, входит в список.
- `DeviceTokensHandlers.GetDeviceTokens` обслуживает `GET /projects/{project_id}/device-tokens`: 200 `{tokens: [...]}`, у проекта без токенов `{"tokens":[]}`, никогда `null`; на сервере без Runtime-узла — 404, как остальные маршруты токенов. Маршрут не указывает Version, не публикует события и не пишет в outbox: токен — не содержимое (ADR 0004, ADR 0011).
- Маршрут входит в `routes()`. В этой же ветке обновляются `docs/architecture/interface.md` (абзац про Devices, Environments и токены) и `CHANGELOG.md`.

## Bruno

- Новый запрос `tests/api/bruno_collections/growscada_server/get_device_tokens.yml`: `GET …/projects/{{PROJECT_ID}}/device-tokens`. `seq` — ближайший свободный номер между `delete_device_by_id.yml` (116) и `get_device_token_orphan.yml` (118). В этой точке Device `{{DEVICE_ID}}` уже удалён из черновика, а его токен остался, поэтому список содержит осиротевший токен.
- Утверждения: статус 200, заголовок `GrowSCADA-Schema-Version`, `tokens` — массив, в нём есть запись с `device_id` равным `{{DEVICE_ID}}`, у каждой записи есть `fingerprint` и `issued_at`, поля с секретом в ответе нет.
- Статическая проверка `TestBrunoCollection` (в `make test`) требует, чтобы у маршрута был запрос, а запрос попадал в маршрут `routes()`.

## Клиент `internal/apiclient`

- `ProjectClient.ListDeviceTokens(ctx) ([]apiv0.DeviceTokenMetadataResponse, error)`.
- Недостающие операции, которые нужны частям 2 и 3 и задаче 67. `ListDevices` и `ListEnvironments` уже есть; имена — по стилю клиента:
  - Device: `GetDevice`, `CreateDevice`, `UpdateDevice`, `DeleteDevice` (Version в `?version=`);
  - Environment: `GetEnvironment`, `CreateEnvironment`, `UpdateEnvironment`, `DeleteEnvironment` (Version в `?version=`);
  - пара (Environment, Device): `ListEnvironmentDevices`, `PutEnvironmentDevice`, `DeleteEnvironmentDevice` (Version в `?version=`);
  - токены: `GetDeviceToken`, `IssueDeviceToken`, `RotateDeviceToken`, `RevokeDeviceToken`.
- Клиент работает на типах `contract/api/v0` и не импортирует `internal/server/domain/` — как весь `apiclient`.

## Тесты

- Репозиторий (testcontainers, как соседние тесты `postgres/runtime`): список отдаёт только токены своего проекта и включает токен Device, которого нет в черновике; у проекта без токенов — пустой список.
- REST через `servertest`: 200 и форма ответа; 404 на сервере без Runtime-узла.
- Схемы: `make schemas` и тесты контракта подтверждают API 0.50.
- Клиент: у каждого нового метода — метод, путь и тело запроса, как в `client_test.go`.

## Проверка

- `make build`, `make test`, `make bruno_test` (правила 3 и 9 `AGENTS.md`).

## Вне объёма

- UI — части 2 и 3.
- События токенов: их нет и не появляется.
- Хвосты задачи 70: кэш токенов, срок его жизни, очистка проекта, SSE «спящего» токена.

## Связанное

- Родитель: `todo/backlog/66_ui_devices_environments_tokens.md`.
- ADR 0004 (поправка от 2026-11-01: один токен на Device), ADR 0011 (токены — Runtime-узла), ADR 0005 (SchemaVersion).
- `internal/server/interface/restapi/device_tokens.go`, `internal/server/application/runtime/device_token_service.go`, `internal/server/infrastructure/postgres/runtime/device_token_repository_postgres.go`.
- Задача 67 — переиспользует операции клиента.
