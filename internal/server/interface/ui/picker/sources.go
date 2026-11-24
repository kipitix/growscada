package picker

import (
	"context"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
)

// The LocalStorage keys of the selection, one per mode: the tab opens the
// entity under its key and the selection page keeps it there.
const (
	ProjectKey = "project:projectID"
	LibraryKey = "library:selectedLibrary"
)

// Badge texts of an entity's state (task 85_7): a Draft with changes its last
// saved state does not hold, one with a saved state, and one never saved.
const (
	StateUnsavedChanges = "Unsaved changes"
	StateSaved          = "saved"
	StateNeverSaved     = "never saved"
)

// NewProjectSource returns the selection page's server side for the Projects.
func NewProjectSource(client *apiclient.Client) Source { return projectSource{client: client} }

type projectSource struct{ client *apiclient.Client }

func (s projectSource) Title() string    { return "Projects" }
func (s projectSource) Singular() string { return "project" }
func (s projectSource) Plural() string   { return "projects" }

func (s projectSource) List(ctx context.Context) ([]Item, error) {
	list, err := s.client.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]Item, len(list))
	for i, p := range list {
		items[i] = Item{ID: p.ID, Name: p.Name, Description: p.Description, Version: p.Version}
		if p.HasUnsavedChanges {
			items[i].State, items[i].StateKind = StateUnsavedChanges, "unsaved"
		}
	}
	return items, nil
}

func (s projectSource) Detail(ctx context.Context, id uuid.UUID) (Item, error) {
	p, err := s.client.GetProject(ctx, id)
	if err != nil {
		return Item{}, err
	}
	item := Item{ID: p.ID, Name: p.Name, Description: p.Description, Version: p.Version}
	if p.HasUnsavedChanges {
		item.State, item.StateKind = StateUnsavedChanges, "unsaved"
	}
	return item, nil
}

func (s projectSource) Create(ctx context.Context, name, description string) (uuid.UUID, error) {
	created, err := s.client.CreateProject(ctx, apiv0.CreateProjectRequest{Name: name, Description: description})
	return created.ID, err
}

func (s projectSource) Update(ctx context.Context, id uuid.UUID, version int, name, description string) error {
	_, err := s.client.UpdateProject(ctx, id, apiv0.UpdateProjectRequest{Name: name, Description: &description, Version: version})
	return err
}

func (s projectSource) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := s.client.DeleteProject(ctx, id)
	return err
}

func (s projectSource) DeleteQuestion(name string) string {
	return "Delete project " + name + " with all its scenes, widgets and tags?"
}

// Order returns the project order of the person the server acts for: the IDs
// they placed, first to last, and the Version their next write states
// (task 83, ADR 0024).
func (s projectSource) Order(ctx context.Context) (Order, error) {
	order, err := s.client.ProjectOrder(ctx)
	if err != nil {
		return Order{}, err
	}
	return Order{IDs: order.ProjectIDs, Version: order.Version}, nil
}

// SetOrder stores the whole project order and returns the Version stored.
func (s projectSource) SetOrder(ctx context.Context, version int, ids []uuid.UUID) (int, error) {
	order, err := s.client.SetProjectOrder(ctx, version, ids)
	if err != nil {
		return 0, err
	}
	return order.Version, nil
}

// NewLibrarySource returns the selection page's server side for the Libraries.
func NewLibrarySource(client *apiclient.Client) Source { return librarySource{client: client} }

type librarySource struct{ client *apiclient.Client }

func (s librarySource) Title() string    { return "Libraries" }
func (s librarySource) Singular() string { return "library" }
func (s librarySource) Plural() string   { return "libraries" }

func (s librarySource) List(ctx context.Context) ([]Item, error) {
	list, err := s.client.ListLibraries(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]Item, len(list))
	for i, l := range list {
		items[i] = Item{ID: l.ID, Name: l.Name, Description: l.Description, Version: l.Version}
		if l.HasUnsavedChanges {
			items[i].State, items[i].StateKind = StateUnsavedChanges, "unsaved"
		}
	}
	return items, nil
}

func (s librarySource) Detail(ctx context.Context, id uuid.UUID) (Item, error) {
	l, err := s.client.GetLibrary(ctx, id)
	if err != nil {
		return Item{}, err
	}
	item := Item{ID: l.ID, Name: l.Name, Description: l.Description, Version: l.Version}
	item.State, item.StateKind = libraryState(l)
	return item, nil
}

// libraryState is a Library's state as its selection row shows it: unsaved
// changes first, then whether it has a saved state at all (task 85_7).
func libraryState(l apiv0.LibraryResponse) (text, kind string) {
	if l.HasUnsavedChanges {
		return StateUnsavedChanges, "unsaved"
	}
	if l.LatestSavedState > 0 {
		return StateSaved, "saved"
	}
	return StateNeverSaved, "new"
}

func (s librarySource) Create(ctx context.Context, name, description string) (uuid.UUID, error) {
	created, err := s.client.CreateLibrary(ctx, apiv0.CreateLibraryRequest{Name: name, Description: description})
	return created.ID, err
}

func (s librarySource) Update(ctx context.Context, id uuid.UUID, version int, name, description string) error {
	_, err := s.client.UpdateLibrary(ctx, id, apiv0.UpdateLibraryRequest{Name: name, Description: &description, Version: version})
	return err
}

func (s librarySource) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := s.client.DeleteLibrary(ctx, id)
	return err
}

func (s librarySource) DeleteQuestion(name string) string {
	return "Delete the library " + name + " with its Draft and saved states? A project that imports it, or a running Deployment that names one of its saved states, refuses the deletion."
}

// Order returns the library order of the person the server acts for: the IDs
// they placed, first to last, and the Version their next write states
// (task 81, ADR 0024).
func (s librarySource) Order(ctx context.Context) (Order, error) {
	order, err := s.client.LibraryOrder(ctx)
	if err != nil {
		return Order{}, err
	}
	return Order{IDs: order.LibraryIDs, Version: order.Version}, nil
}

// SetOrder stores the whole library order and returns the Version stored.
func (s librarySource) SetOrder(ctx context.Context, version int, ids []uuid.UUID) (int, error) {
	order, err := s.client.SetLibraryOrder(ctx, version, ids)
	if err != nil {
		return 0, err
	}
	return order.Version, nil
}
