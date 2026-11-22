package draft

import (
	"context"
	"errors"
	"testing"

	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/library"
	"github.com/kipitix/growscada/internal/server/domain/project"
	"github.com/kipitix/growscada/internal/server/domain/scene"
	"github.com/kipitix/growscada/internal/server/domain/tag"
	"github.com/kipitix/growscada/internal/server/domain/version"
)

// tagUpdateLoader is the Loader of the Tag update tests: it answers the Tag and
// its Scenes, and ImportedWidgetType answers err.
type tagUpdateLoader struct {
	Loader
	bound  tag.Tag
	scenes []scene.Scene
	err    error
}

func (l tagUpdateLoader) Tag(context.Context, id.ID[tag.Tag]) (tag.Tag, error) {
	return l.bound, nil
}

func (l tagUpdateLoader) Scenes(context.Context) ([]scene.Scene, error) {
	return l.scenes, nil
}

func (l tagUpdateLoader) ImportedWidgetType(context.Context, id.ID[library.WidgetType]) (library.WidgetTypeCopy, error) {
	return library.WidgetTypeCopy{}, l.err
}

// boundTagFixture returns a Tag of a Project and a Scene whose Widget binds it
// at a port, with the WidgetType the Widget is of.
func boundTagFixture(t *testing.T) (tag.Tag, scene.Scene, id.ID[library.WidgetType]) {
	t.Helper()
	projectID := id.NewID[project.Project]()
	name, err := tag.NewTagName("speed")
	if err != nil {
		t.Fatalf("tag name: %v", err)
	}
	bound, err := tag.ReconstituteTag(id.NewID[tag.Tag](), projectID, name, tag.NoTagDescription(),
		tag.TagTypeInteger, tag.NoSupplier())
	if err != nil {
		t.Fatalf("reconstitute the tag: %v", err)
	}
	widgetTypeID := id.NewID[library.WidgetType]()
	portName, err := library.NewInputPortName("value")
	if err != nil {
		t.Fatalf("port name: %v", err)
	}
	widgetName, err := scene.NewWidgetName("gauge")
	if err != nil {
		t.Fatalf("widget name: %v", err)
	}
	size, err := library.NewSize(10, 10)
	if err != nil {
		t.Fatalf("widget size: %v", err)
	}
	origin, err := scene.NewOrigin(0, 0)
	if err != nil {
		t.Fatalf("widget origin: %v", err)
	}
	widget := scene.NewWidget(id.NewID[scene.Widget](), widgetName, scene.NewPosition(0, 0, 0),
		size, origin, scene.NewRotation(0), widgetTypeID, nil,
		[]scene.PortBinding{scene.NewPortBinding(portName, bound.ID())})
	sceneName, err := scene.NewSceneName("main")
	if err != nil {
		t.Fatalf("scene name: %v", err)
	}
	sceneSize, err := scene.NewSceneSize(100, 80)
	if err != nil {
		t.Fatalf("scene size: %v", err)
	}
	sc := scene.ReconstituteScene(id.NewID[scene.Scene](), projectID, sceneName, sceneSize,
		scene.NewBackgroundHTML("<div/>"), []scene.Widget{widget})
	return bound, sc, widgetTypeID
}

// tagUpdateSession is the Session of the Tag's Draft over loader.
func tagUpdateSession(bound tag.Tag, loader Loader) *Session {
	return NewSession(NewDraft(id.NewID[Draft](), ProjectScope(bound.ProjectID()),
		version.Committed[Draft](), version.Initial[Draft](), 0), loader)
}

// TestSession_UpdateTag_ReadErrorOfTheWidgetTypeStopsTheChange: a Scene that
// binds the Tag needs its WidgetType to learn which bindings the new TagType
// breaks; a read that fails is the write's failure, never a silent skip
// (task 102).
func TestSession_UpdateTag_ReadErrorOfTheWidgetTypeStopsTheChange(t *testing.T) {
	bound, sc, _ := boundTagFixture(t)
	readErr := errors.New("cannot read the widget type")
	session := tagUpdateSession(bound, tagUpdateLoader{bound: bound, scenes: []scene.Scene{sc}, err: readErr})

	if _, err := session.UpdateTag(context.Background(), bound.ID(), bound.Name(), bound.Description(),
		tag.TagTypeBoolean, tag.NoSupplier()); !errors.Is(err, readErr) {
		t.Errorf("a failed read of the WidgetType: %v, want %v", err, readErr)
	}
}

// TestSession_UpdateTag_AMissingWidgetTypeIsSkipped: a WidgetType the Project
// no longer imports leaves a binding already invalid, so a rename of the Tag
// does not fail over it; another reconciliation removes the binding
// (task 102).
func TestSession_UpdateTag_AMissingWidgetTypeIsSkipped(t *testing.T) {
	bound, sc, widgetTypeID := boundTagFixture(t)
	session := tagUpdateSession(bound, tagUpdateLoader{
		bound: bound, scenes: []scene.Scene{sc},
		err: id.NotFound(library.ErrWidgetTypeNotFound, widgetTypeID),
	})

	if _, err := session.UpdateTag(context.Background(), bound.ID(), bound.Name(), bound.Description(),
		tag.TagTypeBoolean, tag.NoSupplier()); err != nil {
		t.Errorf("an unimported WidgetType failed the change: %v", err)
	}
}
