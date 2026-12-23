package session

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
)

func agentSocketTransport(t *testing.T, server *agentserver.Server) connect.Transport {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "coagent-session-wire-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "agent.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })
	go func() { require.NoError(t, server.Serve(listener)) }()
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socket)
		},
		IdleConnTimeout:    time.Minute,
		DisableCompression: true,
	}
	t.Cleanup(transport.CloseIdleConnections)
	return connecthttp.NewTransport(&http.Client{Transport: transport}, "http://agent",
		connecthttp.WithReadMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithSendMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithCompressors(),
	)
}
