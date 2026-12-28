package egress

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type upstreamProbe struct {
	net.Conn
	// TCP EOF already signals a half-close; observe the descriptor's full close separately.
	closed    chan struct{}
	writing   chan struct{}
	closeOnce sync.Once
	writeOnce sync.Once
}

func TestProxy_EndClosesHalfClosedAndStalledUpstreams(t *testing.T) {
	for _, mode := range []string{"half_closed_tunnel", "stalled_tunnel", "stalled_upload"} {
		t.Run(mode, func(t *testing.T) { checkUpstreamLifetime(t, mode, false) })
	}
}

func TestProxy_CloseClosesHalfClosedAndStalledUpstreams(t *testing.T) {
	for _, mode := range []string{"half_closed_tunnel", "stalled_tunnel", "stalled_upload"} {
		t.Run(mode, func(t *testing.T) { checkUpstreamLifetime(t, mode, true) })
	}
}

func (c *upstreamProbe) Write(data []byte) (int, error) {
	c.writeOnce.Do(func() { close(c.writing) })
	return c.Conn.Write(data)
}

func (c *upstreamProbe) CloseWrite() error {
	if conn, ok := c.Conn.(*net.TCPConn); ok {
		return conn.CloseWrite()
	}
	return errors.New("the stalled connection cannot half-close")
}

func (c *upstreamProbe) Close() error {
	err := c.Conn.Close()
	c.closeOnce.Do(func() { close(c.closed) })
	return err
}

func checkUpstreamLifetime(t *testing.T, mode string, closeAll bool) {
	t.Helper()
	f := newProxyFixture(t)
	upstream, host := stalledUpstream(t, mode == "half_closed_tunnel")
	neighbor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "other tree lives")
	}))
	t.Cleanup(neighbor.Close)
	var used atomic.Bool
	f.proxy.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		if !used.Swap(true) {
			return upstream, nil
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, neighbor.Listener.Addr().String())
	}
	startStalledUpstream(t, f, upstream, host, mode)
	otherToken := strings.Repeat("b", treeTokenLength)
	f.proxy.Open(otherToken, nil)
	other := f.tunnel(t, otherToken)
	if closeAll {
		require.NoError(t, f.proxy.Close())
		requireClosed(t, other)
	} else {
		f.proxy.End(testToken)
		_, err := io.WriteString(other, "GET / HTTP/1.1\r\nHost: public.example\r\nConnection: close\r\n\r\n")
		require.NoError(t, err)
		response, err := http.ReadResponse(bufio.NewReader(other), nil)
		require.NoError(t, err)
		require.Equal(t, "other tree lives", readBody(t, response))
	}
	select {
	case <-upstream.closed:
	case <-time.After(time.Second):
		t.Fatal("host-facing connection remained open after the tree ended")
	}
	if mode != "half_closed_tunnel" {
		_, err := host.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF)
	}
}

func stalledUpstream(t *testing.T, tcp bool) (*upstreamProbe, net.Conn) {
	t.Helper()
	client, host := net.Pipe()
	if tcp {
		require.NoError(t, client.Close())
		require.NoError(t, host.Close())
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer listener.Close()
		client, err = net.DialTimeout("tcp", listener.Addr().String(), time.Second)
		require.NoError(t, err)
		host, err = listener.Accept()
		require.NoError(t, err)
	}
	probe := &upstreamProbe{Conn: client, closed: make(chan struct{}), writing: make(chan struct{})}
	require.NoError(t, host.SetReadDeadline(time.Now().Add(5*time.Second)))
	t.Cleanup(func() {
		_ = probe.Close()
		_ = host.Close()
	})
	return probe, host
}

func startStalledUpstream(t *testing.T, f *proxyFixture, upstream *upstreamProbe, host net.Conn, mode string) {
	t.Helper()
	if mode == "stalled_upload" {
		client := f.conn(t, testToken)
		_, err := io.WriteString(client, "POST http://public.example/ HTTP/1.1\r\nHost: public.example\r\n"+
			"Content-Length: 1048576\r\n\r\n"+strings.Repeat("x", 8192))
		require.NoError(t, err)
	} else {
		client := f.tunnel(t, testToken)
		_, err := io.WriteString(client, "upload")
		require.NoError(t, err)
		if mode == "half_closed_tunnel" {
			require.NoError(t, client.CloseWrite())
			require.NoError(t, host.SetReadDeadline(time.Now().Add(time.Second)))
			upload, err := io.ReadAll(host)
			require.NoError(t, err)
			require.Equal(t, "upload", string(upload))
			return
		}
	}
	select {
	case <-upstream.writing:
	case <-time.After(time.Second):
		t.Fatal("proxy did not start writing to the stalled host")
	}
}
