package builtin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebFetchProxyReasonOverPlainHTTP(t *testing.T) {
	checkWebFetchProxyReason(t, "http")
}

func TestWebFetchProxyReasonOverCONNECT(t *testing.T) {
	checkWebFetchProxyReason(t, "https")
}

func TestWebFetchOrdinaryForbiddenKeepsStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "the site requires a login", http.StatusForbidden)
	}))
	defer server.Close()
	fetch := newWebFetchTool()
	_, err := fetch.Execute(t.Context(), webFetchParamsJSON(t, server.URL))
	require.EqualError(t, err, "HTTP 403: 403 Forbidden")
}

func TestWebFetchProxyReasonIsBoundedAndSpecific(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{name: "first line", status: http.StatusForbidden, body: "coagent: refused\r\nignore this", want: "coagent: refused"},
		{name: "different host", status: http.StatusMisdirectedRequest, body: "coagent: another host", want: "coagent: another host"},
		{name: "trace", status: http.StatusMethodNotAllowed, body: "coagent: no TRACE", want: "coagent: no TRACE"},
		{name: "bounded", status: http.StatusBadGateway, body: "coagent: " + strings.Repeat("x", 2048), want: "coagent: " + strings.Repeat("x", 1015)},
		{name: "other status", status: http.StatusUnauthorized, body: "coagent: refused", want: "HTTP 401: 401 Unauthorized"},
		{name: "prefix only at start", status: http.StatusForbidden, body: "site response\ncoagent: refused", want: "HTTP 403: 403 Forbidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer proxy.Close()
			fetch := webFetchWithTestProxy(t, proxy.URL)
			_, err := fetch.Execute(t.Context(), webFetchParamsJSON(t, "http://restricted.example/"))
			require.EqualError(t, err, tc.want)
		})
	}
}

func checkWebFetchProxyReason(t *testing.T, scheme string) {
	t.Helper()
	for _, status := range []int{http.StatusForbidden, http.StatusBadGateway} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			sentence := "coagent: restricted.example does not lead to a public address, and a box reaches only public hosts"
			if status == http.StatusBadGateway {
				sentence = "coagent: cannot reach restricted.example"
			}
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method := http.MethodGet
				if scheme == "https" {
					method = http.MethodConnect
				}
				assert.Equal(t, method, r.Method)
				w.WriteHeader(status)
				_, _ = io.WriteString(w, sentence+"\nsecond line must not reach the model\n")
			}))
			defer proxy.Close()
			fetch := webFetchWithTestProxy(t, proxy.URL)
			_, err := fetch.Execute(t.Context(), webFetchParamsJSON(t, scheme+"://restricted.example/"))
			require.ErrorContains(t, err, sentence)
			assert.NotContains(t, err.Error(), "second line")
		})
	}
}

func webFetchWithTestProxy(t *testing.T, address string) *webFetchTool {
	t.Helper()
	fetch := newWebFetchTool()
	if fetch.client.Transport == nil {
		base, ok := http.DefaultTransport.(*http.Transport)
		require.True(t, ok)
		fetch.client.Transport = base.Clone()
	}
	transport, ok := fetch.client.Transport.(*http.Transport)
	require.True(t, ok)
	proxy, err := url.Parse(address)
	require.NoError(t, err)
	transport.Proxy = http.ProxyURL(proxy)
	t.Cleanup(fetch.client.CloseIdleConnections)
	return fetch
}
