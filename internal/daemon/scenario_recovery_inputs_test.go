package daemon

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ASendToAnUnrecoveredTreeReturnsBeforeTheCheck(t *testing.T) {
	s := newRecoveryScenario(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
		assert.True(t, hasUserContaining(messages, "first pending input"))
		assert.True(t, hasUserContaining(messages, "second pending input"))
		assert.True(t, hasUserContaining(messages, "retry pending inputs"))
		return textReply("pending inputs recovered")
	})
	sendRecoveryInput(t, s.harness, s.root, "first pending input")
	waitForScenarioSignal(t, s.gate.entered, "first recovery answer held")
	guard, err := os.Stat(s.process.OutputPath + ".guard")
	require.NoError(t, err)
	assert.True(t, guard.IsDir())
	assert.Zero(t, recoveryErrorCount(s.collector, s.root))
	closeOnce(s.gate.release)
	s.waitAttempt(s.root)
	s.waitUntil("first recovery notice", func() bool { return recoveryErrorCount(s.collector, s.root) == 1 })
	sendRecoveryInput(t, s.harness, s.root, "second pending input")
	s.waitAttempt(s.root)
	assert.Equal(t, 1, recoveryErrorCount(s.collector, s.root))
	assertRecoveryInputs(t, s.harness, s.process.ID, 0)
	s.releaseGuard(t)
	sendRecoveryInput(t, s.harness, s.root, "retry pending inputs")
	s.collector.waitIdleAfter(s.root, "pending inputs recovered")
	s.waitProcess(s.process.ID, sessionwire.ProcessStateInterrupted)
	assertRecoveryInputs(t, s.harness, s.process.ID, 1)
	assert.Equal(t, 1, countPublishedMessage(s.collector.snapshot(), s.root, "pending inputs recovered"))
}

func TestScenario_ARootsMessageDuringASubagentsAttemptGetsItsNotice(t *testing.T) {
	s := newRecoveryScenario(t, trivialRespond)
	child := prepareTreeResumeWork(t, s.harness, s.root, "running child", "subagent pending input")
	require.NoError(t, s.mgr.start(s.ctx, child))
	waitForScenarioSignal(t, s.gate.entered, "subagent's recovery answer held")
	sendRecoveryInput(t, s.harness, s.root, "root pending input")
	waitForScenarioSignal(t, s.gate.entered, "root's independent recovery answer held")
	closeOnce(s.gate.release)
	s.waitAttempt(child)
	s.waitAttempt(s.root)
	s.waitUntil("root recovery failure is visible", func() bool { return recoveryErrorCount(s.collector, s.root) == 1 })
	assert.Equal(t, sessionwire.SessionStatusError, s.session(s.root).Status)
	assert.Zero(t, recoveryErrorCount(s.collector, child))
	assert.False(t, s.mgr.HasActiveLoop(child))
	assertRecoveryInputs(t, s.harness, s.process.ID, 0)
}

func TestScenario_ACommandToAnUnrecoveredTreeRunsAfterTheCheck(t *testing.T) {
	s := newRecoveryScenario(t, trivialRespond)
	closeOnce(s.gate.release)
	sendRecoveryInput(t, s.harness, s.root, "/schedules")
	s.waitAttempt(s.root)
	s.waitUntil(
		"command's failed recovery",
		func() bool { return s.session(s.root).Status == sessionwire.SessionStatusError },
	)
	s.releaseGuard(t)
	want, err := s.mgr.schedules.Render(s.ctx, s.root)
	require.NoError(t, err)
	sendRecoveryInput(t, s.harness, s.root, "/schedules")
	s.collector.waitIdleAfter(s.root, want)
	pending, err := s.store.ListPending(s.ctx, s.root)
	require.NoError(t, err)
	assert.Empty(t, pending)
	assert.Equal(t, 2, s.countOutbox(s.root, func(content string) bool { return content == want }))
	assert.Equal(t, 1, recoveryErrorCount(s.collector, s.root))
	assert.False(t, hasUserContaining(s.messages(s.root), "ordinary message"))
}
