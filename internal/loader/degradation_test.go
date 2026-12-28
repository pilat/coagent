//go:build linux

package loader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

// A broken low-priority source must be skipped with the failure reported, not
// truncate the scan and silently drop every higher-priority source.
func TestLoadSkills_BrokenSourceSkippedNotFatal(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	require.NoError(t, os.MkdirAll(filepath.Join(tempDir, config.AgentsConfigDir), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(tempDir, config.AgentsConfigDir, config.SkillsDirName),
		[]byte("not a directory"),
		0o644,
	))

	skillDir := filepath.Join(tempDir, config.ProjectConfigDir, config.SkillsDirName, "review")
	require.NoError(t, os.MkdirAll(skillDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, sessionwire.SkillFileName), []byte("review body"), 0o644))

	svc := New()
	err := svc.LoadSkills(nil, 1, tempDir)

	require.Error(t, err, "the broken source must still be reported to the caller")
	assert.Contains(t, err.Error(), filepath.Join(config.AgentsConfigDir, config.SkillsDirName))

	skill := svc.GetSkill("review")
	require.NotNil(t, skill, "a broken low-priority source must not drop higher-priority skills")
	assert.Contains(t, skill.Content, "review body")
}

func TestLoadSubagents_BrokenSourceSkippedNotFatal(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	require.NoError(t, os.MkdirAll(filepath.Join(tempDir, config.ProjectCoagentDir), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(tempDir, config.ProjectCoagentDir, config.AgentsDirName),
		[]byte("not a directory"),
		0o644,
	))

	agentsDir := filepath.Join(tempDir, config.ProjectConfigDir, config.AgentsDirName)
	require.NoError(t, os.MkdirAll(agentsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(agentsDir, "reviewer.md"), []byte("reviewer body"), 0o644))

	svc := New()
	err := svc.LoadSubagents(nil, tempDir)

	require.Error(t, err, "the broken source must still be reported to the caller")

	agent := svc.GetSubagent("reviewer")
	require.NotNil(t, agent, "a broken low-priority source must not drop higher-priority subagents")
	assert.Contains(t, agent.Prompt, "reviewer body")
}
