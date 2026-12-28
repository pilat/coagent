package agentclient

import (
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRelay_SendsTheTokenFirst(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "egress.sock")
	server, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })
	require.NoError(t, server.SetDeadline(time.Now().Add(5*time.Second)))

	token := strings.Repeat("a", 64)
	relay, err := NewRelay(t.Context(), "127.0.0.1:0", socket, token)
	require.NoError(t, err)
	t.Cleanup(func() { _ = relay.Close() })
	address := relay.listener.Addr().String()
	stopped := make(chan struct{})

	go func() {
		relay.Serve()
		close(stopped)
	}()

	client, err := net.DialTimeout("tcp", address, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = io.WriteString(client, "GET http://example.test/ HTTP/1.1\r\n\r\n")
	require.NoError(t, err)
	require.NoError(t, client.(*net.TCPConn).CloseWrite())

	upstream, err := server.AcceptUnix()
	require.NoError(t, err)
	t.Cleanup(func() { _ = upstream.Close() })
	require.NoError(t, upstream.SetDeadline(time.Now().Add(5*time.Second)))
	prefix := make([]byte, 64)
	_, err = io.ReadFull(upstream, prefix)
	require.NoError(t, err)
	require.Equal(t, token, string(prefix))
	request, err := io.ReadAll(upstream)
	require.NoError(t, err)
	require.Equal(t, "GET http://example.test/ HTTP/1.1\r\n\r\n", string(request))

	_, err = io.WriteString(upstream, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
	require.NoError(t, err)
	require.NoError(t, upstream.CloseWrite())
	response, err := io.ReadAll(client)
	require.NoError(t, err)
	require.Equal(t, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok", string(response))

	require.NoError(t, relay.Close())
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not stop after Close")
	}

	rebound, err := net.Listen("tcp", address)
	require.NoError(t, err)
	require.NoError(t, rebound.Close())
}
