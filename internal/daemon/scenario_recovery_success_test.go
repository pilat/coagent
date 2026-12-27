package daemon

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AMessageDuringAnAttemptStartsNoSecondCheckAfterASuccess(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "running-process-release")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	release, err := os.OpenFile(fifo, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = release.Close() })
	command := "read -r released < '" + fifo + "'; echo completed"
	s := newRecoveryScenario(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
		assert.True(t, hasUserContaining(messages, "first recovering input"))
		assert.True(t, hasUserContaining(messages, "second recovering input"))
		if !hasToolResultFor(messages, "bash") {
			return callReply("new-running-process", "bash", `{"command":`+mustQuoteJSON(command)+`,"background":true}`)
		}
		return textReply("both inputs answered while process runs")
	})
	s.releaseGuard(t)
	sendRecoveryInput(t, s.harness, s.root, "first recovering input")
	waitForScenarioSignal(t, s.gate.entered, "successful recovery's answer held")
	sendRecoveryInput(t, s.harness, s.root, "second recovering input")
	closeOnce(s.gate.release)
	s.collector.waitIdleAfter(s.root, "both inputs answered while process runs")
	s.waitAttempt(s.root)
	running, err := s.mgr.processStore.ListRunningByRoot(s.ctx, s.root)
	require.NoError(t, err)
	require.Len(t, running, 1)
	assert.Equal(t, "new-running-process", running[0].ToolCallID)
	assert.Equal(t, sessionwire.ProcessStateRunning, running[0].State)
	assert.False(t, s.mgr.processRecoveryPending(s.root))
	assert.Equal(t, 1, countPublishedMessage(s.collector.snapshot(), s.root, "both inputs answered while process runs"))
	assert.Zero(t, recoveryErrorCount(s.collector, s.root))
	s.gate.mu.Lock()
	assert.Equal(t, 2, s.gate.received, "boot and the successful attempt are the only recovery checks")
	s.gate.mu.Unlock()
	s.say(s.root, "/stop")
	s.waitProcess(running[0].ID, sessionwire.ProcessStateCancelled)
}
