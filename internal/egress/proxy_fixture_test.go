package egress

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/boxssh"
)

var testToken = strings.Repeat("a", treeTokenLength)

type proxyFixture struct {
	proxy *Proxy
	path  string
	done  chan error
}

func newProxyFixture(t *testing.T) *proxyFixture {
	t.Helper()
	return newSecretProxyFixture(t, nil)
}

func newSecretProxyFixture(t *testing.T, secrets []Secret) *proxyFixture {
	t.Helper()
	return newProxyFixtureWith(t, secrets, nil)
}

func newProxyFixtureWith(t *testing.T, secrets []Secret, ssh *boxssh.Server) *proxyFixture {
	t.Helper()
	dir, err := os.MkdirTemp("", "eg-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	proxy, err := New(secrets, Identity{}, ssh)
	require.NoError(t, err)
	f := &proxyFixture{proxy: proxy, path: filepath.Join(dir, "egress.sock"), done: make(chan error, 1)}
	listener, err := net.Listen("unix", f.path)
	require.NoError(t, err)
	f.proxy.Open(testToken, nil)
	go func() { f.done <- f.proxy.Serve(listener) }()
	t.Cleanup(func() {
		require.NoError(t, f.proxy.Close())
		select {
		case err := <-f.done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Error("proxy Serve did not end")
		}
	})
	return f
}

func (f *proxyFixture) conn(t *testing.T, token string) *net.UnixConn {
	t.Helper()
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: f.path, Net: "unix"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = io.WriteString(conn, token)
	require.NoError(t, err)
	return conn
}

func (f *proxyFixture) request(t *testing.T, raw string) *http.Response {
	t.Helper()
	conn := f.conn(t, testToken)
	_, err := io.WriteString(conn, raw)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func (f *proxyFixture) route(address string) {
	dialer := &net.Dialer{Timeout: time.Second}
	f.proxy.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}
}

func (f *proxyFixture) tunnel(t *testing.T, token string) *net.UnixConn {
	t.Helper()
	conn := f.conn(t, token)
	_, err := fmt.Fprint(conn, "CONNECT public.example:443 HTTP/1.1\r\nHost: public.example:443\r\n\r\n")
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	return conn
}

func requireClosed(t *testing.T, conn net.Conn) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(time.Second)))
	_, err := conn.Read(make([]byte, 1))
	require.Error(t, err)
	if timeout, ok := errors.AsType[net.Error](err); ok {
		require.False(t, timeout.Timeout(), "connection remained open: %v", err)
	}
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	return string(body)
}

func getRequest(target string) string {
	return "GET " + target + " HTTP/1.1\r\nHost: " + strings.Split(strings.TrimPrefix(target, "http://"), "/")[0] + "\r\n\r\n"
}
