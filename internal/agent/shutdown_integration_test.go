//go:build integration

package agent

import (
	"context"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_ShutdownJoinsItsProcesses(t *testing.T) {
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep not installed")
	}

	script, build := newScriptedServer(t)
	s := &processServer{
		scriptedServer: script,
		finalized:      make(chan processFinalization, 1),
		release:        make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(s.release) })
	process := startShutdownProcess(t, s, build.Supervisor, sleepPath)
	t.Cleanup(release)
	entered := make(chan struct{})
	s.onChat = func(ctx context.Context, _ llmwire.Request) (*llmwire.Response, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	a := New(s, build)
	_, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	receive(t, entered)
	s.controls <- &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Shutdown{Shutdown: &agentv1.Shutdown{}}}
	end := receive(t, s.ends)
	assert.Equal(t, int64(1), end.id)
	finalization := receive(t, s.finalized)
	require.NoError(t, finalization.ctxErr)
	assert.Equal(t, sessionwire.ProcessIntentDaemonShutdown, finalization.end.HostIntent)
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
	assert.Equal(t, sessionwire.ProcessStateInterrupted, final.State)
	_, _, err = sessionbuild.Build(t.Context(), a.input(s.opening))
	require.ErrorContains(t, err, "session tool resources are closed")
}

func startShutdownProcess(
	t *testing.T,
	server *processServer,
	supervisor *processsupervisor.Supervisor,
	sleepPath string,
) *processsupervisor.Process {
	t.Helper()
	t.Cleanup(func() { require.NoError(t, supervisor.CancelAll(context.Background())) })
	process, err := supervisor.Session(server, 1, 1).Start(t.Context(), processsupervisor.Spec{
		ToolCallID: "shutdown-process",
		Deadline:   time.Minute,
		Advertise:  true,
	}, func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, sleepPath, "60"), nil
	})
	require.NoError(t, err)
	return process
}
