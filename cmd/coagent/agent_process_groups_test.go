//go:build integration && linux

package main

import (
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// A fresh session's group is already orphaned, so server death cannot resume it
// through the job-control SIGHUP/SIGCONT transition instead of the parent-death flag.
func processAssertIndependentSession(t *testing.T, pid int) {
	t.Helper()
	group, err := syscall.Getpgid(pid)
	require.NoError(t, err)
	require.NotEqual(t, syscall.Getpgrp(), group)
	session, err := unix.Getsid(pid)
	require.NoError(t, err)
	require.Equal(t, group, session)
	parentSession, err := unix.Getsid(os.Getpid())
	require.NoError(t, err)
	require.NotEqual(t, parentSession, session)
}
