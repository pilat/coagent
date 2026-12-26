package daemon

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

type failedSubagentLaunchFixture struct {
	*harness
	root               int64
	child              int64
	childCalls         *atomic.Int64
	endingSignal       chan struct{}
	before             *subagent.Link
	beforeRecord       *sessionwire.SessionRecord
	beforeParentStatus sessionwire.SessionStatus
	beforeParentOutput []outboxRow
	beforeCalls        int64
	beforeDeliveries   int
	pending            []*sessionwire.InboxInput
	collector          *eventCollector
}

func TestScenario_AFailedSubagentLaunchWhileEndingResumesItsRound(t *testing.T) {
	for _, later := range []bool{false, true} {
		for _, ending := range []bool{false, true} {
			t.Run(fmt.Sprintf("later=%t/ending=%t", later, ending), func(t *testing.T) {
				runFailedSubagentLaunch(t, later, ending)
			})
		}
	}
}

func TestScenario_ARootLaunchFailureKeepsItsNoticeWhileEnding(t *testing.T) {
	for _, ending := range []bool{false, true} {
		t.Run(fmt.Sprintf("ending=%t", ending), func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			endingSignal := make(chan struct{})
			h.mgr.ending = endingSignal
			root := h.createRoot(nil)
			launch := installFailedLaunch(t, h, root, "agent launch refused")
			h.say(root, "keep this root assignment")
			receiveRetirementValue(t, launch.started)
			if ending {
				close(endingSignal)
			}
			closeOnce(launch.done)
			h.waitUntil("root start failure reports", func() bool {
				return !h.mgr.HasActiveLoop(root) && len(lossErrorRows(h, root)) == 1
			})
			assert.Equal(t, []string{
				"⚠️ Session error: start the session's agent: agent launch refused\n\n" +
					"The session is still alive — send a message to retry.",
			}, lossErrorRows(h, root))
			assert.Equal(t, sessionwire.SessionStatusError, h.session(root).Status)
			pending, err := h.store.ListPending(h.ctx, root)
			require.NoError(t, err)
			require.Len(t, pending, 1)
			assert.Equal(t, "keep this root assignment", pending[0].RawContent)
		})
	}
}

func runFailedSubagentLaunch(t *testing.T, later, ending bool) {
	t.Helper()
	fixture := newFailedSubagentLaunchFixture(t, later)
	fixture.failLaunch(t, later, ending)

	if !ending {
		fixture.assertFailed(t)
		return
	}

	fixture.assertEnding(t, later)
	fixture.assertRestart(t)
}

func newFailedSubagentLaunchFixture(t *testing.T, later bool) *failedSubagentLaunchFixture {
	t.Helper()
	var childCalls atomic.Int64

	respond := crashWindowRespond(false)
	h := newHarness(t, harnessOptions{respond: func(system string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_TASK") {
			childCalls.Add(1)
		}
		return respond(system, messages)
	}})

	endingSignal := make(chan struct{})
	h.mgr.ending = endingSignal

	var root, child int64
	if later {
		root = h.send("start the child", nil)
		child = h.waitLink(root, taskCallID).ChildID
		h.waitDelivered(child)
		h.waitAnswer(root, "parent got the child result")
		h.mgr.agents.close()
	} else {
		root, child = pendingLaunchChild(t, h)
	}

	return &failedSubagentLaunchFixture{
		harness:      h,
		root:         root,
		child:        child,
		childCalls:   &childCalls,
		endingSignal: endingSignal,
	}
}

func (h *failedSubagentLaunchFixture) failLaunch(t *testing.T, later, ending bool) {
	t.Helper()
	launch := installFailedLaunch(t, h.harness, h.root, "agent launch refused")
	if later {
		h.followUp(h.root, h.child, "CHILD_TASK continue the previous round")
	} else {
		h.startInboxWake()
		require.NoError(t, h.mgr.start(h.ctx, h.child))
	}

	entry := receiveRetirementValue(t, launch.started)
	require.NotNil(t, entry)
	assert.False(t, h.mgr.agents.server.Attached(entry.token))

	h.waitUntil("parent has released its runner", func() bool { return !h.mgr.HasActiveLoop(h.root) })
	if later {
		h.followUp(h.root, h.child, "CHILD_TASK queued follow-up")
	} else {
		require.Equal(t, sessionwire.SessionStatusSuspended, h.session(h.root).Status)
	}

	h.before = h.link(h.child)
	h.beforeRecord = h.session(h.child)
	h.beforeParentStatus = h.session(h.root).Status
	h.beforeParentOutput = h.outbox(h.root)
	h.beforeCalls = h.childCalls.Load()
	h.beforeDeliveries = h.parentDeliveries(h.root, h.child)
	pending, err := h.store.ListPending(h.ctx, h.child)
	require.NoError(t, err)
	require.NotEmpty(t, pending)
	h.pending = pending

	rs, running := h.mgr.runners.load(h.child)
	require.True(t, running)
	h.collector = h.collect()

	if ending {
		close(h.endingSignal)
	} else {
		launch.failing.Store(false)
	}

	assert.False(t, h.mgr.life.closed())
	closeOnce(launch.done)
	waitForScenarioSignal(t, rs.Done(), "failed launch runner completes")
}

func (h *failedSubagentLaunchFixture) assertFailed(t *testing.T) {
	t.Helper()
	h.waitDelivered(h.child)
	h.waitUntil("parent consumes the launch failure", func() bool {
		return countMessageContentContaining(h.messages(h.root), "agent launch refused") > 0
	})
	h.waitAnswer(h.root, "parent got the child result")

	assert.Equal(t, sessionwire.SubagentStateError, h.link(h.child).State)
	assert.Equal(t, sessionwire.SessionStatusError, h.session(h.child).Status)
	assert.Equal(t, 1, countMessageContentContaining(h.messages(h.root), "agent launch refused"))
	assert.Equal(t, h.beforeDeliveries+1, h.parentDeliveries(h.root, h.child))
	assert.Equal(t, h.beforeCalls, h.childCalls.Load())
	h.requireInboxDrained(h.child)
	h.requireRoundsAgree(h.child)
}

func (h *failedSubagentLaunchFixture) assertEnding(t *testing.T, later bool) {
	t.Helper()
	require.Equal(t, h.before.State, h.link(h.child).State, "service ending must keep the subagent round open")
	require.NoError(t, h.mgr.inputReady(h.ctx, h.child))
	h.waitUntil("late inbox wake settles", func() bool { return !h.mgr.HasActiveLoop(h.child) })

	assert.Equal(t, h.before, h.link(h.child), "a failed late retry preserves the link")
	assert.Equal(t, h.beforeRecord.Status, h.session(h.child).Status)
	assert.Equal(t, h.beforeRecord.Iteration, h.session(h.child).Iteration)
	afterPending, err := h.store.ListPending(h.ctx, h.child)
	require.NoError(t, err)
	assert.Equal(t, h.pending, afterPending, "ending preserves every queued message")
	assert.Equal(t, h.beforeDeliveries, h.parentDeliveries(h.root, h.child))
	assert.Equal(t, h.beforeParentStatus, h.session(h.root).Status)
	assert.Equal(t, h.beforeParentOutput, h.outbox(h.root), "service ending emits nothing to the parent")
	assert.Equal(t, h.beforeCalls, h.childCalls.Load())
	assert.Zero(t, h.queueLen())
	assert.Zero(t, countMessageContentContaining(h.messages(h.root), "agent launch refused"))

	for _, event := range h.collector.snapshot() {
		if event.SessionID == h.child {
			assert.NotEqual(t, sessionevent.NotifyStateChanged, event.Notification.Type)
		}
	}

	if !later {
		assert.Equal(t, sessionwire.SessionStatusSuspended, h.session(h.root).Status)
		assert.Zero(t, countToolResultsFor(h.messages(h.root), tool.IDTask))
	}
	h.requireRoundsAgree(h.child)
}

func (h *failedSubagentLaunchFixture) assertRestart(t *testing.T) {
	t.Helper()
	second := h.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))

	second.resume()
	second.waitDelivered(h.child)
	second.waitAnswer(h.root, "parent got the child result")

	assert.Equal(t, h.before.ActivationSeq, second.link(h.child).ActivationSeq)
	assert.Equal(t, sessionwire.SubagentStateCompleted, second.link(h.child).State)
	assert.Equal(t, h.beforeDeliveries+1, second.parentDeliveries(h.root, h.child))
	assert.Equal(t, h.beforeCalls+2, h.childCalls.Load())
	assert.Equal(t, 1, countToolResultsFor(second.messages(h.root), tool.IDTask))
	require.NoError(t, llmtest.ValidateToolPairing(second.messages(h.root)))

	for _, input := range h.pending {
		assert.Equal(t, 1, countUserCompletions(second.messages(h.child), input.RawContent))
	}
	second.requireInboxDrained(h.child)
	second.requireRoundsAgree(h.child)
}

func pendingLaunchChild(t *testing.T, h *harness) (int64, int64) {
	t.Helper()
	root := h.createRoot(nil)
	h.acceptUserInput(root, "start the child", "start the child")
	calls, err := json.Marshal([]llmwire.ToolCall{{
		ID:        taskCallID,
		Name:      tool.IDTask,
		Arguments: []byte(`{"prompt":"CHILD_TASK do it","description":"c","subagent_type":"general"}`),
	}})
	require.NoError(t, err)
	status := sessionwire.SessionStatusSuspended
	_, err = h.store.Commit(h.ctx, sessionwire.Commit{
		SessionID: root,
		Messages:  []*transcript.Message{{Role: llmwire.RoleAssistant, ToolCalls: calls}},
		State:     sessionwire.StatePatch{Status: &status},
	})
	require.NoError(t, err)
	child, err := h.links.Create(h.ctx, subagent.Create{
		ProjectID:    h.projectID,
		ParentID:     root,
		RootID:       root,
		AgentType:    "general",
		Model:        "fake-model",
		TaskCallID:   taskCallID,
		Blocking:     true,
		Depth:        1,
		State:        sessionwire.SubagentStateSpawned,
		InitialInput: "CHILD_TASK do it",
	})
	require.NoError(t, err)
	return root, child
}
