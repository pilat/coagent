package coagenthome

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadGlobalContext_GlobalChainFirstNonEmptyWins(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	bodies := []struct {
		path string
		body string
	}{
		{path: filepath.Join(home, DirName, "AGENTS.md"), body: "coagent global body"},
		{path: filepath.Join(home, ".claude", "CLAUDE.md"), body: "claude global body"},
		{path: filepath.Join(home, ".codex", "AGENTS.md"), body: "codex global body"},
		{path: filepath.Join(home, ".config", "opencode", "AGENTS.md"), body: "opencode global body"},
		{path: filepath.Join(home, ".gemini", "GEMINI.md"), body: "gemini global body"},
	}
	for _, candidate := range bodies {
		require.NoError(t, os.MkdirAll(filepath.Dir(candidate.path), 0o755))
		require.NoError(t, os.WriteFile(candidate.path, []byte(candidate.body), 0o644))
	}

	path, result, err := ReadGlobalContext()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, DirName, "AGENTS.md"), path)
	assert.Equal(t, []byte("coagent global body"), result)
	for _, candidate := range bodies[1:] {
		assert.NotContains(t, string(result), candidate.body)
	}
}

func TestReadGlobalContext_GlobalFallbackToClaude(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	claudePath := filepath.Join(home, ".claude", "CLAUDE.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(claudePath), 0o755))
	require.NoError(t, os.WriteFile(claudePath, []byte("claude global body"), 0o644))

	path, result, err := ReadGlobalContext()
	require.NoError(t, err)
	assert.Equal(t, claudePath, path)
	assert.Equal(t, []byte("claude global body"), result)
}

func TestReadGlobalContext_GlobalBrokenSymlinkSkipped(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	coagentPath := filepath.Join(home, DirName, "AGENTS.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(coagentPath), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(home, "deleted-target.md"), coagentPath))
	claudePath := filepath.Join(home, ".claude", "CLAUDE.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(claudePath), 0o755))
	require.NoError(t, os.WriteFile(claudePath, []byte("claude global body"), 0o644))

	path, result, err := ReadGlobalContext()
	require.NoError(t, err)
	assert.Equal(t, claudePath, path)
	assert.Equal(t, []byte("claude global body"), result)
}
