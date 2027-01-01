package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// SendForApp persists a sent message without granting human authority.
func (s *Service) SendForApp(
	ctx context.Context,
	app string,
	sessionID int64,
	message, key string,
	filePaths []string,
) (int64, error) {
	if err := s.requireInputNames(ctx, sessionID, filePaths); err != nil {
		return 0, err
	}

	if key != "" {
		key = "app:" + key
	}

	return (delegatedHost{s: s}).send(ctx, delegate{app: app}, sessionID, message, key, filePaths)
}

// StopForApp stops only a root started by this app, following replacements.
func (s *Service) StopForApp(ctx context.Context, app string, sessionID int64) (int64, error) {
	return (delegatedHost{s: s}).stop(ctx, app, sessionID)
}

// KillForApp kills only a root started by this app, following replacements.
func (s *Service) KillForApp(ctx context.Context, app string, sessionID int64) (int64, error) {
	return (delegatedHost{s: s}).kill(ctx, app, sessionID)
}

// TurnOver reads the newest root's durable obligations and its current runner.
func (s *Service) TurnOver(ctx context.Context, sessionID int64) (int64, bool, error) {
	chain, err := s.store.ReplacementChain(ctx, sessionID)
	if err != nil {
		return 0, false, fmt.Errorf("resolve turn outcome: %w", err)
	}

	id := chain[len(chain)-1]

	record, err := s.store.GetSession(ctx, id)
	if err != nil {
		return 0, false, fmt.Errorf("load turn outcome: %w", err)
	}

	if record.KilledAt != nil || record.Status == sessionwire.SessionStatusKilled ||
		record.Status == sessionwire.SessionStatusTerminating {
		return id, true, nil
	}

	if s.runners.waitingForAdmission(id) {
		return id, false, nil
	}

	state, err := (delegatedHost{s: s}).sessionState(ctx, record)
	if err != nil {
		return id, false, err
	}

	switch state {
	case sessionStateRunning, sessionStateWaiting, string(sessionwire.SessionStatusStopping):
		return id, false, nil
	case sessionStateParked:
		return id, true, nil
	case string(sessionwire.SessionStatusError):
		over, err := s.erroredTurnOver(ctx, record)

		return id, over, err
	}

	over, err := s.outcomeQuiet(ctx, id)

	return id, over, err
}

func (s *Service) erroredTurnOver(ctx context.Context, record *sessionwire.SessionRecord) (bool, error) {
	inputs, err := s.store.ListPending(ctx, record.ID)
	if err != nil {
		return false, fmt.Errorf("list errored root inputs: %w", err)
	}

	// Input received during the failed run does not restart it.
	fresh := slices.DeleteFunc(inputs, func(input *sessionwire.InboxInput) bool {
		return !input.ReceivedAt.After(record.UpdatedAt)
	})

	return !wakeWorthy(record, fresh), nil
}

func (s *Service) outcomeQuiet(ctx context.Context, targetID int64) (bool, error) {
	_, err := s.store.PeekPending(ctx, targetID)
	switch {
	case errors.Is(err, sessionstore.ErrNoPendingInput):
	case err != nil:
		return false, fmt.Errorf("peek outcome input: %w", err)
	default:
		return false, nil
	}

	wake, err := s.store.HasBackgroundWakeSource(ctx, targetID)
	if err != nil {
		return false, fmt.Errorf("check outcome wake source: %w", err)
	}

	return !wake, nil
}
