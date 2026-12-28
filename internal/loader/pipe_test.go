//go:build linux

package loader

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestLoaderSkipsPipesWithoutHanging(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	for _, name := range []string{
		config.ContextFileName,
		filepath.Join(config.SkillsDirName, "linked", sessionwire.SkillFileName),
		filepath.Join(config.AgentsDirName, "linked.md"),
	} {
		pipe := filepath.Join(project, config.ProjectConfigDir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(pipe), 0o755))
		require.NoError(t, syscall.Mkfifo(pipe, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(project, config.AgentsLocalFileName), []byte("local body"), 0o600))
	service := New()
	done := make(chan struct{})
	go func() {
		defer close(done)
		assert.NoError(t, service.LoadSkills(nil, 1, project))
		assert.NoError(t, service.LoadSubagents(nil, project))
		instructions, err := service.LoadAgentsMD(sessionwire.SourceFile{}, project)
		assert.ErrorContains(t, err, "not a regular file")
		assert.Contains(t, instructions, "local body")
	}()
	select {
	case <-done:
		assert.Empty(t, service.ListSkills())
		assert.Empty(t, service.ListSubagents())
	case <-time.After(3 * time.Second):
		t.Fatal("loader hung on a pipe without a writer")
	}
}
