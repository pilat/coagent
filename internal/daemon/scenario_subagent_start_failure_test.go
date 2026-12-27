package daemon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
)

const refusedChildStart = "subagent opening refused"

type refusedOpeningAgent struct {
	agent.Server
	links   subagent.Store
	refused *atomic.Bool
	depth   int
}

func TestScenario_AFailedSubagentStartReachesItsParentOnce(t *testing.T) {
	for _, background := range []bool{false, true} {
		t.Run(fmt.Sprintf("background=%t", background), func(t *testing.T) {
			h, _, calls := failedStartHarness(t, background)
			root := h.send("start the child", nil)
			child := h.waitLink(root, taskCallID).ChildID
			h.waitDelivered(child)
			h.waitAnswer(root, "parent got the child result")
			assertFailedStart(t, h, root, child)
			assert.Equal(t, 1, countToolResultsFor(h.messages(root), tool.IDTask))
			require.NoError(t, llmtest.ValidateToolPairing(h.messages(root)))
			assert.Zero(t, calls.Load())
		})
	}
}

func TestScenario_NothingRunsAfterAFailedSubagentStartAStopAndARestart(t *testing.T) {
	for _, background := range []bool{false, true} {
		for _, stop := range []bool{false, true} {
			t.Run(fmt.Sprintf("background=%t/stop=%t", background, stop), func(t *testing.T) {
				h, refused, calls := failedStartHarness(t, background)
				root := h.send("start the child", nil)
				child := h.waitLink(root, taskCallID).ChildID
				h.waitUntil("failed child has no runner", func() bool {
					return h.session(child).Status == sessionwire.SessionStatusError && !h.mgr.HasActiveLoop(child)
				})
				if stop {
					h.say(root, "/stop")
					h.waitUntil("root stopped", func() bool {
						return h.session(root).Status == sessionwire.SessionStatusStopped && !h.mgr.HasActiveLoop(root)
					})
				}
				h.shutdown()
				refused.Store(false)
				second := newHarness(t, h.opts)
				require.NoError(t, second.mgr.Start(second.ctx))
				second.resume()
				second.waitUntil("restart settles child", func() bool { return !second.mgr.HasActiveLoop(child) })
				assert.Zero(t, calls.Load(), "restart must not run the failed round's old assignment")
				assert.Equal(t, int64(1), second.link(child).ActivationSeq)
				assert.Equal(t, sessionwire.SubagentStateError, second.link(child).State)
				second.requireRoundsAgree(child)
			})
		}
	}
}

func TestScenario_AFollowUpAfterAFailedSubagentStartRunsOnlyItself(t *testing.T) {
	h, refused, calls := failedStartHarness(t, true)
	root := h.send("start the child", nil)
	child := h.waitLink(root, taskCallID).ChildID
	h.waitDelivered(child)
	h.waitAnswer(root, "parent got the child result")
	h.followUp(root, child, "CHILD_TASK refused follow-up")
	h.waitUntil("second failure delivered", func() bool {
		link := h.link(child)
		return link.ActivationSeq == 2 && link.DeliveredAt != 0
	})
	h.waitAnswer(root, "parent got the child result")
	assert.Zero(t, calls.Load())
	refused.Store(false)
	h.followUp(root, child, "CHILD_TASK only this message runs")
	h.waitUntil("third round delivered", func() bool {
		link := h.link(child)
		return link.ActivationSeq == 3 && link.DeliveredAt != 0
	})
	h.waitAnswer(root, "parent got the child result")
	assert.Equal(t, sessionwire.SubagentStateCompleted, h.link(child).State)
	assert.True(t, hasUserContaining(h.messages(child), "only this message runs"))
	assert.False(t, hasUserContaining(h.messages(child), "refused follow-up"))
	assert.False(t, hasUserContaining(h.messages(child), "do it"))
	assert.Equal(t, 2, countMessageContentContaining(h.messages(root), refusedChildStart))
	h.requireInboxDrained(child)
	h.requireRoundsAgree(child)
}

func (a *refusedOpeningAgent) OpenSession(ctx context.Context, id int64) (sessionwire.Opening, error) {
	link, err := a.links.GetLink(ctx, id)
	if err != nil {
		return sessionwire.Opening{}, err
	}
	if link != nil && link.Depth >= a.depth && a.refused.Load() {
		return sessionwire.Opening{}, errors.New(refusedChildStart)
	}
	return a.Server.OpenSession(ctx, id)
}

func failedStartHarness(t *testing.T, background bool) (*harness, *atomic.Bool, *atomic.Int64) {
	t.Helper()
	var refused atomic.Bool
	var calls atomic.Int64
	refused.Store(true)
	respond := crashWindowRespond(background)
	h := newHarness(t, harnessOptions{
		dbPath: filepath.Join(t.TempDir(), "failed-start.db"),
		respond: func(system string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "CHILD_TASK") {
				calls.Add(1)
			}
			return respond(system, messages)
		},
	})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &refusedOpeningAgent{Server: server, links: h.links, refused: &refused, depth: 1}
	}
	return h, &refused, &calls
}

func assertFailedStart(t *testing.T, h *harness, root, child int64) {
	t.Helper()
	assert.Equal(t, sessionwire.SubagentStateError, h.link(child).State)
	assert.Equal(t, sessionwire.SubagentOutcomeError, h.link(child).Outcome)
	assert.Equal(t, sessionwire.SessionStatusError, h.session(child).Status)
	assert.Equal(t, 1, countMessageContentContaining(h.messages(root), refusedChildStart))
	h.requireInboxDrained(child)
	h.requireRoundsAgree(child)
}
