package backgroundprocess

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	finalizeAttempts   = 3
	finalizeRetryDelay = 150 * time.Millisecond
)

var _ Service = (*svc)(nil)

// Service settles ledger rows once their live process owners have joined.
type Service interface {
	// RecordCancel counts newly recorded causes without stopping processes; the first cause wins.
	RecordCancel(context.Context, []int64, sessionwire.ProcessIntent) (int, error)
	// SettleCancelled requires joined owners and preserves any cause already recorded.
	SettleCancelled(context.Context, []int64, sessionwire.ProcessIntent) error
	// InterruptNonterminal settles only the supplied confirmed rows and their previews, once.
	InterruptNonterminal(context.Context, []sessionwire.Process, map[string]sessionwire.OutputPreview) (int, error)
}

type svc struct {
	store Store
}

// NewService binds cancellation causes and terminal settlement to the supplied ledger.
func NewService(store Store) Service {
	return &svc{store: store}
}

func (s *svc) RecordCancel(ctx context.Context, sessionIDs []int64, intent sessionwire.ProcessIntent) (int, error) {
	running, err := s.store.ListRunningBySessions(ctx, sessionIDs)
	if err != nil {
		return 0, fmt.Errorf("list processes for cancellation: %w", err)
	}

	count := 0
	var result error

	for _, process := range running {
		won, err := s.store.RecordIntent(ctx, process.ID, intent)
		if err != nil {
			result = errors.Join(result, fmt.Errorf("record cancel intent for %s: %w", process.ID, err))
		}

		if won {
			count++
		}
	}

	return count, result
}

func (s *svc) SettleCancelled(ctx context.Context, sessionIDs []int64, intent sessionwire.ProcessIntent) error {
	running, err := s.store.ListRunningBySessions(ctx, sessionIDs)
	if err != nil {
		return fmt.Errorf("list processes to settle: %w", err)
	}

	var result error

	for _, process := range running {
		_, err := s.finalizeWithRetry(ctx, process.ID, sessionwire.ProcessEnd{
			HostIntent: intent, OutputSize: process.OutputSize,
		})
		if err != nil {
			result = errors.Join(result, fmt.Errorf("settle cancelled process %s: %w", process.ID, err))
		}
	}

	return result
}

func (s *svc) InterruptNonterminal(
	ctx context.Context,
	processes []sessionwire.Process,
	previews map[string]sessionwire.OutputPreview,
) (int, error) {
	count := 0

	for _, process := range processes {
		won, err := s.finalizeWithRetry(ctx, process.ID, sessionwire.ProcessEnd{
			State: sessionwire.ProcessStateInterrupted, OutputSize: process.OutputSize, Preview: previews[process.ID],
		})
		if err != nil {
			return count, fmt.Errorf("interrupt process %s: %w", process.ID, err)
		}

		if won {
			count++
		}
	}

	return count, nil
}

// Only an uncommitted terminalization is retried; a committed completion must never be replayed.
func (s *svc) finalizeWithRetry(ctx context.Context, id string, end sessionwire.ProcessEnd) (bool, error) {
	var err error

	for attempt := range finalizeAttempts {
		var won bool

		_, won, err = s.store.Finalize(ctx, id, end)
		if err == nil {
			return won, nil
		}

		if attempt == finalizeAttempts-1 {
			break
		}

		select {
		case <-ctx.Done():
			return false, fmt.Errorf("finalize process %s: %w", id, ctx.Err())
		case <-time.After(finalizeRetryDelay):
		}
	}

	return false, fmt.Errorf("finalize process %s after retries: %w", id, err)
}
