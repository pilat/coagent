package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

const executionColumns = `id, run_id, block, COALESCE(session_id, 0), state, counted, held, dead_end`

// SessionExecution returns the execution that a session carries out, or a zero value for a session of no run.
func (s *Store) SessionExecution(ctx context.Context, sessionID int64) (pipeline.Execution, error) {
	execution, err := scanExecution(s.db.QueryRowContext(ctx,
		`SELECT `+executionColumns+` FROM run_blocks WHERE session_id = ?`, sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return pipeline.Execution{}, nil
	}

	if err != nil {
		return pipeline.Execution{}, fmt.Errorf("load the execution of session %d: %w", sessionID, err)
	}

	return execution, nil
}

// RunningExecutions lists what a server that starts has to settle.
func (s *Store) RunningExecutions(ctx context.Context) ([]pipeline.Execution, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+executionColumns+` FROM run_blocks WHERE state = 'running' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list running executions: %w", err)
	}

	return scanExecutions(rows)
}

// executionsTx returns the executions that count, earlier rounds included, in the order they began.
func executionsTx(ctx context.Context, tx *sql.Tx, runID int64) ([]pipeline.Execution, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT `+executionColumns+` FROM run_blocks WHERE run_id = ? AND counted <> 'no' ORDER BY id`, runID)
	if err != nil {
		return nil, fmt.Errorf("list the executions of run %d: %w", runID, err)
	}

	return scanExecutions(rows)
}

func insertExecutionTx(
	ctx context.Context,
	tx *sql.Tx,
	runID int64,
	block string,
	sessionID int64,
	state controllerapi.BlockState,
) (int64, error) {
	now := time.Now().UTC()

	var endedAt any
	if state.Ended() {
		endedAt = now
	}

	result, err := tx.ExecContext(ctx, `INSERT INTO run_blocks (run_id, block, session_id, state, started_at, ended_at)
		VALUES (?, ?, NULLIF(?, 0), ?, ?, ?)`, runID, block, sessionID, state, now, endedAt)
	if err != nil {
		return 0, fmt.Errorf("insert an execution of block %q: %w", block, err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("execution id: %w", err)
	}

	return id, nil
}

func endExecutionTx(ctx context.Context, tx *sql.Tx, id int64, end pipeline.Output) error {
	_, err := tx.ExecContext(ctx, `UPDATE run_blocks SET state = ?, output = ?, errors = ?, output_cut = ?,
		errors_cut = ?, exit_status = ?, reason = ?, ended_at = ? WHERE id = ?`,
		end.State, end.Text, end.Errors, end.TextCut, end.ErrorsCut, end.ExitStatus, end.Reason, time.Now().UTC(), id)
	if err != nil {
		return fmt.Errorf("end execution %d: %w", id, err)
	}

	return nil
}

func recountTx(ctx context.Context, tx *sql.Tx, executions []pipeline.Execution, counted pipeline.Counted) error {
	for _, execution := range executions {
		_, err := tx.ExecContext(ctx, `UPDATE run_blocks SET counted = ? WHERE id = ?`, counted, execution.ID)
		if err != nil {
			return fmt.Errorf("recount execution %d: %w", execution.ID, err)
		}
	}

	return nil
}

func scanExecutions(rows *sql.Rows) ([]pipeline.Execution, error) {
	defer rows.Close()

	var executions []pipeline.Execution

	for rows.Next() {
		execution, err := scanExecution(rows)
		if err != nil {
			return nil, err
		}

		executions = append(executions, execution)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate executions: %w", err)
	}

	return executions, nil
}

func scanExecution(row rowScanner) (pipeline.Execution, error) {
	var execution pipeline.Execution
	var held string

	if err := row.Scan(&execution.ID, &execution.RunID, &execution.Block, &execution.SessionID,
		&execution.State, &execution.Counted, &held, &execution.DeadEnd); err != nil {
		return pipeline.Execution{}, fmt.Errorf("scan execution: %w", err)
	}

	if err := json.Unmarshal([]byte(held), &execution.Held); err != nil {
		return pipeline.Execution{}, fmt.Errorf("decode what execution %d led to: %w", execution.ID, err)
	}

	return execution, nil
}
