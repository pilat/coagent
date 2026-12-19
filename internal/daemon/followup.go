package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

// SendToChild preserves completion delivery before rearming a terminal child.
// It returns the child's parent, which receives the child's result.
func (s *Service) SendToChild(ctx context.Context, callerID, childID int64, callID, msg string) (int64, error) {
	parentID, inputID, err := s.sendChildFollowUp(ctx, callerID, childID, callID, msg)
	if err == nil || ctx.Err() == nil || inputID == 0 {
		return parentID, err
	}

	cancelErr := s.store.CancelPendingInput(context.WithoutCancel(ctx), inputID, "follow-up cancelled")
	if cancelErr != nil {
		err = errors.Join(err, fmt.Errorf("cancel subagent follow-up %d: %w", inputID, cancelErr))
	}

	return parentID, err
}

func (s *Service) sendChildFollowUp(ctx context.Context, callerID, childID int64,
	callID, msg string,
) (int64, int64, error) {
	requestCtx := ctx

	// Every descendant shares the caller's fence; any other id then fails as unknown.
	unlock, err := s.lockSessionTree(ctx, callerID)
	if err != nil {
		return 0, 0, err
	}

	locked := true
	defer func() {
		if locked {
			unlock()
		}
	}()

	ctx = context.WithoutCancel(ctx)

	if err := s.requireDescendant(ctx, callerID, childID); err != nil {
		return 0, 0, err
	}

	link, inputID, err := s.enqueueChildFollowUpLocked(ctx, callerID, childID, callID, msg)
	if err != nil {
		return 0, inputID, err
	}

	if link.State == sessionwire.SubagentStateStopped {
		return link.ParentID, inputID, s.resumeStoppedChildLocked(ctx, childID)
	}

	if link.State == sessionwire.SubagentStateError && link.DeliveredAt != 0 {
		return link.ParentID, inputID, s.resumeChildWithPendingInputLocked(ctx, childID)
	}

	unlock()

	locked = false

	if link.Terminal() {
		return link.ParentID, inputID, s.finishChildFollowUp(requestCtx, *link)
	}

	return link.ParentID, inputID, s.start(requestCtx, childID)
}

func (s *Service) enqueueChildFollowUpLocked(
	ctx context.Context, callerID, childID int64, callID, msg string,
) (*subagent.Link, int64, error) {
	link, err := s.links.GetLink(ctx, childID)
	if err != nil {
		return nil, 0, fmt.Errorf("load subagent link: %w", err)
	}

	if link == nil {
		return nil, 0, fmt.Errorf("subagent %d not found", childID)
	}

	if link.State == sessionwire.SubagentStateKilled {
		return nil, 0, fmt.Errorf("subagent %d is killed", childID)
	}

	// The caller and call let the round this input opens point back at the call that sent it.
	queued, err := s.store.Enqueue(ctx, sessionstore.Input{
		SessionID: childID,
		Source:    sessionwire.InputSourceAgent,
		Content:   msg,
		Attributes: map[string]any{
			sessionwire.InputAttributeFollowUpSessionID: callerID,
			sessionwire.InputAttributeFollowUpCallID:    callID,
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("persist subagent follow-up: %w", err)
	}

	inputID := queued.Input.ID

	// Re-read after enqueue. The child may have crossed its terminal boundary
	// while the durable write committed.
	link, err = s.links.GetLink(ctx, childID)
	if err != nil {
		return nil, inputID, fmt.Errorf("reload subagent link: %w", err)
	}

	if link == nil {
		return nil, inputID, fmt.Errorf("subagent %d disappeared after accepting follow-up", childID)
	}

	return link, inputID, nil
}
