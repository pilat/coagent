//go:build linux

package marketplace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

// A dead remote must cost one resolver attempt per window: without a negative entry
// every Resolve re-pays the git clone timeout under the per-URL lock.
func TestMarketplaceCache_ResolverErrorIsNegativelyCached(t *testing.T) {
	var callCount atomic.Int32

	resolver := func(_ context.Context, _ string) (string, error) {
		callCount.Add(1)
		return "", assert.AnError
	}

	cache := newService(resolver, 10*time.Minute)
	entry := config.MarketplaceEntry{URL: "github.com/owner/repo", Plugins: []string{"plugin-a"}}

	_, _, err := cache.resolve(context.Background(), entry)
	require.Error(t, err)
	require.ErrorIs(t, err, assert.AnError)

	_, _, err = cache.resolve(context.Background(), entry)
	require.Error(t, err, "the failure must still be reported to the caller")
	require.ErrorIs(t, err, assert.AnError)

	assert.Equal(t, int32(1), callCount.Load(), "a failed resolve must be attempted once per window")
}

// A negative entry expires on its own shorter clock so a recovered remote is
// picked up long before the success TTL would allow.
func TestMarketplaceCache_NegativeEntryExpiresBeforeSuccessTTL(t *testing.T) {
	repoDir := createCacheTestRepo(t, "plugin-a")

	var callCount atomic.Int32

	resolver := func(_ context.Context, _ string) (string, error) {
		if callCount.Add(1) == 1 {
			return "", assert.AnError
		}

		return repoDir, nil
	}

	now := time.Now()
	cache := newService(resolver, 30*time.Minute)
	impl := cache
	impl.now = func() time.Time { return now }

	entry := config.MarketplaceEntry{URL: "github.com/owner/repo", Plugins: []string{"plugin-a"}}

	_, _, err := cache.resolve(context.Background(), entry)
	require.Error(t, err)

	impl.now = func() time.Time { return now.Add(failedMarketplaceTTL + time.Second) }

	skills, _, err := cache.resolve(context.Background(), entry)
	require.NoError(t, err)
	assert.Len(t, skills, 1)
	assert.Equal(t, int32(2), callCount.Load())
}

// Two config entries for the same URL with disjoint plugin lists: the loaded set
// must follow the config, not which entry warmed the cache first.
func TestMarketplaceCache_SameURLDisjointPluginLists(t *testing.T) {
	repoDir := createCacheTestRepo(t, "plugin-a")
	writeCachePlugin(t, repoDir, "plugin-b")

	var callCount atomic.Int32

	resolver := func(_ context.Context, _ string) (string, error) {
		callCount.Add(1)
		return repoDir, nil
	}

	cache := newService(resolver, 10*time.Minute)

	skillsA, agentsA, err := cache.resolve(context.Background(), config.MarketplaceEntry{
		URL: "github.com/owner/repo", Plugins: []string{"plugin-a"},
	})
	require.NoError(t, err)
	require.Len(t, skillsA, 1)
	assert.Equal(t, "plugin-a", skillsA[0].pluginName)
	require.Len(t, agentsA, 1)

	skillsB, agentsB, err := cache.resolve(context.Background(), config.MarketplaceEntry{
		URL: "github.com/owner/repo", Plugins: []string{"plugin-b"},
	})
	require.NoError(t, err)
	require.Len(t, skillsB, 1, "plugin-b must be scanned even though plugin-a warmed the cache")
	assert.Equal(t, "plugin-b", skillsB[0].pluginName)
	require.Len(t, agentsB, 1)

	assert.Equal(t, int32(1), callCount.Load(), "a cached repo path must be re-scanned, not re-cloned")
}

// writeCachePlugin adds one manifest-bearing plugin with skills/ and agents/ to repoDir.
func writeCachePlugin(t *testing.T, repoDir, pluginName string) {
	t.Helper()

	pluginDir := filepath.Join(repoDir, pluginName)

	manifestDir := filepath.Join(pluginDir, pluginManifestDirName)
	require.NoError(t, os.MkdirAll(manifestDir, 0o755))

	data, err := json.Marshal(pluginManifest{Name: pluginName, Version: "1.0.0"})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(manifestDir, pluginManifestFileName), data, 0o644))

	skillsDir := filepath.Join(pluginDir, config.SkillsDirName, "test-skill")
	require.NoError(t, os.MkdirAll(skillsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(skillsDir, sessionwire.SkillFileName), []byte("# skill"), 0o644))

	agentsDir := filepath.Join(pluginDir, config.AgentsDirName)
	require.NoError(t, os.MkdirAll(agentsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(agentsDir, "test-agent.md"), []byte("# agent"), 0o644))
}
