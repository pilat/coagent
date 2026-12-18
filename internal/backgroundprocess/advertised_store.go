package backgroundprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *store) ListAdvertisedBySessions(
	ctx context.Context,
	sessionIDs []int64,
	before string,
	limit int,
) ([]sessionwire.Process, bool, error) {
	owners, err := json.Marshal(sessionIDs)
	if err != nil {
		return nil, false, fmt.Errorf("encode process owner sessions: %w", err)
	}

	// IDs order starts reliably; created_at text can use different time zones.
	processes, err := s.list(ctx, `SELECT `+processColumns+` FROM background_processes
		WHERE session_id IN (SELECT value FROM json_each(?)) AND advertised_at IS NOT NULL
		AND (? = '' OR id < ?) ORDER BY id DESC LIMIT ?`, owners, before, before, limit+1)
	if err != nil {
		return nil, false, err
	}

	more := len(processes) > limit
	if more {
		processes = processes[:limit]
	}

	slices.Reverse(processes)

	return processes, more, nil
}
