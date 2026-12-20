package agentserver

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/websearch"
)

type searchErrorTransport struct{}

type searchRedirectTransport struct {
	target string
}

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
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 2))
			_, err := client.SearchWeb(t.Context(), 2, "query", 5)
			require.EqualError(t, err, "tavily: HTTP 401: invalid API key: [REDACTED]")
			assert.NotContains(t, err.Error(), fixtureValue)
		})
	}
}

func TestSearchRedirectFailureHidesTheShortKeyOverTheClient(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			fixtureValue := "tiny"
			section := config.SearchToolConfig{
				Provider: config.SearchProviderTavily,
				APIKey:   fixtureValue,
			}
			server := configurationProtocolServer(&protocolConfiguration{})
			provider := &http.Client{Transport: searchRedirectTransport{target: closed.URL + "/?key=tiny"}}
			server.search = websearch.New(section, provider)
			client := agentclient.New(protocolTransport(t, server, overHTTP), openTestTree(t, server, 2))
			_, err := client.SearchWeb(t.Context(), 2, "query", 5)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), fixtureValue)
			assert.Contains(t, err.Error(), "[REDACTED]")
		})
	}
}

func (r searchRedirectTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Host == "api.tavily.com" {
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{r.target}},
			Body:       http.NoBody,
		}, nil
	}

	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("redirect request: %w", err)
	}

	return response, nil
}
