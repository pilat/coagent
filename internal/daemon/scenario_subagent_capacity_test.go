package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AWorkingBackgroundSubagentWaitsForCapacity(t *testing.T) {
	const followUp = "CAPACITY_FOLLOW_UP keep this message"

	script := newBackgroundChildScript(t)
	script.background = true
	h, root := script.start(t)
	link := h.waitChildYield(root)
	h.waitUntil("parent yield", func() bool { return !h.mgr.HasActiveLoop(root) })
	require.False(t, link.Blocking)
	require.Positive(t, h.session(link.ChildID).Iteration)
	beforeCalls := script.childCalls.Load()
	held := 0
	for h.mgr.runners.tryAdmit(true, int64(40_000+held)) {
		held++
	}
	defer func() {
		for i := range held {
			h.mgr.runners.release(true, int64(40_000+i))
		}
	}()
	require.Equal(t, maxChildren, held)
	script.releaseSearch(t)
	h.waitUntil("background wake reaches admission", func() bool {
		return h.queueLen() == 1 || h.link(link.ChildID).Terminal()
	})
	h.followUp(root, link.ChildID, followUp)
	pending, err := h.store.ListPending(h.ctx, link.ChildID)
	require.NoError(t, err)
	require.Len(t, pending, 2, "queued follow-up must stay pending while capacity is full")
	assert.Equal(t, sessionwire.InputSourceProcess, pending[0].Source)
	assert.Equal(t, sessionwire.InputSourceAgent, pending[1].Source)
	assert.Equal(t, followUp, pending[1].RawContent)
	assert.Equal(t, sessionwire.InputStatePending, pending[1].State)
	require.False(t, h.link(link.ChildID).Terminal(), "a working background subagent must queue at full capacity")
	assert.Equal(t, link.State, h.link(link.ChildID).State)
	assert.Zero(t, h.link(link.ChildID).DeliveredAt)
	assert.Equal(t, beforeCalls, script.childCalls.Load())
	assert.False(t, h.mgr.HasActiveLoop(link.ChildID))
	assert.Zero(t, h.parentDeliveries(root, link.ChildID))
	h.requireRoundsAgree(link.ChildID)
	for i := range held {
		h.mgr.runners.release(true, int64(40_000+i))
	}
	held = 0
	h.mgr.drain(h.ctx)
	h.waitParentAnswer(root)
	assertOneChildResult(t, h, root, link, "final report with search")
	assert.Equal(t, 1, countUserCompletions(h.messages(link.ChildID), followUp))
	assert.Zero(t, h.queueLen())
	h.requireInboxDrained(link.ChildID)
	h.requireRoundsAgree(link.ChildID)
}
