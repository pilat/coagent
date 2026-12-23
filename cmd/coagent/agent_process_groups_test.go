//go:build integration && linux

package main

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// Keep a parent outside the group alive so orphaned-job SIGHUP/SIGCONT cannot
// hide a missing parent-death flag when the agent is stopped.
func processObserveGroup(t *testing.T, f *processFixture, agentPID int) func() {
	t.Helper()
	group, err := syscall.Getpgid(agentPID)
	require.NoError(t, err)
	require.NotEqual(t, syscall.Getpgrp(), group)
	session, err := unix.Getsid(agentPID)
	require.NoError(t, err)
	parentSession, err := unix.Getsid(os.Getpid())
	require.NoError(t, err)
	require.Equal(t, parentSession, session)
	command := exec.Command("sleep", "100")
	command.Dir = f.base
	command.Env = isolatedProcessEnv(os.Environ(), f.home)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: group}
	require.NoError(t, command.Start())
	pid := command.Process.Pid
	f.owned[pid] = true
	done := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(done)
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			f.signal(t, pid, syscall.SIGKILL)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("owned group observer did not exit")
			}
		})
	}
	t.Cleanup(stop)
	observerGroup, err := syscall.Getpgid(pid)
	require.NoError(t, err)
	require.Equal(t, group, observerGroup)
	observerSession, err := unix.Getsid(pid)
	require.NoError(t, err)
	require.Equal(t, session, observerSession)
	t.Logf(
		"owned observer pid=%d parent=%d pgid=%d sid=%d test-pgid=%d",
		pid,
		os.Getpid(),
		group,
		session,
		syscall.Getpgrp(),
	)
	return stop
}
