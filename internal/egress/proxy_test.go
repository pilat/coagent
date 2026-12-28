package egress

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxy_ChecksTheAddressANameLeadsTo(t *testing.T) {
	f := newProxyFixture(t)
	assert.Nil(t, f.proxy.transport.Proxy)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)
	for _, raw := range []string{
		getRequest("http://localhost:" + port + "/"),
		"CONNECT localhost:" + port + " HTTP/1.1\r\nHost: localhost:" + port + "\r\n\r\n",
	} {
		response := f.request(t, raw)
		assert.Equal(t, http.StatusForbidden, response.StatusCode)
		assert.Contains(t, readBody(t, response), "only public hosts")
	}
	assert.Zero(t, calls.Load())
}

func TestProxy_LeavesRedirectsToTheClient(t *testing.T) {
	f := newProxyFixture(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "http://127.0.0.1/forbidden", http.StatusFound)
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	response := f.request(t, getRequest("http://public.example/start"))
	assert.Equal(t, http.StatusFound, response.StatusCode)
	assert.Equal(t, "http://127.0.0.1/forbidden", response.Header.Get("Location"))
	readBody(t, response)
	assert.EqualValues(t, 1, calls.Load())
}

func TestProxy_SendsTheQueryUnchanged(t *testing.T) {
	f := newProxyFixture(t)
	query := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query <- r.URL.RawQuery
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	response := f.request(t, getRequest("http://public.example/?p=x.git;a=commit&q=%zz"))
	assert.Equal(t, http.StatusNoContent, response.StatusCode)
	assert.Equal(t, "p=x.git;a=commit&q=%zz", <-query)
}

func TestProxy_HidesTheServersNetworkInErrors(t *testing.T) {
	for _, protocol := range []string{"plain", "CONNECT"} {
		for _, refused := range []bool{false, true} {
			name := map[bool]string{false: "unreachable", true: "refused"}[refused]
			t.Run(protocol+"/"+name, func(t *testing.T) {
				f := newProxyFixture(t)
				host := "unknown.invalid"
				status := http.StatusBadGateway
				cause := errors.New("lookup unknown.invalid on 192.168.1.1:53: no such host")
				if refused {
					host = "nas.corp.example"
					status = http.StatusForbidden
					cause = &refusedError{addr: netip.MustParseAddr("10.0.5.7")}
				}
				f.proxy.dial = func(context.Context, string, string) (net.Conn, error) { return nil, cause }
				request := getRequest("http://" + host + "/")
				if protocol == "CONNECT" {
					host += ":443"
					request = "CONNECT " + host + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n"
				}
				response := f.request(t, request)
				assert.Equal(t, status, response.StatusCode)
				body := readBody(t, response)
				want := "coagent: cannot reach " + host + "\n"
				if refused {
					want = "coagent: " + host + " does not lead to a public address, and a box reaches only public hosts\n"
				}
				assert.Equal(t, want, body)
				assert.NotContains(t, body, "10.0.5.7")
				assert.NotContains(t, body, "192.168.1.1")
			})
		}
	}
}

func TestProxy_ForwardsOnlyTheTargetAndEndToEndHeaders(t *testing.T) {
	f := newProxyFixture(t)
	requests := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Clone(r.Context())
		w.Header().Set("Connection", "X-Hop")
		w.Header().Set("X-Hop", "hidden")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	response := f.request(t, "GET http://public.example/path HTTP/1.0\r\nHost: other.example\r\n"+
		"Connection: X-Hop\r\nX-Hop: hidden\r\nProxy-Authorization: hidden\r\n"+
		"Forwarded: hidden\r\nX-Forwarded-For: hidden\r\nX-Forwarded-Host: hidden\r\n"+
		"X-Forwarded-Proto: hidden\r\nX-Forwarded-Other: hidden\r\nX-End: visible\r\n\r\n")
	assert.Equal(t, http.StatusNoContent, response.StatusCode)
	assert.Empty(t, response.Header.Get("X-Hop"))
	request := <-requests
	assert.Equal(t, "public.example", request.Host)
	assert.Equal(t, "visible", request.Header.Get("X-End"))
	assert.Equal(t, "hidden", request.Header.Get("X-Forwarded-Other"))
	for _, header := range []string{
		"Connection", "X-Hop", "Proxy-Authorization", "Forwarded", "X-Forwarded-For",
		"X-Forwarded-Host", "X-Forwarded-Proto",
	} {
		assert.Empty(t, request.Header.Get(header), header)
	}
}

func TestProxy_RejectsInvalidTargetsAndEarlyTunnelData(t *testing.T) {
	f := newProxyFixture(t)
	var dials atomic.Int32
	f.proxy.dial = func(context.Context, string, string) (net.Conn, error) {
		dials.Add(1)
		return nil, errors.New("unexpected dial")
	}
	for _, raw := range []string{
		getRequest("http://public.example:0/"),
		getRequest("http://public.example:65536/"),
		"CONNECT public.example HTTP/1.1\r\nHost: public.example\r\n\r\n",
		"CONNECT public.example:443/path HTTP/1.1\r\nHost: public.example:443\r\n\r\n",
		"CONNECT public.example:443?query HTTP/1.1\r\nHost: public.example:443\r\n\r\n",
		"CONNECT public.example:443 HTTP/1.1\r\nHost: public.example:443\r\nContent-Length: 1\r\n\r\nx",
		"GET / HTTP/1.1\r\nHost: public.example\r\n\r\n",
	} {
		response := f.request(t, raw)
		assert.Equal(t, http.StatusBadRequest, response.StatusCode)
		readBody(t, response)
	}
	assert.Zero(t, dials.Load())
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	conn := f.conn(t, testToken)
	_, err := io.WriteString(conn, "CONNECT public.example:443 HTTP/1.1\r\nHost: public.example:443\r\n\r\nearly data")
	require.NoError(t, err)
	requireClosed(t, conn)
}

func TestProxy_UsesOneHTTPParserForFraming(t *testing.T) {
	f := newProxyFixture(t)
	bodies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		bodies <- string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	response := f.request(t, "POST http://public.example/ HTTP/1.1\r\nHost: public.example\r\n"+
		"Transfer-Encoding: chunked\r\nContent-Length: 900\r\n\r\n4\r\ndata\r\n0\r\n\r\n")
	assert.Equal(t, http.StatusNoContent, response.StatusCode)
	assert.Equal(t, "data", <-bodies)
	conn := f.conn(t, testToken)
	_, err := io.WriteString(conn, "POST http://public.example/ HTTP/1.1\r\nHost: public.example\r\n"+
		"Content-Length: 1\r\nContent-Length: 2\r\n\r\nxx")
	require.NoError(t, err)
	response, err = http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, response.StatusCode)
	assert.Contains(t, readBody(t, response), "Bad Request")
}
