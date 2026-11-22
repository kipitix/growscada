# Один порядок списков в UI Project

Status: needs-triage
Priority: 3

Рефакторинг из ревью ветки `101_ui_refinement` (Standards, «поводы для
обсуждения»). Поведение не меняется: это одна механика на четыре списка вместо
четырёх копий.

## Что не так

Одна и та же последовательность — «взять сохранённый порядок, слить с серверным,
перетащить, оптимистично записать, откатить при отказе, поставить touch и
клавиши» — написана четыре раза:

- Scenes: `internal/server/interface/ui/project/scene_order.go:37-236`
  (`shownScenes`, `loadSceneOrder`, `moveScene`, `stepSceneSelection`,
  `onScenesKey`), поля в `project.go:411-417`;
- Tags: `internal/server/interface/ui/project/tags_order.go:36-236`,
  поля в `project.go:276-282`;
- Libraries на странице импорта: `project/library_imports.go:128-320`,
  поля в `project.go:175-184`;
- WidgetTypes библиотеки: `internal/server/interface/ui/library/types.go:199-260`,
  поля в `library/library.go:50`.

Плюс в трёх местах лежит недостижимая ветка «сервер без настройки»
(`sceneOrderUnavailable`, `tagOrderUnavailable`, `libraryOrderUnavailable`,
`typeOrderUnavailable`): UI и сервер собираются из одного бинарника.

## Что сделать

- Вынести механику в один помощник (например `ui/orderlist` поверх
  `ui/draglist`): загрузка с `seq`-защитой, слияние сохранённых ID с серверным
  списком, `Moved`, оптимистичная запись и откат, `InstallPointer`, клавиши
  `Alt+↑/↓`, `Enter`.
- Один тип состояния вместо четырёх наборов полей:
  `order`, `seq`, `unavailable`, `saving`, `dragFrom`, `releaseTouch`.
- Список отдаёт только своё: как прочитать порядок, как записать, как получить
  ID строк, префикс/root для `draglist` и `data-*` атрибуты.
- Убрать `*OrderUnavailable` и ветку «API старше» вместе с копиями.
- Сохранить `library_order` общим для страницы выбора и страницы импорта
  (ADR 0024).

## Что не меняется

- HTTP-маршруты, тела, версии настроек и `409` на stale Version;
- поведение ADR 0024: сохранённые ID первыми, новые в конец, неизвестные ID
  игнорируются, запись — весь порядок сразу;
- разметка и `data-*` атрибуты, на которые опираются UI-тесты;
- touch-жест и клавиши на телефоне.

## Приёмка

- `make build`, `make test` зелёные.
- Тесты порядков (Scenes, Tags, Libraries, WidgetTypes) не переписаны под новую
  разметку, а проходят как есть; добавлен тест общего помощника.
- В `ui/project` и `ui/library` не осталось копий `load…Order`/`move…`.

## Comments

- 2026-11-22: выделено из ревью `101_ui_refinement`; поглощает отдельный пункт
  об `orderUnavailable` — он уходит вместе с копиями.
