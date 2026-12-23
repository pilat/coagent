//go:build integration && linux

package environment

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type heldAgentOutput struct {
	output  *agentOutput
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func TestAgentProcess_KillAfterReapingLeavesAnotherGroupAlone(t *testing.T) {
	f := newAgentFixture(t, false)
	a := f.start(t, "exit")
	awaitReapedAgent(t, a)
	require.NoError(t, a.Err())
	sentinel, exited := startReapSentinel(t, f.base)
	requireReapProcessOwned(t, sentinel.Pid, f.base)
	a.process = sentinel
	a.Kill()
	select {
	case <-exited:
		t.Fatal("Kill signaled a reaped leader's reused group")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAgentProcess_DoneJoinsStderr(t *testing.T) {
	f := newAgentFixture(t, false)
	output := newAgentOutput(7, "test-key")
	held := &heldAgentOutput{output: output, entered: make(chan struct{}), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(held.release) })
	defer release()
	command := exec.Command("sh", "-c", "printf 'stderr complete' >&2")
	command.Dir = f.base
	command.Env = os.Environ()
	command.Stderr = held
	command.WaitDelay = 5 * time.Second
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, command.Start())
	a := &agentProcess{process: command.Process, done: make(chan struct{})}
	waiting := make(chan struct{})
	go a.wait(func() error {
		close(waiting)
		return command.Wait()
	}, output)
	t.Cleanup(func() {
		release()
		awaitReapedAgent(t, a)
	})
	awaitReapSignal(t, held.entered)
	awaitReapSignal(t, waiting)
	require.Eventually(t, func() bool { return fixtureProcessGone(command.Process.Pid) },
		5*time.Second, 5*time.Millisecond, "leader did not exit while stderr was held")
	select {
	case <-a.Done():
		t.Fatal("Done closed before stderr finished")
	default:
	}
	release()
	awaitReapedAgent(t, a)
	require.NoError(t, a.Err())
	assert.Equal(t, "stderr complete", output.last)
}

// Write holds the copy after the child has produced output, independently of its exit.
func (w *heldAgentOutput) Write(data []byte) (int, error) {
	w.once.Do(func() {
		close(w.entered)
		<-w.release
	})
	return w.output.Write(data)
}

func startReapSentinel(t *testing.T, directory string) (*os.Process, <-chan struct{}) {
	t.Helper()
	return startAgentSentinel(t, directory, &syscall.SysProcAttr{Setsid: true})
}

func startAgentSentinel(
	t *testing.T,
	directory string,
	attributes *syscall.SysProcAttr,
) (*os.Process, <-chan struct{}) {
	t.Helper()
	command := exec.Command("sleep", "100")
	command.Dir = directory
	command.Env = os.Environ()
	command.SysProcAttr = attributes
	require.NoError(t, command.Start())
	exited := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		select {
		case <-exited:
			return
		default:
		}
		requireReapProcessOwned(t, command.Process.Pid, directory)
		require.NoError(t, command.Process.Kill())
		awaitReapSignal(t, exited)
	})
	return command.Process, exited
}

func requireReapProcessOwned(t *testing.T, pid int, directory string) {
	t.Helper()
	root := filepath.Join("/proc", strconv.Itoa(pid))
	cwd, err := os.Readlink(filepath.Join(root, "cwd"))
	require.NoError(t, err)
	require.Equal(t, directory, cwd)
	arguments, err := os.ReadFile(filepath.Join(root, "cmdline"))
	require.NoError(t, err)
	require.NotEmpty(t, arguments)
}

func awaitReapedAgent(t *testing.T, a *agentProcess) {
	t.Helper()
	awaitReapSignal(t, a.Done())
}

func awaitReapSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatal("owned process did not finish its expected step")
	}
}
