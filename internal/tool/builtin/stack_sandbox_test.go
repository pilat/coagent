package builtin

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
)

func TestBuildStack_RefusesARuleThatDoesNotCompile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	workDir := t.TempDir()
	// Relative grants must be refused before any tool is built.
	rules := []sandboxpolicy.Rule{{
		Allow: "relative/cache",
		Mode:  sandboxpolicy.ModeReadWrite,
	}}

	stack, err := BuildStack(context.Background(), StackConfig{
		Tree: sessionwire.Tree{
			WorkDir: workDir,
			Sandbox: &sessionwire.Sandbox{
				Enabled: true,
				Rules:   rules,
			},
		},
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	require.Error(t, err)
	assert.Nil(t, stack)
	assert.Contains(t, err.Error(), "compile sandbox policy")
}

func TestSandboxPolicy_DisabledIsEmpty(t *testing.T) {
	policy, err := sandboxPolicy(StackConfig{
		Tree: disabledStackTree("/tmp/project"),
	})

	require.NoError(t, err)
	assert.Empty(t, policy.Entries)
	assert.Empty(t, policy.Digest)
}

func TestSandboxPolicy_Configured(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	workDir := t.TempDir()
	home, err := coagenthome.UserHome()
	require.NoError(t, err)

	rules := sandboxpolicy.Request{GlobalRules: []sandboxpolicy.Rule{
		{
			Allow: filepath.Join(home, "tool-state"),
			Mode:  sandboxpolicy.ModeReadWrite,
		},
		{
			Allow: "/tmp/build-cache",
			Mode:  sandboxpolicy.ModeReadWrite,
		},
	}}

	policy, err := sandboxPolicy(StackConfig{
		Tree: configuredStackTree(t, workDir, rules),
	})

	require.NoError(t, err)
	assert.NotEmpty(t, policy.Digest)
	assert.True(t, policy.AllowsRead("/etc/passwd"), "an ordinary policy permits host reads")

	entry, ok := entryWithPath(policy.Entries, filepath.Join(home, "tool-state"))
	require.True(t, ok)
	assert.Equal(t, sandboxpolicy.ModeReadWrite, entry.Mode)

	entry, ok = entryWithPath(policy.Entries, "/tmp/build-cache")
	require.True(t, ok)
	assert.Equal(t, sandboxpolicy.ModeReadWrite, entry.Mode)
}

func entryWithPath(entries []sandboxpolicy.Entry, path string) (sandboxpolicy.Entry, bool) {
	for _, entry := range entries {
		if entry.Path == path {
			return entry, true
		}
	}

	return sandboxpolicy.Entry{}, false
}
