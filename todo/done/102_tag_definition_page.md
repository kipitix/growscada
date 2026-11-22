# Страница тегов: описание, правка определения и личный порядок

Status: done
Priority: 1

Страница тегов переделана по образцу остальных списков: у тега появилось
описание, определение правится целиком (имя, описание, тип, поставщик), а
строки переставляются личным порядком. Задача закрывает и «Смену поставщика у
Tag'а» (`68_tag_supplier_change.md`).

## Решение

Принято 2026-11-22 (вопрос о полях задан один за ход, правило 7): правятся все
поля определения — имя, описание, тип, поставщик. Смена типа снимает в том же
изменении привязки портов, которые новый тип не принимает (ADR 0010); состояние
на Runtime при следующем Deploy начинается заново (ADR 0013).

- **Описание** — часть определения (`tag.TagDescription`, ≤500 символов), поэтому
  едет через Draft, сохранённое состояние, ProjectFile и Deployment и попадает в
  копию на Runtime (`runtime.tags.description`), а значит и в `tag_updated`.
- **Правка** — `PUT /projects/{id}/tags/{tag_id}` со всей формулировкой и версией
  Draft; новое событие `tag_definition_updated` (у `tag_updated` остаётся
  состояние).
- **Порядок** — личная настройка `tag_order:<project_id>` (ADR 0024), как
  `scene_order`: тот же `ui/draglist`, `Alt+↑/↓`, ручка строки.
- **Форма** — имя, описание, тип, поставщик; Value и Quality только для чтения;
  Delete в опасном блоке с подтверждением по имени. Поле пишется по
  blur/change/Enter, неизменившаяся форма ничего не шлёт.
- **Создание** — `+` в шапке списка; имя, описание, тип, поставщик.
- **REST-поля** — `CreateTagRequest`/`TagResponse` получили `description` и
  `supplier_device_id`; `apiclient.ProjectClient.UpdateTagDefinition` и
  `ListDevices`.

## Что сделано

- домен: `tag.TagDescription`, `Tag.Update`, `TagDefinitionUpdatedEvent`,
  `EventTypeTagDefinitionUpdated`, `scene.UnbindTagAfterTypeChange`;
- Draft: `TagState.Description`, `Snapshot.Tag`, `Session.UpdateTag`,
  `openTags`/`inverseEvents` публикуют `tag_definition_updated`;
- Postgres: миграции `engineering.tags.description` и
  `runtime.tags.description`, чтение/запись поля, копия в Deploy;
- приложение: `TagService.UpdateTag`, `appdto.UpdateTagInput`, описание и
  поставщик в создании, `parseTagDefinition`;
- REST: `PUT …/tags/{id}`, `GET`/`PUT …/settings/projects/{id}/tag-order`,
  маппинг события; контракты api/v0 0.47 и project/v0 0.6, `make schemas`;
- UI: список с ручкой, описанием и поставщиком, форма определения, правка имени
  на месте, личный порядок (загрузка, перенос, touch), загрузка устройств для
  выбора поставщика;
- Bruno: `put_tag.yml`, `get_tag_after_update.yml`, `get/put_tag_order*.yml`,
  `TAG_EDIT_ID` в окружении;
- тесты: домен, сцена, приложение, репозиторий настроек, REST, UI; документы
  (GLOSSARY, ADR 0011 и 0024, architecture/*, CHANGELOG).

## Comments

- 2026-11-22: закрывает пункты `68_tag_supplier_change.md` — мутация,
  `tag_definition_updated`, REST-поля поставщика, outbox/журнал/перезагрузка UI,
  Bruno.
