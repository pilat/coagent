package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

// run is a stored run with the document it walks.
type run struct {
	id          int64
	projectID   int64
	projectName string
	workDir     string
	inputs      map[string]string
	state       controllerapi.RunState
	definition  controllerapi.Pipeline
}

func startedRunTx(ctx context.Context, tx *sql.Tx, key string) (Progress, error) {
	if key == "" {
		return Progress{}, nil
	}

	var progress Progress

	err := tx.QueryRowContext(ctx, `SELECT id, state FROM runs WHERE start_key = ?`, key).
		Scan(&progress.RunID, &progress.State)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Progress{}, fmt.Errorf("look for the run of this key: %w", err)
	}

	return progress, nil
}

func insertRunTx(ctx context.Context, tx *sql.Tx, definition controllerapi.Pipeline, launch Launch) (int64, error) {
	document, err := json.Marshal(definition)
	if err != nil {
		return 0, fmt.Errorf("encode pipeline: %w", err)
	}

	given := launch.Inputs
	if given == nil {
		given = map[string]string{}
	}

	inputs, err := json.Marshal(given)
	if err != nil {
		return 0, fmt.Errorf("encode inputs: %w", err)
	}

	id, err := nextRunIDTx(ctx, tx)
	if err != nil {
		return 0, err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO runs
		(id, pipeline_id, definition, inputs, state, started_by, start_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?)`,
		id, definition.ID, string(document), string(inputs), controllerapi.RunRunning,
		launch.StartedBy, launch.Key, time.Now().UTC())
	if err != nil {
		return 0, fmt.Errorf("insert run: %w", err)
	}

	return id, nil
}

// nextRunIDTx draws from the sequence of sessions, so that a number names either a run or a session.
func nextRunIDTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	_, err := tx.ExecContext(ctx, `INSERT INTO sqlite_sequence (name, seq)
		SELECT 'sessions', 0 WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'sessions')`)
	if err != nil {
		return 0, fmt.Errorf("begin the sequence of sessions: %w", err)
	}

	var id int64

	err = tx.QueryRowContext(ctx,
		`UPDATE sqlite_sequence SET seq = seq + 1 WHERE name = 'sessions' RETURNING seq`).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("draw a run id: %w", err)
	}

	return id, nil
}

func loadRunTx(ctx context.Context, tx *sql.Tx, id int64) (run, error) {
	current := run{id: id}
	var document, inputs string

	err := tx.QueryRowContext(ctx, `SELECT j.id, j.name, j.work_dir, r.inputs, r.state, r.definition
		FROM runs r JOIN pipelines p ON p.id = r.pipeline_id JOIN projects j ON j.id = p.project_id WHERE r.id = ?`, id).
		Scan(&current.projectID, &current.projectName, &current.workDir, &inputs, &current.state, &document)
	if errors.Is(err, sql.ErrNoRows) {
		return run{}, fmt.Errorf("run %d not found", id)
	}

	if err != nil {
		return run{}, fmt.Errorf("load run %d: %w", id, err)
	}

	if err := json.Unmarshal([]byte(document), &current.definition); err != nil {
		return run{}, fmt.Errorf("decode the pipeline of run %d: %w", id, err)
	}

	if err := json.Unmarshal([]byte(inputs), &current.inputs); err != nil {
		return run{}, fmt.Errorf("decode the inputs of run %d: %w", id, err)
	}

	return current, nil
}

func setRunStateTx(ctx context.Context, tx *sql.Tx, id int64, state controllerapi.RunState) error {
	var endedAt any
	if state.Ended() {
		endedAt = time.Now().UTC()
	}

	if _, err := tx.ExecContext(ctx, `UPDATE runs SET state = ?, ended_at = ? WHERE id = ?`,
		state, endedAt, id); err != nil {
		return fmt.Errorf("set the state of run %d: %w", id, err)
	}

	if !state.Ended() {
		return nil
	}

	// A refused notification must leave the run's end written.
	if err := tellChatTx(ctx, tx, id, state); err != nil {
		logger.Ctx(ctx).Named("pipelinestore").Warn("tell_project_chat", zap.Int64("run_id", id), zap.Error(err))
	}

	return nil
}
