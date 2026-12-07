package sessionstore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// StepCalls holds a stored response's calls and their result states.
type StepCalls struct {
	ToolCalls json.RawMessage
	States    map[string]string
}

func (s *Store) stepCalls(ctx context.Context, sessionID int64, messageIDs []int64) (map[int64]StepCalls, error) {
	if len(messageIDs) == 0 {
		return map[int64]StepCalls{}, nil
	}

	ids, err := json.Marshal(messageIDs)
	if err != nil {
		return nil, fmt.Errorf("encode step messages: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT m.id, m.tool_calls,
		(SELECT json_group_object(json_extract(call.value, '$.ID'),
			COALESCE((SELECT CASE WHEN result.tool_error THEN 'failed' ELSE 'completed' END FROM messages result
				WHERE result.session_id = m.session_id AND result.role = 'tool' AND result.id > m.id
				AND result.tool_call_id = json_extract(call.value, '$.ID') ORDER BY result.id LIMIT 1), 'pending'))
			FROM json_each(m.tool_calls) call)
		FROM messages m
		WHERE m.session_id = ? AND m.id IN (SELECT value FROM json_each(?))
		AND m.role = 'assistant' AND m.rejected_reason IS NULL AND json_array_length(m.tool_calls) > 0
		ORDER BY m.id`, sessionID, ids)
	if err != nil {
		return nil, fmt.Errorf("read step calls: %w", err)
	}
	defer rows.Close()

	steps := make(map[int64]StepCalls)

	for rows.Next() {
		var messageID int64

		var raw, states string

		if err := rows.Scan(&messageID, &raw, &states); err != nil {
			return nil, fmt.Errorf("scan step calls: %w", err)
		}

		step := StepCalls{ToolCalls: json.RawMessage(raw)}
		if err := json.Unmarshal([]byte(states), &step.States); err != nil {
			return nil, fmt.Errorf("decode step call states: %w", err)
		}

		steps[messageID] = step
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate step calls: %w", err)
	}

	return steps, nil
}

func (s *Store) chatStepCalls(ctx context.Context, sessionID int64, outputs []ChatOutput) error {
	var ids []int64

	for _, output := range outputs {
		if output.messageID > 0 {
			ids = append(ids, output.messageID)
		}
	}

	calls, err := s.stepCalls(ctx, sessionID, ids)
	if err != nil {
		return err
	}

	for i := range outputs {
		outputs[i].StepCalls = calls[outputs[i].messageID]
	}

	return nil
}

func stepMessageID(key string) int64 {
	var id int64

	if _, err := fmt.Sscanf(key, "message:%d:reply", &id); err != nil || !strings.HasSuffix(key, ":reply") {
		return 0
	}

	return id
}
