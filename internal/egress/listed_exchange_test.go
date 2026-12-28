package egress

import (
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxy_ExchangesKeysForAListedHost(t *testing.T) {
	requests := make(chan *http.Request, 8)
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Clone(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	key := f.keys["BOX_VALUE"]
	value := strings.Repeat("sample", 3)
	for _, scheme := range []string{"Bearer ", "token ", "Basic "} {
		auth := scheme + key
		if scheme == "Basic " {
			auth = scheme + base64.StdEncoding.EncodeToString([]byte(key+":"+key))
		}
		conn := f.listed(t, testToken)
		response := listedResponse(
			t,
			conn,
			"GET /check?p=x.git;a=commit&q=%zz HTTP/1.1\r\nHost: "+listedTestHost+"\r\n"+
				"Authorization: "+auth+"\r\nX-Api-Value: "+key+"\r\nX-End: visible\r\n"+
				"Connection: X-Hop\r\nX-Hop: hidden\r\nProxy-Authorization: hidden\r\n"+
				"Forwarded: hidden\r\nX-Forwarded-For: hidden\r\nX-Forwarded-Host: hidden\r\nX-Forwarded-Proto: hidden\r\n\r\n",
		)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		readBody(t, response)
		request := <-requests
		assert.Equal(t, listedTestHost, request.Host)
		assert.Equal(t, "p=x.git;a=commit&q=%zz", request.URL.RawQuery)
		assert.Equal(t, "visible", request.Header.Get("X-End"))
		assert.Equal(t, value, request.Header.Get("X-Api-Value"))
		if scheme == "Basic " {
			user, password, ok := request.BasicAuth()
			assert.True(t, ok)
			assert.Equal(t, value, user)
			assert.Equal(t, value, password)
		} else {
			assert.Equal(t, scheme+value, request.Header.Get("Authorization"))
		}
		for _, header := range []string{"Connection", "X-Hop", "Proxy-Authorization", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
			assert.Empty(t, request.Header.Get(header), header)
		}
	}
}

func TestProxy_KeepsKeysFromOtherHosts(t *testing.T) {
	requests := make(chan *http.Request, 4)
	f := newListedFixture(t, []Secret{
		{Name: "FIRST", Value: strings.Repeat("first", 3), Hosts: []string{listedTestHost}},
		{Name: "SECOND", Value: strings.Repeat("second", 3), Hosts: []string{"api.example.test"}},
	}, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Clone(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	conn := f.secure(t, testToken, "api.example.test", httpsPort, f.proxy.authority.certificate)
	response := listedResponse(t, conn, "GET / HTTP/1.1\r\nHost: api.example.test\r\n"+
		"Authorization: Bearer "+f.keys["FIRST"]+"\r\nX-Second: "+f.keys["SECOND"]+"\r\n\r\n")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	readBody(t, response)
	request := <-requests
	assert.Equal(t, "Bearer "+f.keys["FIRST"], request.Header.Get("Authorization"))
	assert.Equal(t, strings.Repeat("second", 3), request.Header.Get("X-Second"))
	for _, test := range []struct{ host, port string }{
		{host: "unlisted.example.com", port: httpsPort},
		{host: listedTestHost, port: "8443"},
	} {
		conn := f.secure(t, testToken, test.host, test.port, f.issuer.certificate)
		assert.Equal(t, f.issuer.leaf.Certificate[0], conn.ConnectionState().PeerCertificates[0].Raw)
		response := listedResponse(
			t,
			conn,
			"GET / HTTP/1.1\r\nHost: "+test.host+"\r\nAuthorization: Bearer "+f.keys["FIRST"]+"\r\n\r\n",
		)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		readBody(t, response)
		assert.Equal(t, "Bearer "+f.keys["FIRST"], (<-requests).Header.Get("Authorization"))
	}
}

func TestProxy_ReusesListedConnectionsAcrossTrees(t *testing.T) {
	requests := make(chan string, 2)
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	})
	var dials atomic.Int32
	dial := f.proxy.dial
	f.proxy.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)
		return dial(ctx, network, address)
	}
	otherToken := strings.Repeat("b", treeTokenLength)
	otherKeys := f.proxy.NewKeys()
	f.proxy.Open(otherToken, otherKeys)
	for _, tree := range []struct {
		token string
		keys  map[string]string
	}{
		{token: testToken, keys: f.keys},
		{token: otherToken, keys: otherKeys},
	} {
		response := listedResponse(t, f.listed(t, tree.token), listedGet(tree.keys["BOX_VALUE"]))
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		readBody(t, response)
		assert.Equal(t, "Bearer "+strings.Repeat("sample", 3), <-requests)
	}
	assert.EqualValues(t, 1, dials.Load(), "listed requests opened separate upstream connections")
}

func TestProxy_SendsNoKeyOverPlainHTTP(t *testing.T) {
	requests := make(chan *http.Request, 1)
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Clone(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	server := newPlainListedServer(t, requests)
	f.route(server.Listener.Addr().String())
	response := f.request(
		t,
		"GET http://"+listedTestHost+"/ HTTP/1.1\r\nHost: "+listedTestHost+"\r\nAuthorization: Bearer "+f.keys["BOX_VALUE"]+"\r\n\r\n",
	)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	readBody(t, response)
	assert.Equal(t, "Bearer "+f.keys["BOX_VALUE"], (<-requests).Header.Get("Authorization"))
}

func TestProxy_LeavesRedirectsOfAListedHostToTheClient(t *testing.T) {
	var calls atomic.Int32
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "https://unlisted.example.com/elsewhere", http.StatusFound)
	})
	response := listedResponse(t, f.listed(t, testToken), listedGet(f.keys["BOX_VALUE"]))
	assert.Equal(t, http.StatusFound, response.StatusCode)
	assert.Equal(t, "https://unlisted.example.com/elsewhere", response.Header.Get("Location"))
	assert.NotContains(t, readBody(t, response), strings.Repeat("sample", 3))
	assert.EqualValues(t, 1, calls.Load())
}
