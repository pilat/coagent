//go:build integration && linux

package marketplace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestRepoResolver_CancelledCheckKeepsExistingClone(t *testing.T) {
	client, cacheDir, entry := cancellationMarketplaceClone(t)
	path := filepath.Join(cacheDir, "plugin-a", config.SkillsDirName, "test-skill", sessionwire.SkillFileName)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = newRepoResolver(client)(ctx, entry.URL)
	require.ErrorIs(t, err, context.Canceled)
	assert.True(t, client.IsCloned(t.Context(), cacheDir), "cancellation must preserve the existing clone")
	after, err := os.ReadFile(path)
	require.NoError(t, err, "cancellation must preserve the clone's content")
	assert.Equal(t, before, after)
}

func TestMarketplaceCache_CancelledResolveDoesNotPoisonNextSession(t *testing.T) {
	client, cacheDir, entry := cancellationMarketplaceClone(t)
	cache := New(client, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, err := cache.resolve(ctx, entry)
	require.ErrorIs(t, err, context.Canceled)
	skills, agents, err := cache.resolve(t.Context(), entry)
	require.NoError(t, err, "a live session must not inherit another session's cancellation")
	require.Len(t, skills, 1)
	assert.Equal(t, filepath.Join(cacheDir, "plugin-a", config.SkillsDirName), skills[0].path)
	assert.Len(t, agents, 1)
}

func cancellationMarketplaceClone(t *testing.T) (git.Client, string, config.MarketplaceEntry) {
	t.Helper()
	isolateMarketplaceHome(t)
	source := createCacheTestRepo(t, "plugin-a")
	for _, args := range [][]string{
		{"init"},
		{"add", "-A"},
		{
			"-c", "user.name=Fixture",
			"-c", "user.email=fixture@example.invalid",
			"commit", "-m", "test: create marketplace fixture",
		},
	} {
		command := exec.CommandContext(
			t.Context(),
			"git",
			append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...)
		command.Dir = source
		output, err := command.CombinedOutput()
		require.NoError(t, err, "fixture git %v: %s", args, output)
	}
	cacheDir, err := cacheDir("example", "cancellation-fixture")
	require.NoError(t, err)
	client := git.NewMarketplace()
	require.NoError(t, client.Clone(t.Context(), source, cacheDir))
	require.True(t, client.IsCloned(t.Context(), cacheDir))

	return client, cacheDir, config.MarketplaceEntry{
		URL:     "github.com/example/cancellation-fixture",
		Plugins: []string{"plugin-a"},
	}
}
