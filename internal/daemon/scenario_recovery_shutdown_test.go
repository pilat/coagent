package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/sessionwire"
)

type cancelledRecoveryRows struct {
	backgroundprocess.Store
	entered chan struct{}
}

func TestScenario_ShutdownDuringARecoveryAttemptReportsNothing(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	process := plantRecoveryProcess(t, h, root, "shutdown recovery output", false)
	watcher := modeRoot(t, h)
	_, _, err := (orchestratorHost{s: h.mgr}).Subscribe(h.ctx, watcher, root)
	require.NoError(t, err)
	store := &cancelledRecoveryRows{
		Store:   h.mgr.processStore,
		entered: make(chan struct{}),
	}
	h.mgr.processStore = store
	h.mgr.unrecovered.Store(root, true)
	events := h.mgr.bus.Subscribe(root)
	t.Cleanup(func() { h.mgr.bus.Unsubscribe(root, events) })
	require.NoError(t, h.mgr.start(h.ctx, root))
	waitForScenarioSignal(t, store.entered, "recovery reaches its row read")
	h.mgr.life.close()
	h.waitUntil("cancelled recovery worker exits", func() bool { return !h.mgr.recoveries.active(root) })
	h.shutdown()
	assert.Equal(t, sessionwire.SessionStatusCompleted, h.session(root).Status)
	assert.Zero(t, signalRows(t, h, watcher, root))
	current, err := store.GetProcess(h.ctx, process.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateRunning, current.State)
	select {
	case event := <-events:
		t.Fatalf("shutdown published a recovery event: %+v", event)
	default:
	}
}

func (s *cancelledRecoveryRows) ListRunningByRoot(ctx context.Context, _ int64) ([]sessionwire.Process, error) {
	close(s.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}
