package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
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
	collector.waitMessage(parentID, "parent continues after stop")
	link := h.linkByCall(parentID, taskCallID)
	require.NotNil(t, link)
	stopResult := lastToolResultContent(h.messages(parentID), "stop_subagent")
	stopPrefix := fmt.Sprintf("[stop subagent #%d]\nStopped subagent #%d: whatever it was running",
		link.ChildID, link.ChildID)
	require.True(t, strings.HasPrefix(stopResult, stopPrefix), "stop result: %q", stopResult)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(link.ChildID).Status)
	assert.Equal(t, sessionwire.SubagentStateStopped, link.State)
	assert.False(t, link.Blocking)
	assert.False(t, h.mgr.HasActiveLoop(link.ChildID))
	assert.NotContains(
		t,
		[]sessionwire.SessionStatus{sessionwire.SessionStatusStopped, sessionwire.SessionStatusStopping},
		h.session(parentID).Status,
	)
	assert.Zero(t, h.parentDeliveries(parentID, link.ChildID))
	h.requireRoundsAgree(link.ChildID)
	stopped := h.subagentOf(parentID, link.ChildID).Rounds
	require.Len(t, stopped, 1)
	assert.Equal(t, controllerapi.RoundEndStopped, stopped[0].End)
	assert.Nil(t, stopped[0].DeliveredAt, "a stopped round delivers nothing")
	assert.Zero(t, stopped[0].ToOutputID)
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
	h.followUp(link.ParentID, link.ChildID, "CHILD_RESUMED continue")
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
		Model: "fake-model", TaskCallID: "child", State: sessionwire.SubagentStateRunning, Blocking: foreground,
	})
	require.NoError(t, err)
	grandchild, err := h.mgr.links.Create(h.ctx, subagent.Create{
		ProjectID: h.projectID, ParentID: child, RootID: root,
		Model: "fake-model", TaskCallID: "grandchild", State: sessionwire.SubagentStateRunning, Blocking: true,
	})
	require.NoError(t, err)
	return h, root, child, grandchild
}

func TestStopChildStopsItsSubtreeAndLeavesTheParentRunning(t *testing.T) {
	h, root, child, grandchild := stopChildFixture(t, false)
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: child, Source: sessionwire.InputSourceAgent, Content: "queued follow-up",
	})
	require.NoError(t, err)
	result, err := h.mgr.StopChild(h.ctx, root, child)
	require.NoError(t, err)
	assert.Equal(
		t,
		sessionwire.SubagentStop{ChildID: child, State: sessionwire.SubagentStateRunning, Changed: true},
		result,
	)
	for _, id := range []int64{child, grandchild} {
		assert.Equal(t, sessionwire.SessionStatusStopped, h.session(id).Status)
		assert.Equal(t, sessionwire.SubagentStateStopped, h.link(id).State)
		assert.False(t, h.link(id).Blocking)
	}
	assert.Equal(t, sessionwire.SessionStatusActive, h.session(root).Status)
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
		want   string
	}{
		{
			parent: other,
			child:  child,
			want:   fmt.Sprintf("subagent %d not found", child),
		},
		{
			parent: root,
			child:  grandchild,
			want: fmt.Sprintf(
				"subagent #%d was not started by this session; you can stop only subagents you launched with task",
				grandchild,
			),
		},
		{
			parent: child,
			child:  child,
			want:   fmt.Sprintf("subagent %d not found", child),
		},
	} {
		_, err := h.mgr.StopChild(h.ctx, tc.parent, tc.child)
		require.EqualError(t, err, tc.want)
	}
	_, err := h.mgr.StopChild(h.ctx, root, 999999)
	require.EqualError(t, err, "subagent 999999 not found")
	for _, id := range []int64{child, grandchild} {
		assert.Equal(t, sessionwire.SessionStatusActive, h.session(id).Status)
		assert.Equal(t, sessionwire.SubagentStateRunning, h.link(id).State)
	}
}

func TestStopChildRefusesAnotherTreeBeforeWaitingForItsFence(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	caller := h.createRoot(nil)
	otherRoot := h.createRoot(nil)
	child := h.createChild(otherRoot, subagent.Link{
		TaskCallID: "foreign-child",
		Depth:      1,
		State:      sessionwire.SubagentStateRunning,
	})
	before := *h.link(child)
	agent := h.mgr.agents.of(caller)
	unlock, err := h.mgr.trees.lock(h.ctx, otherRoot)
	require.NoError(t, err)
	defer unlock()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	_, err = agent.StopChild(ctx, caller, child)
	require.EqualError(t, err, fmt.Sprintf("subagent %d not found", child))
	require.NoError(t, ctx.Err())
	assert.Equal(t, before, *h.link(child))
}

func TestStopChildFinishedIsANoOp(t *testing.T) {
	for _, state := range []sessionwire.SubagentState{
		sessionwire.SubagentStateCompleted, sessionwire.SubagentStateError, sessionwire.SubagentStateKilled, sessionwire.SubagentStateStopped,
	} {
		t.Run(string(state), func(t *testing.T) {
			h, root, child, _ := stopChildFixture(t, false)
			h.setLinkState(child, state, "")
			require.NoError(t, h.store.UpdateSessionStatus(h.ctx, child, sessionwire.SessionStatus(state)))
			status := h.session(child).Status
			result, err := h.mgr.StopChild(h.ctx, root, child)
			require.NoError(t, err)
			assert.Equal(t, sessionwire.SubagentStop{ChildID: child, State: state}, result)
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
	assert.Equal(t, sessionwire.SessionStatusActive, h.session(child).Status)
	assert.Equal(t, sessionwire.SubagentStateRunning, h.link(child).State)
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
	h.waitProcess(id, sessionwire.ProcessStateCancelled)
	assert.Zero(t, h.processInputs(id))
	assert.Equal(t, sessionwire.SubagentStateStopped, h.link(link.ChildID).State)
	assert.Zero(t, h.parentDeliveries(parentID, link.ChildID))
	assert.NotContains(
		t,
		[]sessionwire.SessionStatus{sessionwire.SessionStatusStopped, sessionwire.SessionStatusStopping},
		h.session(parentID).Status,
	)
}

// /stop under a foreground task settles the call once; later input answers from it and never wakes the child.
func TestScenario_StopOnForegroundTaskSettlesOnceForNewInputOrRestart(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(map[bool]string{false: "same daemon", true: "after restart"}[restart], func(t *testing.T) {
			runs := filepath.Join(t.TempDir(), "runs")
			holding, release := make(chan struct{}), make(chan struct{})
			defer close(release)
			var holdOnce sync.Once
			var childCalls, staleRootCalls atomic.Int64
			var mu sync.Mutex
			var followUp []llmwire.Message
			respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
				switch {
				case hasUserContaining(msgs, "CHILD_FG"):
					childCalls.Add(1)
					if !hasToolResultFor(msgs, "bash") {
						command := "echo run >> '" + runs + "'"
						return callReply("child-bash", "bash", `{"command":`+mustQuoteJSON(command)+`}`)
					}
					holdOnce.Do(func() { close(holding) })
					<-release
					return textReply("child must never finish")
				case hasUserContaining(msgs, "what happened?"):
					mu.Lock()
					if followUp == nil {
						followUp = slices.Clone(msgs)
					}
					mu.Unlock()
					return textReply("fresh answer")
				case hasToolResultFor(msgs, tool.IDTask):
					staleRootCalls.Add(1)
					return textReply("continued without new input")
				}
				return callReply(taskCallID, tool.IDTask,
					`{"prompt":"CHILD_FG hold","description":"hold","subagent_type":"general"}`)
			}
			h := newHarness(t, harnessOptions{dbPath: filepath.Join(t.TempDir(), "fg-stop.db"), respond: respond})
			rootID, link := parkOnBlockingChild(t, h)
			h.waitUntil("child inside its second model call", func() bool {
				select {
				case <-holding:
					return true
				default:
					return false
				}
			})
			stopped := make(chan error, 1)
			go func() { stopped <- h.mgr.sendToSession(h.ctx, rootID, "/stop") }()
			select {
			case err := <-stopped:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("/stop did not return")
			}
			h.waitUntil("whole tree stopped", func() bool {
				return h.session(rootID).Status == sessionwire.SessionStatusStopped &&
					h.session(link.ChildID).Status == sessionwire.SessionStatusStopped &&
					!h.mgr.HasActiveLoop(rootID) && !h.mgr.HasActiveLoop(link.ChildID)
			})
			parked := h.link(link.ChildID)
			require.NotNil(t, parked)
			assert.Equal(t, sessionwire.SubagentStateStopped, parked.State)
			assert.False(t, parked.Blocking)
			root := h.messages(rootID)
			require.NoError(t, llmtest.ValidateToolPairing(root))
			settled := toolResultForCallID(root, taskCallID)
			require.NotNil(t, settled, "stop settles the pending task call")
			assert.Equal(t, "Stopped by user.", settled.Content)
			for _, id := range []int64{rootID, link.ChildID} {
				h.requireInboxDrained(id)
			}

			d := h
			if restart {
				d = h.restart(nil)
				require.NoError(t, d.mgr.Start(d.ctx))
				d.resume()
			}
			d.say(rootID, "what happened?")
			d.waitAnswer(rootID, "fresh answer")
			mu.Lock()
			request := followUp
			mu.Unlock()
			require.NoError(t, llmtest.ValidateToolPairing(request))
			settledAt := slices.IndexFunc(request, func(m llmwire.Message) bool {
				return m.Role == llmwire.RoleTool && m.ToolCallID == taskCallID
			})
			askedAt := slices.IndexFunc(request, func(m llmwire.Message) bool {
				return m.Role == llmwire.RoleUser && strings.Contains(m.Content, "what happened?")
			})
			require.GreaterOrEqual(t, settledAt, 0, "the new activation's request carries the settled task call")
			assert.Equal(t, "Stopped by user.", request[settledAt].Content)
			assert.Greater(t, askedAt, settledAt, "the new message follows the settled call")
			final := d.messages(rootID)
			require.NoError(t, llmtest.ValidateToolPairing(final))
			assert.Equal(t, 1, countAssistantToolCallsFor(final, tool.IDTask), "the stopped task is never re-executed")
			assert.Equal(t, 1, countToolResultsFor(final, tool.IDTask))
			assert.NotContains(
				t,
				[]sessionwire.SessionStatus{sessionwire.SessionStatusStopped, sessionwire.SessionStatusStopping},
				d.session(rootID).Status,
			)
			assert.Zero(t, staleRootCalls.Load(), "the stopped root waits for new input")

			assert.Never(t, func() bool {
				current, err := d.links.GetLink(d.ctx, link.ChildID)
				return err != nil || current == nil || current.State != sessionwire.SubagentStateStopped ||
					current.DeliveredAt != 0 || childCalls.Load() != 2 || d.mgr.HasActiveLoop(link.ChildID)
			}, 300*time.Millisecond, 10*time.Millisecond, "the stopped child stays parked")
			assert.Equal(t, sessionwire.SessionStatusStopped, d.session(link.ChildID).Status)
			child := d.messages(link.ChildID)
			require.NoError(t, llmtest.ValidateToolPairing(child))
			assert.Equal(t, 1, countAssistantToolCallsFor(child, "bash"))
			assert.Equal(t, 1, countToolResultsFor(child, "bash"))
			assert.Empty(t, lastAssistantTextDTO(child), "the cancelled child turn is never committed")
			ran, err := os.ReadFile(runs)
			require.NoError(t, err)
			assert.Equal(t, "run\n", string(ran), "the child's pre-stop command is never replayed")
			assert.Zero(t, d.parentDeliveries(rootID, link.ChildID))
		})
	}
}
