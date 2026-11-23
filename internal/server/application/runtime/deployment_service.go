package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	projectv0 "github.com/kipitix/growscada/contract/project/v0"
	"github.com/kipitix/growscada/internal/server/domain/event"
)

// DeploymentService is the Runtime node's service of Deployments: the Deploy that
// creates one, the reads of the current one and of the list and a single
// Deployment, and the Rollback that makes an earlier one operational again
// (task 35, ADR 0014). The number and the time of a Deployment are the Runtime
// node's to assign; the Engineering node reaches the service through its
// RuntimeNode port.
type DeploymentService interface {
	// DeploySavedState stores file as the new Deployment of the Project, made from
	// saved state savedStateNumber (task 85_4), and publishes deployment_created
	// once the Deployment is committed. The document must name the Project it is
	// deployed to. ErrNothingToDeploy if the Project already runs that saved
	// state.
	DeploySavedState(ctx context.Context, projectID uuid.UUID, savedStateNumber int, file projectv0.ProjectFile) (Deployment, error)
	// DeployFile stores file as the new Deployment of the Project with cause
	// file (ADR 0018): the document is self-contained, so the Runtime node
	// reads no Draft and no Library. It states no saved state (nil). It
	// publishes deployment_created as a Deploy does.
	DeployFile(ctx context.Context, projectID uuid.UUID, file projectv0.ProjectFile) (Deployment, error)
	// FindCurrent returns the latest Deployment of the Project, and whether the
	// Project has one at all: a Project is not deployed until it does.
	FindCurrent(ctx context.Context, projectID uuid.UUID) (Deployment, bool, error)
	// List returns the Project's Deployments, newest first, without their
	// documents. A Project without a Deployment has an empty list.
	// project.ErrProjectNotFound if the Project is not live.
	List(ctx context.Context, projectID uuid.UUID) ([]DeploymentSummary, error)
	// Find returns the Deployment n of the Project with its document.
	// ErrDeploymentNotFound if there is none, project.ErrProjectNotFound if the
	// Project is not live.
	Find(ctx context.Context, projectID uuid.UUID, n int) (Deployment, error)
	// Rollback copies the Deployment n into a new one and publishes
	// deployment_created once it is committed. ErrDeploymentNotFound if the
	// Project has no such Deployment, ErrNothingToRollback if its document is
	// the running one and project.ErrProjectNotFound if the Project is not
	// live.
	Rollback(ctx context.Context, projectID uuid.UUID, n int) (Deployment, error)
	// DeploymentNamesLibrary reports whether the running Deployment of any live
	// Project names a saved state of this Library in its ProjectFile (task 71):
	// the Engineering node asks before a Library is removed. A Project that runs
	// no Deployment names nothing.
	DeploymentNamesLibrary(ctx context.Context, libraryID uuid.UUID) (bool, error)
}

type deploymentServiceImpl struct {
	deployments DeploymentRepository
	// publish delivers deployment_created after the commit, at-most-once, like
	// tag_updated (ADR 0011): the event is no aggregate change and leaves no
	// outbox row.
	publish func(event.Event)
	now     func() time.Time
}

var _ DeploymentService = (*deploymentServiceImpl)(nil)

// NewDeploymentService returns the service of the Deployments; publish delivers
// deployment_created (the EventBus of the SSE streams).
func NewDeploymentService(someDeployments DeploymentRepository, publish func(event.Event)) DeploymentService {
	return &deploymentServiceImpl{deployments: someDeployments, publish: publish, now: time.Now}
}

func (s deploymentServiceImpl) DeploySavedState(ctx context.Context, rawProjectID uuid.UUID, savedStateNumber int, file projectv0.ProjectFile) (Deployment, error) {
	if savedStateNumber < 1 {
		return Deployment{}, invalidInputField("saved_state", fmt.Errorf("saved state number must be positive, got %d", savedStateNumber))
	}
	deployment, err := s.deployContent(ctx, rawProjectID, file, &savedStateNumber, DeploymentCauseDeploy)
	if err != nil {
		return Deployment{}, fmt.Errorf("cannot deploy saved state %d of project %s: %w", savedStateNumber, rawProjectID, err)
	}
	return deployment, nil
}

func (s deploymentServiceImpl) DeployFile(ctx context.Context, rawProjectID uuid.UUID, file projectv0.ProjectFile) (Deployment, error) {
	deployment, err := s.deployContent(ctx, rawProjectID, file, nil, DeploymentCauseFile)
	if err != nil {
		return Deployment{}, fmt.Errorf("cannot deploy a project file to project %s: %w", rawProjectID, err)
	}
	return deployment, nil
}

// deployContent is the one Deploy: it checks the document names the Project it
// is deployed to, stores it with the cause and the saved state it came from,
// and publishes deployment_created. A Deploy and a file Deploy differ only in
// what they state (task 85_4).
func (s deploymentServiceImpl) deployContent(ctx context.Context, rawProjectID uuid.UUID, file projectv0.ProjectFile,
	savedStateNumber *int, cause DeploymentCause) (Deployment, error) {
	if file.ProjectID != rawProjectID {
		return Deployment{}, invalidInputField("project_id", fmt.Errorf("cannot deploy a document of project %s to project %s", file.ProjectID, rawProjectID))
	}
	deployment, err := s.deployments.CreateDeployment(ctx, rawProjectID, file, cause, savedStateNumber, s.now())
	if err != nil {
		return Deployment{}, err
	}
	s.publish(NewDeploymentCreatedEvent(deployment))
	return deployment, nil
}

func (s deploymentServiceImpl) FindCurrent(ctx context.Context, rawProjectID uuid.UUID) (Deployment, bool, error) {
	found, ok, err := s.deployments.FindCurrent(ctx, rawProjectID)
	if err != nil {
		return Deployment{}, false, fmt.Errorf("cannot read the current deployment of project %s: %w", rawProjectID, err)
	}
	return found, ok, nil
}

func (s deploymentServiceImpl) List(ctx context.Context, rawProjectID uuid.UUID) ([]DeploymentSummary, error) {
	summaries, err := s.deployments.FindAll(ctx, rawProjectID)
	if err != nil {
		return nil, fmt.Errorf("cannot read the deployments of project %s: %w", rawProjectID, err)
	}
	return summaries, nil
}

func (s deploymentServiceImpl) Find(ctx context.Context, rawProjectID uuid.UUID, n int) (Deployment, error) {
	found, err := s.deployments.FindByNumber(ctx, rawProjectID, n)
	if err != nil {
		return Deployment{}, fmt.Errorf("cannot read deployment %d of project %s: %w", n, rawProjectID, err)
	}
	return found, nil
}

func (s deploymentServiceImpl) Rollback(ctx context.Context, rawProjectID uuid.UUID, n int) (Deployment, error) {
	deployment, err := s.deployments.Rollback(ctx, rawProjectID, n, s.now())
	if err != nil {
		return Deployment{}, fmt.Errorf("cannot roll project %s back to deployment %d: %w", rawProjectID, n, err)
	}
	s.publish(NewDeploymentCreatedEvent(deployment))
	return deployment, nil
}

func (s deploymentServiceImpl) DeploymentNamesLibrary(ctx context.Context, rawLibraryID uuid.UUID) (bool, error) {
	named, err := s.deployments.DeploymentNamesLibrary(ctx, rawLibraryID)
	if err != nil {
		return false, fmt.Errorf("cannot read the running deployments naming library %s: %w", rawLibraryID, err)
	}
	return named, nil
}
