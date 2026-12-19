package agentserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/websearch"
)

func TestConfigurationDirectCallsKeepSecretBoundary(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			fixtureValue := "private-configuration-key"
			document := "providers:\n  work:\n    driver: anthropic\n    api_key: " + fixtureValue +
				"\nmodels:\n  - id: fixture\n    provider: work\n"
			require.NoError(t, os.WriteFile(path, []byte(document), 0o600))
			owner := configapply.New(configops.New(path, filepath.Join(dir, "secrets")), nil, nil)
			server := configurationProtocolServer(&protocolConfiguration{})
			server.configuration = owner
			server.OpenRun(2, ModelChoice{Client: &protocolModel{}})
			server.openGrant(2, 1, "/config")
			client := agentclient.New(protocolTransport(t, server, overHTTP), server.Open(2))
			hidden, err := client.ReadConfig(t.Context(), 2)
			require.NoError(t, err)
			assert.NotContains(t, hidden, fixtureValue)
			assert.Contains(t, hidden, "<secret:")
			unknown := strings.Replace(hidden, secretPlaceholder(hidden), "<secret:000000000000>", 1)
			result, err := client.EditConfig(t.Context(), 2, "edit-call", unknown)
			require.NoError(t, err)
			assert.Contains(t, result.Refusal, "stands for no current value")
			unchanged, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, document, string(unchanged))
			_, err = client.EditConfig(t.Context(), 2, "edit-call", "")
			require.EqualError(t, err, sessionwire.ConfigDocumentRequiredText())
			offLine := strings.Replace(document, "api_key: "+fixtureValue, "api_key: |\n      "+fixtureValue, 1)
			require.NoError(t, os.WriteFile(path, []byte(offLine), 0o600))
			_, err = client.ReadConfig(t.Context(), 2)
			require.ErrorContains(t, err, "providers.work.api_key")
			assert.NotContains(t, err.Error(), fixtureValue)
			assert.NotContains(t, err.Error(), fixtureValue[:7])
		})
	}
}

func TestSearchDirectCallsKeepConfiguredPolicy(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			var requests atomic.Int64

			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				_, _ = w.Write([]byte(`{"results":[{"title":"first"},{"title":"second"},{"title":"third"}]}`))
			}))
			t.Cleanup(provider.Close)
			section := config.SearchToolConfig{
				Provider:   config.SearchProviderSearxng,
				BaseURL:    provider.URL,
				MaxResults: 2,
			}
			server := configurationProtocolServer(&protocolConfiguration{})
			server.search = websearch.New(section, provider.Client())
			client := agentclient.New(protocolTransport(t, server, overHTTP), server.Open(2))
			results, err := client.SearchWeb(t.Context(), 2, "query", 99)
			require.NoError(t, err)
			assert.Len(t, results, 2)
			assert.Equal(t, int64(1), requests.Load())
			_, err = client.SearchWeb(t.Context(), 2, " \t", 0)
			require.EqualError(t, err, sessionwire.SearchQueryRequiredText())
			assert.Equal(t, int64(1), requests.Load())

			for _, off := range []config.SearchToolConfig{{}, {
				Provider: config.SearchProviderSearxng,
				BaseURL:  provider.URL,
				Enabled:  new(false),
			}} {
				server.search = websearch.New(off, provider.Client())
				_, err = client.SearchWeb(t.Context(), 2, "query", 10)
				require.EqualError(t, err, websearch.ErrOff.Error())
				assert.Equal(t, int64(1), requests.Load())
			}
		})
	}
}

func secretPlaceholder(document string) string {
	start := strings.Index(document, "<secret:")
	end := strings.Index(document[start:], ">")

	return document[start : start+end+1]
}
