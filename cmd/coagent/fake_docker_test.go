package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func fakeDockerEnvironment(t *testing.T, environ []string, home string) []string {
	t.Helper()
	path, err := filepath.Abs("../../internal/environment/testdata")
	require.NoError(t, err)
	state := filepath.Join(home, "fake-docker")
	require.NoError(t, os.MkdirAll(state, 0o700))
	values := make([]string, 0, len(environ)+3)
	search := ""
	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")
		if name == "PATH" {
			search = value
			continue
		}
		if name != "COAGENT_FAKE_DOCKER" && name != "COAGENT_SERVER_CANARY" {
			values = append(values, entry)
		}
	}
	return append(values, "PATH="+path+":"+search, "COAGENT_FAKE_DOCKER="+state,
		"COAGENT_SERVER_CANARY=server-only")
}

func fakeBoxProcesses(home string) []int {
	var processes []int
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return processes
	}
	prefix := "COAGENT_FAKE_BOX=" + filepath.Join(home, "fake-docker") + "/"
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "environ"))
		if err != nil {
			continue
		}
		for value := range strings.SplitSeq(string(data), "\x00") {
			if strings.HasPrefix(value, prefix) &&
				filepath.Dir(strings.TrimPrefix(value, "COAGENT_FAKE_BOX=")) == filepath.Join(home, "fake-docker") {
				processes = append(processes, pid)
				break
			}
		}
	}
	return processes
}

func cleanupFakeBoxes(t *testing.T, home string) {
	t.Helper()
	for _, pid := range fakeBoxProcesses(home) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	require.Eventually(t, func() bool { return len(fakeBoxProcesses(home)) == 0 },
		5*time.Second, 10*time.Millisecond, "fake box processes survived cleanup")
}
