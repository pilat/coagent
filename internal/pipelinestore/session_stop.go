package pipelinestore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// SessionNeedsStop reports whether the run still owns ending this session's work.
// Ended executions count only when StopRun ended them and no later sender continued the session.
func (s *Store) SessionNeedsStop(ctx context.Context, sessionID int64) (bool, error) {
	execution, err := s.SessionExecution(ctx, sessionID)
	if err != nil || execution.ID == 0 {
		return false, err
	}

	if !execution.State.Ended() {
		return true, nil
	}

	var needed bool

	err = s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		sessions, err := stoppedTx(ctx, tx, execution.RunID)
		if err != nil {
			return err
		}

		needed = slices.Contains(sessions.Sessions, sessionID)

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("check stop ownership of session %d: %w", sessionID, err)
	}

	return needed, nil
}
