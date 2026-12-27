package daemon

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type slowStaleAgent struct {
	environment.Agent
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

type failedOccupancyQuery struct {
	backgroundprocess.Store
}

func TestStartRunAgent_AFreshMountSkipsOccupancyQueries(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm an agent", "done")
	record := h.session(root)
	previous := h.treeAgent(root)
	store := h.mgr.processStore
	h.mgr.processStore = &failedOccupancyQuery{Store: store}
	defer func() { h.mgr.processStore = store }()
	unlock, err := h.mgr.lockSessionTree(h.ctx, root)
	require.NoError(t, err)
	defer unlock()
	entry, err := h.mgr.startRunAgent(h.ctx, record, nil)
	require.NoError(t, err)
	assert.Same(t, previous, entry)
}

func TestStale_DoesNotHoldAnotherTreesStart(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm an agent", "done")
	other := h.session(h.createRoot(nil))
	entry := h.treeAgent(root)
	slow := &slowStaleAgent{Agent: entry.process, entered: make(chan struct{}), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(slow.release) })
	defer release()
	h.mgr.agents.mu.Lock()
	entry.process = slow
	h.mgr.agents.mu.Unlock()
	checked := make(chan struct{})
	go func() {
		h.mgr.agents.projectStale(h.projectID)
		close(checked)
	}()
	requireBarrierSignal(t, slow.entered, "mount check did not start")
	started := make(chan error, 1)
	go func() {
		_, err := h.mgr.startTreeAgent(h.ctx, other)
		started <- err
	}()
	select {
	case err := <-started:
		require.NoError(t, err)
	case <-time.After(250 * time.Millisecond):
		t.Error("a slow mount check blocked another tree's start")
		release()
		require.NoError(t, <-started)
	}
	release()
	<-checked
}

func (*failedOccupancyQuery) ListRunningByRoot(context.Context, int64) ([]sessionwire.Process, error) {
	return nil, assert.AnError
}

// Stale holds a mount check without needing a slow external filesystem.
func (a *slowStaleAgent) Stale() bool {
	a.once.Do(func() { close(a.entered) })
	<-a.release
	return true
}
