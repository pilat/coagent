package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Service) activateRun(ctx context.Context, rs *runner) (*agentserver.Run, bool, error) {
	unlock, err := s.lockSessionTree(ctx, rs.sessionID)
	if err != nil {
		return nil, false, err
	}
	defer unlock()

	rec, err := s.store.GetSession(ctx, rs.sessionID)
	if err != nil {
		return nil, false, fmt.Errorf("load session before construction: %w", err)
	}

	rows, err := s.store.ListPending(ctx, rs.sessionID)
	if err != nil {
		return nil, false, fmt.Errorf("load input before activation: %w", err)
	}

	pending, err := s.pendingRunnable(ctx, rs.sessionID, rows)
	if err != nil {
		return nil, false, err
	}

	root, err := s.sessionRoot(ctx, rec)
	if err != nil {
		return nil, false, err
	}

	if _, err := s.startTreeAgent(ctx, root); err != nil {
		return nil, false, errors.New(sessionwire.AssemblyErrorText(err.Error()))
	}

	opening, err := s.openSession(ctx, rs.sessionID, rec, root, rs.PreserveStopped())
	if err != nil {
		return nil, false, err
	}

	run := s.agents.server.Activate(root.ID, opening, pending, settledActivation(rec, rs.HasRun()))

	return run, pending, nil
}
