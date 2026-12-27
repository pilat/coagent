package coagenthome

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGlobalContextCandidateLists(t *testing.T) {
	t.Run("global candidates are the five home-relative paths in order", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		candidates := []string{
			filepath.Join(home, DirName, "AGENTS.md"),
			filepath.Join(home, ".claude", "CLAUDE.md"),
			filepath.Join(home, ".codex", "AGENTS.md"),
			filepath.Join(home, ".config", "opencode", "AGENTS.md"),
			filepath.Join(home, ".gemini", "GEMINI.md"),
		}
		for _, candidate := range candidates {
			writeHomeSource(t, candidate, candidate)
		}

		for _, candidate := range candidates {
			path, content, err := ReadGlobalContext()
			require.NoError(t, err)
			assert.Equal(t, candidate, path)
			assert.Equal(t, []byte(candidate), content)
			require.NoError(t, os.Rename(candidate, candidate+".consumed"))
		}

		path, content, err := ReadGlobalContext()
		require.NoError(t, err)
		assert.Empty(t, path)
		assert.Nil(t, content)
	})

	t.Run("global candidates are empty when HOME is not set", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("USERPROFILE", "")

		path, content, err := ReadGlobalContext()
		require.ErrorContains(t, err, "resolve global context home")
		assert.Empty(t, path)
		assert.Nil(t, content)
	})
}

func TestGlobalDirectoryIntegration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	directory, err := Dir()
	require.NoError(t, err)
	_, skills, err := GlobalSkills()
	require.NoError(t, err)
	_, subagents, err := GlobalSubagents()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(skills, directory), "globalSkillsDir should be under globalDir")
	assert.True(t, strings.HasPrefix(subagents, directory), "globalAgentsDir should be under globalDir")
}
