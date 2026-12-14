# A PlaybackFile is a portable archive opened as a temporary History source

ADR 0019 made the Journal a record of change: an entry carries the full new
state of what changed and never the configuration, and a `deployment` entry
addresses its ProjectFile by number in the Runtime node's store. That keeps the
Journal small, but it also means a period of the record cannot be replayed
anywhere except beside the store that holds those documents. When the Project is
deleted its Journal, Deployments and Tag states go with it, and with them every
way to read the past. ADR 0019 named PlaybackFile as the answer and left it
open; this ADR settles what the file is, how it is produced, and how it is read.

The decision is dated 2026-12-08 and is taken while the contracts are MAJOR 0,
so every change below is a MINOR.

## Decision

- **One Project per file, self-contained.** A PlaybackFile holds the operational
  record of one Project for a period, and it can be replayed after that Project,
  its Deployments and its Journal are gone, and on another server. `GLOSSARY.md`
  calls it portable; a file that only works beside `runtime.deployments` would
  not be. A period of several Projects is several files, not one.
- **The container is a ZIP, the manifest is a record document.** The file is
  `.gscplayback` (`application/zip`) with `manifest.json`,
  `journal.jsonl` and `deployments/<number>.json`. The manifest is the root
  document `recordv0.PlaybackFile`: the header, the Project by id and name, the
  period (`from`, `to`, `start_seq`, `end_seq`), the starting `Checkpoint`, the
  numbers of the embedded documents, `created_at` and `generator`. The journal
  is one `recordv0.Entry` per line; each document is a `projectv0.ProjectFile`
  as the Runtime node stored it. `journal.jsonl` keeps the record streamable and
  the separate documents keep the archive inspectable; `contract/record/v0`
  rises 0.7 → 0.8, `contract/api/v0` 0.50 → 0.51.
- **The record carries its configuration beside it, never inside an entry.**
  ADR 0019 rejected the ProjectFile inside the `deployment` entry, and that
  stands: the entry still addresses a number, and the export writes the
  document the number names into `deployments/`. A document is written for the
  Deployment in force at `from` and for every `deployment` entry in the period,
  deduplicated by number.
- **The start state is synthesized at `from`.** A Checkpoint is taken when a
  Deployment appears and periodically (ADR 0023), so the nearest one is usually
  earlier than `from`. The export replays the Journal from it — at most
  `CheckpointEveryEntries` entries — computes the state at `from`, and writes a
  synthesized Checkpoint whose `seq` is the last entry strictly before `from`
  (or 0). Only entries after that position and no later than `to` follow. The
  file is exactly the asked period: no hidden earlier entries, no scale that
  starts before `from`, no reliance on a stored Checkpoint that History would
  otherwise read.
- **Export is a read at one position.** `GET …/projects/{id}/playback-file`
  takes `from` and an optional `to` (the request moment by default), fixes
  `end_seq` as the Project's latest Journal position, and streams the ZIP. The
  Journal is append-only and Deployments are immutable, so no transaction spans
  the export. `from ≥ to`, a future `from`, or a malformed time is
  `400 invalid_period`; an unknown or deleted Project is `404`; a period with no
  entries is a valid file. The list of periods has no upper bound beyond disk:
  the caller chooses it.
- **Upload is strict validation into a temporary session.** `POST
  …/playback-files` takes the raw ZIP, caps it at 256 MiB compressed and 1 GiB
  uncompressed, and validates it the way `Open ProjectFile` validates a
  document (ADR 0018): same MAJOR, MINOR not newer than the server's, strict
  JSON, exactly the three kinds of members, one `project_id`, strictly growing
  `seq`, every named document present, entries inside `(start_seq, end_seq]`,
  no zip-slip. A refusal is `400` with `application/problem+json` and
  `file_issues`. Embedded ProjectFiles get the light check the Player needs —
  shape, version, identity and Tag → Device references — not the Engineering
  node's Draft-equivalence and Library check: the document carries its
  WidgetType copies (ADR 0007) and the Library it came from may no longer exist.
- **A session is temporary, visible to the server, and not a record.** The
  uploaded archive is unpacked into a per-run temp directory, its metadata and
  a sparse position index live in memory, and it is gone after a fixed 24-hour
  TTL, an explicit `DELETE`, or a server restart. There is no aggregate, no
  Journal entry, no outbox row and no Version: reading a file cannot affect
  Operation. The session is listed to every client because the system has no
  accounts yet; a repeated upload is a new session.
- **History opens the file as its own source.** The uploaded file appears in
  History's project menu as a separate entry — "Playback: name · period" — and
  reads the same Player over `…/playback-files/{id}/operation|journal`, with
  the scale bounded by the period, the right edge labelled "end of file", no
  SSE and no live edge. It is never merged with the Project's own Journal, and
  Operation never sees it. A 404 during playback returns to the menu: the file
  is gone.
- **The Runtime node owns all of it.** Export reads the Runtime node's Journal,
  Checkpoints and Deployments; the session store is a Runtime-node
  infrastructure package; the services live in `application/runtime`; the
  interface layer serves them, as it serves both roles. The Engineering node is
  never imported. A single string — the Project's name — travels from the
  interface layer into the export, so the Runtime node still stores no
  Engineering schema (ADR 0011).

## Considered Options

- **A single JSON document.** Simpler for one schema and one `make schemas`
  root, but a large period would be decoded whole, the embedded ProjectFiles
  would bloat it, and a streaming browser or server read would be impossible.
  Rejected.
- **Only the Journal and Checkpoints, with Deployment numbers.** Smaller, and
  enough beside the source store; but it is not portable, and deleting the
  Project destroys the file's meaning. Rejected against `GLOSSARY.md` and
  ADR 0019's "archiving a period is PlaybackFile's job".
- **Put the ProjectFile in the `deployment` entry.** The Journal would be
  self-sufficient with no extra container. ADR 0019 already rejected it:
  megabytes per entry and the Deployment stops being the single truth.
  Rejected again.
- **A persistent library on the server.** Uploaded files would outlive the
  restart and be shared. That adds storage accounting, retention and a new
  table to a viewer whose archive already lives on the operator's disk.
  Rejected for a temporary session.
- **Client-side only, no upload.** The browser could read the ZIP itself and
  render it. The task says "upload to the server", and a file opened in one
  browser tab would not be openable by another engineer. Rejected.
- **Start the period at the nearest Checkpoint.** Cheaper to export, but the
  scale and the Journal panel would show entries before the period the person
  asked for, and the file would be wider than its own manifest. Rejected for a
  synthesized start state at `from`.
- **Import into the Project's own Journal.** It would make one History, but it
  turns a record into a writable table and makes Operation depend on what
  somebody uploaded. Rejected: a separate source, read-only.
- **Let Engineering own playback through `RuntimeNode`.** The full ProjectFile
  validator would be reused, but the port would need streaming Journal and
  Deployment reads and would put the Runtime node's record on the other side of
  a boundary that ADR 0011 keeps thin. Rejected for light validation in the
  Runtime node.
- **`422` for an invalid file.** The ProjectFile precedent is `400` with
  `file_issues`; one status for both keeps clients simple. Rejected.

## Consequences

- An exported file survives its Project, its Deployments and a server restart;
  the server keeps nothing once the session ends.
- Deleting a Project still deletes its Journal (ADR 0019); an export is the only
  way to keep that period.
- `runtime.deployments` documents are now read for two reasons: to serve a
  Deployment and to leave in a PlaybackFile. They remain immutable.
- A future entry type or a Runtime-origin entity (task 48) reaches the file
  through a MINOR of `record/v0`; the strict upload accepts only what the
  server knows, so an old server names the newer file by its version.
- Two new routes groups (`/playback-files…` and the project's
  `playback-file`) enter the API and the Bruno collection; the sessions have no
  aggregate, so no migration is needed.
- The TTL, the size caps and the session directory are constants of the build,
  not settings; the system has no configuration surface for them yet.

## Amendment 2026-12-14: the archive carries Activity (task 47)

The PlaybackFile is the portable operational past, and a person's actions are
part of that past. The archive gains `activities.jsonl` — one
`recordv0.Activity` per line — and the manifest an `activity` part
`{start_seq, end_seq, state}`: the state is the `recordv0.ActivityState` at
`from`, synthesized after the last Deployment boundary, and the transitions are
those of the period. The export fixes `end_activity_seq` at the request moment,
writes the state at `from` and the records with `from ≤ timestamp ≤ to`; the
import validates the file, the strictly growing `seq`, the period and the
targets against the embedded Deployment documents; History reads
`…/playback-files/{id}/activity?at=…` and `?from=&to=`. The archive is still
self-contained and still one file per Project.

Task 47 lands first (`record/v0` 0.8, `api/v0` 0.51); this task then raises
`record/v0` 0.8 → 0.9 and `api/v0` 0.51 → 0.52 for PlaybackFile's own types and
routes.
