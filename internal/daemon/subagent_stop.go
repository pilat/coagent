package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/subagent"
)

// StopChild stops only a child launched by parentID, preserving its session history.
func (s *Service) StopChild(ctx context.Context, parentID, childID int64) (subagent.Stopped, error) {
	link, err := s.links.GetLink(ctx, childID)
	if err != nil {
		return subagent.Stopped{}, fmt.Errorf("load subagent link: %w", err)
	}

	if link == nil {
		return subagent.Stopped{}, fmt.Errorf("subagent %d not found", childID)
	}

	unlock, err := s.lockSessionTree(ctx, childID)
	if err != nil {
		return subagent.Stopped{}, err
	}
	defer unlock()

	// Waiting for the fence stays cancellable; an admitted stop must finish.
	ctx = context.WithoutCancel(ctx)

	link, err = s.stoppableChild(ctx, parentID, childID)
	if err != nil {
		return subagent.Stopped{}, err
	}

	result := subagent.Stopped{ChildID: childID, State: link.State}
	if link.State != subagent.StateSpawned && link.State != subagent.StateRunning {
		return result, nil
	}

	record, err := s.store.GetSession(ctx, childID)
	if err != nil {
		return subagent.Stopped{}, fmt.Errorf("load subagent session: %w", err)
	}

	if err := s.stopLocked(ctx, record, 0); err != nil {
		return subagent.Stopped{}, err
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

	if (link.State == subagent.StateSpawned || link.State == subagent.StateRunning) && link.Blocking {
		return nil, fmt.Errorf(
			"subagent #%d is a foreground task this session is waiting on; it ends when that task returns",
			childID,
		)
	}

	return link, nil
}
