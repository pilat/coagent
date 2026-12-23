//go:build integration && linux

package main

import (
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
}
