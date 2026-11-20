package project

import (
	"fmt"
	"math"
	"strconv"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── Left column: Scenes, center: the canvas ──────────────────────────────────

// renderSceneList is the left column of the scenes screen (task 101): the
// Scenes of the Draft as rows — the handle of the person's order, the name, the
// size and the one shown lit — with Create in the header. It reads as the
// Library's list of WidgetTypes, so the two modes open the same way; Delete is
// on the page of the Scene, not beside every row.
func (p *Project) renderSceneList() app.UI {
	shown := p.shownScenes()
	rows := make([]app.UI, 0, len(shown)+1)
	for i, sc := range shown {
		rows = append(rows, p.renderSceneRow(i, sc))
	}
	if len(shown) == 0 {
		rows = append(rows, app.Div().
			Attr("data-scene-empty", "1").
			Style("padding", "8px 0").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No scenes yet: create one to get started."))
	}
	return app.Div().
		Attr("data-scenes-list", "true").
		Attr("data-scene", sceneDragRoot).
		Attr("data-dragging", uiutil.FlagAttr(p.draggingScene)).
		Style("--scene-list-width", fmt.Sprintf("%dpx", p.sceneListWidth)).
		Style("min-height", "0").
		Style("padding", "12px 10px").
		Body(
			app.Div().
				Attr("data-scenes-header", "true").
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "8px").
				Style("margin-bottom", "8px").
				Body(
					app.H2().
						Attr("data-scenes-title", "true").
						Style("margin", "0").
						Style("font-size", "13px").
						Style("font-weight", "600").
						Style("color", "var(--text)").
						Style("text-transform", "uppercase").
						Style("letter-spacing", "0.5px").
						Text("Scenes"),
					app.Div().Style("flex", "1"),
					uiutil.IconButton(uiutil.IconPlus(), "ok", p.content != nil,
						"Create a Scene", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { p.createScene(ctx) }).
						Attr("data-scene-create", "1"),
				),
			app.Div().
				Attr("data-scene-rows", "true").
				Attr("role", "listbox").
				Attr("aria-label", "Scenes").
				TabIndex(0).
				OnKeyDown(p.onScenesKey).
				Style("flex", "1").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				Body(rows...),
		)
}

// renderSceneRow is one Scene of the list: the handle its order is arranged by,
// its name and its size, the row lit while it is the one shown (task 101).
func (p *Project) renderSceneRow(index int, sc apiv0.SceneResponse) app.UI {
	id := sc.ID
	active := p.selectedSceneID == id
	// go-app keeps a handler of the same func literal on a reused element:
	// scoped by what the handlers capture, a row never acts on the Scene it
	// showed before the list changed.
	scope := id.String() + "/" + sc.Name + "/" + strconv.Itoa(index)

	var content app.UI
	if p.editingSceneID == id {
		content = app.Input().
			Attr("data-scene-name-input", "1").
			Type("text").
			Value(p.editingSceneName).
			Placeholder("Name").
			AutoFocus(true).
			Style("flex", "1").
			Style("min-width", "0").
			Style("box-sizing", "border-box").
			Style("padding", "5px 7px").
			Style("font-size", "14px").
			Style("border", "1px solid var(--accent)").
			Style("border-radius", "4px").
			Style("background", "var(--input-bg)").
			Style("color", "var(--text)").
			OnInput(func(ctx app.Context, e app.Event) {
				p.editingSceneName = ctx.JSSrc().Get("value").String()
			}, app.EventScope(scope+"/name")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.commitSceneEdit(ctx)
			}, app.EventScope(scope+"/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				switch e.Get("key").String() {
				case "Enter":
					p.commitSceneEdit(ctx)
				case "Escape":
					p.editingSceneID = uuid.Nil
					p.editingSceneName = ""
				}
			}, app.EventScope(scope+"/key"))
	} else {
		content = app.Div().
			Attr("data-scene-name", "1").
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Style("flex", "1").
			Style("min-width", "0").
			Body(
				app.Span().
					Style("font-size", "14px").
					Style("font-weight", "600").
					Style("overflow", "hidden").
					Style("text-overflow", "ellipsis").
					Style("white-space", "nowrap").
					Text(sc.Name),
				app.Span().
					Attr("data-scene-size", "1").
					Style("font-size", "11px").
					Style("color", "var(--text-muted)").
					Text(fmt.Sprintf("%d × %d", sc.Width, sc.Height)),
			)
	}

	body := []app.UI{}
	if p.sortableScenes() {
		body = append(body, p.renderSceneGrip(index, sc))
	} else {
		body = append(body, app.Span().Attr("data-scene-grip-space", "1"))
	}
	body = append(body, content)

	row := app.Div().
		Attr("data-scene-row", "1").
		Attr("data-scene-index", strconv.Itoa(index)).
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
			p.selectScene(ctx, id)
		}, app.EventScope(scope)).
		OnDblClick(func(ctx app.Context, e app.Event) {
			p.startEditingScene(id, sc.Name)
		}, app.EventScope(scope)).
		OnDragOver(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
		}).
		OnDrop(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			from := p.dragFromScene
			p.dragFromScene, p.draggingScene = -1, false
			if from >= 0 {
				p.moveScene(ctx, from, index)
			}
			ctx.Update()
		}, app.EventScope("drop-scene/"+id.String()+"/"+strconv.Itoa(index)))
	return row.Body(body...)
}

// renderSceneGrip is the handle a drag of the row starts on: the browser's own
// on a desktop screen, a pointer on a phone (task 101). Its click is not a
// click on the row, so a drag never opens the Scene.
func (p *Project) renderSceneGrip(index int, sc apiv0.SceneResponse) app.UI {
	id := sc.ID
	return app.Span().
		Attr("data-scene-grip", "1").
		Attr("title", "Drag to reorder").
		Draggable(true).
		OnClick(func(ctx app.Context, e app.Event) {
			e.StopImmediatePropagation()
		}, app.EventScope("grip-scene/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragStart(func(ctx app.Context, e app.Event) {
			p.dragFromScene, p.draggingScene = index, true
			data := e.Get("dataTransfer")
			data.Set("effectAllowed", "move")
			data.Call("setData", "text/plain", id.String())
			ctx.Update()
		}, app.EventScope("scene-drag-start/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragEnd(func(ctx app.Context, _ app.Event) {
			p.dragFromScene, p.draggingScene = -1, false
			ctx.Update()
		}, app.EventScope("scene-drag-end/"+id.String()+"/"+strconv.Itoa(index))).
		Body(uiutil.IconGrip())
}

// placeWidgetAt puts the armed WidgetType's Widget down where the canvas was
// clicked, centred on the point and kept inside the Scene, and reports whether
// a placement was armed (task 101).
func (p *Project) placeWidgetAt(ctx app.Context, e app.Event) bool {
	typeID := p.placingTypeID
	if typeID == uuid.Nil {
		return false
	}
	p.placingTypeID = uuid.Nil
	wt, ok := p.widgetTypeByID(typeID)
	if !ok {
		return true
	}
	w, h := 120, 60
	if wt.DefaultWidth > 0 {
		w = wt.DefaultWidth
	}
	if wt.DefaultHeight > 0 {
		h = wt.DefaultHeight
	}
	rect := e.Get("currentTarget").Call("getBoundingClientRect")
	sceneWidth, sceneHeight := p.sceneSize()
	x := e.Get("clientX").Float() - rect.Get("left").Float() - float64(w)/2
	y := e.Get("clientY").Float() - rect.Get("top").Float() - float64(h)/2
	x = math.Max(0, math.Min(x, sceneWidth-float64(w)))
	y = math.Max(0, math.Min(y, sceneHeight-float64(h)))
	p.createWidget(ctx, typeID, x, y)
	return true
}

func (p *Project) renderSceneCanvas() app.UI {
	if p.selectedSceneID == uuid.Nil {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Body(app.Text("Create a scene to get started"))
	}

	sceneWidth, sceneHeight := p.sceneSize()
	var backgroundHTML string
	if sc, ok := p.findScene(p.selectedSceneID); ok {
		backgroundHTML = sc.BackgroundHTML
	}

	layers := p.canvasLayers(backgroundHTML)

	// Determine overall canvas cursor from active drag mode.
	canvasCursor := "default"
	switch {
	case p.placingTypeID != uuid.Nil:
		canvasCursor = "crosshair"
	case p.draggingWidgetID != uuid.Nil:
		canvasCursor = "grabbing"
	case p.draggingOriginID != uuid.Nil:
		canvasCursor = "crosshair"
	case p.rotatingWidgetID != uuid.Nil:
		canvasCursor = "alias"
	case p.resizingWidgetID != uuid.Nil:
		canvasCursor = "se-resize"
	}

	canvas := app.Div().
		Style("position", "relative").
		Style("width", fmt.Sprintf("%.0fpx", sceneWidth)).
		Style("height", fmt.Sprintf("%.0fpx", sceneHeight)).
		Style("background-color", "var(--surface)").
		Style("flex-shrink", "0").
		Style("cursor", canvasCursor).
		// OnMouseMove / OnMouseUp are intentionally on the root Render() div
		// so drags are not clipped by the canvas boundary (especially on
		// smaller scenes like 1280×720 where the canvas is smaller than the
		// scroll viewport).
		OnMouseDown(func(ctx app.Context, e app.Event) {
			// A placement takes the press: the click puts the Widget down.
			if p.placingTypeID != uuid.Nil {
				return
			}
			// Any intentional mousedown on the canvas clears the post-drag
			// suppression flag so the subsequent click correctly deselects.
			p.dragJustEnded = false
			// A left press on the empty canvas starts a selection rectangle;
			// a Widget's overlay stops its own mousedown before this.
			if e.Get("button").Int() == 0 {
				e.PreventDefault()
				p.startMarquee(ctx, e)
			}
		}).
		OnClick(func(ctx app.Context, e app.Event) {
			// An armed placement puts its Widget down where the canvas was
			// clicked, centred on the point (task 101).
			if p.placeWidgetAt(ctx, e) {
				return
			}
			if p.dragJustEnded {
				p.dragJustEnded = false
				return
			}
			p.clearWidgetSelection(ctx)
		}).
		Body(layers...)

	return app.Div().
		Style("flex", "1").
		Style("min-height", "0").
		Style("overflow", "auto").
		Style("background", "var(--bg-inset)").
		Style("padding", "24px").
		Body(canvas)
}

// canvasLayers are the canvas's layers bottom to top: the Scene's background
// (the canvas's own colour when it has none), the editor's dot grid, the
// Widgets, the alignment guides of a body drag and the selection rectangle
// being dragged. The background, the grid and the guides let mouse events
// through to the canvas.
func (p *Project) canvasLayers(backgroundHTML string) []app.UI {
	textMuted := uiutil.IframeTextMuted()
	widgets := make([]app.UI, 0, len(p.widgets))
	for _, w := range p.widgets {
		widgets = append(widgets, p.renderWidget(w, textMuted))
	}
	layers := []app.UI{
		&uiutil.SceneBackground{HTML: backgroundHTML},
		renderCanvasGrid(),
		uiutil.SceneWidgetLayer(widgets),
	}
	if p.widgetsLoading() {
		layers = append(layers, p.renderWidgetsLoading())
	}
	if guides := p.renderDragGuides(); guides != nil {
		layers = append(layers, guides)
	}
	if p.marquee.active {
		layers = append(layers, p.renderMarquee())
	}
	return layers
}

// widgetsLoading reports whether the shown Scene's Widgets are being read and
// the canvas has none to draw yet: the Scene was just selected (task 61).
func (p *Project) widgetsLoading() bool {
	return p.widgets == nil && p.widgetsReloader.Loading()
}

// renderWidgetsLoading is the notice of a canvas whose Widgets are on their
// way: the Scene was just selected, and drawing the ones of the Scene left
// would be wrong.
func (p *Project) renderWidgetsLoading() app.UI {
	return app.Div().
		Attr("data-widgets-loading", "true").
		Style("position", "absolute").
		Style("inset", "0").
		Style("display", "flex").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("pointer-events", "none").
		Style("color", "var(--text-muted)").
		Style("font-size", "14px").
		Body(app.Text("Loading widgets…"))
}

// sceneSize is the selected Scene's canvas size in pixels: its own, or the
// canvas's default when the Scene states none.
func (p *Project) sceneSize() (width, height float64) {
	width, height = defaultSceneWidth, defaultSceneHeight
	if sc, ok := p.findScene(p.selectedSceneID); ok {
		if sc.Width > 0 {
			width = float64(sc.Width)
		}
		if sc.Height > 0 {
			height = float64(sc.Height)
		}
	}
	return width, height
}

// renderCanvasGrid renders the editor's dot grid over the Scene's background,
// so that it shows on any background. The dot is two-coloured on purpose (task
// 41): a light core inside a dark ring, one radial gradient each, so that at
// least one of the two contrasts with whatever is behind it — the core on a
// dark background, the ring on a light one. It therefore does not follow the
// theme, unlike every other colour of the UI.
func renderCanvasGrid() app.UI {
	return app.Div().
		Attr("data-canvas-grid", "true").
		Style("position", "absolute").
		Style("inset", "0").
		Style("background-image",
			"radial-gradient(circle, #f0f0f0 0, #f0f0f0 1px, transparent 1px), "+
				"radial-gradient(circle, #3c3c3c 0, #3c3c3c 1.75px, transparent 1.75px)").
		Style("background-size", "24px 24px").
		Style("pointer-events", "none")
}

// renderDragGuides draws the alignment guides of a body drag over the Widgets
// and under the selection rectangle: one 1 px line per snapped axis, the whole
// width or height of the canvas (task 41). Nothing is drawn while no axis is
// snapped, nor while Alt frees the drag.
func (p *Project) renderDragGuides() app.UI {
	guides := p.dragGuides
	if guides.vertical == nil && guides.horizontal == nil {
		return nil
	}
	lines := make([]app.UI, 0, 2)
	if guides.vertical != nil {
		lines = append(lines, app.Div().
			Attr("data-guide", "vertical").
			Style("position", "absolute").
			Style("left", fmt.Sprintf("%.1fpx", *guides.vertical)).
			Style("top", "0").
			Style("width", "1px").
			Style("height", "100%").
			Style("background", "var(--accent)"))
	}
	if guides.horizontal != nil {
		lines = append(lines, app.Div().
			Attr("data-guide", "horizontal").
			Style("position", "absolute").
			Style("top", fmt.Sprintf("%.1fpx", *guides.horizontal)).
			Style("left", "0").
			Style("width", "100%").
			Style("height", "1px").
			Style("background", "var(--accent)"))
	}
	return app.Div().
		Attr("data-guides", "true").
		Style("position", "absolute").
		Style("inset", "0").
		Style("pointer-events", "none").
		// Over every Widget (their z-index is the position's z), under the
		// selection rectangle.
		Style("z-index", "2147483645").
		Body(lines...)
}

// renderWidget renders a single widget element on the canvas using a CSS
// transformation matrix. When selected, overlay handles are shown:
//   - Orange circle: origin anchor (drag to move anchor within widget)
//   - Blue circle + line: rotation handle (drag to rotate)
//   - Blue square corner: SE resize handle (drag to resize)
func (p *Project) renderWidget(w apiv0.WidgetResponse, textMuted string) app.UI {
	wid := w.ID
	scope := wid.String() // go-app event scope
	isSelected := p.isWidgetSelected(wid)
	// The anchor, rotation and resize handles belong to the one Widget the
	// Widget properties page edits: a group has none (task 40).
	_, single := p.singleSelected()

	// Local pixel position of the origin anchor within the widget.
	ox := w.Origin.X * float64(w.Size.Width)
	oy := w.Origin.Y * float64(w.Size.Height)

	// ── Widget content: iframe preview + transparent drag overlay ───────────
	wt, wtOk := p.widgetTypeByID(w.TypeID)
	var srcdoc string
	if wtOk {
		srcdoc = uiutil.BuildSrcdoc(wt.HtmlTemplate, wt.Script, uiutil.PreviewInputs(p.simInputs[wid], wt.InputPorts), wt.InputPorts, uiutil.SceneWidgetBackground)
	} else {
		// Type not loaded yet or deleted — show widget name as a text fallback.
		srcdoc = uiutil.BuildSrcdoc(uiutil.WidgetNamePlaceholder(w.Name, textMuted), "", nil, nil, uiutil.SceneWidgetBackground)
	}

	content := app.Div().
		Style("position", "absolute").
		Style("inset", "0").
		Style("overflow", "hidden").
		Body(
			// Widget preview iframe — pointer-events:none so mouse hits overlay.
			&widgetPreviewFrame{
				ID:     widgetPreviewDOMID(wid),
				Srcdoc: srcdoc,
			},
			// Transparent overlay: captures drag/click for widget manipulation.
			app.Div().
				Style("position", "absolute").
				Style("inset", "0").
				Style("cursor", "move").
				Style("user-select", "none").
				OnMouseDown(func(ctx app.Context, e app.Event) {
					e.Call("stopPropagation")
					e.PreventDefault()
					// Shift/Ctrl/Cmd adds or removes the Widget without
					// dragging anything.
					if e.Get("shiftKey").Bool() || e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool() {
						p.toggleWidgetSelection(ctx, wid)
						return
					}
					p.pressWidget(ctx, e, wid)
				}, app.EventScope(scope)).
				OnClick(func(ctx app.Context, e app.Event) {
					e.Call("stopPropagation")
				}, app.EventScope(scope)),
			// Selection border overlay (pointer-events:none so it doesn't block drag).
			app.If(isSelected, func() app.UI {
				return app.Div().
					Style("position", "absolute").
					Style("inset", "0").
					Style("border", "2px solid var(--accent)").
					Style("pointer-events", "none").
					Style("box-sizing", "border-box")
			}),
		)

	bodyItems := []app.UI{content}

	// ── Selection handles (only when this one Widget is selected) ───────────
	if single && isSelected {
		// Rotation arm: vertical line from origin toward the rotation handle
		const rotHandleDist = 40.0 // px above origin in local space
		rotLine := app.Div().
			Style("position", "absolute").
			Style("left", fmt.Sprintf("%.1fpx", ox-1)).
			Style("top", fmt.Sprintf("%.1fpx", oy-rotHandleDist)).
			Style("width", "2px").
			Style("height", fmt.Sprintf("%.0fpx", rotHandleDist)).
			Style("background", "var(--accent)").
			Style("pointer-events", "none").
			Style("z-index", "1")

		// Rotation handle circle (above the origin in local space)
		rotHandle := app.Div().
			Style("position", "absolute").
			Style("left", fmt.Sprintf("%.1fpx", ox-8)).
			Style("top", fmt.Sprintf("%.1fpx", oy-rotHandleDist-8)).
			Style("width", "16px").
			Style("height", "16px").
			Style("background", "var(--accent)").
			Style("border", "2px solid var(--bg)").
			Style("border-radius", "50%").
			Style("cursor", "alias").
			Style("z-index", "3").
			Style("box-shadow", "0 1px 3px rgba(0,0,0,0.3)").
			OnMouseDown(func(ctx app.Context, e app.Event) {
				e.Call("stopPropagation")
				e.PreventDefault()

				cur, ok := p.findWidget(wid)
				if !ok {
					return
				}
				rotDeg := cur.Rotation.Degrees
				rad := rotDeg * math.Pi / 180
				sinA := math.Sin(rad)
				cosA := math.Cos(rad)

				// Compute origin position in client coordinates from handle rect.
				// The rotation handle is placed at local (ox, oy - rotHandleDist).
				// After the widget matrix transform, its client position is:
				//   handleClientX = (posX + ox + rotHandleDist*sinA) + canvasClientX
				//   handleClientY = (posY + oy - rotHandleDist*cosA) + canvasClientY
				// So: originClientX = handleClientX - rotHandleDist*sinA
				//     originClientY = handleClientY + rotHandleDist*cosA
				handleRect := e.Get("currentTarget").Call("getBoundingClientRect")
				handleCX := (handleRect.Get("left").Float() + handleRect.Get("right").Float()) / 2
				handleCY := (handleRect.Get("top").Float() + handleRect.Get("bottom").Float()) / 2

				p.rotOriginCliX = handleCX - rotHandleDist*sinA
				p.rotOriginCliY = handleCY + rotHandleDist*cosA
				p.rotStartAngle = math.Atan2(handleCY-p.rotOriginCliY, handleCX-p.rotOriginCliX)
				p.rotStartDeg = rotDeg
				p.rotatingWidgetID = wid
			}, app.EventScope(scope))

		// Origin handle: orange circle at anchor point
		originHandle := app.Div().
			Style("position", "absolute").
			Style("left", fmt.Sprintf("%.1fpx", ox-7)).
			Style("top", fmt.Sprintf("%.1fpx", oy-7)).
			Style("width", "14px").
			Style("height", "14px").
			Style("background", "#ff8c00").
			Style("border", "2px solid var(--bg)").
			Style("border-radius", "50%").
			Style("cursor", "crosshair").
			Style("z-index", "3").
			Style("box-shadow", "0 1px 3px rgba(0,0,0,0.3)").
			OnMouseDown(func(ctx app.Context, e app.Event) {
				e.Call("stopPropagation")
				e.PreventDefault()
				p.selectOnly(ctx, wid)
				p.draggingOriginID = wid
				p.originCliX = e.Get("clientX").Float()
				p.originCliY = e.Get("clientY").Float()
				if cur, ok := p.findWidget(wid); ok {
					p.originStartOX = cur.Origin.X
					p.originStartOY = cur.Origin.Y
					p.originStartPosX = cur.Position.X
					p.originStartPosY = cur.Position.Y
					p.originDragW = cur.Size.Width
					p.originDragH = cur.Size.Height
					p.originDragRotDeg = cur.Rotation.Degrees
				}
			}, app.EventScope(scope))

		// SE resize handle: small square at bottom-right corner
		resizeHandle := app.Div().
			Style("position", "absolute").
			Style("right", "0").
			Style("bottom", "0").
			Style("width", "12px").
			Style("height", "12px").
			Style("background", "var(--accent)").
			Style("border", "2px solid var(--bg)").
			Style("border-radius", "3px 0 4px 0").
			Style("cursor", "se-resize").
			Style("z-index", "3").
			OnMouseDown(func(ctx app.Context, e app.Event) {
				e.Call("stopPropagation")
				e.PreventDefault()
				p.resizingWidgetID = wid
				p.resizeStartCliX = e.Get("clientX").Float()
				p.resizeStartCliY = e.Get("clientY").Float()
				if cur, ok := p.findWidget(wid); ok {
					p.resizeStartW = cur.Size.Width
					p.resizeStartH = cur.Size.Height
					p.resizeStartDeg = cur.Rotation.Degrees
					p.resizeOriginX = cur.Origin.X
					p.resizeOriginY = cur.Origin.Y
					// Record canvas-space top-left corner so it stays anchored
					// during resize even when origin is not at (0,0) and widget
					// is rotated.
					rad := cur.Rotation.Degrees * math.Pi / 180
					cosA := math.Cos(rad)
					sinA := math.Sin(rad)
					startOx := cur.Origin.X * float64(cur.Size.Width)
					startOy := cur.Origin.Y * float64(cur.Size.Height)
					p.resizeStartE = cur.Position.X + startOx*(1-cosA) + sinA*startOy
					p.resizeStartF = cur.Position.Y - sinA*startOx + startOy*(1-cosA)
				}
			}, app.EventScope(scope))

		bodyItems = append(bodyItems, rotLine, rotHandle, originHandle, resizeHandle)
	}

	return app.Div().
		Style("position", "absolute").
		Style("left", "0").
		Style("top", "0").
		Style("width", fmt.Sprintf("%dpx", w.Size.Width)).
		Style("height", fmt.Sprintf("%dpx", w.Size.Height)).
		Style("transform-origin", "0 0").
		Style("transform", widgetMatrixCSS(w)).
		Style("z-index", fmt.Sprint(w.Position.Z)).
		Style("overflow", "visible").
		OnClick(func(ctx app.Context, e app.Event) {
			e.Call("stopPropagation")
		}, app.EventScope(scope)).
		Body(bodyItems...)
}
