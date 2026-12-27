package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AnOrchestratorStopMeetsTheOperatorsStop(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	h := orchestratorProjectHarness(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "BLOCK_TARGET") && !hasToolResultFor(messages, "ls") {
			closeOnce(entered)
			<-release
			return callReply("target-bootstrap", "ls", `{"path":"."}`)
		}
		return textReply("done")
	})
	h.startInboxWake()
	caller := modeRoot(t, h)
	target := spawnEndTarget(t, h, caller, "BLOCK_TARGET")
	waitForScenarioSignal(t, entered, "target provider bootstrap")
	hold := h.holdRunner(target)
	closeOnce(release)
	waitForScenarioSignal(t, hold.entered, "target's held run")
	watcher := modeRoot(t, h)
	_, _, err := (orchestratorHost{s: h.mgr}).Subscribe(h.ctx, watcher, target)
	require.NoError(t, err)
	ending := h.treeEnding(target)
	operatorInput := lifecycleInput(h.ctx, t, h.mgr, target, "/stop")
	operatorDone := make(chan error, 1)
	go func() { operatorDone <- h.mgr.stop(h.ctx, operatorInput) }()
	orchestratorDone := make(chan error, 1)
	go func() {
		_, err := endToolResult(t, h, caller, target, orchestrator.IDStopSession)
		orchestratorDone <- err
	}()
	h.waitUntil("both stop commands queued before admission", func() bool {
		var count int
		err := h.db.QueryRowContext(h.ctx,
			`SELECT COUNT(*) FROM session_inbox WHERE session_id = ? AND raw_content = '/stop'`, target).Scan(&count)
		return err == nil && count == 2
	})
	ending.end()
	waitForScenarioSignal(t, hold.cancelled, "one stop reaches the held target")
	closeOnce(hold.release)
	require.NoError(t, <-operatorDone)
	require.NoError(t, <-orchestratorDone)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(target).Status)
	assert.Equal(t, 1, h.countOutbox(target, func(text string) bool {
		return text == sessionstore.StopTerminalContent+"\nCancelled background processes: 0"
	}))
	h.waitUntil("one stop signal", func() bool { return signalRows(t, h, watcher, target) == 1 })
	assert.Equal(t, 1, signalRows(t, h, watcher, target))
}
