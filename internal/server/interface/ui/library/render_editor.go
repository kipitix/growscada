package library

import (
	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The editors of the type's screens (task 97) ──────────────────────────────
//
// Three fragile components of go-app's patching live here, and the screens are
// built on them:
//
//   - valueSync keeps the value property of a textarea equal to the draft: a
//     textarea's value is its text content, and go-app never resets the
//     property when that text becomes empty, so a cleared or reverted editor
//     would keep showing the old text.
//   - inputDataField does the same for an Input Data field, whose value is an
//     attribute go-app drops when it is empty; without it a field would keep
//     the value of another type.
//   - previewFrame gives the sandboxed iframe its document through
//     uiutil.IframeSrcdoc, which reloads only when the document changed.

// inputDataField is a thin component wrapping a single Input Data text field.
// OnMount/OnUpdate explicitly set the DOM value property (not just the attribute)
// so that the displayed value clears correctly when switching between
// WidgetTypes. go-app's virtual DOM stores empty string as a missing attribute
// and removes the attribute via removeAttribute, which does NOT clear
// input.value in the browser — only assigning the property directly does.
type inputDataField struct {
	app.Compo
	FieldID     string
	Placeholder string
	Val         string
	PortName    string
	OnChange    func(app.Context, string)
	lastVal     string // tracks last written DOM value to skip redundant Defer calls
}

func (f *inputDataField) Render() app.UI {
	onChange := f.OnChange
	portName := f.PortName
	return app.Input().
		ID(f.FieldID).
		Attr("data-type-input-data", portName).
		Type("text").
		Placeholder(f.Placeholder).
		Value(f.Val).
		Style("width", "100%").
		Style("font-size", "12px").
		Style("padding", "3px 6px").
		Style("border", "1px solid var(--border-input)").
		Style("border-radius", "3px").
		Style("background", "var(--input-bg)").
		Style("color", "var(--text)").
		Style("box-sizing", "border-box").
		OnInput(func(ctx app.Context, e app.Event) {
			if onChange != nil {
				onChange(ctx, ctx.JSSrc().Get("value").String())
			}
		}, app.EventScope(portName))
}

func (f *inputDataField) setDOMValue(ctx app.Context) {
	fieldID := f.FieldID
	val := f.Val
	// Defer runs after the DOM patch cycle, so getElementById finds the element
	// with its already-updated id and we can set the value property directly.
	ctx.Defer(func(ctx app.Context) {
		elem := app.Window().Get("document").Call("getElementById", fieldID)
		if !elem.IsNull() && !elem.IsUndefined() {
			elem.Set("value", val)
		}
	})
}

func (f *inputDataField) OnMount(ctx app.Context) {
	f.lastVal = f.Val
	f.setDOMValue(ctx)
}

func (f *inputDataField) OnUpdate(ctx app.Context) {
	if f.Val == f.lastVal {
		return
	}
	f.lastVal = f.Val
	f.setDOMValue(ctx)
}

// previewFrame is a thin component that owns the sandboxed preview iframe;
// it gives the iframe Srcdoc through uiutil.IframeSrcdoc.
type previewFrame struct {
	app.Compo
	ID     string
	Srcdoc string
	doc    uiutil.IframeSrcdoc
}

func (p *previewFrame) Render() app.UI {
	return app.IFrame().
		ID(p.ID).
		Attr("sandbox", "allow-scripts").
		Attr("allowtransparency", "true").
		Style("display", "block").
		Style("width", "100%").
		Style("height", "100%").
		Style("border", "none").
		Style("background", "transparent")
}

func (p *previewFrame) OnMount(ctx app.Context)  { p.doc.Mount(p.JSValue(), p.Srcdoc) }
func (p *previewFrame) OnUpdate(ctx app.Context) { p.doc.Update(p.JSValue(), p.Srcdoc) }

// valueSync keeps the value property of the field with the given ID equal to
// Value. go-app renders a textarea's value as its text content and never resets
// the value property when that text becomes empty, so without this a cleared
// editor (deleted or empty widget type) keeps showing stale text; the size
// fields use it too, to show the server's numbers again when Esc reverts them.
type valueSync struct {
	app.Compo
	FieldID string
	Value   string
}

func (s *valueSync) Render() app.UI { return app.Span().Style("display", "none") }

func (s *valueSync) OnMount(ctx app.Context)  { s.sync() }
func (s *valueSync) OnUpdate(ctx app.Context) { s.sync() }

func (s *valueSync) sync() {
	el := app.Window().Get("document").Call("getElementById", s.FieldID)
	if el.Truthy() && el.Get("value").String() != s.Value {
		setDOMValue(s.FieldID, s.Value)
	}
}

// selectSync keeps the value of the select with the given ID equal to Value.
// go-app writes a select's options as they are patched, and a browser leaves
// the value on the first option when the chosen one gains its attribute after
// the select exists; without this a port's type would read "any" while the
// draft holds another hint.
type selectSync struct {
	app.Compo
	FieldID string
	Value   string
}

func (s *selectSync) Render() app.UI { return app.Span().Style("display", "none") }

func (s *selectSync) OnMount(ctx app.Context)  { s.sync() }
func (s *selectSync) OnUpdate(ctx app.Context) { s.sync() }

func (s *selectSync) sync() {
	el := app.Window().Get("document").Call("getElementById", s.FieldID)
	if el.Truthy() && el.Get("value").String() != s.Value {
		el.Set("value", s.Value)
	}
}

// setDOMValue gives the field with the given ID the value: go-app's patching of
// a value attribute never touches the property of a field the person typed in,
// so a field a key takes back says so itself.
func setDOMValue(fieldID, value string) {
	el := app.Window().Get("document").Call("getElementById", fieldID)
	if el.Truthy() {
		el.Set("value", value)
	}
}

// renderCodeField is the code editor of the HTML Template or the Script screen:
// a monospaced textarea filling the workspace, the tick and the cross of the
// field in its head, and the server's refusal under it. The blur of the field
// writes it, Esc puts the server's text back, and Ctrl/Cmd+Enter writes it
// without leaving the field, so a plain Enter stays a line break (task 96,
// task 97).
//
// The field carries the screen it edits in the scope of its handlers: go-app
// tells handlers apart by the code of their function, so the two screens, whose
// trees are the same shape, would keep the handlers of the one before them
// without it (task 97).
func (l *Library) renderCodeField(title, id string, screen typeScreen, value string, set func(string), commit, revert func(app.Context), refusal string) app.UI {
	scope := app.EventScope("type-code/" + string(screen))
	return app.Div().
		Attr("data-type-workspace", string(screen)).
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(
			app.Div().
				Attr("data-type-field-head", "1").
				Body(
					app.H3().Style("margin", "0").Text(title),
					app.Div().Style("flex", "1"),
					l.renderFieldActions("type-code/"+string(screen), "Apply the "+title, commit, revert),
				),
			app.Div().
				Style("flex", "1").
				Style("min-height", "0").
				Style("display", "flex").
				Style("flex-direction", "column").
				Body(
					app.Textarea().
						ID(id).
						Attr("data-type-code", string(screen)).
						Attr("aria-label", title).
						Attr("spellcheck", "false").
						Style("flex", "1").
						Style("resize", "none").
						Style("font-family", "monospace").
						Style("font-size", "13px").
						Style("line-height", "1.4").
						Style("background", "var(--input-bg)").
						Style("color", "var(--text)").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "3px").
						Style("padding", "6px 8px").
						Style("box-sizing", "border-box").
						Text(value).
						OnInput(func(ctx app.Context, _ app.Event) {
							set(ctx.JSSrc().Get("value").String())
							ctx.Update()
						}, scope).
						OnBlur(func(ctx app.Context, _ app.Event) {
							commit(ctx)
						}, scope).
						OnKeyDown(func(ctx app.Context, e app.Event) {
							key := e.Get("key").String()
							apply := (e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool())
							switch {
							case key == "Escape":
								e.PreventDefault()
								revert(ctx)
							case key == "Enter" && apply:
								e.PreventDefault()
								commit(ctx)
							}
						}, scope),
					&valueSync{FieldID: id, Value: value},
				),
			l.renderTypeError(refusal),
		)
}

// renderPortRow is one declared port, edited in place: its name, its type and
// its description, and the cross that removes it. Each field writes the whole
// list on its blur, Enter or change, and the typing before it reaches the
// preview, as every field of a screen does (task 96, task 97).
func (l *Library) renderPortRow(index int) app.UI {
	p := l.edit.ports[index]
	nameID := "port-name-" + itoa(index)
	descID := "port-description-" + itoa(index)
	// One element is the row: the CSS lays its fields out in a line, so a
	// wrapper around them would leave the cross of the row under them.
	return app.Div().
		Attr("data-type-port-row", itoa(index)).
		Attr("data-type-port", p.Name).
		Body(
			app.Input().
				Attr("data-type-port-field", "name").
				Attr("id", nameID).
				Attr("name", "port_name").
				Attr("aria-label", "Port name").
				Type("text").
				Value(p.Name).
				Placeholder("Port name (JS identifier)").
				OnInput(func(ctx app.Context, _ app.Event) {
					l.edit.ports[index].Name = ctx.JSSrc().Get("value").String()
					ctx.Update()
				}).
				OnBlur(func(ctx app.Context, _ app.Event) { l.commitPorts(ctx) }).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					switch e.Get("key").String() {
					case "Enter":
						l.commitPorts(ctx)
					case "Escape":
						l.revertPorts(ctx)
					}
				}),
			l.renderPortTypeSelect("port-type-"+itoa(index), p.TypeHint, func(v string) {
				l.edit.ports[index].TypeHint = v
			}),
			&selectSync{FieldID: "port-type-" + itoa(index), Value: p.TypeHint},
			app.Input().
				Attr("data-type-port-field", "description").
				Attr("id", descID).
				Attr("name", "port_description").
				Attr("aria-label", "Port description").
				Type("text").
				Value(p.Description).
				Placeholder("Description (optional)").
				OnInput(func(ctx app.Context, _ app.Event) {
					l.edit.ports[index].Description = ctx.JSSrc().Get("value").String()
					ctx.Update()
				}).
				OnBlur(func(ctx app.Context, _ app.Event) { l.commitPorts(ctx) }).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					switch e.Get("key").String() {
					case "Enter":
						l.commitPorts(ctx)
					case "Escape":
						l.revertPorts(ctx)
					}
				}),
			// The cross keeps the field from blurring: a write in flight would
			// take the removal for a second one and drop it.
			app.Div().
				OnMouseDown(func(ctx app.Context, e app.Event) { e.PreventDefault() }).
				Body(uiutil.IconButton(uiutil.IconClose(), "ghost", !l.savingField,
					"Remove this input port", uiutil.ButtonRow,
					func(ctx app.Context, _ app.Event) { l.removePort(ctx, index) }).
					Attr("data-type-port-remove", "1")),
			&valueSync{FieldID: nameID, Value: p.Name},
			&valueSync{FieldID: descID, Value: p.Description},
		)
}

// renderPortTypeSelect is the type hint of a port: a select whose change
// applies at once, since it is a complete edit of one field.
func (l *Library) renderPortTypeSelect(id, current string, set func(string)) app.UI {
	return app.Select().
		Attr("data-type-port-field", "type").
		Attr("id", id).
		Attr("aria-label", "Port type").
		Style("font-size", "12px").
		Style("padding", "3px 6px").
		Style("border", "1px solid var(--border-input)").
		Style("border-radius", "3px").
		Style("background", "var(--input-bg)").
		Style("color", "var(--text)").
		OnChange(func(ctx app.Context, _ app.Event) {
			set(ctx.JSSrc().Get("value").String())
			l.commitPorts(ctx)
		}).
		Body(portTypeOptions(current)...)
}

// renderAddPortForm is the form that appends a port: its button writes the list
// at once, and a name refused here sends nothing (task 96, task 97).
func (l *Library) renderAddPortForm() app.UI {
	disabled := l.selectedID == uuid.Nil || l.savingField
	return app.Div().
		Attr("data-type-port-add", "1").
		Body(
			app.Input().
				Attr("data-type-port-new", "name").
				Attr("id", "type-new-port-name").
				Attr("name", "new_port_name").
				Attr("aria-label", "New port name").
				Type("text").
				Placeholder("Port name (JS identifier)").
				Value(l.newPortName).
				Disabled(disabled).
				OnInput(func(ctx app.Context, _ app.Event) {
					l.newPortName = ctx.JSSrc().Get("value").String()
				}).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					if e.Get("key").String() == "Enter" {
						l.addPort(ctx)
					}
				}),
			app.Input().
				Attr("data-type-port-new", "description").
				Attr("aria-label", "New port description").
				Type("text").
				Placeholder("Description (optional)").
				Value(l.newPortDesc).
				Disabled(disabled).
				OnInput(func(ctx app.Context, _ app.Event) {
					l.newPortDesc = ctx.JSSrc().Get("value").String()
				}).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					if e.Get("key").String() == "Enter" {
						l.addPort(ctx)
					}
				}),
			l.renderPortTypeSelectNew(),
			&selectSync{FieldID: "type-new-port-type", Value: l.newPortType},
			// The button keeps a field from blurring first: the blur's write
			// would leave the add waiting behind it and drop it.
			app.Div().
				OnMouseDown(func(ctx app.Context, e app.Event) { e.PreventDefault() }).
				Body(uiutil.Button("+ Add Port", "", !disabled, "Add the input port above", uiutil.ButtonPage,
					func(ctx app.Context, _ app.Event) { l.addPort(ctx) }).
					Attr("data-type-port-add-button", "1")),
			&valueSync{FieldID: "type-new-port-name", Value: l.newPortName},
		)
}

// renderPortTypeSelectNew is the type hint of the port the form adds: its
// change touches no server, the button does.
func (l *Library) renderPortTypeSelectNew() app.UI {
	return app.Select().
		Attr("data-type-port-new", "type").
		Attr("id", "type-new-port-type").
		Attr("aria-label", "New port type").
		Disabled(l.selectedID == uuid.Nil || l.savingField).
		OnChange(func(ctx app.Context, _ app.Event) {
			l.newPortType = ctx.JSSrc().Get("value").String()
		}).
		Body(portTypeOptions(l.newPortType)...)
}

// portTypeOptions is what a port's type select offers: any first, then the
// TagTypes an input port accepts, the one the port holds selected (task 97).
func portTypeOptions(current string) []app.UI {
	options := make([]app.UI, 0, 4)
	for _, hint := range []string{"", "string", "boolean", "integer"} {
		option := app.Option().Value(hint).Text(uiutil.TypeHintLabel(hint))
		if hint == current {
			option = option.Attr("selected", "selected")
		}
		options = append(options, option)
	}
	return options
}

// inputDataPlaceholder is what an empty Input Data field suggests for the
// port's type: the value the script would receive (task 96).
func inputDataPlaceholder(typeHint string) string {
	switch typeHint {
	case "integer":
		return "0"
	case "boolean":
		return "true"
	case "string":
		return "hello"
	}
	return "value"
}
