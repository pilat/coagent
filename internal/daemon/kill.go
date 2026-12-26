package daemon

import (
	"context"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/subagent"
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
	runners := s.killDescendants(ctx, sessionID)

	return ending.outsideFence(ctx, func() error {
		joinRunners(runners)
		return s.retireTreeToolResources(ctx, sessionID)
	})
}

func (s *Service) killDescendants(ctx context.Context, sessionID int64) []*runner {
	links, err := s.pendingDescendantLinks(ctx, sessionID)
	if err != nil {
		// The kill continues, but its descendants survive the unreadable ledger.
		logger.Ctx(ctx).Named("daemon.completion").
			Error("cascade_list_children", zap.Int64("parent", sessionID), zap.Error(err))

		return nil
	}

	var runners []*runner

	for _, link := range links {
		if link.Terminal() {
			if !link.Blocking {
				s.deliverBackgroundCompletion(ctx, link)
			}

			continue // already done (e.g. completed-but-undelivered) — keep its result
		}

		s.warnKilledDescendant(ctx, link)

		if rs := s.killSubagent(ctx, link.ChildID); rs != nil {
			runners = append(runners, rs)
		}
	}

	return runners
}

func (s *Service) warnKilledDescendant(ctx context.Context, link subagent.Link) {
	iteration := 0
	if rec, err := s.store.GetSession(ctx, link.ChildID); err == nil {
		iteration = rec.Iteration
	}

	logger.Ctx(ctx).Named("daemon.completion").Warn(
		"cascade_killed_descendant",
		zap.Int64("child", link.ChildID),
		zap.Int64("parent", link.ParentID),
		zap.String("state", string(link.State)),
		zap.Int("iteration", iteration),
	)
}

// The terminal link precedes runner cancellation so teardown cannot deliver a killed activation.
func (s *Service) killSubagent(ctx context.Context, childID int64) *runner {
	if err := s.links.Kill(ctx, childID); err != nil {
		logger.Ctx(ctx).
			Named("daemon.completion").
			Error("kill_link_terminal", zap.Int64("child", childID), zap.Error(err))
	}

	s.removeSchedules(ctx, childID)

	if rs, ok := s.runners.load(childID); ok {
		rs.Cancel()
		return rs
	}

	return nil
}
