package pipelinestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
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

// BlockOutput returns the masked end of what a command block wrote. A secret split by the cut is left out whole.
func (s *Store) BlockOutput(ctx context.Context, executionID int64, maxBytes int) (controllerapi.BlockOutput, error) {
	var output controllerapi.BlockOutput
	var log []byte
	var written int64

	err := s.db.QueryRowContext(ctx, `SELECT run_id, log, log_bytes FROM run_blocks
		WHERE id = ? AND session_id IS NULL AND state <> 'skipped'`,
		executionID).
		Scan(&output.RunID, &log, &written)
	if errors.Is(err, sql.ErrNoRows) {
		return controllerapi.BlockOutput{}, controllerapi.ErrNoBlockOutput
	}

	if err != nil {
		return controllerapi.BlockOutput{}, fmt.Errorf("load the output of execution %d: %w", executionID, err)
	}

	masked, dropped := logger.RedactTail(string(log), maxBytes)
	output.Content = []byte(masked)
	output.OmittedBytes = written - int64(len(log)) + int64(dropped)

	return output, nil
}

// HandedOn returns the masked text that an ended execution passes to later blocks.
func (s *Store) HandedOn(ctx context.Context, executionID int64) (string, error) {
	var text string

	err := s.db.QueryRowContext(ctx, `SELECT output FROM run_blocks WHERE id = ?`, executionID).Scan(&text)
	if err != nil {
		return "", fmt.Errorf("load what execution %d handed on: %w", executionID, err)
	}

	return text, nil
}

// startBlockTx returns the command that the caller has to run, or nil after it created an AI block's session.
func (s *Store) startBlockTx(
	ctx context.Context,
	tx *sql.Tx,
	current run,
	block controllerapi.Block,
	data pipeline.Values,
) (*Command, error) {
	if block.Kind == controllerapi.BlockKindAI {
		return nil, s.startSessionTx(ctx, tx, current, block, data.Message(block.Settings().Message))
	}

	id, err := insertExecutionTx(ctx, tx, current.id, block.Name, 0, controllerapi.BlockRunning)
	if err != nil {
		return nil, err
	}

	return &Command{
		ExecutionID: id,
		RunID:       current.id,
		ProjectID:   current.projectID,
		WorkDir:     current.workDir,
		Image:       current.definition.Image,
		Kind:        block.Kind,
		Script:      block.Script,
		Environment: data.Environment(current.definition, block.Name),
	}, nil
}
