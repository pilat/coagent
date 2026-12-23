package agentclient

import (
	"context"
	"net"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/pilat/coagent/internal/llmwire"
)

// NewTransport reaches only the server socket; close releases its idle connections.
func NewTransport(socketPath string) (connect.Transport, func()) {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socketPath)
		},
		IdleConnTimeout:    time.Minute,
		DisableCompression: true,
	}
	client := &http.Client{Transport: transport}

	return connecthttp.NewTransport(client, "http://agent",
		connecthttp.WithReadMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithSendMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithCompressors(),
	), transport.CloseIdleConnections
}
