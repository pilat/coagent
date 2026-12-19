package daemon

import (
	"context"

	"github.com/pilat/coagent/internal/sessionevent"
)

func (s *Service) joinKilledRoot(ctx context.Context, sessionID int64, ending *treeEnding) error {
	rs, running := s.runners.load(sessionID)
	if running {
		s.publish(
			sessionID,
			sessionevent.Notification{
				Type:    sessionevent.NotifyMessage,
				Message: "Stopping session...",
			},
		)
	}

	for running {
		rs.Cancel()

		if err := ending.outsideFence(ctx, func() error {
			joinRunners([]*runner{rs})
			return nil
		}); err != nil {
			return err
		}

		rs, running = s.runners.load(sessionID)
	}

	return nil
}

func (s *Service) retireKilledDescendants(ctx context.Context, sessionID int64, ending *treeEnding) error {
	runners := s.killDescendants(ctx, sessionID, 0)

	return ending.outsideFence(ctx, func() error {
		joinRunners(runners)
		return s.retireTreeToolResources(ctx, sessionID)
	})
}
