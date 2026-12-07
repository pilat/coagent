package sessionstore

import (
	"context"
	"encoding/json"
	"fmt"
)

// CallMessage is one owning session's stored assistant message with tool calls.
type CallMessage struct {
	SessionID int64
	ToolCalls json.RawMessage
}

// CallMessages includes compacted assistant messages, excluding rejected responses.
func (s *Store) CallMessages(ctx context.Context, sessionIDs []int64, callIDs []string) ([]CallMessage, error) {
	owners, err := json.Marshal(sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("encode call owner sessions: %w", err)
	}

	calls, err := json.Marshal(callIDs)
	if err != nil {
		return nil, fmt.Errorf("encode requested calls: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT session_id, tool_calls FROM messages
		WHERE session_id IN (SELECT value FROM json_each(?)) AND role = 'assistant'
		AND rejected_reason IS NULL AND EXISTS (SELECT 1 FROM json_each(messages.tool_calls) item
			WHERE json_extract(item.value, '$.ID') IN (SELECT value FROM json_each(?)))
		ORDER BY id`, owners, calls)
	if err != nil {
		return nil, fmt.Errorf("read call messages: %w", err)
	}
	defer rows.Close()

	var messages []CallMessage

	for rows.Next() {
		var message CallMessage
		var raw string

		if err := rows.Scan(&message.SessionID, &raw); err != nil {
			return nil, fmt.Errorf("scan call message: %w", err)
		}

		message.ToolCalls = json.RawMessage(raw)
		messages = append(messages, message)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate call messages: %w", err)
	}

	return messages, nil
}
