//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestHarnessE2E_APlainAgentTakesATurnWithAControllingTerminal(t *testing.T) {
	terminal := processTerminal(t)
	f := newProcessFixture(t, false)
	marker := filepath.Join(f.project, "terminal-command")
	f.provider.set(func(request processModelRequest) processModelReply {
		if _, ok := request.result("terminal-bash"); !ok {
			return processCall("terminal-bash", "bash", map[string]any{
				"command": "printf ready > " + processQuote(marker),
			})
		}
		return processModelReply{Text: "terminal-turn-complete"}
	})
	f.startWithTerminal(t, terminal)
	id := f.root(t, "")
	f.send(t, id, "e2e:terminal")
	pid := f.agent(t)
	require.Eventually(t, func() bool {
		_, err := os.Stat(marker)
		return err == nil || processFrozen(pid)
	}, 10*time.Second, 10*time.Millisecond)
	require.False(t, processFrozen(pid), "the plain agent stopped on SIGTTIN from its controlling terminal")
	f.await(t, id, "terminal-turn-complete")
	f.idle(t, id)
}

func processTerminal(t *testing.T) *os.File {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, master.Close()) })
	require.NoError(t, unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	require.NoError(t, err)
	terminal, err := os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|unix.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, terminal.Close()) })

	return terminal
}
