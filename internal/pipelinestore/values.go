package pipelinestore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pilat/coagent/internal/pipeline"
)

// valuesTx reads each block's newest real end; skipping a later round does not erase its earlier work.
func valuesTx(ctx context.Context, tx *sql.Tx, current run) (pipeline.Values, error) {
	data := pipeline.Values{Inputs: current.inputs, Blocks: make(map[string]pipeline.Output)}

	rows, err := tx.QueryContext(
		ctx,
		`SELECT block, session_id IS NOT NULL, state, output, errors, output_cut, errors_cut,
			exit_status, reason, substr(log, ?), log_bytes
		FROM run_blocks WHERE id IN (
			SELECT MAX(id) FROM run_blocks WHERE run_id = ? AND state IN ('done', 'failed', 'stopped')
			GROUP BY block)`,
		-(HandedOnBytes + OutputMargin()),
		current.id,
	)
	if err != nil {
		return pipeline.Values{}, fmt.Errorf("list the outputs of run %d: %w", current.id, err)
	}
	defer rows.Close()

	for rows.Next() {
		var block string
		var ai bool
		var output pipeline.Output
		var log []byte
		var written int64

		if err := rows.Scan(&block, &ai, &output.State, &output.Text, &output.Errors,
			&output.TextCut, &output.ErrorsCut, &output.ExitStatus, &output.Reason, &log, &written); err != nil {
			return pipeline.Values{}, fmt.Errorf("scan an output: %w", err)
		}

		if ai {
			output.Log, output.LogCut = output.Text, output.TextCut
		} else {
			capturedCut := written > int64(len(log))
			output.Log, output.LogCut = handOn(string(log), capturedCut)
		}

		data.Blocks[block] = output
	}

	if err := rows.Err(); err != nil {
		return pipeline.Values{}, fmt.Errorf("iterate outputs: %w", err)
	}

	return data, nil
}
