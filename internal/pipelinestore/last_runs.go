package pipelinestore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (s *Store) addLastRuns(ctx context.Context, pipelines []controllerapi.Pipeline) error {
	places := make(map[int64]int, len(pipelines))
	ids := make([]int64, 0, len(pipelines))

	for i, definition := range pipelines {
		places[definition.ID] = i
		ids = append(ids, definition.ID)
	}

	encoded, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("encode pipeline ids: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT pipeline_id, id, state, created_at, ended_at FROM runs
		WHERE id IN (SELECT (SELECT MAX(id) FROM runs WHERE pipeline_id = listed.value) FROM json_each(?) listed)`,
		string(encoded))
	if err != nil {
		return fmt.Errorf("list the last runs of pipelines: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var pipelineID int64
		var last controllerapi.RunSummary

		if err := rows.Scan(&pipelineID, &last.ID, &last.State, &last.StartedAt, &last.EndedAt); err != nil {
			return fmt.Errorf("scan the last run of a pipeline: %w", err)
		}

		pipelines[places[pipelineID]].LastRun = &last
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate the last runs of pipelines: %w", err)
	}

	return nil
}
