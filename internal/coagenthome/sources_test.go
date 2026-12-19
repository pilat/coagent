package coagenthome

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadGlobalContext_PreservesCandidateBytes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	target := filepath.Join(t.TempDir(), "instructions.md")
	content := []byte(" \nGlobal instructions.\n\xff")
	require.NoError(t, os.WriteFile(target, content, 0o600))
	candidate := filepath.Join(home, DirName, "AGENTS.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(candidate), 0o700))
	require.NoError(t, os.Symlink(target, candidate))

	path, got, err := ReadGlobalContext()
	require.NoError(t, err)
	assert.Equal(t, candidate, path)
	assert.Equal(t, content, got)
}

func TestReadGlobalContext_EarlierReadErrorKeepsWinner(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	unreadable := filepath.Join(home, DirName, "AGENTS.md")
	require.NoError(t, os.MkdirAll(unreadable, 0o700))
	winner := filepath.Join(home, ".claude", "CLAUDE.md")
	writeHomeSource(t, winner, "Fallback instructions.\n")

	path, content, err := ReadGlobalContext()
	require.Error(t, err)
	require.ErrorContains(t, err, unreadable)
	assert.Equal(t, winner, path)
	assert.Equal(t, []byte("Fallback instructions.\n"), content)
}

func TestReadGlobalContext_SkipsWhitespace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeHomeSource(t, filepath.Join(home, DirName, "AGENTS.md"), "\n \t\r\n")
	winner := filepath.Join(home, ".codex", "AGENTS.md")
	writeHomeSource(t, winner, "Later instructions.")

	path, content, err := ReadGlobalContext()
	require.NoError(t, err)
	assert.Equal(t, winner, path)
	assert.Equal(t, []byte("Later instructions."), content)
}

func TestReadSettings_UsesOnlyCoagentSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeHomeSource(t, filepath.Join(home, ".claude", SettingsFileName), "interactive settings")
	path, content, err := ReadSettings()
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Equal(t, filepath.Join(home, DirName, SettingsFileName), path)
	assert.Nil(t, content)
	writeHomeSource(t, path, "coagent settings")

	path, content, err = ReadSettings()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, DirName, SettingsFileName), path)
	assert.Equal(t, []byte("coagent settings"), content)
}

func TestGlobalSources_NameTheHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, test := range []struct {
		name string
		open func() (fs.FS, string, error)
	}{
		{
			name: "skills",
			open: GlobalSkills,
		},
		{
			name: "agents",
			open: GlobalSubagents,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			external := filepath.Join(t.TempDir(), "fixture.md")
			writeHomeSource(t, external, "Trusted linked source.")
			directory := filepath.Join(home, DirName, test.name)
			require.NoError(t, os.MkdirAll(directory, 0o700))
			require.NoError(t, os.Symlink(external, filepath.Join(directory, "linked.md")))
			root, path, err := test.open()
			require.NoError(t, err)
			assert.Equal(t, directory, path)
			content, err := fs.ReadFile(root, "linked.md")
			require.NoError(t, err)
			assert.Equal(t, []byte("Trusted linked source."), content)
		})
	}
}

func writeHomeSource(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
