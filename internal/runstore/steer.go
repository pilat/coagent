package runstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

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
// A failed or stopped group with a list keeps it and goes on with the items that are not done. For a block inside a
// group, item says for which one; then the group goes on with its other unfinished items.
func (s *Store) RunAgain(ctx context.Context, runID int64, block string, item int) (Progress, error) {
	var progress Progress

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		current, err := loadRunTx(ctx, tx, runID)
		if err != nil {
			return err
		}

		if !current.state.Ended() {
			return fmt.Errorf("run #%d is still running; stop it first", runID)
		}

		if group, inside := pipeline.GroupOf(current.definition, block); inside {
			progress, err = s.againInsideTx(ctx, tx, current, group.Name, block, item)
			return err
		}

		execution, err := newestTx(ctx, tx, current.outer(), block)
		if err != nil {
			return err
		}

		if canContinue(current, execution) {
			progress, err = s.continueGroupTx(ctx, tx, current, execution)
			return err
		}

		progress, err = s.beginTx(ctx, tx, current.outer(), block)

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
			if err := stopGroupsTx(ctx, tx, current); err != nil {
				return err
			}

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
	_, err := tx.ExecContext(ctx, `UPDATE run_blocks SET state = 'stopped', reason = ?, ended_at = ?
		WHERE run_id = ? AND state = 'running' AND items IS NULL`, stoppedWithRun, time.Now().UTC(), runID)
	if err != nil {
		return fmt.Errorf("stop the executions of run %d: %w", runID, err)
	}

	return nil
}

// stoppedTx returns what a stop of the run ended, now or in an earlier try. Blocks that somebody stopped by hand
// are not the run's to end, nor is a session another sender has continued since.
func stoppedTx(ctx context.Context, tx *sql.Tx, runID int64) (Stopped, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(session_id, 0) FROM run_blocks stopped
		WHERE run_id = ? AND state = 'stopped' AND reason = ? AND items IS NULL AND NOT EXISTS (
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

// newestTx returns the last counting execution of a block that the walk has come to.
func newestTx(ctx context.Context, tx *sql.Tx, at walk, block string) (pipeline.Execution, error) {
	executions, err := executionsTx(ctx, tx, at)
	if err != nil {
		return pipeline.Execution{}, err
	}

	var newest pipeline.Execution

	for _, execution := range executions {
		if execution.Block == block {
			newest = execution
		}
	}

	if newest.ID == 0 {
		return pipeline.Execution{}, fmt.Errorf("run #%d has not come to a block %q", at.id, block)
	}

	return newest, nil
}

// beginTx starts the block anew without asking its connections, then moves the walk on.
func (s *Store) beginTx(ctx context.Context, tx *sql.Tx, at walk, name string) (Progress, error) {
	executions, err := executionsTx(ctx, tx, at)
	if err != nil {
		return Progress{}, err
	}

	if err := recountTx(ctx, tx, pipeline.Following(at.blocks, executions, name), pipeline.CountedNo); err != nil {
		return Progress{}, err
	}

	blocks := slices.DeleteFunc(slices.Clone(at.blocks.Blocks), func(block controllerapi.Block) bool {
		return block.Name != name
	})

	commands, _, err := s.startBlocksTx(ctx, tx, at, blocks)
	if err != nil {
		return Progress{}, err
	}

	progress, err := s.advanceTx(ctx, tx, at)
	progress.Commands = append(commands, progress.Commands...)

	return progress, err
}

// canContinue reports whether a group has a list with items that are not done. Without a list it begins anew.
func canContinue(current run, group pipeline.Execution) bool {
	unfinished := group.State == controllerapi.BlockFailed || group.State == controllerapi.BlockStopped

	return unfinished && group.Counted == pipeline.CountedNow && len(group.Items) > 0 &&
		current.inside(group, 1).forEach() != nil
}

// continueGroupTx carries a group on with its first item that is not done.
func (s *Store) continueGroupTx(
	ctx context.Context, tx *sql.Tx, current run, group pipeline.Execution,
) (Progress, error) {
	if err := reopenGroupTx(ctx, tx, current, group, 0); err != nil {
		return Progress{}, err
	}

	items, err := itemsTx(ctx, tx, group.ID)
	if err != nil {
		return Progress{}, err
	}

	return s.advanceTx(ctx, tx, current.inside(group, nextItem(group, items)))
}

func (s *Store) againInsideTx(
	ctx context.Context, tx *sql.Tx, current run, name, block string, item int,
) (Progress, error) {
	group, err := newestTx(ctx, tx, current.outer(), name)
	if err != nil {
		return Progress{}, err
	}

	if group.Counted != pipeline.CountedNow || len(group.Items) == 0 {
		return Progress{}, fmt.Errorf("run #%d has not come to a block %q", current.id, block)
	}

	if item == 0 && len(group.Items) == 1 {
		item = 1
	}

	if item < 1 || item > len(group.Items) {
		return Progress{}, fmt.Errorf("group %q has the items 1 to %d; name one of them", name, len(group.Items))
	}

	at := current.inside(group, item)
	if _, err := newestTx(ctx, tx, at, block); err != nil {
		return Progress{}, err
	}

	if err := reopenGroupTx(ctx, tx, current, group, item); err != nil {
		return Progress{}, err
	}

	return s.beginTx(ctx, tx, at, block)
}
