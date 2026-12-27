package builtin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
)

func TestBuildStack_BashSandboxConfigurationError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	workDir := t.TempDir()
	unified := &config.UnifiedConfig{}
	unified.Sandbox.Enabled = true
	// A declared rule path must be absolute; the policy compiler refuses the
	// section before any sandbox process is constructed.
	unified.Sandbox.Rules = []sandboxpolicy.Rule{{
		Allow: "relative/cache",
		Mode:  sandboxpolicy.ModeReadWrite,
	}}

	stack, err := BuildStack(context.Background(), StackConfig{
		Tree: sessionwire.Tree{
			WorkDir: workDir,
			Sandbox: &sessionwire.Sandbox{
				Enabled: true,
				Rules:   unified.Sandbox.Rules,
			},
		},
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	require.Error(t, err)
	assert.Nil(t, stack)
	assert.Contains(t, err.Error(), "compile sandbox policy")
}

func TestBashSandboxConfig_Disabled(t *testing.T) {
	cfg, err := bashSandboxConfig(StackConfig{
		Tree: disabledStackTree("/tmp/project"),
	}, "/tmp/project")

	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
	assert.Equal(t, "/tmp/project", cfg.WorkDir)
	assert.Empty(t, cfg.Policy.Digest)
}

func TestBashSandboxConfig_Configured(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	workDir := t.TempDir()
	canonicalRoot, err := filepath.EvalSymlinks(workDir)
	require.NoError(t, err)

	home, err := coagenthome.UserHome()
	require.NoError(t, err)

	unified := &config.UnifiedConfig{}
	unified.Sandbox.Enabled = true
	unified.Sandbox.Rules = []sandboxpolicy.Rule{
		{
			Allow: filepath.Join(home, "tool-state"),
			Mode:  sandboxpolicy.ModeReadWrite,
		},
		{
			Allow: "/tmp/build-cache",
			Mode:  sandboxpolicy.ModeReadWrite,
		},
	}

	cfg, err := bashSandboxConfig(StackConfig{
		Tree: configuredStackTree(t, workDir, "", unified),
	}, canonicalRoot)

	require.NoError(t, err)
	assert.True(t, cfg.Enabled)
	assert.Equal(t, workDir, cfg.WorkDir)
	assert.NotEmpty(t, cfg.Policy.Digest)
	assert.True(t, cfg.Policy.AllowsRead("/etc/passwd"), "an ordinary session reads the host filesystem")

	entry, ok := entryWithPath(cfg.Policy.Entries, filepath.Join(home, "tool-state"))
	require.True(t, ok)
	assert.Equal(t, sandboxpolicy.ModeReadWrite, entry.Mode)

	entry, ok = entryWithPath(cfg.Policy.Entries, "/tmp/build-cache")
	require.True(t, ok)
	assert.Equal(t, sandboxpolicy.ModeReadWrite, entry.Mode)
}

func TestBashSandboxConfig_WorktreeTrustsMainGitDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	repoRoot := t.TempDir()
	gitDir := filepath.Join(repoRoot, ".git")
	require.NoError(t, os.Mkdir(gitDir, 0o755))

	// The work tree name contains a dot: the trusted path must not be
	// derived from the work tree basename.
	workDir := filepath.Join(t.TempDir(), "worktrees", "repo-a1b2", "fix-release.v2")
	require.NoError(t, os.MkdirAll(workDir, 0o755))
	canonicalRoot, err := filepath.EvalSymlinks(workDir)
	require.NoError(t, err)

	unified := &config.UnifiedConfig{}
	unified.Sandbox.Enabled = true

	cfg, err := bashSandboxConfig(StackConfig{
		Tree: configuredStackTree(t, workDir, repoRoot, unified),
	}, canonicalRoot)

	require.NoError(t, err)
	assert.True(t, cfg.Enabled)

	entry, ok := entryWithPath(cfg.Policy.Entries, gitDir)
	require.True(t, ok, "a worktree session must receive a read-write entry for the main git dir")
	assert.Equal(t, sandboxpolicy.ModeReadWrite, entry.Mode)

	plain, err := bashSandboxConfig(StackConfig{
		Tree: configuredStackTree(t, workDir, "", unified),
	}, canonicalRoot)

	require.NoError(t, err)
	_, ok = entryWithPath(plain.Policy.Entries, gitDir)
	assert.False(t, ok, "a plain session must not receive an entry for an unrelated repository's git dir")
}

func entryWithPath(entries []sandboxpolicy.Entry, path string) (sandboxpolicy.Entry, bool) {
	for _, entry := range entries {
		if entry.Path == path {
			return entry, true
		}
	}

	return sandboxpolicy.Entry{}, false
}
