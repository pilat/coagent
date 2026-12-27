package builtin

import (
	"net"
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

func disabledStackTree(workDir string) sessionwire.Tree {
	return sessionwire.Tree{
		WorkDir: workDir,
		Sandbox: &sessionwire.Sandbox{},
	}
}

func configuredStackTree(t *testing.T, workDir, repoRoot string, cfg *config.UnifiedConfig) sessionwire.Tree {
	t.Helper()
	sandbox := sessionwire.Sandbox{}
	if cfg.Sandbox.Enabled {
		require.NoError(t, sandboxpolicy.ValidateSection(cfg.Sandbox))
		web, err := coagenthome.PrepareWebDir()
		require.NoError(t, err)
		socket, err := coagenthome.Join(coagenthome.AgentSocketFileName)
		require.NoError(t, err)
		sandbox = sessionwire.Sandbox{
			Enabled: true,
			Rules:   cfg.Sandbox.Rules,
			Masked:  []string{web, socket},
		}
		if repoRoot != "" {
			sandbox.ProjectRules = append(sandbox.ProjectRules, cfg.Sandbox.Projects[repoRoot].Rules...)
		}
		sandbox.ProjectRules = append(sandbox.ProjectRules, cfg.Sandbox.Projects[workDir].Rules...)
		prepareStackAgentSocket(t)
	}
	tree := sessionwire.Tree{
		WorkDir: workDir,
		Sandbox: &sandbox,
	}
	if cfg.Browser != nil {
		tree.Browser = sessionwire.Browser{
			MCPServer: cfg.Browser.MCPName,
			Model:     cfg.Browser.Model,
			Effort:    cfg.Browser.Effort,
			Tools:     cfg.Browser.Tools,
		}
	}

	return tree
}

func prepareStackAgentSocket(t *testing.T) {
	t.Helper()
	path, err := coagenthome.Join(coagenthome.AgentSocketFileName)
	require.NoError(t, err)
	if _, err := os.Stat(path); err == nil {
		return
	}

	dir, err := os.MkdirTemp("/tmp", "coagent-stack-")
	require.NoError(t, err)
	listener, err := net.Listen("unix", filepath.Join(dir, "agent.sock"))
	require.NoError(t, err)
	require.NoError(t, os.Symlink(listener.Addr().String(), path))
	t.Cleanup(func() {
		assert.NoError(t, listener.Close())
		assert.NoError(t, os.Remove(path))
		assert.NoError(t, os.RemoveAll(dir))
	})
}
