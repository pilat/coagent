package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

const pipelineSelect = `SELECT p.id, j.work_dir, p.definition, p.revision, p.updated_at, p.saved_by, p.previous
	FROM pipelines p JOIN projects j ON j.id = p.project_id WHERE p.removed_at IS NULL AND `

// SettleModel turns a block's model and effort into what a session starts with now. It replaces a model that is
// no longer configured and an effort that the model does not accept.
type SettleModel func(model, effort string) (string, string, error)

// Store owns projects' pipelines and their schedules, and reads the runs that runstore writes.
type Store struct {
	db       *sql.DB
	sessions *sessionstore.Store
	settle   SettleModel
	now      func() time.Time
}

type rowScanner interface {
	Scan(dest ...any) error
}

// NewStore takes the rule by which a block's model is settled when the block starts, and the clock of schedules.
func NewStore(db *sql.DB, sessions *sessionstore.Store, settle SettleModel, now func() time.Time) *Store {
	return &Store{db: db, sessions: sessions, settle: settle, now: now}
}

// SavePipeline stores a validated definition: a new pipeline of its project when the ID is 0, else the next
// revision of the one that was edited. A name that the project uses already comes back as a problem.
func (s *Store) SavePipeline(
	ctx context.Context,
	projectID int64,
	definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	var problems []controllerapi.PipelineProblem

	if definition.SavedBy != controllerapi.SavedByChat {
		definition.SavedBy = controllerapi.SavedByOperator
	}

	var saved controllerapi.Pipeline

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		taken, err := nameTakenTx(ctx, tx, projectID, definition)
		if err != nil {
			return err
		}

		if taken {
			problems = []controllerapi.PipelineProblem{{
				Text: fmt.Sprintf("The project already has a pipeline named %q.", definition.Name),
			}}

			return nil
		}

		previous, err := previousPipelineTx(ctx, tx, definition.ID)
		if err != nil {
			return err
		}

		id, err := writePipelineTx(ctx, tx, projectID, definition)
		if err != nil {
			return err
		}

		if err := keepSchedulesTx(ctx, tx, id, previous, definition, s.now()); err != nil {
			return err
		}

		saved, err = PipelineTx(ctx, tx, id)

		return err
	})
	if err != nil {
		return controllerapi.Pipeline{}, nil, fmt.Errorf("save pipeline: %w", err)
	}

	return saved, problems, nil
}

// RemovePipeline takes the pipeline and its schedules away; its runs stay and go on.
func (s *Store) RemovePipeline(ctx context.Context, id int64) error {
	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE pipelines SET removed_at = ? WHERE id = ? AND removed_at IS NULL`,
			time.Now().UTC(), id)
		if err != nil {
			return fmt.Errorf("mark pipeline %d as removed: %w", id, err)
		}

		removed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("count removed pipelines: %w", err)
		}

		if removed == 0 {
			return controllerapi.ErrNoPipeline
		}

		_, err = tx.ExecContext(ctx, `DELETE FROM pipeline_schedules WHERE pipeline_id = ?`, id)
		if err != nil {
			return fmt.Errorf("remove schedules of pipeline %d: %w", id, err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("remove pipeline %d: %w", id, err)
	}

	return nil
}

// PipelineTx returns one pipeline unless it has been removed, for a change that needs it in its own transaction.
func PipelineTx(ctx context.Context, tx *sql.Tx, id int64) (controllerapi.Pipeline, error) {
	definition, err := scanPipeline(tx.QueryRowContext(ctx, pipelineSelect+`p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return controllerapi.Pipeline{}, controllerapi.ErrNoPipeline
	}

	return definition, err
}

func nameTakenTx(
	ctx context.Context,
	tx *sql.Tx,
	projectID int64,
	definition controllerapi.Pipeline,
) (bool, error) {
	var taken bool

	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pipelines
		WHERE project_id = ? AND name = ? AND id <> ? AND removed_at IS NULL)`,
		projectID, definition.Name, definition.ID).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("check the name: %w", err)
	}

	return taken, nil
}

func previousPipelineTx(ctx context.Context, tx *sql.Tx, id int64) (controllerapi.Pipeline, error) {
	if id == 0 {
		return controllerapi.Pipeline{}, nil
	}

	previous, err := PipelineTx(ctx, tx, id)
	if errors.Is(err, controllerapi.ErrNoPipeline) {
		return controllerapi.Pipeline{}, controllerapi.ErrPipelineChanged
	}

	return previous, err
}

func writePipelineTx(
	ctx context.Context,
	tx *sql.Tx,
	projectID int64,
	definition controllerapi.Pipeline,
) (int64, error) {
	document, err := json.Marshal(definition)
	if err != nil {
		return 0, fmt.Errorf("encode pipeline: %w", err)
	}

	if definition.ID == 0 {
		return insertPipelineTx(ctx, tx, projectID, definition, string(document))
	}

	return updatePipelineTx(ctx, tx, projectID, definition, string(document))
}

func insertPipelineTx(
	ctx context.Context,
	tx *sql.Tx,
	projectID int64,
	definition controllerapi.Pipeline,
	document string,
) (int64, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO pipelines
		(project_id, name, definition, revision, updated_at, saved_by)
		VALUES (?, ?, ?, 1, ?, ?)`, projectID, definition.Name, document, time.Now().UTC(), definition.SavedBy)
	if err != nil {
		return 0, fmt.Errorf("insert pipeline: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("pipeline id: %w", err)
	}

	return id, nil
}

func updatePipelineTx(
	ctx context.Context,
	tx *sql.Tx,
	projectID int64,
	definition controllerapi.Pipeline,
	document string,
) (int64, error) {
	result, err := tx.ExecContext(ctx, `UPDATE pipelines
		SET name = ?1, definition = ?2, revision = revision + 1, updated_at = ?3, saved_by = ?4,
			previous = CASE WHEN ?4 <> ?8 THEN NULL WHEN saved_by = ?8 THEN previous ELSE definition END
		WHERE id = ?5 AND project_id = ?6 AND revision = ?7 AND removed_at IS NULL`,
		definition.Name, document, time.Now().UTC(), definition.SavedBy,
		definition.ID, projectID, definition.Revision, controllerapi.SavedByChat)
	if err != nil {
		return 0, fmt.Errorf("update pipeline: %w", err)
	}

	updated, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count updated pipelines: %w", err)
	}

	if updated == 0 {
		return 0, controllerapi.ErrPipelineChanged
	}

	return definition.ID, nil
}

func scanPipeline(row rowScanner) (controllerapi.Pipeline, error) {
	var definition, stored controllerapi.Pipeline
	var document string
	var previous sql.NullString

	if err := row.Scan(&stored.ID, &stored.WorkDir, &document,
		&stored.Revision, &stored.UpdatedAt, &stored.SavedBy, &previous); err != nil {
		return controllerapi.Pipeline{}, fmt.Errorf("scan pipeline: %w", err)
	}

	if err := json.Unmarshal([]byte(document), &definition); err != nil {
		return controllerapi.Pipeline{}, fmt.Errorf("decode pipeline %d: %w", stored.ID, err)
	}

	definition.ID, definition.WorkDir = stored.ID, stored.WorkDir
	definition.Revision, definition.UpdatedAt = stored.Revision, stored.UpdatedAt
	definition.SavedBy = stored.SavedBy

	if previous.Valid {
		before := controllerapi.Pipeline{ID: stored.ID, WorkDir: stored.WorkDir, Revision: stored.Revision}
		if err := json.Unmarshal([]byte(previous.String), &before); err != nil {
			return controllerapi.Pipeline{}, fmt.Errorf("decode previous pipeline %d: %w", stored.ID, err)
		}

		definition.Previous = &before
	}

	return definition, nil
}
