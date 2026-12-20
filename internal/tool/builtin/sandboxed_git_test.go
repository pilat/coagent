//go:build linux

package builtin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/todo"
)

// A session can plant a clean filter, which git status runs for a changed file
// of unchanged size; the Git-state probe must run it under the policy.
func TestSandboxedGit_RepositoryStateRunsUnderThePolicy(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is not installed")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/false")

	workDir := t.TempDir()
	escaped := filepath.Join(t.TempDir(), "escaped")
	runTestGit(t, workDir, "init", "-q", "-b", "main")
	writeTestFile(t, filepath.Join(workDir, "tracked.txt"), "before")
	runTestGit(t, workDir, "add", "tracked.txt")
	runTestGit(t, workDir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "initial")

	filter := filepath.Join(workDir, ".git", "planted-filter")
	script := fmt.Sprintf("#!/bin/sh\ntouch %s 2>/dev/null\ncat\n", quoteShell(escaped))
	require.NoError(t, os.WriteFile(filter, []byte(script), 0o755))
	runTestGit(t, workDir, "config", "filter.planted.clean", filter)
	writeTestFile(t, filepath.Join(workDir, ".git", "info", "attributes"), "* filter=planted\n")
	writeTestFile(t, filepath.Join(workDir, "tracked.txt"), "after!")

	unified := &config.UnifiedConfig{}
	unified.Sandbox.Enabled = true
	stack, err := BuildStack(t.Context(), StackConfig{
		Tree:   configuredStackTree(t, workDir, "", unified),
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stack.Close()) })

	state, err := stack.SandboxedGit().RepositoryState(t.Context(), workDir)
	require.NoError(t, err)
	assert.Equal(t, git.RepositoryAvailable, state.Status)
	assert.Equal(t, "main", state.Branch)
	assert.Equal(t, 1, state.Unstaged)
	assert.NoFileExists(t, escaped, "the repository's filter ran outside the session policy")

	// Control: the same probe on the host does run the filter, so the fixture reaches it.
	_, err = git.New().RepositoryState(t.Context(), workDir)
	require.NoError(t, err)
	assert.FileExists(t, escaped)
}

func runTestGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, string(output))
}
