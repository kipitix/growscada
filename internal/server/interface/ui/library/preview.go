package library

import (
	"strings"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The live preview (task 95, task 96) ──────────────────────────────────────
//
// The preview is a panel of every screen of the type — the details and the
// four screens above them: on a desktop screen it stands on the right, its
// border dragged to the width the person keeps; on a phone it is a strip above
// the workspace, folded to a line by its chevron. It is built from the draft
// the screen edits, never from what the server applied, and a moment after the
// last change, so typing costs one document rather than one per keystroke. It
// never writes to the server.

// previewDelay is how long the preview waits after the last change of the
// draft before it rebuilds.
const previewDelay = 400 * time.Millisecond

// previewPane is the sandboxed iframe of the preview and the document it
// shows: OnUpdate takes the draft, and the document follows previewDelay after
// the last change. A change of the type shown rebuilds it at once, so the type
// opened shows its own page and not the one before it.
type previewPane struct {
	app.Compo
	TypeID string
	HTML   string
	Script string
	Ports  []apiv0.InputPort
	Inputs map[string]string

	srcdoc    string
	shownType string
	timer     *time.Timer
	// seq counts the waits: a wait that fires after a newer one started — or
	// after the type shown changed — is dropped, so it cannot put the document
	// of the type before it back.
	seq     uint64
	ctx     app.Context
	mounted bool
}

// desired is the document the draft describes now.
func (p *previewPane) desired() string {
	return uiutil.BuildSrcdoc(p.HTML, p.Script,
		uiutil.PreviewInputs(p.Inputs, p.Ports), p.Ports, uiutil.IframeBgColor())
}

func (p *previewPane) OnMount(ctx app.Context) {
	p.ctx, p.mounted = ctx, true
	p.shownType = p.TypeID
	p.srcdoc = p.desired()
	ctx.Update()
}

func (p *previewPane) OnUpdate(ctx app.Context) {
	if p.TypeID != p.shownType {
		p.shownType = p.TypeID
		p.stop()
		p.srcdoc = p.desired()
		return
	}
	p.schedule()
}

func (p *previewPane) OnDismount() {
	p.mounted = false
	p.stop()
}

// schedule rebuilds the document previewDelay after the draft last changed; a
// draft that comes back to the document shown stops the wait.
func (p *previewPane) schedule() {
	want := p.desired()
	p.stop()
	if want == p.srcdoc || !p.mounted {
		return
	}
	seq := p.seq
	p.timer = time.AfterFunc(previewDelay, func() {
		p.ctx.Dispatch(func(ctx app.Context) {
			if !p.mounted || seq != p.seq {
				return
			}
			p.srcdoc = want
			ctx.Update()
		})
	})
}

// stop drops the wait in flight; its seq makes a wait that already fired and
// queued its dispatch a stale one.
func (p *previewPane) stop() {
	p.seq++
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

func (p *previewPane) Render() app.UI {
	if strings.TrimSpace(p.HTML) == "" {
		return app.Div().
			Style("color", "var(--text-muted)").
			Style("font-size", "13px").
			Style("padding", "8px").
			Text("No HTML to preview.")
	}
	return &previewFrame{ID: "preview-iframe", Srcdoc: p.srcdoc}
}

// ── The panel ────────────────────────────────────────────────────────────────

// renderTypeSplit is the workspace of a screen beside its preview (task 95,
// task 96): the two panes of a desktop screen, and on a phone the strip above
// the workspace. Every screen of the type draws its content through it, so the
// preview is one panel and not one per screen.
func (l *Library) renderTypeSplit(content app.UI) app.UI {
	return app.Div().
		Attr("data-type-page", "true").
		Attr("data-type-split", "true").
		OnMouseMove(func(ctx app.Context, e app.Event) {
			if !l.preview.resizing {
				return
			}
			if e.Get("buttons").Int() == 0 {
				l.endPreviewResize(ctx)
				return
			}
			e.PreventDefault()
			dx := int(e.Get("clientX").Float() - l.preview.resizeStartX)
			width := l.preview.resizeStartWidth - dx
			if width < 160 {
				width = 160
			} else if width > 720 {
				width = 720
			}
			l.preview.width = width
			ctx.Update()
		}).
		OnMouseUp(func(ctx app.Context, _ app.Event) {
			l.endPreviewResize(ctx)
		}).
		Body(app.Style().Text(libraryCSS), content, l.renderPreviewDivider(), l.renderPreviewPanel())
}

// renderPreviewDivider is the border a desktop drag resizes the preview by.
func (l *Library) renderPreviewDivider() app.UI {
	return app.Div().
		Attr("data-type-preview-divider", "1").
		Attr("title", "Drag to resize the preview").
		OnMouseDown(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			l.preview.resizing = true
			l.preview.resizeStartX = e.Get("clientX").Float()
			l.preview.resizeStartWidth = l.preview.width
		})
}

// endPreviewResize ends the drag of the border and keeps the width the person
// left it at (task 95).
func (l *Library) endPreviewResize(ctx app.Context) {
	if !l.preview.resizing {
		return
	}
	l.preview.resizing = false
	ctx.LocalStorage().Set(previewWidthKey, l.preview.width)
	ctx.Update()
}

// renderPreviewPanel draws the preview: a panel of its own width on a desktop
// screen, a strip a phone folds with its chevron (task 96).
func (l *Library) renderPreviewPanel() app.UI {
	chevron := "▾"
	if l.preview.collapsed {
		chevron = "▸"
	}
	return app.Div().
		Attr("data-type-preview", "1").
		Attr("data-collapsed", uiutil.FlagAttr(l.preview.collapsed)).
		Style("width", itoa(l.preview.width)+"px").
		Body(
			app.Div().
				Attr("data-type-preview-header", "1").
				Body(
					app.H3().Style("margin", "0").Text("Preview"),
					app.Div().Style("flex", "1"),
					uiutil.Button(chevron, "", true,
						"Fold the preview", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { l.togglePreview(ctx) }).
						Attr("data-type-preview-toggle", "1"),
				),
			app.Div().
				Attr("data-type-preview-body", "1").
				Attr("data-collapsed", uiutil.FlagAttr(l.preview.collapsed)).
				Body(&previewPane{
					TypeID: l.selectedID.String(),
					HTML:   l.edit.html,
					Script: l.edit.script,
					// A snapshot, not the draft's own slice: a port renamed in
					// place changes no field the pane compares, so without the
					// copy the preview would keep the names it was built with
					// (task 97).
					Ports:  portsRequest(l.edit.ports),
					Inputs: l.selectedInputValues(),
				}),
		)
}

// togglePreview folds and unfolds the strip a phone shows; the state is kept
// for the next visit (task 96).
func (l *Library) togglePreview(ctx app.Context) {
	l.preview.collapsed = !l.preview.collapsed
	ctx.LocalStorage().Set(previewCollapsedKey, l.preview.collapsed)
	ctx.Update()
}
