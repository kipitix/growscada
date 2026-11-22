# Переименование на месте одним полем в Project

Status: needs-triage
Priority: 3

Рефакторинг из ревью ветки `101_ui_refinement` (Standards, «поводы для
обсуждения»). Три одинаковых редактора имени сводятся к одному; поведение
каждого экрана сохраняется.

## Что не так

Один и тот же inline-редактор — поле, `OnInput`, `OnBlur` с записью, `Enter` с
записью, `Esc` с отменой, набор стилей и `data-*` — написан трижды:

- имя сцены в списке: `internal/server/interface/ui/project/render_scene.go:88-128`,
  состояние `editingSceneID`/`editingSceneName`;
- имя тега в строке: `internal/server/interface/ui/project/tags_render.go:112-148`,
  состояние `editingTagID`/`editingTagName`;
- имя сцены на странице Details: `internal/server/interface/ui/project/render_scene_pages.go:232-270`,
  состояние `detailNameEditing`/`detailNameValue` (с галочкой и крестиком).

## Что сделать

- Один тип состояния (`renameField{id, value, editing}` или подобный) и один
  рендер поля rename с параметрами: подпись/placeholder, стиль (строка или
  заголовок Details), показывать ли галочку и крестик, scope событий.
- Один набор обработчиков: `OnInput`, `OnBlur` → commit, `Enter` → commit,
  `Esc` → cancel; неизменённое и пустое имя ничего не шлют.
- Сохранить `AutoFocus`, `data-scene-name-input`, `data-tag-name-input`,
  `data-scene-detail-name`, `OnMouseDown`/`PreventDefault` там, где он уже есть,
  и scope, привязанный к строке.

## Что не меняется

- запросы (`PATCH`/`PUT`), версии Draft и тексты подтверждений;
- поведение из спек 101/102: двойной клик или карандаш открывают поле, blur и
  `Enter` пишут, `Esc` и крестик возвращают, пустое имя не отправляется;
- вид строк и Details.

## Приёмка

- `make build`, `make test` зелёные.
- Существующие тесты переименования сцены и тега проходят без правок разметки;
  добавлен тест общего поля на commit/blur/`Esc`/неизменённое имя.

## Comments

- 2026-11-22: выделено из ревью `101_ui_refinement`; идёт после 107, потому что
  трогает те же файлы `ui/project`.
