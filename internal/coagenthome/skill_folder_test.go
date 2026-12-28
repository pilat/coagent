package coagenthome

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type skillFolderCase struct {
	name        string
	openRefused bool
	textRefused bool
}

func TestOpenSkillFolder(t *testing.T) {
	for _, test := range []skillFolderCase{
		{name: "plain folder"},
		{name: "linked skills"},
		{name: "linked entry"},
		{name: "relative entry"},
		{name: "linked coagent home"},
		{name: "replaced target", openRefused: true},
		{name: "replaced ancestor", openRefused: true},
		{name: "linked entry in linked skills", openRefused: true},
		{name: "document linked outside", textRefused: true},
		{name: "document linked inside", textRefused: true},
	} {
		t.Run(test.name, func(t *testing.T) { checkOpenSkillFolder(t, test) })
	}
}

func checkOpenSkillFolder(t *testing.T, test skillFolderCase) {
	t.Helper()
	actual, outside := prepareGlobalSkillCase(t, test)
	folder, err := OpenSkillFolder("walk")
	if test.openRefused {
		require.ErrorContains(t, err, "leads through a link that is not followed")

		return
	}
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, folder.Close()) })
	text, err := fs.ReadFile(folder.FS(), "SKILL.md")
	if test.textRefused {
		require.Error(t, err)
		assert.Empty(t, text)

		return
	}
	require.NoError(t, err)
	assert.Equal(t, []byte("original document"), text)
	require.NoError(t, os.Rename(actual, actual+"-held"))
	require.NoError(t, os.Symlink(outside, actual))
	text, err = fs.ReadFile(folder.FS(), "SKILL.md")
	require.NoError(t, err)
	assert.Equal(t, []byte("original document"), text, "reads must use the held directory")
}

func prepareGlobalSkillCase(t *testing.T, test skillFolderCase) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	coagent := filepath.Join(home, DirName)
	if test.name == "linked coagent home" {
		coagent = filepath.Join(t.TempDir(), "coagent")
		require.NoError(t, os.Mkdir(coagent, 0o700))
		require.NoError(t, os.Symlink(coagent, filepath.Join(home, DirName)))
	}
	require.NoError(t, os.MkdirAll(coagent, 0o700))
	skills := filepath.Join(coagent, skillsDirName)
	actual := filepath.Join(skills, "walk")
	switch test.name {
	case "linked skills", "linked entry in linked skills":
		actual = filepath.Join(t.TempDir(), "skills", "walk")
		require.NoError(t, os.MkdirAll(filepath.Dir(actual), 0o700))
		require.NoError(t, os.Symlink(filepath.Dir(actual), skills))
	case "linked entry", "replaced target", "replaced ancestor", "document linked outside", "document linked inside":
		actual = filepath.Join(t.TempDir(), "dotfiles", "walk")
		require.NoError(t, os.Mkdir(skills, 0o700))
		require.NoError(t, os.Symlink(actual, filepath.Join(skills, "walk")))
	case "relative entry":
		actual = filepath.Join(home, "dotfiles", "walk")
		require.NoError(t, os.Mkdir(skills, 0o700))
		require.NoError(t, os.Symlink(filepath.Join("..", "..", "dotfiles", "walk"), filepath.Join(skills, "walk")))
	}
	writeHomeSource(t, filepath.Join(actual, "SKILL.md"), "original document")
	outside := filepath.Join(t.TempDir(), "outside", "walk")
	writeHomeSource(t, filepath.Join(outside, "SKILL.md"), "outside document")
	swapGlobalSkillCase(t, test, actual, outside)
	return actual, outside
}

func swapGlobalSkillCase(t *testing.T, test skillFolderCase, actual, outside string) {
	t.Helper()
	switch test.name {
	case "replaced target", "linked entry in linked skills":
		require.NoError(t, os.Rename(actual, actual+"-saved"))
		require.NoError(t, os.Symlink(outside, actual))
	case "replaced ancestor":
		parent := filepath.Dir(actual)
		require.NoError(t, os.Rename(parent, parent+"-saved"))
		require.NoError(t, os.Symlink(filepath.Dir(outside), parent))
	case "document linked outside", "document linked inside":
		document := filepath.Join(actual, "SKILL.md")
		require.NoError(t, os.Rename(document, document+"-saved"))
		target := filepath.Join(outside, "SKILL.md")
		if test.name == "document linked inside" {
			target = "SKILL.md-saved"
		}
		require.NoError(t, os.Symlink(target, document))
	}
}
