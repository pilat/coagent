//go:build integration && linux

package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func processInheritedFile(t *testing.T, f *processFixture) *os.File {
	t.Helper()
	path := filepath.Join(f.base, "server-inherited")
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()

	// Avoid the descriptors that an image deliberately replaces.
	fd, err := unix.FcntlInt(file.Fd(), unix.F_DUPFD, 256)
	require.NoError(t, err)

	return os.NewFile(uintptr(fd), path)
}

func processAssertAgentEnvironment(t *testing.T, f *processFixture, pid int) {
	t.Helper()
	root := filepath.Join("/proc", strconv.Itoa(pid))
	env, err := os.ReadFile(filepath.Join(root, "environ"))
	require.NoError(t, err)
	values := strings.Split(strings.TrimSuffix(string(env), "\x00"), "\x00")
	box := ""
	for _, value := range values {
		if path, ok := strings.CutPrefix(value, "COAGENT_FAKE_BOX="); ok {
			box = path
		}
	}
	require.Equal(t, filepath.Join(f.home, "fake-docker"), filepath.Dir(box))
	data, err := os.ReadFile(filepath.Join(box, "args.json"))
	require.NoError(t, err)
	var arguments []string
	require.NoError(t, json.Unmarshal(data, &arguments))
	expectedValues := map[string]string{"COAGENT_FAKE_BOX": box}
	for _, argument := range arguments {
		if value, ok := strings.CutPrefix(argument, "--env="); ok {
			name, content, found := strings.Cut(value, "=")
			require.True(t, found)
			expectedValues[name] = content
		}
	}
	maps.Copy(expectedValues, processAgentExecEnvironment(t, f, values))
	for _, entry := range f.daemon.command.Env {
		if content, ok := strings.CutPrefix(entry, "PATH="); ok {
			expectedValues["PATH"] = content
		}
	}
	expected := make([]string, 0, len(expectedValues))
	for name, content := range expectedValues {
		expected = append(expected, name+"="+content)
	}
	sort.Strings(values)
	sort.Strings(expected)
	assert.Equal(t, expected, values, "agent environment differs from its box")
}

func processAgentExecEnvironment(t *testing.T, f *processFixture, values []string) map[string]string {
	t.Helper()
	mark := ""
	for _, value := range values {
		if strings.HasPrefix(value, "COAGENT_TREE=") {
			mark = "--env=" + value
		}
	}
	require.NotEmpty(t, mark)
	data, err := os.ReadFile(filepath.Join(f.home, "fake-docker", "calls"))
	require.NoError(t, err)
	overrides := make(map[string]string)
	matched := false
	for line := range strings.Lines(string(data)) {
		if !strings.HasSuffix(line, "\n") {
			break
		}

		var call []string
		require.NoError(t, json.Unmarshal([]byte(line), &call))
		if len(call) == 0 || call[0] != "exec" || !slices.Contains(call, mark) {
			continue
		}
		matched = true
		for _, argument := range call {
			if value, ok := strings.CutPrefix(argument, "--env="); ok {
				name, content, found := strings.Cut(value, "=")
				require.True(t, found)
				overrides[name] = content
			}
		}
	}
	require.True(t, matched, "the agent's exec call was not recorded")

	return overrides
}
