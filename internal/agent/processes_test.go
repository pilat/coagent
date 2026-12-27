package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_EndsItsProcessesBeforeItLeaves(t *testing.T) {
	script, build := newScriptedServer(t)
	s := &processServer{
		scriptedServer: script,
		finalized:      make(chan processFinalization, 1),
		release:        make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(s.release) })
	t.Cleanup(func() {
		release()
		require.NoError(t, build.Supervisor.CancelAll(context.Background()))
	})
	var command *exec.Cmd
	process, err := build.Supervisor.Session(s, 1, 1).Start(t.Context(), processsupervisor.Spec{
		ToolCallID: "live-process",
		Deadline:   time.Minute,
		Advertise:  true,
	}, func(ctx context.Context) (*exec.Cmd, error) {
		command = exec.CommandContext(ctx, "sleep", "60")
		return command, nil
	})
	require.NoError(t, err)
	cancel, done := startAgent(t, New(s, build))
	cancel()
	select {
	case finalization := <-s.finalized:
		require.NoError(t, finalization.ctxErr)
		assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, finalization.end.HostIntent)
	case <-done:
		t.Fatal("agent left before ending its processes")
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not finalize its process")
	}
	select {
	case <-done:
		t.Fatal("agent left while process finalization was held")
	default:
	}
	release()
	receive(t, done)
	final, complete, err := process.Wait(t.Context(), time.Now().Add(time.Second))
	require.NoError(t, err)
	assert.True(t, complete)
	assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, final.HostIntent)
	assert.Equal(t, sessionwire.ProcessStateInterrupted, final.State)
	assert.Error(t, command.Process.Signal(syscall.Signal(0)))
}

func TestAgent_AKilledTreesSessionLaunchesNothing(t *testing.T) {
	script, build := newScriptedServer(t)
	s := &processServer{scriptedServer: script}
	s.opening.RootKilled = true
	refused := make(chan error, 1)
	s.onChat = func(ctx context.Context, _ llmwire.Request) (*llmwire.Response, error) {
		_, err := build.Supervisor.Session(s, 1, 1).Start(ctx, processsupervisor.Spec{},
			func(context.Context) (*exec.Cmd, error) {
				t.Error("a killed root reached command preparation")
				return nil, errors.New("unexpected launch")
			})
		refused <- err
		return nil, errors.New("fixture model refused")
	}
	cancel, done := startAgent(t, New(s, build))
	s.controls <- activateMessage(1)
	require.ErrorIs(t, receive(t, refused), processsupervisor.ErrClosed)
	end := receive(t, s.ends)
	assert.False(t, end.report.Panicked)
	cancel()
	receive(t, done)
}

func TestAgent_AStopArrivesWhileProcessesRecover(t *testing.T) {
	script, build := newScriptedServer(t)
	guardPath := filepath.Join(t.TempDir(), "recover.output.guard")
	guard, err := os.OpenFile(guardPath, os.O_CREATE|os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = guard.Close() })
	require.NoError(t, syscall.Flock(int(guard.Fd()), syscall.LOCK_EX))
	t.Cleanup(func() { _ = syscall.Flock(int(guard.Fd()), syscall.LOCK_UN) })
	entered := make(chan struct{})
	script.onOpen = func(ctx context.Context, _ int64) (sessionwire.Opening, error) {
		close(entered)
		<-ctx.Done()
		return sessionwire.Opening{}, ctx.Err()
	}
	cancel, done := startAgent(t, New(script, build))
	script.controls <- activateMessage(1)
	receive(t, entered)
	script.controls <- &agentv1.AttachResponse{
		RequestId: 7,
		Message: &agentv1.AttachResponse_RecoverProcesses{RecoverProcesses: &agentv1.RecoverProcesses{
			Processes: []*agentv1.Process{{Id: "held", OutputPath: guardPath[:len(guardPath)-len(".guard")]}},
		}},
	}
	script.controls <- stopMessage(1)
	end := receive(t, script.ends)
	assert.Equal(t, int64(1), end.id)
	assert.Equal(t, context.Canceled.Error(), end.report.OpenError)
	select {
	case <-script.answers:
		t.Fatal("recovery answered while its process guard was held")
	default:
	}
	require.NoError(t, syscall.Flock(int(guard.Fd()), syscall.LOCK_UN))
	assert.Equal(t, uint64(7), receive(t, script.answers))
	cancel()
	receive(t, done)
}
