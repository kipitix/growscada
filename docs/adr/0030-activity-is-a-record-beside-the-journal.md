# Activity is a record beside the Journal; Presence is its live state

Task 47 asks for two things at once: the other Operation clients see what a
colleague is hovering, selecting or opening, live; and the same actions are
replayed in History for the Deployment that ran then. ADR 0019 made the Journal
the single append-only record of a Project's operational state, with two entry
types and one rule that keeps it small: an entry appears only when the state
changes. A view action changes no state. Putting it into the Journal would make
the Journal a call log of pointers, contradict ADR 0019's decision, and force
every History and PlaybackFile reader to filter it out. Yet History and a
portable PlaybackFile must carry the actions, or the past loses who was looking
at what.

This ADR settles where user actions live, what their live state is, and how the
two reach History and a PlaybackFile. It is dated 2026-12-14 and is taken while
the contracts are MAJOR 0, so every change below is a MINOR.

## Decision

- **Activity is a separate record beside the Journal.** A `recordv0.Activity`
  names one person's action — `hover_enter`, `hover_leave`, `select`,
  `deselect` or `open_scene` — with its author, time, Journal position and
  target (`scene_id`, `widget_id?`). It lives in `runtime.activities` with a
  sequence of its own (`seq`) and `at_position`, the Journal position at the
  moment of the action. The Journal keeps its two entry types and its
  change-only rule; Checkpoints, Operation and the Player are untouched.
- **The record is a log of transitions, not of state.** `hover_enter` and
  `hover_leave` close a hover; `select` and `deselect` close a selection;
  `open_scene` changes the Scene and implicitly ends the hover and the
  selection; a new enter or select ends the previous one. The live state and
  History apply the same state machine, so a missing explicit end is the only
  case that needs a display cap.
- **Activity is not an aggregate.** There is no Version, no DraftChange, no
  outbox row and no policy runner: one action is one append of one row, and the
  live registry is in memory. Activity is the Runtime node's, as the Journal is;
  it reads a Deployment to validate a target and never writes one, and the
  Engineering node is never imported. The table cascades with its Project, as
  the Journal does.
- **The three actions of v1 are hover, selection and opening a Scene.** Hover is
  reported only when the pointer enters a different Widget or Scene and when it
  leaves; no `mousemove` inside one object is sent, and the server records each
  transition without a dwell threshold. Filters, pan and zoom, and a widget's own
  buttons are not actions of this version. The author is the non-empty name the
  person declares on `Misc · User name`; empty is refused, and the UI asks for a
  name before it opens presence. When Users arrive (tasks 49 and 50) a user
  reference is a MINOR field beside the string, which stays for old records.
- **Live Presence is a stateful, server-owned registry.** A Project's activity
  SSE issues an opaque presence session to each connection. The server keeps,
  per session, the author, the current Scene, the hover and the selection; the
  client only reports raw transitions, never decides what to highlight. The
  server validates a target against the Deployment in force at the action's
  Journal position (the Scene exists, the Widget belongs to it, the Scene is the
  session's current one), serializes the state machine, and broadcasts the
  accepted transition to every session of the Project, the sender included: the
  server is the only source of the picture, at the cost of one round trip.
- **Presence starts from a snapshot and ends at the connection.** On connect the
  stream sends the session id and a snapshot of every active session of the
  Project; a late viewer therefore sees the current picture without replaying
  history. A reconnect gets a new session and a fresh snapshot; the client
  re-reports its own current Scene, hover and selection. A disconnect drops the
  session and broadcasts `session_end`; a slow consumer is dropped as in the
  content event hub; a heartbeat comment detects a dead connection. There is no
  TTL while the session is open. The Operation client opens the stream only while
  Operation is the shown mode and the tab is visible; hiding either ends the
  presence, so a colleague who left the screen is not drawn as present.
- **A Deployment resets Presence.** The composition root subscribes the
  Runtime node's `deployment_created` to the activity service: it clears every
  session's hover, selection and current Scene and broadcasts `reset`, because
  the old targets may no longer exist. The recorded Activity stays; the History
  read model starts a new state after the `deployment` entry, so an action
  before the Deployment never survives it.
- **The live stream is its own Project-scoped SSE.** It is not a third type on
  the content stream and not a second message type on the Journal stream: the
  content stream is the Engineering node's, and the Journal stream answers
  durable positions, while presence is ephemeral and has no Journal position to
  resume. The stream carries `session`, `snapshot`, `activity`, `reset` and
  `session_end` messages and no `Last-Event-ID` contract.
  *(Superseded by the amendment of 2026-12-14: Presence rides the Project's live
  Journal stream; the content stream already carries Runtime events, so the
  reason is lifetime and delivery, not the owning node.)*
- **History reads the record, not the live stream.** `GET …/activity?at=<journal
  position>` answers the active authors at that position — computed after the
  last `deployment` entry and up to the position's own timestamp — and
  `GET …/activity?from=&to=` pages the transitions of a visible time window. A
  cursor over the record renders the same overlay as Operation; a missing end is
  capped at 10 seconds for hover and 5 minutes for selection or Scene. History
  never asks for Presence: the record is the truth, and a live edge rereads it
  on the Journal's position notifications and a short poll (Activity writes no
  Journal position); the live edge shows the record with its caps, not the
  in-memory Presence.
- **History offers both feed shapes.** The canvas overlay is always there; the
  right pane switches between a combined chronology of Journal and Activity, the
  Journal alone, and the Activity alone. Actions show their author, time, kind,
  Scene and Widget and filter by author, kind and Scene; an `open_scene` row can
  move the viewer to the Scene that was opened. Multiple sessions on one object
  are drawn as a stack of up to three names and `+N`, the same author's sessions
  sharing one name with a count; Scene tabs carry a badge of who opened them.
  Author colours are derived from the name.
- **A PlaybackFile carries the Activity of its period.** The archive gains
  `activities.jsonl` and a manifest part `activity{start_seq, end_seq, state}`,
  where `state` is the `ActivityState` at `from`, synthesized after the last
  Deployment boundary with the same display caps, and the file holds the
  transitions of the period. The
  playable past stays self-contained: an Activity target is checked against the
  embedded Deployment documents, and History's playback source reads the same
  overlay and feeds. The archive change belongs to task 46, which lands after
  this task and raises `record/v0` 0.8 → 0.9 and `api/v0` 0.51 → 0.52.
- **Activity lives as long as the Journal.** No separate TTL or trimming in this
  version: the rows go with the Project, and a future retention task treats both
  records together. A PlaybackFile is the way to keep a period after the Project
  is gone.

## Considered Options

- **A third Journal entry type.** One order, one stream, PlaybackFile unchanged:
  the simplest mechanics. Rejected: ADR 0019 defines the Journal as changes of
  operational state and rejects an entry for every accepted write because the
  Journal would become a call log; hover is exactly such a write. Amending that
  rule would make every Checkpoint, Player and archive reader carry activity it
  does not use.
- **Live only, no record.** The smallest feature, and the task's "same actions
  in History" would be dropped. Rejected: History and PlaybackFile are the
  point of the task.
- **Client-side presence rules.** The browser decides what is significant and
  who sees it. Rejected by the task and by ADR 0011's direction: two tabs and two
  clients would disagree, the author could not be validated, and History could
  not reconstruct the server's picture.
- **A stateless relay with a snapshot built from recent rows.** No registry, a
  TTL instead of a state machine. Rejected: a selection or an opened Scene
  outlives a short TTL, a leave has no target to match, and a snapshot would be a
  second implementation of the same rules.
- **Storing the presence session in Activity.** History could group two tabs of
  one author exactly. Rejected: a session is a connection, not an identity; it
  means nothing after a restart, and History is about the person who acted, not
  about the tab.
- **Activity checkpoints every N transitions.** A state snapshot like a
  Checkpoint would make the `at` read cheap. Rejected for this version: a
  per-author `at` read after the latest Deployment is a single indexed query, and
  a new snapshot table adds a writer, a policy and a format for a record whose
  volume is still unmeasured.
- **One fixed TTL for every highlight.** Simple in live and History. Rejected: a
  selection or an opened Scene would disappear while the person is still looking
  at it; the exact interval with a cap for lost ends is the honest shape.
- **A single feed shape.** Either the combined chronology or a separate Actions
  tab. Rejected by the review of the task: the operations view wants one
  chronology, while an author filter wants the activity alone; the switch costs
  little and both read the same page.
- **A separate retention for Activity.** Hover rows could be trimmed sooner than
  the Journal. Rejected for this version: a second retention policy and a gap in
  History before the volume is measured; the Journal's own retention is still
  deferred.
- **Putting Activity in the content event stream.** One connection fewer.
  Rejected: content events are the Engineering node's, presence is the Runtime
  node's, and a Project's presence has no place in the server-wide stream.

## Consequences

- `contract/record/v0` gains `Activity`, `ActivityAction`, `ActivityState` and
  `ActivityTarget` (0.7 → 0.8); `contract/api/v0` gains the activity routes and
  DTOs (0.50 → 0.51); `make schemas` and the schema tests follow. Task 46 then
  raises both again for PlaybackFile and its activity part.
- The Runtime node gains a table, a codec and a repository in
  `infrastructure/postgres/runtime`, an `application/runtime.ActivityService`
  with the in-memory registry, and the interface handlers for the POST, the two
  reads and the presence part of the live stream. `roles_test.go` classifies the
  new package in the Runtime role; no Engineering import and no `RuntimeNode`
  port change.
- Operation's Journal stream gains presence messages and an overlay layer; no
  second SSE connection (amendment 2026-12-14). History gains
  the `at`/page reads, the overlay and the feed switch; PlaybackFile's History
  source gains the same, once task 46 lands. The history UI of task 45 keeps its
  Journal; nothing of its existing navigation changes.
- A user's view is now recorded by default while they work in Operation. There is
  no authentication yet, so every client of a Project sees the actions and their
  authors, as it sees the Journal; access rights (task 50) will narrow the
  audience, and a user reference will join the author string as a MINOR field.
- The table grows with object-to-object pointer movement, not with `mousemove`;
  its volume is still new and unmeasured. The same future retention that trims
  the Journal will have to consider it.
- The live registry is in-process, like the rest of the role wiring today. A
  later networked Runtime node (task 52) will have to decide how presence spans
  nodes; the record and History do not depend on that decision.
- An action before a Deployment does not survive a reset in Presence or in the
  History state, but its row remains in the record. A reader sees the action in
  the feed and the boundary in the Journal; the overlay starts clean.

## Amendment 2026-12-14: Presence rides the Project's live stream

This supersedes the Decision bullet **"The live stream is its own
Project-scoped SSE"** and the Consequences sentence that Operation gains a
second SSE connection. Presence has no connection of its own.

- **One Project stream.** Operation opens the Project's Journal stream with
  `GET /api/v0/projects/{id}/journal/events?from=<seq>&presence=1`. Journal
  entries stay unnamed messages with `id: <seq>`; `session`, `snapshot`,
  `activity`, `reset` and `session_end` are named messages without an id, so
  `Last-Event-ID` still names a Journal position and a reconnect resumes the
  Journal exactly while it gets a new session and a fresh snapshot. History
  opens the same stream without the parameter: no session, no presence
  messages. The `snapshot` is written after the stream's initial Journal
  catch-up, so the Presence it names belongs to the Deployment the client has
  already been brought to.
- **The connection is the session.** A connection that asked for Presence
  creates a session and its death ends it; a reconnect issues a new session,
  and the client re-reports its current Scene, hover and selection. Hiding the
  Operation mode or the tab closes the stream, which ends the Presence;
  returning resyncs the Player from `GET …/operation` and opens a new one. Tag
  values stop updating while Operation is hidden: that is the price of one
  connection instead of three per tab. History is untouched by this lifetime;
  its Journal stream has no Presence to end.
- **The HTTP record is unchanged.** `POST …/activity` still reports a
  transition and needs a live session; `GET …/activity?at=` and
  `GET …/activity?from=&to=` still read the record. History and a PlaybackFile
  never rely on the live stream, and a Presence failure never breaks the
  Journal stream: the connection keeps carrying entries and the overlay is
  simply empty.
- **Why.** Three SSE per Operation tab — the content stream the bar keeps, the
  Journal stream the Player keeps, and a presence stream — would meet the
  browser's six HTTP/1.1 connections per origin at two tabs, which is exactly
  the two-tab case this task must pass; the activity POSTs would then queue
  behind the open streams. The Journal stream already has the lifetime,
  reconnect and position semantics Presence needs, and a future command record
  (task 53) joins the same stream instead of adding a fourth. A dedicated
  stream would have been a transport per record rather than per audience.

The rejection of the content event stream above is about delivery and
lifetime, not about the node that owns the event. `tag_updated` and
`deployment_created` are Runtime events and already ride the content stream
(`project.Content`). That stream is a stateless, at-most-once fan-out that
every mode follows; Presence needs a connection whose death ends it and a
snapshot on connect, which the hub does not have.
