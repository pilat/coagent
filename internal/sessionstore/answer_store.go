package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Answer returns the root's newest final answer to what it was asked last; false while it owes one.
// Output rows of a model response carry its message id, which is comparable with that of an accepted input.
func (s *Store) Answer(ctx context.Context, sessionID int64) (string, bool, error) {
	var answer string

	err := s.db.QueryRowContext(ctx, `SELECT content FROM session_outbox
		WHERE session_id = ?1 AND source_key GLOB 'message:*:`+sessionwire.OutputPhaseFinal+`'
			AND CAST(substr(source_key, length('message:') + 1) AS INTEGER) > COALESCE((
				SELECT MAX(accepted_message_id) FROM session_inbox
				WHERE session_id = ?1 AND state = 'accepted' AND source IN ('user', 'agent', 'schedule')), 0)
		ORDER BY id DESC LIMIT 1`, sessionID).Scan(&answer)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("load the answer of session %d: %w", sessionID, err)
	}

	return answer, true, nil
}

// LatestMessage returns the root's newest message row, or nothing when it has none.
func (s *Store) LatestMessage(ctx context.Context, sessionID int64) (string, error) {
	var content string

	err := s.db.QueryRowContext(ctx, `SELECT content FROM session_outbox
		WHERE session_id = ? AND type = ? ORDER BY id DESC LIMIT 1`, sessionID, sessionwire.OutputMessage).Scan(&content)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("load the latest message of session %d: %w", sessionID, err)
	}

	return content, nil
}
