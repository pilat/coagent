package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AnIdleTreesNextMessageGetsAFreshAgent(t *testing.T) {
	fake := newFakeMCPServer(t, "idle pong", false)
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "NEXT_IDLE_INPUT") {
			if toolResultForCallID(messages, "idle-second-ping") == nil {
				return mcpPingCall("idle-second-ping")
			}
			return textReply("second idle turn finished")
		}
		if toolResultForCallID(messages, "idle-first-ping") == nil {
			return mcpPingCall("idle-first-ping")
		}
		return textReply("first idle turn finished")
	}})
	require.NoError(t, h.mgr.mcpStore.Add(h.ctx, &h.projectID, sessionwire.MCPServer{
		Name:    "fake",
		Command: fake.path,
		Args:    fake.args(),
		Enabled: true,
	}))
	root := h.ask("FIRST_IDLE_INPUT", "first idle turn finished")
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	spawns := fake.count(t, "spawn")
	require.Positive(t, spawns)
	h.mgr.agents.mu.Lock()
	ran := entry.ran
	entry.lastUse = time.Now().Add(-agentIdleLimit - time.Second)
	h.mgr.agents.mu.Unlock()
	require.True(t, ran)
	require.NoError(t, h.mgr.stopIdleAgent(h.ctx, root))
	waitForScenarioSignal(t, entry.gone, "idle agent releases its MCP client")
	assert.Nil(t, h.treeAgent(root))
	h.waitUntil("idle agent's MCP process exits", func() bool { return fake.exitedNoFail() >= spawns })
	h.reply(root, "NEXT_IDLE_INPUT", "second idle turn finished")
	next := h.treeAgent(root)
	require.NotNil(t, next)
	assert.NotEqual(t, entry.token, next.token)
	assert.Equal(t, spawns+1, fake.count(t, "spawn"))
	assert.Contains(t, lastToolResultContent(h.messages(root), "mcp__fake__ping"), "idle pong")
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "first idle turn finished" }))
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "second idle turn finished" }))
	assert.Zero(t, h.countOutbox(root, func(text string) bool { return containsAll(text, "Session error") }))
}
