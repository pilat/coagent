package daemon

import (
	"strings"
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

func TestScenario_ANestedFailedSubagentStartReachesTheRoot(t *testing.T) {
	var refused atomic.Bool
	refused.Store(true)
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, tool.IDTask) {
			return textReply("received failure: " + lastToolResultContent(messages, tool.IDTask))
		}
		if hasUserContaining(messages, "MIDDLE_WORK") {
			return callReply("leaf-task", tool.IDTask,
				`{"prompt":"LEAF_WORK","description":"leaf","subagent_type":"general"}`)
		}
		return callReply(taskCallID, tool.IDTask,
			`{"prompt":"MIDDLE_WORK","description":"middle","subagent_type":"general"}`)
	}})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &refusedOpeningAgent{Server: server, links: h.links, refused: &refused, depth: 2}
	}
	root := h.send("delegate twice", nil)
	middle := h.waitLink(root, taskCallID).ChildID
	leaf := h.waitLink(middle, "leaf-task").ChildID
	h.waitDelivered(leaf)
	h.waitDelivered(middle)
	h.waitUntil("root reads nested failure", func() bool {
		return strings.Contains(lastAssistantTextDTO(h.messages(root)), refusedChildStart) && !h.mgr.HasActiveLoop(root)
	})
	assert.Equal(t, sessionwire.SubagentStateError, h.link(leaf).State)
	assert.Equal(t, sessionwire.SubagentStateCompleted, h.link(middle).State)
	for _, id := range []int64{root, middle, leaf} {
		require.NoError(t, llmtest.ValidateToolPairing(h.messages(id)))
		h.requireInboxDrained(id)
	}
	h.requireRoundsAgree(middle)
	h.requireRoundsAgree(leaf)
}

func TestScenario_AFailedSubagentRunEndsWithItsQueuedFollowUp(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	defer closeOnce(release)
	respond := crashWindowRespond(true)
	h := newHarness(t, harnessOptions{respond: func(system string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "CHILD_TASK") {
			closeOnce(entered)
			<-release
			return &llmwire.Response{FinishType: llmwire.FinishUnknown}
		}
		return respond(system, messages)
	}})
	root := h.send("start the child", nil)
	child := h.waitLink(root, taskCallID).ChildID
	waitForScenarioSignal(t, entered, "child model call")
	h.followUp(root, child, "queued follow-up must end with the failure")
	closeOnce(release)
	h.waitDelivered(child)
	h.waitAnswer(root, "parent got the child result")
	assert.Equal(t, sessionwire.SubagentStateError, h.link(child).State)
	assert.Equal(t, sessionwire.SessionStatusError, h.session(child).Status)
	assert.False(t, hasUserContaining(h.messages(child), "queued follow-up"))
	assert.Equal(t, 1, countSubagentCompletions(h.messages(root), child))
	h.requireInboxDrained(child)
	h.requireRoundsAgree(child)
}
