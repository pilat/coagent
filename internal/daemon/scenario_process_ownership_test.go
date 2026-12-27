package daemon

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AParkedTreesProcessFinishesAndDelivers(t *testing.T) {
	var calls atomic.Int64
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		calls.Add(1)
		assert.True(t, hasUserContaining(messages, "continue after the park"))
		assert.True(t, hasUserContaining(messages, "<process_completion>"))
		assert.True(t, hasUserContaining(messages, "finished while parked"))
		return textReply("parked process completion observed")
	}})
	installScenarioProcessService(t, h)
	collector := h.collect()
	root := h.createRoot(nil)
	fifo := filepath.Join(t.TempDir(), "process-release")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	release, err := os.OpenFile(fifo, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = release.Close() })
	process := startScenarioProcess(
		t,
		h,
		root,
		root,
		"read -r released < '"+fifo+"'; printf 'finished while parked\\n'",
	)

	fireHandoffBudget(t, h, root)
	h.mgr.startPark(root)
	h.waitUntil("tree parked with its process", func() bool {
		return h.session(root).Status == sessionwire.SessionStatusStopped && !h.mgr.parks.active(root)
	})
	current, err := h.mgr.processStore.GetProcess(h.ctx, process.ID)
	require.NoError(t, err)
	require.Equal(t, sessionwire.ProcessStateRunning, current.State)
	require.NotNil(t, current.AdvertisedAt)
	assert.Zero(t, calls.Load())

	_, err = release.WriteString("release\n")
	require.NoError(t, err)
	h.waitProcess(process.ID, sessionwire.ProcessStateCompleted)
	h.waitUntil("parked process completion retained in the inbox", func() bool {
		pending, pendingErr := h.store.ListPending(h.ctx, root)
		if pendingErr != nil {
			return false
		}
		for _, input := range pending {
			if input.Source == sessionwire.InputSourceProcess && input.Attributes["process_id"] == process.ID {
				return true
			}
		}
		return false
	})
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
	assert.False(t, h.mgr.HasActiveLoop(root))
	assert.Zero(t, calls.Load())
	assert.Equal(t, 1, h.processInputs(process.ID))

	h.say(root, "continue after the park")
	collector.waitIdleAfter(root, "parked process completion observed")
	assert.Equal(t, 1, countUserCompletions(h.messages(root), "<process_completion>"))
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), root, "parked process completion observed"))
	assert.Equal(t, 1, h.processInputs(process.ID))
}

func TestScenario_OneUnconfirmedTreeLeavesTheOthersRunning(t *testing.T) {
	var blockedCalls atomic.Int64
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "unconfirmed output") {
			blockedCalls.Add(1)
			return textReply("unconfirmed tree ran")
		}
		assert.True(t, hasUserContaining(messages, "final_output_preview:\nconfirmed output"))
		return textReply("confirmed tree recovered at boot")
	}
	dbPath := filepath.Join(t.TempDir(), "independent-recovery.db")
	first := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	blockedRoot := first.createRoot(nil)
	confirmedRoot := first.createRoot(nil)
	blocked := plantRecoveryProcess(t, first, blockedRoot, "unconfirmed output", false)
	confirmed := plantRecoveryProcess(t, first, confirmedRoot, "confirmed output", false)
	require.NoError(t, os.Mkdir(blocked.OutputPath+".guard", 0o700))

	second := newHarness(t, harnessOptions{dbPath: dbPath, respond: respond})
	collector := second.collect()
	require.NoError(t, second.mgr.Start(second.ctx))
	collector.waitIdleAfter(confirmedRoot, "confirmed tree recovered at boot")
	second.waitProcess(confirmed.ID, sessionwire.ProcessStateInterrupted)
	assertRecoveryInputs(t, second, confirmed.ID, 1)
	current, err := second.mgr.processStore.GetProcess(second.ctx, blocked.ID)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.ProcessStateRunning, current.State)
	assertRecoveryInputs(t, second, blocked.ID, 0)
	assert.Zero(t, blockedCalls.Load())
	assert.False(t, second.mgr.HasActiveLoop(blockedRoot))
	assert.True(t, second.mgr.processRecoveryPending(blockedRoot))
	assert.False(t, second.mgr.processRecoveryPending(confirmedRoot))
}
