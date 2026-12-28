package egress

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProxy_RefusesOversizedRequestHeaders(t *testing.T) {
	f := newProxyFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	response := f.request(t, "GET http://public.example/ HTTP/1.1\r\nHost: public.example\r\nX-Large: "+
		strings.Repeat("x", (128<<10)+8192)+"\r\n\r\n")
	assert.Equal(t, http.StatusRequestHeaderFieldsTooLarge, response.StatusCode)
	readBody(t, response)
}

func TestProxy_RefusesOversizedResponseHeaders(t *testing.T) {
	f := newProxyFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Large", strings.Repeat("x", (128<<10)+8192))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	f.route(server.Listener.Addr().String())
	response := f.request(t, getRequest("http://public.example/"))
	assert.Equal(t, http.StatusBadGateway, response.StatusCode)
	readBody(t, response)
}
