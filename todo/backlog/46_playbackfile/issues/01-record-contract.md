# Контракт PlaybackFile: record/v0 0.8 и api/v0 0.51

Type: task

Контракты и типы, без серверного поведения. Спецификация — `../spec.md`, ADR — `docs/adr/0029-playback-file-is-a-portable-archive.md`.

- **`contract/record/v0` 0.7 → 0.8 (MINOR).** Корневой `PlaybackFile` (встраивает `Header`):
  - `project{id,name}`;
  - `period{from,to,start_seq,end_seq}` (`from`/`to` — RFC 3339, `start_seq`/`end_seq` — позиции Journal);
  - вложенный стартовый `Checkpoint` (не указатель: для Project'а без Deployment — пустой Checkpoint с `seq` 0);
  - `deployments[]` — номера документов, лежащих в `deployments/<n>.json`;
  - `created_at` (RFC 3339), `generator` (строка).
- Форма архива документируется в комментарии пакета: `manifest.json`, `journal.jsonl` (`Entry` по строке), `deployments/<number>.json` (`projectv0.ProjectFile`).
- `TestSchemaIsCommitted` корнями схемы `record` проверяет `PlaybackFile` наравне с `Entry` и `Checkpoint`; `make schemas` пишет `schemas/record/0.8.json`, старые версии остаются замороженными.
- **`contract/api/v0` 0.50 → 0.51 (MINOR).** Новые DTO и пути:
  - `PlaybackFileInfo` — `id`, `project{id,name}`, `period{from,to,start_seq,end_seq}`, `uploaded_at`, `expires_at`, `entries`, `deployments`;
  - `GetPlaybackFilesResponse{playback_files}` и ответ загрузки (тот же `PlaybackFileInfo`);
  - константы путей: `/playback-files`, `/playback-files/{id}`, `/playback-files/{id}/operation`, `/playback-files/{id}/journal`, `/projects/{id}/playback-file`;
  - ошибки `invalid_period` и `playback_file_not_found` (400 и 404), по образцу существующих problem-кодов.
- Маршруты и handlers в этом тикете не добавляются (их заводят `02` и `03`), Bruno не меняется.
- `make build` и `make test` зелёные; версии контрактов и схемы согласованы.
