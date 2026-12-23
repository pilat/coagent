package daemon

import (
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestModelCallsCarryTheTreesProviderSessionID(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	defer closeOnce(release)
	var mu sync.Mutex
	var requests []providerRequest
	h := newHarness(t, harnessOptions{
		configure: withKnownModels([]string{"fake-model", "other-model"}),
		observeRequest: func(request providerRequest) {
			mu.Lock()
			defer mu.Unlock()
			requests = append(requests, request)
		},
		clientFor: func(cfg *config.Config) (llm.Client, error) {
			var first sync.Once
			return &scriptedLLM{respond: func(string, []llmwire.Message) *llmwire.Response {
				if cfg.Model == "fake-model" {
					first.Do(func() {
						started <- struct{}{}
						<-release
					})
					return callReply("model-switch-ls", "ls", `{"path":"."}`)
				}
				return textReply("done")
			}}, nil
		},
	})
	root := h.send("root work", nil)
	waitForScenarioSignal(t, started, "root provider request")
	child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID: root, AgentType: "general", Prompt: "child work", Blocking: false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, started, "child provider request")
	require.NoError(t, h.mgr.SetModel(h.ctx, root, "other-model", ""))
	require.NoError(t, h.mgr.SetModel(h.ctx, child.ChildID, "other-model", ""))
	close(release)
	h.waitDelivered(child.ChildID)
	h.waitAnswer(child.ChildID, "done")
	h.waitAnswer(root, "done")
	mu.Lock()
	defer mu.Unlock()
	for _, sessionID := range []string{strconv.FormatInt(root, 10), fmt.Sprintf("%d:%d", root, child.ChildID)} {
		for _, model := range []string{"fake-model", "other-model"} {
			found := false
			for _, request := range requests {
				found = found || request.SessionID == sessionID && request.Model == model
			}
			assert.True(t, found, "model %s receives provider session id %s", model, sessionID)
		}
	}
}

func TestModelRightEndsWithTheRun(t *testing.T) {
	var calls atomic.Int32
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		observeRequest: func(providerRequest) {
			calls.Add(1)
		},
	})
	root := h.ask("first input", "done")
	agent := requireTreeAgent(t, h, root)
	token := h.treeAgent(root).token
	_, err := agent.LoadActiveMessages(h.ctx, root)
	require.NoError(t, err, "the tree token remains valid while the root is idle")
	before := calls.Load()
	record := h.session(root)
	_, err = agent.Model(root).Chat(h.ctx, llmwire.Request{
		Model: record.Model, Effort: config.StoredEffort(record.ReasoningLevel),
		Messages: []llmwire.Message{{Role: llmwire.RoleUser, Content: "outside the run"}},
	})
	require.ErrorContains(t, err, "may not call model")
	assert.Equal(t, before, calls.Load(), "an idle session cannot reach a provider")
	h.reply(root, "next input", "done")
	assert.Greater(t, calls.Load(), before)
	assert.Equal(t, token, h.treeAgent(root).token)
}

func TestRecordedEffortTheModelRefusesStillRuns(t *testing.T) {
	var mu sync.Mutex
	var efforts []string
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{
				reasoningModelEntry("fake-model", []string{"low", "high"}, "low"),
			}}
		},
		observeRequest: func(request providerRequest) {
			mu.Lock()
			defer mu.Unlock()
			efforts = append(efforts, request.Reasoning.Effort)
		},
	})
	root := h.createRoot(nil)
	require.NoError(t, h.store.UpdateSessionModel(h.ctx, root, "fake-model", "xhigh"))
	h.reply(root, "resume recorded work", "done")
	assert.Equal(t, "xhigh", h.session(root).ReasoningLevel)
	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, efforts)
	for _, effort := range efforts {
		assert.Equal(t, "high", effort, "the driver clamps the stored level for its provider request")
	}
}
