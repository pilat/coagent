package managercontrol

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionstore"
)

func requireManagerIdentity(managerID string) error {
	if managerID == "" {
		return errors.New("controller has no manager identity")
	}

	return nil
}

func (s *service) requireRoot(ctx context.Context, sessionID int64) (*sessionstore.SessionRecord, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("session %d not found", sessionID)
	}

	if err != nil {
		return nil, fmt.Errorf("load session %d: %w", sessionID, err)
	}

	if record.ParentID != 0 {
		return nil, fmt.Errorf("session %d is not a root session", sessionID)
	}

	return record, nil
}

// subagentRecord loads a subagent; a root or an unknown id is not found.
func (s *service) subagentRecord(ctx context.Context, sessionID int64) (*sessionstore.SessionRecord, error) {
	if sessionID <= 0 {
		return nil, fmt.Errorf("subagent %d not found", sessionID)
	}

	record, err := s.store.GetSession(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (record.ParentID == 0 || record.RootID == 0) {
		return nil, fmt.Errorf("subagent %d not found", sessionID)
	}

	if err != nil {
		return nil, fmt.Errorf("load subagent %d: %w", sessionID, err)
	}

	return record, nil
}
