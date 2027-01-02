package runstore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

// Command is a program that the caller has to run now that its execution is committed.
type Command struct {
	ExecutionID int64
	RunID       int64
	ProjectID   int64
	WorkDir     string
	Image       string
	Kind        controllerapi.BlockKind
	Script      string
	Environment map[string]string
}

// ExecutionRuns reports whether the execution is still meant to run.
func (s *Store) ExecutionRuns(ctx context.Context, id int64) (bool, error) {
	var runs bool

	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM run_blocks WHERE id = ? AND state = 'running')`, id).Scan(&runs)
	if err != nil {
		return false, fmt.Errorf("check execution %d: %w", id, err)
	}

	return runs, nil
}

// SaveLog keeps the end of what a command has written so far; written counts all of it.
func (s *Store) SaveLog(ctx context.Context, executionID int64, log []byte, written int64) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE run_blocks SET log = ?, log_bytes = ? WHERE id = ?`,
		log,
		written,
		executionID,
	)
	if err != nil {
		return fmt.Errorf("save the output of execution %d: %w", executionID, err)
	}

	return nil
}

// startBlockTx returns the commands that the caller has to run; an AI block's session needs none. The second value is
// a group that has ended at once.
func (s *Store) startBlockTx(
	ctx context.Context,
	tx *sql.Tx,
	at walk,
	block controllerapi.Block,
	data pipeline.Values,
) ([]Command, *pipeline.Execution, error) {
	switch block.Kind {
	case controllerapi.BlockKindGroup:
		return s.startGroupTx(ctx, tx, at, block, data)
	case controllerapi.BlockKindAI:
		return nil, nil, s.startSessionTx(ctx, tx, at, block, data.Message(block.Settings().Message))
	case controllerapi.BlockKindBash, controllerapi.BlockKindPython, controllerapi.BlockKindJavaScript:
	}

	id, err := insertExecutionTx(ctx, tx, at, block.Name, 0, controllerapi.BlockRunning)
	if err != nil {
		return nil, nil, err
	}

	return []Command{{
		ExecutionID: id,
		RunID:       at.id,
		ProjectID:   at.projectID,
		WorkDir:     at.workDir,
		Image:       at.definition.Image,
		Kind:        block.Kind,
		Script:      block.Script,
		Environment: data.Environment(at.definition, block.Name),
	}}, nil, nil
}
