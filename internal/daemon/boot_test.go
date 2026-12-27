package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func TestSettleUnresolvedCallsRecordsOwnedWait(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status sessionwire.SessionStatus
		owned  bool
		want   sessionwire.SessionStatus
	}{
		{name: "active owned sleep", status: sessionwire.SessionStatusActive, owned: true, want: sessionwire.SessionStatusSuspended},
		{name: "active orphan", status: sessionwire.SessionStatusActive, want: sessionwire.SessionStatusActive},
		{name: "error owned sleep", status: sessionwire.SessionStatusError, owned: true, want: sessionwire.SessionStatusError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.createRoot(nil)
			calls, err := json.Marshal([]llmwire.ToolCall{{ID: "owned-sleep", Name: tool.IDSleep}})
			require.NoError(t, err)
			_, err = h.store.Commit(h.ctx, sessionwire.Commit{
				SessionID: root, State: sessionwire.StatePatch{Status: &tc.status},
				Messages: []*transcript.Message{{Role: llmwire.RoleAssistant, ToolCalls: calls}},
			})
			require.NoError(t, err)
			if tc.owned {
				wake := time.Now().Add(time.Hour)
				_, err = h.schedules.AddSchedule(h.ctx, root, "", &wake, "sleep result", false,
					schedule.ScheduleMetadata{ToolCallID: "owned-sleep"})
				require.NoError(t, err)
			}
			owners, err := h.mgr.callOwners(h.ctx, root)
			require.NoError(t, err)
			require.Equal(t, tc.owned, owners["owned-sleep"] == tool.IDSleep)
			require.NoError(t, h.mgr.settleUnresolvedCalls(h.ctx))
			assert.Equal(t, tc.want, h.session(root).Status)
			pending, err := h.store.ListPending(h.ctx, root)
			require.NoError(t, err)
			if tc.owned {
				assert.Empty(t, pending)
			} else {
				require.Len(t, pending, 1)
				assert.Equal(t, "orphan:owned-sleep", pending[0].DeliveryKey)
			}
		})
	}
}

func TestManager_KillTerminatingOnStartup(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store
	factory.nextSess = &mockSession{completeAfter: 50 * time.Millisecond}
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)
	ch.waitState(id, controllerapi.StateIdle)

	// Simulate: Clear set terminating but daemon died before Kill completed
	require.NoError(t, mgr.store.UpdateSessionStatus(context.Background(), id, sessionwire.SessionStatusTerminating))
	require.NoError(t, mgr.Start(ctx))
	rec := h.session(id)
	assert.NotNil(t, rec.KilledAt, "terminating session should be killed on startup")
}

func TestSettleUnresolvedCallsDeduplicatesRepeatedCallID(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, sessions := h.mgr, h.store
	ctx := t.Context()
	projectID := testProject(t, sessions, t.TempDir())
	record := sessionstoretest.BareRoot(t, h.db, projectID, "fake-model", "", nil)
	_, err := sessions.Commit(ctx, sessionwire.Commit{SessionID: record, Messages: []*transcript.Message{
		storedAssistant(`[{"id":"c1","name":"sleep"}]`),
		storedAssistant(`[{"id":"c1","name":"sleep"}]`),
	}})
	require.NoError(t, err)
	require.NoError(t, mgr.settleUnresolvedCalls(ctx))
	pending, err := sessions.ListPending(ctx, record)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, sessionwire.InputSourceCallResult, pending[0].Source)
	assert.Equal(t, "c1", pending[0].Attributes["call_id"])
	assert.Equal(t, tool.IDSleep, pending[0].Attributes["tool_id"])
}

// Only a session that can still ship its transcript needs its calls closed; everything else is parked or gone.
func TestOrphanSweepCandidate(t *testing.T) {
	killedAt := time.Now()
	tests := []struct {
		name string
		rec  *sessionwire.SessionRecord
		want bool
	}{
		{name: "active", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusActive}, want: true},
		{name: "suspended", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusSuspended}, want: true},
		{name: "error", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusError}, want: true},
		{name: "completed", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusCompleted}},
		{name: "stopping", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusStopping}},
		{name: "stopped", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusStopped}},
		{name: "terminating", rec: &sessionwire.SessionRecord{Status: sessionwire.SessionStatusTerminating}},
		{
			name: "killed while suspended",
			rec:  &sessionwire.SessionRecord{Status: sessionwire.SessionStatusSuspended, KilledAt: &killedAt},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, orphanSweepCandidate(tt.rec))
		})
	}
}

// The notice tells the model what it can do next, and the terminal prompt is the
// one case where "ask again" is the whole answer.
func TestOrphanedCallNotice(t *testing.T) {
	assert.Contains(t, orphanedCallNotice(tool.IDConfigEdit), "check the current state")
	assert.Contains(t, orphanedCallNotice(tool.IDConfigEdit), "restarted")
}

func TestStartDoesNotLaunchRecoveryAfterShutdown(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	links := &blockingRecoveryLinks{
		Store: h.mgr.links, entered: make(chan struct{}),
		cancelled: make(chan struct{}), allowReturn: make(chan struct{}),
	}
	close(links.allowReturn)
	h.mgr.links = links
	h.mgr.Shutdown(t.Context(), time.Second)
	require.ErrorIs(t, h.mgr.Start(h.ctx), errDaemonShuttingDown)
	assert.Never(t, func() bool {
		select {
		case <-links.entered:
			return true
		default:
			return false
		}
	}, 50*time.Millisecond, 5*time.Millisecond)
}

func TestStartFinishesInterruptedStopBeforeRecoverySweep(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	ctx := h.ctx
	mgr := h.mgr
	projectID := h.projectID
	parent := h.createRoot(nil)
	childID, err := mgr.links.Create(ctx, subagent.Create{
		ProjectID: projectID, ParentID: parent, RootID: parent,
		Model: "fake-model", TaskCallID: "background", State: sessionwire.SubagentStateRunning,
	})
	require.NoError(t, err)
	outputPath := filepath.Join(t.TempDir(), "stopping.output")
	require.NoError(t, os.WriteFile(outputPath, []byte("partial"), 0o600))
	now := time.Now().UTC()
	require.NoError(t, mgr.processStore.InsertProcess(ctx, sessionwire.Process{
		ID: "stopping-process", SessionID: childID, RootSessionID: parent,
		ToolCallID: "stopping-call", OutputPath: outputPath, CreatedAt: now,
		Deadline: now.Add(time.Minute), AdvertisedAt: &now, State: sessionwire.ProcessStateRunning,
	}))
	require.NoError(t, mgr.store.UpdateSessionStatus(ctx, parent, sessionwire.SessionStatusStopping))
	require.NoError(t, mgr.store.UpdateSessionStatus(ctx, childID, sessionwire.SessionStatusStopping))
	require.NoError(t, mgr.Start(ctx))
	for _, id := range []int64{parent, childID} {
		rec := h.session(id)
		assert.Equal(t, sessionwire.SessionStatusStopped, rec.Status)
	}
	link, err := mgr.links.GetLink(ctx, childID)
	require.NoError(t, err)
	require.NotNil(t, link)
	assert.Equal(t, sessionwire.SubagentStateStopped, link.State)
	process, err := mgr.processStore.GetProcess(ctx, "stopping-process")
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateCancelled, process.State)
	messages, err := mgr.store.LoadActiveMessages(ctx, parent)
	require.NoError(t, err)
	assert.Equal(t, 0, countToolResultsFor(toDTO(messages), "process_event"))
	mgr.Shutdown(t.Context(), 3*time.Second)
}

// TestSweep_CleanRunReportsDone: the healthy path keeps its existing line.
func TestSweep_CleanRunReportsDone(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	parentID := h.createRoot(nil)
	h.createChild(parentID, subagent.Link{TaskCallID: "bg"})
	core, logs := observer.New(zap.InfoLevel)
	ctx := logger.ToContext(h.ctx, zap.New(core))
	h.startInboxWake()
	h.mgr.resumeAfterRestart(ctx, nil)
	assert.Len(t, logs.FilterMessage("sweep_done").All(), 1)
}

func TestStartFinishesInterruptedSubagentStopWithoutStoppingParent(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	parent := h.createRoot(nil)
	childID, err := h.mgr.links.Create(h.ctx, subagent.Create{
		ProjectID: h.projectID, ParentID: parent, RootID: parent,
		Model: "fake-model", TaskCallID: "background", State: sessionwire.SubagentStateRunning,
	})
	require.NoError(t, err)
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, childID, sessionwire.SessionStatusStopping))
	outputPath := filepath.Join(t.TempDir(), "stopping.output")
	require.NoError(t, os.WriteFile(outputPath, []byte("partial"), 0o600))
	now := time.Now().UTC()
	require.NoError(t, h.mgr.processStore.InsertProcess(h.ctx, sessionwire.Process{
		ID: "stopping-child-process", SessionID: childID, RootSessionID: parent,
		ToolCallID: "stopping-call", OutputPath: outputPath, CreatedAt: now,
		Deadline: now.Add(time.Minute), AdvertisedAt: &now, State: sessionwire.ProcessStateRunning,
	}))
	require.NoError(t, h.mgr.Start(h.ctx))
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(childID).Status)
	assert.Equal(t, sessionwire.SubagentStateStopped, h.link(childID).State)
	assert.False(t, h.link(childID).Blocking)
	process, err := h.mgr.processStore.GetProcess(h.ctx, "stopping-child-process")
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateCancelled, process.State)
	assert.Equal(t, sessionwire.SessionStatusActive, h.session(parent).Status)
	h.mgr.Shutdown(t.Context(), 3*time.Second)
}

func storedAssistant(toolCalls string) *transcript.Message {
	return &transcript.Message{Role: "assistant", ToolCalls: []byte(toolCalls)}
}
