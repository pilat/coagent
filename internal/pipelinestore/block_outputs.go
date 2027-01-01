package pipelinestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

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
