package daemon

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type activationRecoveryMemories struct {
	agentserver.Memories
	mark func()
}

type activationRecoveryAgent struct {
	agent.Server
	activations atomic.Int32
}

func TestActivateRun_DiscardsAPreparedRunWhenItsTreeNeedsRecovery(t *testing.T) {
	var requests atomic.Int32
	h := newHarness(t, harnessOptions{respond: func(_ string, _ []llmwire.Message) *llmwire.Response {
		requests.Add(1)
		return textReply("done")
	}})
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &activationRecoveryAgent{Server: server}
	}
	root := h.createRoot(nil)
	require.NoError(t, h.store.UpdateSessionModel(h.ctx, root, "fake-model", "medium"))
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: root,
		Source:    sessionwire.InputSourceUser,
		Content:   "answer after recovery",
	})
	require.NoError(t, err)
	client, connected := h.agentClient(root).(*activationRecoveryAgent)
	require.True(t, connected)
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	memories := h.mgr.memories
	h.mgr.memories = activationRecoveryMemories{
		Memories: memories,
		mark: func() {
			require.Same(t, entry, h.treeAgent(root), "activation already obtained the agent entry")
			h.mgr.agents.mu.Lock()
			h.mgr.unrecovered.Store(root, true)
			h.mgr.agents.mu.Unlock()
		},
	}
	rs := &runner{
		sessionID: root,
		workDir:   h.workDir(),
	}
	run, pending, err := h.mgr.activateRun(h.ctx, rs)
	require.ErrorIs(t, err, agentserver.ErrAgentEnded)
	assert.Nil(t, run)
	assert.False(t, pending)
	require.True(t, h.mgr.processRecoveryPending(root))

	// An answered read proves the stream has dispatched every earlier queued activation.
	_, err = h.mgr.agents.server.ListSkills(h.ctx, root)
	require.NoError(t, err)
	assert.Zero(t, client.activations.Load(), "recovery must block the activation itself")
	_, err = client.Model(root).Chat(h.ctx, llmwire.Request{
		Model:  "fake-model",
		Effort: "medium",
	})
	require.ErrorContains(t, err, "may not call model fake-model with effort medium")
	assert.Zero(t, requests.Load())

	h.mgr.memories = memories
	h.mgr.agents.mu.Lock()
	h.mgr.unrecovered.Delete(root)
	h.mgr.agents.mu.Unlock()
	run, pending, err = h.mgr.activateRun(h.ctx, rs)
	require.NoError(t, err)
	require.NotNil(t, run)
	assert.True(t, pending)
	end, err := run.Wait(h.ctx)
	require.NoError(t, err)
	assert.Empty(t, end.OpenError)
	assert.Empty(t, end.RunError)
	assert.True(t, end.Answered)
	assert.EqualValues(t, 1, client.activations.Load())
	assert.Positive(t, requests.Load())
	assert.Equal(t, "done", lastAssistantTextDTO(h.messages(root)))
}

// ListMemoryTexts exposes the opening read after the agent entry has been obtained.
func (m activationRecoveryMemories) ListMemoryTexts(
	ctx context.Context,
	projectID int64,
) ([]sessionwire.Memory, error) {
	m.mark()
	return m.Memories.ListMemoryTexts(ctx, projectID)
}

// Follow counts activations before dispatch so a later read fences their observation.
func (a *activationRecoveryAgent) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if message.GetActivate() != nil {
			a.activations.Add(1)
		}
		consume(message)
	})
}
