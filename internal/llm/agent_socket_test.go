package llm

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
)

func agentSocketTransport(t *testing.T, server *agentserver.Server) connect.Transport {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "coagent-model-wire-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "agent.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })
	go func() { require.NoError(t, server.Serve(listener)) }()
	transport, closeTransport := agentclient.NewTransport(socket)
	t.Cleanup(closeTransport)
	return transport
}
