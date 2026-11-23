package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/application"
	"github.com/kipitix/growscada/internal/server/application/appdto"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/tag"
)

// corruptTagRepository fails every read the way a repository does when a
// stored row no longer passes the domain constructors.
type corruptTagRepository struct {
	tag.TagRepository
}

func (corruptTagRepository) corruptRow() error {
	_, err := tag.NewTagType("bogus")
	return fmt.Errorf("cannot restore tag: %w", err)
}

func (r corruptTagRepository) FindByID(context.Context, id.ID[tag.Tag]) (tag.Tag, error) {
	return nil, r.corruptRow()
}

func (r corruptTagRepository) FindAll(context.Context) ([]tag.Tag, error) {
	return nil, r.corruptRow()
}

// A value the domain rejects is invalid input only when the caller sent it:
// the same constructors failing on a stored row is a server fault.
func TestTagService_CorruptStoredTag_IsNotInvalidInput(t *testing.T) {
	scopes := newScopes()
	scopes.tags = func(tag.TagRepository) tag.TagRepository { return corruptTagRepository{} }
	svc := application.NewTagService(contentOver(scopes), newRuntimeNode())
	ctx := context.Background()

	_, err := svc.FindTagByID(ctx, mainProject, uuid.New())
	if err == nil || errors.Is(err, application.ErrInvalidInput) {
		t.Errorf("FindTagByID: expected an error without ErrInvalidInput, got: %v", err)
	}

	_, err = svc.FindTagsByNamePattern(ctx, mainProject, "*")
	if err == nil || errors.Is(err, application.ErrInvalidInput) {
		t.Errorf("FindTagsByNamePattern: expected an error without ErrInvalidInput, got: %v", err)
	}
}

func TestErrInvalidInput_KeepsMessageAndCause(t *testing.T) {
	svc := newService()

	_, err := svc.CreateTag(context.Background(), mainProject, appdto.CreateTagInput{Version: draftVersionOf(t, mainProject), Name: "t", Type: "bogus"})

	if err == nil {
		t.Fatal("expected invalid input")
	}
	var invalid application.InvalidInputError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidInputError, got: %v", err)
	}
	if invalid.Field != "type" {
		t.Errorf("field: expected %q, got %q", "type", invalid.Field)
	}
	if invalid.Error() != `unknown tag type: "bogus"` {
		t.Errorf("message: expected %q, got: %v", `unknown tag type: "bogus"`, invalid.Error())
	}
	if errors.Unwrap(invalid) == nil {
		t.Error("cause: expected the original domain error")
	}
}
