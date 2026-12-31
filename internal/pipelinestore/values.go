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

	rows, err := tx.QueryContext(ctx, `SELECT block, state, output, output_cut, reason, errors_cut
		FROM run_blocks WHERE id IN (
			SELECT MAX(id) FROM run_blocks WHERE run_id = ? AND state IN ('done', 'failed', 'stopped')
			GROUP BY block)`, current.id)
	if err != nil {
		return pipeline.Values{}, fmt.Errorf("list the outputs of run %d: %w", current.id, err)
	}
	defer rows.Close()

	for rows.Next() {
		var block string
		var output pipeline.Output

		if err := rows.Scan(&block, &output.State, &output.Text, &output.TextCut,
			&output.Reason, &output.ErrorsCut); err != nil {
			return pipeline.Values{}, fmt.Errorf("scan an output: %w", err)
		}

		data.Blocks[block] = output
	}

	if err := rows.Err(); err != nil {
		return pipeline.Values{}, fmt.Errorf("iterate outputs: %w", err)
	}

	return data, nil
}
