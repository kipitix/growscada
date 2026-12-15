# Загрузка PlaybackFile, валидация и временные сессии
Status: ready-for-agent
Priority: 3
Blocked by: 46_1, 47
Parent: 46_playbackfile
Part: 3/4

Серверная сторона импорта и чтения. Спецификация — `46_playbackfile.md` (раздел «Загрузка и временные сессии», amendment 2026-12-14).

- **Хранилище.** Пакет `internal/server/infrastructure/playback` (добавить в `runtimeRole` в `internal/server/roles_test.go`): per-run temp-каталог (`os.MkdirTemp`, удаляется при выходе), распакованные документы, `journal.jsonl` и `activities.jsonl`; метаданные и разрежённый индекс позиций — в памяти. Порт хранилища — в `application/runtime`.
- **Загрузка.** `POST /api/v0/playback-files`, сырое тело `application/zip`, `http.MaxBytesReader` на 256 МиБ; поток в temp; распаковка с пределом 1 ГиБ и защитой от zip-slip (только `manifest.json`, `journal.jsonl`, `activities.jsonl`, `deployments/<n>.json`).
- **Валидация** по образцу `Open ProjectFile` (ADR 0018): заголовок читается лениво для версии, затем строгий JSON; same MAJOR, MINOR не новее серверного; `project_id` один; `seq` строго возрастает; записи только в `(start_seq, end_seq]`; Activity — строго по `seq`, в `(activity.start_seq, activity.end_seq]`, `timestamp` в периоде, `at_position` в `[activity.state.position, end_seq]`, `activity.state.position` равен стартовой позиции Checkpoint'а, цели состояния и Activity существуют в Deployment на своём `at_position`; все `deployments[]` на месте, лишних документов нет; встроенный `ProjectFile` проверяется легко (версия, `project_id`, уникальность ID, ссылки Tag → Device) — без Draft-эквивалентности и проверки библиотек. Отказ — 400 `application/problem+json` с `file_issues` (путь + сообщение), все найденные проблемы, а не первая.
- **Сессии** в `application/runtime`: создать, список, метаданные, удалить; TTL 24 ч от загрузки (фиксированный), фоновая очистка, перезапуск очищает каталог; повторная загрузка — новая сессия; истёкшая/удалённая — 404.
- **Маршруты чтения** (handler'ы в interface, сервис — Runtime):
  - `GET /api/v0/playback-files` — активные сессии;
  - `GET /api/v0/playback-files/{id}` — метаданные;
  - `DELETE /api/v0/playback-files/{id}` — 204, повторный — 404;
  - `GET /api/v0/playback-files/{id}/operation?at=<seq>` — тот же ответ, что у `…/projects/{id}/operation`, но конфигурация из документов файла; `at` клампится к `[start_seq, end_seq]`, отрицательный — invalid input;
  - `GET /api/v0/playback-files/{id}/journal?from=<seq>&limit=<n>` — страница записей из `journal.jsonl`, за концом — пустая;
  - `GET /api/v0/playback-files/{id}/activity?at=<seq>` — активное состояние Activity на позицию из `activity.state` и `activities.jsonl`;
  - `GET /api/v0/playback-files/{id}/activity?from=<RFC3339>&to=<RFC3339>&limit=<n>` — страница Activity периода из `activities.jsonl`, вне периода — пустая.
- Сессия ничего не пишет: ни Journal, ни агрегаты, ни outbox; Version не поднимается (ADR 0008, ADR 0011).
- **Тесты.** Unit: валидатор (все классы отказов, версии, порядок seq, отсутствующий документ, zip-slip, activity seq/период/цели/state), сессии/TTL/очистка, клампинг и страницы Journal/Activity. `restapi`-тест: загрузка валидного архива, список/метаданные/удаление, чтение operation, journal и activity. Bruno: фикстура `tests/api/fixtures/playback.gscplayback` — валидный файл с произвольным `project_id`, пустым Checkpoint'ом, пустым журналом и пустой activity-частью; статической проверке `requestBodies` нужен способ принять binary-тело (не строгий JSON-декод) — добавить явное исключение, не ослабляя проверку остальных маршрутов.
- `docs/architecture/interface.md` — маршруты сессий, TTL, ошибки и activity-чтение.
