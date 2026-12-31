package daemon

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_ABlocksSessionWorksInTheImageOfItsRun(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	first := newHarness(t, harnessOptions{respond: func(string, []llmwire.Message) *llmwire.Response {
		once.Do(func() { close(entered) })
		<-release
		return textReply("done")
	}})
	t.Cleanup(func() { closeOnce(release) })
	definition := onlyAsk("work")
	definition.Image = "team/first:stable"
	saved := first.savePipeline(definition)
	first.startInboxWake()
	id, err := first.mgr.StartRun(
		first.ctx,
		controllerapi.RunStart{PipelineID: saved.ID},
		controllerapi.StartedByOperator,
	)
	require.NoError(t, err)
	waitForScenarioSignal(t, entered, "block started")
	root := first.execution(id, "Ask").SessionID
	assert.Equal(t, definition.Image, first.requestedImage(root))
	saved.Image = "team/second:stable"
	first.savePipeline(saved)
	checkRunImageAfterRestart(t, first, id, root, definition.Image)
}

func (h *harness) requestedImage(rootID int64) string {
	h.t.Helper()
	entry := h.treeAgent(rootID)
	require.NotNil(h.t, entry)
	h.agentConnections.mu.Lock()
	defer h.agentConnections.mu.Unlock()
	tree, found := h.agentConnections.trees[entry.token]
	require.True(h.t, found)
	return tree.Image
}

func checkRunImageAfterRestart(t *testing.T, first *harness, runID, root int64, image string) {
	t.Helper()
	second := first.restart(trivialRespond)
	require.NoError(t, second.mgr.Start(second.ctx))
	details := second.waitRun(runID, controllerapi.RunSucceeded)
	assert.Equal(t, image, details.Run.Image)
	assert.Equal(t, image, details.Pipeline.Image)
	assert.Equal(t, image, second.requestedImage(root))
	second.loseAgent(root)
	second.waitUntil("old agent left", func() bool { return second.treeAgent(root) == nil })
	second.reply(root, "another task", "done")
	assert.Equal(t, image, second.requestedImage(root))
	require.NoError(t, second.mgr.RemovePipeline(second.ctx, details.Run.PipelineID))
	third := second.restart(trivialRespond)
	third.reply(root, "after removal", "done")
	assert.Equal(t, image, third.requestedImage(root))
	ordinary, err := third.mgr.CreateSession(third.ctx, first.projectID, "ordinary", "fake-model", nil)
	require.NoError(t, err)
	third.waitAnswer(ordinary, "done")
	assert.Empty(t, third.requestedImage(ordinary))
}
