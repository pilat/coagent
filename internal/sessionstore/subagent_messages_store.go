package sessionstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
	"unicode/utf8"
)

// Clip widths of a subagent conversation entry, in characters.
const (
	subagentMessageTextRunes = 4000
	subagentToolResultRunes  = 400
)

// SubagentMessage is one stored message of a subagent's conversation, its content clipped.
type SubagentMessage struct {
	ID         int64
	CreatedAt  time.Time
	Role       string
	Content    string
	Clipped    bool
	ToolCalls  json.RawMessage
	ToolName   string
	ToolCallID string
	ToolError  bool
	Reasoning  bool
	Compacted  bool
	// Round is 0 when the round boundaries before the message are unknown.
	Round int64
}

// SubagentMessages returns the newest limit messages of childID below before, or of all when before
// is 0, oldest first, and whether older ones remain. Compacted messages are included; rejected are not.
func (s *Store) SubagentMessages(
	ctx context.Context,
	childID, before int64,
	limit int,
) ([]SubagentMessage, bool, error) {
	if limit <= 0 {
		return nil, false, errors.New("subagent message limit must be positive")
	}

	if before <= 0 {
		before = math.MaxInt64
	}

	rows, err := s.db.QueryContext(ctx, `SELECT id, role,
		substr(COALESCE(content, ''), 1, CASE role WHEN 'tool' THEN ?1 ELSE ?2 END + 1),
		COALESCE(tool_calls, ''), COALESCE(tool_name, ''), COALESCE(tool_call_id, ''), tool_error,
		COALESCE(reasoning_content, '') <> '', compacted_at IS NOT NULL, created_at
		FROM messages WHERE session_id = ?3 AND id < ?4 AND rejected_reason IS NULL
		ORDER BY id DESC LIMIT ?5`,
		subagentToolResultRunes, subagentMessageTextRunes, childID, before, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("load subagent messages: %w", err)
	}
	defer rows.Close()

	var messages []SubagentMessage

	for rows.Next() {
		var msg SubagentMessage

		var calls string
		if err := rows.Scan(&msg.ID, &msg.Role, &msg.Content, &calls, &msg.ToolName, &msg.ToolCallID,
			&msg.ToolError, &msg.Reasoning, &msg.Compacted, &msg.CreatedAt); err != nil {
			return nil, false, fmt.Errorf("scan subagent message: %w", err)
		}

		width := subagentMessageTextRunes
		if msg.Role == "tool" {
			width = subagentToolResultRunes
		}

		if utf8.RuneCountInString(msg.Content) > width {
			msg.Content, msg.Clipped = string([]rune(msg.Content)[:width]), true
		}

		if calls != "" {
			msg.ToolCalls = json.RawMessage(calls)
		}

		messages = append(messages, msg)
	}

	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate subagent messages: %w", err)
	}

	more := len(messages) > limit
	if more {
		messages = messages[:limit]
	}

	openings, err := s.roundOpenings(ctx, childID)
	if err != nil {
		return nil, false, err
	}

	for i := range messages {
		messages[i].Round = roundOf(openings, messages[i].ID)
	}

	slices.Reverse(messages)

	return messages, more, nil
}

// roundOpening is a round and the message that accepted its opening input; 0 when unknown.
type roundOpening struct {
	seq, message int64
}

func (s *Store) roundOpenings(ctx context.Context, childID int64) ([]roundOpening, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.seq, COALESCE(opening.accepted_message_id, 0)
		FROM subagent_rounds r LEFT JOIN session_inbox opening ON opening.id = r.start_input_id
		WHERE r.child_id = ? ORDER BY r.seq`, childID)
	if err != nil {
		return nil, fmt.Errorf("load subagent round openings: %w", err)
	}
	defer rows.Close()

	var openings []roundOpening

	for rows.Next() {
		var opening roundOpening
		if err := rows.Scan(&opening.seq, &opening.message); err != nil {
			return nil, fmt.Errorf("scan subagent round opening: %w", err)
		}

		openings = append(openings, opening)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subagent round openings: %w", err)
	}

	return openings, nil
}

// roundOf is the last round opened at or before message. Round 1 holds everything before the first
// known opening; a later round with an unknown opening makes the messages after the previous one unknown.
func roundOf(openings []roundOpening, message int64) int64 {
	var seq int64

	unknown, atOpening := false, false

	for _, opening := range openings {
		switch {
		case opening.seq == 1 && opening.message == 0:
			seq = 1
		case opening.message == 0:
			unknown = !atOpening
		case opening.message <= message:
			seq, unknown, atOpening = opening.seq, false, opening.message == message
		default:
			if unknown {
				return 0
			}

			return max(seq, 1)
		}
	}

	if unknown {
		return 0
	}

	if seq == 0 && len(openings) > 0 {
		return 1
	}

	return seq
}
