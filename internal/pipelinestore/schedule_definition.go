package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

func keepSchedulesTx(
	ctx context.Context, tx *sql.Tx, id int64, previous, definition controllerapi.Pipeline, now time.Time,
) error {
	expressions := make([]string, 0, len(definition.Schedules))

	for _, wanted := range definition.Schedules {
		expressions = append(expressions, wanted.Cron)

		old, exists := pipeline.FindSchedule(previous, wanted.Cron)
		if exists && old.TimeZone == wanted.TimeZone && old.Paused == wanted.Paused {
			continue
		}

		_, err := tx.ExecContext(ctx, `INSERT INTO pipeline_schedules (pipeline_id, cron, last_fired_at)
			VALUES (?, ?, ?) ON CONFLICT (pipeline_id, cron) DO UPDATE SET last_fired_at = excluded.last_fired_at`,
			id, wanted.Cron, now.UTC())
		if err != nil {
			return fmt.Errorf("keep schedule %q: %w", wanted.Cron, err)
		}
	}

	encoded, err := json.Marshal(expressions)
	if err != nil {
		return fmt.Errorf("encode schedules: %w", err)
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM pipeline_schedules
		WHERE pipeline_id = ? AND cron NOT IN (SELECT value FROM json_each(?))`, id, string(encoded))
	if err != nil {
		return fmt.Errorf("drop removed schedules: %w", err)
	}

	return nil
}
