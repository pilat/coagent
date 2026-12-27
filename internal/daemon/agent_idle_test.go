package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

type idleActivity struct {
	name string
	busy bool
	read bool
}

func TestStopIdleAgent(t *testing.T) {
	activities := []idleActivity{
		{
			name: "runner",
			busy: true,
		},
		{
			name: "advertised process",
			busy: true,
		},
		{
			name: "unadvertised process",
			busy: true,
		},
		{
			name: "sleep",
			busy: true,
		},
		{
			name: "read",
			busy: true,
			read: true,
		},
		{
			name: "unrecovered",
			busy: true,
		},
		{name: "empty"},
	}
	for _, activity := range activities {
		for _, ran := range []bool{false, true} {
			for _, expired := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/ran=%t/expired=%t", activity.name, ran, expired), func(t *testing.T) {
					checkIdleActivity(t, activity, ran, expired)
				})
			}
		}
	}
	t.Run("a completed read restarts its idle limit", checkIdleReadRefresh)
	t.Run("a recovery-only agent leaves after one minute", checkRecoveryOnlyIdle)
}

func checkIdleActivity(t *testing.T, activity idleActivity, ran, expired bool) {
	t.Helper()
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	h.agentClient(root)
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	h.waitUntil("idle test agent attaches", func() bool { return h.mgr.agents.server.Attached(entry.token) })
	prepareIdleActivity(t, h, root, entry, activity.name)
	limit := agentReadIdleLimit
	if ran {
		limit = agentIdleLimit
	}
	age := limit / 2
	if expired {
		age = limit + time.Second
	}
	lastUse := time.Now().Add(-age)
	h.mgr.agents.mu.Lock()
	entry.ran = ran
	entry.lastUse = lastUse
	h.mgr.agents.mu.Unlock()
	busy, err := h.mgr.treeBusy(h.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, activity.busy, busy)
	require.NoError(t, h.mgr.stopIdleAgent(h.ctx, root))
	if !activity.busy && !activity.read && expired {
		assert.Nil(t, h.treeAgent(root))
		waitForScenarioSignal(t, entry.gone, "idle agent leaves")
		assert.Empty(t, h.outbox(root))
		return
	}
	assert.Same(t, entry, h.treeAgent(root))
	h.mgr.agents.mu.Lock()
	refreshed := entry.lastUse
	reads := entry.reads
	h.mgr.agents.mu.Unlock()
	if activity.busy {
		assert.True(t, refreshed.After(lastUse), "every busy poll refreshes last use")
	}
	if activity.read {
		assert.Equal(t, 1, reads)
	}
}

func prepareIdleActivity(t *testing.T, h *harness, root int64, entry *treeAgent, activity string) {
	t.Helper()
	switch activity {
	case "runner":
		_, cancel := context.WithCancel(h.ctx)
		rs := newRunner(cancel, h.workDir(), h.session(root), waitingRunner{sessionID: root}, false)
		require.True(t, h.mgr.runners.tryAdmit(false, 0))
		_, registered := h.mgr.runners.register(rs)
		require.True(t, registered)
		t.Cleanup(func() {
			cancel()
			h.mgr.releaseRunner(rs)
		})
	case "advertised process":
		seedIdleProcess(t, h, root, true)
	case "unadvertised process":
		seedIdleProcess(t, h, root, false)
	case "sleep":
		calls, err := json.Marshal([]llmwire.ToolCall{
			{
				ID:        "idle-sleep",
				Name:      tool.IDSleep,
				Arguments: []byte(`{}`),
			},
		})
		require.NoError(t, err)
		_, err = h.store.Commit(h.ctx, sessionwire.Commit{
			SessionID: root,
			Messages: []*transcript.Message{
				{
					Role:      llmwire.RoleAssistant,
					ToolCalls: calls,
				},
			},
		})
		require.NoError(t, err)
		_, err = h.mgr.schedules.AddSleep(h.ctx, root, "idle-sleep", time.Now().Add(time.Hour), "wake")
		require.NoError(t, err)
	case "read":
		t.Cleanup(h.mgr.agents.reading(entry))
	case "unrecovered":
		h.mgr.unrecovered.Store(root, true)
		t.Cleanup(func() { h.mgr.unrecovered.Delete(root) })
	}
}

func seedIdleProcess(t *testing.T, h *harness, root int64, advertised bool) sessionwire.Process {
	t.Helper()
	now := time.Now()
	process := sessionwire.Process{
		ID:            "idle-process",
		SessionID:     root,
		RootSessionID: root,
		ToolCallID:    "idle-process-call",
		OutputPath:    filepath.Join(t.TempDir(), "idle.output"),
		CreatedAt:     now,
		Deadline:      now.Add(time.Hour),
		State:         sessionwire.ProcessStateRunning,
	}
	if advertised {
		process.AdvertisedAt = &now
	}
	require.NoError(t, h.mgr.processStore.InsertProcess(h.ctx, process))
	return process
}

func checkIdleReadRefresh(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	h.agentClient(root)
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	release := h.mgr.agents.reading(entry)
	h.mgr.agents.mu.Lock()
	entry.lastUse = time.Now().Add(-2 * agentReadIdleLimit)
	h.mgr.agents.mu.Unlock()
	assert.False(t, h.mgr.agents.idle(root))
	release()
	assert.False(t, h.mgr.agents.idle(root), "finishing a read restarts the minute")
	require.NoError(t, h.mgr.stopIdleAgent(h.ctx, root))
	assert.Same(t, entry, h.treeAgent(root))
}

func checkRecoveryOnlyIdle(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	process := seedIdleProcess(t, h, root, false)
	h.mgr.unrecovered.Store(root, true)
	require.NoError(t, h.mgr.recoverTreeProcesses(h.ctx, root))
	h.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	h.mgr.agents.mu.Lock()
	ran := entry.ran
	entry.lastUse = time.Now().Add(-agentReadIdleLimit - time.Second)
	h.mgr.agents.mu.Unlock()
	assert.False(t, ran)
	assert.False(t, h.mgr.HasActiveLoop(root))
	require.NoError(t, h.mgr.stopIdleAgent(h.ctx, root))
	assert.Nil(t, h.treeAgent(root))
	waitForScenarioSignal(t, entry.gone, "recovery-only agent leaves")
}
