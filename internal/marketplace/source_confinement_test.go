package marketplace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLoadSkills_MarketplaceEscapingSymlinkRejected(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	skillsDir := filepath.Join(repo, "plugins", "plug", config.SkillsDirName)
	outside := filepath.Join(base, "outside")
	require.NoError(t, os.MkdirAll(skillsDir, 0o755))
	require.NoError(t, os.MkdirAll(outside, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(outside, "secrets.txt"),
		[]byte("outside secret"),
		0o644,
	))
	require.NoError(t, os.Symlink(
		filepath.Join(outside, "secrets.txt"),
		filepath.Join(skillsDir, "escape.md"),
	))
	require.NoError(t, os.WriteFile(filepath.Join(skillsDir, "ok.md"), []byte("fine skill"), 0o644))

	files := (sourceDir{path: skillsDir, pluginName: "plug", root: repo}).read(t.Context(), sessionwire.ReadSkillFiles)

	assert.Nil(t, sourceNamed(files, "plug:escape"))
	require.NotNil(t, sourceNamed(files, "plug:ok"))
}

// The containment root is the repository clone, not the cache base: a symlink
// crossing to a sibling repo under the same cache base must be denied.
func TestLoadSkills_MarketplaceSiblingRepoSymlinkRejected(t *testing.T) {
	base := t.TempDir()
	cacheBase := filepath.Join(base, "cache")
	repoA := filepath.Join(cacheBase, "owner", "repo-a")
	repoB := filepath.Join(cacheBase, "owner", "repo-b")
	skillsDir := filepath.Join(repoA, "plugins", "plug", config.SkillsDirName)
	require.NoError(t, os.MkdirAll(skillsDir, 0o755))
	require.NoError(t, os.MkdirAll(repoB, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repoB, "secret.md"), []byte("sibling secret"), 0o644))
	require.NoError(t, os.Symlink(
		filepath.Join(repoB, "secret.md"),
		filepath.Join(skillsDir, "sneak.md"),
	))

	files := (sourceDir{path: skillsDir, pluginName: "plug", root: repoA}).read(t.Context(), sessionwire.ReadSkillFiles)

	assert.Nil(t, sourceNamed(files, "plug:sneak"))
}

func sourceNamed(files []sessionwire.SourceFile, name string) *sessionwire.SourceFile {
	for index := range files {
		if files[index].Plugin+":"+files[index].Name == name {
			return &files[index]
		}
	}

	return nil
}
