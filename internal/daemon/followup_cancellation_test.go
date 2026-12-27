package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type followUpEnqueueCanceller struct {
	Store
	cancel context.CancelFunc
}

type followUpReadFailure struct {
	subagent.Store
	reads int
}

func TestSendToChild_CancelsItsInputAfterAReadFailureOnCancellation(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	child := h.createChild(root, subagent.Link{TaskCallID: "cancel-after-read"})
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	h.mgr.store = &followUpEnqueueCanceller{
		Store:  h.store,
		cancel: cancel,
	}
	h.mgr.links = &followUpReadFailure{Store: h.links}
	_, err := h.mgr.SendToChild(ctx, root, child, "", "follow-up before cancelled read")
	require.ErrorIs(t, err, assert.AnError)
	pending, err := h.store.ListPending(h.ctx, child)
	require.NoError(t, err)
	assert.Empty(t, pending)
}

func TestSendToChild_CancelsItsInputWhenCancellationPreventsStart(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	child := h.createChild(root, subagent.Link{TaskCallID: "cancel-before-start"})
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	h.mgr.store = &followUpEnqueueCanceller{
		Store:  h.store,
		cancel: cancel,
	}
	_, err := h.mgr.SendToChild(ctx, root, child, "", "follow-up before cancelled start")
	require.ErrorIs(t, err, context.Canceled)
	pending, err := h.store.ListPending(h.ctx, child)
	require.NoError(t, err)
	assert.Empty(t, pending)
	assert.False(t, h.mgr.HasActiveLoop(child))
}

func TestSendToChild_KeepsItsInputWhenTheCancelledCallSucceeds(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	child := h.createChild(root, subagent.Link{
		TaskCallID: "successful-cancelled-follow-up",
		State:      sessionwire.SubagentStateStopped,
	})
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, child, sessionwire.SessionStatusStopped))
	for i := range maxChildren {
		parent := int64(10_000 + i)
		require.True(t, h.mgr.runners.tryAdmit(true, parent))
		defer h.mgr.runners.release(true, parent)
	}
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	h.mgr.store = &followUpEnqueueCanceller{
		Store:  h.store,
		cancel: cancel,
	}
	_, err := h.mgr.SendToChild(ctx, root, child, "", "successful queued follow-up")
	require.NoError(t, err)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	pending, err := h.store.ListPending(h.ctx, child)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, "successful queued follow-up", pending[0].RawContent)
	assert.True(t, h.mgr.WaitingForAdmission(child))
}

func (s *followUpEnqueueCanceller) Enqueue(
	ctx context.Context,
	input sessionstore.Input,
) (*sessionstore.Enqueued, error) {
	queued, err := s.Store.Enqueue(ctx, input)
	s.cancel()
	return queued, err
}

func (s *followUpReadFailure) GetLink(ctx context.Context, id int64) (*subagent.Link, error) {
	s.reads++
	if s.reads == 2 {
		return nil, assert.AnError
	}
	return s.Store.GetLink(ctx, id)
}
