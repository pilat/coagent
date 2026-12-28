package egress

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProxy_EndClosesOpenTunnels(t *testing.T) {
	f := newProxyFixture(t)
	otherToken := strings.Repeat("b", treeTokenLength)
	f.proxy.Open(otherToken, nil)
	release := make(chan struct{})
	ended := make(chan struct{})
	finish := sync.OnceFunc(func() { close(release) })
	t.Cleanup(finish)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			_, _ = io.WriteString(w, "tunnel survived")
			return
		}
		body := "/ended\n"
		if r.URL.Path == "/alive" {
			body = "/alive\n"
		}
		_, _ = io.WriteString(w, body)
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		select {
		case <-release:
			_, _ = io.WriteString(w, "download survived")
		case <-r.Context().Done():
			if r.URL.Path == "/ended" {
				close(ended)
			}
		}
	}))
	t.Cleanup(server.Close)
	f.route(server.Listener.Addr().String())
	endedTunnel := f.tunnel(t, testToken)
	liveTunnel := f.tunnel(t, otherToken)
	endedDownload := streamResponse(t, f, testToken, "/ended")
	liveDownload := streamResponse(t, f, otherToken, "/alive")

	f.proxy.End(testToken)
	requireClosed(t, endedTunnel)
	_, err := io.ReadAll(endedDownload.Body)
	require.Error(t, err, "the ended tree kept its streaming download")
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the ended tree kept its upstream download open")
	}
	_, err = io.WriteString(liveTunnel, "GET / HTTP/1.1\r\nHost: public.example\r\nConnection: close\r\n\r\n")
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(liveTunnel), nil)
	require.NoError(t, err)
	require.Equal(t, "tunnel survived", readBody(t, response))
	finish()
	require.Equal(t, "download survived", readBody(t, liveDownload))
}

func TestTunnel_KeepsTheAnswerAfterAHalfClose(t *testing.T) {
	f := newProxyFixture(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	serverDone := make(chan error, 1)
	upload := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			serverDone <- err
			return
		}
		body, err := io.ReadAll(conn)
		if err != nil {
			serverDone <- err
			return
		}
		upload <- string(body)
		_, err = io.WriteString(conn, "answer after upload")
		serverDone <- err
	}()
	f.route(listener.Addr().String())
	client := f.tunnel(t, testToken)
	_, err = io.WriteString(client, strings.Repeat("upload", 10000))
	require.NoError(t, err)
	require.NoError(t, client.CloseWrite())
	answer, err := io.ReadAll(client)
	require.NoError(t, err)
	require.Equal(t, "answer after upload", string(answer))
	select {
	case err := <-serverDone:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("half-closed tunnel did not finish")
	}
	require.Equal(t, strings.Repeat("upload", 10000), <-upload)
}

func TestProxy_CloseEndsServe(t *testing.T) {
	f := newProxyFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ready")
	}))
	t.Cleanup(server.Close)
	f.route(server.Listener.Addr().String())
	idle := f.conn(t, testToken)
	_, err := io.WriteString(idle, getRequest("http://public.example/"))
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(idle), nil)
	require.NoError(t, err)
	require.Equal(t, "ready", readBody(t, response))
	tunnel := f.tunnel(t, testToken)
	require.NoError(t, f.proxy.Close())
	requireClosed(t, idle)
	requireClosed(t, tunnel)
	select {
	case err := <-f.done:
		f.done <- err
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not end Serve")
	}
	_, err = (&net.Dialer{}).DialContext(context.Background(), "unix", f.path)
	require.Error(t, err, "the egress socket still accepted connections after Serve ended")
}

func streamResponse(t *testing.T, f *proxyFixture, token, path string) *http.Response {
	t.Helper()
	conn := f.conn(t, token)
	_, err := io.WriteString(conn, getRequest("http://public.example"+path))
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	require.Equal(t, http.StatusOK, response.StatusCode)
	prefix := make([]byte, len(path)+1)
	_, err = io.ReadFull(response.Body, prefix)
	require.NoError(t, err)
	require.Equal(t, path+"\n", string(prefix))
	return response
}
