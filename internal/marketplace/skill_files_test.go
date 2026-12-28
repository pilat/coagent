package marketplace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSources_BringTheOtherFilesOfASkill(t *testing.T) {
	repository := createCacheTestRepo(t, "plug")
	skill := filepath.Join(repository, "plug", config.SkillsDirName, "test-skill")
	require.NoError(t, os.MkdirAll(filepath.Join(skill, "scripts"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(skill, "scripts", "run.sh"), []byte("echo walk\n"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(skill, "reference.md"), []byte("reference"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "shared.md"), []byte("clone sibling"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(repository, "shared.md"), filepath.Join(skill, "linked.md")))
	require.NoError(t, os.Symlink("test-skill", filepath.Join(filepath.Dir(skill), "linked-folder")))
	service := newService(func(context.Context, string) (string, error) {
		return repository, nil
	}, time.Minute)
	service.marketplaces = []config.MarketplaceEntry{{URL: "example.com/fixture/skills", Plugins: []string{"plug"}}}

	skills, agents := service.Sources(t.Context())
	require.Len(t, skills, 2)
	for _, name := range []string{"test-skill", "linked-folder"} {
		got := marketplaceSourceNamed(skills, "plug", name)
		require.NotNil(t, got)
		assert.Equal(t, []byte("# skill"), got.Content)
		assert.Equal(t, []sessionwire.SkillFile{
			{Path: "reference.md", Content: []byte("reference")},
			{Path: "scripts/run.sh", Content: []byte("echo walk\n")},
		}, got.Files)
		assert.Equal(t, []string{"linked.md (a link or not a regular file)"}, got.Skipped)
	}
	require.Len(t, agents, 1)
	assert.Empty(t, agents[0].Files)
	assert.Empty(t, agents[0].Skipped)
}

func TestSources_PreservesCloneAliasesAndDotSkillFolders(t *testing.T) {
	repository := createCacheTestRepo(t, "plug")
	skillsDir := filepath.Join(repository, "plug", config.SkillsDirName)
	agentsDir := filepath.Join(repository, "plug", config.AgentsDirName)
	require.NoError(t, os.WriteFile(filepath.Join(repository, "single.md"), []byte("single skill"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "scout.md"), []byte("agent definition"), 0o600))
	require.NoError(t, os.Symlink("../../single.md", filepath.Join(skillsDir, "single.md")))
	require.NoError(t, os.Symlink("../../scout.md", filepath.Join(agentsDir, "scout.md")))
	folder := filepath.Join(repository, "shared-skill")
	require.NoError(t, os.Mkdir(folder, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "body.md"), []byte("linked document"), 0o600))
	require.NoError(t, os.Symlink("body.md", filepath.Join(folder, sessionwire.SkillFileName)))
	require.NoError(t, os.Symlink("../../shared-skill", filepath.Join(skillsDir, "linked-folder")))
	require.NoError(t, os.Mkdir(filepath.Join(skillsDir, ".dot-skill"), 0o700))
	require.NoError(
		t,
		os.WriteFile(filepath.Join(skillsDir, ".dot-skill", sessionwire.SkillFileName), []byte("dot skill"), 0o600),
	)
	service := newService(func(context.Context, string) (string, error) {
		return repository, nil
	}, time.Minute)
	service.marketplaces = []config.MarketplaceEntry{{URL: "example.com/fixture/skills", Plugins: []string{"plug"}}}
	skills, agents := service.Sources(t.Context())
	require.Len(t, skills, 4)
	require.Len(t, agents, 2)
	for name, text := range map[string]string{"single": "single skill", "linked-folder": "linked document", ".dot-skill": "dot skill"} {
		source := marketplaceSourceNamed(skills, "plug", name)
		require.NotNil(t, source)
		assert.Equal(t, text, string(source.Content))
	}
	single := marketplaceSourceNamed(skills, "plug", "single")
	assert.Empty(t, single.Files)
	scout := marketplaceSourceNamed(agents, "plug", "scout")
	require.NotNil(t, scout)
	assert.Equal(t, "agent definition", string(scout.Content))
	assert.Empty(t, scout.Files)
}

func TestSources_LimitsFilesAcrossPluginFolders(t *testing.T) {
	repository := t.TempDir()
	plugins := []string{"first", "second", "third"}
	for _, plugin := range plugins {
		writeCachePlugin(t, repository, plugin)
		folder := filepath.Join(repository, plugin, config.SkillsDirName, "test-skill")
		for index := range 3 {
			file := filepath.Join(folder, fmt.Sprintf("file-%d", index))
			require.NoError(t, os.WriteFile(file, make([]byte, (2<<20)-100), 0o600))
		}
	}
	service := newService(func(context.Context, string) (string, error) {
		return repository, nil
	}, time.Minute)
	service.marketplaces = []config.MarketplaceEntry{{URL: "example.com/fixture/skills", Plugins: plugins}}
	skills, _ := service.Sources(t.Context())
	require.Len(t, skills, 3)
	assert.Equal(t, "first", skills[0].Plugin)
	assert.Empty(t, skills[0].Files, "the collected plugin folders must already fit the bundle")
	assert.Len(t, skills[1].Files, 3)
	assert.Len(t, skills[2].Files, 3)
}
