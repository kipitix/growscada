package project

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// tokenSecretFieldID is the id of the secret's field: the window's mount and
// its Copy find the field by it.
const tokenSecretFieldID = "gs-token-secret"

// tokenSecretDialog is the window that shows the secret an Issue or a Rotate
// answered, once (task 66_2): the field read-only with its text selected, the
// Copy button and the warning that it is not shown again. The secret lives in
// the page's state and in this component alone, never in LocalStorage.
//
// It is a component for its mount: a field a render inserts does not take the
// browser's autofocus, so the window selects the secret itself when it stands.
type tokenSecretDialog struct {
	app.Compo
	secret  string
	onCopy  func(app.Context)
	onClose func(app.Context)
}

func (d *tokenSecretDialog) OnMount(ctx app.Context) {
	selectTokenSecret()
}

// selectTokenSecret focuses the secret's field and selects its text: it is
// read-only and is copied whole, by the Copy button or by hand.
func selectTokenSecret() {
	field := app.Window().GetElementByID(tokenSecretFieldID)
	if !field.Truthy() {
		return
	}
	field.Call("focus")
	field.Call("select")
}

func (d *tokenSecretDialog) Render() app.UI {
	return app.Div().
		Attr("data-token-secret", "1").
		Style("position", "fixed").
		Style("inset", "0").
		Style("z-index", "80").
		Style("display", "flex").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("padding", "16px").
		Style("background", "rgba(0, 0, 0, 0.45)").
		Body(
			app.Div().
				Attr("data-token-secret-dialog", "1").
				Attr("role", "dialog").
				Attr("aria-modal", "true").
				Attr("aria-label", "The Device Token").
				Style("width", "100%").
				Style("max-width", "460px").
				Style("box-sizing", "border-box").
				Style("padding", "16px").
				Style("border", "1px solid var(--border)").
				Style("border-radius", "8px").
				Style("background", "var(--bg-elevated)").
				Style("box-shadow", "0 12px 40px rgba(0,0,0,0.35)").
				Style("font-size", "13px").
				Body(
					app.H3().
						Style("margin", "0 0 8px 0").
						Style("font-size", "15px").
						Text("The Device Token"),
					app.Div().
						Style("font-size", "12px").
						Style("color", "var(--text-2)").
						Style("margin-bottom", "8px").
						Text("It is not shown again."),
					app.Input().
						Attr("data-token-secret-value", "1").
						Attr("id", tokenSecretFieldID).
						Type("text").
						Value(d.secret).
						ReadOnly(true).
						Style("box-sizing", "border-box").
						Style("width", "100%").
						Style("padding", "6px 8px").
						Style("font-size", "13px").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("background", "var(--input-bg)").
						Style("color", "var(--text)").
						OnFocus(func(ctx app.Context, e app.Event) {
							ctx.JSSrc().Call("select")
						}, app.EventScope("token-secret/focus")).
						OnClick(func(ctx app.Context, e app.Event) {
							ctx.JSSrc().Call("select")
						}, app.EventScope("token-secret/click")),
					app.Div().
						Style("display", "flex").
						Style("justify-content", "flex-end").
						Style("gap", "8px").
						Style("margin-top", "16px").
						Body(
							uiutil.Button("Copy", "ok", true,
								"Copy the token to the clipboard", uiutil.ButtonPage,
								func(ctx app.Context, _ app.Event) {
									if d.onCopy != nil {
										d.onCopy(ctx)
									}
								},
								app.EventScope("token-secret/copy")).
								Attr("data-token-secret-copy", "1"),
							uiutil.Button("Close", "", true,
								"Close; the token is not shown again", uiutil.ButtonPage,
								func(ctx app.Context, _ app.Event) {
									if d.onClose != nil {
										d.onClose(ctx)
									}
								},
								app.EventScope("token-secret/close")).
								Attr("data-token-secret-close", "1"),
						),
				),
		)
}
