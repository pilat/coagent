package sessionstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// sentInputBranch ends one indexed branch of SessionInputs; completion facts and call results are not sent input.
const sentInputBranch = ` AND source IN ('user', 'agent', 'schedule') AND id < ?2 ORDER BY id DESC LIMIT ?3)`

// sessionInputsQuery binds the root, the exclusive upper id and the page size plus one.
const sessionInputsQuery = `SELECT id, session_id, source,
	COALESCE(json_extract(attributes, '$.` + InputAttributeText + `'), raw_content), received_at, state,
	COALESCE(delivery_key, ''),
	COALESCE(json_extract(attributes, '$.` + sessionwire.InputAttributeSenderSessionID + `'), 0),
	COALESCE(json_extract(attributes, '$.` + sessionwire.InputAttributeSenderApp + `'), ''),
	COALESCE(json_extract(attributes, '$.` + sessionwire.InputAttributeSenderName + `'), ''),
	json_type(attributes, '$.` + sessionwire.InputAttributeSignalTargetID + `') IS NOT NULL,
	COALESCE(json_extract(attributes, '$.` + InputAttributeFiles + `'), '[]')
FROM (
	SELECT * FROM (SELECT * FROM session_inbox WHERE session_id = ?1 AND state = 'pending'` + sentInputBranch + `
	UNION ALL
	SELECT * FROM (SELECT * FROM session_inbox WHERE session_id = ?1 AND state = 'accepted'
		AND accepted_message_id IS NOT NULL` + sentInputBranch + `
	UNION ALL
	SELECT * FROM (SELECT * FROM session_inbox WHERE session_id = ?1 AND delivery_key IS NOT NULL
		AND state IN ('handled', 'rejected', 'cancelled')` + sentInputBranch + `
) ORDER BY id DESC LIMIT ?3`

// SessionInput is one sent input of a root as a conversation shows it.
type SessionInput struct {
	ID              int64
	SessionID       int64
	Source          sessionwire.InputSource
	Content         string
	ReceivedAt      time.Time
	State           sessionwire.InputState
	DeliveryKey     string
	SenderSessionID int64
	SenderApp       string
	SenderName      string
	Signal          bool
	Files           []sessionwire.File
}

// SessionInputs pages backwards through a root's user, agent and schedule inputs: the newest limit below before
// (all when before is 0), oldest first, and whether older ones remain. Each branch walks a partial index;
// resolved-without-acceptance rows that carry no delivery key are not indexed and are left out.
func (s *Store) SessionInputs(
	ctx context.Context,
	sessionID, before int64,
	limit int,
) ([]SessionInput, bool, error) {
	if limit <= 0 {
		return nil, false, errors.New("session input limit must be positive")
	}

	if before <= 0 {
		before = math.MaxInt64
	}

	rows, err := s.db.QueryContext(ctx, sessionInputsQuery, sessionID, before, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("load session inputs: %w", err)
	}
	defer rows.Close()

	var inputs []SessionInput

	for rows.Next() {
		var input SessionInput

		var received any

		var senderID float64
		var files string

		if err := rows.Scan(
			&input.ID, &input.SessionID, &input.Source, &input.Content, &received, &input.State,
			&input.DeliveryKey, &senderID, &input.SenderApp, &input.SenderName, &input.Signal, &files,
		); err != nil {
			return nil, false, fmt.Errorf("scan session input: %w", err)
		}

		if err := json.Unmarshal([]byte(files), &input.Files); err != nil {
			return nil, false, fmt.Errorf("decode input files: %w", err)
		}

		input.ReceivedAt = untypedTime(received)
		input.SenderSessionID = int64(senderID)
		inputs = append(inputs, input)
	}

	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate session inputs: %w", err)
	}

	more := len(inputs) > limit
	if more {
		inputs = inputs[:limit]
	}

	slices.Reverse(inputs)

	return inputs, more, nil
}
