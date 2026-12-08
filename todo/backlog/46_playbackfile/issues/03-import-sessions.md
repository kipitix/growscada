# Загрузка PlaybackFile, валидация и временные сессии

Type: task
Blocked by: 01

Серверная сторона импорта и чтения. Спецификация — `../spec.md` (раздел «Загрузка и временные сессии»).

- **Хранилище.** Пакет `internal/server/infrastructure/playback` (добавить в `runtimeRole` в `internal/server/roles_test.go`): per-run temp-каталог (`os.MkdirTemp`, удаляется при выходе), распакованные документы и `journal.jsonl`; метаданные и разрежённый индекс позиций — в памяти. Порт хранилища — в `application/runtime`.
- **Загрузка.** `POST /api/v0/playback-files`, сырое тело `application/zip`, `http.MaxBytesReader` на 256 МиБ; поток в temp; распаковка с пределом 1 ГиБ и защитой от zip-slip (только `manifest.json`, `journal.jsonl`, `deployments/<n>.json`).
- **Валидация** по образцу `Open ProjectFile` (ADR 0018): заголовок читается лениво для версии, затем строгий JSON; same MAJOR, MINOR не новее серверного; `project_id` один; `seq` строго возрастает; записи только в `(start_seq, end_seq]`; все `deployments[]` на месте, лишних документов нет; встроенный `ProjectFile` проверяется легко (версия, `project_id`, уникальность ID, ссылки Tag → Device) — без Draft-эквивалентности и проверки библиотек. Отказ — 400 `application/problem+json` с `file_issues` (путь + сообщение), все найденные проблемы, а не первая.
- **Сессии** в `application/runtime`: создать, список, метаданные, удалить; TTL 24 ч от загрузки (фиксированный), фоновая очистка, перезапуск очищает каталог; повторная загрузка — новая сессия; истёкшая/удалённая — 404.
- **Маршруты чтения** (handler'ы в interface, сервис — Runtime):
  - `GET /api/v0/playback-files` — активные сессии;
  - `GET /api/v0/playback-files/{id}` — метаданные;
  - `DELETE /api/v0/playback-files/{id}` — 204, повторный — 404;
  - `GET /api/v0/playback-files/{id}/operation?at=<seq>` — тот же ответ, что у `…/projects/{id}/operation`, но конфигурация из документов файла; `at` клампится к `[start_seq, end_seq]`, отрицательный — invalid input;
  - `GET /api/v0/playback-files/{id}/journal?from=<seq>&limit=<n>` — страница записей из `journal.jsonl`, за концом — пустая.
- Сессия ничего не пишет: ни Journal, ни агрегаты, ни outbox; Version не поднимается (ADR 0008, ADR 0011).
- **Тесты.** Unit: валидатор (все классы отказов, версии, порядок seq, отсутствующий документ, zip-slip), сессии/TTL/очистка, клампинг и страницы. `restapi`-тест: загрузка валидного архива, список/метаданные/удаление, чтение operation и journal. Bruno: фикстура `tests/api/fixtures/playback.gscplayback` — валидный файл с произвольным `project_id`, пустым Checkpoint'ом и пустым журналом; статической проверке `requestBodies` нужен способ принять binary-тело (не строгий JSON-декод) — добавить явное исключение, не ослабляя проверку остальных маршрутов.
- `docs/architecture/interface.md` — маршруты сессий, TTL и ошибки.
