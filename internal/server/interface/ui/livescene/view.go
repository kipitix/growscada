package livescene

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// View renders a Scene 1:1 with its background and Widgets fed by live Tag
// values. It is purely presentational: whoever owns it supplies the state.
//
// go-app re-renders the View when any exported field changes, so its owner
// should pass in Tags only those the Widgets read (SceneTags): a change of
// any other Tag then costs the View nothing.
type View struct {
	app.Compo
	Scene       apiv0.SceneResponse
	Widgets     []apiv0.WidgetResponse
	WidgetTypes map[uuid.UUID]apiv0.WidgetTypeCopyResponse // by ID
	Tags        map[uuid.UUID]apiv0.TagResponse            // by ID
	// Connected is false while the connection to the server is lost: a banner
	// is shown and every Widget is marked at least Uncertain.
	Connected bool
	// Theme is the UI theme ("light", "dark", "auto"). The colour of the
	// placeholder shown for a Widget without its WidgetType is read from the
	// page's CSS, so the View must re-render when it changes; the value itself
	// is not used. Widgets themselves are transparent, theme-independent.
	Theme string
	// PresenceEnabled turns on the iframe's raw hover/click bridge (Operation)
	// and lets Widgets take pointer events; History leaves it off.
	PresenceEnabled bool
	// OnPresence receives the raw transitions of the iframe bridge: hover_enter,
	// hover_leave and select with the Widget ID (nil means the Scene itself
	// when fired by the View). The server decides what is highlighted.
	OnPresence func(action string, widgetID *uuid.UUID)
	// Overlays are the active highlights of the Scene, by Widget ID: who
	// hovers and who selected each Widget. An empty map draws nothing.
	Overlays map[uuid.UUID]Highlight
	// SceneHover is the stack of authors hovering the Scene background itself.
	SceneHover []uiutil.PresenceAuthor

	// srcdocs caches the live document of each WidgetType (by ID): it depends
	// on the WidgetType only, not on Tag values.
	srcdocs map[uuid.UUID]cachedSrcdoc
}

// Highlight is the active highlight state of one Widget drawn by a View: the
// authors hovering it and the authors selecting it, already summarized per
// author.
type Highlight struct {
	Hovers     []uiutil.PresenceAuthor
	Selections []uiutil.PresenceAuthor
}

// cachedSrcdoc is a live document with what it was built from.
type cachedSrcdoc struct {
	htmlTemplate, script string
	presence             bool
	srcdoc               string
}

func (v *View) Render() app.UI {
	textMuted := uiutil.IframeTextMuted()

	// Rebuilt on every render from the WidgetTypes in use, so the entries of
	// deleted or unused types are dropped.
	cached := v.srcdocs
	v.srcdocs = make(map[uuid.UUID]cachedSrcdoc, len(cached))
	for _, w := range v.Widgets {
		wt, ok := v.WidgetTypes[w.TypeID]
		if !ok {
			continue
		}
		if _, done := v.srcdocs[wt.ID]; done {
			continue
		}
		c, ok := cached[wt.ID]
		if !ok || c.htmlTemplate != wt.HtmlTemplate || c.script != wt.Script || c.presence != v.PresenceEnabled {
			c = cachedSrcdoc{wt.HtmlTemplate, wt.Script, v.PresenceEnabled, uiutil.BuildLiveSrcdoc(wt.HtmlTemplate, wt.Script, v.PresenceEnabled)}
		}
		v.srcdocs[wt.ID] = c
	}

	canvas := app.Div().
		Style("position", "relative").
		Style("width", fmt.Sprintf("%dpx", v.Scene.Width)).
		Style("height", fmt.Sprintf("%dpx", v.Scene.Height)).
		Style("background-color", "var(--surface)").
		Style("flex-shrink", "0").
		// Centred while the Scene fits; once it does not, auto margins
		// collapse to 0 and it scrolls from its top-left corner unclipped.
		Style("margin", "auto").
		Style("overflow", "hidden")
	if v.PresenceEnabled && v.OnPresence != nil {
		canvas = canvas.
			OnMouseEnter(func(app.Context, app.Event) { v.OnPresence("hover_enter", nil) }).
			OnMouseLeave(func(app.Context, app.Event) { v.OnPresence("hover_leave", nil) }).
			// Returning from a Widget iframe (or moving across the background)
			// enters the Scene again; Operation deduplicates repeated Scene
			// hovers, so no mousemove is reported to the server.
			OnMouseMove(func(app.Context, app.Event) { v.OnPresence("hover_enter", nil) })
	}
	canvas = canvas.Body(v.layers(textMuted)...)

	return app.Div().
		Style("flex", "1").
		Style("min-height", "0").
		Style("display", "flex").
		Style("flex-direction", "column").
		Body(
			app.If(!v.Connected, func() app.UI {
				return app.Div().
					Attr("role", "alert").
					Style("flex-shrink", "0").
					Style("padding", "6px 12px").
					Style("background", "#c0392b").
					Style("color", "#fff").
					Style("font-size", "13px").
					Style("font-weight", "600").
					Text("No connection to the server — values may be out of date")
			}),
			// No padding: it would add scrollbars to a Scene that fits exactly.
			app.Div().
				Style("flex", "1").
				Style("min-height", "0").
				Style("display", "flex").
				Style("overflow", "auto").
				Style("background", "var(--bg-inset)").
				Body(canvas),
		)
}

// layers are the canvas's layers bottom to top: the Scene's background (the
// canvas's own colour when it has none), the Widgets.
func (v *View) layers(textMuted string) []app.UI {
	widgets := make([]app.UI, 0, len(v.Widgets))
	for _, w := range v.Widgets {
		widgets = append(widgets, v.renderWidget(w, textMuted))
	}
	layers := []app.UI{
		&uiutil.SceneBackground{HTML: v.Scene.BackgroundHTML},
		uiutil.SceneWidgetLayer(widgets),
	}
	if summary := uiutil.PresenceSummary(v.SceneHover); summary != "" {
		layers = append(layers, app.Div().
			Attr("data-presence-scene-hover", summary).
			Style("position", "absolute").
			Style("inset", "0").
			Style("box-sizing", "border-box").
			Style("border", "1px solid "+uiutil.AuthorColor(v.SceneHover[0].Name)).
			Style("pointer-events", "none").
			Style("z-index", "1000000"))
	}
	return layers
}

func (v *View) renderWidget(w apiv0.WidgetResponse, textMuted string) app.UI {
	var srcdoc, inputsJSON string
	quality := QualityBad
	if wt, ok := v.WidgetTypes[w.TypeID]; ok {
		srcdoc = v.srcdocs[wt.ID].srcdoc
		inputsJSON = uiutil.InputsJSON(WidgetInputs(w, wt, v.Tags))
		quality = WidgetQuality(w, wt, v.Tags, v.Connected)
	} else {
		// WidgetType not loaded yet or deleted — show the widget name instead.
		srcdoc = uiutil.BuildLiveSrcdoc(uiutil.WidgetNamePlaceholder(w.Name, textMuted), "", v.PresenceEnabled)
		inputsJSON = uiutil.InputsJSON(nil)
	}

	highlight := Highlight{}
	if v.Overlays != nil {
		highlight = v.Overlays[w.ID]
	}
	body := []app.UI{
		&widgetFrame{Srcdoc: srcdoc, InputsJSON: inputsJSON, WidgetID: w.ID, Presence: v.PresenceEnabled, OnPresence: v.OnPresence},
		renderQualityMarker(quality),
	}
	if layer := renderHighlight(highlight); layer != nil {
		body = append(body, layer)
	}
	return app.Div().
		Style("position", "absolute").
		Style("left", "0").
		Style("top", "0").
		Style("width", fmt.Sprintf("%dpx", w.Size.Width)).
		Style("height", fmt.Sprintf("%dpx", w.Size.Height)).
		Style("transform-origin", "0 0").
		Style("transform", w.TransformMatrix.CSS).
		Style("z-index", fmt.Sprint(w.Position.Z)).
		Body(body...)
}

// renderHighlight draws the server-owned presence highlight over one Widget:
// a noticeable border for a selection, a thin one for a hover, and up to
// three author labels plus "+N". The layer is transparent to pointers, so the
// Widget's own buttons keep working.
func renderHighlight(highlight Highlight) app.UI {
	if len(highlight.Hovers) == 0 && len(highlight.Selections) == 0 {
		return nil
	}
	layer := app.Div().
		Style("position", "absolute").
		Style("inset", "0").
		Style("box-sizing", "border-box").
		Style("pointer-events", "none").
		Style("z-index", "1")
	authors := highlight.Selections
	if len(authors) > 0 {
		border := "3px solid " + uiutil.AuthorColor(authors[0].Name)
		layer = layer.Style("border", border).
			Attr("data-presence-selection", uiutil.PresenceSummary(authors))
	} else {
		authors = highlight.Hovers
		layer = layer.Style("border", "1px solid "+uiutil.AuthorColor(authors[0].Name)).
			Attr("data-presence-hover", uiutil.PresenceSummary(authors))
	}
	layer = layer.Body(renderPresenceLabels(authors)...)
	return layer
}

// renderPresenceLabels stacks the author labels in the top-left corner of the
// object: on a wide screen up to three names plus "+N", and on a phone a
// counter whose details open the names on tap.
func renderPresenceLabels(authors []uiutil.PresenceAuthor) []app.UI {
	shown := authors
	extra := 0
	if len(shown) > 3 {
		extra = len(shown) - 3
		shown = shown[:3]
	}
	chips := presenceChips(shown)
	if extra > 0 {
		chips = append(chips, presenceChip(fmt.Sprintf("+%d", extra), "rgba(0,0,0,0.65)"))
	}
	desktop := app.Div().
		Attr("data-presence-labels", "true").
		Style("position", "absolute").
		Style("top", "0").
		Style("left", "0").
		Style("right", "0").
		Style("display", "flex").
		Style("flex-wrap", "wrap").
		Body(chips...)
	count := uiutil.PresenceCount(authors)
	compact := app.Details().
		Attr("data-presence-labels-compact", "true").
		Attr("data-presence-count", fmt.Sprint(count)).
		Style("display", "none").
		Style("position", "absolute").
		Style("top", "0").
		Style("left", "0").
		Style("pointer-events", "auto").
		Style("z-index", "2").
		Body(
			app.Summary().
				Style("display", "inline-block").
				Style("padding", "1px 5px").
				Style("border-radius", "3px").
				Style("font-size", "10px").
				Style("line-height", "14px").
				Style("font-weight", "600").
				Style("color", "#fff").
				Style("background", "rgba(0,0,0,0.65)").
				Style("cursor", "pointer").
				Text(fmt.Sprint(count)),
			app.Div().
				Style("display", "flex").
				Style("flex-wrap", "wrap").
				Body(presenceChips(authors)...),
		)
	return []app.UI{desktop, compact}
}

// presenceChips builds one coloured label per author.
func presenceChips(authors []uiutil.PresenceAuthor) []app.UI {
	chips := make([]app.UI, 0, len(authors))
	for _, author := range authors {
		label := author.Name
		if author.Count > 1 {
			label = fmt.Sprintf("%s ×%d", author.Name, author.Count)
		}
		chips = append(chips, presenceChip(label, uiutil.AuthorColor(author.Name)))
	}
	return chips
}

func presenceChip(label, background string) app.UI {
	return app.Span().
		Style("display", "inline-block").
		Style("padding", "1px 5px").
		Style("margin", "2px").
		Style("border-radius", "3px").
		Style("font-size", "10px").
		Style("line-height", "14px").
		Style("color", "#fff").
		Style("background", background).
		Text(label)
}

// renderQualityMarker overlays the Widget with its Quality: a yellow frame for
// Uncertain, a red frame and dimming for Bad, nothing for Good.
func renderQualityMarker(q Quality) app.UI {
	marker := app.Div().
		Attr("data-quality", string(q)).
		Style("position", "absolute").
		Style("inset", "0").
		Style("box-sizing", "border-box").
		Style("pointer-events", "none")
	switch q {
	case QualityUncertain:
		return marker.Style("border", "3px solid #f1c40f")
	case QualityBad:
		return marker.
			Style("border", "3px solid #e74c3c").
			Style("background", "rgba(0,0,0,0.45)")
	default:
		return marker
	}
}
