//go:build unix

package safefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProject_FollowsALinkOnlyInsideTheProject(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "project")
	outside := filepath.Join(base, "project-other") // Shares the project's name as a prefix.
	for folder, content := range map[string]string{filepath.Join(dir, "docs"): "inside", outside: "outside"} {
		require.NoError(t, os.MkdirAll(folder, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(folder, "guide.md"), []byte(content), 0o600))
	}
	for name, target := range map[string]string{
		"relative":        "docs/guide.md",
		"absolute":        filepath.Join(dir, "docs", "guide.md"),
		"folder":          filepath.Join(dir, "docs"),
		"escape-relative": "../project-other/guide.md",
		"escape-absolute": filepath.Join(outside, "guide.md"),
		"escape-folder":   outside,
		"escape-chain":    "escape-absolute",
	} {
		require.NoError(t, os.Symlink(target, filepath.Join(dir, name)))
	}
	project, err := OpenProject(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, project.Close()) })
	alias := filepath.Join(base, "project-link")
	require.NoError(t, os.Symlink(dir, alias))
	throughAlias, err := OpenProject(alias)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, throughAlias.Close()) })
	content, err := throughAlias.ReadFile(filepath.Join(alias, "absolute"))
	require.NoError(t, err)
	assert.Equal(t, "inside", string(content))

	for _, name := range []string{"docs/guide.md", "relative", "absolute", "folder/guide.md", "docs/../relative"} {
		content, err := project.ReadFile(dir + "/" + name)
		require.NoError(t, err, name)
		assert.Equal(t, "inside", string(content), name)
		info, err := project.Stat(dir + "/" + name)
		require.NoError(t, err, name)
		assert.Equal(t, int64(len("inside")), info.Size(), name)
	}

	for _, name := range []string{
		"../project-other/guide.md", "escape-relative", "escape-absolute", "escape-folder", "escape-folder/guide.md",
		"escape-chain",
	} {
		_, err := project.ReadFile(dir + "/" + name)
		require.ErrorIs(t, err, ErrOutsideProject, name)
		_, err = project.Stat(dir + "/" + name)
		require.ErrorIs(t, err, ErrOutsideProject, name)
	}
}

func TestProject_ReportsALinkWithoutATarget(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "docs"), 0o700))
	require.NoError(t, os.Symlink("/not-in-the-box", filepath.Join(dir, "dangling")))
	require.NoError(t, os.Symlink(filepath.Join(dir, "docs"), filepath.Join(dir, "linked")))
	project, err := OpenProject(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, project.Close()) })

	for _, name := range []string{"dangling", "dangling/guide.md"} {
		_, err := project.ReadFile(filepath.Join(dir, name))
		require.ErrorContains(t, err, "link has no target", name)
		require.NotErrorIs(t, err, os.ErrNotExist, name)
	}

	for _, name := range []string{"missing.md", "docs/missing.md", "linked/missing.md"} {
		_, err := project.ReadFile(filepath.Join(dir, name))
		require.ErrorIs(t, err, os.ErrNotExist, name)
	}
}

func TestProject_OpenListsAFolder(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "docs", "nested"), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(dir, "docs"), filepath.Join(dir, "linked")))
	project, err := OpenProject(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, project.Close()) })

	for name, want := range map[string][]string{"": {"docs", "linked"}, "docs": {"nested"}, "linked": {"nested"}} {
		folder, err := project.Open(filepath.Join(dir, name))
		require.NoError(t, err, name)
		names, err := folder.Readdirnames(-1)
		require.NoError(t, err, name)
		require.NoError(t, folder.Close())
		assert.ElementsMatch(t, want, names, name)
	}
}
