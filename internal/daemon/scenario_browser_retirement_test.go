package daemon

import (
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
)

func TestScenario_ABrowserRearmedDuringRetirementKeepsItsSleepingRoundWarm(t *testing.T) {
	fake := newFakeMCPServer(t, "browser surface", false)
	h := newHarness(t, harnessOptions{
		respond: browserRetirementRespond,
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{
				Browser: &config.BrowserConfig{
					MCPName: "fake",
					Tools:   []string{"sleep"},
				},
			}
		},
	})
	var childID atomic.Int64
	message := &retirementMessageGate{
		child:   &childID,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	h.decorateAgent = func(server agent.Server) agent.Server {
		message.Server = server
		return message
	}
	t.Cleanup(func() { closeOnce(message.release) })
	require.NoError(t, h.mgr.mcpStore.Add(h.ctx, &h.projectID, sessionwire.MCPServer{
		Name:    "fake",
		Command: fake.path,
		Args:    fake.args(),
		Enabled: true,
	}))
	root := h.createRoot(nil)
	child := h.createChild(root, subagent.Link{TaskCallID: "warm-browser-round"})
	childID.Store(child)
	_, err := h.db.ExecContext(h.ctx, "UPDATE sessions SET agent_type = 'browser' WHERE id = ?", child)
	require.NoError(t, err)
	_, err = h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: child,
		Source:    sessionwire.InputSourceUser,
		Content:   "BROWSER_RETIRE_CHILD",
	})
	require.NoError(t, err)
	run, _, err := h.mgr.activateRun(h.ctx, &runner{
		sessionID: child,
		workDir:   h.workDir(),
	})
	require.NoError(t, err)
	end, err := run.Wait(h.ctx)
	require.NoError(t, err)
	require.Empty(t, end.OpenError)
	require.Empty(t, end.RunError)
	unlock, err := h.mgr.lockSessionTree(h.ctx, child)
	require.NoError(t, err)
	deliver := h.mgr.finalizeChildLocked(h.ctx, child, false, "")
	unlock()
	require.NotNil(t, deliver)
	previous := *h.link(child)
	finished := make(chan struct{})
	go func() {
		deliver()
		close(finished)
	}()
	waitForScenarioSignal(t, message.entered, "browser retirement message is held")
	followed := make(chan error, 1)
	go func() {
		_, err := h.mgr.SendToChild(h.ctx, root, child, "", "WARM_BROWSER_FOLLOW")
		followed <- err
	}()
	closeOnce(message.release)
	require.NoError(t, receiveRetirementValue(t, followed))
	waitForScenarioSignal(t, finished, "old browser round delivery finishes")
	h.waitUntil("browser follow-up sleeps without finishing its round", func() bool {
		return h.session(child).Status == sessionwire.SessionStatusSuspended && !h.mgr.HasActiveLoop(child)
	})
	h.waitAnswer(root, "browser result received")
	spawns := fake.count(t, "spawn")
	first := toolResultForCallID(h.messages(child), "warm-browser-first")
	require.NotNil(t, first)
	require.NoError(t, h.mgr.finishChildFollowUp(h.ctx, previous))
	h.startInboxWake()
	_, err = h.db.ExecContext(h.ctx, "UPDATE schedules SET one_shot_at = ? WHERE session_id = ?",
		time.Now().Add(-time.Second).UTC(), child)
	require.NoError(t, err)
	executor := schedule.NewExecutor(h.schedules, h.mgr)
	executor.Start(h.ctx)
	defer executor.Stop()
	h.waitAnswer(child, "browser warm round complete")
	second := toolResultForCallID(h.messages(child), "warm-browser-second")
	require.NotNil(t, second)
	pid := regexp.MustCompile(`pid=[0-9]+`)
	firstPID := pid.FindString(first.Content)
	require.NotEmpty(t, firstPID)
	assert.Equal(
		t,
		firstPID,
		pid.FindString(second.Content),
		"the browser round must keep its MCP process across sleep",
	)
	assert.Equal(t, spawns, fake.count(t, "spawn"), "resuming the same round must not restart MCP")
}

func browserRetirementRespond(_ string, messages []llmwire.Message) *llmwire.Response {
	if !hasUserContaining(messages, "BROWSER_RETIRE_CHILD") {
		return textReply("browser result received")
	}
	if !hasUserContaining(messages, "WARM_BROWSER_FOLLOW") {
		return textReply("browser first result")
	}
	if toolResultForCallID(messages, "warm-browser-first") == nil {
		return callReply("warm-browser-first", "mcp__fake__ping", `{"task_state":"inspect before sleep"}`)
	}
	if toolResultForCallID(messages, "warm-browser-sleep") == nil {
		return callReply("warm-browser-sleep", tool.IDSleep, `{"duration":"1h"}`)
	}
	if toolResultForCallID(messages, "warm-browser-second") == nil {
		return callReply("warm-browser-second", "mcp__fake__ping", `{"task_state":"inspect after sleep"}`)
	}
	return textReply("browser warm round complete")
}
