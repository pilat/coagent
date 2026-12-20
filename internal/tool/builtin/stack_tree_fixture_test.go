package builtin

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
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
	sandbox, err := environment.New(cfg, nil).Sandbox(workDir, repoRoot)
	require.NoError(t, err)
	tree := sessionwire.Tree{
		WorkDir:  workDir,
		RepoRoot: repoRoot,
		Sandbox:  &sandbox,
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
