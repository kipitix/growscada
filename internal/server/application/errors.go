package application

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kipitix/growscada/internal/server/domain/version"
)

// ErrInvalidInput matches (errors.Is) an error caused by the caller's input:
// a value of an input DTO the domain rejects, or a reference in it to an
// entity that does not exist. Services mark only what came from the caller —
// the same domain constructors also rebuild aggregates read from a repository,
// and a stored value they reject is a server fault, not invalid input.
var ErrInvalidInput = errors.New("invalid input")

// InvalidInputError marks an error as invalid input and names the request
// field that caused it. Field is empty for input errors that have no single
// corresponding field.
type InvalidInputError struct {
	Field string
	err   error
}

func (e InvalidInputError) Error() string {
	message := e.err.Error()
	if e.Field != "" {
		prefix := e.Field + ": "
		if strings.HasPrefix(message, prefix) {
			return strings.TrimPrefix(message, prefix)
		}
	}
	return message
}

func (e InvalidInputError) Unwrap() error { return e.err }

func (e InvalidInputError) Is(target error) bool { return target == ErrInvalidInput }

func invalidInputField(field string, err error) error {
	return InvalidInputError{Field: field, err: err}
}

// clientVersion parses the Version a client states; a negative one is no
// version at all: the client's input, not a conflict.
func clientVersion[T any](raw int) (version.Version[T], error) {
	expected, err := version.New(version.WithNumber[T](raw))
	if err != nil {
		return expected, invalidInputField("version", err)
	}
	return expected, nil
}

// ErrRaceLost matches (errors.Is) the error of an operation that states no
// expected Version and lost the write race every time it was retried
// (retryOnRace). The error also matches the aggregate's conflict; unlike an
// edit conflict there is nothing for the caller to reload, only to retry later.
var ErrRaceLost = errors.New("write race lost on every attempt")

// ErrNothingToDeploy matches (errors.Is) a Deploy refused because the saved
// state it names is the Deployment the Project runs already (task 72_4,
// task 85_4), or because a project file is the running Deployment's (ADR 0018).
var ErrNothingToDeploy = errors.New("nothing to deploy")

// ErrNothingToDiscard matches (errors.Is) a Discard refused because the
// Project has no saved state to reset its Draft to (task 72_4).
var ErrNothingToDiscard = errors.New("nothing to discard: the project has no saved state")

// ErrNoDeploymentToDiscard matches (errors.Is) a Revert refused because the
// Project has no Deployment to reset its Draft to (task 72_4; a Discard falls
// back to the last saved state).
var ErrNoDeploymentToDiscard = errors.New("nothing to revert: the project runs no deployment")

// ErrInvalidProjectFile matches (errors.Is) a project file that does not
// validate: its problems are the FileIssues of a ProjectFileError (task 39,
// ADR 0018).
var ErrInvalidProjectFile = errors.New("invalid project file")

// ErrNothingToOpen matches (errors.Is) an open of a project file whose
// canonical form is the Draft the Project has already (ADR 0018), as a Deploy
// refuses the Deployment the Project runs.
var ErrNothingToOpen = errors.New("nothing to open: the draft is the file")

// ErrDraftNotDeployable matches (errors.Is) an export of a Draft the
// ProjectFileBuilder refuses: an inconsistent Draft is not a file (ADR 0018).
var ErrDraftNotDeployable = errors.New("the draft is not deployable")

// ErrDeploymentNotDiscardable matches (errors.Is) a Discard refused because the
// Deployment names saved states of Libraries this server does not have (ADR
// 0018): the imports cannot be written, and the Draft is left as it is.
var ErrDeploymentNotDiscardable = errors.New("the deployment cannot be discarded here: library saved states are missing")

// ErrDraftNotSaveable matches (errors.Is) a Save refused because the Draft
// cannot be assembled into a snapshot: the same inconsistency that refuses a
// Deploy refuses a saved state (task 72_2; ADR 0021).
var ErrDraftNotSaveable = errors.New("the draft is not saveable")

// ErrLibraryInRunningDeployment matches (errors.Is) a Library deletion refused
// because the running Deployment of a Project names one of its saved states in
// its ProjectFile (task 71): a Discard of that Deployment would find no saved
// state to restore. Old saved states do not refuse it — their documents
// carry the WidgetType copies they need.
var ErrLibraryInRunningDeployment = errors.New("the library is named by a running deployment")

// DraftNotSaveableError is a Save the builder refused, with the builder's
// reason.
type DraftNotSaveableError struct {
	Reason string
}

func (e DraftNotSaveableError) Error() string { return "the draft is not saveable: " + e.Reason }

func (e DraftNotSaveableError) Is(target error) bool { return target == ErrDraftNotSaveable }

// DraftNotDeployableError is an export of a Draft the builder refused, with
// the builder's reason.
type DraftNotDeployableError struct {
	Reason string
}

func (e DraftNotDeployableError) Error() string { return "the draft is not deployable: " + e.Reason }

func (e DraftNotDeployableError) Is(target error) bool { return target == ErrDraftNotDeployable }

// DeploymentNotDiscardableError is a Discard refused because the Deployment's
// imports are not local, naming them.
type DeploymentNotDiscardableError struct {
	Issues []FileIssue
}

func (e DeploymentNotDiscardableError) Error() string {
	return "the deployment cannot be discarded here: " + fmt.Sprintf("%d library saved states are missing", len(e.Issues))
}

func (e DeploymentNotDiscardableError) Is(target error) bool {
	return target == ErrDeploymentNotDiscardable
}
