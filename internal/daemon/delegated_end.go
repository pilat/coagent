package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (h delegatedHost) stop(ctx context.Context, app string, targetID int64) (int64, error) {
	target, err := h.endTarget(ctx, app, targetID)
	if err != nil {
		return 0, err
	}

	if target.KilledAt != nil || target.Status == sessionwire.SessionStatusKilled {
		return 0, fmt.Errorf("session #%d is killed", target.ID)
	}

	armed, err := h.budgetArmed(ctx, target.ID)
	if err != nil {
		return 0, err
	}

	if armed {
		return 0, fmt.Errorf(
			"session #%d runs under a budget the human set; leave it to the human, or end it for good with KillSession",
			target.ID,
		)
	}

	state, err := h.sessionState(ctx, target)
	if err != nil {
		return 0, err
	}

	if target.Status == sessionwire.SessionStatusStopped || target.Status == sessionwire.SessionStatusStopping ||
		target.Status == sessionwire.SessionStatusTerminating {
		return target.ID, nil
	}

	needed, err := h.stopNeeded(ctx, target.ID, state)
	if err != nil || !needed {
		return target.ID, err
	}

	return target.ID, h.command(ctx, delegate{app: app}, target.ID, stopCommand)
}

func (h delegatedHost) kill(ctx context.Context, app string, targetID int64) (int64, error) {
	target, err := h.endTarget(ctx, app, targetID)
	if err != nil {
		return 0, err
	}

	if target.KilledAt != nil || target.Status == sessionwire.SessionStatusKilled {
		return target.ID, nil
	}

	return target.ID, h.command(ctx, delegate{app: app}, target.ID, killCommand)
}

func (h delegatedHost) endTarget(
	ctx context.Context, app string, targetID int64,
) (*sessionwire.SessionRecord, error) {
	if err := h.rootTarget(ctx, targetID); err != nil {
		return nil, err
	}

	chain, err := h.s.store.ReplacementChain(ctx, targetID)
	if err != nil {
		return nil, fmt.Errorf("resolve end target: %w", err)
	}

	target, err := h.s.store.GetSession(ctx, chain[len(chain)-1])
	if err != nil {
		return nil, fmt.Errorf("load end target: %w", err)
	}

	if controllerapi.SpawnedByApp(target.Attributes) != app {
		return nil, fmt.Errorf(
			"session #%d was not started by this app; you can stop or kill only sessions you started", target.ID)
	}

	return target, nil
}

func (h delegatedHost) stopNeeded(ctx context.Context, targetID int64, state string) (bool, error) {
	if state == sessionStateRunning || state == sessionStateWaiting {
		return true, nil
	}

	rows, err := h.s.store.ListPending(ctx, targetID)
	if err != nil {
		return false, fmt.Errorf("load stop target inputs: %w", err)
	}

	for _, row := range rows {
		if row.Source == sessionwire.InputSourceUser || row.Source == sessionwire.InputSourceAgent {
			return true, nil
		}
	}

	obligation, err := h.s.store.HasBackgroundObligationByRoot(ctx, targetID)
	if err != nil {
		return false, fmt.Errorf("load stop target obligations: %w", err)
	}

	return obligation, nil
}

func (h delegatedHost) budgetArmed(ctx context.Context, targetID int64) (bool, error) {
	record, err := h.s.store.Get(ctx, targetID)
	if errors.Is(err, budget.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("load stop target budget: %w", err)
	}

	return record.State == budget.Armed, nil
}

func (h delegatedHost) command(
	ctx context.Context,
	from delegate,
	targetID int64,
	content string,
) error {
	queued, err := h.s.store.Enqueue(ctx, sessionstore.Input{
		SessionID:  targetID,
		Source:     sessionwire.InputSourceUser,
		Content:    content,
		Attributes: from.provenance(),
	})
	if errors.Is(err, sessionstore.ErrSessionNotAcceptingInput) {
		return fmt.Errorf("session #%d is stopping; try again shortly", targetID)
	}

	if err != nil {
		return fmt.Errorf("enqueue session command: %w", err)
	}

	_, err = h.s.handleGenericCommand(context.WithoutCancel(ctx), queued.Input)

	return err
}

func commandAcknowledgement(input *sessionwire.InboxInput, content string) string {
	var senderID int64

	switch id := input.Attributes[sessionwire.InputAttributeSenderSessionID].(type) {
	case int64:
		senderID = id
	case float64:
		senderID = int64(id)
	}

	if senderID != 0 {
		return fmt.Sprintf("%s — asked by #%d %s", content, senderID,
			input.Attributes[sessionwire.InputAttributeSenderName])
	}

	if app, _ := input.Attributes[sessionwire.InputAttributeSenderApp].(string); app != "" {
		return content + " — asked by app " + app
	}

	return content
}
