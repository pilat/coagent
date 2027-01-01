package daemon

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

func TestScenario_AFollowUpWhileToolsRetireGetsFreshOnes(t *testing.T) {
	for _, sent := range []bool{true, false} {
		name := "after finalization before delivery callback"
		if sent {
			name = "retirement already sent"
		}
		t.Run(name, func(t *testing.T) { followUpDuringRetirement(t, sent) })
	}
}

func followUpDuringRetirement(t *testing.T, sent bool) {
	t.Helper()
	fake := newFakeMCPServer(t, "pong", false)
	observed := make(chan int, 8)
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "FOLLOW_FRESH_CHILD") {
			observed <- fake.exitedNoFail()
			return textReply("follow fresh result")
		}
		if hasUserContaining(messages, "INITIAL_FRESH_CHILD") {
			return textReply("first fresh result")
		}
		return textReply("parent received result")
	}})
	retiring := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	var childID atomic.Int64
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
	child := h.createChild(root, subagent.Link{TaskCallID: "fresh-resources"})
	childID.Store(child)
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: child,
		Source:    sessionwire.InputSourceUser,
		Content:   "INITIAL_FRESH_CHILD",
	})
	require.NoError(t, err)
	run, _, err := h.mgr.activateRun(h.ctx, &runner{
		sessionID: child,
		workDir:   h.workDir(),
	})
	require.NoError(t, err)
	end, err := run.Wait(h.ctx)
	require.NoError(t, err)
	require.Empty(t, end.OpenError)
	require.Empty(t, end.RunError)
	require.Equal(t, "first fresh result", lastAssistantTextDTO(h.messages(child)))
	require.Equal(t, 1, fake.count(t, "spawn"))
	require.Zero(t, fake.exitedNoFail())
	unlock, err := h.mgr.lockSessionTree(h.ctx, child)
	require.NoError(t, err)
	deliver := h.mgr.finalizeChildLocked(h.ctx, child, false, "")
	unlock()
	require.NotNil(t, deliver)
	delivered := make(chan struct{})
	if sent {
		go func() {
			deliver()
			close(delivered)
		}()
		waitForScenarioSignal(t, retiring, "retirement answer is held")
	}
	if !sent {
		closeOnce(release)
	}
	h.followUp(root, child, "FOLLOW_FRESH_CHILD")
	closeOnce(release)
	select {
	case exited := <-observed:
		assert.GreaterOrEqual(t, exited, 1, "the previous MCP process must exit before the next model request")
	case <-time.After(5 * time.Second):
		t.Fatal("follow-up model request did not arrive")
	}
	if !sent {
		deliver()
		close(delivered)
	}
	waitForScenarioSignal(t, delivered, "first result delivery finishes")
	h.waitAnswer(child, "follow fresh result")
	h.waitDelivered(child)
	h.waitUntil("both outcomes reach the parent once", func() bool {
		return freshOutcomeCount(h.messages(root), "first fresh result") == 1 &&
			freshOutcomeCount(h.messages(root), "follow fresh result") == 1
	})
	assert.GreaterOrEqual(t, fake.count(t, "spawn"), 2)
}

func freshOutcomeCount(messages []llmwire.Message, result string) int {
	count := 0
	for _, message := range messages {
		if message.Role == llmwire.RoleUser && strings.Contains(message.Content, "<subagent_completion>") &&
			strings.Contains(message.Content, result) {
			count++
		}
	}
	return count
}
