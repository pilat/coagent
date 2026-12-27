package processsupervisor

import (
	"context"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCancel_ReapedGroupIsNeverSignalledDuringFinalization(t *testing.T) {
	supervisor, ledger := supervisorWithLedger(t)
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	held := &heldLedger{
		Ledger: ledger,
		finalize: func(ctx context.Context, owner int64, id string, end sessionwire.ProcessEnd) (sessionwire.Process, error) {
			close(entered)
			<-release
			return ledger.FinalizeProcess(ctx, owner, id, end)
		},
	}
	view := supervisor.Session(held, 1, 2)
	process, err := view.Start(
		t.Context(),
		Spec{ToolCallID: "completed", Deadline: time.Minute},
		func(ctx context.Context) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, "true"), nil
		},
	)
	require.NoError(t, err)
	<-entered
	require.NotNil(t, process.guardian.ProcessState)

	// Redirect the stale group id to an isolated group to make a late signal observable.
	sentinel := exec.Command("sleep", "30")
	sentinel.SysProcAttr = guardianProcessSysProcAttr()
	require.NoError(t, sentinel.Start())
	sentinelDone := make(chan struct{})
	go func() {
		_ = sentinel.Wait()
		close(sentinelDone)
	}()
	t.Cleanup(func() {
		_ = sentinel.Process.Kill()
		<-sentinelDone
	})
	process.cmd.SysProcAttr.Pgid = sentinel.Process.Pid

	cancelled, cancelErr := make(chan bool, 1), make(chan error, 1)
	go func() {
		won, err := view.Cancel(t.Context(), process.record.ID, sessionwire.ProcessIntentAgentCancelled)
		cancelled <- won
		cancelErr <- err
	}()
	select {
	case <-sentinelDone:
		t.Error("Cancel signalled a process group after its guardian was reaped")
	case <-time.After(100 * time.Millisecond):
	}
	unblock()
	require.NoError(t, <-cancelErr)
	assert.False(t, <-cancelled)
	final, done, err := process.Wait(t.Context(), time.Now().Add(time.Second))
	require.NoError(t, err)
	assert.True(t, done)
	assert.Equal(t, sessionwire.ProcessStateCompleted, final.State)
	assert.Equal(t, sessionwire.ProcessIntentNone, final.HostIntent)
}
