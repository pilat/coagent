package managerdiscovery

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

func TestListSkills_MergesItsSources(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := filepath.Join(home, "project")
	plugin := filepath.Join(
		home,
		".coagent",
		"cache",
		"marketplaces",
		"fixture-owner",
		"fixture-repo",
		"plugins",
		"plug",
	)
	writeDiscoverySource(t, filepath.Join(plugin, ".claude-plugin", "plugin.json"), `{"name":"plug","version":"1.0.0"}`)
	for _, source := range []struct {
		path        string
		name        string
		description string
	}{
		{path: filepath.Join(plugin, "skills", "market-guide", "SKILL.md"), name: "market-guide", description: "Marketplace guide"},
		{path: filepath.Join(home, ".coagent", "skills", "global-guide", "SKILL.md"), name: "global-guide", description: "Global guide"},
		{path: filepath.Join(home, ".coagent", "skills", "same", "SKILL.md"), name: "same", description: "Global loses"},
		{path: filepath.Join(project, ".claude", "skills", "same", "SKILL.md"), name: "same", description: "Project wins"},
		{path: filepath.Join(project, ".claude", "skills", "project-guide", "SKILL.md"), name: "project-guide", description: "Project guide"},
	} {
		writeDiscoverySource(
			t,
			source.path,
			"---\nname: "+source.name+"\ndescription: "+source.description+"\n---\nFixture body.\n",
		)
	}
	store, db := newProjectTestManager(t)
	projectID, err := store.GetOrCreateProject(t.Context(), project)
	require.NoError(t, err)
	root := sessionstoretest.BareRoot(t, db, projectID, "fixture-model", "", nil)
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{Marketplaces: []config.MarketplaceEntry{{
		URL:     "github.com/fixture-owner/fixture-repo",
		Plugins: []string{"plug"},
	}}}}
	svc := New(store, environment.New(nil, nil), cfg, discoveryMarketplaces(cfg))
	result, err := svc.ListSkills(t.Context(), controllerapi.ConfigSkillsData{SessionID: root})
	require.NoError(t, err)
	assert.Equal(t, []controllerapi.ConfigSkillInfo{
		{Name: "global-guide", Description: "Global guide"},
		{Name: "plug:market-guide", Description: "Marketplace guide"},
		{Name: "project-guide", Description: "Project guide"},
		{Name: "same", Description: "Project wins"},
	}, result.Skills)
}

func writeDiscoverySource(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}
