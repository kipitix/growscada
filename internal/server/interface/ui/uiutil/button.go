package uiutil

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// ButtonLayout is the place a button sits in, which fixes its metrics: the
// rows of a page, a mode's slim header or a dialog (task 77).
type ButtonLayout string

const (
	// ButtonPage is an action of a page's row, e.g. the picker's
	// Open/Edit/Delete.
	ButtonPage ButtonLayout = "page"
	// ButtonBar is an action of a mode's header.
	ButtonBar ButtonLayout = "bar"
	// ButtonSmall is an action of a dialog or of a table's filter row: it
	// shares the row's width.
	ButtonSmall ButtonLayout = "small"
	// ButtonRow is an action of a row of a list, e.g. a saved state's Deploy or
	// a saved state's download.
	ButtonRow ButtonLayout = "row"
)

// Button renders one action: kind "accent", "error" or "" picks its palette,
// layout its metrics, title its hover text, and a disabled one is dimmed and
// does nothing. options go to the click handler: a button of a list gives it
// the row's identity, so a reused element does not keep the handler of the row
// it showed before (app.EventScope).
//
// The palette and the disabled state of every mode's buttons live here alone:
// the picker's page, the Library's and the Project's headers and dialogs, and
// the rows of their lists (task 77, task 80).
func Button(text, kind string, enabled bool, title string, layout ButtonLayout, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return ButtonWithContent(app.Text(text), kind, enabled, title, layout, onClick, options...)
}

// ButtonWithContent renders one action around custom content, such as a Journal
// row. It shares Button's palette, metric and disabled state; only the content
// and the handler belong to the caller.
func ButtonWithContent(content app.UI, kind string, enabled bool, title string, layout ButtonLayout, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return button(kind, enabled, title, layout, content, onClick, options...)
}

// IconButton is Button with an icon and no text: the picker's actions
// (task 82). The icon is the whole face of the button, so the title is its
// accessible name — a hover text alone does not give one — and a destructive
// action keeps its confirmation.
func IconButton(icon app.UI, kind string, enabled bool, title string, layout ButtonLayout, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return button(kind, enabled, title, layout, icon, onClick, options...).
		Attr("aria-label", title).
		// data-gs-icon gives every square action the one size of the app (task
		// 101): the theme's rule states it, so the size does not drift between
		// the panel, a field and a page.
		Attr("data-gs-icon", "1").
		Style("display", "inline-flex").
		Style("align-items", "center").
		Style("justify-content", "center").
		// An icon is the whole face: the size of the button comes from the
		// layout's CSS, never from the padding of a text button.
		Style("padding", "0")
}

// PanelBack is the way back to a mode's selection page (task 84): the arrow,
// whose title says where it goes, and the name of the entity shown beside it.
// A nil handler draws the name alone — a mode nothing wired has no page to
// return to.
func PanelBack(title, name string, onBack func(ctx app.Context, e app.Event)) app.UI {
	body := []app.UI{}
	if onBack != nil {
		body = append(body, PanelButton(IconBack(), true, title, onBack, app.EventScope("back")))
	}
	body = append(body, app.Span().
		Attr("data-editor-name", "true").
		Style("font-size", "13px").
		Style("font-weight", "600").
		Style("color", "var(--text)").
		// A long name is cut, never allowed to push the panel's actions out.
		Style("max-width", "260px").
		Style("overflow", "hidden").
		Style("text-overflow", "ellipsis").
		Style("white-space", "nowrap").
		Text(name))
	return app.Div().
		Attr("data-panel-back", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "6px").
		Body(body...)
}

// PanelBackArrow is the single way back of a mode's panel (task 91): the arrow
// alone, without the entity's name, which the navigation line above carries.
// A nil handler draws nothing — a mode nothing wired has no page to return to.
func PanelBackArrow(title string, onBack func(ctx app.Context, e app.Event)) app.UI {
	if onBack == nil {
		return app.Div()
	}
	return app.Div().
		Attr("data-panel-back", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Body(PanelButton(IconBack(), true, title, onBack, app.EventScope("back")))
}

// PageBar is the header of a Misc page (task 90): the way back with its hover
// text and the page's name, or the name alone when the page has no way back.
// It matches the panel of the Library and the Project: 13 px, weight 600 and a
// bottom border.
func PageBar(title, backTitle string, onBack func(ctx app.Context, e app.Event)) app.UI {
	content := app.UI(app.Span().
		Attr("data-page-title", "true").
		Style("font-size", "13px").
		Style("font-weight", "600").
		Text(title))
	if onBack != nil {
		content = PanelBack(backTitle, title, onBack)
	}
	return app.Div().
		Attr("data-page-bar", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "8px").
		Style("padding", "6px 10px").
		Style("border-bottom", "1px solid var(--border)").
		Body(content)
}

// BarDivider separates the groups of a mode's panel (task 84).
func BarDivider() app.UI {
	return app.Div().
		Style("width", "1px").
		Style("height", "18px").
		Style("background", "var(--border)")
}

// PanelButton is an icon action of a mode's panel (task 84): a 30 px square
// whose icon is the whole face and whose title is its accessible name, so the
// panel of the Library and the Project reads the same in both modes. The size
// is the one every action of the app shares (task 101).
func PanelButton(icon app.UI, enabled bool, title string, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return PanelButtonKind(icon, "", enabled, title, onClick, options...)
}

// PanelButtonKind is PanelButton in another palette: "accent" marks the page or
// the screen the mode is on, "ghost" is a quiet mark beside a field and "ok"
// one that applies a change (task 101).
func PanelButtonKind(icon app.UI, kind string, enabled bool, title string, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return IconButton(icon, kind, enabled, title, ButtonBar, onClick, options...).
		Style("width", "30px").
		Style("height", "30px").
		Style("flex-shrink", "0")
}

// PanelQuietButton is a panel action without a frame or a colour: the pencil of
// a field edited in place and the cross that drops the change (task 101).
func PanelQuietButton(icon app.UI, enabled bool, title string, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	return PanelButtonKind(icon, "ghost", enabled, title, onClick, options...)
}

// button renders one action around the content it shows.
func button(kind string, enabled bool, title string, layout ButtonLayout, content app.UI, onClick func(app.Context, app.Event), options ...app.EventOption) app.HTMLButton {
	border, bg, fg := buttonColors(kind)
	b := app.Button().
		Title(title).
		Attr("data-gs-button", "1").
		Style("border", "1px solid "+border).
		Style("border-radius", "4px").
		Style("background", bg).
		Style("color", fg).
		Style("box-sizing", "border-box").
		Body(content)
	dimmed := "0.5"
	// One metric for every action of the app (task 101): the same height and
	// type size in a panel, a dialog and a row, so a row of buttons reads as
	// one instrument. The layout only says where the button sits and how wide
	// it may grow.
	b = b.Style("min-height", "30px").Style("font-size", "12px").Style("line-height", "1.2")
	switch layout {
	case ButtonBar:
		b = b.Style("padding", "2px 8px")
		dimmed = "0.4"
	case ButtonSmall:
		b = b.Style("flex", "1").Style("padding", "2px 8px")
		dimmed = "0.4"
	case ButtonRow:
		b = b.Style("padding", "2px 8px")
		dimmed = "0.4"
	default:
		b = b.Style("padding", "2px 10px")
	}
	if !enabled {
		return b.Style("opacity", dimmed).Style("cursor", "default").Disabled(true)
	}
	return b.Style("cursor", "pointer").OnClick(onClick, options...)
}

// buttonColors is the palette of a button: its border, background and text.
// accent is the blue of the place shown and of the way forward, ok the green of
// an action that adds, saves or applies a change, error the red of a
// destructive one, ghost a quiet mark and anything else the neutral button of
// the way back and of Cancel (ADR 0027).
func buttonColors(kind string) (border, bg, fg string) {
	border, bg, fg = "var(--border-input)", "var(--bg-hover)", "var(--text)"
	switch kind {
	case "accent":
		border, bg, fg = "var(--accent-border)", "var(--accent-bg)", "var(--accent)"
	case "ok":
		border, bg, fg = "var(--ok-border)", "var(--ok-bg)", "var(--ok)"
	case "error":
		border, bg, fg = "var(--error-border)", "var(--error-bg)", "var(--error)"
	case "ghost":
		// An action that stays out of the way until it is looked at, e.g. the
		// pencil of a field edited in place (task 82).
		border, bg, fg = "transparent", "transparent", "var(--text-muted)"
	}
	return border, bg, fg
}
