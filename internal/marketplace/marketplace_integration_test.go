//go:build integration && linux

package marketplace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	coagentgit "github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	fixtureMarketplaceURL = "github.com/example/acme-marketplace"
	fixturePluginName     = "test-plugin"
)

type localRepoGitClient struct {
	delegate      coagentgit.Client
	sourceDir     string
	cloneCalls    int
	pullCalls     int
	lastRemoteURL string
}

func (c *localRepoGitClient) Clone(ctx context.Context, remoteURL, destPath string) error {
	c.cloneCalls++
	c.lastRemoteURL = remoteURL

	return c.delegate.Clone(ctx, c.sourceDir, destPath)
}

func (c *localRepoGitClient) Pull(ctx context.Context, repoPath string) error {
	c.pullCalls++

	return c.delegate.Pull(ctx, repoPath)
}

func (c *localRepoGitClient) IsCloned(ctx context.Context, repoPath string) bool {
	return c.delegate.IsCloned(ctx, repoPath)
}

func (c *localRepoGitClient) GetRemoteURL(ctx context.Context, repoPath string) (string, error) {
	return c.delegate.GetRemoteURL(ctx, repoPath)
}

func (c *localRepoGitClient) HealthCheck(ctx context.Context, repoPath string) error {
	return c.delegate.HealthCheck(ctx, repoPath)
}

func (c *localRepoGitClient) RepositoryState(ctx context.Context, workDir string) (coagentgit.RepositoryState, error) {
	return c.delegate.RepositoryState(ctx, workDir)
}

func (c *localRepoGitClient) Branch(ctx context.Context, workDir string) (string, error) {
	return c.delegate.Branch(ctx, workDir)
}

func (c *localRepoGitClient) GlobalIdentity(ctx context.Context) (coagentgit.Identity, error) {
	return c.delegate.GlobalIdentity(ctx)
}

func TestIntegration_Marketplace_LocalGitRepository(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	sourceDir := newLocalMarketplaceRepository(t)
	gitClient := &localRepoGitClient{delegate: coagentgit.NewMarketplace(), sourceDir: sourceDir}
	entry := fixtureMarketplaceEntry()
	service := New(gitClient, []config.MarketplaceEntry{entry})
	skills, agents := service.Sources(context.Background())
	assert.Len(t, skills, 1)
	assert.Len(t, agents, 1)
	assert.Equal(t, 1, gitClient.cloneCalls)
	assert.Equal(t, "https://"+fixtureMarketplaceURL, gitClient.lastRemoteURL)

	assert.NotNil(t, marketplaceSourceNamed(skills, fixturePluginName, "test-skill"))
	assert.NotNil(t, marketplaceSourceNamed(agents, fixturePluginName, "test-agent"))

	cacheDir := filepath.Join(
		home,
		coagenthome.DirName,
		coagenthome.CacheDirName,
		coagenthome.MarketplacesDirName,
		"example",
		"acme-marketplace",
	)
	assert.DirExists(t, cacheDir)
}

func TestIntegration_Marketplace_DiskCachePullsLocalRepository(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Setenv("HOME", t.TempDir())
	sourceDir := newLocalMarketplaceRepository(t)
	gitClient := &localRepoGitClient{delegate: coagentgit.NewMarketplace(), sourceDir: sourceDir}
	entry := fixtureMarketplaceEntry()

	first := New(gitClient, []config.MarketplaceEntry{entry})
	first.Sources(context.Background())
	assert.Equal(t, 1, gitClient.cloneCalls)

	addFixtureSkill(t, sourceDir, "second-skill")
	commitLocalRepository(t, sourceDir, "add second skill")

	second := New(gitClient, []config.MarketplaceEntry{entry})
	skills, _ := second.Sources(context.Background())
	assert.NotNil(t, marketplaceSourceNamed(skills, fixturePluginName, "second-skill"))
	assert.Equal(t, 1, gitClient.cloneCalls, "disk cache must prevent a second clone")
	assert.Equal(t, 1, gitClient.pullCalls, "a fresh in-memory cache must refresh the disk clone")
}

func fixtureMarketplaceEntry() config.MarketplaceEntry {
	return config.MarketplaceEntry{URL: fixtureMarketplaceURL, Plugins: []string{fixturePluginName}}
}

// A cache clone whose local state git rejects must heal on the next resolve
// instead of warning forever: the production failure was an index plus
// AppleDouble ._-prefixed pack junk left behind by a foreign-metadata restore.
func TestIntegration_Marketplace_RecoversCorruptClone(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Setenv("HOME", t.TempDir())
	sourceDir := newLocalMarketplaceRepository(t)
	gitClient := &localRepoGitClient{delegate: coagentgit.NewMarketplace(), sourceDir: sourceDir}
	entry := fixtureMarketplaceEntry()

	first := New(gitClient, []config.MarketplaceEntry{entry})
	first.Sources(context.Background())

	owner, repo, err := parseGitHubURL(fixtureMarketplaceURL)
	require.NoError(t, err)
	cacheDir, err := cacheDir(owner, repo)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(
		filepath.Join(cacheDir, ".git", "index"), []byte("garbage-not-an-index-file"), 0o644))

	packDir := filepath.Join(cacheDir, ".git", "objects", "pack")
	packEntries, err := os.ReadDir(packDir)
	require.NoError(t, err)

	for _, e := range packEntries {
		if strings.HasSuffix(e.Name(), ".idx") {
			require.NoError(t, os.WriteFile(
				filepath.Join(packDir, "._"+e.Name()), []byte("AppleDouble junk"), 0o644))
		}
	}

	addFixtureSkill(t, sourceDir, "recovered-skill")
	commitLocalRepository(t, sourceDir, "add recovered skill")

	second := New(gitClient, []config.MarketplaceEntry{entry})
	skills, _ := second.Sources(context.Background())
	assert.NotNil(t, marketplaceSourceNamed(skills, fixturePluginName, "recovered-skill"),
		"recovery must replace the broken clone with fresh content")
}

func newLocalMarketplaceRepository(t *testing.T) string {
	t.Helper()

	dir := createMockMarketplaceRepo(t, "example", "acme-marketplace", map[string]mockPlugin{
		fixturePluginName: {
			manifest: pluginManifest{Name: fixturePluginName, Version: "1.0.0", Description: "fixture plugin"},
			skills:   []mockSkill{{name: "test-skill", content: "# Test Skill"}},
			agents:   []mockAgent{{name: "test-agent", content: "# Test Agent"}},
		},
	})

	runLocalGit(t, dir, "init")
	runLocalGit(t, dir, "config", "core.hooksPath", "/dev/null")
	commitLocalRepository(t, dir, "initial fixture")

	return dir
}

func addFixtureSkill(t *testing.T, repoDir, name string) {
	t.Helper()

	dir := filepath.Join(repoDir, fixturePluginName, config.SkillsDirName, name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, sessionwire.SkillFileName), []byte("# "+name), 0o644))
}

func commitLocalRepository(t *testing.T, dir, message string) {
	t.Helper()

	runLocalGit(t, dir, "add", "-A")
	runLocalGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", message)
}

func runLocalGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_ASKPASS=")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, output)
}
