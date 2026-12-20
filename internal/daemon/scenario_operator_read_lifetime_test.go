package daemon

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestScenario_AnIdleTreeIsReadWithoutARun(t *testing.T) {
	var modelCalls atomic.Int32
	h := operatorReadHarness(t, harnessOptions{respond: func(string, []llmwire.Message) *llmwire.Response {
		modelCalls.Add(1)
		return textReply("unexpected run")
	}})
	root := h.createRoot(nil)
	fixture := seedOperatorReads(t, h, root)
	h = h.restart(nil)
	fixture.h = h
	before := h.session(root).Status
	outputs := len(h.outbox(root))
	assert.Nil(t, h.treeAgent(root))
	fixture.readAll(t.Context(), t)
	assert.NotNil(t, h.treeAgent(root))
	h.mgr.agents.mu.Lock()
	assert.Len(t, h.mgr.agents.byRoot, 1)
	h.mgr.agents.mu.Unlock()
	assert.False(t, h.mgr.HasActiveLoop(root))
	assert.Zero(t, modelCalls.Load())
	assert.Len(t, h.outbox(root), outputs)
	assert.Equal(t, before, h.session(root).Status)
}

func TestScenario_AReadAfterClearAsksTheNewRoot(t *testing.T) {
	for _, clears := range []int{1, 17} {
		t.Run(fmt.Sprint(clears), func(t *testing.T) {
			h := operatorReadHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			fixture := seedOperatorReads(t, h, root)
			current := root
			for range clears {
				current = clearReadTarget(t, h, current)
			}
			assert.Nil(t, h.treeAgent(root))
			assert.Nil(t, h.treeAgent(current))
			part, err := toolCallController(t, h).OutputFile(t.Context(), root, fixture.outputID, 0, 100)
			require.NoError(t, err)
			assert.Equal(t, []byte("sent bytes"), part.Content)
			if clears == 1 {
				assert.NotNil(t, h.treeAgent(current))
				assert.Nil(t, h.treeAgent(root))
			} else {
				assert.NotNil(t, h.treeAgent(root))
				assert.Nil(t, h.treeAgent(current))
			}
		})
	}
}

func TestScenario_AReadNeedsNoLockOfItsTree(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	fixture := seedOperatorReads(t, h, root)
	ending := h.treeEnding(root)
	defer ending.end()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	control := toolCallController(t, h)
	part, err := control.OutputFile(ctx, root, fixture.outputID, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("sent bytes"), part.Content)
	output, err := control.BackgroundProcessOutput(ctx, root, fixture.processID, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("process bytes"), output.Output)
	status, err := control.SessionStatus(ctx, root)
	require.NoError(t, err)
	assert.Equal(t, "operator-reads", status.Environment.Branch)
}

func TestScenario_AReadDuringARun(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var first sync.Once
	h := operatorReadHarness(t, harnessOptions{respond: func(string, []llmwire.Message) *llmwire.Response {
		first.Do(func() {
			close(started)
			<-release
		})
		return textReply("run finished")
	}})
	defer closeOnce(release)
	root := h.send("hold the run", nil)
	waitForScenarioSignal(t, started, "held model request")
	fixture := seedOperatorReads(t, h, root)
	fixture.readAll(t.Context(), t)
	assert.True(t, h.mgr.HasActiveLoop(root))
	closeOnce(release)
	h.waitAnswer(root, "run finished")
}
