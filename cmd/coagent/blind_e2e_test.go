//go:build integration && linux && amd64

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestHarnessE2E_TheBlindfoldHidesAProject(t *testing.T) {
	for _, mode := range []string{"plain", "boxed"} {
		t.Run(mode, func(t *testing.T) {
			base := t.TempDir()
			home := filepath.Join(base, "home")
			paths := newBlindControlPaths(t, base, home)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			self, err := os.Executable()
			require.NoError(t, err)
			command := exec.CommandContext(ctx, self)
			command.Dir = base
			command.Cancel = func() error { return cancelBlindCommand(command) }
			command.WaitDelay = 5 * time.Second
			command.Env = isolatedProcessEnv(os.Environ(), home)
			logs := &processLogs{}
			command.Stdout = logs
			command.Stderr = logs
			blind, err := startBlind(
				command,
				[]string{self, "__blind_server", paths.project, paths.link, paths.nestedLink, mode},
				[]string{paths.project},
				nil,
			)
			require.NoError(t, err, "%s", logs.String())
			defer func() { require.NoError(t, blind.close()) }()
			blind.mu.Lock()
			blind.creation = [][]string{{"git", "check-ref-format", "refs/heads/expected"}}
			blind.creationPaths = []string{paths.project}
			blind.mu.Unlock()
			err = command.Wait()
			t.Log(logs.String())
			require.NoError(t, err, "%s", logs.String())
			for _, attempt := range blindControlAttempts(paths) {
				require.Contains(t, logs.String(), "REFUSED "+attempt.name+":", attempt.name)
			}
			blind.mu.Lock()
			refused := slices.Clone(blind.refused)
			agentUse := blind.agentUse
			pending := len(blind.creation)
			blind.mu.Unlock()
			t.Log("refused calls:\n" + strings.Join(refused, "\n"))
			requireBlindEntries(t, blindControlAttempts(paths), refused)
			require.Positive(t, agentUse)
			require.Equal(t, 1, pending, "unrelated Git consumed an expected creation command")
		})
	}
}

func TestHarnessE2E_TheBlindfoldRefusesAStranger(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	// Testing cancels its context before cleanups; this child belongs to cleanup.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 10*time.Second)
	t.Cleanup(cancel)
	server := exec.CommandContext(ctx, "cat")
	server.Dir = t.TempDir()
	server.Cancel = func() error { return cancelBlindCommand(server) }
	server.WaitDelay = 5 * time.Second
	server.Env = isolatedProcessEnv(os.Environ(), server.Dir)
	server.Stdin = reader
	require.NoError(t, server.Start())
	require.NoError(t, reader.Close())
	t.Cleanup(func() {
		require.NoError(t, writer.Close())
		require.NoError(t, server.Wait())
	})
	name := []byte("/a-path-outside-any-project\x00")
	request := notification{
		Pid:  uint32(os.Getpid()),
		Nr:   unix.SYS_OPEN,
		Args: [6]uint64{uint64(reflect.ValueOf(name).Pointer())},
	}
	blind := &blindfold{listener: -1, server: server.Process.Pid, known: make(map[processIdentity]side)}
	require.False(t, blind.allows(request))
	require.Empty(t, blind.refused)
	blind.valid = func(uint64) bool { return true }
	require.False(t, blind.allows(request))
	require.Equal(t, []string{"unattributed process: open /a-path-outside-any-project"}, blind.refused)
	runtime.KeepAlive(name)
}

func newBlindControlPaths(t *testing.T, base, home string) blindControlPaths {
	t.Helper()
	paths := blindControlPaths{
		project:    filepath.Join(base, "project"),
		link:       filepath.Join(base, "link"),
		nestedLink: filepath.Join(base, "nested-link"),
	}
	nested := filepath.Join(paths.project, "nested")
	require.NoError(t, os.MkdirAll(nested, 0o700))
	require.NoError(t, os.MkdirAll(home, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(paths.project, "AGENTS.md"), []byte("project instructions"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(paths.project, "removable"), nil, 0o600))
	require.NoError(t, os.Symlink(paths.project, paths.link))
	require.NoError(t, os.Symlink(nested, paths.nestedLink))
	outside := filepath.Join(base, "outside.txt")
	require.NoError(t, os.WriteFile(outside, []byte("outside every project"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(paths.project, "outward")))
	git := exec.Command("git", "init", "-q", paths.project)
	git.Env = isolatedProcessEnv(os.Environ(), home)
	output, err := git.CombinedOutput()
	require.NoError(t, err, "%s", output)
	return paths
}

// Routes that leave the same entry need as many of them, or one route could stand for another.
func requireBlindEntries(t *testing.T, attempts []blindAttempt, refused []string) {
	t.Helper()
	found := make(map[string]int)
	for _, entry := range refused {
		found[entry]++
	}
	routes := make(map[string][]string)
	for _, attempt := range attempts {
		routes[attempt.refused] = append(routes[attempt.refused], attempt.name)
	}
	for entry, names := range routes {
		require.GreaterOrEqual(t, found[entry], len(names), "%q must be listed for each of %q", entry, names)
	}
}
