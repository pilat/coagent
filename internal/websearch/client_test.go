package websearch

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/netguard"
)

func TestNewClient_RefusesMetadataOnly(t *testing.T) {
	t.Parallel()
	client := NewClient()
	defer client.CloseIdleConnections()
	for _, address := range []string{"169.254.169.254", "168.63.129.16", "[fd00:ec2::254]"} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/", nil)
		require.NoError(t, err)
		response, err := client.Do(request)
		if response != nil {
			response.Body.Close()
		}
		require.ErrorContains(t, err, "is blocked")
	}
	for _, address := range []string{"127.0.0.1", "::1", "10.0.0.1", "192.168.1.10", "172.16.0.1", "100.64.0.1", "fd00::1"} {
		require.NoError(t, refuseMetadata(netguard.Normalize(netip.MustParseAddr(address))))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "search on loopback")
	}))
	defer server.Close()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	assert.Equal(t, "search on loopback", string(body))
}

func TestNewClient_IgnoresAProxy(t *testing.T) {
	t.Parallel()
	client := NewClient()
	defer client.CloseIdleConnections()
	transport, ok := client.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, transport.Proxy)
	assert.NotNil(t, transport.DialContext)
}

func TestNewClient_ChecksARedirect(t *testing.T) {
	t.Parallel()
	const blocked = "169.254.169.254"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+blocked+"/latest/meta-data/", http.StatusFound)
	}))
	defer server.Close()
	client := NewClient()
	defer client.CloseIdleConnections()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	if response != nil {
		response.Body.Close()
	}
	require.ErrorContains(t, err, blocked)
	assert.Contains(t, err.Error(), "is blocked")
}
