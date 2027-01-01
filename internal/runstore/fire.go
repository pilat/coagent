package runstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipelinestore"
)

// Fire commits a minute's claim and its run together, or a note while the last run still works.
func (s *Store) Fire(ctx context.Context, due pipelinestore.Due) (Progress, error) {
	var progress Progress

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		progress, err = s.fireTx(ctx, tx, due)

		return err
	})
	if err != nil {
		return Progress{}, fmt.Errorf("fire schedule %q of pipeline %d: %w", due.Cron, due.PipelineID, err)
	}

	return progress, nil
}

func (s *Store) fireTx(ctx context.Context, tx *sql.Tx, due pipelinestore.Due) (Progress, error) {
	if marked, err := claimScheduleTx(ctx, tx, due); err != nil || !marked {
		return Progress{}, err
	}

	definition, err := pipelinestore.PipelineTx(ctx, tx, due.PipelineID)
	if err != nil {
		return Progress{}, fmt.Errorf("load the pipeline: %w", err)
	}

	wanted, _ := pipeline.FindSchedule(definition, due.Cron)
	if skipped, err := skipWhileRunningTx(ctx, tx, due, wanted); err != nil || skipped {
		return Progress{}, err
	}

	progress, err := s.startRunTx(ctx, tx, definition, Launch{
		PipelineID: due.PipelineID,
		Inputs:     wanted.Inputs,
		StartedBy:  controllerapi.StartedBySchedule,
	})
	if err != nil {
		return Progress{}, err
	}

	_, err = tx.ExecContext(ctx, `UPDATE pipeline_schedules SET last_run_id = ? WHERE pipeline_id = ? AND cron = ?`,
		progress.RunID, due.PipelineID, due.Cron)
	if err != nil {
		return Progress{}, fmt.Errorf("record schedule run: %w", err)
	}

	return progress, nil
}

func claimScheduleTx(ctx context.Context, tx *sql.Tx, due pipelinestore.Due) (bool, error) {
	result, err := tx.ExecContext(ctx, `UPDATE pipeline_schedules SET last_fired_at = ?, note = ''
		WHERE pipeline_id = ? AND cron = ? AND last_fired_at < ?`,
		due.Occurrence.UTC(), due.PipelineID, due.Cron, due.Occurrence.UTC())
	if err != nil {
		return false, fmt.Errorf("claim schedule minute: %w", err)
	}

	marked, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count claimed schedule minutes: %w", err)
	}

	return marked != 0, nil
}

func skipWhileRunningTx(
	ctx context.Context, tx *sql.Tx, due pipelinestore.Due, wanted controllerapi.PipelineSchedule,
) (bool, error) {
	var runID int64

	err := tx.QueryRowContext(ctx, `SELECT r.id FROM pipeline_schedules f JOIN runs r ON r.id = f.last_run_id
		WHERE f.pipeline_id = ? AND f.cron = ? AND r.state = 'running'`, due.PipelineID, due.Cron).Scan(&runID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read schedule's last run: %w", err)
	}

	zone, err := time.LoadLocation(wanted.TimeZone)
	if err != nil {
		return false, fmt.Errorf("load schedule zone: %w", err)
	}

	at := due.Occurrence.In(zone).Format("2 Jan 15:04")
	note := fmt.Sprintf("skipped %s (%s): run #%d was still running", at, zone, runID)

	_, err = tx.ExecContext(ctx, `UPDATE pipeline_schedules SET note = ? WHERE pipeline_id = ? AND cron = ?`,
		note, due.PipelineID, due.Cron)
	if err != nil {
		return false, fmt.Errorf("record skipped minute: %w", err)
	}

	return true, nil
}
