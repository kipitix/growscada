// Package apiclient is a Go client of the GrowSCADA REST API, shared by
// everything that talks to the server from outside: growctl, the device
// simulator and the PWA UI (it builds for GOOS=js GOARCH=wasm too). It speaks
// the shapes of contract/api/v0 as they are: requests are marshalled from the
// apiv0 request types, responses and Problem Details are read tolerantly into
// the apiv0 response types (ADR 0005).
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/contract"
	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

var (
	// ErrNotFound matches (errors.Is) an error for a 404 response.
	ErrNotFound = errors.New("not found")
	// ErrConflict matches (errors.Is) an error for a 409 response.
	ErrConflict = errors.New("conflict")
	// ErrBadResponse matches (errors.Is) an error for a successful response
	// whose body cannot be read: the server answered, not as expected.
	ErrBadResponse = errors.New("cannot decode response")
)

// StatusError is a response with an unexpected HTTP status. Problem is the
// server's Problem Details; Problem.Status is always the response's status.
// Its message names the request, so a server URL pointing at the wrong place
// is easy to spot.
type StatusError struct {
	Method  string
	Problem apiv0.Problem
	msg     string
}

func (e *StatusError) Error() string { return e.msg }

// Is makes a 404 match ErrNotFound and a 409 match ErrConflict.
func (e *StatusError) Is(target error) bool {
	switch target {
	case ErrNotFound:
		return e.Problem.Status == http.StatusNotFound
	case ErrConflict:
		return e.Problem.Status == http.StatusConflict
	}
	return false
}

// Client talks to the GrowSCADA REST API. The client itself keeps no state
// between calls; its Options may (WarnOlderServer remembers what it warned
// about), so create one Client and reuse it.
type Client struct {
	baseURL         string
	httpClient      *http.Client
	onServerVersion func(contract.SchemaVersion)
	// deviceToken, when set, is sent as Authorization: Bearer <token> on every
	// request: the client acts as the Device the token names.
	deviceToken string
}

// Option configures a Client.
type Option func(*Client)

// OnServerVersion makes the client call f with the server API SchemaVersion
// stated by every response, an error response included. A response without
// the header, or with one that does not parse, does not call f. f runs on the
// goroutine of the call. Several such options (WarnOlderServer is one) are
// all called, in the order they were given.
func OnServerVersion(f func(contract.SchemaVersion)) Option {
	return func(c *Client) {
		prev := c.onServerVersion
		if prev == nil {
			c.onServerVersion = f
			return
		}
		c.onServerVersion = func(v contract.SchemaVersion) {
			prev(v)
			f(v)
		}
	}
}

// New creates a client for the server at baseURL (e.g. http://localhost:9090).
func New(baseURL string, httpClient *http.Client, opts ...Option) *Client {
	c := &Client{baseURL: strings.TrimRight(baseURL, "/"), httpClient: httpClient}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// WithDeviceToken returns a client of the same server whose every request
// authenticates as the Device the Device Token names
// (Authorization: Bearer gsc_dev_…). An empty token is no token: the returned
// client sends none. The receiver is left as it is, so the UI and growctl can
// share one client with the Gateway's.
func (c *Client) WithDeviceToken(token string) *Client {
	gateway := *c
	gateway.deviceToken = token
	return &gateway
}

// ── Projects ─────────────────────────────────────────────────────────────────

// ListProjects returns every live project of the server, in creation order.
func (c *Client) ListProjects(ctx context.Context) ([]apiv0.ProjectListResponse, error) {
	return c.getProjects(ctx, "/projects")
}

// FindProjectByName returns the project with the given name, or false if
// there is none.
func (c *Client) FindProjectByName(ctx context.Context, name string) (apiv0.ProjectResponse, bool, error) {
	projects, err := c.getProjects(ctx, "/projects?"+apiv0.ProjectsQueryName+"="+url.QueryEscape(name))
	if err != nil {
		return apiv0.ProjectResponse{}, false, err
	}
	// Match the name here as well: a server that does not know the filter
	// ignores it and returns every project.
	for _, p := range projects {
		if p.Name == name {
			return apiv0.ProjectResponse{ID: p.ID, Name: p.Name, Description: p.Description, Version: p.Version}, true, nil
		}
	}
	return apiv0.ProjectResponse{}, false, nil
}

// GetProject returns a project by ID. The error matches ErrNotFound if there
// is none (or it is deleted).
func (c *Client) GetProject(ctx context.Context, id uuid.UUID) (apiv0.ProjectResponse, error) {
	var resp apiv0.ProjectResponse
	err := c.do(ctx, http.MethodGet, apiv0.ProjectPath(id.String()), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateProject creates a project. The error matches ErrConflict if its name
// is taken.
func (c *Client) CreateProject(ctx context.Context, req apiv0.CreateProjectRequest) (apiv0.CreateProjectResponse, error) {
	var resp apiv0.CreateProjectResponse
	err := c.do(ctx, http.MethodPost, "/projects", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateProject renames a project, expecting req.Version to be its current
// version. The error matches ErrConflict if the version is stale or the name
// is taken.
func (c *Client) UpdateProject(ctx context.Context, id uuid.UUID, req apiv0.UpdateProjectRequest) (apiv0.UpdateProjectResponse, error) {
	var resp apiv0.UpdateProjectResponse
	err := c.do(ctx, http.MethodPut, apiv0.ProjectPath(id.String()), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteProject deletes a project with all its content and returns its last
// state. The project is gone at once; its content is removed after.
func (c *Client) DeleteProject(ctx context.Context, id uuid.UUID) (apiv0.ProjectResponse, error) {
	var resp apiv0.ProjectResponse
	err := c.do(ctx, http.MethodDelete, apiv0.ProjectPath(id.String()), nil, http.StatusOK, &resp)
	return resp, err
}

func (c *Client) getProjects(ctx context.Context, path string) ([]apiv0.ProjectListResponse, error) {
	var resp apiv0.GetProjectsResponse
	err := c.do(ctx, http.MethodGet, path, nil, http.StatusOK, &resp)
	return resp.Projects, err
}

// ProjectClient talks to the content of one project: its Tags, Scenes,
// Widgets and Library Imports, under the project's path (ADR 0006). A project that is gone makes
// every call fail with an error matching ErrNotFound.
type ProjectClient struct {
	c      *Client
	id     uuid.UUID
	prefix string
}

// Project returns the client of the content of the project id. It sends
// nothing: whether the project exists is learned with the first call.
func (c *Client) Project(id uuid.UUID) *ProjectClient {
	return &ProjectClient{c: c, id: id, prefix: apiv0.ProjectPath(id.String())}
}

// ID returns the project the client talks to.
func (p *ProjectClient) ID() uuid.UUID { return p.id }

func (p *ProjectClient) do(ctx context.Context, method, path string, body any, wantStatus int, out any) error {
	return p.c.do(ctx, method, p.prefix+path, body, wantStatus, out)
}

// doOneOf is do for a call that may answer with one of several statuses: the
// value of out is the same for each.
func (p *ProjectClient) doOneOf(ctx context.Context, method, path string, body any, out any, wantStatuses ...int) error {
	return p.c.doOneOf(ctx, method, p.prefix+path, body, out, wantStatuses...)
}

// ── Per-user settings ────────────────────────────────────────────────────────

// LibraryOrder returns the library order of the person the server acts for
// (task 81): the Version the next write states, and the IDs of the libraries
// they placed, first to last. Version 0 with no ID is a person who never
// reordered.
func (c *Client) LibraryOrder(ctx context.Context) (apiv0.LibraryOrderResponse, error) {
	var resp apiv0.LibraryOrderResponse
	err := c.do(ctx, http.MethodGet, apiv0.LibraryOrderPath, nil, http.StatusOK, &resp)
	return resp, err
}

// SetLibraryOrder stores the whole library order, stating the Version it was
// read at (0 when there was none). The error matches ErrConflict when another
// write came first: the newer order is never overwritten silently.
func (c *Client) SetLibraryOrder(ctx context.Context, version int, libraryIDs []uuid.UUID) (apiv0.LibraryOrderResponse, error) {
	// The request states library_ids as an array: a nil slice would marshal to
	// null, which the schema forbids and the server refuses.
	if libraryIDs == nil {
		libraryIDs = []uuid.UUID{}
	}
	var resp apiv0.LibraryOrderResponse
	err := c.do(ctx, http.MethodPut, apiv0.LibraryOrderPath, apiv0.SetLibraryOrderRequest{
		Version:    version,
		LibraryIDs: libraryIDs,
	}, http.StatusOK, &resp)
	return resp, err
}

// ProjectOrder returns the project order of the person the server acts for
// (task 83): the IDs they placed, first to last, and the Version their next
// write states. A person who never reordered is Version 0 and no ID.
func (c *Client) ProjectOrder(ctx context.Context) (apiv0.ProjectOrderResponse, error) {
	var resp apiv0.ProjectOrderResponse
	err := c.do(ctx, http.MethodGet, apiv0.ProjectOrderPath, nil, http.StatusOK, &resp)
	return resp, err
}

// SetProjectOrder stores the whole project order, stating the Version it was
// read at (0 when there was none), and returns the Version stored (task 83).
// A stale Version is ErrConflict.
func (c *Client) SetProjectOrder(ctx context.Context, version int, projectIDs []uuid.UUID) (apiv0.ProjectOrderResponse, error) {
	var resp apiv0.ProjectOrderResponse
	err := c.do(ctx, http.MethodPut, apiv0.ProjectOrderPath, apiv0.SetProjectOrderRequest{
		Version:    version,
		ProjectIDs: projectIDs,
	}, http.StatusOK, &resp)
	return resp, err
}

// WidgetTypeOrder returns the order of the WidgetTypes of one library the
// person the server acts for stated (task 99): the IDs they placed, first to
// last, and the Version their next write states. A person who never arranged
// this library is Version 0 and no ID.
func (c *Client) WidgetTypeOrder(ctx context.Context, libraryID uuid.UUID) (apiv0.WidgetTypeOrderResponse, error) {
	var resp apiv0.WidgetTypeOrderResponse
	err := c.do(ctx, http.MethodGet, apiv0.WidgetTypeOrderPath(libraryID.String()), nil, http.StatusOK, &resp)
	return resp, err
}

// SetWidgetTypeOrder stores the whole order of one library's WidgetTypes,
// stating the Version it was read at (0 when there was none), and returns the
// Version stored (task 99). A stale Version is ErrConflict: the newer order is
// never overwritten silently.
func (c *Client) SetWidgetTypeOrder(ctx context.Context, libraryID uuid.UUID, version int, widgetTypeIDs []uuid.UUID) (apiv0.WidgetTypeOrderResponse, error) {
	// The request states widget_type_ids as an array: a nil slice would
	// marshal to null, which the schema forbids and the server refuses.
	if widgetTypeIDs == nil {
		widgetTypeIDs = []uuid.UUID{}
	}
	var resp apiv0.WidgetTypeOrderResponse
	err := c.do(ctx, http.MethodPut, apiv0.WidgetTypeOrderPath(libraryID.String()), apiv0.SetWidgetTypeOrderRequest{
		Version:       version,
		WidgetTypeIDs: widgetTypeIDs,
	}, http.StatusOK, &resp)
	return resp, err
}

// SceneOrder returns the order of the Scenes of one project the person the
// server acts for stated (task 101): the IDs they placed, first to last, and
// the Version their next write states. A person who never arranged this
// project is Version 0 and no ID.
func (c *Client) SceneOrder(ctx context.Context, projectID uuid.UUID) (apiv0.SceneOrderResponse, error) {
	var resp apiv0.SceneOrderResponse
	err := c.do(ctx, http.MethodGet, apiv0.SceneOrderPath(projectID.String()), nil, http.StatusOK, &resp)
	return resp, err
}

// SetSceneOrder stores the whole order of one project's Scenes, stating the
// Version it was read at (0 when there was none), and returns the Version
// stored (task 101). A stale Version is ErrConflict: the newer order is never
// overwritten silently.
func (c *Client) SetSceneOrder(ctx context.Context, projectID uuid.UUID, version int, sceneIDs []uuid.UUID) (apiv0.SceneOrderResponse, error) {
	// The request states scene_ids as an array: a nil slice would marshal to
	// null, which the schema forbids and the server refuses.
	if sceneIDs == nil {
		sceneIDs = []uuid.UUID{}
	}
	var resp apiv0.SceneOrderResponse
	err := c.do(ctx, http.MethodPut, apiv0.SceneOrderPath(projectID.String()), apiv0.SetSceneOrderRequest{
		Version:  version,
		SceneIDs: sceneIDs,
	}, http.StatusOK, &resp)
	return resp, err
}

// TagOrder returns the order of the Tags of one project the person the server
// acts for stated (task 102): the IDs they placed, first to last, and the
// Version their next write states. A person who never arranged this project is
// Version 0 and no ID.
func (c *Client) TagOrder(ctx context.Context, projectID uuid.UUID) (apiv0.TagOrderResponse, error) {
	var resp apiv0.TagOrderResponse
	err := c.do(ctx, http.MethodGet, apiv0.TagOrderPath(projectID.String()), nil, http.StatusOK, &resp)
	return resp, err
}

// SetTagOrder stores the whole order of one project's Tags, stating the Version
// it was read at (0 when there was none), and returns the Version stored
// (task 102). A stale Version is ErrConflict: the newer order is never
// overwritten silently.
func (c *Client) SetTagOrder(ctx context.Context, projectID uuid.UUID, version int, tagIDs []uuid.UUID) (apiv0.TagOrderResponse, error) {
	// The request states tag_ids as an array: a nil slice would marshal to
	// null, which the schema forbids and the server refuses.
	if tagIDs == nil {
		tagIDs = []uuid.UUID{}
	}
	var resp apiv0.TagOrderResponse
	err := c.do(ctx, http.MethodPut, apiv0.TagOrderPath(projectID.String()), apiv0.SetTagOrderRequest{
		Version: version,
		TagIDs:  tagIDs,
	}, http.StatusOK, &resp)
	return resp, err
}

// ── Libraries ────────────────────────────────────────────────────────────────

// ListLibraries returns every live library of the server, in creation order.
func (c *Client) ListLibraries(ctx context.Context) ([]apiv0.LibraryListResponse, error) {
	return c.getLibraries(ctx, "/libraries")
}

// FindLibraryByName returns the library with the given name, or false if
// there is none.
func (c *Client) FindLibraryByName(ctx context.Context, name string) (apiv0.LibraryResponse, bool, error) {
	libraries, err := c.getLibraries(ctx, "/libraries?"+apiv0.LibrariesQueryName+"="+url.QueryEscape(name))
	if err != nil {
		return apiv0.LibraryResponse{}, false, err
	}
	for _, l := range libraries {
		if l.Name == name {
			return apiv0.LibraryResponse{ID: l.ID, Name: l.Name, Description: l.Description, Version: l.Version}, true, nil
		}
	}
	return apiv0.LibraryResponse{}, false, nil
}

// GetLibrary returns a library by ID. The error matches ErrNotFound if there
// is none (or it is deleted).
func (c *Client) GetLibrary(ctx context.Context, id uuid.UUID) (apiv0.LibraryResponse, error) {
	var resp apiv0.LibraryResponse
	err := c.do(ctx, http.MethodGet, apiv0.LibraryPath(id.String()), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateLibrary creates a library. The error matches ErrConflict if its name
// is taken.
func (c *Client) CreateLibrary(ctx context.Context, req apiv0.CreateLibraryRequest) (apiv0.CreateLibraryResponse, error) {
	var resp apiv0.CreateLibraryResponse
	err := c.do(ctx, http.MethodPost, "/libraries", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateLibrary renames a library, expecting req.Version to be its current
// version. The error matches ErrConflict if the version is stale or the name
// is taken.
func (c *Client) UpdateLibrary(ctx context.Context, id uuid.UUID, req apiv0.UpdateLibraryRequest) (apiv0.UpdateLibraryResponse, error) {
	var resp apiv0.UpdateLibraryResponse
	err := c.do(ctx, http.MethodPut, apiv0.LibraryPath(id.String()), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteLibrary deletes a library with its Draft and saved states and returns
// its last state. The error matches ErrConflict while a project imports it.
func (c *Client) DeleteLibrary(ctx context.Context, id uuid.UUID) (apiv0.LibraryResponse, error) {
	var resp apiv0.LibraryResponse
	err := c.do(ctx, http.MethodDelete, apiv0.LibraryPath(id.String()), nil, http.StatusOK, &resp)
	return resp, err
}

func (c *Client) getLibraries(ctx context.Context, path string) ([]apiv0.LibraryListResponse, error) {
	var resp apiv0.GetLibrariesResponse
	err := c.do(ctx, http.MethodGet, path, nil, http.StatusOK, &resp)
	return resp.Libraries, err
}

// LibraryClient talks to one library: the WidgetTypes of its Draft, its
// saved states and Discards, under the library's path. A library that is gone
// makes every call fail with an error matching ErrNotFound.
type LibraryClient struct {
	c      *Client
	id     uuid.UUID
	prefix string
}

// Library returns the client of the library id. It sends nothing.
func (c *Client) Library(id uuid.UUID) *LibraryClient {
	return &LibraryClient{c: c, id: id, prefix: apiv0.LibraryPath(id.String())}
}

// ID returns the library the client talks to.
func (l *LibraryClient) ID() uuid.UUID { return l.id }

func (l *LibraryClient) do(ctx context.Context, method, path string, body any, wantStatus int, out any) error {
	return l.c.do(ctx, method, l.prefix+path, body, wantStatus, out)
}

// doOneOf is do for a call that may answer with one of several statuses: the
// value of out is the same for each.
func (l *LibraryClient) doOneOf(ctx context.Context, method, path string, body any, out any, wantStatuses ...int) error {
	return l.c.doOneOf(ctx, method, l.prefix+path, body, out, wantStatuses...)
}

// ListWidgetTypes returns every WidgetType of the library's Draft.
func (l *LibraryClient) ListWidgetTypes(ctx context.Context) ([]apiv0.WidgetTypeResponse, error) {
	var resp apiv0.GetWidgetTypesResponse
	err := l.do(ctx, http.MethodGet, "/widget-types", nil, http.StatusOK, &resp)
	return resp.WidgetTypes, err
}

// GetWidgetType returns a WidgetType of the Draft by ID. The error matches
// ErrNotFound if there is none.
func (l *LibraryClient) GetWidgetType(ctx context.Context, id uuid.UUID) (apiv0.WidgetTypeResponse, error) {
	var resp apiv0.WidgetTypeResponse
	err := l.do(ctx, http.MethodGet, widgetTypePath(id), nil, http.StatusOK, &resp)
	return resp, err
}

// DraftState returns the Version of the library's Draft: what every write of
// its content states and every DTO of it carries (ADR 0016).
func (l *LibraryClient) DraftState(ctx context.Context) (apiv0.DraftStateResponse, error) {
	var resp apiv0.DraftStateResponse
	err := l.do(ctx, http.MethodGet, apiv0.DraftPath, nil, http.StatusOK, &resp)
	return resp, err
}

// DraftChanges returns the state of the library's DraftChange stack (ADR
// 0017), as the project's does.
func (l *LibraryClient) DraftChanges(ctx context.Context) (apiv0.DraftChangesResponse, error) {
	var resp apiv0.DraftChangesResponse
	err := l.do(ctx, http.MethodGet, apiv0.DraftChangesPath, nil, http.StatusOK, &resp)
	return resp, err
}

// UndoDraftChange undoes the change at the stack's position, stating version
// (0: the Version of the Draft the client reads now).
func (l *LibraryClient) UndoDraftChange(ctx context.Context, version int) (apiv0.DraftChangesResponse, error) {
	return l.draftChangeCommand(ctx, apiv0.DraftChangesUndoPath, version)
}

// RedoDraftChange redoes the change after the stack's position.
func (l *LibraryClient) RedoDraftChange(ctx context.Context, version int) (apiv0.DraftChangesResponse, error) {
	return l.draftChangeCommand(ctx, apiv0.DraftChangesRedoPath, version)
}

func (l *LibraryClient) draftChangeCommand(ctx context.Context, path string, stated int) (apiv0.DraftChangesResponse, error) {
	var resp apiv0.DraftChangesResponse
	version, err := l.draftVersionOf(ctx, stated)
	if err != nil {
		return resp, err
	}
	err = l.do(ctx, http.MethodPost, path, apiv0.DraftChangeCommandRequest{Version: version}, http.StatusOK, &resp)
	return resp, err
}

// draftVersionOf returns stated, or the Version of the library's Draft when
// the client states none.
func (l *LibraryClient) draftVersionOf(ctx context.Context, stated int) (int, error) {
	if stated != 0 {
		return stated, nil
	}
	state, err := l.DraftState(ctx)
	if err != nil {
		return 0, err
	}
	return state.Version, nil
}

// CreateWidgetType creates a WidgetType in the Draft. The error matches
// ErrConflict if its name is taken in the library or req.Version is stale.
func (l *LibraryClient) CreateWidgetType(ctx context.Context, req apiv0.CreateWidgetTypeRequest) (apiv0.CreateWidgetTypeResponse, error) {
	var resp apiv0.CreateWidgetTypeResponse
	version, err := l.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = l.do(ctx, http.MethodPost, "/widget-types", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateWidgetType replaces a WidgetType of the Draft, expecting req.Version
// to be the Version of the Draft the client saw. The error matches
// ErrConflict if the version is stale or the name taken.
func (l *LibraryClient) UpdateWidgetType(ctx context.Context, id uuid.UUID, req apiv0.UpdateWidgetTypeRequest) (apiv0.UpdateWidgetTypeResponse, error) {
	var resp apiv0.UpdateWidgetTypeResponse
	version, err := l.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = l.do(ctx, http.MethodPut, widgetTypePath(id), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteWidgetType removes a WidgetType from the Draft, stating the Version of
// the Draft the client saw, and returns its last state. It touches no project:
// they use the copies the saved state an import names holds.
func (l *LibraryClient) DeleteWidgetType(ctx context.Context, id uuid.UUID, version int) (apiv0.WidgetTypeResponse, error) {
	var resp apiv0.WidgetTypeResponse
	version, err := l.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = l.do(ctx, http.MethodDelete, withVersion(widgetTypePath(id), version), nil, http.StatusOK, &resp)
	return resp, err
}

func widgetTypePath(id uuid.UUID) string { return "/widget-types/" + id.String() }

// DraftState returns the Version of the project's Draft: what every content
// write states and every content DTO carries (ADR 0016).
func (p *ProjectClient) DraftState(ctx context.Context) (apiv0.DraftStateResponse, error) {
	var resp apiv0.DraftStateResponse
	err := p.do(ctx, http.MethodGet, apiv0.DraftPath, nil, http.StatusOK, &resp)
	return resp, err
}

// DraftChanges returns the state of the project's DraftChange stack (ADR 0017):
// its Version, whether an undo and a redo are possible and the description of
// each step.
func (p *ProjectClient) DraftChanges(ctx context.Context) (apiv0.DraftChangesResponse, error) {
	var resp apiv0.DraftChangesResponse
	err := p.do(ctx, http.MethodGet, apiv0.DraftChangesPath, nil, http.StatusOK, &resp)
	return resp, err
}

// UndoDraftChange undoes the change at the stack's position and returns the
// state after it, stating version (0: the Version of the Draft the client
// reads now). The error matches ErrConflict for an empty stack or a stale
// Version.
func (p *ProjectClient) UndoDraftChange(ctx context.Context, version int) (apiv0.DraftChangesResponse, error) {
	return p.draftChangeCommand(ctx, apiv0.DraftChangesUndoPath, version)
}

// RedoDraftChange redoes the change after the stack's position.
func (p *ProjectClient) RedoDraftChange(ctx context.Context, version int) (apiv0.DraftChangesResponse, error) {
	return p.draftChangeCommand(ctx, apiv0.DraftChangesRedoPath, version)
}

func (p *ProjectClient) draftChangeCommand(ctx context.Context, path string, stated int) (apiv0.DraftChangesResponse, error) {
	var resp apiv0.DraftChangesResponse
	version, err := p.draftVersionOf(ctx, stated)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodPost, path, apiv0.DraftChangeCommandRequest{Version: version}, http.StatusOK, &resp)
	return resp, err
}

// Discard resets the library's Draft to its last saved state in one transaction
// and returns the Draft's new state (task 72_5). The error matches ErrConflict
// if the library has no saved state.
func (l *LibraryClient) Discard(ctx context.Context) (apiv0.DiscardLibraryResponse, error) {
	var resp apiv0.DiscardLibraryResponse
	err := l.do(ctx, http.MethodPost, "/discard", nil, http.StatusOK, &resp)
	return resp, err
}

// LoadSavedState makes the library's Draft the content of a saved state (task 84),
// as a Project's LoadSavedState does. The error matches ErrNotFound for a number
// the library does not have.
func (l *LibraryClient) LoadSavedState(ctx context.Context, number int) (apiv0.LoadSavedStateResponse, error) {
	var resp apiv0.LoadSavedStateResponse
	err := l.do(ctx, http.MethodPost, apiv0.SavedStateLoadPathOf(number), nil, http.StatusOK, &resp)
	return resp, err
}

// ── Library Imports ─────────────────────────────────────────────────────────

// Imports returns the project's Library Imports, in the order they were added.
func (p *ProjectClient) Imports(ctx context.Context) ([]apiv0.LibraryImportResponse, error) {
	var resp apiv0.GetLibraryImportsResponse
	err := p.do(ctx, http.MethodGet, "/library-imports", nil, http.StatusOK, &resp)
	return resp.LibraryImports, err
}

// ImportLibrary imports the saved state req.SavedState of the library, adding the
// import or switching it; req.Version is the Version of the Draft the client
// saw. The error matches ErrConflict if the version is stale or the switch
// would leave Widgets without their WidgetType (the StatusError's Problem names
// them) and ErrNotFound for a saved state the library does not have.
func (p *ProjectClient) ImportLibrary(ctx context.Context, libraryID uuid.UUID, req apiv0.PutLibraryImportRequest) (apiv0.LibraryImportResponse, error) {
	var resp apiv0.LibraryImportResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.doOneOf(ctx, http.MethodPut, libraryImportPath(libraryID), req, &resp, http.StatusOK, http.StatusCreated)
	return resp, err
}

// RemoveImport removes the import of the library, stating the Version of the
// Draft the client saw. The error matches ErrConflict while Widgets of the
// project are of its WidgetTypes.
func (p *ProjectClient) RemoveImport(ctx context.Context, libraryID uuid.UUID, version int) (apiv0.LibraryImportResponse, error) {
	var resp apiv0.LibraryImportResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(libraryImportPath(libraryID), version), nil, http.StatusOK, &resp)
	return resp, err
}

// ImportImpact previews importing the saved state numbered savedState of the
// library; saved state 0 previews removing the import.
func (p *ProjectClient) ImportImpact(ctx context.Context, libraryID uuid.UUID, savedState int) (apiv0.ImportImpactResponse, error) {
	path := libraryImportPath(libraryID) + "/impact"
	if savedState != 0 {
		path += "?" + apiv0.LibraryImportImpactQuerySavedState + "=" + strconv.Itoa(savedState)
	}
	var resp apiv0.ImportImpactResponse
	err := p.do(ctx, http.MethodGet, path, nil, http.StatusOK, &resp)
	return resp, err
}

// ImportedWidgetTypes returns the WidgetTypes of every saved state the project
// imports: those its Widgets may be of.
func (p *ProjectClient) ImportedWidgetTypes(ctx context.Context) ([]apiv0.WidgetTypeCopyResponse, error) {
	var resp apiv0.GetImportedWidgetTypesResponse
	err := p.do(ctx, http.MethodGet, "/library-imports/widget-types", nil, http.StatusOK, &resp)
	return resp.WidgetTypes, err
}

func libraryImportPath(libraryID uuid.UUID) string { return "/library-imports/" + libraryID.String() }

// ── Tags ─────────────────────────────────────────────────────────────────────

// ListTags returns every tag of the project.
func (p *ProjectClient) ListTags(ctx context.Context) ([]apiv0.TagResponse, error) {
	return p.getTags(ctx, "/tags")
}

// ListTagsFiltered returns the tags selected by one GET /tags name filter
// (apiv0.TagsQueryName, TagsQueryNamePattern or TagsQueryNameRegex).
// A server that does not know the filter ignores it and returns every tag, so
// callers that must not widen the selection filter the result themselves.
func (p *ProjectClient) ListTagsFiltered(ctx context.Context, param, value string) ([]apiv0.TagResponse, error) {
	return p.getTags(ctx, "/tags?"+param+"="+url.QueryEscape(value))
}

// FindTagByName returns the tag of the project with the given name, or false
// if there is none.
func (p *ProjectClient) FindTagByName(ctx context.Context, name string) (apiv0.TagResponse, bool, error) {
	tags, err := p.ListTagsFiltered(ctx, apiv0.TagsQueryName, name)
	if err != nil {
		return apiv0.TagResponse{}, false, err
	}
	// Match the name here as well: a server that predates the ?name= filter
	// ignores it and returns every tag.
	for _, t := range tags {
		if t.Name == name {
			return t, true, nil
		}
	}
	return apiv0.TagResponse{}, false, nil
}

// GetTag returns a tag by ID. The error matches ErrNotFound if there is none.
func (p *ProjectClient) GetTag(ctx context.Context, id uuid.UUID) (apiv0.TagResponse, error) {
	var resp apiv0.TagResponse
	err := p.do(ctx, http.MethodGet, tagPath(id), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateTag creates a tag.
func (p *ProjectClient) CreateTag(ctx context.Context, req apiv0.CreateTagRequest) (apiv0.CreateTagResponse, error) {
	var resp apiv0.CreateTagResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPost, "/tags", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateTagDefinition changes a tag's definition — its name, description,
// type and supplier — stating the Version of the Draft the client saw
// (task 102). A stale Version is ErrConflict; a change of the type removes the
// port bindings the new type no longer satisfies.
func (p *ProjectClient) UpdateTagDefinition(ctx context.Context, id uuid.UUID, req apiv0.UpdateTagDefinitionRequest) (apiv0.UpdateTagDefinitionResponse, error) {
	var resp apiv0.UpdateTagDefinitionResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPut, tagPath(id), req, http.StatusOK, &resp)
	return resp, err
}

// SetTagValue writes a tag's value and quality — the latest write wins, no
// version is stated — and returns the seq the write took. The error matches
// ErrNotFound if the tag is gone.
func (p *ProjectClient) SetTagValue(ctx context.Context, id uuid.UUID, value, quality string) (int64, error) {
	var resp apiv0.UpdateTagResponse
	req := apiv0.UpdateTagRequest{Value: value, Quality: quality}
	if err := p.do(ctx, http.MethodPatch, tagPath(id)+"/value", req, http.StatusOK, &resp); err != nil {
		return 0, err
	}
	return resp.Seq, nil
}

// DeleteTag deletes a tag by ID, stating the Version of the Draft the client
// saw, and returns its last state. The error matches ErrNotFound if it is
// already gone, ErrConflict if the version is stale.
func (p *ProjectClient) DeleteTag(ctx context.Context, id uuid.UUID, version int) (apiv0.TagResponse, error) {
	var resp apiv0.TagResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(tagPath(id), version), nil, http.StatusOK, &resp)
	return resp, err
}

func (p *ProjectClient) getTags(ctx context.Context, path string) ([]apiv0.TagResponse, error) {
	var resp apiv0.GetTagsResponse
	err := p.do(ctx, http.MethodGet, path, nil, http.StatusOK, &resp)
	return resp.Tags, err
}

func tagPath(id uuid.UUID) string { return "/tags/" + id.String() }

// ── Devices ──────────────────────────────────────────────────────────────────

// ListDevices returns the Devices of the project, in creation order.
func (p *ProjectClient) ListDevices(ctx context.Context) ([]apiv0.DeviceResponse, error) {
	var resp apiv0.GetDevicesResponse
	err := p.do(ctx, http.MethodGet, "/devices", nil, http.StatusOK, &resp)
	return resp.Devices, err
}

// GetDevice returns a Device by ID. The error matches ErrNotFound if there is
// none.
func (p *ProjectClient) GetDevice(ctx context.Context, id uuid.UUID) (apiv0.DeviceResponse, error) {
	var resp apiv0.DeviceResponse
	err := p.do(ctx, http.MethodGet, devicePath(id), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateDevice creates a Device in the Draft.
func (p *ProjectClient) CreateDevice(ctx context.Context, req apiv0.CreateDeviceRequest) (apiv0.CreateDeviceResponse, error) {
	var resp apiv0.CreateDeviceResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPost, "/devices", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateDevice replaces a Device, expecting req.Version to be the Draft's
// current Version. The error matches ErrConflict if it is stale.
func (p *ProjectClient) UpdateDevice(ctx context.Context, id uuid.UUID, req apiv0.UpdateDeviceRequest) (apiv0.UpdateDeviceResponse, error) {
	var resp apiv0.UpdateDeviceResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPut, devicePath(id), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteDevice deletes a Device by ID, stating the Version of the Draft the
// client saw, and returns its last state. The Device Token of the Device
// stays: a token is not content (ADR 0004).
func (p *ProjectClient) DeleteDevice(ctx context.Context, id uuid.UUID, version int) (apiv0.DeviceResponse, error) {
	var resp apiv0.DeviceResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(devicePath(id), version), nil, http.StatusOK, &resp)
	return resp, err
}

func devicePath(id uuid.UUID) string { return "/devices/" + id.String() }

// ── Environments ─────────────────────────────────────────────────────────────

// ListEnvironments returns the Environments of the project, in creation order.
func (p *ProjectClient) ListEnvironments(ctx context.Context) ([]apiv0.EnvironmentResponse, error) {
	var resp apiv0.GetEnvironmentsResponse
	err := p.do(ctx, http.MethodGet, "/environments", nil, http.StatusOK, &resp)
	return resp.Environments, err
}

// GetEnvironment returns an Environment by ID. The error matches ErrNotFound
// if there is none.
func (p *ProjectClient) GetEnvironment(ctx context.Context, id uuid.UUID) (apiv0.EnvironmentResponse, error) {
	var resp apiv0.EnvironmentResponse
	err := p.do(ctx, http.MethodGet, environmentPath(id), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateEnvironment creates an Environment in the Draft.
func (p *ProjectClient) CreateEnvironment(ctx context.Context, req apiv0.CreateEnvironmentRequest) (apiv0.CreateEnvironmentResponse, error) {
	var resp apiv0.CreateEnvironmentResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPost, "/environments", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateEnvironment replaces an Environment, expecting req.Version to be the
// Draft's current Version. The error matches ErrConflict if it is stale.
func (p *ProjectClient) UpdateEnvironment(ctx context.Context, id uuid.UUID, req apiv0.UpdateEnvironmentRequest) (apiv0.UpdateEnvironmentResponse, error) {
	var resp apiv0.UpdateEnvironmentResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPut, environmentPath(id), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteEnvironment deletes an Environment by ID, stating the Version of the
// Draft the client saw, and returns its last state. An Environment that still
// holds the pairs of its Devices is not deleted (409).
func (p *ProjectClient) DeleteEnvironment(ctx context.Context, id uuid.UUID, version int) (apiv0.EnvironmentResponse, error) {
	var resp apiv0.EnvironmentResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(environmentPath(id), version), nil, http.StatusOK, &resp)
	return resp, err
}

// ListEnvironmentDevices returns the Devices of an Environment with their
// connection parameters, in creation order.
func (p *ProjectClient) ListEnvironmentDevices(ctx context.Context, environmentID uuid.UUID) ([]apiv0.EnvironmentDeviceResponse, error) {
	var resp apiv0.GetEnvironmentDevicesResponse
	err := p.do(ctx, http.MethodGet, environmentPath(environmentID)+"/devices", nil, http.StatusOK, &resp)
	return resp.Devices, err
}

// PutEnvironmentDevice sets the connection parameters of the pair
// (Environment, Device): it adds the pair when the Environment does not hold
// the Device (201) and changes it otherwise (200), stating req.Version — the
// Version of the Draft the client saw. The error matches ErrConflict if the
// Version is stale.
func (p *ProjectClient) PutEnvironmentDevice(ctx context.Context, environmentID, deviceID uuid.UUID, req apiv0.UpdateEnvironmentDeviceRequest) (apiv0.EnvironmentDeviceResponse, error) {
	var resp apiv0.EnvironmentDeviceResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.doOneOf(ctx, http.MethodPut, environmentDevicePath(environmentID, deviceID), req, &resp, http.StatusOK, http.StatusCreated)
	return resp, err
}

// PutEnvironmentDeviceParams sets the connection parameters of an existing
// pair from the text as it was typed: params goes in the body verbatim, so a
// text that is not a JSON object is the server's refusal (400) rather than an
// error of this client's encoder — the server is the only validator of the
// pair's parameters (task 66_3). The body is
// {"params":<params>,"version":<version>}, the Version of the Draft the client
// saw; 201 is taken too, for a pair that had to be added again.
func (p *ProjectClient) PutEnvironmentDeviceParams(ctx context.Context, environmentID, deviceID uuid.UUID, params []byte, version int) (apiv0.EnvironmentDeviceResponse, error) {
	var resp apiv0.EnvironmentDeviceResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	body := make([]byte, 0, len(params)+32)
	body = append(body, `{"params":`...)
	body = append(body, params...)
	body = append(body, `,"version":`...)
	body = strconv.AppendInt(body, int64(version), 10)
	body = append(body, '}')
	err = p.doBytes(ctx, http.MethodPut, environmentDevicePath(environmentID, deviceID), body, &resp, http.StatusOK, http.StatusCreated)
	return resp, err
}

// DeleteEnvironmentDevice removes the pair (Environment, Device), stating the
// Version of the Draft the client saw, and returns its last state.
func (p *ProjectClient) DeleteEnvironmentDevice(ctx context.Context, environmentID, deviceID uuid.UUID, version int) (apiv0.EnvironmentDeviceResponse, error) {
	var resp apiv0.EnvironmentDeviceResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(environmentDevicePath(environmentID, deviceID), version), nil, http.StatusOK, &resp)
	return resp, err
}

func environmentPath(id uuid.UUID) string { return "/environments/" + id.String() }

func environmentDevicePath(environmentID, deviceID uuid.UUID) string {
	return environmentPath(environmentID) + "/devices/" + deviceID.String()
}

// ── Device Tokens ────────────────────────────────────────────────────────────
//
// The tokens are the Runtime node's and not content of the Draft (ADR 0004,
// ADR 0011): no call here states a Version. On a server with the Engineering
// role alone every one of them matches ErrNotFound.

// ListDeviceTokens returns the metadata of every Device Token of the project,
// oldest first, the secret never included. A token outlives its Device: the
// tokens of Devices the Draft no longer holds are in the list (task 66).
func (p *ProjectClient) ListDeviceTokens(ctx context.Context) ([]apiv0.DeviceTokenMetadataResponse, error) {
	var resp apiv0.GetDeviceTokensResponse
	err := p.do(ctx, http.MethodGet, "/device-tokens", nil, http.StatusOK, &resp)
	return resp.Tokens, err
}

// GetDeviceToken returns the metadata of the Device's token, the secret never
// included. The error matches ErrNotFound if the Device has none.
func (p *ProjectClient) GetDeviceToken(ctx context.Context, deviceID uuid.UUID) (apiv0.DeviceTokenMetadataResponse, error) {
	var resp apiv0.DeviceTokenMetadataResponse
	err := p.do(ctx, http.MethodGet, deviceTokenPath(deviceID), nil, http.StatusOK, &resp)
	return resp, err
}

// IssueDeviceToken issues the Device's token. The secret is in the response
// alone; it is never shown again. A Device that already has a token is
// ErrConflict.
func (p *ProjectClient) IssueDeviceToken(ctx context.Context, deviceID uuid.UUID) (apiv0.DeviceTokenResponse, error) {
	var resp apiv0.DeviceTokenResponse
	err := p.do(ctx, http.MethodPost, deviceTokenPath(deviceID), nil, http.StatusCreated, &resp)
	return resp, err
}

// RotateDeviceToken replaces the Device's token, revoking the old one. A
// Device without a token gets one.
func (p *ProjectClient) RotateDeviceToken(ctx context.Context, deviceID uuid.UUID) (apiv0.DeviceTokenResponse, error) {
	var resp apiv0.DeviceTokenResponse
	err := p.do(ctx, http.MethodPost, deviceTokenPath(deviceID)+"/rotate", nil, http.StatusCreated, &resp)
	return resp, err
}

// RevokeDeviceToken revokes the Device's token and returns its metadata. A
// Device without a token is ErrNotFound.
func (p *ProjectClient) RevokeDeviceToken(ctx context.Context, deviceID uuid.UUID) (apiv0.DeviceTokenMetadataResponse, error) {
	var resp apiv0.DeviceTokenMetadataResponse
	err := p.do(ctx, http.MethodDelete, deviceTokenPath(deviceID), nil, http.StatusOK, &resp)
	return resp, err
}

func deviceTokenPath(deviceID uuid.UUID) string { return devicePath(deviceID) + "/token" }

// ── Scenes ───────────────────────────────────────────────────────────────────

// ListScenes returns every Scene of the project.
func (p *ProjectClient) ListScenes(ctx context.Context) ([]apiv0.SceneResponse, error) {
	var resp apiv0.GetScenesResponse
	err := p.do(ctx, http.MethodGet, "/scenes", nil, http.StatusOK, &resp)
	return resp.Scenes, err
}

// GetScene returns a Scene by ID. The error matches ErrNotFound if there is
// none.
func (p *ProjectClient) GetScene(ctx context.Context, id uuid.UUID) (apiv0.SceneResponse, error) {
	var resp apiv0.SceneResponse
	err := p.do(ctx, http.MethodGet, scenePath(id), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateScene creates a Scene.
func (p *ProjectClient) CreateScene(ctx context.Context, req apiv0.CreateSceneRequest) (apiv0.CreateSceneResponse, error) {
	var resp apiv0.CreateSceneResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPost, "/scenes", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateScene replaces a Scene's properties, expecting req.Version to be its
// current version. The error matches ErrConflict if the version is stale.
func (p *ProjectClient) UpdateScene(ctx context.Context, id uuid.UUID, req apiv0.UpdateSceneRequest) (apiv0.UpdateSceneResponse, error) {
	var resp apiv0.UpdateSceneResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPut, scenePath(id), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteScene deletes a Scene with its Widgets, stating the Version of the
// Draft the client saw, and returns its last state.
func (p *ProjectClient) DeleteScene(ctx context.Context, id uuid.UUID, version int) (apiv0.SceneResponse, error) {
	var resp apiv0.SceneResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(scenePath(id), version), nil, http.StatusOK, &resp)
	return resp, err
}

func scenePath(id uuid.UUID) string { return "/scenes/" + id.String() }

// ── Widgets ──────────────────────────────────────────────────────────────────

// ListWidgets returns the Widgets of a Scene.
func (p *ProjectClient) ListWidgets(ctx context.Context, sceneID uuid.UUID) ([]apiv0.WidgetResponse, error) {
	var resp apiv0.GetWidgetsResponse
	err := p.do(ctx, http.MethodGet, scenePath(sceneID)+"/widgets", nil, http.StatusOK, &resp)
	return resp.Widgets, err
}

// GetWidget returns a Widget of a Scene. The error matches ErrNotFound if
// there is none.
func (p *ProjectClient) GetWidget(ctx context.Context, sceneID, widgetID uuid.UUID) (apiv0.WidgetResponse, error) {
	var resp apiv0.WidgetResponse
	err := p.do(ctx, http.MethodGet, widgetPath(sceneID, widgetID), nil, http.StatusOK, &resp)
	return resp, err
}

// CreateWidget places a Widget on a Scene, expecting req.Version to be the
// Draft's current Version. The error matches ErrConflict if it is stale.
func (p *ProjectClient) CreateWidget(ctx context.Context, sceneID uuid.UUID, req apiv0.CreateWidgetRequest) (apiv0.CreateWidgetResponse, error) {
	var resp apiv0.CreateWidgetResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPost, scenePath(sceneID)+"/widgets", req, http.StatusCreated, &resp)
	return resp, err
}

// UpdateWidget replaces a Widget, expecting req.Version to be the Draft's
// current Version. The error matches ErrConflict if it is stale.
func (p *ProjectClient) UpdateWidget(ctx context.Context, sceneID, widgetID uuid.UUID, req apiv0.UpdateWidgetRequest) (apiv0.UpdateWidgetResponse, error) {
	var resp apiv0.UpdateWidgetResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPut, widgetPath(sceneID, widgetID), req, http.StatusOK, &resp)
	return resp, err
}

// DeleteWidget removes a Widget from its Scene, stating the Version of the
// Draft the client saw, and returns its last state.
func (p *ProjectClient) DeleteWidget(ctx context.Context, sceneID, widgetID uuid.UUID, version int) (apiv0.WidgetResponse, error) {
	var resp apiv0.WidgetResponse
	version, err := p.draftVersionOf(ctx, version)
	if err != nil {
		return resp, err
	}
	err = p.do(ctx, http.MethodDelete, withVersion(widgetPath(sceneID, widgetID), version), nil, http.StatusOK, &resp)
	return resp, err
}

// MoveWidgets moves several Widgets of one Scene at once — one change of the
// Draft (ADR 0010, ADR 0017) — expecting req.Version to be the Draft's current
// Version. The answer is the Version after the change; the error matches
// ErrConflict if the stated Version is stale.
func (p *ProjectClient) MoveWidgets(ctx context.Context, sceneID uuid.UUID, req apiv0.MoveWidgetsRequest) (apiv0.MoveWidgetsResponse, error) {
	var resp apiv0.MoveWidgetsResponse
	version, err := p.draftVersionOf(ctx, req.Version)
	if err != nil {
		return resp, err
	}
	req.Version = version
	err = p.do(ctx, http.MethodPatch, scenePath(sceneID)+"/widgets", req, http.StatusOK, &resp)
	return resp, err
}

// withVersion states the Version of the Draft on a DELETE (ADR 0016).
func withVersion(path string, version int) string {
	return path + "?" + apiv0.VersionQuery + "=" + strconv.Itoa(version)
}

// draftVersionOf returns the Version a write states: the stated one, or the
// Draft's current one when the caller stated none (0). A caller that read
// nothing of the Draft yet — an empty Project — states none, and the write
// takes the version it read a moment before.
func (p *ProjectClient) draftVersionOf(ctx context.Context, stated int) (int, error) {
	if stated != 0 {
		return stated, nil
	}
	state, err := p.DraftState(ctx)
	if err != nil {
		return 0, err
	}
	return state.Version, nil
}

func widgetPath(sceneID, widgetID uuid.UUID) string {
	return scenePath(sceneID) + "/widgets/" + widgetID.String()
}

// ── saved states ─────────────────────────────────────────────────────────────

// SaveSavedState fixes the Draft as a saved state at the stated Version (task 72_2;
// ADR 0021). The error matches ErrConflict for nothing_to_save and for a stale
// draft_conflict; an empty title or author is a 400.
func (p *ProjectClient) SaveSavedState(ctx context.Context, req apiv0.CreateSavedStateRequest) (apiv0.SavedStateResponse, error) {
	var resp apiv0.SavedStateResponse
	err := p.do(ctx, http.MethodPost, apiv0.SavedStatePath, req, http.StatusCreated, &resp)
	return resp, err
}

// SavedStates returns the Project's saved state history, newest first, without
// content.
func (p *ProjectClient) SavedStates(ctx context.Context) ([]apiv0.SavedStateResponse, error) {
	var resp apiv0.GetSavedStatesResponse
	err := p.do(ctx, http.MethodGet, apiv0.SavedStatePath, nil, http.StatusOK, &resp)
	return resp.SavedStates, err
}

// SavedState returns one saved state. A number the Project does not have matches
// ErrNotFound.
func (p *ProjectClient) SavedState(ctx context.Context, number int) (apiv0.SavedStateResponse, error) {
	var resp apiv0.SavedStateResponse
	err := p.do(ctx, http.MethodGet, apiv0.SavedStatePathOf(number), nil, http.StatusOK, &resp)
	return resp, err
}

// RenameSavedState changes a saved state's title. It states no Draft Version.
func (p *ProjectClient) RenameSavedState(ctx context.Context, number int, req apiv0.RenameSavedStateRequest) (apiv0.SavedStateResponse, error) {
	var resp apiv0.SavedStateResponse
	err := p.do(ctx, http.MethodPatch, apiv0.SavedStatePathOf(number), req, http.StatusOK, &resp)
	return resp, err
}

// SavedStatesByLabel returns the Project's saved state history narrowed to the
// saved states the label marks, newest first (task 85_3; ADR 0025).
func (p *ProjectClient) SavedStatesByLabel(ctx context.Context, labelID uuid.UUID) ([]apiv0.SavedStateResponse, error) {
	var resp apiv0.GetSavedStatesResponse
	err := p.do(ctx, http.MethodGet,
		apiv0.SavedStatePath+"?"+apiv0.SavedStatesQueryLabel+"="+labelID.String(), nil, http.StatusOK, &resp)
	return resp.SavedStates, err
}

// AssignLabel marks the saved state number with the label and returns every
// label the saved state carries afterwards. It is idempotent and states no
// Draft Version. The error matches ErrNotFound for a saved state or a label
// this server does not have (task 85_3; ADR 0025).
func (p *ProjectClient) AssignLabel(ctx context.Context, number int, labelID uuid.UUID) ([]apiv0.LabelResponse, error) {
	return p.savedStateLabel(ctx, http.MethodPut, number, labelID)
}

// UnassignLabel takes the label off the saved state number, idempotently, and
// returns the labels it still carries.
func (p *ProjectClient) UnassignLabel(ctx context.Context, number int, labelID uuid.UUID) ([]apiv0.LabelResponse, error) {
	return p.savedStateLabel(ctx, http.MethodDelete, number, labelID)
}

func (p *ProjectClient) savedStateLabel(ctx context.Context, method string, number int, labelID uuid.UUID) ([]apiv0.LabelResponse, error) {
	var resp apiv0.SavedStateLabelsResponse
	err := p.do(ctx, method, apiv0.SavedStateLabelPathOf(number, labelID.String()), nil, http.StatusOK, &resp)
	return resp.Labels, err
}

// SavedStateProjectFile returns the ProjectFile a saved state fixed, as a download.
// The error matches ErrNotFound for a number the Project does not have.
func (p *ProjectClient) SavedStateProjectFile(ctx context.Context, number int) (ProjectFileDownload, error) {
	return p.downloadProjectFile(ctx, apiv0.SavedStatePathOf(number)+"/projectfile")
}

// LoadSavedState makes the Draft the content of a saved state (task 84): the saved
// state becomes what is edited, the DraftChange stack is cleared and the
// Draft's Version raised. It states no Version — it is a reset, not a content
// write. The error matches ErrNotFound for a number the Project does not have.
func (p *ProjectClient) LoadSavedState(ctx context.Context, number int) (apiv0.LoadSavedStateResponse, error) {
	var resp apiv0.LoadSavedStateResponse
	err := p.do(ctx, http.MethodPost, apiv0.SavedStateLoadPathOf(number), nil, http.StatusOK, &resp)
	return resp, err
}

// SaveSavedState fixes the Library's Draft as a saved state at the stated Version
// (task 72_2; ADR 0021).
func (l *LibraryClient) SaveSavedState(ctx context.Context, req apiv0.CreateSavedStateRequest) (apiv0.SavedStateResponse, error) {
	var resp apiv0.SavedStateResponse
	err := l.do(ctx, http.MethodPost, apiv0.SavedStatePath, req, http.StatusCreated, &resp)
	return resp, err
}

// SavedStates returns the Library's saved state history, newest first, without
// content.
func (l *LibraryClient) SavedStates(ctx context.Context) ([]apiv0.SavedStateResponse, error) {
	var resp apiv0.GetSavedStatesResponse
	err := l.do(ctx, http.MethodGet, apiv0.SavedStatePath, nil, http.StatusOK, &resp)
	return resp.SavedStates, err
}

// SavedState returns one saved state, with the WidgetTypes of its snapshot.
func (l *LibraryClient) SavedState(ctx context.Context, number int) (apiv0.SavedStateResponse, error) {
	var resp apiv0.SavedStateResponse
	err := l.do(ctx, http.MethodGet, apiv0.SavedStatePathOf(number), nil, http.StatusOK, &resp)
	return resp, err
}

// RenameSavedState changes a saved state's title. It states no Draft Version.
func (l *LibraryClient) RenameSavedState(ctx context.Context, number int, req apiv0.RenameSavedStateRequest) (apiv0.SavedStateResponse, error) {
	var resp apiv0.SavedStateResponse
	err := l.do(ctx, http.MethodPatch, apiv0.SavedStatePathOf(number), req, http.StatusOK, &resp)
	return resp, err
}

// SavedStatesByLabel returns the Library's saved state history narrowed to the
// saved states the label marks, newest first (task 85_3; ADR 0025).
func (l *LibraryClient) SavedStatesByLabel(ctx context.Context, labelID uuid.UUID) ([]apiv0.SavedStateResponse, error) {
	var resp apiv0.GetSavedStatesResponse
	err := l.do(ctx, http.MethodGet,
		apiv0.SavedStatePath+"?"+apiv0.SavedStatesQueryLabel+"="+labelID.String(), nil, http.StatusOK, &resp)
	return resp.SavedStates, err
}

// AssignLabel marks the saved state number with the label and returns every
// label the saved state carries afterwards; the error matches ErrNotFound for
// a saved state or a label this server does not have (task 85_3; ADR 0025).
func (l *LibraryClient) AssignLabel(ctx context.Context, number int, labelID uuid.UUID) ([]apiv0.LabelResponse, error) {
	return l.savedStateLabel(ctx, http.MethodPut, number, labelID)
}

// UnassignLabel takes the label off the saved state number, idempotently, and
// returns the labels it still carries.
func (l *LibraryClient) UnassignLabel(ctx context.Context, number int, labelID uuid.UUID) ([]apiv0.LabelResponse, error) {
	return l.savedStateLabel(ctx, http.MethodDelete, number, labelID)
}

func (l *LibraryClient) savedStateLabel(ctx context.Context, method string, number int, labelID uuid.UUID) ([]apiv0.LabelResponse, error) {
	var resp apiv0.SavedStateLabelsResponse
	err := l.do(ctx, method, apiv0.SavedStateLabelPathOf(number, labelID.String()), nil, http.StatusOK, &resp)
	return resp.Labels, err
}

// ── Deploy and Deployment ──────────────────────────────────────────────────────

// DeploymentState is one Project's running Deployment, with its ProjectFile.
// Deployed is false until the Project's first Deploy: the call then matched a
// 404, which here means "no Deployment", not "no Project" (a Project that is
// gone makes the loads of its content fail as well).
type DeploymentState struct {
	Deployment apiv0.DeploymentResponse
	Deployed   bool
	// SavedStateNumber is the saved state the running Deployment came from; nil
	// for a Deployment from a file or one made before saved states were
	// deployed (task 85_4).
	SavedStateNumber *int
}

// Deployment returns the Deployment the project runs. Deployed is false when the
// project was never deployed; an error matching ErrNotFound is not used for
// that.
func (p *ProjectClient) Deployment(ctx context.Context) (DeploymentState, error) {
	var resp apiv0.DeploymentResponse
	err := p.do(ctx, http.MethodGet, "/deployment", nil, http.StatusOK, &resp)
	if errors.Is(err, ErrNotFound) {
		return DeploymentState{}, nil
	}
	return DeploymentState{Deployment: resp, Deployed: err == nil, SavedStateNumber: resp.SavedStateNumber}, err
}

// TagStates returns the states of the Tags of the running Deployment, by Tag ID:
// the snapshot of a reader that does not follow the Journal, since Operation
// reads its starting state from …/operation (ADR 0020).
func (p *ProjectClient) TagStates(ctx context.Context) (map[string]apiv0.TagStateResponse, error) {
	var resp apiv0.GetTagStatesResponse
	err := p.do(ctx, http.MethodGet, "/tag-states", nil, http.StatusOK, &resp)
	return resp.TagStates, err
}

// Operation returns the starting state of Operation (task 43, ADR 0020): the
// Project's Journal position, the Deployment it runs (nil until the first
// Deploy) and the states of that Deployment's Tags by ID. A live Project answers
// even before its first Deploy, so a nil Deployment is not an error; a Project
// that is gone matches ErrNotFound.
func (p *ProjectClient) Operation(ctx context.Context) (apiv0.OperationStateResponse, error) {
	var resp apiv0.OperationStateResponse
	err := p.do(ctx, http.MethodGet, apiv0.OperationPath, nil, http.StatusOK, &resp)
	return resp, err
}

// OperationAt returns the starting state of Operation at a past Journal
// position (task 44, ADR 0023): the nearest Checkpoint at or before position,
// its Deployment and its Tag states, with the Checkpoint's seq in Position —
// the moment History reads the Journal from. A position beyond the Project's
// current one is clamped to it, before the first Checkpoint the answer is the
// empty state at position 0, and a negative position is a 400 (*StatusError).
// A Project that is gone matches ErrNotFound.
func (p *ProjectClient) OperationAt(ctx context.Context, position int64) (apiv0.OperationStateResponse, error) {
	var resp apiv0.OperationStateResponse
	query := url.Values{apiv0.OperationQueryAt: {strconv.FormatInt(position, 10)}}
	err := p.do(ctx, http.MethodGet, apiv0.OperationPath+"?"+query.Encode(), nil, http.StatusOK, &resp)
	return resp, err
}

// Journal returns the Project's Journal entries after the position from, in
// the order of their positions, at most limit of them (task 42, ADR 0019).
// from is exclusive; a Project that is not live matches ErrNotFound.
func (p *ProjectClient) Journal(ctx context.Context, from int64, limit int) ([]recordv0.Entry, error) {
	var resp apiv0.JournalResponse
	query := url.Values{
		apiv0.JournalQueryFrom:  {strconv.FormatInt(from, 10)},
		apiv0.JournalQueryLimit: {strconv.Itoa(limit)},
	}
	err := p.do(ctx, http.MethodGet, apiv0.JournalPath+"?"+query.Encode(), nil, http.StatusOK, &resp)
	return resp.Entries, err
}

// DeploySavedState makes saved state number the Project's running Deployment (task
// 85_4). The error matches ErrConflict if that saved state runs already and
// ErrNotFound for a saved state the Project does not have.
func (p *ProjectClient) DeploySavedState(ctx context.Context, number int) (apiv0.DeployResponse, error) {
	var resp apiv0.DeployResponse
	err := p.do(ctx, http.MethodPost, apiv0.SavedStateDeployPathOf(number), nil, http.StatusCreated, &resp)
	return resp, err
}

// Discard resets the Draft to the Project's last saved state, dropping the
// unsaved changes, and returns its answer at once (task 72_4). The error
// matches ErrConflict if the Project has no saved state.
func (p *ProjectClient) Discard(ctx context.Context) (apiv0.DiscardProjectResponse, error) {
	var resp apiv0.DiscardProjectResponse
	err := p.do(ctx, http.MethodPost, "/discard", nil, http.StatusOK, &resp)
	return resp, err
}

// RevertToDeployed resets the Draft to the Deployment the Project runs and
// returns its answer (task 72_4). The error matches ErrConflict if the Project
// runs no Deployment.
func (p *ProjectClient) RevertToDeployed(ctx context.Context) (apiv0.DiscardProjectResponse, error) {
	var resp apiv0.DiscardProjectResponse
	err := p.do(ctx, http.MethodPost, apiv0.RevertToDeployedPath, nil, http.StatusOK, &resp)
	return resp, err
}

// ProjectFileDownload is a ProjectFile the server sends as an attachment: the
// document as it is and the name Content-Disposition gives the file (ADR 0018).
type ProjectFileDownload struct {
	Data     []byte
	Filename string
}

// DraftProjectFile returns the Draft of the Project as a ProjectFile. The
// error matches ErrConflict when the Draft is not deployable.
func (p *ProjectClient) DraftProjectFile(ctx context.Context) (ProjectFileDownload, error) {
	return p.downloadProjectFile(ctx, "/projectfile")
}

// DeploymentProjectFile returns the ProjectFile the Runtime node stored for
// Deployment number. The error matches ErrNotFound if the Project has no such
// Deployment.
func (p *ProjectClient) DeploymentProjectFile(ctx context.Context, number int) (ProjectFileDownload, error) {
	return p.downloadProjectFile(ctx, deploymentPath(number)+"/projectfile")
}

func (p *ProjectClient) downloadProjectFile(ctx context.Context, path string) (ProjectFileDownload, error) {
	data, header, err := p.c.doBytes(ctx, http.MethodGet, p.prefix+path, nil, http.StatusOK)
	if err != nil {
		return ProjectFileDownload{}, err
	}
	return ProjectFileDownload{Data: data, Filename: filenameOf(header)}, nil
}

// OpenProjectFile replaces the whole Draft with document, stating the Version
// the client saw: one DraftChange (ADR 0018). The error matches ErrConflict
// for nothing_to_open and carries the file's problems in its Problem when the
// document does not validate.
func (p *ProjectClient) OpenProjectFile(ctx context.Context, version int, document []byte) (apiv0.DraftStateResponse, error) {
	var resp apiv0.DraftStateResponse
	err := p.doBytes(ctx, http.MethodPost,
		"/projectfile?"+apiv0.VersionQuery+"="+strconv.Itoa(version), document, &resp, http.StatusOK)
	return resp, err
}

// DeployProjectFile makes document the Project's new Deployment without the
// Draft (ADR 0018). The error matches ErrConflict when the document is the
// running Deployment's.
func (p *ProjectClient) DeployProjectFile(ctx context.Context, document []byte) (apiv0.DeployResponse, error) {
	var resp apiv0.DeployResponse
	err := p.doBytes(ctx, http.MethodPost, "/projectfile/deploy", document, &resp, http.StatusCreated)
	return resp, err
}

func (p *ProjectClient) doBytes(ctx context.Context, method, path string, body []byte, out any, wantStatuses ...int) error {
	data, _, err := p.c.doBytes(ctx, method, p.prefix+path, body, wantStatuses...)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s %s: %w: %w", method, path, ErrBadResponse, err)
	}
	return nil
}

// filenameOf reads the filename of a Content-Disposition attachment, the
// only form the server sends; an absent or different header has no filename.
func filenameOf(header http.Header) string {
	value := header.Get("Content-Disposition")
	const marker = `filename="`
	index := strings.Index(value, marker)
	if index < 0 {
		return ""
	}
	rest := value[index+len(marker):]
	if end := strings.Index(rest, `"`); end >= 0 {
		return rest[:end]
	}
	return ""
}

// Deployments returns the Deployments of the Project, newest first, without their
// documents; a Project without a Deployment has an empty list.
func (p *ProjectClient) Deployments(ctx context.Context) ([]apiv0.DeploymentSummaryResponse, error) {
	var resp apiv0.ListDeploymentsResponse
	err := p.do(ctx, http.MethodGet, "/deployments", nil, http.StatusOK, &resp)
	return resp.Deployments, err
}

// DeploymentByNumber returns one Deployment with its ProjectFile. The error
// matches ErrNotFound if the Project has no such Deployment.
func (p *ProjectClient) DeploymentByNumber(ctx context.Context, number int) (apiv0.DeploymentResponse, error) {
	var resp apiv0.DeploymentResponse
	err := p.do(ctx, http.MethodGet, deploymentPath(number), nil, http.StatusOK, &resp)
	return resp, err
}

// RollbackDeployment makes the Deployment's document the Project's new
// Deployment and returns its summary. The error matches ErrConflict if its
// document is the running one or a Discard is under way, ErrNotFound if the
// Project has no such Deployment.
func (p *ProjectClient) RollbackDeployment(ctx context.Context, number int) (apiv0.DeploymentSummaryResponse, error) {
	var resp apiv0.DeploymentSummaryResponse
	err := p.do(ctx, http.MethodPost, deploymentPath(number)+"/rollback", nil, http.StatusCreated, &resp)
	return resp, err
}

func deploymentPath(number int) string { return "/deployments/" + strconv.Itoa(number) }

// ── Transport ────────────────────────────────────────────────────────────────

// maxProblemBody caps how much of an error response is read.
const maxProblemBody = 64 << 10

// maxDrain caps how much of a response's rest is read before its body is
// closed: a body read to EOF lets the transport reuse the connection, a larger
// rest is cheaper to drop with the connection.
const maxDrain = 64 << 10

// maxFallbackDetail caps the Detail taken from an error body that is not
// Problem Details (e.g. a proxy's HTML page).
const maxFallbackDetail = 200

// do sends a request to path under apiv0.PathPrefix — the body, if not nil,
// marshalled as JSON — and decodes a successful response into out (if not
// nil). Any other status is a *StatusError carrying the Problem Details.
// A DELETE's status alone tells it succeeded: a body that does not decode
// (empty, or e.g. a proxy's "OK") is no error, out then being left zero —
// the last state in out is only extra information, and a caller reads a zero
// value as "unknown". A request that cannot be built (e.g. a malformed baseURL) is an
// error that is not a *url.Error: nothing was sent.
func (c *Client) do(ctx context.Context, method, path string, body any, wantStatus int, out any) error {
	return c.doOneOf(ctx, method, path, body, out, wantStatus)
}

// doOneOf is do for a response that may come with one of several statuses.
func (c *Client) doOneOf(ctx context.Context, method, path string, body any, out any, wantStatuses ...int) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: cannot encode request: %w", method, path, err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+apiv0.PathPrefix+path, reader)
	if err != nil {
		// %v, not %w: the *url.Error inside would read as a network failure.
		return fmt.Errorf("%s %s: cannot build request: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		// The server reads the header only when it decodes a body; on a GET
		// a custom header would also cost a browser a CORS preflight.
		req.Header.Set(contract.SchemaVersionHeader, apiv0.SchemaVersion().String())
	}
	c.authenticate(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err // *url.Error already names the method and URL
	}
	defer drainAndClose(resp.Body)
	c.reportServerVersion(resp)

	if !slices.Contains(wantStatuses, resp.StatusCode) {
		return newStatusError(req, resp)
	}
	if out == nil {
		return nil
	}
	// Tolerant: a newer server may add fields (ADR 0005).
	err = json.NewDecoder(resp.Body).Decode(out)
	switch {
	case err == nil:
		return nil
	case method == http.MethodDelete:
		// A body cut short may have filled out in part.
		reflect.ValueOf(out).Elem().SetZero()
		return nil
	default:
		return fmt.Errorf("%s %s: %w: %w", method, req.URL, ErrBadResponse, err)
	}
}

// doBytes sends a request whose body is already encoded — a project file as
// it came — and returns the successful response's body and headers. It is the
// download side of a ProjectFile (ADR 0018); an error is a *StatusError with
// the Problem Details, its file_issues included.
func (c *Client) doBytes(ctx context.Context, method, path string, body []byte, wantStatuses ...int) ([]byte, http.Header, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+apiv0.PathPrefix+path, reader)
	if err != nil {
		// %v, not %w: the *url.Error inside would read as a network failure.
		return nil, nil, fmt.Errorf("%s %s: cannot build request: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(contract.SchemaVersionHeader, apiv0.SchemaVersion().String())
	}
	c.authenticate(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer drainAndClose(resp.Body)
	c.reportServerVersion(resp)
	if !slices.Contains(wantStatuses, resp.StatusCode) {
		return nil, nil, newStatusError(req, resp)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.Header, fmt.Errorf("%s %s: %w: %w", method, req.URL, ErrBadResponse, err)
	}
	return data, resp.Header, nil
}

// drainAndClose reads what is left of body and closes it, so the connection
// can be reused: json.Decoder stops at the end of the value, leaving the rest
// (the encoder's newline, a chunked body's last chunk) unread.
func drainAndClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxDrain))
	_ = body.Close()
}

// authenticate adds the Device Token of the client, if it has one.
func (c *Client) authenticate(req *http.Request) {
	if c.deviceToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.deviceToken)
	}
}

func (c *Client) reportServerVersion(resp *http.Response) {
	if c.onServerVersion == nil {
		return
	}
	v, err := contract.ParseSchemaVersion(resp.Header.Get(contract.SchemaVersionHeader))
	if err != nil {
		return
	}
	c.onServerVersion(v)
}

// newStatusError reads resp's body as Problem Details. A body that is not
// (e.g. an HTML page or a JSON error of a proxy) gives a Problem titled by
// the status, with the start of the body as its detail.
func newStatusError(req *http.Request, resp *http.Response) *StatusError {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxProblemBody))
	var problem apiv0.Problem
	if err := json.Unmarshal(data, &problem); err != nil || (problem.Title == "" && problem.Detail == "") {
		problem = apiv0.Problem{Detail: truncate(strings.TrimSpace(string(data)), maxFallbackDetail)}
	}
	problem.Status = resp.StatusCode
	if problem.Title == "" {
		problem.Title = http.StatusText(resp.StatusCode)
	}

	msg := fmt.Sprintf("%s %s: %s", req.Method, req.URL, resp.Status)
	if problem.Detail != "" {
		msg += ": " + problem.Detail
	}
	return &StatusError{Method: req.Method, Problem: problem, msg: msg}
}

// truncate cuts s to at most n bytes without splitting a UTF-8 sequence.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
