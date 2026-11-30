package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
)

func TestHarnessScenario_ParentStopsRunningBackgroundSubagent(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	release := filepath.Join(dir, "release")
	deadline := time.Now().Add(10 * time.Second)
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		switch {
		case hasUserContaining(messages, "CHILD_RESUMED"):
			return textReply("child resumed answer")
		case hasUserContaining(messages, "CHILD_STOP_TARGET"):
			if countAssistantToolCallsFor(messages, "bash") > 0 {
				return textReply("child continued unexpectedly")
			}
			command := `touch '` + started + `'; while [ ! -e '` + release + `' ]; do sleep 0.05; done; echo released`
			return callReply("child-hold", "bash", `{"command":"`+command+`"}`)
		case hasUserContaining(messages, "<subagent_completion>"):
			return textReply("resumed child delivered")
		case hasToolResultFor(messages, "stop_subagent"):
			return textReply("parent continues after stop")
		case hasToolResultFor(messages, tool.IDTask):
			for time.Now().Before(deadline) {
				if _, err := os.Stat(started); err == nil {
					_, after, _ := strings.Cut(lastToolResultContent(messages, tool.IDTask), "subagent_id: ")
					id, _, _ := strings.Cut(after, "\n")
					return callReply("stop-child", "stop_subagent", `{"id":`+id+`}`)
				}
				time.Sleep(10 * time.Millisecond)
			}
			return textReply("child never started")
		}
		return callReply(taskCallID, tool.IDTask,
			`{"prompt":"CHILD_STOP_TARGET hold","description":"hold","subagent_type":"general","background":true}`)
	}
	h := newHarness(t, harnessOptions{respond: respond})
	collector := h.collect()
	parentID := h.send("start and stop a background child", nil)
	collector.waitMessage(parentID, "parent continues after stop", tool.InTurnWaitLimit+5*time.Second)
	link := h.linkByCall(parentID, taskCallID)
	require.NotNil(t, link)
	stopResult := lastToolResultContent(h.messages(parentID), "stop_subagent")
	stopPrefix := fmt.Sprintf("[stop subagent #%d]\nStopped subagent #%d: whatever it was running",
		link.ChildID, link.ChildID)
	require.True(t, strings.HasPrefix(stopResult, stopPrefix), "stop result: %q", stopResult)
	assert.Equal(t, sessionstore.SessionStatusStopped, h.session(link.ChildID).Status)
	assert.Equal(t, subagent.StateStopped, link.State)
	assert.False(t, link.Blocking)
	assert.False(t, h.mgr.HasActiveLoop(link.ChildID))
	assert.NotContains(
		t,
		[]sessionstore.SessionStatus{sessionstore.SessionStatusStopped, sessionstore.SessionStatusStopping},
		h.session(parentID).Status,
	)
	assert.Zero(t, h.parentDeliveries(parentID, link.ChildID))
	childMessages := h.messages(link.ChildID)
	require.NoError(t, llmtest.ValidateToolPairing(childMessages))
	results := 0
	for _, message := range childMessages {
		if message.Role == llmwire.RoleTool && message.ToolCallID == "child-hold" {
			results++
			assert.NotContains(t, message.Content, "released")
		}
	}
	assert.Equal(t, 1, results)
	h.waitAnswer(parentID, "")
	require.NoError(t, h.mgr.SendToChild(h.ctx, link.ChildID, "CHILD_RESUMED continue"))
	collector.waitMessage(parentID, "resumed child delivered")
	collector.waitIdleAfter(parentID, "resumed child delivered")
	assert.True(t, hasUserContaining(h.messages(link.ChildID), "CHILD_STOP_TARGET"))
	assert.Greater(t, h.link(link.ChildID).ActivationSeq, link.ActivationSeq)
	assertHarnessTrace(t, h, "stop_subagent_running_child.json", collector.snapshot(), parentID)
}

func stopChildFixture(t *testing.T, foreground bool) (*harness, int64, int64, int64) {
	t.Helper()
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	root := h.createRoot(nil)
	child, err := h.mgr.links.Create(h.ctx, subagent.Create{
		ProjectID: h.projectID, ParentID: root, RootID: root,
		Model: "fake-model", TaskCallID: "child", State: subagent.StateRunning, Blocking: foreground,
	})
	require.NoError(t, err)
	grandchild, err := h.mgr.links.Create(h.ctx, subagent.Create{
		ProjectID: h.projectID, ParentID: child, RootID: root,
		Model: "fake-model", TaskCallID: "grandchild", State: subagent.StateRunning, Blocking: true,
	})
	require.NoError(t, err)
	return h, root, child, grandchild
}

func TestStopChildStopsItsSubtreeAndLeavesTheParentRunning(t *testing.T) {
	h, root, child, grandchild := stopChildFixture(t, false)
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: child, Source: sessionstore.InputSourceAgent, Content: "queued follow-up",
	})
	require.NoError(t, err)
	result, err := h.mgr.StopChild(h.ctx, root, child)
	require.NoError(t, err)
	assert.Equal(t, subagent.Stopped{ChildID: child, State: subagent.StateRunning, Changed: true}, result)
	for _, id := range []int64{child, grandchild} {
		assert.Equal(t, sessionstore.SessionStatusStopped, h.session(id).Status)
		assert.Equal(t, subagent.StateStopped, h.link(id).State)
		assert.False(t, h.link(id).Blocking)
	}
	assert.Equal(t, sessionstore.SessionStatusActive, h.session(root).Status)
	assert.Empty(t, h.mgr.activeSubagentInfos(h.ctx, root), "stopped children are not active work")
	_, err = h.store.PeekPending(h.ctx, child)
	require.ErrorIs(t, err, sessionstore.ErrNoPendingInput)
}

func TestStopChildRefusesSessionsItDidNotLaunch(t *testing.T) {
	h, root, child, grandchild := stopChildFixture(t, false)
	other := h.createRoot(nil)
	for _, tc := range []struct {
		parent int64
		child  int64
	}{
		{parent: other, child: child},
		{parent: root, child: grandchild},
		{parent: child, child: child},
	} {
		_, err := h.mgr.StopChild(h.ctx, tc.parent, tc.child)
		require.EqualError(
			t,
			err,
			fmt.Sprintf(
				"subagent #%d was not started by this session; you can stop only subagents you launched with task",
				tc.child,
			),
		)
	}
	_, err := h.mgr.StopChild(h.ctx, root, 999999)
	require.EqualError(t, err, "subagent 999999 not found")
	for _, id := range []int64{child, grandchild} {
		assert.Equal(t, sessionstore.SessionStatusActive, h.session(id).Status)
		assert.Equal(t, subagent.StateRunning, h.link(id).State)
	}
}

func TestStopChildFinishedIsANoOp(t *testing.T) {
	for _, state := range []subagent.State{
		subagent.StateCompleted, subagent.StateError, subagent.StateKilled, subagent.StateStopped,
	} {
		t.Run(string(state), func(t *testing.T) {
			h, root, child, _ := stopChildFixture(t, false)
			_, err := h.db.ExecContext(h.ctx, "UPDATE subagent_links SET state = ? WHERE child_id = ?", state, child)
			require.NoError(t, err)
			require.NoError(t, h.store.UpdateSessionStatus(h.ctx, child, sessionstore.SessionStatus(state)))
			status := h.session(child).Status
			result, err := h.mgr.StopChild(h.ctx, root, child)
			require.NoError(t, err)
			assert.Equal(t, subagent.Stopped{ChildID: child, State: state}, result)
			assert.Equal(t, status, h.session(child).Status)
			assert.Equal(t, state, h.link(child).State)
		})
	}
}

func TestStopChildRefusesAForegroundTask(t *testing.T) {
	h, root, child, _ := stopChildFixture(t, true)
	_, err := h.mgr.StopChild(h.ctx, root, child)
	require.EqualError(
		t,
		err,
		fmt.Sprintf(
			"subagent #%d is a foreground task this session is waiting on; it ends when that task returns",
			child,
		),
	)
	assert.Equal(t, sessionstore.SessionStatusActive, h.session(child).Status)
	assert.Equal(t, subagent.StateRunning, h.link(child).State)
	assert.True(t, h.link(child).Blocking)
}

func TestHarnessScenario_StopSubagentOverYieldedChildCancelsItsProcess(t *testing.T) {
	script := newBackgroundChildScript(t)
	script.background = true
	h, parentID := script.start(t)
	link := h.waitChildYield(parentID)
	result, err := h.mgr.StopChild(h.ctx, parentID, link.ChildID)
	require.NoError(t, err)
	assert.True(t, result.Changed)
	id, _ := script.processID.Load().(string)
	h.waitProcess(id, backgroundprocess.StateCancelled)
	assert.Zero(t, h.processInputs(id))
	assert.Equal(t, subagent.StateStopped, h.link(link.ChildID).State)
	assert.Zero(t, h.parentDeliveries(parentID, link.ChildID))
	assert.NotContains(
		t,
		[]sessionstore.SessionStatus{sessionstore.SessionStatusStopped, sessionstore.SessionStatusStopping},
		h.session(parentID).Status,
	)
}
