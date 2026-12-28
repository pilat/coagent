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

func TestSvc_ProcessMarketplace_LocalPriority(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	workDir := t.TempDir()
	skillsDir := filepath.Join(workDir, config.ProjectConfigDir, config.SkillsDirName, "marketplace-skill")
	require.NoError(t, os.MkdirAll(skillsDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(skillsDir, sessionwire.SkillFileName),
		[]byte("# Local Skill"),
		0o644,
	))

	sources := []sessionwire.SourceFile{{
		Name:    "marketplace-skill",
		Plugin:  "plugin",
		Path:    filepath.Join(t.TempDir(), "marketplace-skill", sessionwire.SkillFileName),
		Content: []byte("# Marketplace"),
	}}
	svc := New()
	err := svc.LoadSkills(sources, 1, workDir)
	require.NoError(t, err)

	skill := svc.GetSkill("marketplace-skill")
	require.NotNil(t, skill)
	assert.Contains(t, skill.Content, "Local")
}
