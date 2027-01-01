package pipelinestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

var runEnds = map[controllerapi.RunState]string{
	controllerapi.RunSucceeded: "succeeded",
	controllerapi.RunFailed:    "failed",
	controllerapi.RunStopped:   "was stopped",
}

// tellChatTx writes one line into the project's chat when a run that it started ends; other runs tell nobody.
// The newest execution distinguishes a new end after RunAgain from a duplicate of the same end.
func tellChatTx(ctx context.Context, tx *sql.Tx, runID int64, state controllerapi.RunState) error {
	var projectID, last int64
	var name string

	err := tx.QueryRowContext(ctx, `SELECT p.project_id, json_extract(r.definition, '$.name'),
			(SELECT COALESCE(MAX(id), 0) FROM run_blocks WHERE run_id = r.id)
		FROM runs r JOIN pipelines p ON p.id = r.pipeline_id
		WHERE r.id = ? AND r.started_by = ?`,
		runID, controllerapi.StartedByChat).Scan(&projectID, &name, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("look for the chat that started run %d: %w", runID, err)
	}

	line := fmt.Sprintf("[Signal from coagent: run #%d of pipeline %q, which you started, %s. "+
		"Read it with read_run (run_id %d).]", runID, name, runEnds[state], runID)

	err = sessionstore.TellProjectChatTx(ctx, tx, projectID, sessionstore.Input{
		Source: sessionwire.InputSourceSubagent, Content: line,
		DeliveryKey: fmt.Sprintf("run:%d:%d", runID, last),
		Attributes: map[string]any{
			sessionwire.InputAttributeSignalRunID:  runID,
			sessionwire.InputAttributeSignalNotice: fmt.Sprintf("🔔 run #%d of %s %s", runID, name, runEnds[state]),
		},
	})
	if err != nil {
		return fmt.Errorf("tell the chat about run %d: %w", runID, err)
	}

	return nil
}
