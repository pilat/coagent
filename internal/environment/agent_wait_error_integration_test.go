//go:build integration && linux

package environment

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/procexec"
)

const waitSentinelFileVariable = "COAGENT_TEST_WAIT_SENTINEL"

func TestAgentProcess_FailedObservationKeepsKillAndACleanExit(t *testing.T) {
	f := newAgentFixture(t, false)
	logs := captureAgentWaitWarnings(t)
	sentinel, exited := startUnobservableSentinel(t, f.base)
	a := &agentProcess{process: sentinel, done: make(chan struct{})}
	require.ErrorIs(t, a.waitExit(), unix.ECHILD)
	entered := make(chan struct{})
	reap := make(chan struct{})
	release := sync.OnceFunc(func() { close(reap) })
	defer release()
	go a.wait(func() error {
		close(entered)
		<-reap
		return nil
	}, newAgentOutput(7, "test-key"))
	t.Cleanup(func() {
		release()
		awaitReapedAgent(t, a)
	})
	awaitReapSignal(t, entered)
	requireReapProcessOwned(t, sentinel.Pid, f.base)
	a.Kill()
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Error("failed exit observation disabled Kill for a live group")
	}
	release()
	awaitReapedAgent(t, a)
	require.NoError(t, a.Err(), "exit observation failure changed a clean reap into an agent error")
	assert.Equal(t, 1, strings.Count(logs.String(), "agent_exit_observation_failed"))
	assert.Contains(t, logs.String(), unix.ECHILD.Error())
}

func TestAgentProcess_UnobservableReapLeavesAnotherGroupAlone(t *testing.T) {
	f := newAgentFixture(t, false)
	captureAgentWaitWarnings(t)
	leader, reaped := startReapSentinel(t, f.base)
	requireReapProcessOwned(t, leader.Pid, f.base)
	require.NoError(t, leader.Kill())
	awaitReapSignal(t, reaped)
	a := &agentProcess{process: leader, done: make(chan struct{})}
	require.ErrorIs(t, a.waitExit(), unix.ECHILD)
	entered := make(chan struct{})
	reap := make(chan struct{})
	release := sync.OnceFunc(func() { close(reap) })
	defer release()
	go a.wait(func() error {
		close(entered)
		<-reap
		return nil
	}, newAgentOutput(7, "test-key"))
	t.Cleanup(func() {
		release()
		awaitReapedAgent(t, a)
	})
	awaitReapSignal(t, entered)
	sentinel, exited := startReapSentinel(t, f.base)
	// Retain the waited os.Process state while modeling reuse of its numeric ID.
	a.process.Pid = sentinel.Pid
	requireReapProcessOwned(t, sentinel.Pid, f.base)
	a.Kill()
	assertWaitSentinelAlive(t, exited, "Kill signaled a recycled group while an unobservable reap drained stderr")
	release()
	awaitReapedAgent(t, a)
	require.NoError(t, a.Err())
	requireReapProcessOwned(t, sentinel.Pid, f.base)
	a.Kill()
	assertWaitSentinelAlive(t, exited, "Kill signaled a recycled group after an unobservable reap")
}

func TestAgentWaitErrorSentinelHelper(t *testing.T) {
	path := os.Getenv(waitSentinelFileVariable)
	if path == "" {
		return
	}
	procexec.CloseImageOnExec(3)
	directory, err := os.Getwd()
	require.NoError(t, err)
	sentinel, exited := startReapSentinel(t, directory)
	require.NoError(t, os.WriteFile(path+".ready", []byte(strconv.Itoa(sentinel.Pid)), 0o600))
	require.NoError(t, os.Rename(path+".ready", path))
	awaitReapSignal(t, exited)
}

func startUnobservableSentinel(t *testing.T, directory string) (*os.Process, <-chan struct{}) {
	t.Helper()
	path := filepath.Join(directory, "sentinel.pid")
	exited := startWaitSentinelParent(t, directory, path)
	pid := waitSentinelPID(t, path)
	process, err := os.FindProcess(pid)
	require.NoError(t, err)
	t.Cleanup(func() {
		stopUnobservableSentinel(t, process, exited, directory)
		require.NoError(t, process.Release())
	})
	return process, exited
}

func startWaitSentinelParent(t *testing.T, directory, report string) <-chan struct{} {
	t.Helper()
	image, err := procexec.OpenImage()
	require.NoError(t, err)
	defer image.Close()
	command := exec.Command(procexec.DescriptorPath(3), "-test.run=^TestAgentWaitErrorSentinelHelper$")
	command.Dir = directory
	command.Env = append(os.Environ(), waitSentinelFileVariable+"="+report)
	command.ExtraFiles = []*os.File{image}
	command.Stderr = os.Stderr
	require.NoError(t, command.Start())
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = command.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		awaitReapSignal(t, exited)
		require.NoError(t, waitErr)
	})
	return exited
}

func waitSentinelPID(t *testing.T, path string) int {
	t.Helper()
	var pid int
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return false
		}
		require.NoError(t, err)
		pid, err = strconv.Atoi(string(data))
		require.NoError(t, err)
		require.Positive(t, pid)
		return true
	}, 10*time.Second, 5*time.Millisecond)
	return pid
}

func stopUnobservableSentinel(t *testing.T, process *os.Process, exited <-chan struct{}, directory string) {
	t.Helper()
	select {
	case <-exited:
		return
	default:
	}
	requireReapProcessOwned(t, process.Pid, directory)
	require.NoError(t, process.Kill())
	awaitReapSignal(t, exited)
}

func assertWaitSentinelAlive(t *testing.T, exited <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-exited:
		t.Fatal(message)
	case <-time.After(100 * time.Millisecond):
	}
}

func captureAgentWaitWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	logger.Init(logger.WithConsoleOutput(&logs))
	t.Cleanup(func() { logger.Init(logger.WithConsoleOutput(os.Stderr)) })
	return &logs
}
