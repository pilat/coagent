package builtin

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
)

func disabledStackTree(workDir string) sessionwire.Tree {
	return sessionwire.Tree{
		WorkDir: workDir,
		Sandbox: &sessionwire.Sandbox{},
	}
}

func configuredStackTree(t *testing.T, workDir string, rules sandboxpolicy.Request) sessionwire.Tree {
	t.Helper()
	web, err := coagenthome.PrepareWebDir()
	require.NoError(t, err)
	socket, err := coagenthome.Join(coagenthome.AgentSocketFileName)
	require.NoError(t, err)
	prepareStackAgentSocket(t)

	return sessionwire.Tree{
		WorkDir: workDir,
		Sandbox: &sessionwire.Sandbox{
			Enabled:      true,
			Rules:        rules.GlobalRules,
			ProjectRules: rules.ProjectRules,
			Masked:       []string{web, socket},
		},
	}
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
