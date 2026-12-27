package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type gitCall struct {
	dir  string
	args []string
	env  []string
}

// A session can write its repository's config, and the daemon probes that
// repository at every input and status read.
func TestRepositoryState_StartsNoRepositoryConfiguredProgram(t *testing.T) {
	dir := newTestRepo(t)
	createFile(t, dir, "tracked.txt", "before")
	commitAll(t, dir, "initial")

	markers := t.TempDir()
	hooks := t.TempDir()
	writeMarkerScript(t, filepath.Join(hooks, "post-index-change"), filepath.Join(markers, "hook"), "")
	monitor := filepath.Join(t.TempDir(), "fsmonitor")
	writeMarkerScript(t, monitor, filepath.Join(markers, "fsmonitor"), `printf 'token\000'`)
	gitCmd(t, dir, "config", "core.hooksPath", hooks)
	gitCmd(t, dir, "config", "core.fsmonitor", monitor)
	createFile(t, dir, "tracked.txt", "after!")
	// Git before 2.36 reads core.fsmonitor=false as a hook named "false".
	shims := t.TempDir()
	writeMarkerScript(t, filepath.Join(shims, "false"), filepath.Join(markers, "false"), "exit 1")
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))

	state, err := New().RepositoryState(context.Background(), dir)
	require.NoError(t, err)
	assert.Equal(t, RepositoryAvailable, state.Status)
	assert.Equal(t, "main", state.Branch)
	assert.Equal(t, 1, state.Unstaged)

	branch, err := New().Branch(context.Background(), dir)
	require.NoError(t, err)
	assert.Equal(t, "main", branch)

	entries, err := os.ReadDir(markers)
	require.NoError(t, err)
	assert.Empty(t, entries, "a probe started a repository-configured program")
}

func TestRepositoryState_ProbesIgnoreTheInheritedRepository(t *testing.T) {
	other := newTestRepo(t)
	createFile(t, other, "other.txt", "other")
	commitAll(t, other, "initial")
	gitCmd(t, other, "checkout", "-q", "-b", "elsewhere")

	dir := newTestRepo(t)
	createFile(t, dir, "README.md", "# Test")
	commitAll(t, dir, "initial")
	createFile(t, dir, "untracked.txt", "new")

	calls := recordGitCalls(t)
	gitDir := filepath.Join(other, ".git")
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(gitDir, "index"))
	t.Setenv("GIT_COMMON_DIR", gitDir)

	state, err := New().RepositoryState(context.Background(), dir)
	require.NoError(t, err)
	assert.Equal(t, "main", state.Branch)
	assert.Equal(t, 1, state.Untracked)

	branch, err := New().Branch(context.Background(), dir)
	require.NoError(t, err)
	assert.Equal(t, "main", branch)

	for _, call := range calls() {
		assert.Equal(t, dir, call.dir)
		assert.Subset(t, call.args, []string{fsmonitorOff, "core.hooksPath=/dev/null"})
		assert.Contains(t, call.env, "GIT_OPTIONAL_LOCKS=0")
	}
}

func recordGitCalls(t *testing.T) func() []gitCall {
	t.Helper()

	gitPath, err := exec.LookPath("git")
	require.NoError(t, err)

	log := t.TempDir()
	shims := t.TempDir()
	script := fmt.Sprintf(`#!/bin/sh
call=$(mktemp -d %q/call.XXXXXX)
pwd -P > "$call/dir"
printf '%%s\n' "$@" > "$call/args"
env > "$call/env"
exec %q "$@"
`, log, gitPath)
	require.NoError(t, os.WriteFile(filepath.Join(shims, "git"), []byte(script), 0o755))
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))

	return func() []gitCall {
		dirs, err := filepath.Glob(filepath.Join(log, "call.*"))
		require.NoError(t, err)
		require.NotEmpty(t, dirs)

		calls := make([]gitCall, len(dirs))
		for i, dir := range dirs {
			calls[i] = gitCall{
				dir:  recordedLines(t, dir, "dir")[0],
				args: recordedLines(t, dir, "args"),
				env:  recordedLines(t, dir, "env"),
			}
		}

		return calls
	}
}

func recordedLines(t *testing.T, dir, name string) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func writeMarkerScript(t *testing.T, path, marker, tail string) {
	t.Helper()

	script := fmt.Sprintf("#!/bin/sh\nprintf called >> %q\n%s\n", marker, tail)
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
}
