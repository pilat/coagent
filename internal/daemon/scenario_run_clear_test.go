package daemon

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (h *harness) holdTreeFence(sessionID int64) func() {
	h.t.Helper()
	unlock, err := h.mgr.lockSessionTree(h.ctx, sessionID)
	require.NoError(h.t, err)

	var once sync.Once
	release := func() { once.Do(unlock) }
	h.t.Cleanup(release)

	return release
}

func TestHarnessScenario_ClearIsStoredBeforeAnOrdinarySessionsFenceIsFree(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("ordinary task", "done")
	release := h.holdTreeFence(root)
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	finished := make(chan error, 1)

	go func() { finished <- h.mgr.sendInput(ctx, root, "/clear", "", nil) }()

	var pending []*sessionwire.InboxInput
	h.waitUntil("clear is pending while the tree fence is held", func() bool {
		var err error
		pending, err = h.store.ListPending(h.ctx, root)

		return err == nil && len(pending) == 1 && pending[0].RawContent == "/clear"
	})

	cancel()
	require.ErrorIs(t, <-finished, context.Canceled)
	stillPending, err := h.store.ListPending(h.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, pending, stillPending, "a departing caller leaves the command durable")
	release()

	handled, err := h.mgr.resumeRecoverableRoot(h.ctx, root)
	require.NoError(t, err)
	assert.True(t, handled)
	replacement, err := h.store.ResolveReplacement(h.ctx, root)
	require.NoError(t, err)
	assert.NotEqual(t, root, replacement)
}

func TestHarnessScenario_ABlocksClearIsRefusedWhileItsFenceIsHeld(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	id := h.startRun(onlyAsk("ask"), nil)
	h.waitRun(id, controllerapi.RunSucceeded)
	root := h.execution(id, "Ask").SessionID
	h.holdTreeFence(root)
	ctx, cancel := context.WithTimeout(h.ctx, time.Second)
	defer cancel()

	err := h.mgr.sendInput(ctx, root, "/clear", "", nil)
	require.EqualError(t, err, fmt.Sprintf("this session is a block of run #%d; run the block again instead", id))
	require.NoError(t, ctx.Err(), "refusal does not wait for the tree fence")
	pending, err := h.store.ListPending(h.ctx, root)
	require.NoError(t, err)
	assert.Empty(t, pending)
}
