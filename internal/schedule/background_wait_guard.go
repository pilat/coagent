package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/tool"
)

var _ tool.Tool = (*guardedSleepTool)(nil)

// WaitGuard refuses competing timers while a background producer owes a completion.
type WaitGuard struct {
	sessions  *sessionstore.Store
	sessionID int64
}

type guardedSleepTool struct {
	inner tool.Tool
	guard *WaitGuard
}

// NewGuardedSleepTool prevents polling while a durable producer owns the wake-up.
func NewGuardedSleepTool(svc Service, sessionID int64, sessions *sessionstore.Store) tool.Tool {
	return &guardedSleepTool{
		inner: NewSleepTool(svc, sessionID),
		guard: &WaitGuard{sessions: sessions, sessionID: sessionID},
	}
}

// RefuseWait returns guidance when this session still expects a background completion.
func (g *WaitGuard) RefuseWait(ctx context.Context) error {
	pending, err := g.sessions.HasPendingBackgroundWait(ctx, g.sessionID)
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

func (g *guardedSleepTool) ID() string { return g.inner.ID() }

func (g *guardedSleepTool) Description() string { return g.inner.Description() }

func (g *guardedSleepTool) Parameters() json.RawMessage { return g.inner.Parameters() }

func (g *guardedSleepTool) ParallelSafe() bool { return g.inner.ParallelSafe() }

func (g *guardedSleepTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	if err := g.guard.RefuseWait(ctx); err != nil {
		return nil, err
	}

	return g.inner.Execute(ctx, params)
}
