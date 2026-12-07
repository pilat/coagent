package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// CallMessage is one owning session's stored assistant message with tool calls.
type CallMessage struct {
	SessionID int64
	ToolCalls json.RawMessage
}

// CallResult reads the first result stored after the response carrying the call.
func (s *Store) CallResult(ctx context.Context, sessionID int64, callID string) (string, string, error) {
	var state, content string

	err := s.db.QueryRowContext(ctx, `SELECT CASE WHEN result.tool_error THEN 'failed' ELSE 'completed' END,
		COALESCE(result.content, '') FROM messages result
		WHERE result.session_id = ? AND result.role = 'tool' AND result.tool_call_id = ?
		AND result.id > (SELECT opening.id FROM messages opening WHERE opening.session_id = result.session_id
			AND opening.role = 'assistant' AND opening.rejected_reason IS NULL
			AND EXISTS (SELECT 1 FROM json_each(opening.tool_calls) call WHERE json_extract(call.value, '$.ID') = ?)
			ORDER BY opening.id LIMIT 1)
		ORDER BY result.id LIMIT 1`, sessionID, callID, callID).Scan(&state, &content)
	if errors.Is(err, sql.ErrNoRows) {
		return "pending", "", nil
	}

	if err != nil {
		return "", "", fmt.Errorf("read call result: %w", err)
	}

	return state, content, nil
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
