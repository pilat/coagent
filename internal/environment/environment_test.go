package environment

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/git"
)

func TestForkWorktree_Abandon(t *testing.T) {
	clone := setupClone(t)
	created, err := New(
		&config.UnifiedConfig{ProjectsRoot: t.TempDir(), WorktreesRoot: t.TempDir()},
		nil,
	).ForkWorktree(t.Context(), clone, "abandoned", true)
	require.NoError(t, err)
	attributes := map[string]any{}
	created.StampAttributes(attributes)
	assert.Equal(t, clone, attributes["repo_root"])
	original := errors.New("registration failed")
	require.ErrorIs(t, created.Abandon(original), original)
	assert.NoDirExists(t, created.WorkDir)
	exists, err := git.NewWorktreeClient().BranchExists(t.Context(), clone, "abandoned")
	require.NoError(t, err)
	assert.False(t, exists)
	require.ErrorContains(t, created.Abandon(original), "delete branch")
	require.ErrorIs(t, (Environment{}).Abandon(original), original)
	for _, plain := range []Environment{{}, plainProject(t)} {
		assert.Same(t, original, plain.Abandon(original))
		attributes := map[string]any{"keep": "value"}
		plain.StampAttributes(attributes)
		assert.Equal(t, map[string]any{"keep": "value"}, attributes)
		if plain.WorkDir != "" {
			assert.DirExists(t, plain.WorkDir)
		}
	}
}

func plainProject(t *testing.T) Environment {
	t.Helper()
	created, err := New(&config.UnifiedConfig{ProjectsRoot: t.TempDir()}, nil).CreateProject(t.Context(), "plain")
	require.NoError(t, err)
	return created
}
