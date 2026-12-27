package daemon

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/localapi"
)

func testAgentSocket(t *testing.T, server *agentserver.Server) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "coagent-agent-wire-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "agent.sock")
	listener, err := localapi.ListenUnix(t.Context(), socket)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })
	go func() {
		err := server.Serve(listener)
		if !errors.Is(err, http.ErrServerClosed) {
			require.NoError(t, err)
		}
	}()
	return socket
}

func testAgentTransport(t *testing.T, server *agentserver.Server) connect.Transport {
	t.Helper()
	transport, closeTransport := agentclient.NewTransport(testAgentSocket(t, server))
	t.Cleanup(closeTransport)
	return transport
}

func (h *harness) serveAgentSocket() {
	h.t.Helper()
	h.agentConnections.socket = testAgentSocket(h.t, h.mgr.agents.server)
	path, err := coagenthome.Join(coagenthome.RuntimeDirName, coagenthome.AgentSocketFileName)
	require.NoError(h.t, err)
	require.NoError(h.t, os.MkdirAll(filepath.Dir(path), 0o700))
	link := filepath.Join(filepath.Dir(path), filepath.Base(filepath.Dir(h.agentConnections.socket)))
	require.NoError(h.t, os.Symlink(h.agentConnections.socket, link))
	// Parallel tests share HOME, so replace the link atomically.
	require.NoError(h.t, os.Rename(link, path))
}

func (h *harness) agentTransport() connect.Transport {
	h.t.Helper()
	transport, closeTransport := agentclient.NewTransport(h.agentConnections.socket)
	h.t.Cleanup(closeTransport)
	return transport
}

func (h *harness) shutdown() {
	h.shutdownOnce.Do(func() { h.mgr.Shutdown(h.ctx, 5*time.Second) })
}
