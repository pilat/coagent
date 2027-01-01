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
