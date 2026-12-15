# Issue tracker: todo/ markdown

Задачи и спецификации этого репозитория лежат markdown-файлами в `todo/`.

## Conventions

- Открытые задачи: `todo/backlog/NN_snake_case_slug.md`; выполненные переносятся (`git mv`) в `todo/done/` с тем же именем.
- `NN` — сквозной номер: следующий = максимальный номер в `backlog/` и `done/` + 1.
- Файл начинается с заголовка `# <Название по-русски>`, затем тело — список требований (bullet list). Язык — русский.
- Triage-состояние — строка `Status: <label>` сразу под заголовком (см. `triage-labels.md`). Отсутствие строки = `needs-triage`.
- Приоритет — строка `Priority: <число>` рядом со `Status:`: `1` — взять в работу первым, `2` — следующим, отсутствие = `3`. Приоритет важнее сквозного номера: `Priority: 1` берётся раньше любого файла с меньшим номером, но с приоритетом 2/3. Внутри одного приоритета порядок — по номеру и по `Blocked by`. Текущая очередь P1 — `todo/PRIORITY.md`. Порядок считает `.opencode/scripts/next_task.sh`: таблица `## P1` из `todo/PRIORITY.md`, затем остальной backlog по `Priority:` и номеру; `wontfix` пропускается.
- Отложенная задача — строка `Deferred: <дата> — <причина>` рядом со `Status:`: `Status` остаётся честным (например, `ready-for-human`), но очередь задачу пропускает, пока строку не уберут. Снятие строки возвращает задачу в порядок.
- Большая задача, разбитая на части после гриллинга: все файлы — плоские в `todo/backlog/`, без каталогов `NN_slug/` и `issues/`. Родитель — `todo/backlog/NN_slug.md` со строкой `Parts: NN_1_…, NN_2_…`; части — соседние `todo/backlog/NN_1_….md`, `NN_2_….md` со строками `Parent: NN_slug`, `Part: k/m`, `Status:`, `Priority:`, `Blocked by:`, а у последней части ещё и `Closes parent: yes`.
- Комментарии и история обсуждения дописываются в конец файла под `## Comments`.
- Связанные задачи ссылаются друг на друга по номеру (`задача 13`).

## When a skill says "publish to the issue tracker"

Создать новый файл в `todo/backlog/` по правилам выше.

## When a skill says "fetch the relevant ticket"

Прочитать файл по пути или номеру (`todo/backlog/NN_*` либо `todo/done/NN_*`). Спецификация ветки обычно — задача, чей slug совпадает с именем ветки.

## Wayfinding operations

- **Map**: плоский файл `todo/backlog/NN_<effort>.md`.
- **Child ticket**: плоский файл `todo/backlog/NN_<effort>_<slug>.md`, строки `Type:` (`research`/`prototype`/`grilling`/`task`) и `Status:` (`claimed`/`resolved`).
- **Blocking**: строка `Blocked by: NN, NN`; тикет разблокирован, когда все перечисленные `resolved`.
- **Frontier**: открытые, незаблокированные, не занятые тикеты; первый по номеру.
- **Claim**: `Status: claimed` и сохранить до начала работы.
- **Resolve**: ответ под `## Answer`, `Status: resolved`, краткая ссылка в Decisions-so-far в `map.md`.
