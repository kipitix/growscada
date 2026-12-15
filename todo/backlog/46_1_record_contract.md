# Контракт PlaybackFile: record/v0 0.8→0.9 и api/v0 0.51→0.52
Status: ready-for-agent
Priority: 3
Blocked by: 47
Parent: 46_playbackfile
Part: 1/4

Контракты и типы, без серверного поведения. Спецификация — `46_playbackfile.md` (включая amendment 2026-12-14), ADR — `docs/adr/0029-playback-file-is-a-portable-archive.md` и `docs/adr/0030-activity-is-a-record-beside-the-journal.md`.

- **`contract/record/v0` 0.8 → 0.9 (MINOR).** Корневой `PlaybackFile` (встраивает `Header`):
  - `project{id,name}`;
  - `period{from,to,start_seq,end_seq}` (`from`/`to` — RFC 3339, `start_seq`/`end_seq` — позиции Journal);
  - вложенный стартовый `Checkpoint` (не указатель: для Project'а без Deployment — пустой Checkpoint с `seq` 0);
  - `activity{start_seq,end_seq,state}` — границы последовательности Activity и `recordv0.ActivityState` на `from`;
  - `deployments[]` — номера документов, лежащих в `deployments/<n>.json`;
  - `created_at` (RFC 3339), `generator` (строка).
- `Activity`, `ActivityState` и `ActivityTarget` уже приходят из задачи 47 (record/v0 0.8); здесь только `PlaybackFile` и его activity-часть.
- Форма архива документируется в комментарии пакета: `manifest.json`, `journal.jsonl` (`Entry` по строке), `activities.jsonl` (`Activity` по строке), `deployments/<number>.json` (`projectv0.ProjectFile`).
- `TestSchemaIsCommitted` корнями схемы `record` проверяет `PlaybackFile` наравне с `Entry`/`Checkpoint`/`Activity`; `make schemas` пишет `schemas/record/0.9.json`, старые версии остаются замороженными.
- **`contract/api/v0` 0.51 → 0.52 (MINOR).** Новые DTO и пути:
  - `PlaybackFileInfo` — `id`, `project{id,name}`, `period{from,to,start_seq,end_seq}`, `activity{start_seq,end_seq}`, `uploaded_at`, `expires_at`, `entries`, `activities`, `deployments`;
  - `GetPlaybackFilesResponse{playback_files}` и ответ загрузки (тот же `PlaybackFileInfo`);
  - константы путей: `/playback-files`, `/playback-files/{id}`, `/playback-files/{id}/operation`, `/playback-files/{id}/journal`, `/playback-files/{id}/activity`, `/projects/{id}/playback-file`;
  - ошибки `invalid_period` и `playback_file_not_found` (400 и 404), по образцу существующих problem-кодов.
- Маршруты и handlers в этом тикете не добавляются (их заводят `02` и `03`), Bruno не меняется.
- `make build` и `make test` зелёные; версии контрактов и схемы согласованы.
