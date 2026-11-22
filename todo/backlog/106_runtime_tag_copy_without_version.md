# Убрать собственную версию Tag из копии на Runtime

Status: needs-triage
Priority: 3

Остаток старой модели «у тега своя версия»: копия Tag на Runtime носит поле
`Version`, хотя ADR 0016 и `GLOSSARY.md` говорят, что версия есть только у
Draft, а его сущности своей не имеют. Комментарий у `appdto.Tag.Version` уже
исправлен (коммит `cc0ff55`), но сам артефакт остался и течёт в контракт.

## Что не так

- `tagstate.Definition.Version version.Version[tag.Tag]`
  (`internal/server/domain/tagstate/tag_state.go:38`) — типизированная версия
  тега в копии Runtime; противоречит ADR 0016 и `GLOSSARY.md` («its entities
  carry no Version of their own»).
- Колонка `runtime.tags.version` создана public-миграцией
  `20261026000000_engineering_and_runtime_schemas.sql:36` и пережила разделение
  схем. Deploy пишет в неё `0`
  (`infrastructure/postgres/runtime/deployment_repository_postgres.go:628-635`),
  `UpsertDefinitions` пишет `def.Version`
  (`infrastructure/postgres/runtime/tag_state_repository_postgres.go:231-238`),
  но в продакшене `UpsertDefinitions` никто не вызывает — только тесты.
- `runtimeapp.TagState.Version` (`application/runtime/tag_state_service.go:54`)
  заполняется из копии (`:222`) и попадает в `newTagStateResponse`
  (`interface/restapi/dto_mapping.go:60-74`), а через него — в событие
  `tag_updated` (`interface/restapi/api_event.go:94`). Событие несёт `version: 0`,
  хотя контракт обещает версию Draft (`contract/api/v0/tag.go:22`); `GET /tags`
  версию Draft подставляет приложение (`appdto.NewTag`), поэтому одно и то же
  поле значит в двух ответах разное.
- Тест `interface/restapi/api_event_internal_test.go:48,64` фиксирует `Version: 7`
  у `tag_updated` — значение, которого в продакшене не бывает.

## Что сделать

- Убрать `Version` из `tagstate.Definition`, `runtimeapp.TagState` и
  `NewTagState`; перестать выбирать и писать `runtime.tags.version`
  (`selectTagStateColumns`, оба `INSERT INTO runtime.tags`).
- Миграция в runtime-цепочке: `ALTER TABLE runtime.tags DROP COLUMN version`
  (public-миграцию не править — она применена).
- Решить, что публикует `tag_updated` и `GET /tag-states`:
  - отдельный DTO события/состояния без `version` (контракт `api/v0`, MINOR,
    `make schemas`), или
  - `version: 0` как «Runtime не знает версию Draft», зафиксированное в
    контракте и ADR (сейчас это неявно и противоречит комментарию контракта).
  Решение требует гриллинга: Runtime-узлу версия Draft недоступна по ADR 0011,
  а `TagResponse.Version` уже обещан клиентам.
- Обновить тесты: `runtime`-репозиторий, `api_event_internal_test.go`,
  `dto_mapping`; если меняется тело `tag_updated` — Bruno (`patch_tag_value`,
  `patch_tag_value_as_device`).
- Документы: ADR 0011 (что несёт копия Runtime), CHANGELOG; `GLOSSARY.md` уже
  верен.

## Приёмка

- `make build`, `make test`, `make bruno_test` проходят.
- В домене, runtime-схеме и DTO нет собственной версии Tag; `tag_updated` и
  `GET /tag-states` описаны контрактом и ADR однозначно.
- Версия Draft в `GET /tags` не изменилась.

## Comments

- 2026-11-22: выделено из п.9 ревью ветки `101_ui_refinement`. Комментарий
  `appdto.Tag.Version` исправлен отдельно; здесь — оставшийся артефакт
  «версии тега» в копии Runtime и вопрос, что публиковать в `tag_updated`.
