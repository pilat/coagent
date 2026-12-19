package daemon

import (
	"context"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/subagent"
)

func (s *Service) recordBackgroundCompletion(ctx context.Context, link subagent.Link) bool {
	child, err := s.store.GetSession(ctx, link.ChildID)
	if err != nil {
		logger.Ctx(ctx).Named("daemon.completion").Error(
			"load_background_child", zap.Int64("child", link.ChildID), zap.Error(err),
		)

		return false
	}

	won, err := s.links.DeliverBackgroundCompletion(ctx, link, child.Iteration)
	if err != nil {
		logger.Ctx(ctx).Named("daemon.completion").Error(
			"deliver_background_completion", zap.Int64("child", link.ChildID), zap.Error(err),
		)

		return false
	}

	return won
}
