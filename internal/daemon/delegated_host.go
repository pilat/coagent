package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	sessionStateRunning = "running"
	sessionStateWaiting = "waiting"
	sessionStateParked  = "parked"
)

type delegatedHost struct{ s *Service }

func (h delegatedHost) send(
	ctx context.Context, from delegate, targetID int64, message, key string,
	filePaths []string,
) (int64, error) {
	target, err := h.sendTarget(ctx, targetID)
	if err != nil {
		return 0, err
	}

	if err := h.checkSendTarget(ctx, from, target.ID); err != nil {
		return 0, err
	}

	files, note, err := h.s.inputFiles(ctx, target.ID, filePaths, "program", from.chatID == 0)
	if err != nil {
		return 0, err
	}

	input := sessionstore.Input{
		SessionID: target.ID, Source: sessionwire.InputSourceAgent, Content: message, Attributes: from.provenance(),
		DeliveryKey: key, Files: files, FileNote: note,
	}

	err = h.enqueueSent(ctx, from, target, input)
	if errors.Is(err, sessionstore.ErrSessionNotAcceptingInput) {
		return 0, fmt.Errorf("session #%d is stopping; try again shortly", target.ID)
	}

	if err != nil {
		return 0, fmt.Errorf("send to session: %w", err)
	}

	return target.ID, nil
}

func (h delegatedHost) checkSendTarget(ctx context.Context, from delegate, id int64) error {
	if id == from.chatID {
		return errors.New("cannot send to this session itself")
	}

	if from.chatID == 0 {
		if err := h.s.refuseAppProjectChat(ctx, id); err != nil {
			return err
		}
	}

	parked, err := h.parked(ctx, id)
	if err != nil {
		return err
	}

	if parked {
		return fmt.Errorf("session #%d is parked at its budget checkpoint; only the human can resume it", id)
	}

	return nil
}

func (h delegatedHost) rootTarget(ctx context.Context, id int64) error {
	record, err := h.s.store.GetSession(ctx, id)
	if err != nil || record == nil {
		return fmt.Errorf("session #%d not found", id)
	}

	if record.ParentID != 0 {
		return fmt.Errorf("session #%d is a subagent, not a root session", id)
	}

	return nil
}

func (h delegatedHost) sendTarget(ctx context.Context, id int64) (*sessionwire.SessionRecord, error) {
	if err := h.rootTarget(ctx, id); err != nil {
		return nil, err
	}

	resolved, err := h.s.store.ResolveReplacement(ctx, id)
	if errors.Is(err, sessionstore.ErrSessionNotAcceptingInput) {
		return nil, fmt.Errorf("session #%d is killed", id)
	}

	if err != nil {
		return nil, fmt.Errorf("resolve sent message target: %w", err)
	}

	record, err := h.s.store.GetSession(ctx, resolved)
	if err != nil {
		return nil, fmt.Errorf("reload sent message target: %w", err)
	}

	if record.KilledAt != nil || record.Status == sessionwire.SessionStatusKilled ||
		record.Status == sessionwire.SessionStatusTerminating {
		return nil, fmt.Errorf("session #%d is killed", id)
	}

	return record, nil
}

func (h delegatedHost) parked(ctx context.Context, id int64) (bool, error) {
	if h.s.parks.active(id) {
		return true, nil
	}

	record, err := h.s.store.Get(ctx, id)
	if errors.Is(err, budget.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("load sent message budget: %w", err)
	}

	return record.State == budget.Fired, nil
}

func (h delegatedHost) sessionState(ctx context.Context, record *sessionwire.SessionRecord) (string, error) {
	if h.s.HasActiveLoop(record.ID) {
		return sessionStateRunning, nil
	}

	parked, err := h.parked(ctx, record.ID)
	if err != nil {
		return "", err
	}

	if parked {
		return sessionStateParked, nil
	}

	if record.Status == sessionwire.SessionStatusSuspended {
		return sessionStateWaiting, nil
	}

	return string(record.Status), nil
}
