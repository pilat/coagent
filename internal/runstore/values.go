package runstore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pilat/coagent/internal/pipeline"
)

// valuesTx reads each block's newest real end; skipping a later round does not erase its earlier work.
// A walk through a group reads its own item's blocks and those of the pipeline around the group.
func valuesTx(ctx context.Context, tx *sql.Tx, at walk) (pipeline.Values, error) {
	data := pipeline.Values{Inputs: at.inputs, Blocks: make(map[string]pipeline.Output), Item: at.currentItem()}

	rows, err := tx.QueryContext(
		ctx,
		`SELECT block, session_id IS NOT NULL OR items IS NOT NULL, state, output, errors, output_cut, errors_cut,
			exit_status, reason, substr(log, ?), log_bytes
		FROM run_blocks WHERE id IN (
			SELECT MAX(id) FROM run_blocks WHERE run_id = ? AND state IN ('done', 'failed', 'stopped')
				AND (group_id IS NULL OR group_id = ? AND item = ?)
			GROUP BY block)`,
		-(HandedOnBytes + OutputMargin()),
		at.id,
		at.group.ID,
		at.item,
	)
	if err != nil {
		return pipeline.Values{}, fmt.Errorf("list the outputs of run %d: %w", at.id, err)
	}
	defer rows.Close()

	for rows.Next() {
		var block string
		var answers bool
		var output pipeline.Output
		var log []byte
		var written int64

		if err := rows.Scan(&block, &answers, &output.State, &output.Text, &output.Errors,
			&output.TextCut, &output.ErrorsCut, &output.ExitStatus, &output.Reason, &log, &written); err != nil {
			return pipeline.Values{}, fmt.Errorf("scan an output: %w", err)
		}

		if answers {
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
