package uiutil

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// ── The confirmation of an action (task 101, ADR 0027) ───────────────────────
//
// Every confirmation of the app reads the same: a modal window over the page —
// a dark backdrop and a centered panel — with the question, the longer
// explanation, the field a destructive action asks the entity's name in, the
// refusal of the server and the Confirm and Cancel buttons. The selection page
// of the Library and the Project drew it first; the labels, the Tags, a Widget,
// a Scene, a WidgetType and its ports follow it, and so do the loads and the
// Deploy that ask before they replace something.

// Confirm is one modal confirmation a page holds: what it asks, the name the
// action needs typed, and what its buttons do. A page fills the fields when it
// opens the confirmation and keeps owning what the buttons act on; Render draws
// the window, and the page adds it to its root so it stands over everything.
type Confirm struct {
	// Open shows the window; the other fields state what it asks.
	Open    bool
	Title   string // the question, the window's heading
	Message string // the longer explanation, empty for none
	// Name is the name the action asks to type; an empty one draws no field.
	Name  string
	Value string
	Error string
	// Busy disables the buttons while a request is in flight; Danger paints the
	// confirm button red and Forward blue, the green of a change otherwise.
	Busy    bool
	Danger  bool
	Forward bool
	// Label is the confirm button's text; empty means "Confirm".
	Label string

	OnInput   func(app.Context, string)
	OnConfirm func(app.Context)
	OnCancel  func(app.Context)
}

// Render draws the window, or nothing while it is closed.
func (c *Confirm) Render() app.UI {
	if !c.Open {
		return app.Div()
	}
	cancel := func(ctx app.Context, e app.Event) {
		e.Call("stopPropagation")
		if c.OnCancel != nil {
			c.OnCancel(ctx)
		}
	}
	title := app.H3().
		Attr("data-confirm-title", "1").
		Style("margin", "0 0 8px 0").
		Style("font-size", "15px").
		Text(c.Title)
	if c.Name != "" {
		// The deletion tests of the pages find the question by this name.
		title = title.Attr("data-delete-question", "1")
	}
	body := []app.UI{title}
	if c.Message != "" {
		body = append(body, app.Div().
			Attr("data-confirm-message", "1").
			Style("font-size", "12px").
			Style("color", "var(--text-2)").
			Style("white-space", "pre-wrap").
			Text(c.Message))
	}
	if c.Name != "" {
		hint := app.Div().
			Attr("data-delete-hint", "1").
			Style("margin-top", "10px").
			Style("font-size", "12px").
			Text(`Type "` + c.Name + `" to confirm:`)
		input := app.Input().
			Attr("data-delete-input", "1").
			Attr("id", "gs-confirm-name").
			Attr("name", "confirm-name").
			Type("text").
			Value(c.Value).
			Placeholder(c.Name).
			AutoFocus(true).
			Style("box-sizing", "border-box").
			Style("width", "100%").
			Style("padding", "6px 8px").
			Style("border", "1px solid var(--border-input)").
			Style("border-radius", "4px").
			Style("background", "var(--input-bg)").
			Style("color", "var(--text)").
			Style("font-size", "13px").
			OnInput(func(ctx app.Context, _ app.Event) {
				if c.OnInput != nil {
					c.OnInput(ctx, ctx.JSSrc().Get("value").String())
				}
			}, app.EventScope("confirm/input")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				switch e.Get("key").String() {
				case "Enter":
					if c.OnConfirm != nil {
						c.OnConfirm(ctx)
					}
				case "Escape":
					cancel(ctx, e)
				}
			}, app.EventScope("confirm/key"))
		body = append(body, hint, input)
	}
	if c.Error != "" {
		body = append(body, app.Div().
			Attr("data-delete-error", "1").
			Attr("role", "alert").
			Style("margin-top", "8px").
			Style("padding", "4px 8px").
			Style("font-size", "12px").
			Style("border", "1px solid var(--error-border)").
			Style("border-radius", "4px").
			Style("background", "var(--error-bg)").
			Style("color", "var(--error)").
			Text(c.Error))
	}
	label := c.Label
	if label == "" {
		label = "Confirm"
	}
	kind := "ok"
	switch {
	case c.Danger:
		kind = "error"
	case c.Forward:
		kind = "accent"
	}
	ok := Button(label, kind, !c.Busy, label, ButtonPage,
		func(ctx app.Context, e app.Event) {
			if c.OnConfirm != nil {
				c.OnConfirm(ctx)
			}
		}, app.EventScope("confirm/ok")).
		Attr("data-confirm-ok", "1")
	no := Button("Cancel", "", !c.Busy, "Close without doing it", ButtonPage,
		cancel, app.EventScope("confirm/cancel")).
		Attr("data-confirm-cancel", "1")
	if c.Name != "" {
		ok = ok.Attr("data-delete-confirm", "1")
		no = no.Attr("data-delete-cancel", "1")
	}
	body = append(body, app.Div().
		Style("display", "flex").
		Style("justify-content", "flex-end").
		Style("gap", "8px").
		Style("margin-top", "16px").
		Body(ok, no))

	dialog := app.Div().
		Attr("data-confirm-dialog", "1").
		Attr("role", "dialog").
		Attr("aria-modal", "true").
		Attr("aria-label", c.Title).
		Style("width", "100%").
		Style("max-width", "460px").
		Style("max-height", "80vh").
		Style("overflow-y", "auto").
		Style("box-sizing", "border-box").
		Style("padding", "16px").
		Style("border", "1px solid var(--border)").
		Style("border-radius", "8px").
		Style("background", "var(--bg-elevated)").
		Style("box-shadow", "0 12px 40px rgba(0,0,0,0.35)").
		Style("font-size", "13px").
		OnClick(func(ctx app.Context, e app.Event) { e.Call("stopPropagation") }).
		Body(body...)
	if c.Name != "" {
		dialog = dialog.Attr("data-delete-confirm-panel", "1")
	}
	return app.Div().
		Attr("data-confirm-backdrop", "1").
		Style("position", "fixed").
		Style("inset", "0").
		Style("z-index", "80").
		Style("display", "flex").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("padding", "16px").
		Style("background", "rgba(0, 0, 0, 0.45)").
		OnClick(cancel).
		Body(dialog)
}

// DeleteIconButton is the square trash that opens a confirmation: the same
// button on every page, red and 30 px like every icon of the app.
func DeleteIconButton(title string, enabled bool, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return IconButton(IconTrash(), "error", enabled, title, ButtonPage, onClick, options...)
}
