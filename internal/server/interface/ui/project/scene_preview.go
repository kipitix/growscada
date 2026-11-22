package project

import (
	"fmt"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The preview of a Scene (task 101) ───────────────────────────────────────
//
// The details of a Scene show the whole Scene as Operation draws it — the
// background, the Widgets in their places, their rotation and the values they
// are fed — without the editor's dot grid, handles or selection. The Scene is
// kept at its own pixels and scaled down to the box: a Widget's iframe renders
// as it does on the canvas, and the box keeps the Scene's proportion.

const (
	// scenePreviewBoxID and scenePreviewFrameID name the box and the full-size
	// frame the component scales: one details page is mounted at a time.
	scenePreviewBoxID   = "scene-preview-box"
	scenePreviewFrameID = "scene-preview-frame"
)

// scenePreviewLayers draws the Scene as Operation does: its background under
// its Widgets.
func (p *Project) scenePreviewLayers(sc apiv0.SceneResponse) []app.UI {
	textMuted := uiutil.IframeTextMuted()
	widgets := make([]app.UI, 0, len(p.widgets))
	for _, w := range p.widgets {
		widgets = append(widgets, p.renderPreviewWidget(w, textMuted))
	}
	return []app.UI{
		&uiutil.SceneBackground{HTML: sc.BackgroundHTML},
		uiutil.SceneWidgetLayer(widgets),
	}
}

// widgetSrcdoc is the document of a Widget's preview: its WidgetType with the
// values the person simulates, or its name when the type is gone.
func (p *Project) widgetSrcdoc(w apiv0.WidgetResponse, textMuted string) string {
	if wt, ok := p.widgetTypeByID(w.TypeID); ok {
		return uiutil.BuildSrcdoc(wt.HtmlTemplate, wt.Script,
			uiutil.PreviewInputs(p.simInputs[w.ID], wt.InputPorts), wt.InputPorts,
			uiutil.SceneWidgetBackground)
	}
	return uiutil.BuildSrcdoc(uiutil.WidgetNamePlaceholder(w.Name, textMuted), "", nil, nil,
		uiutil.SceneWidgetBackground)
}

// renderPreviewWidget is a Widget on the Scene's preview: its place, its size
// and its rotation, with no handle and no pointer event.
func (p *Project) renderPreviewWidget(w apiv0.WidgetResponse, textMuted string) app.UI {
	wid := w.ID
	return app.Div().
		Attr("data-scene-preview-widget", wid.String()).
		Style("position", "absolute").
		Style("left", "0").
		Style("top", "0").
		Style("width", fmt.Sprintf("%dpx", w.Size.Width)).
		Style("height", fmt.Sprintf("%dpx", w.Size.Height)).
		Style("transform-origin", "0 0").
		Style("transform", widgetMatrixCSS(w)).
		Style("pointer-events", "none").
		Body(&widgetPreviewFrame{
			ID:     "scene-preview-" + wid.String(),
			Srcdoc: p.widgetSrcdoc(w, textMuted),
		})
}

// scenePreviewPane shows the Scene in the details. The frame keeps the Scene's
// own pixels and is scaled to the width of the box — on mount, after every
// render and on a resize of the window, which costs no render.
type scenePreviewPane struct {
	app.Compo
	Width, Height int
	Layers        []app.UI

	onResize app.Func
}

func (v *scenePreviewPane) Render() app.UI {
	width, height := v.Width, v.Height
	if width <= 0 || height <= 0 {
		width, height = 1920, 1080
	}
	return app.Div().
		ID(scenePreviewBoxID).
		Attr("data-scene-preview", "1").
		Style("position", "relative").
		Style("width", "100%").
		Style("max-width", "960px").
		Style("aspect-ratio", fmt.Sprintf("%d / %d", width, height)).
		Style("overflow", "hidden").
		Style("border", "1px solid var(--border)").
		Style("border-radius", "6px").
		Style("background", "var(--bg-inset)").
		Body(
			app.Div().
				ID(scenePreviewFrameID).
				Attr("data-scene-preview-frame", "1").
				Style("position", "absolute").
				Style("left", "0").
				Style("top", "0").
				Style("width", fmt.Sprintf("%dpx", width)).
				Style("height", fmt.Sprintf("%dpx", height)).
				Style("transform-origin", "0 0").
				Style("pointer-events", "none").
				Body(v.Layers...),
		)
}

func (v *scenePreviewPane) OnMount(ctx app.Context) {
	v.onResize = app.FuncOf(func(this app.Value, args []app.Value) any {
		v.scale()
		return nil
	})
	app.Window().Call("addEventListener", "resize", v.onResize)
	v.scale()
}

func (v *scenePreviewPane) OnUpdate(ctx app.Context) { v.scale() }

func (v *scenePreviewPane) OnDismount() {
	if v.onResize == nil {
		return
	}
	app.Window().Call("removeEventListener", "resize", v.onResize)
	v.onResize.Release()
	v.onResize = nil
}

// scale fits the full-size frame to the box: the box keeps the Scene's
// proportion, so dividing its width by the Scene's is the scale.
func (v *scenePreviewPane) scale() {
	if v.Width <= 0 {
		return
	}
	doc := app.Window().Get("document")
	box := doc.Call("getElementById", scenePreviewBoxID)
	frame := doc.Call("getElementById", scenePreviewFrameID)
	if !box.Truthy() || !frame.Truthy() {
		return
	}
	width := box.Get("clientWidth").Float()
	if width <= 0 {
		return
	}
	frame.Get("style").Set("transform", fmt.Sprintf("scale(%.6f)", width/float64(v.Width)))
}
