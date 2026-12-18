package daemon

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

const getSubagentResultID = "get_subagent_result"

type scopeTree struct {
	root, child, sibling, grandchild, otherRoot, otherChild int64
}

func TestHarnessScenario_RootCannotReachAnotherRootsSubagent(t *testing.T) {
	var victim atomic.Int64
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		id := strconv.FormatInt(victim.Load(), 10)
		switch {
		case !hasUserContaining(messages, "PROBE_OTHER_TREE"):
			return textReply("victim ran")
		case hasToolResultFor(messages, getSubagentResultID):
			return textReply("probe done")
		case hasToolResultFor(messages, tool.IDSendToSubagent):
			return callReply("probe-read", getSubagentResultID, `{"id":`+id+`}`)
		}
		return callReply("probe-send", tool.IDSendToSubagent, `{"id":`+id+`,"message":"INTRUDER"}`)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	otherProject := testProject(t, h.store, t.TempDir())
	victimRoot := sessionstoretest.BareRoot(t, h.db, otherProject, "fake-model", "", nil)
	victimID := createBackgroundChild(t, h.mgr, otherProject, victimRoot)
	stopScopeLink(t, h, victimID)
	victim.Store(victimID)
	before := *h.link(victimID)

	attacker := h.send("PROBE_OTHER_TREE guess an id", nil)
	h.waitAnswer(attacker, "probe done")

	messages := h.messages(attacker)
	for callID, want := range map[string]string{
		"probe-send": "Error: execute tool send_to_subagent: send to subagent: subagent %d not found",
		"probe-read": "Error: execute tool get_subagent_result: get subagent result: subagent %d not found",
	} {
		result := toolResultForCallID(messages, callID)
		require.NotNil(t, result, callID)
		assert.Equal(t, fmt.Sprintf(want, victimID), result.Content)
	}
	assert.Equal(t, before, *h.link(victimID))
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(victimID).Status)
	assert.False(t, h.mgr.HasActiveLoop(victimID))
	assert.Empty(t, h.messages(victimID))
	_, err := h.store.PeekPending(h.ctx, victimID)
	require.ErrorIs(t, err, sessionstore.ErrNoPendingInput)
}

func TestSubagentToolsReachOnlyTheCallersDescendants(t *testing.T) {
	h, tr := subagentScopeFixture(t)
	// Parked children keep accepted follow-ups observable in the inbox.
	for i := range maxChildren {
		require.True(t, h.mgr.runners.tryAdmit(true, int64(10_000+i)))
		defer h.mgr.runners.release(true, int64(10_000+i))
	}
	targets := []int64{tr.child, tr.sibling, tr.grandchild, tr.otherChild}
	links := make(map[int64]subagent.Link, len(targets))
	statuses := make(map[int64]sessionwire.SessionStatus, len(targets))
	for _, id := range targets {
		links[id], statuses[id] = *h.link(id), h.session(id).Status
	}

	for _, tc := range []struct {
		name           string
		caller, target int64
	}{
		{name: "another root's stopped subagent in another project", caller: tr.root, target: tr.otherChild},
		{name: "another root reaching a child", caller: tr.otherRoot, target: tr.child},
		{name: "another root reaching a grandchild", caller: tr.otherRoot, target: tr.grandchild},
		{name: "a sibling", caller: tr.child, target: tr.sibling},
		{name: "the other sibling", caller: tr.sibling, target: tr.child},
		{name: "its parent", caller: tr.grandchild, target: tr.child},
		{name: "its parent's other child", caller: tr.grandchild, target: tr.sibling},
		{name: "a sibling's child", caller: tr.sibling, target: tr.grandchild},
		{name: "itself", caller: tr.child, target: tr.child},
		{name: "an unknown id", caller: tr.root, target: 999999},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ownerTool(t, h, tc.caller, tool.IDSendToSubagent).Execute(h.ctx, scopeParams(tc.target))
			require.EqualError(t, err, fmt.Sprintf("send to subagent: subagent %d not found", tc.target))
			_, err = ownerTool(t, h, tc.caller, getSubagentResultID).Execute(h.ctx, scopeParams(tc.target))
			require.EqualError(t, err, fmt.Sprintf("get subagent result: subagent %d not found", tc.target))
		})
	}
	for _, id := range targets {
		assert.Equal(t, links[id], *h.link(id))
		assert.Equal(t, statuses[id], h.session(id).Status)
		_, err := h.store.PeekPending(h.ctx, id)
		require.ErrorIs(t, err, sessionstore.ErrNoPendingInput)
	}

	ownChild := "Follow-up durably accepted for subagent session #%d. " +
		"Its next result will arrive automatically in a new turn; do not poll. " +
		"Do not poll with sleep, schedule, or get_subagent_result. " +
		"Do not poll with tools; continue only useful independent work. " +
		"When no useful independent work remains, briefly report what is still running and end the response"
	for _, tc := range []struct {
		caller, target int64
		output         string
	}{
		{caller: tr.root, target: tr.child, output: fmt.Sprintf(ownChild, tr.child)},
		{caller: tr.root, target: tr.grandchild, output: fmt.Sprintf(
			"Message queued for subagent #%d. Its result goes to its parent #%d, not to you; #%d reports to you as usual.",
			tr.grandchild, tr.child, tr.child,
		)},
		{caller: tr.child, target: tr.grandchild, output: fmt.Sprintf(ownChild, tr.grandchild)},
	} {
		res, err := ownerTool(t, h, tc.caller, getSubagentResultID).Execute(h.ctx, scopeParams(tc.target))
		require.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("subagent #%d: spawned", tc.target), res.Title)
		res, err = ownerTool(t, h, tc.caller, tool.IDSendToSubagent).Execute(h.ctx, scopeParams(tc.target))
		require.NoError(t, err)
		assert.Equal(t, tc.output, res.Output)
	}
	for id, want := range map[int64]int{tr.child: 1, tr.grandchild: 2} {
		pending, err := h.store.ListPending(h.ctx, id)
		require.NoError(t, err)
		assert.Len(t, pending, want)
	}
}

func subagentScopeFixture(t *testing.T) (*harness, scopeTree) {
	t.Helper()
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	tr := scopeTree{root: h.createRoot(nil)}
	tr.child = createBackgroundChild(t, h.mgr, h.projectID, tr.root)
	tr.sibling = createBackgroundChild(t, h.mgr, h.projectID, tr.root)
	tr.grandchild = createBackgroundChild(t, h.mgr, h.projectID, tr.child)
	otherProject := testProject(t, h.store, t.TempDir())
	tr.otherRoot = sessionstoretest.BareRoot(t, h.db, otherProject, "fake-model", "", nil)
	tr.otherChild = createBackgroundChild(t, h.mgr, otherProject, tr.otherRoot)
	stopScopeLink(t, h, tr.sibling)
	stopScopeLink(t, h, tr.otherChild)
	return h, tr
}

func stopScopeLink(t *testing.T, h *harness, childID int64) {
	t.Helper()
	h.setLinkState(childID, sessionwire.SubagentStateStopped, "")
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, childID, sessionwire.SessionStatusStopped))
}

func ownerTool(t *testing.T, h *harness, callerID int64, id string) tool.Tool {
	t.Helper()
	agent := h.mgr.agents.of(sessionRootID(h.session(callerID)))
	for _, candidate := range []tool.Tool{
		builtin.NewGetSubagentResultTool(agent, callerID),
		builtin.NewSendToSubagentTool(agent, callerID),
	} {
		if candidate.ID() == id {
			return candidate
		}
	}
	require.FailNow(t, "owner tool missing", "session %d has no %s", callerID, id)
	return nil
}

func scopeParams(target int64) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"id":%d,"message":"INTRUDER"}`, target))
}
