//go:build integration && linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
)

func processChildren(pid int) []int {
	var result []int
	root := filepath.Join("/proc", strconv.Itoa(pid), "task")
	tasks, err := os.ReadDir(root)
	if err != nil {
		return result
	}
	seen := make(map[int]bool)
	for _, task := range tasks {
		data, err := os.ReadFile(filepath.Join(root, task.Name(), "children"))
		if err != nil {
			continue
		}
		for value := range strings.FieldsSeq(string(data)) {
			child, err := strconv.Atoi(value)
			if err != nil || seen[child] {
				continue
			}
			seen[child] = true
			result = append(result, child)
			result = append(result, processChildren(child)...)
		}
	}

	return result
}

func processGone(pid int) bool {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	return os.IsNotExist(err) || strings.Contains(string(data), "State:\tZ")
}

func processFrozen(pid int) bool {
	root := filepath.Join("/proc", strconv.Itoa(pid), "task")
	threads, err := os.ReadDir(root)
	if err != nil || len(threads) == 0 {
		return false
	}
	for _, thread := range threads {
		status, err := os.ReadFile(filepath.Join(root, thread.Name(), "status"))
		if err != nil || !strings.Contains(string(status), "State:\tT") {
			return false
		}
	}
	return true
}

func processReportOuterFlags(t *testing.T, children []int) {
	t.Helper()
	for _, pid := range children {
		args := processArguments(pid)
		if len(args) <= 2 || args[len(args)-1] != environment.AgentMode {
			continue
		}
		count := 0
		for _, arg := range args {
			if arg == "--die-with-parent" {
				count++
			}
		}
		t.Logf("outer launcher pid=%d parent=%d die-with-parent-count=%d", pid, processParent(pid), count)
	}
}

func processArguments(pid int) []string {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func processParent(pid int) int {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return 0
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		if value, found := strings.CutPrefix(line, "PPid:"); found {
			parent, _ := strconv.Atoi(strings.TrimSpace(value))

			return parent
		}
	}

	return 0
}

func (f *processFixture) remember() []int {
	if f.daemon == nil {
		return nil
	}
	pid := f.daemon.pid
	if pid == 0 {
		pid = f.daemon.command.Process.Pid
	}
	children := processChildren(pid)
	for _, child := range children {
		f.owned[child] = true
	}
	f.owned[pid] = true
	f.owned[f.daemon.command.Process.Pid] = true

	return children
}

func (f *processFixture) agents() []int {
	var agents []int
	for _, pid := range f.remember() {
		args := processArguments(pid)
		if len(args) == 2 && args[1] == environment.AgentMode {
			agents = append(agents, pid)
		}
	}
	return agents
}

func (f *processFixture) agent(t *testing.T) int {
	t.Helper()
	var pid int
	require.Eventually(t, func() bool {
		agents := f.agents()
		if len(agents) == 1 {
			pid = agents[0]
			return true
		}
		return false
	}, 10*time.Second, 10*time.Millisecond, "one real agent did not appear: %s", f.logs.String())
	return pid
}

func (f *processFixture) signal(t *testing.T, pid int, signal syscall.Signal) {
	t.Helper()
	if processGone(pid) {
		return
	}
	cwd, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "cwd"))
	if os.IsNotExist(err) {
		return
	}
	require.NoError(t, err)
	args, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if os.IsNotExist(err) || len(args) == 0 {
		return
	}
	require.NoError(t, err)
	owned := strings.HasPrefix(cwd, f.base) || strings.Contains(string(args), f.base)
	if !owned {
		env, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "environ"))
		if err == nil {
			owned = strings.Contains(string(env), "HOME="+f.home+"\x00")
		}
	}
	require.True(t, owned, "refuse to signal process %d outside this fixture", pid)
	err = syscall.Kill(pid, signal)
	if !errors.Is(err, syscall.ESRCH) {
		require.NoError(t, err)
	}
}

func (f *processFixture) stop(t *testing.T) {
	t.Helper()
	if f.daemon == nil {
		return
	}
	select {
	case <-f.daemon.done:
		return
	default:
	}
	f.remember()
	f.signal(t, f.daemon.pid, syscall.SIGTERM)
	select {
	case <-f.daemon.done:
	case <-time.After(5 * time.Second):
		for pid := range f.owned {
			f.signal(t, pid, syscall.SIGKILL)
		}
		select {
		case <-f.daemon.done:
		case <-time.After(10 * time.Second):
			t.Error("owned daemon did not exit after cleanup kill")
		}
	}
}

func (f *processFixture) cleanup(t *testing.T) {
	t.Helper()
	f.stop(t)
	for pid := range f.owned {
		if !processGone(pid) {
			f.signal(t, pid, syscall.SIGKILL)
		}
	}
	for pid := range f.owned {
		assert.Eventually(t, func() bool { return processGone(pid) }, 5*time.Second, 10*time.Millisecond,
			"owned process %d survived cleanup", pid)
	}
}

func (f *processFixture) descriptors(t *testing.T, pid int) {
	t.Helper()
	serverSockets := make(map[string]bool)
	serverRoot := filepath.Join("/proc", strconv.Itoa(f.daemon.pid), "fd")
	serverFDs, err := os.ReadDir(serverRoot)
	require.NoError(t, err)
	for _, entry := range serverFDs {
		target, err := os.Readlink(filepath.Join(serverRoot, entry.Name()))
		if err == nil && strings.HasPrefix(target, "socket:") {
			serverSockets[target] = true
		}
	}
	root := filepath.Join("/proc", strconv.Itoa(pid))
	entries, err := os.ReadDir(filepath.Join(root, "fd"))
	require.NoError(t, err)
	fds := make(map[string]string)
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(root, "fd", entry.Name()))
		if err != nil {
			continue
		}
		fds[entry.Name()] = target
		assert.NotContains(t, target, "daemon.db", "server database descriptor reached agent")
		assert.NotContains(t, target, "daemon.lock", "instance lock descriptor reached agent")
		assert.False(t, serverSockets[target], "server socket descriptor reached agent")
	}
	args := processArguments(pid)
	require.Len(t, args, 2)
	assert.Equal(t, environment.AgentMode, args[1])
	env, err := os.ReadFile(filepath.Join(root, "environ"))
	require.NoError(t, err)
	values := strings.Split(strings.TrimSuffix(string(env), "\x00"), "\x00")
	expected := isolatedProcessEnv(os.Environ(), f.home)
	workDir := "/"
	if f.boxed {
		workDir = f.project
	}
	for index, value := range expected {
		if strings.HasPrefix(value, "PWD=") {
			expected[index] = "PWD=" + workDir
		}
	}
	sort.Strings(values)
	sort.Strings(expected)
	assert.True(t, slices.Equal(values, expected), "agent environment differs from the launcher's")
	t.Logf("real binary boxed=%t agent=%d fd=%v cmdline=%q; environ matches launcher", f.boxed, pid, fds, args)
}

func processWaitFile(t *testing.T, path string) {
	t.Helper()
	require.Eventually(t, func() bool {
		info, err := os.Stat(path)
		return err == nil && info.Size() > 0
	}, 15*time.Second, 10*time.Millisecond, "process did not create %s", path)
}
