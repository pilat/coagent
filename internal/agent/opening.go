package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (a *Agent) open(
	ctx context.Context,
	sessionID int64,
	r *run,
) (*session.Session, func(), error) {
	if r.retirement != nil {
		select {
		case <-r.retirement:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}

	opening, err := a.server.OpenSession(ctx, sessionID)
	if err != nil {
		// Run-end reports carry text, so the server's wording must remain unchanged.
		return nil, nil, errors.New(err.Error())
	}

	if opening.RootKilled {
		if err := a.build.Supervisor.CancelSessions(
			ctx,
			[]int64{sessionID},
			sessionwire.ProcessIntentSessionKilled,
		); err != nil {
			return nil, nil, fmt.Errorf("close process admission for session %d: %w", sessionID, err)
		}
	}

	sources, err := a.server.LoadSources(ctx, sessionID)
	if err != nil {
		return nil, nil, errors.New(sessionwire.AssemblyErrorText("load sources: " + err.Error()))
	}

	in := a.input(opening)
	in.Sources = sources

	sess, cleanup, err := sessionbuild.Build(ctx, in)
	if err != nil {
		return nil, nil, errors.New(sessionwire.AssemblyErrorText(err.Error()))
	}

	a.install(r, sess, opening.Record.AgentType)

	return sess, cleanup, nil
}
