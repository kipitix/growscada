// Package runtime holds the Postgres repositories of the Runtime node
// (ADR 0011): the tables of the runtime schema, and reads of the server's
// public one (projects). It never queries the engineering schema.
package runtime

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/kipitix/growscada/internal/server/domain/device"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/organization"
	"github.com/kipitix/growscada/internal/server/domain/project"
	"github.com/kipitix/growscada/internal/server/domain/tag"
	"github.com/kipitix/growscada/internal/server/domain/tagstate"
	"github.com/kipitix/growscada/internal/server/domain/version"
)

// tagStateRepositoryPostgres is the tagstate.Repository over the Runtime
// node's two tables (ADR 0011, amendment 2026-11-01): runtime.tags is the
// copy of a Tag definition, runtime.tag_states its state. Every read joins
// them; the state of a Tag whose definition is gone goes with it (ON DELETE
// CASCADE). A write that changes the value or the Quality appends an entry to
// runtime.journal and takes its number as the state's seq; a write that
// changes nothing only moves last_write_at (ADR 0019). It is no change of an
// aggregate edited by people, so it writes no outbox row.
type tagStateRepositoryPostgres struct {
	db *sql.DB
}

var _ tagstate.Repository = (*tagStateRepositoryPostgres)(nil)

// NewTagStateRepositoryPostgres returns the repository of the Tag states.
func NewTagStateRepositoryPostgres(aDb *sql.DB) tagstate.Repository {
	return &tagStateRepositoryPostgres{db: aDb}
}

const selectTagStateColumns = `t.id, t.name, t.description, t.type, t.device_id, t.version, s.value, s.quality, s.seq, s.last_write_at`

func (r tagStateRepositoryPostgres) FindInLiveProject(ctx context.Context, projectID id.ID[project.Project], tagID id.ID[tag.Tag], orgID id.ID[organization.Organization]) (tagstate.TagState, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+selectTagStateColumns+`
		 FROM runtime.tags t
		 JOIN runtime.tag_states s ON s.tag_id = t.id
		 JOIN projects p ON p.id = t.project_id
		 WHERE t.id = $1 AND t.project_id = $2 AND p.deleted_at IS NULL AND p.organization_id = $3`,
		tagID.UUID(), projectID.UUID(), orgID.UUID(),
	)
	found, err := scanTagState(projectID, row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return tagstate.TagState{}, id.NotFound(tag.ErrTagNotFound, tagID)
	}
	if err != nil {
		return tagstate.TagState{}, fmt.Errorf("error scanning tag state: %w", err)
	}
	return found, nil
}

func (r tagStateRepositoryPostgres) FindByIDs(ctx context.Context, projectID id.ID[project.Project], tagIDs []id.ID[tag.Tag]) (map[id.ID[tag.Tag]]tagstate.TagState, error) {
	states := make(map[id.ID[tag.Tag]]tagstate.TagState, len(tagIDs))
	if len(tagIDs) == 0 {
		return states, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+selectTagStateColumns+`
		 FROM runtime.tags t
		 JOIN runtime.tag_states s ON s.tag_id = t.id
		 WHERE t.id = ANY($1::uuid[]) AND t.project_id = $2`,
		pq.Array(rawIDs(tagIDs)), projectID.UUID(),
	)
	if err != nil {
		return nil, fmt.Errorf("error querying tag states: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		s, err := scanTagState(projectID, rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("error scanning tag state: %w", err)
		}
		states[s.TagID()] = s
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating over tag states: %w", err)
	}
	return states, nil
}

func (r tagStateRepositoryPostgres) IsProjectLive(ctx context.Context, projectID id.ID[project.Project], orgID id.ID[organization.Organization]) (bool, error) {
	var live bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL)`,
		projectID.UUID(), orgID.UUID(),
	).Scan(&live)
	if err != nil {
		return false, fmt.Errorf("cannot check project %s: %w", projectID, err)
	}
	return live, nil
}

// Write stores the state and, when the value or the Quality differs from the
// stored one, appends a tag_state entry to the Journal and takes its position
// as the state's seq (ADR 0019). The Tag's row is locked for the comparison,
// so two writers of one Tag are serialized by it and take their positions in
// its order; a write that changes nothing moves last_write_at alone and keeps
// the position. The definition's copy is joined, so a write of a Tag whose
// definition is gone (or is of another Project, TagType or supplier) finds no
// row; a Tag that exists but is not the writer's is told apart afterwards, on
// that failure path alone.
func (r tagStateRepositoryPostgres) Write(ctx context.Context, aState tagstate.TagState, aSupplier tag.Supplier) (tagstate.TagState, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return tagstate.TagState{}, false, fmt.Errorf("cannot begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var storedValue, storedQuality string
	var storedSeq int64
	err = tx.QueryRowContext(ctx,
		`SELECT s.value, s.quality, s.seq
		 FROM runtime.tag_states s
		 JOIN runtime.tags t ON t.id = s.tag_id
		 WHERE s.tag_id = $1 AND t.project_id = $2 AND t.type = $3
		   AND t.device_id IS NOT DISTINCT FROM $4
		 FOR UPDATE OF s`,
		aState.TagID().UUID(), aState.ProjectID().UUID(), aState.Definition().Type.String(), supplierValue(aSupplier),
	).Scan(&storedValue, &storedQuality, &storedSeq)
	if errors.Is(err, sql.ErrNoRows) {
		return tagstate.TagState{}, false, r.writeMissReason(ctx, aState, aSupplier)
	}
	if err != nil {
		return tagstate.TagState{}, false, fmt.Errorf("cannot lock tag state: %w", err)
	}

	writtenAt := time.Now().UTC()
	changed := storedValue != aState.Value().String() || storedQuality != aState.Quality().String()
	write := `UPDATE runtime.tag_states SET last_write_at = $1 WHERE tag_id = $2`
	args := []any{writtenAt, aState.TagID().UUID()}
	if changed {
		seq, err := appendJournalEntry(ctx, tx, newTagStateEntry(
			aState.ProjectID().UUID(), writtenAt, aState.TagID().UUID(), aState.Value().String(), aState.Quality().String()))
		if err != nil {
			return tagstate.TagState{}, false, err
		}
		storedSeq = seq
		write = `UPDATE runtime.tag_states SET value = $1, quality = $2, seq = $3, last_write_at = $4 WHERE tag_id = $5`
		args = []any{aState.Value().String(), aState.Quality().String(), storedSeq, writtenAt, aState.TagID().UUID()}
	}
	if _, err := tx.ExecContext(ctx, write, args...); err != nil {
		return tagstate.TagState{}, false, fmt.Errorf("cannot write tag state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return tagstate.TagState{}, false, fmt.Errorf("cannot commit tag state: %w", err)
	}
	stored, err := tagstate.Reconstitute(aState.Definition(), aState.Value(), aState.Quality(), tagstate.Seq(storedSeq), &writtenAt)
	if err != nil {
		return tagstate.TagState{}, false, err
	}
	return stored, changed, nil
}

// writeMissReason tells why Write's SELECT matched no row: the Tag of another
// supplier (the Tag exists, its values are its supplier's alone) or one that
// is gone.
func (r tagStateRepositoryPostgres) writeMissReason(ctx context.Context, aState tagstate.TagState, aSupplier tag.Supplier) error {
	var stored *uuid.UUID
	err := r.db.QueryRowContext(ctx,
		`SELECT device_id FROM runtime.tags WHERE id = $1 AND project_id = $2 AND type = $3`,
		aState.TagID().UUID(), aState.ProjectID().UUID(), aState.Definition().Type.String(),
	).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return id.NotFound(tag.ErrTagNotFound, aState.TagID())
	}
	if err != nil {
		return fmt.Errorf("cannot read the supplier of tag %s: %w", aState.TagID(), err)
	}
	if !sameSupplier(stored, aSupplier) {
		return fmt.Errorf("%w: tag %s, writer %s", tag.ErrTagNotSuppliedByDevice, aState.TagID(), aSupplier)
	}
	return id.NotFound(tag.ErrTagNotFound, aState.TagID())
}

// UpsertDefinitions stores the copy of the definitions in one transaction,
// each with the initial state of a Tag that has none yet: a Tag already
// copied keeps the state written to it. A copy of another Project or TagType
// is not changed: the call fails, so a policy job retries it instead of
// taking it as done.
//
// A Project with a Deployment has its copies owned by the running Deployment: the
// upsert writes nothing, and neither does Delete. The check takes the
// advisory lock CreateDeployment takes, so a Deploy and a bridge write never
// interleave: a Tag created during a Deploy either precedes it — and the
// Deploy's diff removes the copy the document does not name — or follows it
// — and the bridge finds the Deployment and writes nothing. Either way no copy
// outside the Deployment exists, so writing a value to such a Tag is 404 until
// the next Deploy (task 35, Q4).
func (r tagStateRepositoryPostgres) UpsertDefinitions(ctx context.Context, projectID id.ID[project.Project], defs []tagstate.Definition) error {
	if len(defs) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("cannot begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	deployed, err := lockDeployAndFindDeployment(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if deployed {
		return nil
	}
	for _, def := range defs {
		if def.ProjectID != projectID {
			return fmt.Errorf("cannot upsert tag %s of project %s into project %s", def.TagID, def.ProjectID, projectID)
		}
		initial, err := tagstate.Initial(def)
		if err != nil {
			return err
		}
		// Scan only tells whether the upsert touched a copy of the same Project
		// and TagType: on a mismatch the WHERE of ON CONFLICT matches nothing,
		// RETURNING yields no row, and Scan answers ErrNoRows.
		var touched int
		err = tx.QueryRowContext(ctx,
			`INSERT INTO runtime.tags (id, project_id, name, description, type, device_id, version)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description,
			     device_id = EXCLUDED.device_id, version = EXCLUDED.version
			 WHERE runtime.tags.project_id = EXCLUDED.project_id AND runtime.tags.type = EXCLUDED.type
			 RETURNING 1`,
			def.TagID.UUID(), projectID.UUID(), def.Name.String(), def.Description.String(), def.Type.String(), supplierValue(def.Supplier), def.Version.Number(),
		).Scan(&touched)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("cannot upsert tag definition %s: its copy is of another project or type than %s %s", def.TagID, projectID, def.Type)
		}
		if err != nil {
			return fmt.Errorf("cannot upsert tag definition %s: %w", def.TagID, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO runtime.tag_states (tag_id, value, quality)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (tag_id) DO NOTHING`,
			def.TagID.UUID(), initial.Value().String(), initial.Quality().String(),
		); err != nil {
			return fmt.Errorf("cannot insert the initial state of tag %s: %w", def.TagID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("cannot commit tag definitions: %w", err)
	}
	return nil
}

// Delete removes the copy of the Tag definitions of the Project with the
// given IDs; the states go with them (ON DELETE CASCADE), and one without a
// copy is skipped. A Project with a Deployment keeps its copies: they are the
// running Deployment's, and a Draft deletion reaches the Runtime node with the
// next Deploy (see UpsertDefinitions).
func (r tagStateRepositoryPostgres) Delete(ctx context.Context, projectID id.ID[project.Project], tagIDs []id.ID[tag.Tag]) error {
	if len(tagIDs) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("cannot begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	deployed, err := lockDeployAndFindDeployment(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if deployed {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM runtime.tags WHERE id = ANY($1::uuid[]) AND project_id = $2`,
		pq.Array(rawIDs(tagIDs)), projectID.UUID(),
	); err != nil {
		return fmt.Errorf("cannot delete tag states: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("cannot commit tag definitions: %w", err)
	}
	return nil
}

// lockDeployAndFindDeployment takes the advisory lock CreateDeployment takes for
// the Project and reports whether the Project has a Deployment at all. Called
// in a transaction, it serializes a bridge write with a Deploy.
func lockDeployAndFindDeployment(ctx context.Context, tx *sql.Tx, projectID id.ID[project.Project]) (bool, error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, projectID.String()); err != nil {
		return false, fmt.Errorf("cannot lock project %s for a tag definition change: %w", projectID, err)
	}
	var deployed bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM runtime.deployments WHERE project_id = $1)`,
		projectID.UUID(),
	).Scan(&deployed); err != nil {
		return false, fmt.Errorf("cannot check the deployments of project %s: %w", projectID, err)
	}
	return deployed, nil
}

func (r tagStateRepositoryPostgres) DeleteAllOfProject(ctx context.Context, projectID id.ID[project.Project]) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM runtime.tags WHERE project_id = $1`, projectID.UUID()); err != nil {
		return fmt.Errorf("cannot delete tag states of project %s: %w", projectID, err)
	}
	return nil
}

// scanTagState reads a row of selectTagStateColumns of the Project.
func scanTagState(projectID id.ID[project.Project], scan func(...any) error) (tagstate.TagState, error) {
	var (
		tagUUID              uuid.UUID
		rawName, rawType     string
		rawDescription       string
		rawDeviceID          *uuid.UUID
		rawVersion           int
		rawValue, rawQuality string
		seq                  int64
		writtenAt            *time.Time
	)
	if err := scan(&tagUUID, &rawName, &rawDescription, &rawType, &rawDeviceID, &rawVersion,
		&rawValue, &rawQuality, &seq, &writtenAt); err != nil {
		return tagstate.TagState{}, err
	}
	name, err := tag.NewTagName(rawName)
	if err != nil {
		return tagstate.TagState{}, fmt.Errorf("cannot create tag name: %w", err)
	}
	tagType, err := tag.NewTagType(rawType)
	if err != nil {
		return tagstate.TagState{}, fmt.Errorf("cannot create tag type: %w", err)
	}
	ver, err := version.New(version.WithNumber[tag.Tag](rawVersion))
	if err != nil {
		return tagstate.TagState{}, fmt.Errorf("cannot create tag version: %w", err)
	}
	value, err := tagType.NewTagValue(rawValue)
	if err != nil {
		return tagstate.TagState{}, fmt.Errorf("cannot create tag value: %w", err)
	}
	quality, err := tag.NewTagQuality(rawQuality)
	if err != nil {
		return tagstate.TagState{}, fmt.Errorf("cannot create tag quality: %w", err)
	}
	def := tagstate.Definition{
		TagID:       id.NewID(id.IDWithUUID[tag.Tag](tagUUID)),
		ProjectID:   projectID,
		Name:        name,
		Description: tag.TagDescriptionFromStorage(rawDescription),
		Type:        tagType,
		Supplier:    supplierOf(rawDeviceID),
		Version:     ver,
	}
	return tagstate.Reconstitute(def, value, quality, tagstate.Seq(seq), writtenAt)
}

// supplierOf turns the stored device_id of a Tag (NULL when people supply it)
// into its Supplier.
func supplierOf(anUUID *uuid.UUID) tag.Supplier {
	if anUUID == nil {
		return tag.NoSupplier()
	}
	return tag.SuppliedByDevice(id.NewID(id.IDWithUUID[device.Device](*anUUID)))
}

// supplierValue is the device_id column of a Tag: NULL when it has no
// supplier.
func supplierValue(aSupplier tag.Supplier) any {
	if !aSupplier.HasDevice() {
		return nil
	}
	return aSupplier.DeviceID().UUID()
}

// sameSupplier reports whether the stored device_id names the writer's
// Device (both absent included).
func sameSupplier(stored *uuid.UUID, aSupplier tag.Supplier) bool {
	if stored == nil {
		return !aSupplier.HasDevice()
	}
	return aSupplier.HasDevice() && aSupplier.DeviceID().UUID() == *stored
}

func rawIDs(tagIDs []id.ID[tag.Tag]) []string {
	raw := make([]string, len(tagIDs))
	for i, tagID := range tagIDs {
		raw[i] = tagID.UUID().String()
	}
	return raw
}
