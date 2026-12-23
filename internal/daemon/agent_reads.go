package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

func readFromAgent[T any](
	ctx context.Context,
	s *Service,
	sessionID int64,
	read func(ctx context.Context, rootID int64) (T, error),
) (T, error) {
	var zero T

	if !s.life.enter() {
		return zero, controllerapi.ErrUnavailable
	}
	defer s.life.leave()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stop := s.life.afterClose(cancel)
	defer stop()

	rootID, entry, err := s.startReadAgent(ctx, sessionID)
	if err != nil {
		if ctx.Err() != nil {
			return zero, controllerapi.ErrUnavailable
		}

		return zero, err
	}

	finished := s.agents.reading(entry)
	defer finished()

	value, err := read(ctx, rootID)
	if errors.Is(err, agentserver.ErrNoAnswer) {
		return zero, controllerapi.ErrUnavailable
	}

	return value, err
}

func (s *Service) startReadAgent(ctx context.Context, sessionID int64) (int64, *treeAgent, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return 0, nil, fmt.Errorf("load session for read: %w", err)
	}

	root, err := s.sessionRoot(ctx, record)
	if err != nil {
		return 0, nil, err
	}

	root, err = s.store.NewestRoot(ctx, root.ID)
	if err != nil {
		logger.Ctx(ctx).Named("daemon.read").Warn("resolve_read_root",
			zap.Int64("session_id", sessionID), zap.Error(err))

		return 0, nil, controllerapi.ErrUnavailable
	}

	entry, err := s.startTreeAgent(ctx, root)
	if err != nil {
		return 0, nil, fmt.Errorf("start the session's agent: %w", err)
	}

	return root.ID, entry, nil
}
