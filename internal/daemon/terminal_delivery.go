package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/subagent"
)

func (s *Service) deliverTerminalChild(ctx context.Context, expected subagent.Link) error {
	unlock, err := s.lockSessionTree(ctx, expected.ChildID)
	if err != nil {
		return err
	}

	link, err := s.links.GetLink(ctx, expected.ChildID)
	if err != nil {
		unlock()

		return fmt.Errorf("load terminal subagent %d for delivery: %w", expected.ChildID, err)
	}

	if link == nil || !link.Terminal() || link.DeliveredAt != 0 || link.ActivationSeq != expected.ActivationSeq {
		unlock()

		return nil
	}

	retire := s.retireChildToolResources(ctx, link.ChildID)

	unlock()

	retire(ctx)

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("deliver terminal subagent %d: %w", expected.ChildID, err)
	}

	s.deliverCompletionToParent(ctx, *link)

	return nil
}
