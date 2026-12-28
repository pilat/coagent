package lsp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManager_GetClient_OneServerCoversNestedModules(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	workDir := t.TempDir()
	var roots []string
	server := pyright()
	server.Spawn = func(ctx context.Context, root string) (*exec.Cmd, error) {
		roots = append(roots, root)
		return contextBoundFakeDiagnosticsServer(ctx), nil
	}
	m := &manager{
		servers: []serverConfig{server},
		clients: make(map[clientKey]*client),
	}
	t.Cleanup(m.Close)
	var clients []*client
	for _, module := range []string{"a", "b"} {
		dir := filepath.Join(workDir, module)
		require.NoError(t, os.Mkdir(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "pyproject.toml"), nil, 0o600))
		cl, err := m.getClient(ctx, workDir, filepath.Join(dir, "main.py"))
		require.NoError(t, err)
		clients = append(clients, cl)
	}
	assert.Same(t, clients[0], clients[1])
	assert.Equal(t, workDir, clients[0].rootPath)
	assert.Equal(t, []string{workDir}, roots)
}
