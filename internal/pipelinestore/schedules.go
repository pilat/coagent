package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/schedule"
)

// Due identifies one schedule occurrence in the current minute.
type Due struct {
	PipelineID int64
	Cron       string
	Occurrence time.Time
}

// DueSchedules returns this minute's matching schedules and any errors in other pipelines.
func (s *Store) DueSchedules(ctx context.Context, now time.Time) ([]Due, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, f.cron, f.last_fired_at, p.definition
		FROM pipeline_schedules f JOIN pipelines p ON p.id = f.pipeline_id
		WHERE p.removed_at IS NULL ORDER BY p.id`)
	if err != nil {
		return nil, fmt.Errorf("list pipeline schedules: %w", err)
	}
	defer rows.Close()

	return readDueSchedules(rows, now)
}

// Fire commits a minute's claim and its run together, or a note while the last run still works.
func (s *Store) Fire(ctx context.Context, due Due) (Progress, error) {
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

func readDueSchedules(rows *sql.Rows, now time.Time) ([]Due, error) {
	var found []Due
	var failed error
	var pipelineID int64
	var definition controllerapi.Pipeline
	var decodeErr error

	for rows.Next() {
		due := Due{Occurrence: now.Truncate(time.Minute)}
		var firedAt time.Time
		var document string

		if err := rows.Scan(&due.PipelineID, &due.Cron, &firedAt, &document); err != nil {
			return found, errors.Join(failed, fmt.Errorf("scan pipeline schedule: %w", err))
		}

		if due.PipelineID != pipelineID {
			pipelineID = due.PipelineID
			definition = controllerapi.Pipeline{}

			decodeErr = json.Unmarshal([]byte(document), &definition)
			if decodeErr != nil {
				failed = errors.Join(failed, fmt.Errorf("decode pipeline %d: %w", due.PipelineID, decodeErr))
			}
		}

		if decodeErr != nil {
			continue
		}

		isDue, err := scheduleDue(definition, due.Cron, &firedAt, now)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("schedule %q of pipeline %d: %w", due.Cron, due.PipelineID, err))
			continue
		}

		if isDue {
			found = append(found, due)
		}
	}

	if err := rows.Err(); err != nil {
		failed = errors.Join(failed, fmt.Errorf("iterate pipeline schedules: %w", err))
	}

	return found, failed
}

func (s *Store) fireTx(ctx context.Context, tx *sql.Tx, due Due) (Progress, error) {
	if marked, err := claimScheduleTx(ctx, tx, due); err != nil || !marked {
		return Progress{}, err
	}

	definition, err := pipelineTx(ctx, tx, due.PipelineID)
	if err != nil {
		return Progress{}, err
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

func claimScheduleTx(ctx context.Context, tx *sql.Tx, due Due) (bool, error) {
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

func scheduleDue(
	definition controllerapi.Pipeline,
	expression string,
	firedAt *time.Time,
	now time.Time,
) (bool, error) {
	wanted, exists := pipeline.FindSchedule(definition, expression)
	if !exists || wanted.Paused {
		return false, nil
	}

	zone, err := time.LoadLocation(wanted.TimeZone)
	if err != nil {
		return false, fmt.Errorf("load schedule zone: %w", err)
	}

	isDue, err := schedule.Due(expression, zone, firedAt, now)
	if err != nil {
		return false, fmt.Errorf("check schedule minute: %w", err)
	}

	return isDue, nil
}

func skipWhileRunningTx(
	ctx context.Context, tx *sql.Tx, due Due, wanted controllerapi.PipelineSchedule,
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
