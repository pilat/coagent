//go:build integration && linux

package marketplace

import (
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

func TestRepoResolver_DamagedConfigIsReplaced(t *testing.T) {
	client, cacheDir, entry := cancellationMarketplaceClone(t)
	routeMarketplaceCloneLocally(t, client, cacheDir, entry)
	require.NoError(t, os.WriteFile(filepath.Join(cacheDir, ".git", "config"), []byte("[broken\n"), 0o644))
	marker := filepath.Join(cacheDir, "discarded")
	require.NoError(t, os.WriteFile(marker, []byte("damaged clone"), 0o644))
	require.False(t, client.IsCloned(t.Context(), cacheDir))

	got, err := newRepoResolver(client)(t.Context(), entry.URL)
	require.NoError(t, err, "a damaged git config must be replaced with a fresh clone")
	assert.Equal(t, cacheDir, got)
	assert.True(t, client.IsCloned(t.Context(), cacheDir))
	assert.NoFileExists(t, marker)
	assert.FileExists(
		t,
		filepath.Join(cacheDir, "plugin-a", config.SkillsDirName, "test-skill", sessionwire.SkillFileName),
	)
}

func TestRepoResolver_CacheInsideAnotherRepositoryIsReplaced(t *testing.T) {
	client, cacheDir, entry := cancellationMarketplaceClone(t)
	routeMarketplaceCloneLocally(t, client, cacheDir, entry)
	require.NoError(t, os.Rename(filepath.Join(cacheDir, ".git"), filepath.Join(t.TempDir(), "displaced-git")))
	outer := filepath.Dir(filepath.Dir(cacheDir))
	command := exec.CommandContext(t.Context(), "git", "-c", "core.hooksPath=/dev/null", "init", outer)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "%s", output)
	marker := filepath.Join(cacheDir, "discarded")
	require.NoError(t, os.WriteFile(marker, []byte("half-removed clone"), 0o644))
	require.False(t, client.IsCloned(t.Context(), cacheDir))

	got, err := newRepoResolver(client)(t.Context(), entry.URL)
	require.NoError(t, err)
	assert.Equal(t, cacheDir, got)
	assert.True(t, client.IsCloned(t.Context(), cacheDir), "an enclosing repository is not a cache clone")
	assert.NoFileExists(t, marker, "the incomplete cache must be replaced")
	assert.FileExists(
		t,
		filepath.Join(cacheDir, "plugin-a", config.SkillsDirName, "test-skill", sessionwire.SkillFileName),
	)
}

func routeMarketplaceCloneLocally(t *testing.T, client git.Client, cacheDir string, entry config.MarketplaceEntry) {
	t.Helper()
	source, err := client.GetRemoteURL(t.Context(), cacheDir)
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+source+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://"+entry.URL)
}
