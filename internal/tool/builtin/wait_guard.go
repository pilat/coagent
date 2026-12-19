package builtin

import (
	"context"
	"errors"
	"fmt"
)

// WaitGuard refuses timers while this session expects a background completion.
type WaitGuard struct {
	waits     BackgroundWaits
	sessionID int64
}

// NewWaitGuard shares one session's pending-completion rule between sleep and Bash.
func NewWaitGuard(waits BackgroundWaits, sessionID int64) *WaitGuard {
	return &WaitGuard{
		waits:     waits,
		sessionID: sessionID,
	}
}

// RefuseWait returns guidance when this session still expects a background completion.
func (g *WaitGuard) RefuseWait(ctx context.Context) error {
	pending, err := g.waits.HasPendingBackgroundWait(ctx, g.sessionID)
	if err != nil {
		return fmt.Errorf("check pending background work before sleep: %w", err)
	}

	if pending {
		return errors.New(
			"sleep is unavailable while background completion is pending; do not poll. " +
				"Do not poll with sleep or another timer. Continue only useful independent work. " +
				"When none remains, briefly report what is still running and end the response; the result arrives automatically in a later turn",
		)
	}

	return nil
}
