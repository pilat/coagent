package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSandbox_NamesNoOtherProject(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first := t.TempDir()
	second := t.TempDir()
	global := sandboxpolicy.Rule{Deny: "/global-marker"}
	own := sandboxpolicy.Rule{Deny: filepath.Join(first, "own-marker")}
	foreign := sandboxpolicy.Rule{Deny: filepath.Join(second, "foreign-marker")}
	svc := New(&config.UnifiedConfig{Sandbox: config.SandboxConfig{
		Enabled: true,
		Rules:   []sandboxpolicy.Rule{global},
		Projects: map[string]sandboxpolicy.ProjectRules{
			first:  {Rules: []sandboxpolicy.Rule{own}},
			second: {Rules: []sandboxpolicy.Rule{foreign}},
		},
	}})

	sandbox, err := svc.Sandbox(first, "")
	require.NoError(t, err)
	assert.True(t, sandbox.Enabled)
	assert.Equal(t, []sandboxpolicy.Rule{global}, sandbox.Rules)
	assert.Equal(t, []sandboxpolicy.Rule{own}, sandbox.ProjectRules)
	assert.NotContains(t, sandbox.ProjectRules, foreign)
}

func TestSandbox_AWorktreeInheritsItsRepository(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repo := t.TempDir()
	workDir := t.TempDir()
	inherited := sandboxpolicy.Rule{Deny: filepath.Join(repo, "private")}
	own := sandboxpolicy.Rule{
		Allow: filepath.Join(workDir, "cache"),
		Mode:  sandboxpolicy.ModeReadWrite,
	}
	svc := New(&config.UnifiedConfig{Sandbox: config.SandboxConfig{
		Enabled: true,
		Projects: map[string]sandboxpolicy.ProjectRules{
			repo:    {Rules: []sandboxpolicy.Rule{inherited}},
			workDir: {Rules: []sandboxpolicy.Rule{own}},
		},
	}})

	sandbox, err := svc.Sandbox(workDir, repo)
	require.NoError(t, err)
	assert.Equal(t, []sandboxpolicy.Rule{inherited, own}, sandbox.ProjectRules)
}

func TestSandbox_OffTouchesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	svc := New(&config.UnifiedConfig{})

	sandbox, err := svc.Sandbox(filepath.Join(home, "absent"), "/absent-repository")
	require.NoError(t, err)
	assert.Equal(t, sessionwire.Sandbox{}, sandbox)
	entries, err := os.ReadDir(home)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestSandbox_MovesALegacyWebToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	state := filepath.Join(home, ".coagent")
	require.NoError(t, os.Mkdir(state, 0o700))
	legacy := filepath.Join(state, "web.token")
	require.NoError(t, os.WriteFile(legacy, []byte("test-marker"), 0o600))
	svc := New(&config.UnifiedConfig{Sandbox: config.SandboxConfig{Enabled: true}})

	sandbox, err := svc.Sandbox(t.TempDir(), "")
	require.NoError(t, err)
	webDir := filepath.Join(state, coagenthome.WebDirName)
	assert.Equal(t, []string{webDir, filepath.Join(state, coagenthome.AgentSocketFileName)}, sandbox.Masked)
	assert.NoFileExists(t, legacy)
	data, err := os.ReadFile(filepath.Join(webDir, coagenthome.WebTokenFileName))
	require.NoError(t, err)
	assert.Equal(t, "test-marker", string(data))
	info, err := os.Stat(webDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}
