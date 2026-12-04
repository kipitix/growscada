# The UI reads as one instrument

The modes have grown one screen at a time, and each screen brought its own
metrics: a panel button was 28 px and a dialog's 30–34 px, the pencil of a field
was grey in one place and framed in another, the way forward was the accent blue
while the way back was dark as the text, and an action that adds something was
the same blue as the page it sits on. A person learns the app once per screen
instead of once per app. This ADR fixes the conventions the UI follows from now
on; it changes no API, no contract and no domain rule (ADR 0011, ADR 0024).

The decision is dated 2026-11-17 (task 101).

## Decision

- **One editor page, one place for its parts.** The Library's editor shows the
  list of WidgetTypes, the workspace of the selected type and its preview on one
  page: the list on the left (a fixed column), the details of the selected type
  or the screen it opened in the middle, the preview on the right. A phone shows
  one column at a time — the list, then the workspace — and the way back returns
  to the list. On a phone the workspace scrolls as one column: the preview strip
  goes by with the fields, so the bottom of a screen is always reachable. A
  selected row always has its details beside it: there is no "selected but
  nothing shown" state. The Project's scenes screen follows the same shape: the Scenes are the list on
  the left — the rows of a list, not a row of tabs over the canvas —, and the
  Scene opened takes the rest of the screen: Details, the hub it opens on, and
  Canvas, its working surface, with the Widget Types and Properties panes beside
  it on a desktop screen — the pages of the Scene, which a phone shows one at a
  time, and which a desktop keeps together when the person opens them, so
  placing a Widget, editing the Scene and editing the Widget selected never need
  a page change. The palette is a page, so a type is placed by arming it and
  clicking the canvas — a drag cannot cross two pages, and a touch never starts
  one.
- **The screens of an entity are icon tabs, and tabs are levels of the
  navigation line.** One row of icon toggles sits in the panel after a divider:
  Details, HTML Template, Script, Input Ports, Input Data for a WidgetType, and
  Details, Canvas, Widget Types, Properties for a Scene, each with its name as
  the hover and accessible text. The screen shown lights its tab with the accent
  blue, the screen is named in the navigation line above the entity — `Details`
  included, so every screen names its place — and a tab pressed while the saved
  states cover the editor closes them first. The saved states and a screen never
  shine together: while the history covers the editor no tab is lit, and its own
  button alone is. A Scene's screens are levels of the same line
  (`Project · Main · Scenes · Kitchen · Canvas`): the Scene's step closes its
  screen to the details, and the content's step closes the Scene to the list. On
  a desktop screen the Widget Types and Properties tabs are the panes of the
  Canvas — they open and close them, and the place shown stays the Canvas — while
  a phone's tabs are pages, one at a time. The tabs of a Scene sit in the panel
  while the Scenes are shown; from another page the Scenes button stands in
  their place and returns to the Scenes with the Scene opened and its page as
  it was (task 105).
- **One palette of actions, wherever a button sits.**
  - **Green** (`--ok`, `--ok-bg`, `--ok-border`) — an action that adds, saves or
    applies a change: Create, Add, Save, Import/Switch, the tick of a field.
  - **Blue** (`--accent`) — the place shown and the way forward: the tab and the
    page the mode is on, `Open`, `Deploy`.
  - **The default button** — the way back and the cross that drops a change: the
    panel's arrow, Cancel, ✕; never the pale ghost, which belongs to the pencil
    of an edit alone.
  - **Red** (`--error`) — a destructive action: Delete, which is the danger block
    below the fields of a page — a line, a trash icon, and the confirmation that
    asks for the name typed exactly, as the selection page's is.
  - **Ghost** — a quiet mark beside a field: the pencil of an edit.
- **One metric for buttons.** Every action has the same size — 30 px and a
  12 px type on a desktop screen, 44 px on a phone — in a panel, in a dialog and
  in a row, and a square icon is exactly that square. The theme states the size
  with `!important`, so no screen can keep a metric of its own; a layout only
  says where the button sits and whether it may grow.
- **An addition opens a row.** The green square "+" of a screen's head opens
  the row a new entry is typed into; its green tick adds it and its neutral
  cross drops the row without a request; the row closes as soon as the tick sends
  the entry, a refusal of the server opening it again with the text kept. The rows already there end in the red
  trash that asks for their name before they go, so adding and removing a row
  never share one pair of buttons.
- **A confirmation is a modal window, and every deletion asks for the name.**
  An action that must be confirmed dims the page behind a dark backdrop and
  shows a centered window: the question, the longer explanation, and the
  Confirm and Cancel buttons. No confirmation uses the browser's `confirm()` and
  none is a panel pushed into the page. A destructive one adds the instruction
  to type the entity's name and its field for a whole entity — a Library and a
  Project of the selection pages, a WidgetType, a Label, a Tag and a Scene — and
  a name that does not match sends nothing and keeps the window open. An element
  of a page, a Widget of a Scene or an input port of a type, is one row of it:
  its window asks a yes or no, still with the Delete and Cancel buttons.
  The loads and the Deploy that replace something confirmed the same way, and a
  forward action's Confirm is blue, a change's green, a deletion's red.
- **A field is edited in place.** A click on the name, the description, the code
  or a saved state's title opens the editor at once (the pencil opens it too);
  the blur applies the change, the green tick applies it as well, the grey cross
  or `Esc` drops it. A field left as the server has it sends nothing and no
  screen has an Apply button.
- **Code is read until it is edited.** The HTML template and the script show
  their text in a read-only block with the pencil; the pencil or a click on the
  block opens the editor, whose blur, `Ctrl`/`Cmd+Enter` or tick writes it.
- **Unsaved changes are a dot, not a sentence.** The saved-states button of the
  panel — of the Library and of the Project alike — carries a yellow dot while
  the Draft has changes its saved states do not hold; no line of text repeats
  it. The theme draws the mark once, on the button's data attribute, so both
  modes show the same dot.
- **The panel's order is fixed.** Left to right: the way back, `Undo` and
  `Redo`, a divider, the saved states — its button carrying the yellow dot of
  unsaved changes —, a divider, then the screens the mode shows above its content — the five icon
  tabs of a WidgetType in the Library, the Project's `Imports`, `Scenes` and
  `Tags` (`Devices` and `Environments` since the amendment of 2026-12-04) and,
  after a divider, the four tabs of its Scene (`Details`, `Canvas`,
  `Widget Types`, `Properties`) — and then the mode's other actions. `Scenes` is not lit while a Scene is open: the Scene's tab is,
  and the button is the way back to the list. A button that shows a page or a
  screen is blue while it is shown, as a tab is; the saved states and the pages
  never shine together. `Scenes` is the way back from any page it stands beside,
  so a page that was opened by mistake is one press from the content.
- **One icon, one action.** A panel icon says what its button does and nothing
  else: the Imports page is an arrow entering a container, never the arrow into
  a tray that reads as a download, and `Scenes` is a frame with its widgets.
- **One page per question.** The Project's `Deployments` button opens a single
  page holding both the history of Deployments and the saved states a Deploy
  chooses from: a Deploy and the record of Deploys are two halves of one
  question — what the project runs, and what it could run — and two buttons of
  one header read as two different places. `Project file` is a page too. A page
  is a screen of the mode, not a window over the canvas: it takes the canvas's
  place, its button is lit while it is shown, the navigation line names it
  (`Project · Main · Deployments`) and the panel's arrow returns to the scenes.
  A page that holds a picked file drops it on the way back, so nothing opens
  behind another page.
- **The app fills the viewport the phone shows.** The root, `html` and `body`
  take the dynamic viewport height (`100dvh`) with the static `100vh` as the
  fallback, so a mobile browser's address bar or toolbar never hides the bottom
  of the app — the events bar included — whatever the person's browser draws.
- **The navigation line never paints over its neighbours.** It takes the width
  left between the burger and the theme toggle and each step truncates with an
  ellipsis on a desktop screen; a phone wraps the chain onto a second line
  instead, so no level of the place shown loses its name. The theme toggle and
  the burger keep their size.
- **The conventions are UI rules, not domain rules.** They add no Version, no
  event, no DraftChange and no setting: a palette and a metric state nothing a
  ProjectFile, a saved state or a Deployment carries (ADR 0011, ADR 0016).

## Consequences

- A new mode or screen follows the palette and the metric without asking; a
  review says "green for a change, blue for where you are" instead of arguing
  about a colour.
- The colors live in the theme (`root.go`: `--ok` in both themes) and the
  palette in `uiutil.buttonColors`; a screen does not paint its own action.
- The Library's editor and the Project's pages read alike: tabs that light the
  place shown, a panel that does not move, a preview beside the work.
- The UI keeps no dark-only or light-only action: green and blue are chosen to
  be legible in both themes.

## Amendment 2026-12-04: the Project's Devices and Environments are two pages, and a Device Token sits in its Device's details (task 66)

The Project mode gained the pages that edit what supplies its Tags and where it
stands. They follow the rules above rather than adding new ones; this records
how the rules apply to them, because the shape was a choice.

- **Devices and Environments are two pages, not one.** Each is a panel button
  beside `Tags` and `Imports`, lit while it is shown, and each has the shape of
  the Tags page: the list on the left, the details of the one chosen on the
  right, one pane at a time on a phone. The navigation line names the page
  (`Project · Main · Devices`). One page with two tabs and one page of three
  sections were considered and rejected: a Device and an Environment are
  different entities with a life of their own, as a Scene and a Tag are, and one
  question — one page already gave each of those a page.
- **The panel's order** is therefore: the way back, `Undo` and `Redo`, the
  saved states, `Tags`, `Imports`, `Devices`, `Environments`, then `Scenes` or
  the tabs of the Scene opened, and `Deployments` on the right.
- **A Device Token belongs to its Device's details.** The details of a Device
  carry the block that issues, rotates and revokes its token, and the secret is
  shown once, in a modal window. A token whose Device the Draft no longer holds
  is not hidden with the Device: those tokens stand in a group of their own at
  the end of the Devices list, `Device not in the Draft`, where each is revoked.
  Deleting a Device leaves its token where it is, and the window says so: the
  Device is the Draft's and the token is the Runtime node's (ADR 0004, ADR
  0011), one action is one write, and nothing cascades.
- **The configuration of a Device names Tags and never changes their supplier.**
  A row of the `simulation` configuration offers every Tag of the Project with
  its supplier in its label, and a Tag supplied by another Device or by people
  is a link to the Tags page, where the supplier is set. A box that would write
  the Tag as well was rejected: it would make one action two writes of two
  entities and two DraftChanges (ADR 0008).
- **A refused deletion explains itself.** The window that deletes a Device lists
  the Tags it supplies and names the rule — a Device that supplies a Tag or
  stands in an Environment is not deleted — and shows the server's refusal when
  it comes. The Environments it stands in are not listed: that would take one
  request per Environment every time the page opens.
- **The lists are ordered by name** and have no grip: a Device and an
  Environment have no order of their own, unlike a Tag (ADR 0024).

Like everything above, these are UI rules: they add no Version, no event and no
DraftChange, and a Device Token states no Version because it is not content.
