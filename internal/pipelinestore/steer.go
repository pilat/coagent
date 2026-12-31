package pipelinestore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

const stoppedWithRun = "stopped with the run"

// Stopped names what still works after its run was stopped; the caller ends it.
type Stopped struct {
	Sessions   []int64
	Executions []int64
}

// RunAgain carries out one block and everything after it anew in a run that has ended. The block starts whatever
// its connections say, and the limits of the connections it can come back through start afresh.
func (s *Store) RunAgain(ctx context.Context, runID int64, block string) (Progress, error) {
	var progress Progress

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		current, err := loadRunTx(ctx, tx, runID)
		if err != nil {
			return err
		}

		if !current.state.Ended() {
			return fmt.Errorf("run #%d is still running; stop it first", runID)
		}

		executions, err := executionsTx(ctx, tx, runID)
		if err != nil {
			return err
		}

		if !slices.ContainsFunc(
			executions,
			func(execution pipeline.Execution) bool { return execution.Block == block },
		) {
			return fmt.Errorf("run #%d has not come to a block %q", runID, block)
		}

		replaced := pipeline.Following(current.definition, executions, block)
		if err := recountTx(ctx, tx, replaced, pipeline.CountedNo); err != nil {
			return err
		}

		progress, err = s.beginTx(ctx, tx, current, block)

		return err
	})
	if err != nil {
		return Progress{}, fmt.Errorf("run again: %w", err)
	}

	return progress, nil
}

// StopRun marks what runs as stopped, so that nothing more starts, and returns what is still at work.
// Repeating it on a stopped run returns that again, so an interrupted stop can be finished.
func (s *Store) StopRun(ctx context.Context, runID int64) (Stopped, error) {
	var stopped Stopped

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		current, err := loadRunTx(ctx, tx, runID)
		if err != nil {
			return err
		}

		if current.state.Ended() && current.state != controllerapi.RunStopped {
			return fmt.Errorf("run #%d has ended", runID)
		}

		if err := stopExecutionsTx(ctx, tx, runID); err != nil {
			return err
		}

		if !current.state.Ended() {
			if err := setRunStateTx(ctx, tx, runID, controllerapi.RunStopped); err != nil {
				return err
			}
		}

		stopped, err = stoppedTx(ctx, tx, runID)

		return err
	})
	if err != nil {
		return Stopped{}, fmt.Errorf("stop run: %w", err)
	}

	return stopped, nil
}

func stopExecutionsTx(ctx context.Context, tx *sql.Tx, runID int64) error {
	executions, err := executionsTx(ctx, tx, runID)
	if err != nil {
		return err
	}

	for _, execution := range executions {
		if execution.State.Ended() {
			continue
		}

		end := pipeline.Output{State: controllerapi.BlockStopped, Reason: stoppedWithRun}
		if err := endExecutionTx(ctx, tx, execution.ID, end); err != nil {
			return err
		}
	}

	return nil
}

// stoppedTx returns what a stop of the run ended, now or in an earlier try. Blocks that somebody stopped by hand
// are not the run's to end, nor is a session another sender has continued since.
func stoppedTx(ctx context.Context, tx *sql.Tx, runID int64) (Stopped, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(session_id, 0) FROM run_blocks stopped
		WHERE run_id = ? AND state = 'stopped' AND reason = ? AND NOT EXISTS (
			SELECT 1 FROM session_inbox WHERE session_id = stopped.session_id AND source IN ('user', 'agent')
			AND (state = 'pending' OR accepted_message_id IS NOT NULL) AND received_at > stopped.ended_at)
		ORDER BY id`, runID, stoppedWithRun)
	if err != nil {
		return Stopped{}, fmt.Errorf("list what run %d stopped: %w", runID, err)
	}
	defer rows.Close()

	var stopped Stopped

	for rows.Next() {
		var executionID, sessionID int64
		if err := rows.Scan(&executionID, &sessionID); err != nil {
			return Stopped{}, fmt.Errorf("scan what run %d stopped: %w", runID, err)
		}

		if sessionID != 0 {
			stopped.Sessions = append(stopped.Sessions, sessionID)
		} else {
			stopped.Executions = append(stopped.Executions, executionID)
		}
	}

	if err := rows.Err(); err != nil {
		return Stopped{}, fmt.Errorf("iterate what run %d stopped: %w", runID, err)
	}

	return stopped, nil
}

// beginTx starts the block without asking its connections, then moves the run on.
func (s *Store) beginTx(ctx context.Context, tx *sql.Tx, current run, block string) (Progress, error) {
	data, err := valuesTx(ctx, tx, current)
	if err != nil {
		return Progress{}, err
	}

	index := slices.IndexFunc(current.definition.Blocks, func(candidate controllerapi.Block) bool {
		return candidate.Name == block
	})
	definition := current.definition.Blocks[index]

	command, err := s.startBlockTx(ctx, tx, current, definition, data)
	if err != nil {
		return Progress{}, err
	}

	progress, err := s.advanceTx(ctx, tx, current)
	if command != nil {
		progress.Commands = append(progress.Commands, *command)
	}

	return progress, err
}
