//go:build integration && linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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

	// Avoid the descriptors that an image or pinned mounts deliberately replace.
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
	expected := []string{"COAGENT_FAKE_BOX=" + box}
	for _, argument := range arguments {
		if value, ok := strings.CutPrefix(argument, "--env="); ok {
			expected = append(expected, value)
		}
	}
	for _, value := range values {
		if strings.HasPrefix(value, "COAGENT_TREE=") {
			expected = append(expected, value)
		}
	}
	for _, entry := range f.daemon.command.Env {
		if strings.HasPrefix(entry, "PATH=") {
			expected = append(expected, entry)
		}
	}
	sort.Strings(values)
	sort.Strings(expected)
	assert.Equal(t, expected, values, "agent environment differs from its box")
}
