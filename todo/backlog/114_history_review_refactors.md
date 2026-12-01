# Рефакторинги ревью задачи 45 (History)

Status: needs-triage
Priority: 3

Структурные замечания финального ревью задачи 45; поведение не меняют, перед разбиением нужно решить, где живёт общий код.

- **Рендер сцены.** `history.go` (`renderSceneTabs`, `renderScene`, `renderNotDeployed`, `resolveScene`) — почти дословная копия `operation/operation.go` (~75 строк), уже разошедшаяся: доступность и стили правятся дважды. Вынести общий рендер в `livescene` или helper.
- **Пролог загрузки.** `openCurrent` и `startAt` совпадают по 10 строкам (stop, generation, флаги, update, проверка поколения, readFailed); свести к одному `openWith`.
- **Тип записи.** `switch` по `EntryType` в трёх местах `journal.go` (сводка, иконка, цвет) плюс `timeline.go` — одна таблица «тип → иконка/цвет/сводка».
- **Размер и флаги.** `history.go` — 739 строк и ~50 полей; пять булевых флагов окна (`loading/loaded/loadingEarlier/loadingAll/allLoaded`) моделируют одно состояние.
- **Позиция-примитив.** `cursor/live/position int64` с `0` в роли «нет», `zoom` с `0` = «всё окно», `scrubValue` 0..1000 — небольшой тип позиции (GLOSSARY: «Journal position»).
- **Владение Source.** `History` держит и `player`, и свой `source`; жизненным циклом Source владеет Player.
- **Константы страниц.** `journalPageSize` и `replayPageSize` — оба 1000, но это независимые понятия.
- **SSE при шаге назад.** Каждая стрелка ← открывает живой EventSource дважды (`ReplaySource.openLive` → `p.open()`); функционально корректно, но это лишнее подключение с серверным catch-up.
- **Молчаливые no-op.** `home()` и `zoomAll()` теряются, если идёт страница от `stepBack`; кнопка ← при этом остаётся включённой.
- **Защита `entryTime`.** Нулевая метка первой записи растягивает шкалу от 0001 года — вход нарушает контракт записи, но защита неполная.
