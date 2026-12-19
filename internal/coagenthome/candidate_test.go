package coagenthome

import (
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

		candidates := contextCandidatePaths()
		require.Len(t, candidates, 5)
		assert.Equal(t, filepath.Join(home, DirName, "AGENTS.md"), candidates[0], "coagent global AGENTS")
		assert.Equal(t, filepath.Join(home, ".claude", "CLAUDE.md"), candidates[1], "claude global")
		assert.Equal(t, filepath.Join(home, ".codex", "AGENTS.md"), candidates[2], "codex global AGENTS")
		assert.Equal(
			t,
			filepath.Join(home, ".config", "opencode", "AGENTS.md"),
			candidates[3],
			"opencode global AGENTS",
		)
		assert.Equal(t, filepath.Join(home, ".gemini", "GEMINI.md"), candidates[4], "gemini global")
	})

	t.Run("global candidates are empty when HOME is not set", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("USERPROFILE", "")

		assert.Empty(t, contextCandidatePaths())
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

func contextCandidatePaths() []string {
	home, err := UserHome()
	if err != nil {
		return nil
	}

	var candidates []string
	for _, names := range globalContextNames {
		parts := append([]string{home}, names...)
		candidates = append(candidates, filepath.Join(parts...))
	}

	return candidates
}
