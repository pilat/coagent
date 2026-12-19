package daemon

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AResultSurvivesAnEndingWhileItsToolsRetire(t *testing.T) {
	for _, ending := range []string{"budget park", "stop", "stop subagent"} {
		t.Run(ending, func(t *testing.T) { resultSurvivesRetirementEnding(t, ending) })
	}
}

func resultSurvivesRetirementEnding(t *testing.T, ending string) {
	t.Helper()
	fake := newFakeMCPServer(t, "pong", false)
	parentEntered := make(chan struct{})
	parentRelease := make(chan struct{})
	childReady := make(chan struct{})
	retiring := make(chan struct{})
	release := make(chan struct{})
	var childID atomic.Int64
	var parentOnce sync.Once
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "RESULT_CHILD") {
			<-childReady
			return textReply("preserved child result")
		}
		if hasUserContaining(messages, "NEXT_INPUT") {
			if resultCompletionCount(messages) == 1 {
				return textReply("result received once")
			}
			return textReply("result missing or duplicated")
		}
		if hasUserContaining(messages, "RESULT_PARENT") {
			parentOnce.Do(func() {
				close(parentEntered)
				<-parentRelease
			})
		}
		return textReply("parent waiting")
	}
	h := newHarness(t, harnessOptions{respond: respond})
	t.Cleanup(func() {
		closeOnce(parentRelease)
		closeOnce(childReady)
		closeOnce(release)
	})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &retirementAnswerGate{
			Server:  server,
			child:   &childID,
			entered: retiring,
			release: release,
		}
	}
	require.NoError(t, h.mgr.mcpStore.Add(h.ctx, &h.projectID, sessionwire.MCPServer{
		Name:    "fake",
		Command: fake.path,
		Args:    fake.args(),
		Enabled: true,
	}))
	root := h.createRoot(nil)
	parentID := root
	h.startInboxWake()
	if ending == "stop subagent" {
		parent, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
			ParentID:  root,
			AgentType: "general",
			Prompt:    "RESULT_PARENT",
			Blocking:  false,
		})
		require.NoError(t, err)
		parentID = parent.ChildID
		waitForScenarioSignal(t, parentEntered, "parent model is running")
	}
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  parentID,
		AgentType: "general",
		Prompt:    "RESULT_CHILD",
		Blocking:  false,
	})
	require.NoError(t, err)
	childID.Store(child.ChildID)
	close(childReady)
	waitForScenarioSignal(t, retiring, "finished child retirement answer is held")
	require.True(t, h.link(child.ChildID).Terminal())
	require.Zero(t, h.link(child.ChildID).DeliveredAt)
	h.waitUntil("real MCP process retired", func() bool { return fake.countNoFail("exit") >= 1 })
	finishRetirementEnding(t, h, ending, root, parentID, release)
	closeOnce(parentRelease)
	h.waitDelivered(child.ChildID)
	if ending == "stop subagent" {
		h.followUp(root, parentID, "NEXT_INPUT")
		h.waitAnswer(parentID, "result received once")
	} else {
		h.reply(root, "NEXT_INPUT", "result received once")
	}
	assert.Equal(t, 1, resultCompletionCount(h.messages(parentID)))
}

func finishRetirementEnding(t *testing.T, h *harness, ending string, root, parentID int64, release chan struct{}) {
	t.Helper()
	switch ending {
	case "budget park":
		fireHandoffBudget(t, h, root)
		h.mgr.startPark(root)
		h.waitUntil("budget parked across held retirement", func() bool {
			return h.session(root).Status == sessionwire.SessionStatusStopped && !h.mgr.parks.active(root)
		})
		closeOnce(release)
		_, err := h.store.Clear(h.ctx, budget.Mutation{RootSessionID: root, InputID: 2, Receipt: "Budget cleared"})
		require.NoError(t, err)
	case "stop":
		stopped := make(chan error, 1)
		go func() { stopped <- h.mgr.sendToSession(h.ctx, root, "/stop") }()
		h.waitUntil("root stopping across held retirement", func() bool {
			return h.session(root).Status == sessionwire.SessionStatusStopping
		})
		closeOnce(release)
		select {
		case err := <-stopped:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("stop did not finish after retirement answered")
		}
	case "stop subagent":
		stopped, err := h.mgr.StopChild(h.ctx, root, parentID)
		require.NoError(t, err)
		require.True(t, stopped.Changed)
		closeOnce(release)
	}
}

func resultCompletionCount(messages []llmwire.Message) int {
	count := 0
	for _, message := range messages {
		if message.Role == llmwire.RoleUser && strings.Contains(message.Content, "<subagent_completion>") &&
			strings.Contains(message.Content, "preserved child result") {
			count++
		}
	}
	return count
}
