# Индикатор несохранённых изменений в списках Project и Library
Status: ready-for-agent
Priority: 1

После задачи 63 list-ответы Project и Library стали дешёвыми, но picker перестал
показывать, у каких сущностей есть несохранённые изменения. В деталях выбранной
сущности индикатор через `DraftStateResponse` остался, а в списке исчез. Для
Library ранее также показывались серые точки `saved`/`never saved`; нужное
поведение такое же, как у Project: точка есть только при `Unsaved changes`.

## Что сделать

- Вернуть `has_unsaved_changes` в `ProjectListResponse` и `LibraryListResponse`.
- Добавить batch-чтение Draft для всех Projects/Libraries списка одной
  операцией `draft.Repository`; отсутствующий Draft означает `false`.
- Вычислять флаг через доменный `Draft.HasUnsavedChanges()`, не дублировать
  доменную семантику SQL-запросом и не возвращать N+1.
- В `projectSource.List` и `librarySource.List` мапить только `true` в
  существующий `Item.State = "Unsaved changes"` / `StateKind = "unsaved"`.
  Сохранённые и никогда не сохранявшиеся сущности не получают точки.
- Обновлять статус строк после content write, Save, Undo, Redo и связанных
  серверных событий; detail UI и `DraftStateResponse` не должны регрессировать.
- Поднять API `SchemaVersion` с `0.48` до `0.49`, выполнить `make schemas`,
  обновить Bruno и контрактные тесты.

## Приёмка

- Чистый Project и Library в picker не имеют `data-picker-dot`.
- Несохранённый Project и Library имеют `data-picker-dot="unsaved"`.
- После content write, Save, Undo, Redo и соответствующего события список
  показывает актуальный статус.
- Чтение списка использует одну batch-операцию Draft без N+1.
- Detail UI и `DraftStateResponse` продолжают показывать корректный статус.
- Проходят `make build`, `make test`, `make bruno_test` и браузерная проверка
  PWA.

## Связь

- Регрессия после `63_ui_library_event_reloads`; задачу 63 не переоткрывать.
