package marketplace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSources_FollowsConfigurationOrderAndNamesThePlugin(t *testing.T) {
	t.Parallel()

	first := createCacheTestRepo(t, "plug")
	second := createCacheTestRepo(t, "plug")
	service := newService(func(_ context.Context, url string) (string, error) {
		if url == "github.com/fixture-owner/first" {
			return first, nil
		}

		return second, nil
	}, time.Minute)
	service.marketplaces = []config.MarketplaceEntry{
		{URL: "github.com/fixture-owner/second", Plugins: []string{"plug"}},
		{URL: "github.com/fixture-owner/first", Plugins: []string{"plug"}},
	}

	skills, agents := service.Sources(t.Context())
	require.Len(t, skills, 2)
	require.Len(t, agents, 2)
	for index, repository := range []string{second, first} {
		assert.Equal(t, "plug", skills[index].Plugin)
		assert.Equal(t, "test-skill", skills[index].Name)
		assert.Contains(t, skills[index].Path, repository)
		assert.Equal(t, []byte("# skill"), skills[index].Content)
		assert.Equal(t, "plug", agents[index].Plugin)
		assert.Equal(t, "test-agent", agents[index].Name)
		assert.Contains(t, agents[index].Path, repository)
		assert.Equal(t, []byte("# agent"), agents[index].Content)
	}
}

func TestSources_AFailedMarketplaceLeavesTheOthers(t *testing.T) {
	t.Parallel()

	repository := createCacheTestRepo(t, "plug")
	service := newService(func(_ context.Context, url string) (string, error) {
		if url == "github.com/fixture-owner/broken" {
			return "", assert.AnError
		}

		return repository, nil
	}, time.Minute)
	service.marketplaces = []config.MarketplaceEntry{
		{URL: "github.com/fixture-owner/broken", Plugins: []string{"plug"}},
		{URL: "github.com/fixture-owner/working", Plugins: []string{"plug"}},
	}

	skills, agents := service.Sources(t.Context())
	require.Len(t, skills, 1)
	require.Len(t, agents, 1)
	assert.Equal(t, "test-skill", skills[0].Name)
	assert.Equal(t, "plug", skills[0].Plugin)
	assert.Equal(t, "test-agent", agents[0].Name)
	assert.Equal(t, "plug", agents[0].Plugin)
}

func TestSources_UnreadableDirectoryKeepsLoggingContext(t *testing.T) {
	t.Parallel()

	repository := createCacheTestRepo(t, "plug")
	service := newService(func(_ context.Context, _ string) (string, error) {
		return repository, nil
	}, time.Minute)
	entry := config.MarketplaceEntry{
		URL:     "github.com/fixture-owner/sources",
		Plugins: []string{"plug"},
	}
	service.marketplaces = []config.MarketplaceEntry{entry}

	core, logs := observer.New(zap.WarnLevel)
	ctx := logger.ToContext(t.Context(), zap.New(core).With(zap.String("run", "fixture-run")))

	// Cache the layout first so replacing the directory reaches the source reader.
	_, _, err := service.resolve(ctx, entry)
	require.NoError(t, err)
	agentsDir := filepath.Join(repository, "plug", config.AgentsDirName)
	require.NoError(t, os.Rename(agentsDir, agentsDir+"-saved"))
	require.NoError(t, os.WriteFile(agentsDir, []byte("not a directory"), 0o600))

	skills, agents := service.Sources(ctx)
	require.Len(t, skills, 1)
	assert.Equal(t, "test-skill", skills[0].Name)
	assert.Equal(t, "plug", skills[0].Plugin)
	assert.Equal(t, []byte("# skill"), skills[0].Content)
	assert.Empty(t, agents)

	unreadable := logs.FilterMessage("marketplace_sources_unreadable").All()
	require.Len(t, unreadable, 1)
	assert.Equal(t, "marketplace.sources", unreadable[0].LoggerName)
	assert.Equal(t, "fixture-run", unreadable[0].ContextMap()["run"])
	assert.Equal(t, "plug", unreadable[0].ContextMap()["plugin"])
}

func marketplaceSourceNamed(sources []sessionwire.SourceFile, plugin, name string) *sessionwire.SourceFile {
	for index := range sources {
		if sources[index].Plugin == plugin && sources[index].Name == name {
			return &sources[index]
		}
	}

	return nil
}
