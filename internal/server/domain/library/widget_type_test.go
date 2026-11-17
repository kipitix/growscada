package library

import (
	"testing"

	"github.com/kipitix/growscada/internal/server/domain/id"
)

func mustWidgetTypeID(t *testing.T) id.ID[WidgetType] {
	t.Helper()
	return id.NewID[WidgetType]()
}

func makeTestWidgetType(t *testing.T) WidgetType {
	t.Helper()
	anID := id.NewID[WidgetType]()
	name, _ := NewWidgetTypeName("gauge")
	htmlTemplate, _ := NewHtmlTemplate("<div class='gauge'></div>")
	script, _ := NewScript("function render(value) { return value; }")
	lang := ScriptLanguageJavaScript
	wt, err := ReconstituteWidgetType(anID, testLibraryID, name, NoWidgetTypeDescription(), htmlTemplate, script, lang, DefaultSize(), nil)
	if err != nil {
		t.Fatalf("makeTestWidgetType: %v", err)
	}
	return wt
}

func TestReconstituteWidgetType_FieldsAreSet(t *testing.T) {
	anID := id.NewID[WidgetType]()
	name, _ := NewWidgetTypeName("thermometer")
	description, _ := NewWidgetTypeDescription("Fluid temperature at the inflow")
	htmlTemplate, _ := NewHtmlTemplate("<div class='thermometer'></div>")
	script, _ := NewScript("function draw() {}")
	lang := ScriptLanguagePython
	size, _ := NewSize(120, 80)

	wt, err := ReconstituteWidgetType(anID, testLibraryID, name, description, htmlTemplate, script, lang, size, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if wt.ID() != anID {
		t.Errorf("ID mismatch: expected %v, got %v", anID, wt.ID())
	}
	if wt.Name() != name {
		t.Errorf("Name mismatch: expected %v, got %v", name, wt.Name())
	}
	if wt.Description() != description {
		t.Errorf("Description mismatch: expected %v, got %v", description, wt.Description())
	}
	if wt.HtmlTemplate() != htmlTemplate {
		t.Errorf("HtmlTemplate mismatch: expected %v, got %v", htmlTemplate, wt.HtmlTemplate())
	}
	if wt.Script() != script {
		t.Errorf("Script mismatch: expected %v, got %v", script, wt.Script())
	}
	if wt.ScriptLanguage() != lang {
		t.Errorf("ScriptLanguage mismatch: expected %v, got %v", lang, wt.ScriptLanguage())
	}
	if wt.DefaultSize() != size {
		t.Errorf("DefaultSize mismatch: expected %v, got %v", size, wt.DefaultSize())
	}
	if wt.LibraryID() != testLibraryID {
		t.Errorf("LibraryID mismatch: expected %v, got %v", testLibraryID, wt.LibraryID())
	}
}

func TestReconstituteWidgetType_String(t *testing.T) {
	wt := makeTestWidgetType(t)
	if wt.String() == "" {
		t.Error("expected non-empty String() output")
	}
}

// TestWidgetType_DescriptionIsPartOfTheDefinition checks that the description
// travels with the entity the way the rest of its definition does: created and
// replaced by Update, held by a copy, and compared by SameAs (task 94).
func TestWidgetType_DescriptionIsPartOfTheDefinition(t *testing.T) {
	anID := id.NewID[WidgetType]()
	name, _ := NewWidgetTypeName("gauge")
	description, _ := NewWidgetTypeDescription("Line pressure")
	html, _ := NewHtmlTemplate("<div></div>")
	script, _ := NewScript("function render(inputs) {}")

	wt, err := CreateWidgetType(anID, testLibraryID, name, description, html, script, ScriptLanguageJavaScript, DefaultSize(), nil)
	if err != nil {
		t.Fatalf("CreateWidgetType: %v", err)
	}
	if wt.Description() != description {
		t.Errorf("Description: expected %v, got %v", description, wt.Description())
	}
	if copyOf := CopyOf(wt); copyOf.Description() != description || !copyOf.SameAs(CopyOf(wt)) {
		t.Errorf("a copy must carry the description: %v", copyOf.Description())
	}

	cleared, err := wt.Update(name, NoWidgetTypeDescription(), html, script, ScriptLanguageJavaScript, DefaultSize(), nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !cleared.Description().IsEmpty() {
		t.Errorf("Update must replace the description, got %q", cleared.Description())
	}
	if copyOf := CopyOf(cleared); copyOf.SameAs(CopyOf(wt)) {
		t.Error("copies that differ only in the description are the same")
	}
	if wt.Description().IsEmpty() {
		t.Error("Update must not change the type it was called on")
	}
}

func TestReconstituteWidgetType_InvalidScriptLanguage_ReturnsError(t *testing.T) {
	name, _ := NewWidgetTypeName("gauge")
	htmlTemplate, _ := NewHtmlTemplate("<div></div>")
	script, _ := NewScript("function update(){}")

	_, err := ReconstituteWidgetType(id.NewID[WidgetType](), testLibraryID, name, NoWidgetTypeDescription(), htmlTemplate, script, ScriptLanguage{}, DefaultSize(), nil)
	if err == nil {
		t.Error("expected error for invalid script language, got nil")
	}
}

// testLibraryID is the Library of the tests' widget types.
var testLibraryID = id.NewID[Library]()
