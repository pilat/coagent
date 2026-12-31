package pipelinestore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/schedule"
)

func (s *Store) addScheduleHistory(ctx context.Context, definition *controllerapi.Pipeline) error {
	if len(definition.Schedules) == 0 {
		return nil
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT cron, last_run_id, note FROM pipeline_schedules WHERE pipeline_id = ?`, definition.ID)
	if err != nil {
		return fmt.Errorf("list schedule history: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var expression, note string
		var lastRunID sql.NullInt64

		if err := rows.Scan(&expression, &lastRunID, &note); err != nil {
			return fmt.Errorf("scan schedule history: %w", err)
		}

		for i := range definition.Schedules {
			wanted := &definition.Schedules[i]
			if wanted.Cron == expression {
				wanted.LastRunID = lastRunID.Int64
				wanted.Note = note
				wanted.NextAt = nextAt(*wanted, s.now())
			}
		}
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate schedule history: %w", err)
	}

	return nil
}

func nextAt(wanted controllerapi.PipelineSchedule, now time.Time) *time.Time {
	if wanted.Paused {
		return nil
	}

	zone, err := time.LoadLocation(wanted.TimeZone)
	if err != nil {
		return nil
	}

	next, err := schedule.Next(wanted.Cron, zone, now)
	if err != nil || next.IsZero() {
		return nil
	}

	return &next
}
