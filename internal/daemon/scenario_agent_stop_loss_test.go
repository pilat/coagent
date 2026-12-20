package daemon

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ALossDuringAStopLeavesItToTheStop(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	h.agentClient(root)
	h.waitUntil("read-only agent attached", func() bool {
		entry := h.treeAgent(root)
		return entry != nil && h.mgr.agents.server.Attached(entry.token)
	})
	collector := h.collect()
	gone := captureLostAgent(h, root)
	synctest.Test(t, func(t *testing.T) {
		// The worker's cancellation channel belongs to this bubble.
		defer h.shutdown()
		ending, err := h.mgr.lockTreeEnding(h.ctx, root)
		require.NoError(t, err)
		err = ending.outsideFence(h.ctx, func() error {
			h.mgr.agentLost(root, gone)
			synctest.Wait()
			assert.True(t, h.mgr.processRecoveryPending(root), "the sweep must wait for the stop's ending lock")
			assert.Nil(t, h.treeAgent(root))
			return nil
		})
		require.NoError(t, err)
		require.NoError(t, h.mgr.stopTreeCleanup(h.ctx, root, stopTreeOptions{}, ending))
		ending.end()
		synctest.Wait()
		h.mgr.life.wait()
		assert.False(t, h.mgr.processRecoveryPending(root))
		assert.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
		assert.Zero(t, recoveryErrorCount(collector, root))
		assert.Empty(t, lossErrorRows(h, root))
	})
}

func captureLostAgent(h *harness, root int64) <-chan struct{} {
	h.t.Helper()
	lost := make(chan (<-chan struct{}), 1)
	h.mgr.agents.lost = func(_ int64, gone <-chan struct{}) { lost <- gone }
	h.loseAgent(root)
	var gone <-chan struct{}
	h.waitUntil("loss callback captured", func() bool {
		select {
		case gone = <-lost:
			return true
		default:
			return false
		}
	})
	waitForScenarioSignal(h.t, gone, "agent has left before the deferred sweep")
	return gone
}
