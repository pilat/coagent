package egress

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProxy_AdmitsOnlyALivingTree(t *testing.T) {
	f := newProxyFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "admitted")
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())

	wrong := f.conn(t, strings.Repeat("x", 64))
	requireClosed(t, wrong)
	short := f.conn(t, testToken[:10])
	require.NoError(t, short.CloseWrite())
	requireClosed(t, short)
	response := f.request(t, getRequest("http://public.example/"))
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "admitted", readBody(t, response))
	f.proxy.End(testToken)
	ended := f.conn(t, testToken)
	requireClosed(t, ended)
}

func TestProxy_LimitsConnectionsPerTree(t *testing.T) {
	f := newProxyFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	connections := make([]*net.UnixConn, 0, 256)
	for range 256 {
		conn := f.conn(t, testToken)
		connections = append(connections, conn)
		_, err := io.WriteString(conn, getRequest("http://public.example/"))
		require.NoError(t, err)
		response, err := http.ReadResponse(bufio.NewReader(conn), nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, response.StatusCode)
		require.Equal(t, "ok", readBody(t, response))
	}
	refused := f.conn(t, testToken)
	requireClosed(t, refused)

	first := connections[0]
	_, err := fmt.Fprint(
		first,
		"GET http://public.example/ HTTP/1.1\r\nHost: public.example\r\nConnection: close\r\n\r\n",
	)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(first), nil)
	require.NoError(t, err)
	require.Equal(t, "ok", readBody(t, response))
	requireClosed(t, first)
	response = f.request(t, getRequest("http://public.example/"))
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "ok", readBody(t, response))
}
