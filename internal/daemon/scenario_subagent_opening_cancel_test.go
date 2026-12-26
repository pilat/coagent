package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type cancelledOpeningAgent struct {
	agent.Server
	links   subagent.Store
	entered chan struct{}
}

func TestScenario_ACancelledSubagentOpeningKeepsItsLifecycle(t *testing.T) {
	for _, ending := range []string{"shutdown", "/stop", "/kill"} {
		t.Run(ending, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: crashWindowRespond(true)})
			entered := make(chan struct{})
			h.decorateAgent = func(server agent.Server) agent.Server {
				return &cancelledOpeningAgent{Server: server, links: h.links, entered: entered}
			}
			root := h.send("start the child", nil)
			child := h.waitLink(root, taskCallID).ChildID
			waitForScenarioSignal(t, entered, "subagent opening before cancellation")
			if ending == "shutdown" {
				h.shutdown()
				assert.False(t, h.link(child).Terminal())
				h.requireRoundsAgree(child)
				second := newHarness(t, h.opts)
				require.NoError(t, second.mgr.Start(second.ctx))
				second.resume()
				second.waitDelivered(child)
				second.waitAnswer(root, "parent got the child result")
				assert.Equal(t, int64(1), second.link(child).ActivationSeq)
				assert.Equal(t, sessionwire.SubagentStateCompleted, second.link(child).State)
				second.requireRoundsAgree(child)
				return
			}
			h.say(root, ending)
			h.waitUntil("cancelled opening leaves no runner", func() bool {
				return !h.mgr.HasActiveLoop(root) && !h.mgr.HasActiveLoop(child)
			})
			want := sessionwire.SubagentStateStopped
			if ending == "/kill" {
				want = sessionwire.SubagentStateKilled
			}
			assert.Equal(t, want, h.link(child).State)
			assert.NotContains(t, h.link(child).Result, "could not start")
			assert.Empty(t, lossErrorRows(h, root))
			h.requireRoundsAgree(child)
			second := h.restart(nil)
			require.NoError(t, second.mgr.Start(second.ctx))
			second.resume()
			assert.Equal(t, want, second.link(child).State)
			assert.False(t, second.mgr.HasActiveLoop(child))
			if ending == "/stop" {
				second.followUp(root, child, "CHILD_TASK resume explicitly")
				second.waitDelivered(child)
				assert.Equal(t, sessionwire.SubagentStateCompleted, second.link(child).State)
			}
		})
	}
}

func (a *cancelledOpeningAgent) OpenSession(ctx context.Context, id int64) (sessionwire.Opening, error) {
	link, err := a.links.GetLink(ctx, id)
	if err != nil {
		return sessionwire.Opening{}, err
	}
	if link == nil {
		return a.Server.OpenSession(ctx, id)
	}
	closeOnce(a.entered)
	<-ctx.Done()
	return sessionwire.Opening{}, ctx.Err()
}
