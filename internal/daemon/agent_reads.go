package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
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

	rootID, err := s.startReadAgent(ctx, sessionID)
	if err != nil {
		if ctx.Err() != nil {
			return zero, controllerapi.ErrUnavailable
		}

		return zero, err
	}

	value, err := read(ctx, rootID)
	if errors.Is(err, agentserver.ErrNoAnswer) {
		return zero, controllerapi.ErrUnavailable
	}

	return value, err
}

func (s *Service) startReadAgent(ctx context.Context, sessionID int64) (int64, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return 0, fmt.Errorf("load session for read: %w", err)
	}

	root, err := s.sessionRoot(ctx, record)
	if err != nil {
		return 0, err
	}

	chain, err := s.store.ReplacementChain(ctx, root.ID)
	if err == nil && len(chain) > 0 && chain[len(chain)-1] != root.ID {
		root, err = s.store.GetSession(ctx, chain[len(chain)-1])
		if err != nil {
			return 0, fmt.Errorf("load replacement root for read: %w", err)
		}
	}

	if _, err := s.startTreeAgent(ctx, root); err != nil {
		return 0, fmt.Errorf("start the session's agent: %w", err)
	}

	return root.ID, nil
}
