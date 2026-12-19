package agentserver

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/websearch"
)

type searchErrorTransport struct{}

func (searchErrorTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusUnauthorized,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"detail":{"error":"invalid API key: tiny"}}`)),
	}, nil
}

func TestSearchErrorsHideTheRealServicesShortKey(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			fixtureValue := "tiny"
			section := config.SearchToolConfig{
				Provider: config.SearchProviderTavily,
				APIKey:   fixtureValue,
			}
			server := configurationProtocolServer(&protocolConfiguration{})
			server.search = websearch.New(section, &http.Client{Transport: searchErrorTransport{}})
			client := agentclient.New(protocolTransport(t, server, overHTTP), server.Open(2))
			_, err := client.SearchWeb(t.Context(), 2, "query", 5)
			require.EqualError(t, err, "tavily: HTTP 401: invalid API key: [REDACTED]")
			assert.NotContains(t, err.Error(), fixtureValue)
		})
	}
}
