package backgroundprocess

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/sessionwire"
)

type recordIntentFailStore struct {
	Store
	failID string
}
type transientFinalizeStore struct {
	Store
	finalizeFailures int
	finalizeAttempts int
}

func (s *recordIntentFailStore) RecordIntent(
	ctx context.Context,
	id string,
	intent sessionwire.ProcessIntent,
) (bool, error) {
	if id == s.failID {
		return false, errors.New("injected intent failure")
	}

	return s.Store.RecordIntent(ctx, id, intent)
}

func (s *transientFinalizeStore) Finalize(
	ctx context.Context,
	id string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, bool, error) {
	s.finalizeAttempts++
	if s.finalizeAttempts <= s.finalizeFailures {
		return sessionwire.Process{}, false, errors.New("injected transient finalize failure")
	}
	return s.Store.Finalize(ctx, id, end)
}
