package project

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
	"github.com/kipitix/growscada/internal/server/interface/ui/savedstates"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── Library Imports (task 85_6, task 103) ───────────────────────────────────
//
// The project uses the WidgetTypes of the saved states of the Libraries it
// imports, one per library (ADR 0007). The Imports page is the chooser: every
// Library of the server is listed in the person's order with the blue dot of an
// import, and the details of the one chosen import one of its saved states,
// switch the import or exclude the library from the imports. A switch or
// removal is previewed first: Widgets it would leave without their WidgetType
// block it, the PortBindings it would break need a confirmation, and the server
// removes them in the same change (ADR 0012).

// The panes of the Imports page: the list of the server's Libraries, or the
// details of the one chosen. A desktop screen shows both, a phone one at a
// time.
const (
	importsList    = "list"
	importsDetails = "details"
)

const (
	// libraryDragPrefix and libraryDragRoot name the list for the browser's
	// drag and for ui/draglist's pointer gesture: the root of the list carries
	// data-library="libraries", its rows data-library-row and their handles
	// data-library-grip.
	libraryDragPrefix = "library"
	libraryDragRoot   = "libraries"
)

// libraryName returns the name of the library id, or its ID while the
// libraries are not loaded.
func (p *Project) libraryName(id uuid.UUID) string {
	if l, ok := p.libraryByID(id); ok {
		return l.Name
	}
	return id.String()
}

// libraryByID returns the server's library with the ID.
func (p *Project) libraryByID(id uuid.UUID) (apiv0.LibraryListResponse, bool) {
	return uiutil.FindByID(p.libraries, id, uiutil.LibraryListID)
}

// importOf returns the project's import of the library id.
func (p *Project) importOf(id uuid.UUID) (apiv0.LibraryImportResponse, bool) {
	for _, imported := range p.imports {
		if imported.LibraryID == id {
			return imported, true
		}
	}
	return apiv0.LibraryImportResponse{}, false
}

// importProvenance describes the saved state an import names: its number, its
// title and the Author who saved it (task 85_6).
func (p *Project) importProvenance(imported apiv0.LibraryImportResponse) string {
	provenance := fmt.Sprintf("saved state #%d", imported.SavedStateNumber)
	if imported.Title != "" {
		provenance += " " + imported.Title
	}
	if imported.Author != "" {
		provenance += " · " + imported.Author
	}
	return provenance
}

// importsScreenName is the pane a phone shows: the details whenever a Library
// is chosen, the list otherwise.
func (p *Project) importsScreenName() string {
	if p.importsScreen == importsDetails && p.importLibraryID != uuid.Nil {
		return importsDetails
	}
	return importsList
}

// selectImportLibrary opens the details of the library and reads its saved
// states; on a phone it moves from the list to the details.
func (p *Project) selectImportLibrary(ctx app.Context, libraryID uuid.UUID) {
	if p.importLibraryID != libraryID {
		p.importSavedStates, p.importSavedStatesLoaded = nil, false
	}
	p.importLibraryID = libraryID
	p.importsScreen = importsDetails
	p.loadImportSavedStates(ctx)
	ctx.Update()
}

// backToImportsList returns to the list of the Libraries, the pane a phone
// shows alone (task 103).
func (p *Project) backToImportsList() { p.importsScreen = importsList }

// setImportLabel narrows the saved states of the opened library to those the
// label marks; the zero UUID asks for all of them. The filter does not narrow
// the list of libraries.
func (p *Project) setImportLabel(ctx app.Context, labelID uuid.UUID) {
	if labelID == p.importLabel {
		return
	}
	p.importLabel = labelID
	p.loadImportSavedStates(ctx)
	ctx.Update()
}

// ── The order of the Libraries (task 103) ───────────────────────────────────

// sortableLibraries reports whether the rows can be dragged: the person's
// order is the setting the selection page arranges (ADR 0024), and the list is
// shown.
func (p *Project) sortableLibraries() bool {
	return !p.libraryOrderUnavailable && p.client != nil
}

// shownLibraries returns the Libraries as the list shows them: the IDs the
// person placed first, in that order, then the rest in the server's order — a
// Library created since the order was written goes last. A placed ID the list
// does not have is ignored, since the order is a view of the content, never an
// invariant about it (ADR 0024).
func (p *Project) shownLibraries() []apiv0.LibraryListResponse {
	shown := make([]apiv0.LibraryListResponse, 0, len(p.libraries))
	placed := make(map[uuid.UUID]struct{}, len(p.libraryOrder.IDs))
	byID := make(map[uuid.UUID]apiv0.LibraryListResponse, len(p.libraries))
	for _, l := range p.libraries {
		byID[l.ID] = l
	}
	for _, id := range p.libraryOrder.IDs {
		l, ok := byID[id]
		if !ok {
			continue
		}
		if _, twice := placed[id]; twice {
			continue
		}
		placed[id] = struct{}{}
		shown = append(shown, l)
	}
	for _, l := range p.libraries {
		if _, ok := placed[l.ID]; !ok {
			shown = append(shown, l)
		}
	}
	return shown
}

// loadLibraryOrder (re)reads the person's order of the Libraries, the setting
// the selection page arranges too. A response of a read a newer one overtook is
// dropped, and a server without the setting (an API older than 0.36) leaves the
// list in the server's order with no grip.
func (p *Project) loadLibraryOrder(ctx app.Context) {
	if p.client == nil {
		p.libraryOrder = draglist.Order{}
		return
	}
	p.libraryOrderSeq++
	seq := p.libraryOrderSeq
	uiutil.Call(p.compoCtx, func(c context.Context) (apiv0.LibraryOrderResponse, error) {
		return p.client.LibraryOrder(c)
	}, func(ctx app.Context, order apiv0.LibraryOrderResponse) {
		if seq != p.libraryOrderSeq || p.savingLibraryOrder {
			return
		}
		p.libraryOrder = draglist.Order{IDs: order.LibraryIDs, Version: order.Version}
		p.libraryOrderUnavailable = false
		ctx.Update()
	}, func(ctx app.Context, err error) {
		if seq != p.libraryOrderSeq {
			return
		}
		if errors.Is(err, apiclient.ErrNotFound) {
			p.libraryOrderUnavailable = true
			ctx.Update()
			return
		}
		uiutil.ShowError(ctx, err)
	})
}

// moveLibrary puts the Library at position from at position to and stores the
// whole order at once, optimistically: a refused write puts the previous
// arrangement back and shows the refusal (task 103).
func (p *Project) moveLibrary(ctx app.Context, from, to int) {
	if !p.sortableLibraries() || p.savingLibraryOrder {
		return
	}
	shown := p.shownLibraries()
	ids := make([]uuid.UUID, len(shown))
	for i, l := range shown {
		ids[i] = l.ID
	}
	moved := draglist.Moved(ids, from, to)
	if moved == nil {
		return
	}
	previous := p.libraryOrder
	p.libraryOrder = draglist.Order{IDs: moved, Version: previous.Version}
	// An order read started before the drop states the arrangement before it:
	// this bump makes its response stale, so it cannot undo the drop on screen
	// and leave the next write stating an older Version.
	p.libraryOrderSeq++
	p.savingLibraryOrder = true
	ctx.Update()
	uiutil.Do(p.compoCtx, func(c context.Context) (int, error) {
		saved, err := p.client.SetLibraryOrder(c, previous.Version, moved)
		return saved.Version, err
	}, func(ctx app.Context, version int, err error) {
		p.savingLibraryOrder = false
		if err != nil {
			p.libraryOrder = previous
			uiutil.ShowError(ctx, err)
			p.loadLibraryOrder(ctx)
			ctx.Update()
			return
		}
		p.libraryOrder.Version = version
		p.loadLibraryOrder(ctx)
		ctx.Update()
	})
}

// installLibraryTouch installs the pointer drag of the rows on a phone: a
// browser's own drag never starts from a touch, and go-app exposes no touch
// events. The gesture finds the list on every touch, so one installation
// serves every Project.
func (p *Project) installLibraryTouch() {
	p.uninstallLibraryTouch()
	p.releaseLibraryTouch = draglist.InstallPointer(libraryDragPrefix, libraryDragRoot, func(from, to int) {
		p.compoCtx.Dispatch(func(ctx app.Context) { p.moveLibrary(ctx, from, to) })
	})
}

// uninstallLibraryTouch drops the listeners of the phone's drag.
func (p *Project) uninstallLibraryTouch() {
	if p.releaseLibraryTouch == nil {
		return
	}
	p.releaseLibraryTouch()
	p.releaseLibraryTouch = nil
}

// stepLibrarySelection moves the selection through the shown list, clamped at
// its ends, and opens the Library it lands on (task 103).
func (p *Project) stepLibrarySelection(ctx app.Context, delta int) {
	shown := p.shownLibraries()
	if len(shown) == 0 {
		return
	}
	index := uiutil.IdxByID(shown, p.importLibraryID, uiutil.LibraryListID)
	next := index + delta
	switch {
	case index < 0:
		next = 0
	case next < 0:
		next = 0
	case next >= len(shown):
		next = len(shown) - 1
	}
	p.selectImportLibrary(ctx, shown[next].ID)
}

// moveSelectedLibrary moves the selected Library one place, for Alt+Arrow.
func (p *Project) moveSelectedLibrary(ctx app.Context, delta int) {
	shown := p.shownLibraries()
	index := uiutil.IdxByID(shown, p.importLibraryID, uiutil.LibraryListID)
	if index < 0 {
		return
	}
	p.moveLibrary(ctx, index, index+delta)
}

// onImportLibrariesKey is the keyboard of the list: the arrows step the
// selection, Alt with an arrow moves the selected Library, Enter opens it.
func (p *Project) onImportLibrariesKey(ctx app.Context, e app.Event) {
	alt := e.Get("altKey").Bool()
	switch e.Get("key").String() {
	case "ArrowDown":
		e.PreventDefault()
		if alt {
			p.moveSelectedLibrary(ctx, 1)
			return
		}
		p.stepLibrarySelection(ctx, 1)
	case "ArrowUp":
		e.PreventDefault()
		if alt {
			p.moveSelectedLibrary(ctx, -1)
			return
		}
		p.stepLibrarySelection(ctx, -1)
	case "Enter":
		if p.importLibraryID != uuid.Nil {
			p.selectImportLibrary(ctx, p.importLibraryID)
		}
	}
}

// ── Saved states of the opened Library ──────────────────────────────────────

// importListKey names the list of saved states the details show: the library
// opened and the label the filter states. An answer of another library or
// another label is dropped and the list reruns (uiutil.LoadFor).
type importListKey struct {
	library *apiclient.LibraryClient
	label   uuid.UUID
}

// loadImportSavedStates (re)loads the saved states of the opened library,
// newest first: every one, or those the chosen label marks. A library whose
// read fails — it was removed meanwhile — closes its list rather than showing
// another library's states in its place.
func (p *Project) loadImportSavedStates(ctx app.Context) {
	libraryID := p.importLibraryID
	if p.client == nil || libraryID == uuid.Nil {
		p.importSavedStates, p.importSavedStatesLoaded = nil, false
		return
	}
	library := p.client.Library(libraryID)
	uiutil.LoadForGone(ctx, &p.importSavedStatesReloader,
		func() importListKey { return importListKey{library: library, label: p.importLabel} },
		func(c context.Context, k importListKey) ([]apiv0.SavedStateResponse, error) {
			if k.label == uuid.Nil {
				return k.library.SavedStates(c)
			}
			return k.library.SavedStatesByLabel(c, k.label)
		},
		func(ctx app.Context, _ importListKey, savedStates []apiv0.SavedStateResponse) {
			if p.importLibraryID != libraryID {
				return
			}
			p.importSavedStates, p.importSavedStatesLoaded = savedStates, true
		},
		func(ctx app.Context, k importListKey) {
			// The library was removed meanwhile: its states say nothing of the
			// project, and the list of libraries is reread.
			if p.importLibraryID == libraryID {
				p.importLibraryID, p.importSavedStates, p.importSavedStatesLoaded = uuid.Nil, nil, false
			}
			p.loadLibraries(ctx)
			ctx.Update()
		}, p.loadImportSavedStates)
}

// changeImport imports the saved state of the library, or removes the import
// for 0, after its preview: orphaned Widgets refuse it, broken bindings are
// confirmed.
func (p *Project) changeImport(libraryID uuid.UUID, savedState int) {
	if p.waitMoves(p.compoCtx, func(ctx app.Context) { p.changeImport(libraryID, savedState) }) {
		return
	}
	imported, hasImport := p.importOf(libraryID)
	if p.content == nil || (hasImport && imported.SavedStateNumber == savedState) || (!hasImport && savedState == 0) {
		return
	}
	content := p.content
	uiutil.Call(p.compoCtx, func(c context.Context) (apiv0.ImportImpactResponse, error) {
		return content.ImportImpact(c, libraryID, savedState)
	}, func(ctx app.Context, impact apiv0.ImportImpactResponse) {
		what := fmt.Sprintf("import saved state %d of %s", savedState, p.libraryName(libraryID))
		if savedState == 0 {
			what = "remove the import of " + p.libraryName(libraryID)
		}
		if len(impact.OrphanedWidgets) > 0 {
			p.showOrphaned(ctx, what, impact.OrphanedWidgets)
			return
		}
		if len(impact.BrokenBindings) > 0 {
			lines := make([]string, len(impact.BrokenBindings))
			for i, b := range impact.BrokenBindings {
				lines[i] = fmt.Sprintf("• %s: port %q", b.Name, b.PortName)
			}
			p.confirm = uiutil.Confirm{
				Open:    true,
				Label:   "Continue",
				Title:   "Some port bindings will be removed",
				Message: fmt.Sprintf("To %s, these bindings will be removed:\n%s", what, strings.Join(lines, "\n")),
				OnConfirm: func(ctx app.Context) {
					p.confirm = uiutil.Confirm{}
					p.saveImport(content, libraryID, savedState, p.draftVersion())
				},
				OnCancel: func(ctx app.Context) {
					p.confirm = uiutil.Confirm{}
					ctx.Update()
				},
			}
			if p.mounted {
				p.compoCtx.Update()
			}
			return
		}
		p.saveImport(content, libraryID, savedState, p.draftVersion())
	}, nil)
}

// saveImport imports (a positive saved state) or removes (0) the import.
func (p *Project) saveImport(content *apiclient.ProjectClient, libraryID uuid.UUID, savedState, version int) {
	mark := p.markDraft()
	uiutil.Call(p.compoCtx, func(c context.Context) (apiv0.LibraryImportResponse, error) {
		if savedState == 0 {
			return content.RemoveImport(c, libraryID, version)
		}
		return content.ImportLibrary(c, libraryID, apiv0.PutLibraryImportRequest{SavedState: savedState, Version: version})
	}, func(ctx app.Context, saved apiv0.LibraryImportResponse) {
		p.observeDraftVersion(mark, saved.Version)
		p.loadImports(ctx)
		p.loadWidgetTypes(ctx)
		p.loadDraftState(ctx)
		ctx.Update()
	}, func(ctx app.Context, err error) {
		// Widgets placed since the preview: the refusal names them.
		var se *apiclient.StatusError
		if errors.As(err, &se) && len(se.Problem.OrphanedWidgets) > 0 {
			p.showOrphaned(ctx, "change the import", se.Problem.OrphanedWidgets)
		} else {
			uiutil.ShowError(ctx, err)
		}
		if errors.Is(err, apiclient.ErrConflict) {
			p.forgetDraftVersion()
			p.loadDraftState(ctx)
			p.loadImports(ctx)
		}
		ctx.Update()
	})
}

// showOrphaned tells that the change what is refused while the widgets are of
// WidgetTypes it would drop.
func (p *Project) showOrphaned(ctx app.Context, what string, widgets []apiv0.AffectedWidgetResponse) {
	names := make([]string, len(widgets))
	for i, w := range widgets {
		scene := w.SceneID.String()
		if sc, ok := p.findScene(w.SceneID); ok {
			scene = sc.Name
		}
		names[i] = fmt.Sprintf("%s (%s)", w.Name, scene)
	}
	ctx.NewActionWithValue(toast.ActionAdd, toast.Problem{Problem: apiv0.Problem{
		Title:  "Cannot " + what,
		Detail: "Widgets would be left without their WidgetType; remove them or change their type first: " + strings.Join(names, ", "),
	}})
}

// ── The page (task 98, task 103) ────────────────────────────────────────────

// renderImportsPage is the Imports page: every Library of the server as a list
// with the blue dot of an import, beside the details of the one chosen — its
// saved states to import or switch to, and the exclusion from the imports. A
// desktop screen shows both panes, a phone one at a time.
func (p *Project) renderImportsPage() app.UI {
	return app.Div().
		Attr("data-imports-page", "true").
		Attr("data-screen", p.importsScreenName()).
		Body(
			app.Style().Text(importsPageCSS+libraryDragCSS),
			p.renderImportLibraryListColumn(),
			p.renderImportDetails(),
		)
}

// renderImportLibraryListColumn is the left pane: the Libraries in the person's
// order, each with the dot of its import and the saved state it names.
func (p *Project) renderImportLibraryListColumn() app.UI {
	shown := p.shownLibraries()
	rows := make([]app.UI, 0, len(shown))
	for i, lib := range shown {
		rows = append(rows, p.renderImportLibraryRow(i, lib))
	}
	switch {
	case !p.librariesLoaded:
		rows = append(rows, app.Div().
			Attr("data-import-libraries-loading", "true").
			Style("padding", "8px 0").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("Loading libraries…"))
	case len(shown) == 0:
		rows = append(rows, app.Div().
			Attr("data-import-no-libraries", "true").
			Style("padding", "8px 0").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No libraries yet."))
	}
	return app.Div().
		Attr("data-imports-list", "true").
		Attr("data-library", libraryDragRoot).
		Attr("data-dragging", uiutil.FlagAttr(p.draggingLibrary)).
		Body(
			app.Div().
				Attr("data-imports-header", "true").
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "8px").
				Style("margin-bottom", "6px").
				Body(
					app.H3().
						Style("margin", "0").
						Style("font-size", "13px").
						Style("font-weight", "600").
						Style("color", "var(--text)").
						Style("text-transform", "uppercase").
						Style("letter-spacing", "0.5px").
						Text("Libraries"),
				),
			app.Div().
				Attr("data-imports-rows", "true").
				Attr("role", "listbox").
				Attr("aria-label", "Libraries").
				TabIndex(0).
				OnKeyDown(p.onImportLibrariesKey).
				Body(rows...),
		)
}

// renderImportLibraryRow is one Library of the list: the handle of the order,
// the blue dot of an import, its name and the saved state it names, or "not
// imported". A click opens its details (task 103).
func (p *Project) renderImportLibraryRow(index int, lib apiv0.LibraryListResponse) app.UI {
	imported, isImported := p.importOf(lib.ID)
	active := p.importLibraryID == lib.ID
	// go-app keeps a handler of the same func literal on a reused element:
	// scoped by what the handlers capture, a row never acts on the Library it
	// showed before the list changed.
	scope := lib.ID.String() + "/" + lib.Name + "/" + strconv.Itoa(index)

	state := "not imported"
	if isImported {
		state = fmt.Sprintf("saved state #%d", imported.SavedStateNumber)
	}
	body := []app.UI{}
	if p.sortableLibraries() {
		body = append(body, p.renderLibraryGrip(index, lib))
	} else {
		body = append(body, app.Span().Attr("data-library-grip-space", "1"))
	}
	if isImported {
		body = append(body, app.Span().
			Attr("data-import-dot", lib.ID.String()).
			Attr("title", "Imported").
			Style("width", "7px").
			Style("height", "7px").
			Style("border-radius", "50%").
			Style("flex-shrink", "0").
			Style("background", "var(--accent)"))
	} else {
		body = append(body, app.Span().
			Attr("data-import-dot-empty", "1").
			Style("width", "7px").
			Style("height", "7px").
			Style("flex-shrink", "0"))
	}
	body = append(body, app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "2px").
		Style("flex", "1").
		Style("min-width", "0").
		Body(
			app.Span().
				Attr("data-import-library", lib.ID.String()).
				Style("font-size", "14px").
				Style("font-weight", "600").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(lib.Name),
			app.Span().
				Attr("data-import-state", lib.ID.String()).
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Text(state),
		))

	row := app.Div().
		Attr("data-library-row", "1").
		Attr("data-import-library-row", lib.ID.String()).
		Attr("data-library-index", strconv.Itoa(index)).
		Attr("role", "option").
		Attr("aria-selected", uiutil.BoolAttr(active)).
		Attr("data-selected", uiutil.FlagAttr(active)).
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "8px").
		Style("box-sizing", "border-box").
		Style("min-height", "40px").
		Style("padding", "4px 6px").
		Style("margin-bottom", "2px").
		Style("border-bottom", "1px solid var(--border)").
		Style("border-radius", "4px").
		Style("cursor", "pointer").
		Style("user-select", "none")
	if active {
		row = row.
			Style("background", "var(--accent)").
			Style("color", "var(--accent-text)")
	}
	row = row.
		OnClick(func(ctx app.Context, e app.Event) {
			p.selectImportLibrary(ctx, lib.ID)
		}, app.EventScope(scope)).
		OnDragOver(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
		}).
		OnDrop(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			from := p.dragFromLibrary
			p.dragFromLibrary, p.draggingLibrary = -1, false
			if from >= 0 {
				p.moveLibrary(ctx, from, index)
			}
			ctx.Update()
		}, app.EventScope("drop-library/"+lib.ID.String()+"/"+strconv.Itoa(index)))
	return row.Body(body...)
}

// renderLibraryGrip is the handle a drag of the row starts on: the browser's
// own on a desktop screen, a pointer on a phone (task 103). Its click is not a
// click on the row, so a drag never opens the Library.
func (p *Project) renderLibraryGrip(index int, lib apiv0.LibraryListResponse) app.UI {
	id := lib.ID
	return app.Span().
		Attr("data-library-grip", "1").
		Attr("title", "Drag to reorder").
		Draggable(true).
		OnClick(func(ctx app.Context, e app.Event) {
			e.StopImmediatePropagation()
		}, app.EventScope("grip-library/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragStart(func(ctx app.Context, e app.Event) {
			p.dragFromLibrary, p.draggingLibrary = index, true
			data := e.Get("dataTransfer")
			data.Set("effectAllowed", "move")
			data.Call("setData", "text/plain", id.String())
			ctx.Update()
		}, app.EventScope("library-drag-start/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragEnd(func(ctx app.Context, _ app.Event) {
			p.dragFromLibrary, p.draggingLibrary = -1, false
			ctx.Update()
		}, app.EventScope("library-drag-end/"+id.String()+"/"+strconv.Itoa(index))).
		Body(uiutil.IconGrip())
}

// renderImportDetails is the right pane: the Library chosen and its saved
// states. A phone's way back is the panel's arrow, as it is on every page
// (task 103).
func (p *Project) renderImportDetails() app.UI {
	body := []app.UI{}
	lib, ok := p.libraryByID(p.importLibraryID)
	if !ok {
		body = append(body, app.Div().
			Attr("data-import-no-selection", "true").
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Text("Select a library to import its saved state."))
		return app.Div().
			Attr("data-imports-details", "true").
			Body(body...)
	}

	body = append(body, app.H3().
		Attr("data-import-details-name", lib.ID.String()).
		Style("margin", "0 0 4px 0").
		Text(lib.Name))
	if lib.Description != "" {
		body = append(body, app.P().
			Attr("data-import-details-description", "1").
			Style("margin", "0 0 8px 0").
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Text(lib.Description))
	}
		latestNumber := 0
		if len(p.importSavedStates) > 0 {
			latestNumber = p.importSavedStates[0].Number
		}
		latest := "never saved"
		if latestNumber > 0 {
			latest = fmt.Sprintf("latest saved state #%d", latestNumber)
		}
		body = append(body, app.Div().
			Attr("data-import-details-latest", strconv.Itoa(latestNumber)).
			Style("font-size", "11px").
			Style("color", "var(--text-muted)").
			Style("margin-bottom", "8px").
			Text(latest))

	imported, isImported := p.importOf(lib.ID)
	if isImported {
		state := []app.UI{
			app.Div().
				Attr("data-import-details-state", "imported").
				Attr("data-import-provenance", strconv.Itoa(imported.SavedStateNumber)).
				Style("font-size", "12px").
				Style("color", "var(--text)").
				Text("Imported: " + p.importProvenance(imported)),
		}
		if len(imported.Labels) > 0 {
			chips := make([]app.UI, len(imported.Labels))
			for i, label := range imported.Labels {
				chips[i] = savedstates.LabelChip(label)
			}
			state = append(state, app.Div().
				Style("display", "flex").
				Style("flex-wrap", "wrap").
				Style("gap", "4px").
				Style("margin-top", "2px").
				Body(chips...))
		}
		state = append(state, app.Div().
			Style("margin-top", "6px").
			Body(rowButton("Remove from imports", "error", true,
				"Exclude this library from the imports of the project",
				func(ctx app.Context) { p.changeImport(lib.ID, 0) },
				app.EventScope("import-remove/"+lib.ID.String())).
				Attr("data-import-remove", lib.ID.String())))
		body = append(body, app.Div().
			Style("margin-bottom", "8px").
			Body(state...))
	} else {
		body = append(body, app.Div().
			Attr("data-import-details-state", "not-imported").
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Style("margin-bottom", "8px").
			Text("Not imported: choose a saved state below."))
	}

	body = append(body, p.renderImportLabelFilter(), p.renderImportSavedStates(lib))

	return app.Div().
		Attr("data-imports-details", "true").
		Body(body...)
}

// renderImportLabelFilter is the details' header: the label the saved states
// of the Library are narrowed to. It never narrows the list of libraries. An
// Organization without labels has no filter and says so.
func (p *Project) renderImportLabelFilter() app.UI {
	switch {
	case !p.historyLabelsLoaded:
		return app.Div()
	case len(p.historyLabels) == 0:
		return app.Div().
			Attr("data-import-no-labels", "true").
			Style("margin-bottom", "8px").
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Text("No labels yet")
	}
	options := []app.UI{
		app.Option().Value("").Selected(p.importLabel == uuid.Nil).Text("All labels"),
	}
	for _, label := range p.historyLabels {
		options = append(options, app.Option().
			Value(label.ID.String()).
			Selected(label.ID == p.importLabel).
			Text(label.Name))
	}
	return app.Div().
		Attr("data-import-filter", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "6px").
		Style("margin-bottom", "8px").
		Body(
			app.Span().
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Text("Label:"),
			app.Select().
				Attr("data-import-label", "true").
				Style("font-size", "12px").
				Style("background", "var(--input-bg)").
				Style("color", "var(--text)").
				Style("border", "1px solid var(--border-input)").
				OnChange(func(ctx app.Context, e app.Event) {
					p.setImportLabel(ctx, uiutil.ParseID(ctx.JSSrc().Get("value").String()))
				}, app.EventScope("import-label")).
				Body(options...),
		)
}

// renderImportSavedStates is the opened library's saved states, newest first:
// each with its number, name, Author, time, labels and number of WidgetTypes,
// and the Import (a library not imported), Switch (another saved state) or
// Imported mark. A library without saved states says how to make one.
func (p *Project) renderImportSavedStates(lib apiv0.LibraryListResponse) app.UI {
	rows := []app.UI{}
	switch {
	case !p.importSavedStatesLoaded:
		rows = append(rows, app.P().Style("margin", "4px 0").Style("color", "var(--text-muted)").
			Text("Loading saved states…"))
	case len(p.importSavedStates) == 0 && p.importLabel != uuid.Nil:
		rows = append(rows, app.P().Style("margin", "4px 0").Text("No saved state carries this label."))
	case len(p.importSavedStates) == 0:
		rows = append(rows, app.P().
			Attr("data-import-no-saved-states", "true").
			Style("margin", "4px 0").
			Text("No saved states: save the library first."))
	default:
		for _, saved := range p.importSavedStates {
			rows = append(rows, p.renderImportSavedStateRow(lib, saved))
		}
	}
	return app.Div().
		Attr("data-import-saved-states", lib.ID.String()).
		Style("padding", "2px 6px").
		Style("background", "var(--bg-elevated)").
		Style("border", "1px solid var(--border)").
		Style("border-radius", "4px").
		Body(rows...)
}

// renderImportSavedStateRow is one saved state of the opened library: what it
// is, its labels and its one action.
func (p *Project) renderImportSavedStateRow(lib apiv0.LibraryListResponse, saved apiv0.SavedStateResponse) app.UI {
	number := strconv.Itoa(saved.Number)
	imported, hasImport := p.importOf(lib.ID)
	body := []app.UI{
		app.Strong().Text(fmt.Sprintf("#%d ", saved.Number)),
		app.Span().Text(saved.Title),
		app.Span().Style("margin-left", "8px").Style("color", "var(--text-muted)").
			Text(fmt.Sprintf("%s · %s · %d widget types", saved.Author,
				uiutil.FormatTime(saved.CreatedAt), saved.ContentCounts.WidgetTypes)),
	}
	if len(saved.Labels) > 0 {
		chips := make([]app.UI, len(saved.Labels))
		for i, label := range saved.Labels {
			chips[i] = savedstates.LabelChip(label)
		}
		body = append(body, app.Span().
			Style("display", "inline-flex").
			Style("flex-wrap", "wrap").
			Style("gap", "4px").
			Style("margin-left", "8px").
			Body(chips...))
	}
	var control app.UI
	switch {
	case hasImport && imported.SavedStateNumber == saved.Number:
		control = app.Span().
			Attr("data-import-current", number).
			Style("padding", "1px 7px").
			Style("font-size", "11px").
			Style("font-weight", "600").
			Style("color", "var(--accent)").
			Text("Imported")
	default:
		label := "Import"
		title := fmt.Sprintf("Import saved state %d of this library", saved.Number)
		if hasImport {
			label, title = "Switch", fmt.Sprintf("Switch the import to saved state %d", saved.Number)
		}
		libraryID, savedState := lib.ID, saved.Number
		control = rowButton(label, "ok", true, title,
			func(ctx app.Context) { p.changeImport(libraryID, savedState) },
			app.EventScope("import-saved-state/"+libraryID.String()+"/"+number)).
			Attr("data-import-saved-state-action", number)
	}
	return app.Div().
		Attr("data-import-saved-state", number).
		Style("display", "flex").
		Style("align-items", "center").
		Style("justify-content", "space-between").
		Style("gap", "8px").
		Style("padding", "4px 0").
		Body(
			app.Span().Style("min-width", "0").Body(body...),
			app.Span().Body(control),
		)
}
