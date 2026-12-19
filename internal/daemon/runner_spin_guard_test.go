package daemon

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/transcript"
)

type staleTranscriptAgent struct {
	agent.Server
	builds *atomic.Int32
}

func TestRunner_StopsAfterThreeRunsWithoutInput(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	var builds atomic.Int32
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &staleTranscriptAgent{
			Server: server,
			builds: &builds,
		}
	}
	root := h.createRoot(nil)
	require.NoError(t, h.mgr.start(h.ctx, root))
	h.waitUntil("spin guard removes the runner", func() bool { return !h.mgr.HasActiveLoop(root) })
	assert.EqualValues(t, 3, builds.Load(), "stale unanswered work must stop after three runs without input")
	h.requireInboxDrained(root)
}

func (a *staleTranscriptAgent) Model(sessionID int64) session.Model {
	a.builds.Add(1)
	return a.Server.Model(sessionID)
}

func (a *staleTranscriptAgent) LoadActiveMessages(context.Context, int64) ([]*transcript.Message, error) {
	return []*transcript.Message{{
		ID:      1,
		Role:    "user",
		Content: "stale unanswered work",
	}}, nil
}
