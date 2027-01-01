package runstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipelinestore"
)

// Launch is what starts a run. A repeated Key starts nothing and answers with the first run.
type Launch struct {
	PipelineID int64
	Inputs     map[string]string
	StartedBy  string
	Key        string
}

// Progress is what one committed change of a run leaves to do. Sessions of AI blocks need nothing: their first
// message wakes them.
type Progress struct {
	RunID    int64
	State    controllerapi.RunState
	Commands []Command
}

// StartRun launches the pipeline and everything that begins with it in one transaction.
func (s *Store) StartRun(ctx context.Context, launch Launch) (Progress, error) {
	var progress Progress

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		started, err := startedRunTx(ctx, tx, launch.Key)
		if err != nil || started.RunID != 0 {
			progress = started
			return err
		}

		definition, err := pipelinestore.PipelineTx(ctx, tx, launch.PipelineID)
		if err != nil {
			return fmt.Errorf("load the pipeline: %w", err)
		}

		progress, err = s.startRunTx(ctx, tx, definition, launch)

		return err
	})
	if err != nil {
		return Progress{}, fmt.Errorf("start run: %w", err)
	}

	return progress, nil
}

// EndBlock masks and bounds what a block hands on, then atomically records its end, judges and starts what follows.
// A repeated or late end changes nothing and returns an empty Progress.
func (s *Store) EndBlock(ctx context.Context, executionID int64, end pipeline.Output) (Progress, error) {
	var progress Progress

	end = handOnOutput(end)

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		execution, err := scanExecution(tx.QueryRowContext(ctx,
			`SELECT `+executionColumns+` FROM run_blocks WHERE id = ? AND state = 'running'`, executionID))
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return err
		}

		current, err := loadRunTx(ctx, tx, execution.RunID)
		if err != nil {
			return err
		}

		if err := endExecutionTx(ctx, tx, executionID, end); err != nil {
			return err
		}

		if err := judgeTx(ctx, tx, current, execution, end.State); err != nil {
			return err
		}

		progress, err = s.advanceTx(ctx, tx, current)

		return err
	})
	if err != nil {
		return Progress{}, fmt.Errorf("end block: %w", err)
	}

	return progress, nil
}

func (s *Store) startRunTx(
	ctx context.Context, tx *sql.Tx, definition controllerapi.Pipeline, launch Launch,
) (Progress, error) {
	if err := pipeline.RequireInputs(definition, launch.Inputs); err != nil {
		return Progress{}, fmt.Errorf("check the inputs: %w", err)
	}

	id, err := insertRunTx(ctx, tx, definition, launch)
	if err != nil {
		return Progress{}, err
	}

	current, err := loadRunTx(ctx, tx, id)
	if err != nil {
		return Progress{}, err
	}

	return s.advanceTx(ctx, tx, current)
}

// judgeTx stores where the end leads, so that no later data or count can change it.
func judgeTx(
	ctx context.Context,
	tx *sql.Tx,
	current run,
	execution pipeline.Execution,
	state controllerapi.BlockState,
) error {
	executions, err := executionsTx(ctx, tx, current.id)
	if err != nil {
		return err
	}

	data, err := valuesTx(ctx, tx, current)
	if err != nil {
		return err
	}

	held, deadEnd := pipeline.Judge(current.definition, execution.Block, state, executions, data)

	encoded, err := json.Marshal(held)
	if err != nil {
		return fmt.Errorf("encode what execution %d led to: %w", execution.ID, err)
	}

	if _, err := tx.ExecContext(ctx, `UPDATE run_blocks SET held = ?, dead_end = ? WHERE id = ?`,
		string(encoded), deadEnd, execution.ID); err != nil {
		return fmt.Errorf("store what execution %d led to: %w", execution.ID, err)
	}

	return nil
}

// advanceTx derives and commits what follows from the run's executions.
func (s *Store) advanceTx(ctx context.Context, tx *sql.Tx, current run) (Progress, error) {
	executions, err := executionsTx(ctx, tx, current.id)
	if err != nil {
		return Progress{}, err
	}

	move := pipeline.Next(current.definition, executions)
	progress := Progress{RunID: current.id, State: move.State}

	round := slices.DeleteFunc(slices.Clone(executions), func(execution pipeline.Execution) bool {
		return execution.Counted != pipeline.CountedNow || !slices.Contains(move.Round, execution.Block)
	})
	if err := recountTx(ctx, tx, round, pipeline.CountedRound); err != nil {
		return Progress{}, err
	}

	for _, block := range move.Skip {
		if _, err := insertExecutionTx(ctx, tx, current.id, block.Name, 0, controllerapi.BlockSkipped); err != nil {
			return Progress{}, err
		}
	}

	data, err := valuesTx(ctx, tx, current)
	if err != nil {
		return Progress{}, err
	}

	for _, block := range move.Start {
		command, err := s.startBlockTx(ctx, tx, current, block, data)
		if err != nil {
			return Progress{}, err
		}

		if command != nil {
			progress.Commands = append(progress.Commands, *command)
		}
	}

	return progress, setRunStateTx(ctx, tx, current.id, move.State)
}
