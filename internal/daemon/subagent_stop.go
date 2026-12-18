package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

// StopChild stops only a child launched by parentID, preserving its session history.
func (s *Service) StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error) {
	link, err := s.links.GetLink(ctx, childID)
	if err != nil {
		return sessionwire.SubagentStop{}, fmt.Errorf("load subagent link: %w", err)
	}

	if link == nil {
		return sessionwire.SubagentStop{}, fmt.Errorf("subagent %d not found", childID)
	}

	unlock, err := s.lockSessionTree(ctx, childID)
	if err != nil {
		return sessionwire.SubagentStop{}, err
	}
	defer unlock()

	// Waiting for the fence stays cancellable; an admitted stop must finish.
	ctx = context.WithoutCancel(ctx)

	link, err = s.stoppableChild(ctx, parentID, childID)
	if err != nil {
		return sessionwire.SubagentStop{}, err
	}

	result := sessionwire.SubagentStop{ChildID: childID, State: link.State}
	if link.State != sessionwire.SubagentStateSpawned && link.State != sessionwire.SubagentStateRunning {
		return result, nil
	}

	record, err := s.store.GetSession(ctx, childID)
	if err != nil {
		return sessionwire.SubagentStop{}, fmt.Errorf("load subagent session: %w", err)
	}

	if err := s.stopLocked(ctx, record, 0); err != nil {
		return sessionwire.SubagentStop{}, err
	}

	result.Changed = true

	return result, nil
}

func (s *Service) stoppableChild(ctx context.Context, parentID, childID int64) (*subagent.Link, error) {
	link, err := s.links.GetLink(ctx, childID)
	if err != nil {
		return nil, fmt.Errorf("load subagent link: %w", err)
	}

	if link == nil {
		return nil, fmt.Errorf("subagent %d not found", childID)
	}

	if link.ParentID != parentID {
		return nil, fmt.Errorf(
			"subagent #%d was not started by this session; you can stop only subagents you launched with task",
			childID,
		)
	}

	if (link.State == sessionwire.SubagentStateSpawned || link.State == sessionwire.SubagentStateRunning) &&
		link.Blocking {
		return nil, fmt.Errorf(
			"subagent #%d is a foreground task this session is waiting on; it ends when that task returns",
			childID,
		)
	}

	return link, nil
}
