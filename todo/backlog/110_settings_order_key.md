# Один ключ порядка на сервере

Status: needs-triage
Priority: 3

Рефакторинг из ревью ветки `101_ui_refinement` (Standards, «поводы для
обсуждения»). Механика персонального порядка сводится к одному ключу; маршруты,
контракты и поведение остаются прежними.

## Что не так

Пять порядков — библиотек, проектов, WidgetTypes библиотеки, сцен проекта и
тегов проекта — завели по паре методов на каждом слое:

- `internal/server/application/settings_application_service.go:42-190` —
  `LibraryOrder`/`SetLibraryOrder`, `ProjectOrder`/`SetProjectOrder`,
  `WidgetTypeOrder`/`SetWidgetTypeOrder`, `SceneOrder`/`SetSceneOrder`,
  `TagOrder`/`SetTagOrder`;
- `internal/server/domain/settings/repository.go:20-79` — десять методов
  `Find…Order`/`Save…Order`;
- `internal/server/infrastructure/postgres/repositories/user_settings_repository_postgres.go:45-178`
  — пять `…OrderKey` и десять обёрток;
- `user_settings_codec.go:20-137` — пять пар encode/decode;
- `internal/server/interface/restapi/settings.go:1-227` — десять обработчиков;
  `restapi/dto_mapping.go` — пять функций ответа;
- `internal/apiclient/client.go` — пять пар методов.

Ключ (`library_order`, `project_order`, `widget_type_order:<id>`,
`scene_order:<id>`, `tag_order:<id>`) и его payload уже фактически являются
параметром; различаются только имя ключа, поле JSON и пара методов.

## Что сделать

- Ввести один ключ порядка в домене (`settings.Key`: имя и то, что нужно
  репозиторию) и одну пару операций репозитория
  `Find(ctx, owner, org, key)` / `Save(ctx, s, key)`; кодек payload остаётся в
  инфраструктуре и выбирается по ключу — домен не получает JSON.
- В `SettingsService` оставить публичные методы тонкими обёртками над общим
  `order`/`setOrder` (обработчики REST не переписывать) либо свести их к одному
  методу с ключом, если это не тянет за собой контракт.
- Сохранить отдельную строку, payload и Version на каждый ключ; ключ с ID
  (`widget_type_order:<library>`, `scene_order:<project>`,
  `tag_order:<project>`) остаётся частью имени, а не общим полем.

## Что не меняется

- HTTP-маршруты, тела, `*_ids` в JSON, `apiv0`-типы и `apiclient`-методы;
- поведение ADR 0024: `nil` — 400, `[]` — валидный пустой порядок, stale
  Version — 409, неизвестные ID терпятся;
- `SchemaVersion` контрактов и `schemas/` (контракт не меняется).

## Приёмка

- `make build`, `make test`, `make bruno_test` зелёные.
- В `settings.Repository` и Postgres-репозитории не осталось пяти пар
  `Find…Order`/`Save…Order`; поведение подтверждено прежними тестами
  `user_settings_repository_postgres_test.go`, тестами сервиса и REST.

## Comments

- 2026-11-22: выделено из ревью `101_ui_refinement`; не зависит от UI-задач
  107–109 и может идти параллельно.
