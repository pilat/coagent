package agentserver

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
)

// Reuse a transport in child tests: its cleanup owns the shared server.
func socketTransport(t *testing.T, server *Server) connect.Transport {
	t.Helper()
	transport, closeTransport := serveTestSocket(t, server)
	t.Cleanup(closeTransport)
	return transport
}

func serveTestSocket(t *testing.T, server *Server) (connect.Transport, func()) {
	t.Helper()
	directory, err := os.MkdirTemp("/tmp", "agent-wire-")
	require.NoError(t, err)
	path := filepath.Join(directory, "agent.sock")
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	transport, closeIdle := agentclient.NewTransport(path)
	return transport, func() {
		closeIdle()
		require.NoError(t, server.Close())
		require.NoError(t, <-done)
		require.NoError(t, os.RemoveAll(directory))
	}
}

func inProcessTransport(server *Server) connect.Transport {
	return connectinprocess.New(server.server)
}
