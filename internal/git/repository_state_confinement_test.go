package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/procexec"
)

// hostRunner stands in for a session's confinement runner: it records each
// request and runs it with the git it was given.
type hostRunner struct {
	git      string
	requests []procexec.Request
}

func (r *hostRunner) Command(ctx context.Context, request procexec.Request) (*exec.Cmd, error) {
	r.requests = append(r.requests, request)
	cmd := exec.CommandContext(ctx, r.git, request.Args...)
	cmd.Dir = request.WorkDir
	cmd.Env = request.Env

	return cmd, nil
}

func (*hostRunner) PolicyKey() string { return "host" }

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

func TestSandboxedClient_ProbesRunThroughItsRunner(t *testing.T) {
	dir := newTestRepo(t)
	createFile(t, dir, "README.md", "# Test")
	commitAll(t, dir, "initial")
	createFile(t, dir, "untracked.txt", "new")

	gitPath, err := exec.LookPath("git")
	require.NoError(t, err)

	runner := &hostRunner{git: gitPath}
	client := NewSandboxed(runner)
	// Without host git on PATH, a probe that bypasses the runner fails.
	t.Setenv("PATH", "")

	state, err := client.RepositoryState(context.Background(), dir)
	require.NoError(t, err)
	assert.Equal(t, RepositoryAvailable, state.Status)
	assert.Equal(t, "main", state.Branch)
	assert.Regexp(t, `^[0-9a-f]{12,64}$`, state.Hash)
	assert.Equal(t, 1, state.Untracked)

	branch, err := client.Branch(context.Background(), dir)
	require.NoError(t, err)
	assert.Equal(t, "main", branch)

	require.NotEmpty(t, runner.requests)

	for _, request := range runner.requests {
		assert.Equal(t, "git", request.Path)
		assert.Equal(t, dir, request.WorkDir)
		assert.Subset(t, request.Args, []string{fsmonitorOff, "core.hooksPath=/dev/null"})
		assert.Contains(t, request.Env, "GIT_OPTIONAL_LOCKS=0")
	}
}

func writeMarkerScript(t *testing.T, path, marker, tail string) {
	t.Helper()

	script := fmt.Sprintf("#!/bin/sh\nprintf called >> %q\n%s\n", marker, tail)
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
}
