package daemon

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestSessionStatus_RunningRootReportsItsLiveContext(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var first sync.Once
	h := newHarness(t, harnessOptions{
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Models: []config.ModelEntry{{ID: "fake-model", ContextWindow: 200000}},
			}
		},
		respond: func(string, []llmwire.Message) *llmwire.Response {
			first.Do(func() {
				close(entered)
				<-release
			})
			return textReply("context answer")
		},
	})
	defer closeOnce(release)
	root := h.send("show live context", nil)
	waitForScenarioSignal(t, entered, "running model call")
	status, err := h.mgr.SessionStatus(h.ctx, root)
	require.NoError(t, err)
	require.NotNil(t, status.Context)
	assert.True(t, status.Context.Live)
	assert.Equal(t, 200000, status.Context.Window)
	assert.Positive(t, status.Context.Parts[controllerapi.ContextPartSystemPrompt])
	closeOnce(release)
	h.waitAnswer(root, "context answer")
	status, err = h.mgr.SessionStatus(h.ctx, root)
	require.NoError(t, err)
	require.NotNil(t, status.Context)
	assert.False(t, status.Context.Live)
}
