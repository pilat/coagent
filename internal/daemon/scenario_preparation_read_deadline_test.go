package daemon

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestScenario_AReadGivesUpWhileItsAgentKeepsPreparing(t *testing.T) {
	h := operatorReadHarness(t, harnessOptions{})
	root := h.createRoot(nil)
	fixture := seedOperatorReads(t, h, root)
	environments := &heldReadEnvironment{
		Service: h.mgr.environments,
		entered: make(chan struct{}),
		release: make(chan struct{}),
		done:    make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(environments.release) })
	h.setEnvironments(environments)
	control := toolCallController(t, h)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() {
		cancel()
		h.shutdown()
		release()
	})
	read := make(chan error, 1)
	go func() {
		_, err := control.OutputFile(ctx, root, fixture.outputID, 0, 100)
		read <- err
	}()
	waitForScenarioSignal(t, environments.entered, "held box preparation")
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	select {
	case err := <-read:
		require.ErrorIs(t, err, controllerapi.ErrUnavailable)
	case <-time.After(32 * time.Second):
		t.Fatal("operator read waited for the held box instead of becoming unavailable")
	}
	assert.Same(t, entry, h.treeAgent(root))
	assert.Zero(t, environments.starts.Load())
	release()
	h.agentClient(root)
	assert.Same(t, entry, h.treeAgent(root))
	assert.EqualValues(t, 1, environments.starts.Load())
	part, err := control.OutputFile(t.Context(), root, fixture.outputID, 0, 100)
	require.NoError(t, err)
	assert.Equal(t, []byte("sent bytes"), part.Content)
}
