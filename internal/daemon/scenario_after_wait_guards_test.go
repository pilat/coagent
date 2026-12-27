package daemon

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestScenario_AWaitingRootKeepsWaiting(t *testing.T) {
	for _, mode := range []string{"task", "sleep", "partial"} {
		for _, cut := range []string{"restart", "crash", "agent loss"} {
			t.Run(mode+"/"+cut, func(t *testing.T) {
				f := newWaitingRootFixture(t, mode)
				before := f.rootCalls.Load()
				h := f.cut(t, cut)
				assert.Equal(t, before, f.rootCalls.Load(), "recovery cannot ask the root's model while it waits")
				assert.Equal(t, sessionwire.SessionStatusSuspended, h.session(f.root).Status)
				assertAfterWaitOwnership(t, h, f.root, f.root)
				if mode == "sleep" {
					fireOwnedSleep(t, h, f.root)
				} else {
					closeOnce(f.release)
				}
				h.waitAnswer(f.root, "root finished waiting")
				assert.Equal(
					t,
					1,
					h.countOutbox(f.root, func(text string) bool { return text == "root finished waiting" }),
				)
				require.NoError(t, llmtest.ValidateToolPairing(h.messages(f.root)))
				assertAfterWaitOwnership(t, h, f.root, f.root)
			})
		}
	}
}

func TestScenario_AStoppedTurnAfterAWaitStaysStopped(t *testing.T) {
	f := newAfterWaitFixture(t, "task", "model")
	f.say(f.root, "/stop")
	f.waitUntil("the turn is stopped", func() bool {
		return f.session(f.root).Status == sessionwire.SessionStatusStopped && !f.mgr.HasActiveLoop(f.root)
	})
	var calls atomic.Int64
	h := reopenAfterWaitGuard(t, f, &calls)
	assert.Zero(t, calls.Load())
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(f.root).Status)
	assertAfterWaitOwnership(t, h, f.root, f.root)
}

func TestScenario_AFinishedTurnAfterAWaitDoesNotRunAgain(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "WAITED_CHILD") {
			return textReply("child result")
		}
		if hasToolResultFor(messages, tool.IDTask) {
			return textReply(afterWaitAnswer)
		}
		return afterWaitTask("wait", "WAITED_CHILD")
	}})
	held := make(chan struct{}, 1)
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &heldAfterWaitCommit{Server: server, reached: held, hold: func(c sessionwire.Commit) bool {
			if c.State.Status == nil || *c.State.Status != sessionwire.SessionStatusCompleted {
				return false
			}
			record, err := h.store.GetSession(h.ctx, c.SessionID)
			return err == nil && record.ParentID == 0
		}}
	}
	root := h.send("finish after waiting", nil)
	waitForScenarioSignal(t, held, "the final status commit is held")
	var calls atomic.Int64
	f := &afterWaitFixture{harness: h, root: root, release: make(chan struct{})}
	next := reopenAfterWaitGuard(t, f, &calls)
	assert.Zero(t, calls.Load())
	assert.Equal(t, sessionwire.SessionStatusCompleted, next.session(root).Status)
	assert.Equal(t, 1, next.countOutbox(root, func(text string) bool { return text == afterWaitAnswer }))
	assertAfterWaitOwnership(t, next, root, root)
}

func TestScenario_AFiredBudgetAfterAWaitMakesNoModelCall(t *testing.T) {
	f := newAfterWaitFixture(t, "task", "model")
	fireHandoffBudget(t, f.harness, f.root)
	var calls atomic.Int64
	h := reopenAfterWaitGuard(t, f, &calls)
	assert.Zero(t, calls.Load())
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(f.root).Status)
	assertAfterWaitOwnership(t, h, f.root, f.root)
}

func TestScenario_ASubagentCutAfterItsOwnWaitGoesOn(t *testing.T) {
	for _, cut := range []string{"crash", "agent loss"} {
		t.Run(cut, func(t *testing.T) {
			f := newSubagentAfterWaitFixture(t)
			h := cutAfterWait(t, f, cut)
			h.waitAnswer(f.root, afterWaitAnswer)
			middle := h.waitLink(f.root, "middle").ChildID
			assert.Contains(t, lastToolResultContent(h.messages(f.root), tool.IDTask), "middle finished its real work")
			assert.Equal(t, 1, h.countOutbox(f.root, func(text string) bool { return text == afterWaitAnswer }))
			for _, id := range []int64{f.root, middle} {
				require.NoError(t, llmtest.ValidateToolPairing(h.messages(id)))
			}
			assertAfterWaitOwnership(t, h, f.root, f.root, middle)
		})
	}
}
