package marketplace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestRepoResolver_CancelledCheckKeepsCachedCloneWithoutGit(t *testing.T) {
	client, cacheDir, entry := cancelledContextRepository(t)
	path := filepath.Join(cacheDir, "plugin-a", config.SkillsDirName, "test-skill", sessionwire.SkillFileName)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.False(t, client.IsCloned(ctx, cacheDir))
	_, err = newRepoResolver(client)(ctx, entry.URL)
	require.ErrorIs(t, err, context.Canceled)
	after, err := os.ReadFile(path)
	require.NoError(t, err, "cancellation must preserve the cached clone")
	assert.Equal(t, before, after)
	assert.Zero(t, client.cloneCalls)
}

func TestMarketplaceCache_CancelledResolveDoesNotPoisonNextSessionWithoutGit(t *testing.T) {
	client, _, entry := cancelledContextRepository(t)
	cache := New(client, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := cache.resolve(ctx, entry)
	require.ErrorIs(t, err, context.Canceled)
	skills, agents, err := cache.resolve(t.Context(), entry)
	require.NoError(t, err, "a live session must not inherit another caller's cancellation")
	assert.Len(t, skills, 1)
	assert.Len(t, agents, 1)
}

func cancelledContextRepository(t *testing.T) (*recoveryGitClient, string, config.MarketplaceEntry) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	client := &recoveryGitClient{cloned: true}
	_, cacheDir := recoveryTestResolver(t, client)
	source := createCacheTestRepo(t, "plugin-a")
	require.NoError(t, os.MkdirAll(filepath.Dir(cacheDir), 0o755))
	require.NoError(t, os.Rename(source, cacheDir))
	return client, cacheDir, config.MarketplaceEntry{
		URL:     "github.com/owner/repo",
		Plugins: []string{"plugin-a"},
	}
}
