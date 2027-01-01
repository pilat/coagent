package daemon

import (
	"database/sql"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type endedSubagentFixture struct {
	h      *harness
	root   int64
	middle int64
	leaf   int64
}

type endedSubagentCase struct {
	name        string
	command     string
	middleReply *llmwire.Response
	wantState   sessionwire.SubagentState
}

func TestScenario_KillEndsWhatRunsBelowAnEndedSubagent(t *testing.T) {
	for _, tt := range endedSubagentCases() {
		t.Run(tt.name, func(t *testing.T) {
			fixture := heldDescendantBelowEndedSubagent(t, tt.middleReply)
			h := fixture.h
			before := *h.link(fixture.middle)
			middleSession := h.session(fixture.middle)
			require.Equal(t, tt.wantState, before.State)
			require.True(t, h.mgr.HasActiveLoop(fixture.leaf))

			current := fixture.root
			if tt.command == "/clear" {
				current = clearScenarioRoot(t, h, fixture.root)
				h.reply(current, "answer after clear", "root awake")
			} else {
				h.say(fixture.root, tt.command)
			}

			fixture.assertDescendantDead(t)
			fixture.assertEndedSubagentPreserved(t, before, middleSession, current)
		})
	}
}

func TestScenario_AnInterruptedKillEndsWhatRunsBelowAnEndedSubagent(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	middle := h.createChild(root, subagent.Link{TaskCallID: "middle"})
	require.NoError(t, seedTerminalChild(h.ctx, h.store, middle,
		sessionwire.SubagentStateCompleted, "middle finished", sessionwire.SubagentOutcomeCompleted))

	won, err := h.links.DeliverBackgroundCompletion(h.ctx, *h.link(middle), 0)
	require.NoError(t, err)
	require.True(t, won)

	before := *h.link(middle)
	leaf := h.createChild(middle, subagent.Link{TaskCallID: "leaf"})
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, root, sessionwire.SessionStatusTerminating))

	require.NoError(t, h.mgr.Start(h.ctx))

	assert.NotNil(t, h.session(root).KilledAt)
	assert.NotNil(t, h.session(leaf).KilledAt)
	assert.Equal(t, sessionwire.SubagentStateKilled, h.link(leaf).State)
	assert.Equal(t, before, *h.link(middle))
	h.requireRoundsAgree(middle)
	h.requireRoundsAgree(leaf)
}

func TestKillDescendants_ReachesBelowEveryEndedLink(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	completed := h.createChild(root, subagent.Link{
		TaskCallID: "completed",
		Blocking:   true,
	})
	require.NoError(t, seedTerminalChild(h.ctx, h.store, completed,
		sessionwire.SubagentStateCompleted, "completed result", sessionwire.SubagentOutcomeCompleted))

	failed := h.createChild(completed, subagent.Link{TaskCallID: "failed"})
	require.NoError(t, seedTerminalChild(h.ctx, h.store, failed,
		sessionwire.SubagentStateError, "failed result", sessionwire.SubagentOutcomeError))

	stopped := h.createChild(failed, subagent.Link{TaskCallID: "stopped"})
	require.NoError(t, h.links.MarkLinkStopped(h.ctx, stopped))

	running := h.createChild(stopped, subagent.Link{
		TaskCallID: "running",
		State:      sessionwire.SubagentStateRunning,
	})
	beforeCompleted := *h.link(completed)
	beforeFailed := *h.link(failed)
	require.NoError(t, h.store.WithTx(h.ctx, func(tx *sql.Tx) error {
		return sessionstore.MarkSessionKilledTx(h.ctx, tx, root)
	}))

	h.mgr.killDescendants(h.ctx, root)

	for _, id := range []int64{stopped, running} {
		assert.Equal(t, sessionwire.SubagentStateKilled, h.link(id).State)
		assert.NotNil(t, h.session(id).KilledAt)
		h.requireRoundsAgree(id)
	}

	assert.Equal(t, beforeCompleted, *h.link(completed))

	afterFailed := *h.link(failed)
	assert.Positive(t, afterFailed.DeliveredAt)
	beforeFailed.DeliveredAt = afterFailed.DeliveredAt
	assert.Equal(t, beforeFailed, afterFailed)

	h.requireInboxDrained(completed)
	h.requireRoundsAgree(completed)
	h.requireRoundsAgree(failed)
}

func endedSubagentCases() []endedSubagentCase {
	return []endedSubagentCase{
		{
			name:        "completed/kill",
			command:     "/kill",
			middleReply: textReply("middle finished"),
			wantState:   sessionwire.SubagentStateCompleted,
		},
		{
			name:        "completed/clear",
			command:     "/clear",
			middleReply: textReply("middle finished"),
			wantState:   sessionwire.SubagentStateCompleted,
		},
		{
			name:        "failed/kill",
			command:     "/kill",
			middleReply: &llmwire.Response{FinishType: llmwire.FinishUnknown},
			wantState:   sessionwire.SubagentStateError,
		},
		{
			name:        "failed/clear",
			command:     "/clear",
			middleReply: &llmwire.Response{FinishType: llmwire.FinishUnknown},
			wantState:   sessionwire.SubagentStateError,
		},
	}
}

func heldDescendantBelowEndedSubagent(t *testing.T, middleReply *llmwire.Response) endedSubagentFixture {
	t.Helper()
	middleEntered := make(chan struct{})
	middleRelease := make(chan struct{})
	leafEntered := make(chan struct{})
	leafRelease := make(chan struct{})
	respond := endedSubagentReplies(middleEntered, middleRelease, leafEntered, leafRelease, middleReply)
	h := newHarness(t, harnessOptions{respond: respond})
	t.Cleanup(func() {
		closeOnce(middleRelease)
		closeOnce(leafRelease)
	})
	root := h.createRoot(nil)
	h.startInboxWake()

	middle, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  root,
		AgentType: "general",
		Prompt:    "MIDDLE_WORK",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, middleEntered, "middle model call")

	leaf, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
		ParentID:  middle.ChildID,
		AgentType: "general",
		Prompt:    "LEAF_WORK",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, leafEntered, "leaf model call")

	closeOnce(middleRelease)
	h.waitDelivered(middle.ChildID)
	h.waitAnswer(root, "root awake")
	h.waitUntil("root consumed middle completion", func() bool {
		return countSubagentCompletions(h.messages(root), middle.ChildID) == 1 && !h.mgr.HasActiveLoop(root)
	})
	h.waitUntil("middle runner gone", func() bool { return !h.mgr.HasActiveLoop(middle.ChildID) })

	return endedSubagentFixture{
		h:      h,
		root:   root,
		middle: middle.ChildID,
		leaf:   leaf.ChildID,
	}
}

func endedSubagentReplies(
	middleEntered chan struct{},
	middleRelease chan struct{},
	leafEntered chan struct{},
	leafRelease chan struct{},
	middleReply *llmwire.Response,
) func(string, []llmwire.Message) *llmwire.Response {
	var middleOnce sync.Once
	var leafOnce sync.Once
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "LEAF_WORK") {
			leafOnce.Do(func() { close(leafEntered) })
			<-leafRelease
			return textReply("leaf finished")
		}
		if hasUserContaining(messages, "MIDDLE_WORK") {
			middleOnce.Do(func() { close(middleEntered) })
			<-middleRelease
			return middleReply
		}
		return textReply("root awake")
	}
}

func (f endedSubagentFixture) assertDescendantDead(t *testing.T) {
	t.Helper()
	h := f.h
	assert.NotNil(t, h.session(f.root).KilledAt)
	assert.False(t, h.mgr.HasActiveLoop(f.leaf))
	assert.NotNil(t, h.session(f.leaf).KilledAt)
	assert.Equal(t, sessionwire.SubagentStateKilled, h.link(f.leaf).State)
	h.requireRoundsAgree(f.leaf)
	assert.Nil(t, h.treeAgent(f.root))

	running, err := h.links.ListRunningChildLinks(h.ctx)
	require.NoError(t, err)
	assert.Empty(t, running)
}

func (f endedSubagentFixture) assertEndedSubagentPreserved(
	t *testing.T,
	before subagent.Link,
	middleSession *sessionwire.SessionRecord,
	current int64,
) {
	t.Helper()
	h := f.h
	assert.Equal(t, before, *h.link(f.middle))
	assert.Equal(t, middleSession, h.session(f.middle))
	assert.Equal(t, 1, countSubagentCompletions(h.messages(f.root), f.middle))
	assert.Zero(t, countSubagentCompletions(h.messages(f.middle), f.leaf))
	assert.Zero(t, countSubagentCompletions(h.messages(current), f.leaf))

	for _, id := range []int64{f.root, f.middle, f.leaf} {
		h.requireInboxDrained(id)
	}
	h.requireRoundsAgree(f.middle)
}
