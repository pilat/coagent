package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/sessionwire"
)

type refusingCancelLedger struct {
	backgroundprocess.Store
	processID string
	err       error
}

func TestCancelSubtree_KillsEvenWhenTheLedgerCannotRecordIt(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	first := startScenarioProcess(t, h, root, root, "echo $$; sleep 30")
	second := startScenarioProcess(t, h, root, root, "echo $$; sleep 30")
	pids := []int{launchedCommandPID(t, h, first.OutputPath), launchedCommandPID(t, h, second.OutputPath)}
	recordErr := errors.New("record intent unavailable")
	h.mgr.processes = backgroundprocess.NewService(&refusingCancelLedger{
		Store: h.mgr.processStore, processID: first.ID, err: recordErr,
	})
	ending := h.treeEnding(root)
	defer ending.end()
	count, err := h.mgr.cancelSessionSubtreeProcesses(h.ctx, root, sessionwire.ProcessIntentSessionStopped, ending)
	require.ErrorIs(t, err, recordErr)
	assert.Equal(t, 1, count)
	for _, pid := range pids {
		assert.True(t, launchedCommandGone(pid), "process %d must be gone before cancellation returns", pid)
	}
	for _, process := range []sessionwire.Process{first, second} {
		final := h.waitProcess(process.ID, sessionwire.ProcessStateCancelled)
		assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
		assert.Zero(t, h.processInputs(process.ID))
	}
	running, err := h.mgr.processStore.ListRunningByRoot(h.ctx, root)
	require.NoError(t, err)
	assert.Empty(t, running)
}

func TestCancelSubtree_UsesOnlyTheRequestedSubtree(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	child := h.createUnlinkedChild(root)
	otherRoot := h.createRoot(nil)
	rootProcess := startScenarioProcess(t, h, root, root, "echo $$; sleep 30")
	childProcess := startScenarioProcess(t, h, child, root, "echo $$; sleep 30")
	otherProcess := startScenarioProcess(t, h, otherRoot, otherRoot, "echo $$; sleep 30")
	rootPID := launchedCommandPID(t, h, rootProcess.OutputPath)
	childPID := launchedCommandPID(t, h, childProcess.OutputPath)
	otherPID := launchedCommandPID(t, h, otherProcess.OutputPath)

	ending := h.treeEnding(child)
	defer ending.end()
	count, err := h.mgr.cancelSessionSubtreeProcesses(h.ctx, child, sessionwire.ProcessIntentSessionStopped, ending)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	final := h.waitProcess(childProcess.ID, sessionwire.ProcessStateCancelled)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
	assert.True(t, launchedCommandGone(childPID))
	assert.False(t, launchedCommandGone(rootPID))
	assert.False(t, launchedCommandGone(otherPID))
	h.waitProcess(rootProcess.ID, sessionwire.ProcessStateRunning)
	h.waitProcess(otherProcess.ID, sessionwire.ProcessStateRunning)
	assert.Zero(t, h.processInputs(childProcess.ID))

	count, err = h.mgr.cancelSessionSubtreeProcesses(h.ctx, root, sessionwire.ProcessIntentSessionStopped, ending)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	final = h.waitProcess(rootProcess.ID, sessionwire.ProcessStateCancelled)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
	assert.True(t, launchedCommandGone(rootPID))
	assert.False(t, launchedCommandGone(otherPID))
	h.waitProcess(otherProcess.ID, sessionwire.ProcessStateRunning)
	assert.Zero(t, h.processInputs(rootProcess.ID))
}

func (s *refusingCancelLedger) RecordIntent(
	ctx context.Context,
	processID string,
	intent sessionwire.ProcessIntent,
) (bool, error) {
	if processID == s.processID {
		return false, s.err
	}
	return s.Store.RecordIntent(ctx, processID, intent)
}
