# Описание у WidgetType

Status: ready-for-agent
Priority: 1

У Library и Project описание есть (`internal/server/domain/description`), у WidgetType — нет. Оно нужно странице подробностей (задача 95) и строке списка (задача 93), чтобы по списку типов было видно, что это за виджет, не открывая его.

## Требования

- **Домен** (`internal/server/domain/library`): описание — часть определения WidgetType вместе с именем, шаблоном, скриптом, языком и размером. Новое значение `WidgetTypeDescription` в пакете `library` (рядом с `widget_type_name.go`): текст обрезается по краям, не длиннее 500 символов (как `description.MaxLength`), пустой допустим — «описания нет», а не ошибка. `domain/description` не переиспользуется: его документация говорит, что описание Project/Library никогда не входит в контент, а описание WidgetType входит.
- **Виджет — это контент Draft**: в отличие от описания Library/Project (атрибут агрегата, в ProjectFile не попадает), описание WidgetType входит в сохранённые состояния, в копии WidgetType (`WidgetTypeCopy`), в ProjectFile и в развёрнутую конфигурацию. Значит, оно проходит через `CreateWidgetType`/`Update`/`ReconstituteWidgetType`, снапшот Draft (`draft.WidgetTypeState`), репозиторий и все копии — не как отдельный атрибут в стороне.
- **Контракты**: `contract/api/v0` — `WidgetTypeResponse`, `CreateWidgetTypeRequest`, `UpdateWidgetTypeRequest`, `WidgetTypeCopyResponse` (поле `description`, `omitempty`); `contract/project/v0` — `WidgetType` в ProjectFile. Оба контракта меняются: поднять MINOR у каждого (`SchemaVersion`), выполнить `make schemas`. Поле необязательное: старый ProjectFile без него читается как пустое описание, старый читатель новое поле игнорирует.
- **Хранение**: миграция в цепочке `engineering` (там живёт таблица `engineering.widget_types`) — `description TEXT NOT NULL DEFAULT ''`; порядок цепочек `public` → `engineering` → `runtime` не нарушается. Сохранённые состояния и документы развёртываний лежат JSONB-документами контрактов (`saved_states.content`, документы Deployment), поэтому поле появляется в них само вместе с контрактом; документы, записанные раньше, читаются как пустое описание.
- **Приложение и REST**: `appdto.WidgetType`/`WidgetTypeCopy`, маппинг в `restapi/dto_mapping.go`, проверка длины на входе (400 `invalid_input` с внятным `detail`, как у Library), отдача в `GET`, `POST` и `PATCH`-ответах.
- **UI**: поле описания живёт на странице подробностей (задача 95), а не в старом шестиколоночном редакторе; пустое описание показывается тихо («No description»), как у страниц выбора Library/Project.
- **Bruno**: тела создания и обновления WidgetType в `tests/api/bruno_collections/growscada_server/` получают поле и проверку в ответе; статическая проверка `make test` остаётся зелёной.
- **growctl и манифесты** WidgetType не описывают — правок там нет; если при работе выяснится обратное, дописать в задачу.

## Приёмка

- Создание, обновление и чтение WidgetType несут описание; пустое и слишком длинное (501 символ) проверены тестами домена и API.
- Описание переживает Save → Load сохранённого состояния, Deploy и выгрузку/открытие ProjectFile.
- Скомпилированные схемы `schemas/api/0.<N>.json` и `schemas/project/0.<M>.json` закоммичены, `make schemas` не находит расхождений.
- `make build`, `make test` и `make bruno_test` проходят.

## Связанное

- Задача 93 — список WidgetType показывает описание.
- Задача 95 — страница подробностей редактирует его.
- ADR 0005 (версии контрактов), ADR 0016 (контент Draft), ADR 0011 (Engineering-узел владеет WidgetType).
