package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/orchestrator"
)

func TestScenario_ModeSwitchedOffMidRunRefusesTheNextCall(t *testing.T) {
	firstResult := make(chan struct{})
	modeOff := make(chan struct{})
	t.Cleanup(func() { closeOnce(modeOff) })
	h := newRegistryPromptHarness(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "NEXT_RUN") {
			return textReply("next run done")
		}
		if toolResultForCallID(messages, "mode-second-list") != nil {
			return textReply("mid-run refusal observed")
		}
		if toolResultForCallID(messages, "mode-first-list") != nil {
			closeOnce(firstResult)
			<-modeOff
			return callReply("mode-second-list", orchestrator.IDListSessions, `{}`)
		}
		return callReply("mode-first-list", orchestrator.IDListSessions, `{}`)
	})
	root := modeRoot(t, h.harness)
	h.say(root, "start listing")
	requireBarrierSignal(t, firstResult, "first list result did not reach the model")
	_, err := h.store.SetOrchestrator(h.ctx, root, false)
	require.NoError(t, err)
	close(modeOff)
	h.waitAnswer(root, "mid-run refusal observed")
	first := toolResultForCallID(h.messages(root), "mode-first-list")
	require.NotNil(t, first)
	assert.False(t, first.ToolError)
	second := toolResultForCallID(h.messages(root), "mode-second-list")
	require.NotNil(t, second)
	assert.True(t, second.ToolError)
	assert.Equal(t, "Error: execute tool list_sessions: orchestrator mode is off for this session", second.Content)
	assertModeToolSchemas(t, h.schemas.first(t, root), true)
	h.say(root, "NEXT_RUN")
	h.waitAnswer(root, "next run done")
	assertModeToolSchemas(t, h.schemas.last(t, root), false)
}
