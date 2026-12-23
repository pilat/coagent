package daemon

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
)

func (s *Service) retireTreeToolResources(ctx context.Context, sessionID int64) error {
	t, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return err
	}

	ids, err := t.subtree(sessionID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		answer := s.agents.server.RetireSession(t.rootID, id)
		if err := awaitRetirement(ctx, answer); err != nil {
			return fmt.Errorf("retire session %d tools: %w", id, err)
		}
	}

	return nil
}

// Queueing before the fence opens prevents a rearm from overtaking resource retirement.
func (s *Service) retireChildToolResources(ctx context.Context, childID int64) <-chan error {
	record, err := s.store.GetSession(ctx, childID)
	if err != nil {
		answer := make(chan error, 1)
		answer <- err

		return answer
	}

	rootID := sessionRootID(record)

	return s.agents.server.RetireSession(rootID, record.ID)
}

func (s *Service) awaitChildToolRetirement(ctx context.Context, childID int64, answer <-chan error) {
	err := awaitRetirement(ctx, answer)
	if err != nil && ctx.Err() == nil {
		logger.Ctx(ctx).
			Named("daemon.completion").
			Warn("retire_child_tools", zap.Int64("child", childID), zap.Error(err))
	}
}

func awaitRetirement(ctx context.Context, answer <-chan error) error {
	if answer == nil {
		return nil
	}

	var err error

	select {
	case err = <-answer:
	case <-ctx.Done():
		err = ctx.Err()
	}

	if err != nil {
		return fmt.Errorf("retire session tool resources: %w", err)
	}

	return nil
}
